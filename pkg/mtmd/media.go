package mtmd

import (
	"errors"
	"unsafe"

	"github.com/hybridgroup/yzma/pkg/loader"
	"github.com/jupiterrider/ffi"
)

// VideoTemplate is how the frames and timestamps of a video are laid out in the prompt.
type VideoTemplate int32

const (
	// VideoTemplateDefault is a "Video:" prefix, then a timestamp every N ms.
	VideoTemplateDefault VideoTemplate = iota
	// VideoTemplateLFM3 puts the time before every group of 2 frames.
	VideoTemplateLFM3
	// VideoTemplateLFM3Omni is VideoTemplateLFM3 with the soundtrack of each group after its frames.
	VideoTemplateLFM3Omni
	// VideoTemplateQwen3VL puts the time before every group of 2 frames, with no markers around the video.
	VideoTemplateQwen3VL
	// VideoTemplateMuseGlimmer puts the time before every pair of frames, with markers around the video.
	VideoTemplateMuseGlimmer
)

// VideoConfig mirrors the C struct mtmd_video_config. It is the recommended video input for a model.
// A zero field means no preference.
type VideoConfig struct {
	Tmpl VideoTemplate
	// FPS is the frame sampling rate.
	FPS float32
	// NFrames is the number of frames to sample.
	NFrames int32
	// FrameWidth and FrameHeight are the size to resize the frames to.
	FrameWidth  int32
	FrameHeight int32
}

// HelperMediaType is the kind of a media file.
type HelperMediaType int32

const (
	HelperMediaTypeUnknown HelperMediaType = iota
	HelperMediaTypeImage
	HelperMediaTypeAudio
	HelperMediaTypeVideo
)

// HelperMediaMeta mirrors the C struct mtmd_helper_media_meta.
type HelperMediaMeta struct {
	Type HelperMediaType
	// Width and Height are the image or video frame size.
	Width  uint32
	Height uint32
	// SampleRate is the source sample rate of audio.
	SampleRate int32
	// Duration is the audio or video length in seconds, -1 if unknown.
	Duration float32
	// NFrames is the number of video frames, -1 if unknown.
	NFrames int32
}

var (
	// ffiTypeVideoConfig mirrors struct mtmd_video_config
	ffiTypeVideoConfig = ffi.NewType(&ffi.TypeSint32, &ffi.TypeFloat, &ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypeSint32)

	// MTMD_API struct mtmd_video_config mtmd_get_video_config(const mtmd_context * ctx,
	//                  int32_t src_width, int32_t src_height, int32_t src_n_frames, float src_fps);
	getVideoConfigFunc ffi.Fun

	// MTMD_API int32_t mtmd_helper_get_media_meta(const unsigned char * buf, size_t len,
	//                  struct mtmd_helper_init_opt opt, struct mtmd_helper_media_meta * out);
	helperGetMediaMetaFunc ffi.Fun
)

func loadMediaFuncs(lib loader.Lib) error {
	var err error

	if getVideoConfigFunc, err = lib.Prep("mtmd_get_video_config", &ffiTypeVideoConfig, &ffi.TypePointer,
		&ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypeFloat); err != nil {
		return loadError("mtmd_get_video_config", err)
	}

	if helperGetMediaMetaFunc, err = lib.Prep("mtmd_helper_get_media_meta", &ffi.TypeSint32, &ffi.TypePointer, &ffiTypeSize,
		&ffiTypeInitOpt, &ffi.TypePointer); err != nil {
		return loadError("mtmd_helper_get_media_meta", err)
	}

	return nil
}

// GetVideoConfig returns the recommended video input for the model of ctx, given the source video.
// srcNFrames and srcFPS can be 0 or less when unknown.
func GetVideoConfig(ctx Context, srcWidth, srcHeight, srcNFrames int32, srcFPS float32) VideoConfig {
	var config VideoConfig
	if ctx == 0 {
		return config
	}
	getVideoConfigFunc.Call(unsafe.Pointer(&config), unsafe.Pointer(&ctx), &srcWidth, &srcHeight, &srcNFrames, &srcFPS)
	return config
}

// HelperGetMediaMeta reads the metadata of a media file in buf, in the formats BitmapInitFromBuf takes.
// Only the headers are read. It fails when the format is not recognized. It is thread-safe.
func HelperGetMediaMeta(buf []byte, opt InitOpt) (HelperMediaMeta, error) {
	var meta HelperMediaMeta
	if len(buf) == 0 {
		return meta, errors.New("no media data")
	}

	var result ffi.Arg
	bufPtr := &buf[0]
	n := uint64(len(buf))
	metaPtr := &meta
	helperGetMediaMetaFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&bufPtr), &n, unsafe.Pointer(&opt), unsafe.Pointer(&metaPtr))
	if int32(result) != 0 {
		return HelperMediaMeta{}, errors.New("media format not recognized")
	}
	return meta, nil
}
