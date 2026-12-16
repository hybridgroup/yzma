//go:build js && wasm

package llamawasm

import "fmt"

// The calls in this file arrived in ABI version 17.

// MtmdHelpersSupported reports whether the module has the calls in this file.
func MtmdHelpersSupported() bool {
	return has("_yzma_mtmd_helper_bitmap_init_from_buf")
}

// MtmdHelperBitmapInitFromBuf creates a bitmap from the bytes of an image or
// audio file, such as the body of a fetch. llama.cpp decodes JPEG, PNG, GIF,
// BMP, TGA, PNM, WAV, MP3, and FLAC. Video is not supported.
//
// A placeholder bitmap has the size of the image and no pixels, which is
// enough to count tokens.
func MtmdHelperBitmapInitFromBuf(mctx MtmdContext, data []byte, placeholder bool) (MtmdBitmap, error) {
	if !Loaded() {
		return 0, ErrNotLoaded
	}
	if !MtmdHelpersSupported() {
		return 0, ErrNoMtmdHelpers
	}
	if len(data) == 0 {
		return 0, fmt.Errorf("llamawasm: a bitmap needs data")
	}

	ptr, err := malloc(len(data))
	if err != nil {
		return 0, err
	}
	defer free(ptr)
	writeBytes(ptr, data)

	handle, err := callErr("_yzma_mtmd_helper_bitmap_init_from_buf", int(mctx), ptr, len(data),
		boolToInt(placeholder))
	if err != nil {
		return 0, err
	}
	return MtmdBitmap(handle), nil
}

// MtmdBitmapSetMergeable sets whether some models may merge the bitmap with
// the next mergeable bitmap.
func MtmdBitmapSetMergeable(bitmap MtmdBitmap, mergeable bool) {
	if MtmdHelpersSupported() {
		call("_yzma_mtmd_bitmap_set_mergeable", int(bitmap), boolToInt(mergeable))
	}
}

// MtmdInputChunkGetPlaceholder returns a copy of a chunk with no image or
// audio data, or 0. Free it with [MtmdInputChunkFree].
func MtmdInputChunkGetPlaceholder(chunk MtmdInputChunk) MtmdInputChunk {
	if !MtmdHelpersSupported() {
		return 0
	}
	return MtmdInputChunk(nonNegative(call("_yzma_mtmd_input_chunk_get_placeholder", int(chunk))))
}

// MtmdHelperGetNTokens returns the number of tokens in a chunk list.
func MtmdHelperGetNTokens(chunks MtmdInputChunks) uint64 {
	if !MtmdHelpersSupported() {
		return 0
	}
	return uint64(nonNegative(call("_yzma_mtmd_helper_get_n_tokens", int(chunks))))
}

// MtmdHelperGetNPos returns the number of positions of a chunk list. It
// differs from [MtmdHelperGetNTokens] for M-RoPE models.
func MtmdHelperGetNPos(chunks MtmdInputChunks) Pos {
	if !MtmdHelpersSupported() {
		return 0
	}
	return Pos(nonNegative(call("_yzma_mtmd_helper_get_n_pos", int(chunks))))
}

// MtmdLogSet sets how much mtmd prints. Pass [LogSilent] or [LogNormal], as
// for [LogSet]. A module before ABI version 17 always prints.
func MtmdLogSet(cb uintptr) {
	if !has("_yzma_mtmd_log_set_verbosity") {
		return
	}

	level := logLevelWarn
	if cb == logSilentValue {
		level = logLevelSilent
	}
	callVoid("_yzma_mtmd_log_set_verbosity", level)
}
