package mtmd

import (
	"errors"
	"fmt"
	"slices"
	"unsafe"

	"github.com/hybridgroup/yzma/pkg/loader"
	"github.com/jupiterrider/ffi"
)

// ErrNoGenState is returned when libmtmd does not have the audio generation state API.
var ErrNoGenState = errors.New("mtmd_gen_state not found in library")

var errInvalidGenState = errors.New("invalid audio generation state handle")

// GenState is an opaque handle to the decoder state of an audio generation model.
// Free it with GenStateFree before its mtmd context.
type GenState uintptr

// GenStateParams mirrors the C struct mtmd_gen_state_params.
type GenStateParams struct {
	// Seed is the random seed. math.MaxUint32 gives a random one.
	Seed uint32
}

var (
	// ffiTypeGenStateParams mirrors struct mtmd_gen_state_params
	ffiTypeGenStateParams = ffi.NewType(&ffi.TypeUint32)

	// MTMD_API struct mtmd_gen_state_params mtmd_gen_state_params_default(void);
	genStateParamsDefaultFunc ffi.Fun

	// MTMD_API mtmd_gen_state * mtmd_gen_state_init(mtmd_context * ctx, struct mtmd_gen_state_params params);
	genStateInitFunc ffi.Fun

	// MTMD_API void mtmd_gen_state_free(mtmd_gen_state * state);
	genStateFreeFunc ffi.Fun

	// MTMD_API void mtmd_gen_state_reset(mtmd_gen_state * state);
	genStateResetFunc ffi.Fun

	// MTMD_API int32_t mtmd_gen_state_set_ref(mtmd_context * ctx, mtmd_gen_state * state);
	genStateSetRefFunc ffi.Fun

	// MTMD_API const int32_t * mtmd_gen_state_get_ref_codes(const mtmd_gen_state * state, size_t * n_codes);
	genStateGetRefCodesFunc ffi.Fun

	hasGenState bool
)

func loadGenStateFuncs(lib loader.Lib) bool {
	var err error

	if genStateParamsDefaultFunc, err = lib.Prep("mtmd_gen_state_params_default", &ffiTypeGenStateParams); err != nil {
		return false
	}

	if genStateInitFunc, err = lib.Prep("mtmd_gen_state_init", &ffi.TypePointer, &ffi.TypePointer, &ffiTypeGenStateParams); err != nil {
		return false
	}

	if genStateFreeFunc, err = lib.Prep("mtmd_gen_state_free", &ffi.TypeVoid, &ffi.TypePointer); err != nil {
		return false
	}

	if genStateResetFunc, err = lib.Prep("mtmd_gen_state_reset", &ffi.TypeVoid, &ffi.TypePointer); err != nil {
		return false
	}

	if genStateSetRefFunc, err = lib.Prep("mtmd_gen_state_set_ref", &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer); err != nil {
		return false
	}

	if genStateGetRefCodesFunc, err = lib.Prep("mtmd_gen_state_get_ref_codes", &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer); err != nil {
		return false
	}

	return true
}

// GenStateParamsDefault returns the default audio generation state parameters.
func GenStateParamsDefault() (GenStateParams, error) {
	var params GenStateParams
	if !hasGenState {
		return params, ErrNoGenState
	}
	genStateParamsDefaultFunc.Call(unsafe.Pointer(&params))
	return params, nil
}

// GenStateInit creates an audio generation state for ctx. The caller must call GenStateFree when done.
// It fails when the model does not support audio generation.
func GenStateInit(ctx Context, params GenStateParams) (GenState, error) {
	var state GenState
	if !hasGenState {
		return state, ErrNoGenState
	}
	if ctx == 0 {
		return state, errors.New("invalid mtmd context handle")
	}
	genStateInitFunc.Call(unsafe.Pointer(&state), unsafe.Pointer(&ctx), unsafe.Pointer(&params))
	if state == 0 {
		return state, errors.New("mtmd_gen_state_init failed")
	}
	return state, nil
}

// GenStateFree frees an audio generation state.
func GenStateFree(state GenState) {
	if !hasGenState || state == 0 {
		return
	}
	genStateFreeFunc.Call(nil, unsafe.Pointer(&state))
}

// GenStateReset clears the decoder state for a cold start. It keeps the random number stream.
func GenStateReset(state GenState) {
	if !hasGenState || state == 0 {
		return
	}
	genStateResetFunc.Call(nil, unsafe.Pointer(&state))
}

// GenStateSetRef copies the reference data of the last EncodeChunk call on ctx into state,
// such as a speaker clip or a predefined voice. It fails when that encode made no reference data.
func GenStateSetRef(ctx Context, state GenState) error {
	if !hasGenState {
		return ErrNoGenState
	}
	if ctx == 0 {
		return errors.New("invalid mtmd context handle")
	}
	if state == 0 {
		return errInvalidGenState
	}

	var result ffi.Arg
	genStateSetRefFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), unsafe.Pointer(&state))
	if status := int32(result); status != 0 {
		return fmt.Errorf("mtmd_gen_state_set_ref failed with status %d", status)
	}
	return nil
}

// GenStateGetRefCodes returns a copy of the reference codes held by state, frame major.
// It returns nil when the state has no reference.
func GenStateGetRefCodes(state GenState) ([]int32, error) {
	if !hasGenState {
		return nil, ErrNoGenState
	}
	if state == 0 {
		return nil, errInvalidGenState
	}

	var codes *int32
	var n uint64
	nPtr := &n
	genStateGetRefCodesFunc.Call(unsafe.Pointer(&codes), unsafe.Pointer(&state), unsafe.Pointer(&nPtr))
	if codes == nil || n == 0 {
		return nil, nil
	}
	return slices.Clone(unsafe.Slice(codes, n)), nil
}
