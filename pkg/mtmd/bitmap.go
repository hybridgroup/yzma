package mtmd

import (
	"os"
	"runtime"
	"unsafe"

	"github.com/hybridgroup/yzma/pkg/loader"
	"github.com/hybridgroup/yzma/pkg/utils"
	"github.com/jupiterrider/ffi"
)

// Opaque types (represented as pointers)
type Bitmap uintptr
type VideoContext uintptr

//	struct mtmd_helper_bitmap_wrapper {
//	    mtmd_bitmap * bitmap;
//	    mtmd_helper_video * video_ctx;
//	};

type BitmapWrapper struct {
	Bitmap       Bitmap
	VideoContext VideoContext
}

// InitOpt contains the options for BitmapInitFromFile and BitmapInitFromBuf.
// Use InitOptDefault to obtain a copy with sensible defaults.
//
//	struct mtmd_helper_init_opt {
//	    struct mtmd_helper_video_init_params video_params;
//	    bool audio_resample_sinc;
//	};
type InitOpt struct {
	VideoParams VideoInitParams
	// AudioResampleSinc resamples audio with a windowed sinc instead of linear interpolation.
	AudioResampleSinc bool
}

var (
	// ffiTypeBitmapWrapper represents the C struct mtmd_helper_bitmap_wrapper as an FFI type.
	ffiTypeBitmapWrapper = ffi.NewType(&ffi.TypePointer, &ffi.TypePointer)

	// ffiTypeInitOpt mirrors struct mtmd_helper_init_opt
	ffiTypeInitOpt = ffi.NewType(&ffiTypeVideoInitParams, &ffi.TypeUint8)
)

var (
	// MTMD_API mtmd_bitmap *         mtmd_bitmap_init           (uint32_t nx, uint32_t ny, const unsigned char * data);
	bitmapInitFunc ffi.Fun

	// MTMD_API void                  mtmd_bitmap_free       (mtmd_bitmap * bitmap);
	bitmapFreeFunc ffi.Fun

	// MTMD_API size_t                mtmd_bitmap_get_n_bytes(const mtmd_bitmap * bitmap);
	bitmapGetNBytesFunc ffi.Fun

	// MTMD_API struct mtmd_helper_init_opt mtmd_helper_init_opt_default(void);
	initOptDefaultFunc ffi.Fun

	// MTMD_API mtmd_helper_bitmap_wrapper mtmd_helper_bitmap_init_from_file(mtmd_context * ctx, const char * fname, bool placeholder, struct mtmd_helper_init_opt opt);
	bitmapInitFromFileFunc ffi.Fun

	// MTMD_API mtmd_helper_bitmap_wrapper mtmd_helper_bitmap_init_from_buf(mtmd_context * ctx, const unsigned char * buf, size_t len, bool placeholder, struct mtmd_helper_init_opt opt);
	bitmapInitFromBufFunc ffi.Fun

	// MTMD_API uint32_t mtmd_bitmap_get_nx(const mtmd_bitmap * bitmap);
	bitmapGetNxFunc ffi.Fun

	// MTMD_API uint32_t mtmd_bitmap_get_ny(const mtmd_bitmap * bitmap);
	bitmapGetNyFunc ffi.Fun

	// MTMD_API const unsigned char * mtmd_bitmap_get_data(const mtmd_bitmap * bitmap);
	bitmapGetDataFunc ffi.Fun

	// MTMD_API bool mtmd_bitmap_is_audio(const mtmd_bitmap * bitmap);
	bitmapIsAudioFunc ffi.Fun

	// MTMD_API const char * mtmd_bitmap_get_id(const mtmd_bitmap * bitmap);
	bitmapGetIdFunc ffi.Fun

	// MTMD_API void mtmd_bitmap_set_id(mtmd_bitmap * bitmap, const char * id);
	bitmapSetIdFunc ffi.Fun

	// if bitmap is audio:
	//     length of data must be n_samples * sizeof(float)
	//     the data is in float format (PCM F32)
	// MTMD_API mtmd_bitmap * mtmd_bitmap_init_from_audio(size_t n_samples, const float * data);
	bitmapInitFromAudioFunc ffi.Fun

	// MTMD_API bool mtmd_bitmap_is_voice(const mtmd_bitmap * bitmap);
	bitmapIsVoiceFunc ffi.Fun

	// MTMD_API void mtmd_bitmap_set_mergeable(mtmd_bitmap * bitmap, bool mergeable);
	bitmapSetMergeableFunc ffi.Fun

	// MTMD_API void mtmd_bitmap_set_is_video(mtmd_bitmap * bitmap, bool is_video);
	bitmapSetIsVideoFunc ffi.Fun

	// MTMD_API void mtmd_bitmap_set_transcript(mtmd_bitmap * bitmap, const char * transcript);
	bitmapSetTranscriptFunc ffi.Fun
)

func loadBitmapFuncs(lib loader.Lib) error {
	var err error

	if bitmapInitFunc, err = lib.Prep("mtmd_bitmap_init", &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("mtmd_bitmap_init", err)
	}

	if bitmapFreeFunc, err = lib.Prep("mtmd_bitmap_free", &ffi.TypeVoid, &ffi.TypePointer); err != nil {
		return loadError("mtmd_bitmap_free", err)
	}

	if bitmapGetNBytesFunc, err = lib.Prep("mtmd_bitmap_get_n_bytes", &ffiTypeSize, &ffi.TypePointer); err != nil {
		return loadError("mtmd_bitmap_get_n_bytes", err)
	}

	if initOptDefaultFunc, err = lib.Prep("mtmd_helper_init_opt_default", &ffiTypeInitOpt); err != nil {
		return loadError("mtmd_helper_init_opt_default", err)
	}

	if bitmapInitFromFileFunc, err = lib.Prep("mtmd_helper_bitmap_init_from_file", &ffiTypeBitmapWrapper, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypeUint8, &ffiTypeInitOpt); err != nil {
		return loadError("mtmd_helper_bitmap_init_from_file", err)
	}

	if bitmapInitFromBufFunc, err = lib.Prep("mtmd_helper_bitmap_init_from_buf", &ffiTypeBitmapWrapper, &ffi.TypePointer, &ffi.TypePointer, &ffiTypeSize, &ffi.TypeUint8, &ffiTypeInitOpt); err != nil {
		return loadError("mtmd_helper_bitmap_init_from_buf", err)
	}

	if bitmapGetNxFunc, err = lib.Prep("mtmd_bitmap_get_nx", &ffi.TypeUint32, &ffi.TypePointer); err != nil {
		return loadError("mtmd_bitmap_get_nx", err)
	}

	if bitmapGetNyFunc, err = lib.Prep("mtmd_bitmap_get_ny", &ffi.TypeUint32, &ffi.TypePointer); err != nil {
		return loadError("mtmd_bitmap_get_ny", err)
	}

	if bitmapGetDataFunc, err = lib.Prep("mtmd_bitmap_get_data", &ffi.TypePointer, &ffi.TypePointer); err != nil {
		return loadError("mtmd_bitmap_get_data", err)
	}

	if bitmapIsAudioFunc, err = lib.Prep("mtmd_bitmap_is_audio", &ffi.TypeUint8, &ffi.TypePointer); err != nil {
		return loadError("mtmd_bitmap_is_audio", err)
	}

	if bitmapGetIdFunc, err = lib.Prep("mtmd_bitmap_get_id", &ffi.TypePointer, &ffi.TypePointer); err != nil {
		return loadError("mtmd_bitmap_get_id", err)
	}

	if bitmapSetIdFunc, err = lib.Prep("mtmd_bitmap_set_id", &ffi.TypeVoid, &ffi.TypePointer, &ffi.TypePointer); err != nil {
		return loadError("mtmd_bitmap_set_id", err)
	}

	if bitmapInitFromAudioFunc, err = lib.Prep("mtmd_bitmap_init_from_audio", &ffi.TypePointer, &ffi.TypeUint64, &ffi.TypePointer); err != nil {
		return loadError("mtmd_bitmap_init_from_audio", err)
	}

	if bitmapIsVoiceFunc, err = lib.Prep("mtmd_bitmap_is_voice", &ffi.TypeUint8, &ffi.TypePointer); err != nil {
		return loadError("mtmd_bitmap_is_voice", err)
	}

	if bitmapSetMergeableFunc, err = lib.Prep("mtmd_bitmap_set_mergeable", &ffi.TypeVoid, &ffi.TypePointer, &ffi.TypeUint8); err != nil {
		return loadError("mtmd_bitmap_set_mergeable", err)
	}

	if bitmapSetIsVideoFunc, err = lib.Prep("mtmd_bitmap_set_is_video", &ffi.TypeVoid, &ffi.TypePointer, &ffi.TypeUint8); err != nil {
		return loadError("mtmd_bitmap_set_is_video", err)
	}

	if bitmapSetTranscriptFunc, err = lib.Prep("mtmd_bitmap_set_transcript", &ffi.TypeVoid, &ffi.TypePointer, &ffi.TypePointer); err != nil {
		return loadError("mtmd_bitmap_set_transcript", err)
	}

	return nil
}

// BitmapInit initializes a Bitmap from nx*ny*3 bytes of RGB data.
// A nil data creates a placeholder. It returns 0 if data is too short.
func BitmapInit(nx uint32, ny uint32, data []byte) Bitmap {
	if data != nil && uint64(len(data)) < uint64(nx)*uint64(ny)*3 {
		return 0
	}

	var bitmap Bitmap
	p := unsafe.SliceData(data)
	bitmapInitFunc.Call(unsafe.Pointer(&bitmap), &nx, &ny, unsafe.Pointer(&p))
	runtime.KeepAlive(data)

	return bitmap
}

// BitmapFree frees a previous initialized Bitmap.
func BitmapFree(bitmap Bitmap) {
	if bitmap == 0 {
		return
	}
	bitmapFreeFunc.Call(nil, unsafe.Pointer(&bitmap))
}

// BitmapGetNBytes returns the number of bytes in the Bitmap.
func BitmapGetNBytes(bitmap Bitmap) uint64 {
	if bitmap == 0 {
		return 0
	}
	var result ffi.Arg
	bitmapGetNBytesFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&bitmap))

	return uint64(result)
}

// InitOptDefault returns the default options for BitmapInitFromFile and BitmapInitFromBuf.
func InitOptDefault() InitOpt {
	var opt InitOpt
	initOptDefaultFunc.Call(unsafe.Pointer(&opt))

	return opt
}

// BitmapInitFromFile initializes a BitmapWrapper from a file.
// If placeholder is true, the bitmap will have dimensions but no pixel data, suitable for counting tokens without preprocessing.
// The opt parameter controls how a video file is read. Use InitOptDefault to obtain the defaults.
func BitmapInitFromFile(ctx Context, fname string, placeholder bool, opt InitOpt) BitmapWrapper {
	var bitmap BitmapWrapper
	if ctx == 0 {
		return bitmap
	}
	if _, err := os.Stat(fname); os.IsNotExist(err) {
		// no such file
		return bitmap
	}

	var ph uint8
	if placeholder {
		ph = 1
	}
	file := &[]byte(fname + "\x00")[0]
	bitmapInitFromFileFunc.Call(unsafe.Pointer(&bitmap), unsafe.Pointer(&ctx), unsafe.Pointer(&file), unsafe.Pointer(&ph), unsafe.Pointer(&opt))

	return bitmap
}

// BitmapInitFromBuf initializes a BitmapWrapper from a buffer of bytes.
// If placeholder is true, the bitmap will have dimensions but no pixel data, suitable for counting tokens without preprocessing.
// The opt parameter controls how a video buffer is read. Use InitOptDefault to obtain the defaults.
func BitmapInitFromBuf(ctx Context, buf *byte, len uint64, placeholder bool, opt InitOpt) BitmapWrapper {
	var bitmap BitmapWrapper
	if ctx == 0 {
		return bitmap
	}
	var ph uint8
	if placeholder {
		ph = 1
	}
	bitmapInitFromBufFunc.Call(unsafe.Pointer(&bitmap), unsafe.Pointer(&ctx), unsafe.Pointer(&buf), &len, unsafe.Pointer(&ph), unsafe.Pointer(&opt))

	return bitmap
}

// BitmapGetNx retrieves the width (nx) of the bitmap.
func BitmapGetNx(bitmap Bitmap) uint32 {
	if bitmap == 0 {
		return 0
	}
	var result ffi.Arg
	bitmapGetNxFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&bitmap))
	return uint32(result)
}

// BitmapGetNy retrieves the height (ny) of the bitmap.
func BitmapGetNy(bitmap Bitmap) uint32 {
	if bitmap == 0 {
		return 0
	}
	var result ffi.Arg
	bitmapGetNyFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&bitmap))
	return uint32(result)
}

// BitmapGetData retrieves the raw data of the bitmap.
func BitmapGetData(bitmap Bitmap) []byte {
	if bitmap == 0 {
		return nil
	}
	var dataPtr *byte
	bitmapGetDataFunc.Call(unsafe.Pointer(&dataPtr), unsafe.Pointer(&bitmap))

	if dataPtr == nil {
		return nil
	}

	// Audio holds float32 samples, so only the byte count from C is right for both.
	return unsafe.Slice(dataPtr, BitmapGetNBytes(bitmap))
}

// BitmapIsAudio checks if the bitmap represents audio data.
func BitmapIsAudio(bitmap Bitmap) bool {
	if bitmap == 0 {
		return false
	}
	var result ffi.Arg
	bitmapIsAudioFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&bitmap))
	return result.Bool()
}

// BitmapGetId retrieves the ID of the bitmap.
func BitmapGetId(bitmap Bitmap) string {
	if bitmap == 0 {
		return ""
	}
	var idPtr *byte
	bitmapGetIdFunc.Call(unsafe.Pointer(&idPtr), unsafe.Pointer(&bitmap))

	if idPtr == nil {
		return ""
	}

	return utils.BytePtrToString(idPtr)
}

// BitmapSetId sets the ID of the bitmap.
func BitmapSetId(bitmap Bitmap, id string) {
	if bitmap == 0 {
		return
	}
	idPtr, _ := utils.BytePtrFromString(id)
	bitmapSetIdFunc.Call(nil, unsafe.Pointer(&bitmap), unsafe.Pointer(&idPtr))
}

// BitmapIsVoice reports whether the bitmap is a voice, such as one from GenAudioGetVoice.
func BitmapIsVoice(bitmap Bitmap) bool {
	if bitmap == 0 {
		return false
	}
	var result ffi.Arg
	bitmapIsVoiceFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&bitmap))
	return result.Bool()
}

// BitmapSetMergeable sets whether some video models may merge the bitmap with an adjacent mergeable bitmap.
func BitmapSetMergeable(bitmap Bitmap, mergeable bool) {
	if bitmap == 0 {
		return
	}
	bitmapSetMergeableFunc.Call(nil, unsafe.Pointer(&bitmap), &mergeable)
}

// BitmapSetIsVideo marks the bitmap as video. A video frame must be both mergeable and video.
func BitmapSetIsVideo(bitmap Bitmap, isVideo bool) {
	if bitmap == 0 {
		return
	}
	bitmapSetIsVideoFunc.Call(nil, unsafe.Pointer(&bitmap), &isVideo)
}

// BitmapSetTranscript sets the transcript of an audio bitmap.
// Some TTS models use it to clone the speaker voice more closely. An empty string clears it.
func BitmapSetTranscript(bitmap Bitmap, transcript string) {
	if bitmap == 0 {
		return
	}
	var p *byte
	if transcript != "" {
		p, _ = utils.BytePtrFromString(transcript)
	}
	bitmapSetTranscriptFunc.Call(nil, unsafe.Pointer(&bitmap), unsafe.Pointer(&p))
}

// BitmapInitFromAudio initializes a Bitmap from audio data (PCM F32).
// If data is nil, the bitmap is a placeholder with the given sample count but no audio data,
// suitable for counting tokens without preprocessing.
func BitmapInitFromAudio(nSamples uint64, data *float32) Bitmap {
	var bitmap Bitmap
	if nSamples == 0 {
		return bitmap
	}
	bitmapInitFromAudioFunc.Call(unsafe.Pointer(&bitmap), &nSamples, unsafe.Pointer(&data))
	return bitmap
}

// BitmapIsPlaceholder returns true if the bitmap was created without pixel/audio data.
// Placeholder bitmaps can be tokenized to count tokens but cannot be encoded for inference.
func BitmapIsPlaceholder(bitmap Bitmap) bool {
	if bitmap == 0 {
		return false
	}
	return BitmapGetNBytes(bitmap) == 0
}
