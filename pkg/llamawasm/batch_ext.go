//go:build js && wasm

package llamawasm

import (
	"errors"
	"fmt"
)

// BatchExt is an extended batch. The entries stay in Go until [Process]
// sends them to the module, so llama.cpp checks the embedding sizes there.
type BatchExt struct {
	b *batchExt
}

type batchExt struct {
	ctx       Context
	cap       int
	nSeqMax   int
	tokens    []Token
	pos       [][mropeSections]Pos
	posSet    []bool
	embd      [][]float32
	state     [][]float32
	needsEmbd bool
	seqs      [][]SeqId
	outputs   []int8
	order     []int32
	ordered   bool
	group     []int32
	grouped   bool
	span      []int32
	spanned   bool
	spanTypes []int32
}

// ProcessType selects how [Process] runs a [BatchExt].
type ProcessType int32

const (
	ProcessTypeEncode ProcessType = 0
	ProcessTypeDecode ProcessType = 1
)

// DecisionOrder marks the entries that a decision head (clef, vllm-decision2) reads.
// A run of entries with the same value is one span, and spans must be separated by [DecisionOrderNone].
//
// Deprecated: ABI version 16 replaces it with [PoolSpanType].
type DecisionOrder int32

const (
	DecisionOrderNone           DecisionOrder = 0
	DecisionOrderQuestionNoul   DecisionOrder = 1
	DecisionOrderQuestionChoice DecisionOrder = 2
	DecisionOrderQuestionScore  DecisionOrder = 3
	DecisionOrderOption         DecisionOrder = 4
)

// PoolSpanType is the role of a pool span, read by a decision head (clef, vllm-decision2).
// An option belongs to the last question before it.
type PoolSpanType int32

const (
	PoolSpanTypeDefault                PoolSpanType = 0
	PoolSpanTypeDecisionQuestionNoul   PoolSpanType = 1
	PoolSpanTypeDecisionQuestionChoice PoolSpanType = 2
	PoolSpanTypeDecisionQuestionScore  PoolSpanType = 3
	PoolSpanTypeDecisionOption         PoolSpanType = 4
)

// Errors reported by the [BatchExt] functions. They match the llama package errors.
var (
	// ErrBatchExtInvalidToken means the token ID was rejected.
	ErrBatchExtInvalidToken = errors.New("invalid token or embedding for batch")
	// ErrBatchExtInvalidSeqID means the sequence ID is not below the context n_seq_max.
	ErrBatchExtInvalidSeqID = errors.New("invalid sequence ID for batch")
	// ErrBatchExtRejected means the index or value was rejected.
	ErrBatchExtRejected = errors.New("batch rejected the value")

	// ErrNoBatchExt means the module predates the extended batch, which arrived in ABI version 11.
	ErrNoBatchExt = errors.New("llamawasm: this llama.cpp module has no extended batch, install a newer build")

	// ErrBatchExtNoDecisionGroup means the module predates decision groups, which arrived in ABI version 15.
	ErrBatchExtNoDecisionGroup = errors.New("llamawasm: this llama.cpp module has no decision groups, install a newer build")

	// ErrNoPoolSpan means the module predates pool spans, which arrived in ABI version 16.
	ErrNoPoolSpan = errors.New("llamawasm: this llama.cpp module has no pool spans, install a newer build")

	// ErrNoBatchExtEmbd means the module predates embeddings in an extended batch, which arrived in ABI version 14.
	ErrNoBatchExtEmbd = errors.New("llamawasm: this llama.cpp module has no embeddings in an extended batch, install a newer build")

	errInvalidBatchExt = errors.New("invalid extended batch")
)

// mropeSections is the maximum number of positions of an entry, one for each M-RoPE section.
const mropeSections = 4

// BatchExtInit creates an extended batch for the context.
// It holds up to [NBatch] entries and accepts sequence IDs below [NSeqMax].
func BatchExtInit(ctx Context) (BatchExt, error) {
	if !Loaded() {
		return BatchExt{}, ErrNotLoaded
	}
	if !has("_yzma_process") {
		return BatchExt{}, ErrNoBatchExt
	}
	n, seqs := NBatch(ctx), NSeqMax(ctx)
	if n == 0 || seqs == 0 {
		return BatchExt{}, fmt.Errorf("llamawasm: invalid context handle %d", ctx)
	}

	return BatchExt{&batchExt{ctx: ctx, cap: int(n), nSeqMax: int(seqs)}}, nil
}

// BatchExtFree does nothing. The batch belongs to Go here.
func BatchExtFree(batch BatchExt) error {
	if batch.b == nil {
		return errInvalidBatchExt
	}
	return nil
}

// BatchExtClear removes all entries from the batch.
func BatchExtClear(batch BatchExt) error {
	b := batch.b
	if b == nil {
		return errInvalidBatchExt
	}
	b.tokens, b.pos, b.posSet = b.tokens[:0], b.pos[:0], b.posSet[:0]
	b.seqs, b.outputs, b.order, b.group = b.seqs[:0], b.outputs[:0], b.order[:0], b.group[:0]
	b.span, b.spanTypes = b.span[:0], b.spanTypes[:0]
	b.embd, b.state = b.embd[:0], b.state[:0]
	b.ordered, b.grouped, b.spanned, b.needsEmbd = false, false, false, false

	return nil
}

// BatchExtAdd adds an entry with no token and no embedding, and returns its index.
// Set its position with [BatchExtSetPos] before processing the batch.
func BatchExtAdd(batch BatchExt, seqID SeqId) (int32, error) {
	b := batch.b
	if b == nil {
		return 0, errInvalidBatchExt
	}
	if idx, err := b.canAdd(seqID); err != nil {
		return idx, err
	}
	b.needsEmbd = true

	return b.add(seqID, TokenNull, nil), nil
}

// BatchExtAddToken adds a token and returns its index.
// Set its position with [BatchExtSetPos] before processing the batch.
func BatchExtAddToken(batch BatchExt, seqID SeqId, token Token) (int32, error) {
	b := batch.b
	if b == nil {
		return 0, errInvalidBatchExt
	}
	if token < 0 {
		return -2, ErrBatchExtInvalidToken
	}
	if idx, err := b.canAdd(seqID); err != nil {
		return idx, err
	}

	return b.add(seqID, token, nil), nil
}

// BatchExtAddEmbd adds a token embedding made of rows of nEmbd floats, and returns its index.
// The data is copied. Set its position with [BatchExtSetPos] before processing the batch.
func BatchExtAddEmbd(batch BatchExt, seqID SeqId, data []float32, nEmbd int) (int32, error) {
	b := batch.b
	if b == nil {
		return 0, errInvalidBatchExt
	}
	if !validEmbd(data, nEmbd) {
		return -2, ErrBatchExtInvalidToken
	}
	if idx, err := b.canAdd(seqID); err != nil {
		return idx, err
	}
	b.needsEmbd = true

	return b.add(seqID, TokenNull, append([]float32(nil), data...)), nil
}

// BatchExtSetEmbdToken sets the token embedding for the entry at idx.
// Use it after [BatchExtAddToken] to give an entry both a token ID and an embedding.
func BatchExtSetEmbdToken(batch BatchExt, idx int32, data []float32, nEmbd int) error {
	b, err := batch.entry(idx)
	if err != nil {
		return err
	}
	if !validEmbd(data, nEmbd) || b.embd[idx] != nil {
		return fmt.Errorf("%w: set token embedding at index %d", ErrBatchExtRejected, idx)
	}
	b.embd[idx] = append([]float32(nil), data...)
	b.needsEmbd = true

	return nil
}

// BatchExtSetEmbdState sets the hidden state from a previous stage for the entry at idx.
// Only a context that takes a state, such as MTP, accepts it, and [Process] reports the error otherwise.
func BatchExtSetEmbdState(batch BatchExt, idx int32, data []float32, nEmbd int) error {
	b, err := batch.entry(idx)
	if err != nil {
		return err
	}
	if !validEmbd(data, nEmbd) || b.state[idx] != nil {
		return fmt.Errorf("%w: set state embedding at index %d", ErrBatchExtRejected, idx)
	}
	b.state[idx] = append([]float32(nil), data...)
	b.needsEmbd = true

	return nil
}

// BatchExtAddSeq adds the entry at idx to another sequence at the same position.
func BatchExtAddSeq(batch BatchExt, idx int32, seqID SeqId) error {
	b, err := batch.entry(idx)
	if err != nil {
		return err
	}
	if seqID < 0 || int(seqID) >= b.nSeqMax || len(b.seqs[idx]) >= b.nSeqMax {
		return fmt.Errorf("%w: add sequence %d to index %d", ErrBatchExtRejected, seqID, idx)
	}
	b.seqs[idx] = append(b.seqs[idx], seqID)

	return nil
}

// BatchExtSetOutputEmbd sets whether output embeddings are computed for the entry at idx.
// llama.cpp currently treats this the same as [BatchExtSetOutputLogits].
func BatchExtSetOutputEmbd(batch BatchExt, idx int32, value bool) error {
	return BatchExtSetOutputLogits(batch, idx, value)
}

// BatchExtSetOutputLogits sets whether logits are computed for the entry at idx.
// llama.cpp currently treats this the same as [BatchExtSetOutputEmbd].
func BatchExtSetOutputLogits(batch BatchExt, idx int32, value bool) error {
	b, err := batch.entry(idx)
	if err != nil {
		return err
	}
	b.outputs[idx] = 0
	if value {
		b.outputs[idx] = 1
	}

	return nil
}

// BatchExtSetPos sets the position of the entry at idx.
// A token uses one position. An embedding for an M-RoPE model uses one per section, up to 4.
func BatchExtSetPos(batch BatchExt, idx int32, pos ...Pos) error {
	b, err := batch.entry(idx)
	if err != nil {
		return err
	}
	if len(pos) == 0 || len(pos) > mropeSections {
		return fmt.Errorf("%w: %d positions, want 1 to %d", ErrBatchExtRejected, len(pos), mropeSections)
	}
	b.pos[idx] = [mropeSections]Pos{}
	copy(b.pos[idx][:], pos)
	b.posSet[idx] = true

	return nil
}

// BatchExtSetDecisionOrder sets which part of a decision prompt the entry at idx belongs to.
//
// Deprecated: ABI version 16 removes it, use [BatchExtSetPoolSpan] and [BatchExtSetPoolSpanType].
func BatchExtSetDecisionOrder(batch BatchExt, idx int32, order DecisionOrder) error {
	b, err := batch.entry(idx)
	if err != nil {
		return err
	}
	if order < DecisionOrderNone || order > DecisionOrderOption {
		return fmt.Errorf("%w: set decision order at index %d", ErrBatchExtRejected, idx)
	}
	b.order[idx] = int32(order)
	b.ordered = true

	return nil
}

// BatchExtSetDecisionGroup packs questions after a shared state in one sequence, for contexts without memory only.
// Group 0 is the shared state and group k > 0 is the k-th question. It returns [ErrBatchExtNoDecisionGroup] when the module does not have it.
//
// Deprecated: ABI version 16 renames it, use [BatchExtSetAttnScope].
func BatchExtSetDecisionGroup(batch BatchExt, idx int32, group int32) error {
	return BatchExtSetAttnScope(batch, idx, group)
}

// BatchExtSetAttnScope packs entries after a shared prefix in one sequence, for contexts without memory only.
// Scope 0 is seen by all, and the full attention layers hide scope k > 0 from the other scopes.
// It returns [ErrBatchExtNoDecisionGroup] when the module does not have it.
func BatchExtSetAttnScope(batch BatchExt, idx int32, scope int32) error {
	if !has("_yzma_process_ext") {
		return ErrBatchExtNoDecisionGroup
	}
	b, err := batch.entry(idx)
	if err != nil {
		return err
	}
	if scope < 0 {
		return fmt.Errorf("%w: set attention scope at index %d", ErrBatchExtRejected, idx)
	}
	b.group[idx] = scope
	b.grouped = true

	return nil
}

// BatchExtSetPoolSpan sets the pool span of the entry at idx. Span 0 is the default and means no span.
// A span is one run of entries in one sequence, and spans cannot overlap. A batch with spans must fit in one ubatch.
// It returns [ErrNoPoolSpan] when the module does not have it.
func BatchExtSetPoolSpan(batch BatchExt, idx int32, span int32) error {
	if !has("_yzma_process_span") {
		return ErrNoPoolSpan
	}
	b, err := batch.entry(idx)
	if err != nil {
		return err
	}
	if span < 0 {
		return fmt.Errorf("%w: set pool span at index %d", ErrBatchExtRejected, idx)
	}
	b.span[idx] = span
	b.spanned = true

	return nil
}

// BatchExtSetPoolSpanType sets the type of a span, which is [PoolSpanTypeDefault] when not set.
// The span must be from 1 to [NBatch]. It returns [ErrNoPoolSpan] when the module does not have it.
func BatchExtSetPoolSpanType(batch BatchExt, span int32, typ PoolSpanType) error {
	if !has("_yzma_process_span") {
		return ErrNoPoolSpan
	}
	b := batch.b
	if b == nil {
		return errInvalidBatchExt
	}
	if span <= 0 || int(span) > b.cap || typ < PoolSpanTypeDefault || typ > PoolSpanTypeDecisionOption {
		return fmt.Errorf("%w: set type of pool span %d", ErrBatchExtRejected, span)
	}
	for len(b.spanTypes) < int(span) {
		b.spanTypes = append(b.spanTypes, 0)
	}
	b.spanTypes[span-1] = int32(typ)
	b.spanned = true

	return nil
}

// Process encodes or decodes the batch. The return values are the same as [Decode].
func Process(ctx Context, typ ProcessType, batch BatchExt) (int32, error) {
	if !Loaded() {
		return 0, ErrNotLoaded
	}
	b := batch.b
	if b == nil {
		return 0, errInvalidBatchExt
	}
	if !has("_yzma_process") {
		return 0, ErrNoBatchExt
	}
	n := len(b.tokens)
	if n == 0 {
		return 0, nil
	}
	if i := indexFalse(b.posSet); i >= 0 {
		return 0, fmt.Errorf("%w: index %d has no position", ErrBatchExtRejected, i)
	}
	if b.needsEmbd && !has("_yzma_process_embd") {
		return 0, ErrNoBatchExtEmbd
	}
	if b.grouped && !has("_yzma_process_ext") {
		return 0, ErrBatchExtNoDecisionGroup
	}
	if b.spanned && b.ordered {
		return 0, fmt.Errorf("%w: a batch has a decision order or pool spans, not both", ErrBatchExtRejected)
	}

	nSeqMax := 1
	for _, s := range b.seqs {
		nSeqMax = max(nSeqMax, len(s))
	}
	nSeq := make([]int32, n)
	seqIDs := make([]SeqId, n*nSeqMax)
	for i, s := range b.seqs {
		nSeq[i] = int32(len(s))
		copy(seqIDs[i*nSeqMax:], s)
	}

	ptr, err := tokenScratch.reserve(n * 4)
	if err != nil {
		return 0, err
	}
	writeTokens(ptr, b.tokens)

	nPos := 1
	if b.needsEmbd {
		nPos = mropeSections
	}
	pos := make([]Pos, 0, n*nPos)
	for _, p := range b.pos {
		pos = append(pos, p[:nPos]...)
	}
	posPtr, err := posScratch.reserve(len(pos) * 4)
	if err != nil {
		return 0, err
	}
	writeInt32s(posPtr, pos)

	nSeqPtr, err := nSeqScratch.reserve(n * 4)
	if err != nil {
		return 0, err
	}
	writeInt32s(nSeqPtr, nSeq)

	seqPtr, err := seqScratch.reserve(len(seqIDs) * 4)
	if err != nil {
		return 0, err
	}
	writeInt32s(seqPtr, seqIDs)

	outPtr, err := logitScratch.reserve(n)
	if err != nil {
		return 0, err
	}
	writeInt8s(outPtr, b.outputs)

	orderPtr := 0
	if b.ordered {
		if orderPtr, err = orderScratch.reserve(n * 4); err != nil {
			return 0, err
		}
		writeInt32s(orderPtr, b.order)
	}

	groupPtr := 0
	if b.grouped {
		if groupPtr, err = groupScratch.reserve(n * 4); err != nil {
			return 0, err
		}
		writeInt32s(groupPtr, b.group)
	}

	spanPtr, typesPtr := 0, 0
	if b.spanned {
		if spanPtr, err = spanScratch.reserve(n * 4); err != nil {
			return 0, err
		}
		writeInt32s(spanPtr, b.span)
		if len(b.spanTypes) > 0 {
			if typesPtr, err = spanTypeScratch.reserve(len(b.spanTypes) * 4); err != nil {
				return 0, err
			}
			writeInt32s(typesPtr, b.spanTypes)
		}
	}

	if !b.needsEmbd {
		if b.spanned {
			return callErr("_yzma_process_span", int(ctx), int(typ), ptr, posPtr, nPos, nSeqPtr, seqPtr, nSeqMax,
				outPtr, spanPtr, typesPtr, len(b.spanTypes), groupPtr, 0, 0, n)
		}
		if b.grouped {
			return callErr("_yzma_process_ext", int(ctx), int(typ), ptr, posPtr, nPos, nSeqPtr, seqPtr, nSeqMax,
				outPtr, orderPtr, groupPtr, 0, 0, n)
		}
		return callErr("_yzma_process", int(ctx), int(typ), ptr, posPtr, nSeqPtr, seqPtr, nSeqMax, outPtr, orderPtr, n)
	}

	var floats []float32
	desc := make([]int32, 0, n*4)
	for i := range n {
		for _, e := range [][]float32{b.embd[i], b.state[i]} {
			desc = append(desc, int32(len(floats)), int32(len(e)))
			floats = append(floats, e...)
		}
	}

	embdPtr := 0
	if len(floats) > 0 {
		if embdPtr, err = embdInScratch.reserve(len(floats) * 4); err != nil {
			return 0, err
		}
		writeFloats(embdPtr, floats)
	}
	descPtr, err := descScratch.reserve(len(desc) * 4)
	if err != nil {
		return 0, err
	}
	writeInt32s(descPtr, desc)

	if b.spanned {
		return callErr("_yzma_process_span", int(ctx), int(typ), ptr, posPtr, nPos, nSeqPtr, seqPtr, nSeqMax,
			outPtr, spanPtr, typesPtr, len(b.spanTypes), groupPtr, embdPtr, descPtr, n)
	}
	if b.grouped {
		return callErr("_yzma_process_ext", int(ctx), int(typ), ptr, posPtr, nPos, nSeqPtr, seqPtr, nSeqMax,
			outPtr, orderPtr, groupPtr, embdPtr, descPtr, n)
	}
	return callErr("_yzma_process_embd", int(ctx), int(typ), ptr, posPtr, nSeqPtr, seqPtr, nSeqMax, outPtr, orderPtr, embdPtr, descPtr, n)
}

// canAdd checks that the batch takes one more entry for seqID.
// It returns the llama.cpp error code with the error.
func (b *batchExt) canAdd(seqID SeqId) (int32, error) {
	if len(b.tokens) >= b.cap {
		return -1, ErrBatchFull
	}
	if seqID < 0 || int(seqID) >= b.nSeqMax {
		return -3, ErrBatchExtInvalidSeqID
	}
	return 0, nil
}

func (b *batchExt) add(seqID SeqId, token Token, embd []float32) int32 {
	b.tokens = append(b.tokens, token)
	b.pos = append(b.pos, [mropeSections]Pos{})
	b.posSet = append(b.posSet, false)
	b.seqs = append(b.seqs, []SeqId{seqID})
	b.outputs = append(b.outputs, 0)
	b.order = append(b.order, 0)
	b.group = append(b.group, 0)
	b.span = append(b.span, 0)
	b.embd = append(b.embd, embd)
	b.state = append(b.state, nil)

	return int32(len(b.tokens) - 1)
}

func validEmbd(data []float32, nEmbd int) bool {
	return nEmbd > 0 && len(data) > 0 && len(data)%nEmbd == 0
}

// entry returns the batch data when idx is an entry of the batch.
func (batch BatchExt) entry(idx int32) (*batchExt, error) {
	b := batch.b
	if b == nil {
		return nil, errInvalidBatchExt
	}
	if idx < 0 || int(idx) >= len(b.tokens) {
		return nil, fmt.Errorf("%w: index %d not in [0,%d)", ErrBatchExtRejected, idx, len(b.tokens))
	}
	return b, nil
}

func indexFalse(v []bool) int {
	for i, ok := range v {
		if !ok {
			return i
		}
	}
	return -1
}

// NSpansMax returns the most pool spans that one microbatch of the context
// accepts. It returns [ErrNoNSpansMax] for a module before ABI version 17.
func NSpansMax(ctx Context) (uint32, error) {
	if !has("_yzma_n_spans_max") {
		return 0, ErrNoNSpansMax
	}
	n, err := callErr("_yzma_n_spans_max", int(ctx))
	if err != nil {
		return 0, err
	}
	return uint32(n), nil
}
