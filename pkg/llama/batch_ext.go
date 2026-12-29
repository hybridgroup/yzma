package llama

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/hybridgroup/yzma/pkg/loader"
	"github.com/jupiterrider/ffi"
)

// BatchExt is a handle to a llama.cpp extended batch.
type BatchExt uintptr

// ProcessType selects how [Process] runs a [BatchExt].
type ProcessType int32

const (
	ProcessTypeEncode ProcessType = 0
	ProcessTypeDecode ProcessType = 1
)

// DecisionOrder marks the entries that a decision head (clef, vllm-decision2) reads.
// A run of entries with the same value is one span, and spans must be separated by [DecisionOrderNone].
//
// Deprecated: llama.cpp b12921 replaces it with [PoolSpanType].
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

// mropeSections is GGML_MROPE_SECTIONS, the most positions llama.cpp reads for one entry.
const mropeSections = 4

// Errors reported by the [BatchExt] functions.
var (
	// ErrBatchExtInvalidToken means the token ID or embedding was rejected.
	ErrBatchExtInvalidToken = errors.New("invalid token or embedding for batch")
	// ErrBatchExtInvalidSeqID means the sequence ID is not below the context n_seq_max.
	ErrBatchExtInvalidSeqID = errors.New("invalid sequence ID for batch")
	// ErrBatchExtRejected means llama.cpp rejected the index or value.
	ErrBatchExtRejected = errors.New("batch rejected the value")
	// ErrBatchExtNoDecisionOrder means the llama.cpp library does not export llama_batch_ext_set_decision_order.
	ErrBatchExtNoDecisionOrder = errors.New("llama_batch_ext_set_decision_order not found in library")
	// ErrBatchExtNoDecisionGroup means the llama.cpp library does not export llama_batch_ext_set_decision_group.
	ErrBatchExtNoDecisionGroup = errors.New("llama_batch_ext_set_decision_group not found in library")
	// ErrBatchExtNoPoolSpan means the llama.cpp library does not export the pool span functions.
	ErrBatchExtNoPoolSpan = errors.New("llama_batch_ext_set_pool_span not found in library")
	// ErrBatchExtNoAttnScope means the llama.cpp library does not export llama_batch_ext_set_attn_scope.
	ErrBatchExtNoAttnScope = errors.New("llama_batch_ext_set_attn_scope not found in library")
	// ErrNoNSpansMax means the llama.cpp library does not export llama_n_spans_max.
	ErrNoNSpansMax = errors.New("llama_n_spans_max not found in library")

	errInvalidBatchExt = errors.New("invalid extended batch")
)

var (
	// ffiTypeEmbd represents the C struct llama_embd
	ffiTypeEmbd = ffi.NewType(&ffi.TypePointer, &ffiTypeSize, &ffiTypeSize)
)

// embd mirrors the C struct llama_embd.
type embd struct {
	data  *float32
	nRows uint64
	nEmbd uint64
}

var (
	// LLAMA_API struct llama_batch_ext * llama_batch_ext_init (struct llama_context * ctx);
	batchExtInitFunc ffi.Fun

	// LLAMA_API void llama_batch_ext_free (struct llama_batch_ext * batch);
	batchExtFreeFunc ffi.Fun

	// LLAMA_API void llama_batch_ext_clear(struct llama_batch_ext * batch);
	batchExtClearFunc ffi.Fun

	// LLAMA_API int32_t llama_batch_ext_add(struct llama_batch_ext * batch, llama_seq_id seq_id);
	batchExtAddFunc ffi.Fun

	// LLAMA_API int32_t llama_batch_ext_add_token(struct llama_batch_ext * batch, llama_seq_id seq_id, llama_token id);
	batchExtAddTokenFunc ffi.Fun

	// LLAMA_API int32_t llama_batch_ext_add_embd (struct llama_batch_ext * batch, llama_seq_id seq_id, struct llama_embd embd);
	batchExtAddEmbdFunc ffi.Fun

	// LLAMA_API int32_t llama_batch_ext_add_embd_row(struct llama_batch_ext * batch, llama_seq_id seq_id, int32_t row);
	batchExtAddEmbdRowFunc ffi.Fun

	// LLAMA_API bool llama_batch_ext_add_seq(struct llama_batch_ext * batch, int32_t idx, llama_seq_id seq_id);
	batchExtAddSeqFunc ffi.Fun

	// LLAMA_API bool llama_batch_ext_set_embd_token(struct llama_batch_ext * batch, int32_t idx, struct llama_embd embd);
	batchExtSetEmbdTokenFunc ffi.Fun

	// LLAMA_API bool llama_batch_ext_set_embd_state(struct llama_batch_ext * batch, int32_t idx, struct llama_embd embd);
	batchExtSetEmbdStateFunc ffi.Fun

	// LLAMA_API bool llama_batch_ext_set_output_embd(struct llama_batch_ext * batch, int32_t idx, bool value);
	batchExtSetOutputEmbdFunc ffi.Fun

	// LLAMA_API bool llama_batch_ext_set_output_logits(struct llama_batch_ext * batch, int32_t idx, bool value);
	batchExtSetOutputLogitsFunc ffi.Fun

	// LLAMA_API bool llama_batch_ext_set_pos(struct llama_batch_ext * batch, int32_t idx, const llama_pos * pos);
	batchExtSetPosFunc ffi.Fun

	// LLAMA_API bool llama_batch_ext_set_decision_order(struct llama_batch_ext * batch, int32_t idx, enum llama_decision_order order);
	batchExtSetDecisionOrderFunc ffi.Fun
	hasBatchExtSetDecisionOrder  bool

	// LLAMA_API bool llama_batch_ext_set_decision_group(struct llama_batch_ext * batch, int32_t idx, int32_t group);
	batchExtSetDecisionGroupFunc ffi.Fun
	hasBatchExtSetDecisionGroup  bool

	// LLAMA_API bool llama_batch_ext_set_pool_span(struct llama_batch_ext * batch, int32_t idx, int32_t span);
	batchExtSetPoolSpanFunc ffi.Fun

	// LLAMA_API bool llama_batch_ext_set_pool_span_type(struct llama_batch_ext * batch, int32_t span, enum llama_pool_span_type type);
	batchExtSetPoolSpanTypeFunc ffi.Fun

	// LLAMA_API float * llama_get_embeddings_pool_span(struct llama_context * ctx, int32_t span);
	getEmbeddingsPoolSpanFunc ffi.Fun
	hasPoolSpan               bool

	// LLAMA_API uint32_t llama_n_spans_max(const struct llama_context * ctx);
	nSpansMaxFunc ffi.Fun
	hasNSpansMax  bool

	// LLAMA_API bool llama_batch_ext_set_attn_scope(struct llama_batch_ext * batch, int32_t idx, int32_t scope);
	batchExtSetAttnScopeFunc ffi.Fun
	hasBatchExtSetAttnScope  bool

	// LLAMA_API int32_t llama_process(struct llama_context * ctx, enum llama_process_type type, struct llama_batch_ext * batch);
	processFunc ffi.Fun
)

func loadBatchExtFuncs(lib loader.Lib) error {
	var err error

	if batchExtInitFunc, err = lib.Prep("llama_batch_ext_init", &ffi.TypePointer, &ffi.TypePointer); err != nil {
		return loadError("llama_batch_ext_init", err)
	}

	if batchExtFreeFunc, err = lib.Prep("llama_batch_ext_free", &ffi.TypeVoid, &ffi.TypePointer); err != nil {
		return loadError("llama_batch_ext_free", err)
	}

	if batchExtClearFunc, err = lib.Prep("llama_batch_ext_clear", &ffi.TypeVoid, &ffi.TypePointer); err != nil {
		return loadError("llama_batch_ext_clear", err)
	}

	if batchExtAddFunc, err = lib.Prep("llama_batch_ext_add", &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypeSint32); err != nil {
		return loadError("llama_batch_ext_add", err)
	}

	if batchExtAddTokenFunc, err = lib.Prep("llama_batch_ext_add_token", &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeSint32); err != nil {
		return loadError("llama_batch_ext_add_token", err)
	}

	if batchExtAddEmbdFunc, err = lib.Prep("llama_batch_ext_add_embd", &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypeSint32, &ffiTypeEmbd); err != nil {
		return loadError("llama_batch_ext_add_embd", err)
	}

	if batchExtAddEmbdRowFunc, err = lib.Prep("llama_batch_ext_add_embd_row", &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeSint32); err != nil {
		return loadError("llama_batch_ext_add_embd_row", err)
	}

	if batchExtAddSeqFunc, err = lib.Prep("llama_batch_ext_add_seq", &ffi.TypeUint8, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeSint32); err != nil {
		return loadError("llama_batch_ext_add_seq", err)
	}

	if batchExtSetEmbdTokenFunc, err = lib.Prep("llama_batch_ext_set_embd_token", &ffi.TypeUint8, &ffi.TypePointer, &ffi.TypeSint32, &ffiTypeEmbd); err != nil {
		return loadError("llama_batch_ext_set_embd_token", err)
	}

	if batchExtSetEmbdStateFunc, err = lib.Prep("llama_batch_ext_set_embd_state", &ffi.TypeUint8, &ffi.TypePointer, &ffi.TypeSint32, &ffiTypeEmbd); err != nil {
		return loadError("llama_batch_ext_set_embd_state", err)
	}

	if batchExtSetOutputEmbdFunc, err = lib.Prep("llama_batch_ext_set_output_embd", &ffi.TypeUint8, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeUint8); err != nil {
		return loadError("llama_batch_ext_set_output_embd", err)
	}

	if batchExtSetOutputLogitsFunc, err = lib.Prep("llama_batch_ext_set_output_logits", &ffi.TypeUint8, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeUint8); err != nil {
		return loadError("llama_batch_ext_set_output_logits", err)
	}

	if batchExtSetPosFunc, err = lib.Prep("llama_batch_ext_set_pos", &ffi.TypeUint8, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_batch_ext_set_pos", err)
	}

	// The staging header has no C linkage, so also try the C++ names.
	for _, name := range []string{
		"llama_batch_ext_set_decision_order",
		"_Z34llama_batch_ext_set_decision_orderP15llama_batch_exti20llama_decision_order",
		"?llama_batch_ext_set_decision_order@@YA_NPEAUllama_batch_ext@@HW4llama_decision_order@@@Z",
	} {
		if batchExtSetDecisionOrderFunc, err = lib.Prep(name, &ffi.TypeUint8, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeSint32); err == nil {
			hasBatchExtSetDecisionOrder = true
			break
		}
	}

	for _, name := range []string{
		"llama_batch_ext_set_decision_group",
		"_Z34llama_batch_ext_set_decision_groupP15llama_batch_extii",
		"?llama_batch_ext_set_decision_group@@YA_NPEAUllama_batch_ext@@HH@Z",
	} {
		if batchExtSetDecisionGroupFunc, err = lib.Prep(name, &ffi.TypeUint8, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeSint32); err == nil {
			hasBatchExtSetDecisionGroup = true
			break
		}
	}

	hasPoolSpan = prepStaging(lib, &batchExtSetPoolSpanFunc, []string{
		"llama_batch_ext_set_pool_span",
		"_Z29llama_batch_ext_set_pool_spanP15llama_batch_extii",
		"?llama_batch_ext_set_pool_span@@YA_NPEAUllama_batch_ext@@HH@Z",
	}, &ffi.TypeUint8, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeSint32) &&
		prepStaging(lib, &batchExtSetPoolSpanTypeFunc, []string{
			"llama_batch_ext_set_pool_span_type",
			"_Z34llama_batch_ext_set_pool_span_typeP15llama_batch_exti20llama_pool_span_type",
			"?llama_batch_ext_set_pool_span_type@@YA_NPEAUllama_batch_ext@@HW4llama_pool_span_type@@@Z",
		}, &ffi.TypeUint8, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeSint32) &&
		prepStaging(lib, &getEmbeddingsPoolSpanFunc, []string{
			"llama_get_embeddings_pool_span",
			"_Z30llama_get_embeddings_pool_spanP13llama_contexti",
			"?llama_get_embeddings_pool_span@@YAPEAMPEAUllama_context@@H@Z",
		}, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypeSint32)

	hasNSpansMax = prepStaging(lib, &nSpansMaxFunc, []string{
		"llama_n_spans_max",
		"_Z17llama_n_spans_maxPK13llama_context",
		"?llama_n_spans_max@@YAIPEBUllama_context@@@Z",
	}, &ffi.TypeUint32, &ffi.TypePointer)

	hasBatchExtSetAttnScope = prepStaging(lib, &batchExtSetAttnScopeFunc, []string{
		"llama_batch_ext_set_attn_scope",
		"_Z30llama_batch_ext_set_attn_scopeP15llama_batch_extii",
		"?llama_batch_ext_set_attn_scope@@YA_NPEAUllama_batch_ext@@HH@Z",
	}, &ffi.TypeUint8, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeSint32)

	if processFunc, err = lib.Prep("llama_process", &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_process", err)
	}

	return nil
}

// BatchExtInit creates an extended batch for the context.
// It holds up to [NBatch] entries and accepts sequence IDs below [NSeqMax].
// The batch has to be freed with [BatchExtFree].
func BatchExtInit(ctx Context) (BatchExt, error) {
	if ctx == 0 {
		return 0, errInvalidContext
	}
	var batch BatchExt
	batchExtInitFunc.Call(unsafe.Pointer(&batch), unsafe.Pointer(&ctx))
	if batch == 0 {
		return 0, errInvalidBatchExt
	}

	return batch, nil
}

// BatchExtFree frees a batch created with [BatchExtInit].
func BatchExtFree(batch BatchExt) error {
	if batch == 0 {
		return errInvalidBatchExt
	}
	batchExtFreeFunc.Call(nil, unsafe.Pointer(&batch))

	return nil
}

// BatchExtClear removes all entries from the batch.
func BatchExtClear(batch BatchExt) error {
	if batch == 0 {
		return errInvalidBatchExt
	}
	callBatchExt(batchExtClearFunc, batch)

	return nil
}

// BatchExtAdd adds an entry with no token and no embedding, and returns its index.
// Set its position with [BatchExtSetPos] before processing the batch.
func BatchExtAdd(batch BatchExt, seqID SeqId) (int32, error) {
	if batch == 0 {
		return 0, errInvalidBatchExt
	}
	result := callBatchExt(batchExtAddFunc, batch, int32(seqID))

	return addResult(int32(result))
}

// BatchExtAddToken adds a token and returns its index.
// Set its position with [BatchExtSetPos] before processing the batch.
func BatchExtAddToken(batch BatchExt, seqID SeqId, token Token) (int32, error) {
	if batch == 0 {
		return 0, errInvalidBatchExt
	}
	result := callBatchExt(batchExtAddTokenFunc, batch, int32(seqID), int32(token))

	return addResult(int32(result))
}

// BatchExtAddEmbd adds a token embedding made of rows of nEmbd floats, and returns its index.
// llama.cpp copies the data. Set its position with [BatchExtSetPos] before processing the batch.
func BatchExtAddEmbd(batch BatchExt, seqID SeqId, data []float32, nEmbd int) (int32, error) {
	if batch == 0 {
		return 0, errInvalidBatchExt
	}
	e, err := newEmbd(data, nEmbd)
	if err != nil {
		return 0, err
	}
	var result ffi.Arg
	batchExtAddEmbdFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&batch), &seqID, unsafe.Pointer(&e))
	runtime.KeepAlive(data)

	return addResult(int32(result))
}

// BatchExtAddEmbdRow adds an entry whose embedding is that row of the layer input device buffer of the other context, and returns its index.
// All entries of the batch must be of this kind. Check [SupportsEmbdRow] first and set positions with [BatchExtSetPos].
func BatchExtAddEmbdRow(batch BatchExt, seqID SeqId, row int32) (int32, error) {
	if batch == 0 {
		return 0, errInvalidBatchExt
	}
	result := callBatchExt(batchExtAddEmbdRowFunc, batch, int32(seqID), row)

	return addResult(int32(result))
}

// BatchExtAddSeq adds the entry at idx to another sequence at the same position.
// Call it before the other BatchExtSet functions for that entry.
func BatchExtAddSeq(batch BatchExt, idx int32, seqID SeqId) error {
	if batch == 0 {
		return errInvalidBatchExt
	}
	result := callBatchExt(batchExtAddSeqFunc, batch, idx, int32(seqID))

	return setResult(result, "add sequence %d to index %d", int32(seqID), idx)
}

// BatchExtSetEmbdToken sets the token embedding for the entry at idx.
// Use it after [BatchExtAddToken] to give an entry both a token ID and an embedding.
func BatchExtSetEmbdToken(batch BatchExt, idx int32, data []float32, nEmbd int) error {
	if batch == 0 {
		return errInvalidBatchExt
	}
	e, err := newEmbd(data, nEmbd)
	if err != nil {
		return err
	}
	var result ffi.Arg
	batchExtSetEmbdTokenFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&batch), &idx, unsafe.Pointer(&e))
	runtime.KeepAlive(data)

	return setResult(result, "set token embedding at index %d", idx)
}

// BatchExtSetEmbdState sets the hidden state from a previous stage for the entry at idx.
// llama.cpp does not implement it yet, so it always returns [ErrBatchExtRejected].
func BatchExtSetEmbdState(batch BatchExt, idx int32, data []float32, nEmbd int) error {
	if batch == 0 {
		return errInvalidBatchExt
	}
	e, err := newEmbd(data, nEmbd)
	if err != nil {
		return err
	}
	var result ffi.Arg
	batchExtSetEmbdStateFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&batch), &idx, unsafe.Pointer(&e))
	runtime.KeepAlive(data)

	return setResult(result, "set state embedding at index %d", idx)
}

// BatchExtSetOutputEmbd sets whether output embeddings are computed for the entry at idx.
// llama.cpp currently treats this the same as [BatchExtSetOutputLogits].
func BatchExtSetOutputEmbd(batch BatchExt, idx int32, value bool) error {
	if batch == 0 {
		return errInvalidBatchExt
	}
	result := callBatchExt(batchExtSetOutputEmbdFunc, batch, idx, boolArg(value))

	return setResult(result, "set output embedding at index %d", idx)
}

// BatchExtSetOutputLogits sets whether logits are computed for the entry at idx.
// llama.cpp currently treats this the same as [BatchExtSetOutputEmbd].
func BatchExtSetOutputLogits(batch BatchExt, idx int32, value bool) error {
	if batch == 0 {
		return errInvalidBatchExt
	}
	result := callBatchExt(batchExtSetOutputLogitsFunc, batch, idx, boolArg(value))

	return setResult(result, "set output logits at index %d", idx)
}

// BatchExtSetPos sets the position of the entry at idx.
// A token uses one position. An embedding for an M-RoPE model uses one per section, up to 4.
func BatchExtSetPos(batch BatchExt, idx int32, pos ...Pos) error {
	if batch == 0 {
		return errInvalidBatchExt
	}
	if len(pos) == 0 || len(pos) > mropeSections {
		return fmt.Errorf("%w: %d positions, want 1 to %d", ErrBatchExtRejected, len(pos), mropeSections)
	}

	// llama.cpp reads as many positions as the entry needs, so pad to the maximum.
	c := batchExtCalls.Get().(*batchExtCall)
	c.pos = [mropeSections]Pos{}
	copy(c.pos[:], pos)
	c.args = [3]uintptr{uintptr(batch), uintptr(idx), uintptr(unsafe.Pointer(&c.pos[0]))}
	r1, _, _ := purego.SyscallN(batchExtSetPosFunc.Addr, c.args[:]...)
	batchExtCalls.Put(c)
	result := ffi.Arg(r1)

	return setResult(result, "set position at index %d", idx)
}

// BatchExtSetDecisionOrder sets which part of a joint decision prompt the entry at idx belongs to.
// It returns [ErrBatchExtNoDecisionOrder] when the library does not have the function.
//
// Deprecated: llama.cpp b12921 removes it, use [BatchExtSetPoolSpan] and [BatchExtSetPoolSpanType].
func BatchExtSetDecisionOrder(batch BatchExt, idx int32, order DecisionOrder) error {
	if batch == 0 {
		return errInvalidBatchExt
	}
	if !hasBatchExtSetDecisionOrder {
		return ErrBatchExtNoDecisionOrder
	}
	result := callBatchExt(batchExtSetDecisionOrderFunc, batch, idx, int32(order))

	return setResult(result, "set decision order at index %d", idx)
}

// BatchExtSetDecisionGroup packs questions after a shared state in one sequence, for contexts without memory only.
// Group 0 is the shared state and group k > 0 is the k-th question. It returns [ErrBatchExtNoDecisionGroup] when the library does not have the function.
//
// Deprecated: llama.cpp b12921 renames it, use [BatchExtSetAttnScope].
func BatchExtSetDecisionGroup(batch BatchExt, idx int32, group int32) error {
	if batch == 0 {
		return errInvalidBatchExt
	}
	if !hasBatchExtSetDecisionGroup {
		return ErrBatchExtNoDecisionGroup
	}
	result := callBatchExt(batchExtSetDecisionGroupFunc, batch, idx, group)

	return setResult(result, "set decision group at index %d", idx)
}

// BatchExtSetPoolSpan sets the pool span of the entry at idx. Span 0 is the default and means no span.
// A span is one run of entries in one sequence, and spans cannot overlap. A batch with spans must fit in one ubatch.
// It returns [ErrBatchExtNoPoolSpan] when the library does not have the function.
func BatchExtSetPoolSpan(batch BatchExt, idx int32, span int32) error {
	if batch == 0 {
		return errInvalidBatchExt
	}
	if !hasPoolSpan {
		return ErrBatchExtNoPoolSpan
	}
	result := callBatchExt(batchExtSetPoolSpanFunc, batch, idx, span)

	return setResult(result, "set pool span at index %d", idx)
}

// BatchExtSetPoolSpanType sets the type of a span, which is [PoolSpanTypeDefault] when not set.
// It returns [ErrBatchExtNoPoolSpan] when the library does not have the function.
func BatchExtSetPoolSpanType(batch BatchExt, span int32, typ PoolSpanType) error {
	if batch == 0 {
		return errInvalidBatchExt
	}
	if !hasPoolSpan {
		return ErrBatchExtNoPoolSpan
	}
	result := callBatchExt(batchExtSetPoolSpanTypeFunc, batch, span, int32(typ))

	return setResult(result, "set type of pool span %d", span)
}

// BatchExtSetAttnScope packs entries after a shared prefix in one sequence, for contexts without memory only.
// Scope 0 is seen by all, and the full attention layers hide scope k > 0 from the other scopes.
// It returns [ErrBatchExtNoAttnScope] when the library does not have the function.
func BatchExtSetAttnScope(batch BatchExt, idx int32, scope int32) error {
	if batch == 0 {
		return errInvalidBatchExt
	}
	if !hasBatchExtSetAttnScope {
		return ErrBatchExtNoAttnScope
	}
	result := callBatchExt(batchExtSetAttnScopeFunc, batch, idx, scope)

	return setResult(result, "set attention scope at index %d", idx)
}

// GetEmbeddingsPoolSpan returns n values of the result of a span of the last batch, or nil if it has none.
// An option span of a decision head has 1 score, and other spans have the pooled embedding.
// It returns [ErrBatchExtNoPoolSpan] when the library does not have the function.
func GetEmbeddingsPoolSpan(ctx Context, span int32, n int32) ([]float32, error) {
	if ctx == 0 {
		return nil, errInvalidContext
	}
	if !hasPoolSpan {
		return nil, ErrBatchExtNoPoolSpan
	}
	var result *float32
	getEmbeddingsPoolSpanFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), &span)
	if result == nil || n <= 0 {
		return nil, nil
	}

	return unsafe.Slice(result, n), nil
}

// NSpansMax returns the most pool spans that one microbatch of the context accepts.
// It returns [ErrNoNSpansMax] when the library does not have the function.
func NSpansMax(ctx Context) (uint32, error) {
	if ctx == 0 {
		return 0, errInvalidContext
	}
	if !hasNSpansMax {
		return 0, ErrNoNSpansMax
	}
	var result ffi.Arg
	nSpansMaxFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx))

	return uint32(result), nil
}

// Process encodes or decodes the batch. The return values are the same as [Decode].
func Process(ctx Context, typ ProcessType, batch BatchExt) (int32, error) {
	if ctx == 0 {
		return 0, errInvalidContext
	}
	if batch == 0 {
		return 0, errInvalidBatchExt
	}
	var result ffi.Arg
	processFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), &typ, unsafe.Pointer(&batch))

	return int32(result), nil
}

// batchExtCall is reusable storage for one native call.
type batchExtCall struct {
	args [3]uintptr
	pos  [mropeSections]Pos
}

var batchExtCalls = sync.Pool{New: func() any { return new(batchExtCall) }}

// callBatchExt calls a function that takes the batch and up to 2 integers.
// It skips libffi, which allocates on every call.
func callBatchExt(fn ffi.Fun, batch BatchExt, values ...int32) ffi.Arg {
	c := batchExtCalls.Get().(*batchExtCall)
	c.args[0] = uintptr(batch)
	for i, v := range values {
		c.args[i+1] = uintptr(v)
	}
	r1, _, _ := purego.SyscallN(fn.Addr, c.args[:len(values)+1]...)
	batchExtCalls.Put(c)

	return ffi.Arg(r1)
}

func boolArg(value bool) int32 {
	if value {
		return 1
	}
	return 0
}

// prepStaging loads the first of names that the library has. The staging header has no C linkage,
// so names also holds the C++ names.
func prepStaging(lib loader.Lib, fn *ffi.Fun, names []string, ret *ffi.Type, args ...*ffi.Type) bool {
	for _, name := range names {
		f, err := lib.Prep(name, ret, args...)
		if err == nil {
			*fn = f
			return true
		}
	}
	return false
}

func newEmbd(data []float32, nEmbd int) (embd, error) {
	if nEmbd <= 0 || len(data) == 0 || len(data)%nEmbd != 0 {
		return embd{}, fmt.Errorf("%w: %d floats in rows of %d", ErrBatchExtInvalidToken, len(data), nEmbd)
	}

	return embd{data: unsafe.SliceData(data), nRows: uint64(len(data) / nEmbd), nEmbd: uint64(nEmbd)}, nil
}

func addResult(idx int32) (int32, error) {
	switch {
	case idx >= 0:
		return idx, nil
	case idx == -1:
		return idx, ErrBatchFull
	case idx == -2:
		return idx, ErrBatchExtInvalidToken
	case idx == -3:
		return idx, ErrBatchExtInvalidSeqID
	}

	return idx, fmt.Errorf("%w: code %d", ErrBatchExtRejected, idx)
}

// setResult takes int32 values so that they are only boxed for an error.
func setResult(result ffi.Arg, format string, values ...int32) error {
	if result.Bool() {
		return nil
	}

	args := []any{ErrBatchExtRejected}
	for _, v := range values {
		args = append(args, v)
	}

	return fmt.Errorf("%w: "+format, args...)
}
