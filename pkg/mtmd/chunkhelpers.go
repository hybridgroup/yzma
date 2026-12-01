package mtmd

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/hybridgroup/yzma/pkg/llama"
	"github.com/hybridgroup/yzma/pkg/loader"
	"github.com/jupiterrider/ffi"
)

var (
	// MTMD_API mtmd_input_chunk * mtmd_input_chunk_get_placeholder(const mtmd_input_chunk * chunk);
	inputChunkGetPlaceholderFunc ffi.Fun

	// MTMD_API int32_t mtmd_input_chunk_save(const mtmd_input_chunk * chunk, char * out_buf, size_t out_len, size_t * expected_out_len);
	inputChunkSaveFunc ffi.Fun

	// MTMD_API mtmd_input_chunk * mtmd_input_chunk_load(const char * buf, size_t len);
	inputChunkLoadFunc ffi.Fun

	// MTMD_API size_t mtmd_helper_get_n_tokens(const mtmd_input_chunks * chunks);
	helperGetNTokensFunc ffi.Fun

	// MTMD_API llama_pos mtmd_helper_get_n_pos(const mtmd_input_chunks * chunks);
	helperGetNPosFunc ffi.Fun

	// MTMD_API void mtmd_helper_image_get_decoder_pos(const mtmd_image_tokens * image, llama_pos pos_0, struct mtmd_decoder_pos * out_pos);
	helperImageGetDecoderPosFunc ffi.Fun

	// MTMD_API int32_t mtmd_helper_eval_chunk_single(mtmd_context * ctx, struct llama_context * lctx, const mtmd_input_chunk * chunk,
	//                  llama_pos n_past, llama_seq_id seq_id, int32_t n_batch, bool logits_last, llama_pos * new_n_past);
	helperEvalChunkSingleFunc ffi.Fun

	// MTMD_API int32_t mtmd_helper_decode_image_chunk(mtmd_context * ctx, struct llama_context * lctx, const mtmd_input_chunk * chunk,
	//                  float * encoded_embd, llama_pos n_past, llama_seq_id seq_id, int32_t n_batch, llama_pos * new_n_past,
	//                  mtmd_helper_post_decode_callback callback, void * user_data);
	helperDecodeImageChunkFunc ffi.Fun
)

func loadChunkHelperFuncs(lib loader.Lib) error {
	var err error

	if inputChunkGetPlaceholderFunc, err = lib.Prep("mtmd_input_chunk_get_placeholder", &ffi.TypePointer, &ffi.TypePointer); err != nil {
		return loadError("mtmd_input_chunk_get_placeholder", err)
	}

	if inputChunkSaveFunc, err = lib.Prep("mtmd_input_chunk_save", &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer, &ffiTypeSize, &ffi.TypePointer); err != nil {
		return loadError("mtmd_input_chunk_save", err)
	}

	if inputChunkLoadFunc, err = lib.Prep("mtmd_input_chunk_load", &ffi.TypePointer, &ffi.TypePointer, &ffiTypeSize); err != nil {
		return loadError("mtmd_input_chunk_load", err)
	}

	if helperGetNTokensFunc, err = lib.Prep("mtmd_helper_get_n_tokens", &ffiTypeSize, &ffi.TypePointer); err != nil {
		return loadError("mtmd_helper_get_n_tokens", err)
	}

	if helperGetNPosFunc, err = lib.Prep("mtmd_helper_get_n_pos", &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("mtmd_helper_get_n_pos", err)
	}

	if helperImageGetDecoderPosFunc, err = lib.Prep("mtmd_helper_image_get_decoder_pos", &ffi.TypeVoid, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("mtmd_helper_image_get_decoder_pos", err)
	}

	if helperEvalChunkSingleFunc, err = lib.Prep("mtmd_helper_eval_chunk_single", &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer,
		&ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypeUint8, &ffi.TypePointer); err != nil {
		return loadError("mtmd_helper_eval_chunk_single", err)
	}

	if helperDecodeImageChunkFunc, err = lib.Prep("mtmd_helper_decode_image_chunk", &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer,
		&ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer); err != nil {
		return loadError("mtmd_helper_decode_image_chunk", err)
	}

	return nil
}

// InputChunkGetPlaceholder returns a placeholder copy of chunk, with no image or audio data.
// The caller must free it with InputChunkFree.
func InputChunkGetPlaceholder(chunk InputChunk) InputChunk {
	if chunk == 0 {
		return 0
	}
	var placeholder InputChunk
	inputChunkGetPlaceholderFunc.Call(unsafe.Pointer(&placeholder), unsafe.Pointer(&chunk))
	return placeholder
}

// InputChunkSave serializes the metadata of chunk, for example to save it with the KV cache.
// The image or audio data is not saved.
func InputChunkSave(chunk InputChunk) ([]byte, error) {
	if chunk == 0 {
		return nil, errors.New("invalid input chunk handle")
	}

	var result ffi.Arg
	var buf *byte
	var bufLen, need uint64
	needPtr := &need
	inputChunkSaveFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&chunk), unsafe.Pointer(&buf), &bufLen, unsafe.Pointer(&needPtr))
	if status := int32(result); status != 0 {
		return nil, fmt.Errorf("mtmd_input_chunk_save failed with status %d", status)
	}

	out := make([]byte, need)
	if need == 0 {
		return out, nil
	}
	buf, bufLen = &out[0], need
	inputChunkSaveFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&chunk), unsafe.Pointer(&buf), &bufLen, unsafe.Pointer(&needPtr))
	if status := int32(result); status != 0 {
		return nil, fmt.Errorf("mtmd_input_chunk_save failed with status %d", status)
	}
	return out, nil
}

// InputChunkLoad restores a chunk saved with InputChunkSave. The result is always a placeholder,
// so it cannot be encoded. The caller must free it with InputChunkFree.
func InputChunkLoad(data []byte) (InputChunk, error) {
	var chunk InputChunk
	if len(data) == 0 {
		return chunk, errors.New("no input chunk data")
	}
	buf := &data[0]
	n := uint64(len(data))
	inputChunkLoadFunc.Call(unsafe.Pointer(&chunk), unsafe.Pointer(&buf), &n)
	if chunk == 0 {
		return chunk, errors.New("mtmd_input_chunk_load failed")
	}
	return chunk, nil
}

// HelperGetNTokens returns the total number of tokens in chunks, useful to keep track of the KV cache.
func HelperGetNTokens(chunks InputChunks) uint64 {
	if chunks == 0 {
		return 0
	}
	var result ffi.Arg
	helperGetNTokensFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&chunks))
	return uint64(result)
}

// HelperGetNPos returns the total number of positions in chunks, useful to keep track of n_past.
// It differs from HelperGetNTokens for M-RoPE models.
func HelperGetNPos(chunks InputChunks) llama.Pos {
	if chunks == 0 {
		return 0
	}
	var result ffi.Arg
	helperGetNPosFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&chunks))
	return llama.Pos(int32(result))
}

// HelperImageGetDecoderPos returns the decoder positions of all the image tokens, relative to pos0.
// It is the same as calling ImageTokensGetDecoderPos for each token.
func HelperImageGetDecoderPos(imageTokens ImageTokens, pos0 llama.Pos) []DecoderPos {
	if imageTokens == 0 {
		return nil
	}
	n := ImageTokensGetNTokens(imageTokens)
	if n == 0 {
		return nil
	}
	out := make([]DecoderPos, n)
	outPtr := &out[0]
	helperImageGetDecoderPosFunc.Call(nil, unsafe.Pointer(&imageTokens), unsafe.Pointer(&pos0), unsafe.Pointer(&outPtr))
	return out
}

// HelperEvalChunkSingle works like HelperEvalChunks for a single chunk.
// It returns 0 on success. This function is NOT thread-safe.
func HelperEvalChunkSingle(ctx Context, lctx llama.Context, chunk InputChunk, nPast llama.Pos, seqID llama.SeqId, nBatch int32, logitsLast bool, newNPast *llama.Pos) int32 {
	if ctx == 0 || lctx == 0 || chunk == 0 || nBatch <= 0 {
		return -1
	}
	// C adds to *new_n_past for text chunks, so it must start at n_past.
	if newNPast == nil {
		newNPast = new(llama.Pos)
	}
	*newNPast = nPast
	mu, _ := evalChunksLocks.LoadOrStore(ctx, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()

	var result ffi.Arg
	helperEvalChunkSingleFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), unsafe.Pointer(&lctx), unsafe.Pointer(&chunk), &nPast, &seqID,
		&nBatch, &logitsLast, unsafe.Pointer(&newNPast))

	return int32(result)
}

// HelperDecodeImageChunk decodes an image chunk whose embeddings are already encoded, such as from GetOutputEmbd.
// It handles the batching and setup that some models need. It returns 0 on success, -1 when chunk is
// not an image chunk and 1 when decoding fails. The post decode callback of the C API is not exposed.
func HelperDecodeImageChunk(ctx Context, lctx llama.Context, chunk InputChunk, encodedEmbd []float32, nPast llama.Pos, seqID llama.SeqId, nBatch int32, newNPast *llama.Pos) int32 {
	if ctx == 0 || lctx == 0 || chunk == 0 || len(encodedEmbd) == 0 || nBatch <= 0 {
		return -1
	}
	if newNPast == nil {
		newNPast = new(llama.Pos)
	}

	var result ffi.Arg
	embd := &encodedEmbd[0]
	var callback, userData unsafe.Pointer
	helperDecodeImageChunkFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), unsafe.Pointer(&lctx), unsafe.Pointer(&chunk),
		unsafe.Pointer(&embd), &nPast, &seqID, &nBatch, unsafe.Pointer(&newNPast), unsafe.Pointer(&callback), unsafe.Pointer(&userData))

	return int32(result)
}
