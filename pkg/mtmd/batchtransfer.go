package mtmd

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/hybridgroup/yzma/pkg/llama"
	"github.com/hybridgroup/yzma/pkg/loader"
	"github.com/jupiterrider/ffi"
)

// ErrNoBatchTransfer is returned when libmtmd does not have the batch transfer API.
var ErrNoBatchTransfer = errors.New("mtmd_batch_transfer_output not found in library")

// DecodeRangeCallback is called after each decoded part of a chunk with the offset and
// number of its rows. Return 0 to go on, any other value stops the decode with it.
type DecodeRangeCallback func(offset, nTokens int32) int32

var (
	// MTMD_API void mtmd_batch_clear(mtmd_batch * batch);
	batchClearFunc ffi.Fun

	// MTMD_API int32_t mtmd_batch_transfer_output(mtmd_batch * batch,
	//                                             const mtmd_input_chunk * chunk,
	//                                             struct llama_batch_ext * dst,
	//                                             llama_seq_id seq_id,
	//                                             llama_pos pos,
	//                                             int32_t offset,
	//                                             int32_t n_tokens);
	batchTransferOutputFunc ffi.Fun

	// MTMD_API int32_t mtmd_helper_decode_batch_chunk(mtmd_context * ctx,
	//                                                 struct llama_context * lctx,
	//                                                 const mtmd_input_chunk * chunk,
	//                                                 mtmd_batch * batch,
	//                                                 llama_pos n_past,
	//                                                 llama_seq_id seq_id,
	//                                                 int32_t n_batch,
	//                                                 llama_pos * new_n_past,
	//                                                 mtmd_helper_post_decode_range_callback callback,
	//                                                 void * user_data);
	helperDecodeBatchChunkFunc ffi.Fun

	hasBatchTransfer bool
)

func loadBatchTransferFuncs(lib loader.Lib) error {
	var err error

	// Older libraries do not have the batch transfer API, so it is optional.
	hasBatchTransfer = false

	if batchClearFunc, err = lib.Prep("mtmd_batch_clear", &ffi.TypeVoid, &ffi.TypePointer); err != nil {
		return nil
	}

	if batchTransferOutputFunc, err = lib.Prep("mtmd_batch_transfer_output", &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer,
		&ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypeSint32); err != nil {
		return nil
	}

	if helperDecodeBatchChunkFunc, err = lib.Prep("mtmd_helper_decode_batch_chunk", &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer,
		&ffi.TypePointer, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer); err != nil {
		return nil
	}

	hasBatchTransfer = true

	return nil
}

// HasBatchTransfer reports whether the library has BatchClear, BatchTransferOutput and HelperDecodeBatchChunk.
func HasBatchTransfer() bool {
	return hasBatchTransfer
}

// BatchClear removes all chunks and the encoded output from the batch, so it can be reused.
func BatchClear(batch Batch) error {
	if !hasBatchTransfer {
		return ErrNoBatchTransfer
	}
	if batch == 0 {
		return errors.New("invalid batch handle")
	}
	batchClearFunc.Call(nil, unsafe.Pointer(&batch))
	return nil
}

// BatchTransferOutput adds nTokens encoded rows of chunk, starting at offset, to dst with their positions.
// pos is the position of the whole chunk, even when offset is not 0.
// It returns the index in dst of the first row. On error dst is not changed.
func BatchTransferOutput(batch Batch, chunk InputChunk, dst llama.BatchExt, seqID llama.SeqId, pos llama.Pos, offset, nTokens int32) (int32, error) {
	if !hasBatchTransfer {
		return 0, ErrNoBatchTransfer
	}
	if batch == 0 || chunk == 0 || dst == 0 {
		return 0, errors.New("invalid batch, chunk or destination handle")
	}

	var result ffi.Arg
	batchTransferOutputFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&batch), unsafe.Pointer(&chunk), unsafe.Pointer(&dst),
		&seqID, &pos, &offset, &nTokens)

	if first := int32(result); first < 0 {
		return 0, fmt.Errorf("mtmd_batch_transfer_output failed: %d", first)
	}
	return int32(result), nil
}

// HelperDecodeBatchChunk decodes a chunk that batch has encoded, in parts of at most nBatch rows.
// newNPast is set to the position after the chunk. callback may be nil.
// It returns 0 on success, a negative value for bad arguments, or the error of the decode or of callback.
func HelperDecodeBatchChunk(ctx Context, lctx llama.Context, chunk InputChunk, batch Batch, nPast llama.Pos, seqID llama.SeqId,
	nBatch int32, newNPast *llama.Pos, callback DecodeRangeCallback) int32 {
	if !hasBatchTransfer || ctx == 0 || lctx == 0 || chunk == 0 || batch == 0 || nBatch <= 0 {
		return -1
	}
	if newNPast == nil {
		newNPast = new(llama.Pos)
	}

	var code, userData uintptr
	if callback != nil {
		decodeRangeOnce.Do(initDecodeRangeCallback)
		userData = uintptr(decodeRangeNext.Add(1))
		decodeRangeCallbacks.Store(userData, callback)
		defer decodeRangeCallbacks.Delete(userData)
		code = uintptr(decodeRangeCode)
	}

	var result ffi.Arg
	helperDecodeBatchChunkFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), unsafe.Pointer(&lctx), unsafe.Pointer(&chunk),
		unsafe.Pointer(&batch), &nPast, &seqID, &nBatch, unsafe.Pointer(&newNPast), unsafe.Pointer(&code), unsafe.Pointer(&userData))

	return int32(result)
}

// One closure serves every decode, since closures cost a slot each. user_data picks the Go callback.
var (
	decodeRangeOnce      sync.Once
	decodeRangeCode      unsafe.Pointer
	decodeRangeNext      atomic.Uintptr
	decodeRangeCallbacks sync.Map // user_data to DecodeRangeCallback
)

func initDecodeRangeCallback() {
	fn := ffi.NewCallback(func(cif *ffi.Cif, ret unsafe.Pointer, args *unsafe.Pointer, _ unsafe.Pointer) uintptr {
		if args == nil || ret == nil {
			return 0
		}

		arg := unsafe.Slice(args, cif.NArgs)
		offset := *(*int32)(arg[0])
		nTokens := *(*int32)(arg[1])
		key := *(*uintptr)(arg[2])

		status := int32(-1)
		if v, ok := decodeRangeCallbacks.Load(key); ok {
			status = v.(DecodeRangeCallback)(offset, nTokens)
		}
		*(*ffi.Arg)(ret) = ffi.Arg(int64(status))
		return 0
	})

	cif := new(ffi.Cif)
	if status := ffi.PrepCif(cif, ffi.DefaultAbi, 3, &ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypePointer); status != ffi.OK {
		panic(status)
	}

	closure := ffi.ClosureAlloc(sizeOfClosure, &decodeRangeCode)
	if closure == nil {
		panic("mtmd: could not allocate the decode range callback")
	}
	if status := ffi.PrepClosureLoc(closure, cif, fn, nil, decodeRangeCode); status != ffi.OK {
		panic(status)
	}
}
