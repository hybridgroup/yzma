package llama

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"unsafe"

	"github.com/hybridgroup/yzma/pkg/loader"
	"github.com/hybridgroup/yzma/pkg/utils"
	"github.com/jupiterrider/ffi"
)

var (
	ffiTypeSize = ffi.TypeUint64

	// ffiTypeModelParams represents the C struct llama_model_params
	ffiTypeModelParams = ffi.NewType(&ffi.TypePointer, &ffi.TypePointer, &ffi.TypeSint32,
		&ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypeSint32,
		&ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer,
		&ffi.TypeUint8, &ffi.TypeUint8,
		&ffi.TypeUint8, &ffi.TypeUint8, &ffi.TypeUint8, &ffi.TypeUint8)

	// ffiTypeModelQuantizeParams represents the C struct llama_model_quantize_params
	ffiTypeModelQuantizeParams = ffi.NewType(&ffi.TypeSint32, &ffi.TypeSint32,
		&ffi.TypeSint32, &ffi.TypeSint32, &ffi.TypeUint8, &ffi.TypeUint8, &ffi.TypeUint8, &ffi.TypeUint8, &ffi.TypeUint8, &ffi.TypeUint8,
		&ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer,
		&ffiTypeSize, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer,
		&ffi.TypeFloat, &ffi.TypeSint64, &ffi.TypePointer, &ffi.TypePointer,
		&ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer)
)

// ErrModelNoDecisionLabel means the llama.cpp library does not export llama_model_decision_label.
var ErrModelNoDecisionLabel = errors.New("llama_model_decision_label not found in library")

// ErrModelNoMetaArr means the llama.cpp library does not export llama_model_meta_arr_n and llama_model_meta_arr_str.
var ErrModelNoMetaArr = errors.New("llama_model_meta_arr_n not found in library")

// ErrModelNoNDevices means the library does not export llama_model_n_devices.
var ErrModelNoNDevices = errors.New("llama_model_n_devices not found in library")

// ErrModelNoGetDevice means the library does not export llama_model_get_device.
var ErrModelNoGetDevice = errors.New("llama_model_get_device not found in library")

// ErrModelNoNLayerSWA means the llama.cpp library does not export llama_model_n_layer_swa.
var ErrModelNoNLayerSWA = errors.New("llama_model_n_layer_swa not found in library")

var (
	// LLAMA_API struct llama_model_params          llama_model_default_params(void);
	modelDefaultParamsFunc ffi.Fun

	// LLAMA_API struct llama_model * llama_model_load_from_file(
	//                          const char * path_model,
	//           				struct llama_model_params   params);
	modelLoadFromFileFunc ffi.Fun

	// Load the model from multiple splits (support custom naming scheme)
	// The paths must be in the correct order
	// LLAMA_API struct llama_model * llama_model_load_from_splits(
	//                          const char ** paths,
	//                          size_t    n_paths,
	//                          struct llama_model_params    params);
	modelLoadFromSplitsFunc ffi.Fun

	// LLAMA_API struct llama_model_params          llama_model_default_params(void);
	modelFreeFunc ffi.Fun

	// LLAMA_API struct llama_context * llama_init_from_model(
	//                  struct llama_model * model,
	//         			struct llama_context_params   params);
	initFromModelFunc ffi.Fun

	// LLAMA_API const char * llama_model_chat_template(const struct llama_model * model, const char * name);
	modelChatTemplateFunc ffi.Fun

	// LLAMA_API bool llama_model_has_encoder(const struct llama_model * model);
	modelHasEncoderFunc ffi.Fun

	// LLAMA_API bool llama_model_has_decoder(const struct llama_model * model);
	modelHasDecoderFunc ffi.Fun

	// LLAMA_API llama_token llama_model_decoder_start_token(const struct llama_model * model);
	modelDecoderStartTokenFunc ffi.Fun

	// LLAMA_API int32_t llama_model_n_ctx_train(const struct llama_model * model);
	modelNCtxTrainFunc ffi.Fun

	// LLAMA_API int32_t llama_model_n_embd     (const struct llama_model * model);
	modelNEmbdFunc ffi.Fun

	// LLAMA_API int32_t llama_model_n_embd_inp (const struct llama_model * model);
	modelNEmbdInpFunc ffi.Fun

	// LLAMA_API int32_t llama_model_n_embd_out(const struct llama_model * model);
	modelNEmbdOutFunc ffi.Fun

	// LLAMA_API int32_t llama_model_n_embd_nextn (const struct llama_model * model);
	modelNEmbdNextNFunc ffi.Fun

	// LLAMA_API int32_t llama_model_n_layer    (const struct llama_model * model);
	modelNLayerFunc ffi.Fun

	// LLAMA_API int32_t llama_model_n_layer_nextn(const struct llama_model * model);
	modelNLayerNextNFunc ffi.Fun

	// LLAMA_API const int32_t * llama_model_target_layer_ids(const struct llama_model * model);
	modelTargetLayerIDsFunc ffi.Fun

	// LLAMA_API uint32_t llama_model_target_layer_ids_n(const struct llama_model * model);
	modelTargetLayerIDsNFunc ffi.Fun

	// LLAMA_API enum llama_dflash_variant llama_model_dflash_variant(const struct llama_model * model);
	modelDFlashVariantFunc ffi.Fun

	// LLAMA_API int32_t llama_model_dflash_selector_top_k(const struct llama_model * model);
	modelDFlashSelectorTopKFunc ffi.Fun

	// LLAMA_API int32_t llama_model_n_head     (const struct llama_model * model);
	modelNHeadFunc ffi.Fun

	// LLAMA_API int32_t llama_model_n_head_kv  (const struct llama_model * model);
	modelNHeadKVFunc ffi.Fun

	// LLAMA_API int32_t llama_model_n_swa      (const struct llama_model * model);
	modelNSWAFunc ffi.Fun

	// LLAMA_API int32_t llama_model_n_devices(const struct llama_model * model);
	modelNDevicesFunc ffi.Fun
	hasModelNDevices  bool

	// LLAMA_API ggml_backend_dev_t llama_model_get_device(const struct llama_model * model, int i);
	modelGetDeviceFunc ffi.Fun
	hasModelGetDevice  bool

	// LLAMA_API int32_t llama_model_n_layer_swa(const struct llama_model * model);
	modelNLayerSWAFunc ffi.Fun
	hasModelNLayerSWA  bool

	// LLAMA_API uint32_t llama_model_n_cls_out(const struct llama_model * model);
	modelNClsOutFunc ffi.Fun

	// LLAMA_API const char * llama_model_cls_label(const struct llama_model * model, uint32_t i);
	modelClsLabelFunc ffi.Fun

	// LLAMA_API const char * llama_model_decision_label(const struct llama_model * model, uint32_t i);
	modelDecisionLabelFunc ffi.Fun
	hasModelDecisionLabel  bool

	// LLAMA_API int32_t llama_model_desc(const struct llama_model * model, char * buf, size_t buf_size);
	modelDescFunc ffi.Fun

	// LLAMA_API enum llama_ftype llama_model_ftype(const struct llama_model * model);
	modelFtypeFunc ffi.Fun

	// LLAMA_API uint64_t llama_model_size(const struct llama_model * model);
	modelSizeFunc ffi.Fun

	// LLAMA_API bool llama_model_is_recurrent(const struct llama_model * model);
	modelIsRecurrentFunc ffi.Fun

	// LLAMA_API bool llama_model_is_hybrid(const struct llama_model * model);
	modelIsHybridFunc ffi.Fun

	// LLAMA_API bool llama_model_is_diffusion(const struct llama_model * model);
	modelIsDiffusionFunc ffi.Fun

	// LLAMA_API float llama_model_rope_freq_scale_train(const struct llama_model * model);
	modelRopeFreqScaleTrainFunc ffi.Fun

	// LLAMA_API enum llama_rope_type llama_model_rope_type(const struct llama_model * model);
	modelRopeTypeFunc ffi.Fun

	// Get metadata value as a string by key name
	// LLAMA_API int32_t llama_model_meta_val_str(const struct llama_model * model, const char * key, char * buf, size_t buf_size);
	modelMetaValStrFunc ffi.Fun

	// Get the number of metadata key/value pairs
	// LLAMA_API int32_t llama_model_meta_count(const struct llama_model * model);
	modelMetaCountFunc ffi.Fun

	// Get metadata key name by index
	// LLAMA_API int32_t llama_model_meta_key_by_index(const struct llama_model * model, int32_t i, char * buf, size_t buf_size);
	modelMetaKeyByIndexFunc ffi.Fun

	// Get metadata value as a string by index
	// LLAMA_API int32_t llama_model_meta_val_str_by_index(const struct llama_model * model, int32_t i, char * buf, size_t buf_size);
	modelMetaValStrByIndexFunc ffi.Fun

	// Get sampling metadata key name. Returns nullptr if the key is invalid
	// LLAMA_API const char * llama_model_meta_key_str(enum llama_model_meta_key key);
	modelMetaKeyStrFunc ffi.Fun

	// LLAMA_API int32_t llama_model_meta_arr_n(const struct llama_model * model, const char * key);
	modelMetaArrNFunc ffi.Fun

	// LLAMA_API const char * llama_model_meta_arr_str(const struct llama_model * model, const char * key, int32_t i);
	modelMetaArrStrFunc ffi.Fun
	hasModelMetaArr     bool

	// LLAMA_API struct llama_model_quantize_params llama_model_quantize_default_params(void);
	modelQuantizeDefaultParamsFunc ffi.Fun

	//     LLAMA_API uint32_t llama_model_quantize(
	//        const char * fname_inp,
	//        const char * fname_out,
	//        const llama_model_quantize_params * params);
	modelQuantizeFunc ffi.Fun

	// LLAMA_API void llama_model_save_to_file(
	//         const struct llama_model * model,
	//                     const char * path_model);
	modelSaveToFileFunc ffi.Fun

	// LLAMA_API uint64_t llama_model_n_params(const struct llama_model * model);
	modelNParamsFunc ffi.Fun

	// LLAMA_API int32_t llama_split_path(char * split_path, size_t maxlen, const char * path_prefix, int32_t split_no, int32_t split_count);
	splitPathFunc ffi.Fun

	// LLAMA_API int32_t llama_split_prefix(char * split_prefix, size_t maxlen, const char * split_path, int32_t split_no, int32_t split_count);
	splitPrefixFunc ffi.Fun
)

func loadModelFuncs(lib loader.Lib) error {
	var err error

	if modelDefaultParamsFunc, err = lib.Prep("llama_model_default_params", &ffiTypeModelParams); err != nil {
		return loadError("llama_model_default_params", err)
	}

	if modelLoadFromFileFunc, err = lib.Prep("llama_model_load_from_file", &ffi.TypePointer, &ffi.TypePointer, &ffiTypeModelParams); err != nil {
		return loadError("llama_model_load_from_file", err)
	}

	if modelLoadFromSplitsFunc, err = lib.Prep("llama_model_load_from_splits", &ffi.TypePointer, &ffi.TypePointer, &ffiTypeSize, &ffiTypeModelParams); err != nil {
		return loadError("llama_model_load_from_splits", err)
	}

	if modelFreeFunc, err = lib.Prep("llama_model_free", &ffi.TypeVoid, &ffi.TypePointer); err != nil {
		return loadError("llama_model_free", err)
	}

	if initFromModelFunc, err = lib.Prep("llama_init_from_model", &ffi.TypePointer, &ffi.TypePointer, &ffiTypeContextParams); err != nil {
		return loadError("llama_init_from_model", err)
	}

	if modelChatTemplateFunc, err = lib.Prep("llama_model_chat_template", &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer); err != nil {
		return loadError("llama_model_chat_template", err)
	}

	if modelHasEncoderFunc, err = lib.Prep("llama_model_has_encoder", &ffi.TypeUint8, &ffi.TypePointer); err != nil {
		return loadError("llama_model_has_encoder", err)
	}

	if modelHasDecoderFunc, err = lib.Prep("llama_model_has_decoder", &ffi.TypeUint8, &ffi.TypePointer); err != nil {
		return loadError("llama_model_has_decoder", err)
	}

	if modelDecoderStartTokenFunc, err = lib.Prep("llama_model_decoder_start_token", &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_decoder_start_token", err)
	}

	if modelNCtxTrainFunc, err = lib.Prep("llama_model_n_ctx_train", &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_n_ctx_train", err)
	}

	if modelNEmbdFunc, err = lib.Prep("llama_model_n_embd", &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_n_embd", err)
	}

	if modelNEmbdInpFunc, err = lib.Prep("llama_model_n_embd_inp", &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_n_embd_inp", err)
	}

	if modelNEmbdOutFunc, err = lib.Prep("llama_model_n_embd_out", &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_n_embd_out", err)
	}

	if modelNEmbdNextNFunc, err = lib.Prep("llama_model_n_embd_nextn", &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_n_embd_nextn", err)
	}

	if modelNLayerFunc, err = lib.Prep("llama_model_n_layer", &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_n_layer", err)
	}

	if modelNLayerNextNFunc, err = lib.Prep("llama_model_n_layer_nextn", &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_n_layer_nextn", err)
	}

	if modelTargetLayerIDsFunc, err = lib.Prep("llama_model_target_layer_ids", &ffi.TypePointer, &ffi.TypePointer); err != nil {
		return loadError("llama_model_target_layer_ids", err)
	}

	if modelTargetLayerIDsNFunc, err = lib.Prep("llama_model_target_layer_ids_n", &ffi.TypeUint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_target_layer_ids_n", err)
	}

	if modelDFlashVariantFunc, err = lib.Prep("llama_model_dflash_variant", &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_dflash_variant", err)
	}

	if modelDFlashSelectorTopKFunc, err = lib.Prep("llama_model_dflash_selector_top_k", &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_dflash_selector_top_k", err)
	}

	if modelNHeadFunc, err = lib.Prep("llama_model_n_head", &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_n_head", err)
	}

	if modelNHeadKVFunc, err = lib.Prep("llama_model_n_head_kv", &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_n_head_kv", err)
	}

	if modelNSWAFunc, err = lib.Prep("llama_model_n_swa", &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_n_swa", err)
	}

	modelNDevicesFunc = ffi.Fun{}
	hasModelNDevices = prepStaging(lib, &modelNDevicesFunc, []string{
		"llama_model_n_devices",
		"_Z21llama_model_n_devicesPK11llama_model",
		"?llama_model_n_devices@@YAHPEBUllama_model@@@Z",
	}, &ffi.TypeSint32, &ffi.TypePointer)

	modelGetDeviceFunc = ffi.Fun{}
	hasModelGetDevice = prepStaging(lib, &modelGetDeviceFunc, []string{
		"llama_model_get_device",
		"_Z22llama_model_get_devicePK11llama_modeli",
		"?llama_model_get_device@@YAPEAUggml_backend_device@@PEBUllama_model@@H@Z",
	}, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypeSint32)

	// Older libraries do not have llama_model_n_layer_swa, so it is optional.
	modelNLayerSWAFunc = ffi.Fun{}
	hasModelNLayerSWA = false
	if modelNLayerSWAFunc, err = lib.Prep("llama_model_n_layer_swa", &ffi.TypeSint32, &ffi.TypePointer); err == nil {
		hasModelNLayerSWA = true
	}

	if modelNClsOutFunc, err = lib.Prep("llama_model_n_cls_out", &ffi.TypeUint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_n_cls_out", err)
	}

	if modelClsLabelFunc, err = lib.Prep("llama_model_cls_label", &ffi.TypePointer, &ffi.TypePointer, &ffi.TypeUint32); err != nil {
		return loadError("llama_model_cls_label", err)
	}

	// The staging header has no C linkage, so also try the C++ names.
	hasModelDecisionLabel = false
	for _, name := range []string{
		"llama_model_decision_label",
		"_Z26llama_model_decision_labelPK11llama_modelj",
		"?llama_model_decision_label@@YAPEBDPEBUllama_model@@I@Z",
	} {
		if modelDecisionLabelFunc, err = lib.Prep(name, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypeUint32); err == nil {
			hasModelDecisionLabel = true
			break
		}
	}

	if modelDescFunc, err = lib.Prep("llama_model_desc", &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypeUint64); err != nil {
		return loadError("llama_model_desc", err)
	}

	if modelFtypeFunc, err = lib.Prep("llama_model_ftype", &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_ftype", err)
	}

	if modelSizeFunc, err = lib.Prep("llama_model_size", &ffi.TypeUint64, &ffi.TypePointer); err != nil {
		return loadError("llama_model_size", err)
	}

	if modelIsRecurrentFunc, err = lib.Prep("llama_model_is_recurrent", &ffi.TypeUint8, &ffi.TypePointer); err != nil {
		return loadError("llama_model_is_recurrent", err)
	}

	if modelIsHybridFunc, err = lib.Prep("llama_model_is_hybrid", &ffi.TypeUint8, &ffi.TypePointer); err != nil {
		return loadError("llama_model_is_hybrid", err)
	}

	if modelIsDiffusionFunc, err = lib.Prep("llama_model_is_diffusion", &ffi.TypeUint8, &ffi.TypePointer); err != nil {
		return loadError("llama_model_is_diffusion", err)
	}

	if modelRopeFreqScaleTrainFunc, err = lib.Prep("llama_model_rope_freq_scale_train", &ffi.TypeFloat, &ffi.TypePointer); err != nil {
		return loadError("llama_model_rope_freq_scale_train", err)
	}

	if modelRopeTypeFunc, err = lib.Prep("llama_model_rope_type", &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_rope_type", err)
	}

	if modelMetaValStrFunc, err = lib.Prep("llama_model_meta_val_str", &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer, &ffiTypeSize); err != nil {
		return loadError("llama_model_meta_val_str", err)
	}

	if modelMetaCountFunc, err = lib.Prep("llama_model_meta_count", &ffi.TypeSint32, &ffi.TypePointer); err != nil {
		return loadError("llama_model_meta_count", err)
	}

	if modelMetaKeyByIndexFunc, err = lib.Prep("llama_model_meta_key_by_index", &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypePointer, &ffiTypeSize); err != nil {
		return loadError("llama_model_meta_key_by_index", err)
	}

	if modelMetaValStrByIndexFunc, err = lib.Prep("llama_model_meta_val_str_by_index", &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypePointer, &ffiTypeSize); err != nil {
		return loadError("llama_model_meta_val_str_by_index", err)
	}

	if modelMetaKeyStrFunc, err = lib.Prep("llama_model_meta_key_str", &ffi.TypePointer, &ffi.TypeSint32); err != nil {
		return loadError("llama_model_meta_key_str", err)
	}

	// Older libraries do not have the array metadata API, so it is optional.
	hasModelMetaArr = false
	if modelMetaArrNFunc, err = lib.Prep("llama_model_meta_arr_n", &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer); err == nil {
		if modelMetaArrStrFunc, err = lib.Prep("llama_model_meta_arr_str", &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypeSint32); err == nil {
			hasModelMetaArr = true
		}
	}

	if modelQuantizeDefaultParamsFunc, err = lib.Prep("llama_model_quantize_default_params", &ffiTypeModelQuantizeParams); err != nil {
		return loadError("llama_model_quantize_default_params", err)
	}

	if modelQuantizeFunc, err = lib.Prep("llama_model_quantize", &ffi.TypeUint32, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer); err != nil {
		return loadError("llama_model_quantize", err)
	}

	if modelSaveToFileFunc, err = lib.Prep("llama_model_save_to_file", &ffi.TypeVoid, &ffi.TypePointer, &ffi.TypePointer); err != nil {
		return loadError("llama_model_save_to_file", err)
	}

	if modelNParamsFunc, err = lib.Prep("llama_model_n_params", &ffi.TypeUint64, &ffi.TypePointer); err != nil {
		return loadError("llama_model_n_params", err)
	}

	if splitPathFunc, err = lib.Prep("llama_split_path", &ffi.TypeSint32, &ffi.TypePointer, &ffiTypeSize, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeSint32); err != nil {
		return loadError("llama_split_path", err)
	}

	if splitPrefixFunc, err = lib.Prep("llama_split_prefix", &ffi.TypeSint32, &ffi.TypePointer, &ffiTypeSize, &ffi.TypePointer, &ffi.TypeSint32, &ffi.TypeSint32); err != nil {
		return loadError("llama_split_prefix", err)
	}

	return nil
}

// ModelDefaultParams returns default parameters for loading a Model.
func ModelDefaultParams() ModelParams {
	var p ModelParams
	modelDefaultParamsFunc.Call(unsafe.Pointer(&p))
	return p
}

// ModelLoadFromFile loads a Model from a GGUF file.
func ModelLoadFromFile(pathModel string, params ModelParams) (Model, error) {
	var model Model
	if _, err := os.Stat(pathModel); os.IsNotExist(err) {
		// no such file
		return model, err
	}

	file := &[]byte(pathModel + "\x00")[0]
	modelLoadFromFileFunc.Call(unsafe.Pointer(&model), unsafe.Pointer(&file), unsafe.Pointer(&params))
	if model == 0 {
		return model, errors.New("failed to load model")
	}

	return model, nil
}

// ModelLoadFromSplits loads a Model from multiple split files.
// The paths slice must be in the correct order.
func ModelLoadFromSplits(paths []string, params ModelParams) (Model, error) {
	var model Model
	if len(paths) == 0 {
		return model, errors.New("no paths provided")
	}

	// Allocate C array of pointers to null-terminated strings
	cStrs := make([]*byte, len(paths))
	for i := range paths {
		cStrs[i] = &[]byte(paths[i] + "\x00")[0]
	}
	cPaths := unsafe.Pointer(&cStrs[0])
	nPaths := uint64(len(paths))

	modelLoadFromSplitsFunc.Call(unsafe.Pointer(&model), &cPaths, &nPaths, unsafe.Pointer(&params))
	if model == 0 {
		return model, errors.New("failed to load model from splits")
	}

	return model, nil
}

// ModelFree frees a previously opened model.
func ModelFree(model Model) error {
	if model == 0 {
		return errors.New("invalid model")
	}
	// Drop the cached vocabulary size before the handle goes away, so a
	// later model allocated at the same address starts from a fresh bound.
	forgetVocabSize(ModelGetVocab(model))
	modelFreeFunc.Call(nil, unsafe.Pointer(&model))
	return nil
}

// InitFromModel initializes a previously loaded Model, and then returns a new Context.
// A NThreads of 0 comes from [ModelThreads] and a NThreadsBatch of 0 from [Threads].
func InitFromModel(model Model, params ContextParams) (Context, error) {
	var ctx Context
	if model == 0 {
		return ctx, errors.New("invalid model")
	}
	if params.NThreads == 0 {
		params.NThreads = ModelThreads(model)
	}
	if params.NThreadsBatch == 0 {
		params.NThreadsBatch = Threads()
	}
	initFromModelFunc.Call(unsafe.Pointer(&ctx), unsafe.Pointer(&model), unsafe.Pointer(&params))

	if ctx == 0 {
		return ctx, errors.New("failed to initialize model")
	}
	return ctx, nil
}

// ModelChatTemplate returns a named chat template for the Model.
func ModelChatTemplate(model Model, name string) string {
	if model == 0 {
		return ""
	}
	var template *byte
	var n *byte
	if len(name) > 0 {
		n = &[]byte(name + "\x00")[0]
	}
	modelChatTemplateFunc.Call(unsafe.Pointer(&template), unsafe.Pointer(&model), unsafe.Pointer(&n))

	return utils.BytePtrToString(template)
}

// ModelHasEncoder returns if the Model has an encoder.
func ModelHasEncoder(model Model) bool {
	if model == 0 {
		return false
	}
	var result ffi.Arg
	modelHasEncoderFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))

	return result.Bool()
}

// ModelHasDecoder returns if the Model has an decoder.
func ModelHasDecoder(model Model) bool {
	if model == 0 {
		return false
	}
	var result ffi.Arg
	modelHasDecoderFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))

	return result.Bool()
}

// ModelDecoderStartToken returns the start Token for the Model's decoder.
func ModelDecoderStartToken(model Model) Token {
	if model == 0 {
		return TokenNull
	}
	var result ffi.Arg
	modelDecoderStartTokenFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))

	return Token(result)
}

// ModelNCtxTrain returns the number of context tokens used during training.
func ModelNCtxTrain(model Model) int32 {
	if model == 0 {
		return 0
	}
	var result ffi.Arg
	modelNCtxTrainFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))

	return int32(result)
}

// ModelNEmbd returns the embedding size of the Model.
func ModelNEmbd(model Model) int32 {
	if model == 0 {
		return 0
	}
	var result ffi.Arg
	modelNEmbdFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))

	return int32(result)
}

// ModelNEmbdInp returns the input embedding size of the Model.
func ModelNEmbdInp(model Model) int32 {
	if model == 0 {
		return 0
	}
	var result ffi.Arg
	modelNEmbdInpFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))

	return int32(result)
}

// ModelNEmbdOut returns the output embedding size of the Model.
func ModelNEmbdOut(model Model) int32 {
	if model == 0 {
		return 0
	}
	var result ffi.Arg
	modelNEmbdOutFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))
	return int32(result)
}

// ModelNEmbdNextN returns the row width of the NextN hidden state of the Model.
// It can be wider than [ModelNEmbdOut], for example on models with hyper-connections.
func ModelNEmbdNextN(model Model) int32 {
	if model == 0 {
		return 0
	}
	var result ffi.Arg
	modelNEmbdNextNFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))
	return int32(result)
}

// ModelNLayer returns the number of layers in the Model.
func ModelNLayer(model Model) int32 {
	if model == 0 {
		return 0
	}
	var result ffi.Arg
	modelNLayerFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))

	return int32(result)
}

// ModelNLayerNextN returns the number of layers in the next-n model.
func ModelNLayerNextN(model Model) int32 {
	if model == 0 {
		return 0
	}
	var result ffi.Arg
	modelNLayerNextNFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))

	return int32(result)
}

// ModelTargetLayerIDs returns a copy of the target model layer IDs that a draft model reads features from.
// It returns nil when the model declares none.
func ModelTargetLayerIDs(model Model) []int32 {
	if model == 0 {
		return nil
	}
	var n ffi.Arg
	modelTargetLayerIDsNFunc.Call(unsafe.Pointer(&n), unsafe.Pointer(&model))
	if uint32(n) == 0 {
		return nil
	}

	var ids *int32
	modelTargetLayerIDsFunc.Call(unsafe.Pointer(&ids), unsafe.Pointer(&model))
	if ids == nil {
		return nil
	}

	return slices.Clone(unsafe.Slice(ids, uint32(n)))
}

// ModelDFlashVariant returns the DFlash variant of a draft model, or DFlashVariantNone.
func ModelDFlashVariant(model Model) DFlashVariant {
	if model == 0 {
		return DFlashVariantNone
	}
	var result ffi.Arg
	modelDFlashVariantFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))

	return DFlashVariant(int32(result))
}

// ModelDFlashSelectorTopK returns how many candidate tokens a DFlash2 draft keeps per block position.
// It returns 0 when the model has no selector head.
func ModelDFlashSelectorTopK(model Model) int32 {
	if model == 0 {
		return 0
	}
	var result ffi.Arg
	modelDFlashSelectorTopKFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))

	return int32(result)
}

// ModelNHead returns the number of attention heads in the Model.
func ModelNHead(model Model) int32 {
	if model == 0 {
		return 0
	}
	var result ffi.Arg
	modelNHeadFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))

	return int32(result)
}

// ModelNHeadKV returns the number of key/value attention heads in the Model.
func ModelNHeadKV(model Model) int32 {
	if model == 0 {
		return 0
	}
	var result ffi.Arg
	modelNHeadKVFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))

	return int32(result)
}

// ModelNSWA returns the effective sliding-window attention (SWA) window size in tokens.
// It returns 0 when the model does not use sliding-window attention.
func ModelNSWA(model Model) int32 {
	if model == 0 {
		return 0
	}
	var result ffi.Arg
	modelNSWAFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))

	return int32(result)
}

// ModelNDevices returns the number of devices selected for model.
// A missing function returns ErrModelNoNDevices, distinct from a count of zero.
func ModelNDevices(model Model) (int32, error) {
	if !hasModelNDevices {
		return 0, ErrModelNoNDevices
	}
	if model == 0 {
		return 0, errors.New("invalid model")
	}
	var result ffi.Arg
	modelNDevicesFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))
	return int32(result), nil
}

// ModelGetDevice returns the device selected for model at index i, or zero if i is out of range.
// A missing function returns ErrModelNoGetDevice.
func ModelGetDevice(model Model, i int32) (GGMLBackendDevice, error) {
	if !hasModelGetDevice {
		return 0, ErrModelNoGetDevice
	}
	if model == 0 {
		return 0, errors.New("invalid model")
	}
	var device GGMLBackendDevice
	modelGetDeviceFunc.Call(unsafe.Pointer(&device), unsafe.Pointer(&model), &i)
	return device, nil
}

// ModelNLayerSWA returns the number of effective sliding-window attention (SWA) layers
// in the Model, excluding NextN layers.
// It returns ErrModelNoNLayerSWA when the loaded llama.cpp library does not export
// llama_model_n_layer_swa, distinguishing missing-symbol availability from a valid 0 count.
func ModelNLayerSWA(model Model) (int32, error) {
	if !hasModelNLayerSWA {
		return 0, ErrModelNoNLayerSWA
	}
	if model == 0 {
		return 0, nil
	}
	var result ffi.Arg
	modelNLayerSWAFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))

	return int32(result), nil
}

// ModelNClsOut returns the number of classifier outputs (only valid for classifier models).
func ModelNClsOut(model Model) uint32 {
	if model == 0 {
		return 0
	}
	var nClsOut ffi.Arg
	modelNClsOutFunc.Call(unsafe.Pointer(&nClsOut), unsafe.Pointer(&model))
	return uint32(nClsOut)
}

// ModelClsLabel returns the label of a classifier output by index.
func ModelClsLabel(model Model, index uint32) string {
	if model == 0 {
		return ""
	}
	var labelPtr *byte
	modelClsLabelFunc.Call(unsafe.Pointer(&labelPtr), unsafe.Pointer(&model), &index)

	if labelPtr == nil {
		return ""
	}

	return utils.BytePtrToString(labelPtr)
}

// ModelDecisionLabel returns the decision answer label at index from the model metadata.
// It returns an empty string past the last label, and keeps the label whitespace as is.
func ModelDecisionLabel(model Model, index uint32) (string, error) {
	if !hasModelDecisionLabel {
		return "", ErrModelNoDecisionLabel
	}
	if model == 0 {
		return "", nil
	}
	var labelPtr *byte
	modelDecisionLabelFunc.Call(unsafe.Pointer(&labelPtr), unsafe.Pointer(&model), &index)

	if labelPtr == nil {
		return "", nil
	}

	return utils.BytePtrToString(labelPtr), nil
}

// ModelDesc retrieves a string describing the model type.
// Returns an empty string on failure.
func ModelDesc(model Model) string {
	if model == 0 {
		return ""
	}

	desc, _ := metaStr(128, func(b *byte, bLen uint64) int32 {
		var result ffi.Arg
		modelDescFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model), unsafe.Pointer(&b), &bLen)
		return int32(result)
	})

	return desc
}

// ModelFtype retrieves the model's ftype (quantization type).
func ModelFtype(model Model) Ftype {
	if model == 0 {
		return FtypeGUESSED
	}
	var ftype ffi.Arg
	modelFtypeFunc.Call(unsafe.Pointer(&ftype), unsafe.Pointer(&model))
	return Ftype(int32(ftype))
}

// ModelSize returns the total size of all tensors in the model in bytes.
func ModelSize(model Model) uint64 {
	if model == 0 {
		return 0
	}
	var size ffi.Arg
	modelSizeFunc.Call(unsafe.Pointer(&size), unsafe.Pointer(&model))
	return uint64(size)
}

// ModelIsRecurrent returns true if the model is recurrent.
func ModelIsRecurrent(model Model) bool {
	if model == 0 {
		return false
	}
	var result ffi.Arg
	modelIsRecurrentFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))
	return result.Bool()
}

// ModelIsHybrid returns true if the model is hybrid.
func ModelIsHybrid(model Model) bool {
	if model == 0 {
		return false
	}
	var result ffi.Arg
	modelIsHybridFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))
	return result.Bool()
}

// ModelIsDiffusion returns true if the model is diffusion-based.
func ModelIsDiffusion(model Model) bool {
	if model == 0 {
		return false
	}
	var result ffi.Arg
	modelIsDiffusionFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))
	return result.Bool()
}

// ModelRopeFreqScaleTrain retrieves the model's RoPE frequency scaling factor.
func ModelRopeFreqScaleTrain(model Model) float32 {
	if model == 0 {
		return 0.0
	}

	// A float return must use a float32 buffer: libffi writes only the low
	// 4 bytes and leaves the high word untouched, and float32(ffi.Arg) would
	// be a numeric conversion rather than a bit reinterpretation.
	var freqScale float32
	modelRopeFreqScaleTrainFunc.Call(unsafe.Pointer(&freqScale), unsafe.Pointer(&model))
	return freqScale
}

// ModelRopeType retrieves the RoPE type of the model.
func ModelRopeType(model Model) RoPEType {
	if model == 0 {
		return RoPETypeNone
	}
	var ropeType ffi.Arg
	modelRopeTypeFunc.Call(unsafe.Pointer(&ropeType), unsafe.Pointer(&model))
	return RoPEType(int32(ropeType))
}

// Warmup is to warm-up a model.
// It processes a representative batch of tokens (32) to trigger GPU kernel JIT
// compilation for common tensor shapes, reducing latency on first real request.
func Warmup(lctx Context, model Model) error {
	if lctx == 0 || model == 0 {
		return errors.New("invalid context or model")
	}

	vocab := ModelGetVocab(model)

	bos := VocabBOS(vocab)
	eos := VocabEOS(vocab)

	// Build a representative batch of 32 tokens for proper kernel warmup.
	// This triggers CUDA/Metal JIT compilation for common batch sizes.
	const warmupBatchSize = 32
	tokens := make([]Token, 0, warmupBatchSize)

	// Start with BOS token if available.
	if bos != TokenNull {
		tokens = append(tokens, bos)
	}

	// Fill remaining slots with valid tokens (cycling through a small vocab range).
	vocabSize := VocabNTokens(vocab)
	if vocabSize <= 0 {
		vocabSize = 32000 // Reasonable default
	}

	for len(tokens) < warmupBatchSize-1 {
		// Use modulo to stay within vocab bounds, avoiding special tokens.
		tokenID := Token((len(tokens) + 100) % int(vocabSize))
		tokens = append(tokens, tokenID)
	}

	// End with EOS token if available.
	if eos != TokenNull {
		tokens = append(tokens, eos)
	} else if len(tokens) < warmupBatchSize {
		tokens = append(tokens, 0)
	}

	mem, err := GetMemory(lctx)
	if err != nil {
		return err
	}

	batch, err := BatchExtInit(lctx)
	if err != nil {
		return err
	}
	defer BatchExtFree(batch)

	// A model that rejects the warmup tokens is not an error.
	if ModelHasEncoder(model) {
		warmupProcess(lctx, mem, batch, ProcessTypeEncode, tokens)

		start := ModelDecoderStartToken(model)
		if start == TokenNull {
			start = bos
		}
		tokens = []Token{start}
	}

	if ModelHasDecoder(model) {
		warmupProcess(lctx, mem, batch, ProcessTypeDecode, tokens)
	}

	if err := MemoryClear(mem, true); err != nil {
		return err
	}

	Synchronize(lctx)

	return nil
}

// warmupProcess runs tokens in sequence 0 after what the memory already holds.
func warmupProcess(ctx Context, mem Memory, batch BatchExt, typ ProcessType, tokens []Token) error {
	if err := BatchExtClear(batch); err != nil {
		return err
	}

	var pos Pos
	if mem != 0 {
		last, err := MemorySeqPosMax(mem, 0)
		if err != nil {
			return err
		}
		pos = last + 1
	}

	tokens = tokens[:min(len(tokens), int(NBatch(ctx)))]
	for i, token := range tokens {
		idx, err := BatchExtAddToken(batch, 0, token)
		if err != nil {
			return err
		}
		if err := BatchExtSetPos(batch, idx, pos+Pos(i)); err != nil {
			return err
		}
		if err := BatchExtSetOutputLogits(batch, idx, i == len(tokens)-1); err != nil {
			return err
		}
	}

	ret, err := Process(ctx, typ, batch)
	if err != nil {
		return err
	}
	if ret != 0 {
		return fmt.Errorf("warmup returned %d", ret)
	}

	return nil
}

// metaStr reads a string out of one of the llama.cpp metadata accessors.
//
// Those accessors write through snprintf and so return the would-be length
// rather than what they actually wrote: a result that reaches the buffer size
// means the value did not fit and the buffer holds a truncated, NUL-terminated
// prefix. The reported length is exact, so grow the buffer to it and ask
// again. size is the initial buffer size, chosen to make that second call
// unnecessary for all but the largest values.
func metaStr(size int, call func(b *byte, bLen uint64) int32) (string, bool) {
	buf := make([]byte, size)
	n := call(unsafe.SliceData(buf), uint64(len(buf)))
	if n < 0 {
		return "", false
	}

	if int(n) >= len(buf) {
		buf = make([]byte, int(n)+1)
		if n = call(unsafe.SliceData(buf), uint64(len(buf))); n < 0 || int(n) >= len(buf) {
			return "", false
		}
	}

	// string() copies, so the buffer itself is not retained
	return string(buf[:n]), true
}

// ModelMetaValStr gets metadata value as a string by key name.
// Returns the string and true on success, or "" and false on failure.
// The buffer grows as needed, so values of any length are returned in full.
//
// A key holding an interior NUL is rejected: it cannot be represented as a C
// string, and passing the resulting nil pointer through to llama.cpp would be
// dereferenced there rather than reported back.
func ModelMetaValStr(model Model, key string) (string, bool) {
	if model == 0 {
		return "", false
	}

	keyPtr, err := utils.BytePtrFromString(key)
	if err != nil {
		return "", false
	}

	return metaStr(32768, func(b *byte, bLen uint64) int32 {
		var result ffi.Arg
		modelMetaValStrFunc.Call(
			unsafe.Pointer(&result),
			unsafe.Pointer(&model),
			unsafe.Pointer(&keyPtr),
			unsafe.Pointer(&b),
			&bLen,
		)
		return int32(result)
	})
}

// ModelMetaCount gets the number of metadata key/value pairs.
func ModelMetaCount(model Model) int32 {
	if model == 0 {
		return 0
	}
	var result ffi.Arg
	modelMetaCountFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))
	return int32(result)
}

// ModelMetaKeyByIndex gets metadata key name by index.
// Returns the string and true on success, or "" and false on failure.
// The buffer grows as needed, so keys of any length are returned in full.
func ModelMetaKeyByIndex(model Model, i int32) (string, bool) {
	if model == 0 {
		return "", false
	}

	return metaStr(128, func(b *byte, bLen uint64) int32 {
		var result ffi.Arg
		modelMetaKeyByIndexFunc.Call(
			unsafe.Pointer(&result),
			unsafe.Pointer(&model),
			&i,
			unsafe.Pointer(&b),
			&bLen)
		return int32(result)
	})
}

// ModelMetaValStrByIndex gets metadata value as a string by index.
// Returns the string and true on success, or "" and false on failure.
// The buffer grows as needed, so values of any length are returned in full.
func ModelMetaValStrByIndex(model Model, i int32) (string, bool) {
	if model == 0 {
		return "", false
	}

	return metaStr(32768, func(b *byte, bLen uint64) int32 {
		var result ffi.Arg
		modelMetaValStrByIndexFunc.Call(
			unsafe.Pointer(&result),
			unsafe.Pointer(&model),
			&i,
			unsafe.Pointer(&b),
			&bLen)
		return int32(result)
	})
}

// ModelMetaKeyStr returns the metadata key name for a given enum key.
// Returns an empty string if the key is invalid.
func ModelMetaKeyStr(key ModelMetaKey) string {
	var ptr *byte
	modelMetaKeyStrFunc.Call(unsafe.Pointer(&ptr), &key)
	if ptr == nil {
		return ""
	}
	return utils.BytePtrToString(ptr)
}

// ModelMetaArrN returns the number of elements in the metadata string array key, or -1 if there is no such array.
// Only the tokenizer.tts_dicts and tokenizer.tts_dict.* arrays are available.
func ModelMetaArrN(model Model, key string) (int32, error) {
	if !hasModelMetaArr {
		return -1, ErrModelNoMetaArr
	}
	if model == 0 {
		return -1, errors.New("invalid model handle")
	}
	keyPtr, err := utils.BytePtrFromString(key)
	if err != nil {
		return -1, err
	}

	var result ffi.Arg
	modelMetaArrNFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model), unsafe.Pointer(&keyPtr))
	return int32(result), nil
}

// ModelMetaArrStr returns element i of the metadata string array key.
// It returns false when there is no such array or i is out of range.
func ModelMetaArrStr(model Model, key string, i int32) (string, bool, error) {
	if !hasModelMetaArr {
		return "", false, ErrModelNoMetaArr
	}
	if model == 0 {
		return "", false, errors.New("invalid model handle")
	}
	keyPtr, err := utils.BytePtrFromString(key)
	if err != nil {
		return "", false, err
	}

	var ptr *byte
	modelMetaArrStrFunc.Call(unsafe.Pointer(&ptr), unsafe.Pointer(&model), unsafe.Pointer(&keyPtr), &i)
	if ptr == nil {
		return "", false, nil
	}
	return utils.BytePtrToString(ptr), true, nil
}

// SetTensorBufOverrides sets tensor buffer overrides for Mixture of Experts (MoE) execution.
// The slice must be sentinel-terminated: the last element must have Pattern == nil.
// The caller must keep the slice alive (e.g., via runtime.KeepAlive) until the
// model load call using these params completes.
func (p *ModelParams) SetTensorBufOverrides(overrides []TensorBuftOverride) error {
	if len(overrides) == 0 {
		p.TensorBuftOverrides = uintptr(0)
		return nil
	}

	if overrides[len(overrides)-1].Pattern != nil {
		return errors.New("SetTensorBufOverrides: slice must be sentinel-terminated (last element Pattern must be nil)")
	}

	p.TensorBuftOverrides = uintptr(unsafe.Pointer(&overrides[0]))

	return nil
}

var (
	progressCallbackCif  *ffi.Cif
	progressCallbackFn   uintptr
	progressCallbackOnce sync.Once
	progressCallbacks    sync.Map // closure address to ProgressCallback
	progressClosures     sync.Map // code address to *ffi.Closure
	sizeOfClosure        = unsafe.Sizeof(ffi.Closure{})
)

// initProgressCallback creates the one Go callback that every progress closure
// shares, since purego callback slots are never released.
func initProgressCallback() {
	progressCallbackFn = ffi.NewCallback(func(cif *ffi.Cif, ret unsafe.Pointer, args *unsafe.Pointer, userData unsafe.Pointer) uintptr {
		if args == nil || ret == nil {
			return 1 // error
		}

		v, ok := progressCallbacks.Load(uintptr(userData))
		if !ok {
			*(*uint8)(ret) = 1
			return 0
		}

		arg := unsafe.Slice(args, cif.NArgs)
		progress := *(*float32)(arg[0])
		userDataPtr := *(*uintptr)(arg[1])
		*(*uint8)(ret) = v.(ProgressCallback)(progress, userDataPtr)
		return 0
	})

	progressCallbackCif = new(ffi.Cif)
	if status := ffi.PrepCif(progressCallbackCif, ffi.DefaultAbi, 2, &ffi.TypeUint8, &ffi.TypeFloat, &ffi.TypePointer); status != ffi.OK {
		panic(status)
	}
}

// freeProgressCallback frees a closure made by SetProgressCallback. Any other code address is left alone.
func freeProgressCallback(code uintptr) {
	v, ok := progressClosures.LoadAndDelete(code)
	if !ok {
		return
	}
	closure := v.(*ffi.Closure)
	progressCallbacks.Delete(uintptr(unsafe.Pointer(closure)))
	ffi.ClosureFree(closure)
}

// SetProgressCallback sets a progress callback for model loading. Pass nil to clear it.
// It frees the closure set before, so do not load with a copy of p made before this call.
func (p *ModelParams) SetProgressCallback(cb ProgressCallback) {
	freeProgressCallback(p.ProgressCallback)
	if cb == nil {
		p.ProgressCallback = uintptr(0)
		return
	}

	progressCallbackOnce.Do(initProgressCallback)

	var progressCallbackCode unsafe.Pointer
	closure := ffi.ClosureAlloc(sizeOfClosure, &progressCallbackCode)
	if closure == nil {
		p.ProgressCallback = uintptr(0)
		return
	}

	progressCallbacks.Store(uintptr(unsafe.Pointer(closure)), cb)
	progressClosures.Store(uintptr(progressCallbackCode), closure)
	if status := ffi.PrepClosureLoc(closure, progressCallbackCif, progressCallbackFn, unsafe.Pointer(closure), progressCallbackCode); status != ffi.OK {
		panic(status)
	}

	p.ProgressCallback = uintptr(progressCallbackCode)
}

// SetDevices sets the devices to be used for model execution.
// The slice must be NULL-terminated: the last element must be 0.
// The caller must keep the slice alive (e.g., via runtime.KeepAlive) until
// the model load call using these params completes.
//
// To run on the CPU, use [ModelParams.SetCPUOnly] instead of naming the CPU
// here. llama.cpp creates a second CPU backend for a device list and runs the
// graph on it, which leaves the context's thread pool with no work.
func (p *ModelParams) SetDevices(devices []GGMLBackendDevice) error {
	if len(devices) == 0 {
		p.Devices = uintptr(0)
		return nil
	}

	if devices[len(devices)-1] != 0 {
		return errors.New("SetDevices: slice must be NULL-terminated (last element must be 0)")
	}

	p.Devices = uintptr(unsafe.Pointer(&devices[0]))

	return nil
}

// SetCPUOnly makes the model run on the CPU. It keeps every layer in system
// memory and names no device.
//
// This is the right way to run on the CPU. A device list that names the CPU
// makes llama.cpp create a second CPU backend and run the graph on it, while
// [AttachThreadpool] attaches the pool to the first one. The system then
// places the threads, which costs speed on a hybrid machine. See
// [NewPerformanceThreadpool].
func (p *ModelParams) SetCPUOnly() {
	p.NGpuLayers = 0
	p.Devices = uintptr(0)
}

// ModelQuantizeDefaultParams returns default parameters for model quantization.
func ModelQuantizeDefaultParams() ModelQuantizeParams {
	var p ModelQuantizeParams
	modelQuantizeDefaultParamsFunc.Call(unsafe.Pointer(&p))
	return p
}

// ModelQuantize quantizes a model from an input file to an output file using the specified parameters.
func ModelQuantize(fnameInp, fnameOut string, params *ModelQuantizeParams) uint32 {
	fileInp, err := utils.BytePtrFromString(fnameInp)
	if err != nil {
		return 0
	}

	fileOut, err := utils.BytePtrFromString(fnameOut)
	if err != nil {
		return 0
	}

	var result ffi.Arg
	modelQuantizeFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&fileInp), unsafe.Pointer(&fileOut), unsafe.Pointer(&params))
	return uint32(result)
}

// ModelSaveToFile saves the model to a file.
func ModelSaveToFile(model Model, pathModel string) {
	if model == 0 {
		return
	}
	path, err := utils.BytePtrFromString(pathModel)
	if err != nil {
		return
	}
	modelSaveToFileFunc.Call(nil, unsafe.Pointer(&model), unsafe.Pointer(&path))
}

// ModelNParams returns the total number of parameters in the model.
func ModelNParams(model Model) uint64 {
	if model == 0 {
		return 0
	}
	var result ffi.Arg
	modelNParamsFunc.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))
	return uint64(result)
}

// SplitPath builds a split GGUF final path for the given chunk.
// For example: SplitPath("/models/ggml-model-q4_0", 2, 4) returns "/models/ggml-model-q4_0-00002-of-00004.gguf"
// Returns the path string and the length, or empty string on failure.
func SplitPath(pathPrefix string, splitNo, splitCount int32) (string, int32) {
	buf := make([]byte, 1024)
	b := unsafe.SliceData(buf)
	bLen := uint64(len(buf))

	prefix, err := utils.BytePtrFromString(pathPrefix)
	if err != nil {
		return "", -1
	}

	var result ffi.Arg
	splitPathFunc.Call(
		unsafe.Pointer(&result),
		unsafe.Pointer(&b),
		&bLen,
		unsafe.Pointer(&prefix),
		&splitNo,
		&splitCount,
	)

	length := int32(result)
	if length < 0 || int(length) >= len(buf) {
		return "", length
	}

	value := make([]byte, length)
	copy(value, buf[:length])

	return string(value), length
}

// SplitPrefix extracts the path prefix from the split_path if the split_no and split_count match.
// For example: SplitPrefix("/models/ggml-model-q4_0-00002-of-00004.gguf", 2, 4) returns "/models/ggml-model-q4_0"
// Returns the prefix string and the length, or empty string on failure.
func SplitPrefix(splitPath string, splitNo, splitCount int32) (string, int32) {
	buf := make([]byte, 1024)
	b := unsafe.SliceData(buf)
	bLen := uint64(len(buf))

	path, err := utils.BytePtrFromString(splitPath)
	if err != nil {
		return "", -1
	}

	var result ffi.Arg
	splitPrefixFunc.Call(
		unsafe.Pointer(&result),
		unsafe.Pointer(&b),
		&bLen,
		unsafe.Pointer(&path),
		&splitNo,
		&splitCount,
	)

	length := int32(result)
	if length < 0 || int(length) >= len(buf) {
		return "", length
	}

	value := make([]byte, length)
	copy(value, buf[:length])

	return string(value), length
}
