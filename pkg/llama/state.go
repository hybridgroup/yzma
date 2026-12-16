package llama

import (
	"errors"
	"unsafe"

	"github.com/hybridgroup/yzma/pkg/loader"
	"github.com/hybridgroup/yzma/pkg/utils"
	"github.com/jupiterrider/ffi"
)

// ErrNoStateSeqCompatID means the llama.cpp library does not export llama_state_seq_compat_id.
var ErrNoStateSeqCompatID = errors.New("llama_state_seq_compat_id not found in library")

var (
	// LLAMA_API bool llama_state_save_file(
	//     struct llama_context * ctx,
	//     const char * path_session,
	//     const llama_token * tokens,
	//     size_t   n_token_count);
	stateSaveFileFunc ffi.Fun

	// LLAMA_API bool llama_state_load_file(
	//     struct llama_context * ctx,
	//               const char * path_session,
	//              llama_token * tokens_out,
	//                   size_t   n_token_capacity,
	//                   size_t * n_token_count_out);
	stateLoadFileFunc ffi.Fun

	// Returns the *actual* size in bytes of the state
	// (logits, embedding and memory)
	// Only use when saving the state, not when restoring it, otherwise the size may be too small.
	// LLAMA_API size_t llama_state_get_size(struct llama_context * ctx);
	stateGetSizeFunc ffi.Fun

	// Copies the state to the specified destination address.
	// Destination needs to have allocated enough memory.
	// Returns the number of bytes copied
	// LLAMA_API size_t llama_state_get_data(
	//         struct llama_context * ctx,
	//                      uint8_t * dst,
	//                       size_t   size);
	stateGetDataFunc ffi.Fun

	// Set the state reading from the specified address
	// Returns the number of bytes read
	// LLAMA_API size_t llama_state_set_data(
	//         struct llama_context * ctx,
	//                const uint8_t * src,
	//                       size_t   size);
	stateSetDataFunc ffi.Fun

	// Get the exact size needed to copy the state of a single sequence
	// LLAMA_API size_t llama_state_seq_get_size(
	//         struct llama_context * ctx,
	//                 llama_seq_id   seq_id);
	stateSeqGetSizeFunc ffi.Fun

	// Copy the state of a single sequence into the specified buffer
	// LLAMA_API size_t llama_state_seq_get_data(
	//         struct llama_context * ctx,
	//                      uint8_t * dst,
	//                       size_t   size,
	//                 llama_seq_id   seq_id);
	stateSeqGetDataFunc ffi.Fun

	// Copy the sequence data (originally copied with `llama_state_seq_get_data`) into the specified sequence
	// Returns:
	//  - Positive: Ok
	//  - Zero: Failed to load
	// LLAMA_API size_t llama_state_seq_set_data(
	//         struct llama_context * ctx,
	//                const uint8_t * src,
	//                       size_t   size,
	//                 llama_seq_id   dest_seq_id);
	stateSeqSetDataFunc ffi.Fun

	// LLAMA_API size_t llama_state_seq_save_file(
	//         struct llama_context * ctx,
	//                   const char * filepath,
	//                 llama_seq_id   seq_id,
	//            const llama_token * tokens,
	//                       size_t   n_token_count);
	stateSeqSaveFileFunc ffi.Fun

	// LLAMA_API size_t llama_state_seq_load_file(
	//         struct llama_context * ctx,
	//                   const char * filepath,
	//                 llama_seq_id   dest_seq_id,
	//                  llama_token * tokens_out,
	//                       size_t   n_token_capacity,
	//                       size_t * n_token_count_out);
	stateSeqLoadFileFunc ffi.Fun

	// for backwards-compat
	//#define LLAMA_STATE_SEQ_FLAGS_SWA_ONLY 1

	// work only with partial states, such as SWA KV cache or recurrent cache (e.g. Mamba)
	// #define LLAMA_STATE_SEQ_FLAGS_PARTIAL_ONLY 1

	// typedef uint32_t llama_state_seq_flags;

	// LLAMA_API size_t llama_state_seq_get_size_ext(
	//         struct llama_context * ctx,
	//                 llama_seq_id   seq_id,
	//        llama_state_seq_flags   flags);
	stateSeqGetSizeExtFunc ffi.Fun

	// LLAMA_API size_t llama_state_seq_get_data_ext(
	//         struct llama_context * ctx,
	//                      uint8_t * dst,
	//                       size_t   size,
	//                 llama_seq_id   seq_id,
	//        llama_state_seq_flags   flags);
	stateSeqGetDataExtFunc ffi.Fun

	// LLAMA_API size_t llama_state_seq_set_data_ext(
	//         struct llama_context * ctx,
	//                const uint8_t * src,
	//                       size_t   size,
	//                 llama_seq_id   dest_seq_id,
	//        llama_state_seq_flags   flags);
	stateSeqSetDataExtFunc ffi.Fun

	// LLAMA_API uint64_t llama_state_seq_compat_id(const struct llama_context * ctx);
	stateSeqCompatIDFunc ffi.Fun
	hasStateSeqCompatID  bool
)

func loadStateFuncs(lib loader.Lib) error {
	var err error

	if stateSaveFileFunc, err = lib.Prep("llama_state_save_file", &ffi.TypeUint8, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypeUint64); err != nil {
		return loadError("llama_state_save_file", err)
	}

	if stateLoadFileFunc, err = lib.Prep("llama_state_load_file", &ffi.TypeUint8, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypeUint64, &ffi.TypePointer); err != nil {
		return loadError("llama_state_load_file", err)
	}

	if stateGetSizeFunc, err = lib.Prep("llama_state_get_size", &ffi.TypeUint64, &ffi.TypePointer); err != nil {
		return loadError("llama_state_get_size", err)
	}

	if stateGetDataFunc, err = lib.Prep("llama_state_get_data", &ffi.TypeUint64, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypeUint64); err != nil {
		return loadError("llama_state_get_data", err)
	}

	if stateSetDataFunc, err = lib.Prep("llama_state_set_data", &ffi.TypeUint64, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypeUint64); err != nil {
		return loadError("llama_state_set_data", err)
	}

	if stateSeqGetSizeFunc, err = lib.Prep("llama_state_seq_get_size", &ffi.TypeUint64, &ffi.TypePointer, &ffi.TypeSint32); err != nil {
		return loadError("llama_state_seq_get_size", err)
	}

	if stateSeqGetDataFunc, err = lib.Prep("llama_state_seq_get_data", &ffi.TypeUint64, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypeUint64, &ffi.TypeSint32); err != nil {
		return loadError("llama_state_seq_get_data", err)
	}

	if stateSeqSetDataFunc, err = lib.Prep("llama_state_seq_set_data", &ffi.TypeUint64, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypeUint64, &ffi.TypeSint32); err != nil {
		return loadError("llama_state_seq_set_data", err)
	}

	if stateSeqSaveFileFunc, err = lib.Prep("llama_state_seq_save_file", &ffi.TypeUint64, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypeUint64); err != nil {
		return loadError("llama_state_seq_save_file", err)
	}

	if stateSeqLoadFileFunc, err = lib.Prep("llama_state_seq_load_file", &ffi.TypeUint64, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypeUint64, &ffi.TypePointer); err != nil {
		return loadError("llama_state_seq_load_file", err)
	}

	if stateSeqGetSizeExtFunc, err = lib.Prep("llama_state_seq_get_size_ext", &ffi.TypeUint64, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeUint32); err != nil {
		return loadError("llama_state_seq_get_size_ext", err)
	}

	if stateSeqGetDataExtFunc, err = lib.Prep("llama_state_seq_get_data_ext", &ffi.TypeUint64, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypeUint64, &ffi.TypeSint32, &ffi.TypeUint32); err != nil {
		return loadError("llama_state_seq_get_data_ext", err)
	}

	if stateSeqSetDataExtFunc, err = lib.Prep("llama_state_seq_set_data_ext", &ffi.TypeUint64, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypeUint64, &ffi.TypeSint32, &ffi.TypeUint32); err != nil {
		return loadError("llama_state_seq_set_data_ext", err)
	}

	hasStateSeqCompatID = prepStaging(lib, &stateSeqCompatIDFunc, []string{
		"llama_state_seq_compat_id",
		"_Z25llama_state_seq_compat_idPK13llama_context",
		"?llama_state_seq_compat_id@@YA_KPEBUllama_context@@@Z",
	}, &ffi.TypeUint64, &ffi.TypePointer)

	return nil
}

// StateSaveFile saves the state to a file and returns true on success.
func StateSaveFile(ctx Context, path string, tokens []Token) bool {
	if ctx == 0 {
		return false
	}
	pathPtr, err := utils.BytePtrFromString(path)
	if err != nil {
		return false
	}
	var toks *Token
	if len(tokens) > 0 {
		toks = unsafe.SliceData(tokens)
	}
	tlen := int64(len(tokens))

	var result ffi.Arg
	stateSaveFileFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), unsafe.Pointer(&pathPtr), unsafe.Pointer(&toks), &tlen)
	return result.Bool()
}

// StateLoadFile loads the state from a file into ctx and its tokens into tokensOut.
// It returns the tokens loaded and true on success, or false when tokensOut is too short.
func StateLoadFile(ctx Context, path string, tokensOut []Token) (uint64, bool) {
	if ctx == 0 {
		return 0, false
	}
	pathPtr, err := utils.BytePtrFromString(path)
	if err != nil {
		return 0, false
	}
	var toks *Token
	if len(tokensOut) > 0 {
		toks = unsafe.SliceData(tokensOut)
	}
	nTokenCapacity := uint64(len(tokensOut))
	var nTokenCount uint64
	nTokenCountOut := &nTokenCount
	var result ffi.Arg
	stateLoadFileFunc.Call(
		unsafe.Pointer(&result),
		unsafe.Pointer(&ctx),
		unsafe.Pointer(&pathPtr),
		unsafe.Pointer(&toks),
		&nTokenCapacity,
		unsafe.Pointer(&nTokenCountOut),
	)
	if !result.Bool() {
		return 0, false
	}
	return nTokenCount, true
}

// StateGetSize returns the actual size in bytes of the state (logits, embedding and memory).
// Only use when saving the state, not when restoring it.
func StateGetSize(ctx Context) uint64 {
	if ctx == 0 {
		return 0
	}
	var result ffi.Arg
	stateGetSizeFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx))
	return uint64(result)
}

// StateGetData copies the state to the specified destination address.
// Returns the number of bytes copied.
func StateGetData(ctx Context, dst []byte) uint64 {
	if ctx == 0 {
		return 0
	}
	var result ffi.Arg
	var size int64 = int64(len(dst))
	var dstPtr *byte
	if len(dst) > 0 {
		dstPtr = &dst[0]
	}
	stateGetDataFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), unsafe.Pointer(&dstPtr), &size)
	return uint64(result)
}

// StateSetData sets the state by reading from the specified address.
// Returns the number of bytes read.
func StateSetData(ctx Context, src []byte) uint64 {
	if ctx == 0 {
		return 0
	}
	var result ffi.Arg
	var size int64 = int64(len(src))
	var srcPtr *byte
	if len(src) > 0 {
		srcPtr = &src[0]
	}
	stateSetDataFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), unsafe.Pointer(&srcPtr), &size)
	return uint64(result)
}

// StateSeqGetSize returns the exact size needed to copy the state of a single sequence.
func StateSeqGetSize(ctx Context, seqId SeqId) uint64 {
	if ctx == 0 {
		return 0
	}
	var result ffi.Arg
	stateSeqGetSizeFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), &seqId)
	return uint64(result)
}

// StateSeqGetData copies the state of a single sequence into the specified buffer.
func StateSeqGetData(ctx Context, dst []byte, seqId SeqId) uint64 {
	if ctx == 0 {
		return 0
	}
	var result ffi.Arg
	size := uint64(len(dst))
	var dstPtr *byte
	if len(dst) > 0 {
		dstPtr = &dst[0]
	}
	stateSeqGetDataFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), unsafe.Pointer(&dstPtr), unsafe.Pointer(&size), &seqId)
	return uint64(result)
}

// StateSeqSetData copies the sequence data into the specified sequence.
func StateSeqSetData(ctx Context, src []byte, destSeqId SeqId) uint64 {
	if ctx == 0 {
		return 0
	}
	var result ffi.Arg
	size := uint64(len(src))
	var srcPtr *byte
	if len(src) > 0 {
		srcPtr = &src[0]
	}
	stateSeqSetDataFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), unsafe.Pointer(&srcPtr), &size, &destSeqId)
	return uint64(result)
}

// StateSeqSaveFile saves the state of a single sequence to a file.
func StateSeqSaveFile(ctx Context, filepath string, seqId SeqId, tokens []Token) uint64 {
	if ctx == 0 {
		return 0
	}
	pathPtr, err := utils.BytePtrFromString(filepath)
	if err != nil {
		return 0
	}
	var toks *Token
	if len(tokens) > 0 {
		toks = unsafe.SliceData(tokens)
	}
	tlen := uint64(len(tokens))
	var result ffi.Arg
	stateSeqSaveFileFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), unsafe.Pointer(&pathPtr), &seqId, unsafe.Pointer(&toks), &tlen)
	return uint64(result)
}

// StateSeqLoadFile loads a sequence state from a file into destSeqId and its tokens into tokensOut.
// It returns the bytes read and the tokens loaded, or 0 bytes on failure. An empty tokensOut only reads the token count.
func StateSeqLoadFile(ctx Context, filepath string, destSeqId SeqId, tokensOut []Token) (uint64, uint64) {
	if ctx == 0 {
		return 0, 0
	}
	pathPtr, err := utils.BytePtrFromString(filepath)
	if err != nil {
		return 0, 0
	}
	var toks *Token
	if len(tokensOut) > 0 {
		toks = unsafe.SliceData(tokensOut)
	}
	nTokenCapacity := uint64(len(tokensOut))
	var nTokenCount uint64
	nTokenCountOut := &nTokenCount
	var result ffi.Arg
	stateSeqLoadFileFunc.Call(
		unsafe.Pointer(&result),
		unsafe.Pointer(&ctx),
		unsafe.Pointer(&pathPtr),
		&destSeqId,
		unsafe.Pointer(&toks),
		&nTokenCapacity,
		unsafe.Pointer(&nTokenCountOut),
	)
	if result == 0 {
		return 0, 0
	}
	return uint64(result), nTokenCount
}

// StateSeqGetSizeExt returns the size needed for a sequence with flags.
func StateSeqGetSizeExt(ctx Context, seqId SeqId, flags uint32) uint64 {
	if ctx == 0 {
		return 0
	}
	var result ffi.Arg
	stateSeqGetSizeExtFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), &seqId, &flags)
	return uint64(result)
}

// StateSeqGetDataExt copies the state of a sequence with flags into the buffer.
func StateSeqGetDataExt(ctx Context, dst []byte, seqId SeqId, flags uint32) uint64 {
	if ctx == 0 {
		return 0
	}
	var result ffi.Arg
	size := uint64(len(dst))
	var dstPtr *byte
	if len(dst) > 0 {
		dstPtr = &dst[0]
	}
	stateSeqGetDataExtFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), unsafe.Pointer(&dstPtr), unsafe.Pointer(&size), &seqId, &flags)
	return uint64(result)
}

// StateSeqSetDataExt sets the state of a sequence with flags from the buffer.
func StateSeqSetDataExt(ctx Context, src []byte, destSeqId SeqId, flags uint32) uint64 {
	if ctx == 0 {
		return 0
	}
	var result ffi.Arg
	size := uint64(len(src))
	var srcPtr *byte
	if len(src) > 0 {
		srcPtr = &src[0]
	}
	stateSeqSetDataExtFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), unsafe.Pointer(&srcPtr), &size, &destSeqId, &flags)
	return uint64(result)
}

// StateSeqCompatID returns the compatibility ID for sequence state snapshots of ctx.
// It returns [ErrNoStateSeqCompatID] when the library does not have the function.
func StateSeqCompatID(ctx Context) (uint64, error) {
	if ctx == 0 {
		return 0, errInvalidContext
	}
	if !hasStateSeqCompatID {
		return 0, ErrNoStateSeqCompatID
	}
	var result ffi.Arg
	stateSeqCompatIDFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx))

	return uint64(result), nil
}
