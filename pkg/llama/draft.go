package llama

import (
	"fmt"
	"unsafe"

	"github.com/jupiterrider/ffi"
)

// DraftCandidate holds a token and its probability from the sampler's
// candidate list, used for sparse speculative decoding verification.
type DraftCandidate struct {
	Tok  Token
	Prob float32
}

// DraftResult holds the output of a DraftGenerate call.
type DraftResult struct {
	Tokens    []Token            // Generated draft tokens (up to nDraft)
	Dists     [][]DraftCandidate // Sparse distributions per token (non-greedy only)
	NDrafted  int                // Number of tokens successfully drafted
	FinalPast Pos                // Draft model nPast after generation
}

// DraftGenerate performs the entire auto-regressive draft token generation loop
// in a single function call. This consolidates all FFI calls (Decode, Sample,
// GetCandidates) into a tight loop, eliminating per-iteration Go overhead from
// the caller (condition checks, lazy initialization, buffer management, logging).
//
// Parameters:
//   - ctx: draft model context
//   - batch: not used, and can be nil
//   - vocab: vocabulary for EOG checking
//   - sampler: sampler to use (greedy or sampling chain)
//   - lastToken: the last accepted token (starting point)
//   - nPast: current draft model KV cache position
//   - seqIDs: sequence IDs for each token, at least one
//   - nDraft: maximum number of tokens to draft
//   - greedy: if true, skip candidate probability capture
//   - outTokens: pre-allocated output buffer for draft tokens (len >= nDraft)
//   - outDists: pre-allocated output buffer for sparse distributions (len >= nDraft, nil for greedy)
//
// Returns the number of tokens drafted, the updated nPast position, and an
// error if a token could not be added to the internal batch, for example because
// a sequence ID is out of range. Reaching the end of generation, a decode failure,
// or nDraft tokens is ordinary and reported through drafted with a nil error.
func DraftGenerate(
	ctx Context,
	_ *Batch,
	vocab Vocab,
	sampler Sampler,
	lastToken Token,
	nPast Pos,
	seqIDs []SeqId,
	nDraft int,
	greedy bool,
	outTokens []Token,
	outDists [][]DraftCandidate,
) (drafted int, finalPast Pos, err error) {
	if ctx == 0 || sampler == 0 || nDraft <= 0 {
		return 0, nPast, nil
	}

	batch, err := BatchExtInit(ctx)
	if err != nil {
		return 0, nPast, fmt.Errorf("draft batch: %w", err)
	}
	defer BatchExtFree(batch)

	var (
		sampleResult ffi.Arg
		sampleIdx    int32 = -1
		candidateIdx int32 = 0
	)

	for range nDraft {
		if err := setDraftToken(batch, lastToken, nPast, seqIDs); err != nil {
			return drafted, nPast, fmt.Errorf("draft batch: %w", err)
		}

		// Decode single token.
		if rc, err := Process(ctx, ProcessTypeDecode, batch); err != nil || rc != 0 {
			break
		}
		nPast++

		// Sample from draft model. idx=-1 means "last token in batch".
		samplerSampleFunc.Call(unsafe.Pointer(&sampleResult), unsafe.Pointer(&sampler), unsafe.Pointer(&ctx), &sampleIdx)
		token := Token(sampleResult)

		// Capture sparse candidate distributions for non-greedy mode.
		// Note: GetSampledCandidates*Ith requires a non-negative batch
		// index (0 here since the batch has exactly one token).
		if !greedy && outDists != nil {
			outDists[drafted] = outDists[drafted][:0]

			var cntResult ffi.Arg
			getSampledCandidatesCountIthFunc.Call(unsafe.Pointer(&cntResult), unsafe.Pointer(&ctx), &candidateIdx)
			cnt := int(uint32(cntResult))

			if cnt > 0 {
				var candsPtr *Token
				getSampledCandidatesIthFunc.Call(unsafe.Pointer(&candsPtr), unsafe.Pointer(&ctx), &candidateIdx)

				var probsPtr *float32
				getSampledProbsIthFunc.Call(unsafe.Pointer(&probsPtr), unsafe.Pointer(&ctx), &candidateIdx)

				if candsPtr != nil && probsPtr != nil {
					cands := unsafe.Slice(candsPtr, cnt)
					probs := unsafe.Slice(probsPtr, cnt)

					// Copy from C-backed memory into Go buffer.
					for j := range cnt {
						outDists[drafted] = append(outDists[drafted], DraftCandidate{
							Tok:  cands[j],
							Prob: probs[j],
						})
					}
				}
			}
		}

		// Check for end of generation.
		var eogResult ffi.Arg
		vocabIsEOGFunc.Call(unsafe.Pointer(&eogResult), unsafe.Pointer(&vocab), unsafe.Pointer(&token))
		if eogResult.Bool() {
			break
		}

		outTokens[drafted] = token
		drafted++
		lastToken = token
	}

	return drafted, nPast, nil
}

// setDraftToken makes token the only entry of the batch.
func setDraftToken(batch BatchExt, token Token, pos Pos, seqIDs []SeqId) error {
	if len(seqIDs) == 0 {
		return ErrBatchExtInvalidSeqID
	}
	if err := BatchExtClear(batch); err != nil {
		return err
	}
	idx, err := BatchExtAddToken(batch, seqIDs[0], token)
	if err != nil {
		return err
	}
	for _, seqID := range seqIDs[1:] {
		if err := BatchExtAddSeq(batch, idx, seqID); err != nil {
			return err
		}
	}
	if err := BatchExtSetPos(batch, idx, pos); err != nil {
		return err
	}

	return BatchExtSetOutputLogits(batch, idx, true)
}
