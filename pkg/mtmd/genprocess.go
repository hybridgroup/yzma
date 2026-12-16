package mtmd

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/hybridgroup/yzma/pkg/loader"
	"github.com/hybridgroup/yzma/pkg/utils"
	"github.com/jupiterrider/ffi"
)

// GenAudioType is the audio generation pipeline of a model.
type GenAudioType int32

const (
	GenAudioTypeNone GenAudioType = iota // not supported
	GenAudioTypeQwen3TTS
	GenAudioTypePocketTTS
	GenAudioTypeSoprano
	GenAudioTypeLFM3A
	GenAudioTypeChatterbox
	GenAudioTypeDrama3
	GenAudioTypeZonos3
	GenAudioTypeYue2
	GenAudioTypeMinimaxMusic3
	GenAudioTypeFishS2
	GenAudioTypeMoshi
	GenAudioTypeKokoro
	GenAudioTypeTinyVoca
	GenAudioTypeVoxCPM2
	GenAudioTypeReverb
)

// GenAudioInfo describes the audio generation model of a context.
type GenAudioInfo struct {
	Type GenAudioType
	// SampleRate is in Hz, for example 24000.
	SampleRate int32
	// NChannels is 1 for mono and 2 for stereo, where the audio is interleaved.
	NChannels int32
	// ModelVariant is the name of the weight variant, empty when it does not apply.
	ModelVariant string
	// NVoices is the number of predefined voices, see GenAudioVoiceName.
	NVoices int32
}

// genAudioInfo mirrors the C struct mtmd_gen_audio_info.
type genAudioInfo struct {
	Type         GenAudioType
	SampleRate   int32
	NChannels    int32
	ModelVariant *byte
	NVoices      int32
}

// GenProcessType is the step that GenAudioProcess runs.
type GenProcessType int32

const (
	// GenProcessTypeGenCode turns the backbone hidden state into codes, features or a spectrogram.
	GenProcessTypeGenCode GenProcessType = iota
	// GenProcessTypeGenWav turns codes or features into PCM audio.
	GenProcessTypeGenWav
)

// GenInput mirrors the C struct mtmd_gen_inp. Use GenInputDefault to get the model defaults.
// Which fields a step reads depends on the model, see mtmd.h for the details.
// The pointer fields must stay valid until GenAudioProcess returns.
type GenInput struct {
	Type GenProcessType
	// Code0 is the sampled codebook 0 entry from the backbone.
	Code0 int32
	// Embd is the backbone hidden state, with the text embedding size of the model.
	Embd *float32
	TopK int32
	TopP float32
	// Temp is the sampling temperature, or the noise scale for flow matching decoders.
	Temp float32
	// PenaltyRepeat is the repetition penalty of the sampled codes, 1 or less is off.
	PenaltyRepeat float32
	// PenaltyLastN is the number of frames the repetition penalty looks back on.
	PenaltyLastN int32
	Codes        *int32
	NCodes       uint64
	Feats        *float32
	NFeats       uint64
	// Speed is the speaking speed for kokoro.
	Speed float32
	// BackboneState is the llama_state_seq_get_data of the backbone positions.
	BackboneState     *byte
	BackboneStateSize uint64
	BackboneNPast     int32
	// NSteps is the number of flow matching solver steps, 0 or less is the model default.
	NSteps int32
	// CFGScale is the classifier free guidance scale, 0 or less is the model default.
	CFGScale float32
}

// SetEmbd points the input at embd. A nil or empty slice clears it.
func (in *GenInput) SetEmbd(embd []float32) {
	in.Embd = nil
	if len(embd) > 0 {
		in.Embd = &embd[0]
	}
}

// SetCodes points the input at codes. A nil or empty slice clears it.
func (in *GenInput) SetCodes(codes []int32) {
	in.Codes, in.NCodes = nil, 0
	if len(codes) > 0 {
		in.Codes, in.NCodes = &codes[0], uint64(len(codes))
	}
}

// SetFeats points the input at feats. A nil or empty slice clears it.
func (in *GenInput) SetFeats(feats []float32) {
	in.Feats, in.NFeats = nil, 0
	if len(feats) > 0 {
		in.Feats, in.NFeats = &feats[0], uint64(len(feats))
	}
}

// SetBackboneState points the input at state with nPast positions. A nil or empty slice clears it.
func (in *GenInput) SetBackboneState(state []byte, nPast int32) {
	in.BackboneState, in.BackboneStateSize, in.BackboneNPast = nil, 0, nPast
	if len(state) > 0 {
		in.BackboneState, in.BackboneStateSize = &state[0], uint64(len(state))
	}
}

// GenOutput mirrors the C struct mtmd_gen_out.
// Its memory belongs to the state and is valid until the next GenAudioProcess call with that state.
type GenOutput struct {
	codes    *int32
	nCodes   uint64
	feats    *float32
	nFeats   uint64
	embd     *float32
	isEOS    bool
	audio    *float32
	nSamples uint64
}

// Codes returns the generated codes of a GenProcessTypeGenCode step.
func (out *GenOutput) Codes() []int32 {
	if out.codes == nil {
		return nil
	}
	return unsafe.Slice(out.codes, out.nCodes)
}

// Feats returns the generated features, the continuous counterpart of Codes.
func (out *GenOutput) Feats() []float32 {
	if out.feats == nil {
		return nil
	}
	return unsafe.Slice(out.feats, out.nFeats)
}

// Embd returns the generated hidden state to feed back to the backbone, with nEmbd values.
func (out *GenOutput) Embd(nEmbd int) []float32 {
	if out.embd == nil || nEmbd <= 0 {
		return nil
	}
	return unsafe.Slice(out.embd, nEmbd)
}

// IsEOS reports whether the model ended the audio. Only models with the end head in the mmproj set it.
func (out *GenOutput) IsEOS() bool {
	return out.isEOS
}

// Audio returns the PCM samples of a GenProcessTypeGenWav step, over all channels.
func (out *GenOutput) Audio() []float32 {
	if out.audio == nil {
		return nil
	}
	return unsafe.Slice(out.audio, out.nSamples)
}

var (
	// ffiTypeGenAudioInfo mirrors struct mtmd_gen_audio_info
	ffiTypeGenAudioInfo = ffi.NewType(&ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypeSint32)

	// ffiTypeGenInput mirrors struct mtmd_gen_inp
	ffiTypeGenInput = ffi.NewType(&ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeFloat,
		&ffi.TypeFloat, &ffi.TypeFloat, &ffi.TypeSint32, &ffi.TypePointer, &ffiTypeSize, &ffi.TypePointer, &ffiTypeSize,
		&ffi.TypeFloat, &ffi.TypePointer, &ffiTypeSize, &ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypeFloat)

	// MTMD_API struct mtmd_gen_audio_info mtmd_gen_audio_get_info(const mtmd_context * ctx);
	genAudioGetInfoFunc ffi.Fun

	// MTMD_API size_t mtmd_gen_audio_read_tensor(mtmd_context * ctx, const char * name, float * out, size_t n_max);
	genAudioReadTensorFunc ffi.Fun

	// MTMD_API struct mtmd_gen_inp mtmd_gen_inp_default(const mtmd_context * ctx);
	genInpDefaultFunc ffi.Fun

	// MTMD_API int32_t mtmd_gen_audio_process(mtmd_context * ctx, mtmd_gen_state * state,
	//                  const struct mtmd_gen_inp * inp, struct mtmd_gen_out * out);
	genAudioProcessFunc ffi.Fun

	hasGenProcess bool
)

func loadGenProcessFuncs(lib loader.Lib) bool {
	var err error

	if genAudioGetInfoFunc, err = lib.Prep("mtmd_gen_audio_get_info", &ffiTypeGenAudioInfo, &ffi.TypePointer); err != nil {
		return false
	}

	if genAudioReadTensorFunc, err = lib.Prep("mtmd_gen_audio_read_tensor", &ffiTypeSize, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer, &ffiTypeSize); err != nil {
		return false
	}

	if genInpDefaultFunc, err = lib.Prep("mtmd_gen_inp_default", &ffiTypeGenInput, &ffi.TypePointer); err != nil {
		return false
	}

	if genAudioProcessFunc, err = lib.Prep("mtmd_gen_audio_process", &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer); err != nil {
		return false
	}

	return true
}

// GenAudioGetInfo returns the audio generation model of ctx. Type is GenAudioTypeNone when there is none.
func GenAudioGetInfo(ctx Context) (GenAudioInfo, error) {
	if !hasGenProcess {
		return GenAudioInfo{}, ErrNoGenState
	}
	if ctx == 0 {
		return GenAudioInfo{}, errors.New("invalid mtmd context handle")
	}

	var raw genAudioInfo
	genAudioGetInfoFunc.Call(unsafe.Pointer(&raw), unsafe.Pointer(&ctx))
	info := GenAudioInfo{
		Type:       raw.Type,
		SampleRate: raw.SampleRate,
		NChannels:  raw.NChannels,
		NVoices:    raw.NVoices,
	}
	if raw.ModelVariant != nil {
		info.ModelVariant = utils.BytePtrToString(raw.ModelVariant)
	}
	return info, nil
}

// GenAudioReadTensor reads the named tensor of the audio generation model as float32.
// It returns nil when there is no such tensor.
func GenAudioReadTensor(ctx Context, name string) ([]float32, error) {
	if !hasGenProcess {
		return nil, ErrNoGenState
	}
	if ctx == 0 {
		return nil, errors.New("invalid mtmd context handle")
	}
	namePtr, err := utils.BytePtrFromString(name)
	if err != nil {
		return nil, err
	}

	var n ffi.Arg
	var out *float32
	var nMax uint64
	genAudioReadTensorFunc.Call(unsafe.Pointer(&n), unsafe.Pointer(&ctx), unsafe.Pointer(&namePtr), unsafe.Pointer(&out), &nMax)
	if n == 0 {
		return nil, nil
	}

	buf := make([]float32, uint64(n))
	out = &buf[0]
	nMax = uint64(len(buf))
	genAudioReadTensorFunc.Call(unsafe.Pointer(&n), unsafe.Pointer(&ctx), unsafe.Pointer(&namePtr), unsafe.Pointer(&out), &nMax)
	return buf[:min(uint64(n), nMax)], nil
}

// GenInputDefault returns the input defaults tuned for the audio generation model of ctx.
func GenInputDefault(ctx Context) (GenInput, error) {
	var input GenInput
	if !hasGenProcess {
		return input, ErrNoGenState
	}
	if ctx == 0 {
		return input, errors.New("invalid mtmd context handle")
	}
	genInpDefaultFunc.Call(unsafe.Pointer(&input), unsafe.Pointer(&ctx))
	return input, nil
}

// GenAudioProcess runs one step and updates state in place. The caller drives the backbone and collects the audio.
// It is safe to call at the same time with different states.
func GenAudioProcess(ctx Context, state GenState, input *GenInput) (GenOutput, error) {
	var out GenOutput
	if !hasGenProcess {
		return out, ErrNoGenState
	}
	if ctx == 0 {
		return out, errors.New("invalid mtmd context handle")
	}
	if state == 0 {
		return out, errInvalidGenState
	}
	if input == nil {
		return out, errors.New("invalid audio generation input")
	}

	var result ffi.Arg
	outPtr := &out
	genAudioProcessFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), unsafe.Pointer(&state), unsafe.Pointer(&input), unsafe.Pointer(&outPtr))
	if status := int32(result); status != 0 {
		return GenOutput{}, fmt.Errorf("mtmd_gen_audio_process failed with status %d", status)
	}
	return out, nil
}
