package llama

import (
	"runtime"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/jupiterrider/ffi"
)

// MaxTopKLogits is the largest k that TopKLogits accepts. It matches the limit in llama.cpp.
const MaxTopKLogits = 128

// block is the number of logits that TopKLogits checks at once.
const block = 8

// fastMax is true where the float max is one instruction. On amd64 it is slower than comparisons.
const fastMax = runtime.GOARCH == "arm64"

// TopKLogits returns the tokens that a top-k sampler could keep, in token ID order.
// It is a port of common_sampler_top_k_logits from llama.cpp.
//
// The result can hold more than k tokens, so a top-k sampler must still run on it.
// Only use it when top-k is the first sampler to change the candidates.
//
// The result reuses the storage of dst. It is empty when the full vocabulary is needed,
// which is when k is less than 1, above MaxTopKLogits or not below len(logits), or when
// a logit is NaN.
func TopKLogits(logits []float32, k int, dst []TokenData) []TokenData {
	dst = dst[:0]
	if k < 1 || k > MaxTopKLogits || k >= len(logits) {
		return dst
	}

	// The k largest logits so far, in descending order.
	var buf [MaxTopKLogits]float32
	top := buf[:k]

	for i, v := range logits[:k] {
		if v != v {
			return dst[:0]
		}
		insertTopK(top[:i+1], v)
		dst = append(dst, TokenData{Id: Token(i), Logit: v})
	}
	threshold := top[k-1]

	for i := k; i < len(logits); i += block {
		b := logits[i:min(i+block, len(logits))]

		// Most blocks have nothing above the threshold. NaN fails the check, so it is not skipped.
		if len(b) == block {
			if fastMax {
				if maxAtMost((*[block]float32)(b), threshold) {
					continue
				}
			} else if eachAtMost((*[block]float32)(b), threshold) {
				continue
			}
		}
		for j, v := range b {
			if v <= threshold {
				continue
			}
			if v != v {
				return dst[:0]
			}
			insertTopK(top, v)
			threshold = top[k-1]
			dst = append(dst, TokenData{Id: Token(i + j), Logit: v})
		}
	}

	return dst
}

// maxAtMost reports whether all of b is at most v. It is false if b has a NaN.
func maxAtMost(b *[block]float32, v float32) bool {
	return max(b[0], b[1], b[2], b[3], b[4], b[5], b[6], b[7]) <= v
}

// eachAtMost gives the same result as maxAtMost.
func eachAtMost(b *[block]float32, v float32) bool {
	return b[0] <= v && b[1] <= v && b[2] <= v && b[3] <= v &&
		b[4] <= v && b[5] <= v && b[6] <= v && b[7] <= v
}

// insertTopK puts v in its place in the descending values and drops the last one.
func insertTopK(top []float32, v float32) {
	j := len(top) - 1
	for ; j > 0 && top[j-1] < v; j-- {
		top[j] = top[j-1]
	}
	top[j] = v
}

// TopKSampler samples from a sampler chain like SamplerSample. It is faster when top-k is
// the first sampler to change the candidates, since it only passes on tokens that top-k could keep.
//
// It holds storage that is reused for each token. Use one for each sequence, and do not
// use it from more than one goroutine at a time.
type TopKSampler struct {
	chain  Sampler
	nVocab int
	k      int
	call   *topKCall
}

// topKCall is the storage for native calls. It must be on the heap, since C reads it.
type topKCall struct {
	args       [2]uintptr
	data       TokenDataArray
	candidates []TokenData
}

//go:noinline
func newTopKCall() *topKCall {
	return new(topKCall)
}

// NewTopKSampler creates a TopKSampler for a chain. The chain can be any sampler. If it is
// not safe to filter the logits first, Sample does the same as SamplerSample.
//
// Do not add or remove samplers in the chain after this call. The caller still owns the
// chain and must free it.
func NewTopKSampler(chain Sampler, vocab Vocab) *TopKSampler {
	s := &TopKSampler{chain: chain, call: newTopKCall()}
	if chain == 0 || vocab == 0 {
		return s
	}

	s.nVocab = int(VocabNTokens(vocab))
	if k := s.chainTopK(); k <= MaxTopKLogits && k < s.nVocab {
		s.k = k
	}

	return s
}

// Filters reports whether Sample filters the logits before it runs the chain.
func (s *TopKSampler) Filters() bool {
	return s.k > 0
}

// Sample samples and accepts a token from the output at idx, like SamplerSample.
// It returns TokenNull if there are no logits at idx.
func (s *TopKSampler) Sample(ctx Context, idx int32) Token {
	if s.k == 0 || ctx == 0 || s.backendSampled(ctx, idx) {
		return SamplerSample(s.chain, ctx, idx)
	}

	ptr := s.callContext(getLogitsIthFunc, ctx, idx)
	if ptr == 0 {
		return TokenNull
	}
	logits := unsafe.Slice(*(**float32)(unsafe.Pointer(&ptr)), s.nVocab)

	c := s.call
	c.candidates = TopKLogits(logits, s.k, c.candidates)
	if len(c.candidates) == 0 {
		return SamplerSample(s.chain, ctx, idx)
	}

	s.apply(s.chain)
	if c.data.Selected < 0 || uint64(c.data.Selected) >= c.data.Size {
		return TokenNull
	}

	// A sampler can move Data, so do not index candidates here.
	token := unsafe.Slice(c.data.Data, c.data.Size)[c.data.Selected].Id

	c.args = [2]uintptr{uintptr(s.chain), uintptr(token)}
	purego.SyscallN(samplerAcceptFunc.Addr, c.args[:]...)

	return token
}

// chainTopK returns the k of the first sampler that changes the candidates,
// or 0 if that is not a top-k sampler.
func (s *TopKSampler) chainTopK() int {
	if SamplerName(s.chain) != "chain" {
		return 0
	}

	for i := range SamplerChainN(s.chain) {
		smpl := SamplerChainGet(s.chain, int32(i))
		name := SamplerName(smpl)

		// llama.cpp starts the name with ? when a sampler does nothing.
		if strings.HasPrefix(name, "?") {
			continue
		}
		if name != "top-k" {
			return 0
		}

		// There is no getter for k, so count what the sampler keeps.
		s.call.candidates = make([]TokenData, MaxTopKLogits+1)
		for j := range s.call.candidates {
			s.call.candidates[j] = TokenData{Id: Token(j), Logit: float32(-j)}
		}
		s.apply(smpl)

		return int(s.call.data.Size)
	}

	return 0
}

// backendSampled reports whether a backend sampler has already handled the output at idx.
func (s *TopKSampler) backendSampled(ctx Context, idx int32) bool {
	return Token(s.callContext(getSampledTokenIthFunc, ctx, idx)) != TokenNull ||
		s.callContext(getSampledProbsIthFunc, ctx, idx) != 0 ||
		s.callContext(getSampledLogitsIthFunc, ctx, idx) != 0
}

// apply runs a sampler on the candidates. It skips libffi, which allocates on every call.
func (s *TopKSampler) apply(smpl Sampler) {
	c := s.call
	c.data = TokenDataArray{Data: &c.candidates[0], Size: uint64(len(c.candidates)), Selected: -1}
	c.args = [2]uintptr{uintptr(smpl), uintptr(unsafe.Pointer(&c.data))}
	purego.SyscallN(samplerApplyFunc.Addr, c.args[:]...)
	runtime.KeepAlive(c)
}

func (s *TopKSampler) callContext(fn ffi.Fun, ctx Context, idx int32) uintptr {
	s.call.args = [2]uintptr{uintptr(ctx), uintptr(idx)}
	r1, _, _ := purego.SyscallN(fn.Addr, s.call.args[:]...)

	return r1
}
