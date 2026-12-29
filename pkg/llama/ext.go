package llama

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/hybridgroup/yzma/pkg/loader"
	"github.com/jupiterrider/ffi"
)

// ErrExtNotFound means the llama.cpp library does not export an optional llama-ext function.
// Use errors.Is to tell it from a valid zero or false result.
var ErrExtNotFound = errors.New("function not found in library")

// extFunc is an optional function from llama-ext.h. That header has no C linkage, so it is
// looked up by its C name and its Itanium and MSVC names.
type extFunc struct {
	name string
	fn   ffi.Fun
	ok   bool
}

func (f *extFunc) prep(lib loader.Lib, names []string, ret *ffi.Type, args ...*ffi.Type) {
	f.name = names[0]
	f.ok = prepStaging(lib, &f.fn, names, ret, args...)
}

func (f *extFunc) missing() error {
	if f.ok {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrExtNotFound, f.name)
}

var (
	// LLAMA_API size_t llama_model_lazy_size(const struct llama_model * model);
	modelLazySizeExt extFunc

	// LLAMA_API uint32_t llama_model_n_layer_offload(const struct llama_model * model);
	modelNLayerOffloadExt extFunc

	// LLAMA_API size_t llama_get_memory_available();
	getMemoryAvailableExt extFunc

	// LLAMA_API size_t llama_model_moe_cache_host_experts_size(const struct llama_model * model);
	modelMoECacheHostExpertsSizeExt extFunc

	// LLAMA_API uint32_t llama_model_moe_cache_borrow_n_tokens(const struct llama_model * model, ggml_backend_dev_t dev);
	modelMoECacheBorrowNTokensExt extFunc

	// LLAMA_API size_t llama_get_moe_cache_borrow_size(const struct llama_context * ctx, ggml_backend_dev_t dev);
	getMoECacheBorrowSizeExt extFunc

	// LLAMA_API bool llama_get_compute_shareable(const struct llama_context * ctx);
	getComputeShareableExt extFunc

	// LLAMA_API bool llama_uses_kv_rows(const struct llama_context * ctx);
	usesKVRowsExt extFunc

	// LLAMA_API bool llama_set_embeddings_layer_inp_attn(struct llama_context * ctx, bool value);
	setEmbeddingsLayerInpAttnExt extFunc
)

func loadExtFuncs(lib loader.Lib) {
	modelLazySizeExt.prep(lib, []string{
		"llama_model_lazy_size",
		"_Z21llama_model_lazy_sizePK11llama_model",
		"?llama_model_lazy_size@@YA_KPEBUllama_model@@@Z",
	}, &ffiTypeSize, &ffi.TypePointer)

	modelNLayerOffloadExt.prep(lib, []string{
		"llama_model_n_layer_offload",
		"_Z27llama_model_n_layer_offloadPK11llama_model",
		"?llama_model_n_layer_offload@@YAIPEBUllama_model@@@Z",
	}, &ffi.TypeUint32, &ffi.TypePointer)

	getMemoryAvailableExt.prep(lib, []string{
		"llama_get_memory_available",
		"_Z26llama_get_memory_availablev",
		"?llama_get_memory_available@@YA_KXZ",
	}, &ffiTypeSize)

	modelMoECacheHostExpertsSizeExt.prep(lib, []string{
		"llama_model_moe_cache_host_experts_size",
		"_Z39llama_model_moe_cache_host_experts_sizePK11llama_model",
		"?llama_model_moe_cache_host_experts_size@@YA_KPEBUllama_model@@@Z",
	}, &ffiTypeSize, &ffi.TypePointer)

	modelMoECacheBorrowNTokensExt.prep(lib, []string{
		"llama_model_moe_cache_borrow_n_tokens",
		"_Z37llama_model_moe_cache_borrow_n_tokensPK11llama_modelP19ggml_backend_device",
		"?llama_model_moe_cache_borrow_n_tokens@@YAIPEBUllama_model@@PEAUggml_backend_device@@@Z",
	}, &ffi.TypeUint32, &ffi.TypePointer, &ffi.TypePointer)

	getMoECacheBorrowSizeExt.prep(lib, []string{
		"llama_get_moe_cache_borrow_size",
		"_Z31llama_get_moe_cache_borrow_sizePK13llama_contextP19ggml_backend_device",
		"?llama_get_moe_cache_borrow_size@@YA_KPEBUllama_context@@PEAUggml_backend_device@@@Z",
	}, &ffiTypeSize, &ffi.TypePointer, &ffi.TypePointer)

	getComputeShareableExt.prep(lib, []string{
		"llama_get_compute_shareable",
		"_Z27llama_get_compute_shareablePK13llama_context",
		"?llama_get_compute_shareable@@YA_NPEBUllama_context@@@Z",
	}, &ffi.TypeUint8, &ffi.TypePointer)

	usesKVRowsExt.prep(lib, []string{
		"llama_uses_kv_rows",
		"_Z18llama_uses_kv_rowsPK13llama_context",
		"?llama_uses_kv_rows@@YA_NPEBUllama_context@@@Z",
	}, &ffi.TypeUint8, &ffi.TypePointer)

	setEmbeddingsLayerInpAttnExt.prep(lib, []string{
		"llama_set_embeddings_layer_inp_attn",
		"_Z35llama_set_embeddings_layer_inp_attnP13llama_contextb",
		"?llama_set_embeddings_layer_inp_attn@@YA_NPEAUllama_context@@_N@Z",
	}, &ffi.TypeUint8, &ffi.TypePointer, &ffi.TypeUint8)
}

var (
	errInvalidModel  = errors.New("invalid model")
	errInvalidDevice = errors.New("invalid device")
)

// ModelLazySize returns the bytes of the host tensors of the model that are read on demand from the mapped file.
func ModelLazySize(model Model) (uint64, error) {
	if err := modelLazySizeExt.missing(); err != nil {
		return 0, err
	}
	if model == 0 {
		return 0, errInvalidModel
	}
	var result ffi.Arg
	modelLazySizeExt.fn.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))
	return uint64(result), nil
}

// ModelNLayerOffload returns the number of weight layers considered for placement.
// This includes NextN layers and excludes the output layer and layers that reuse weights.
func ModelNLayerOffload(model Model) (uint32, error) {
	if err := modelNLayerOffloadExt.missing(); err != nil {
		return 0, err
	}
	if model == 0 {
		return 0, errInvalidModel
	}
	var result ffi.Arg
	modelNLayerOffloadExt.fn.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))
	return uint32(result), nil
}

// GetMemoryAvailable returns the RAM the system can give without swapping, under any cgroup limit. It is 0 if unknown.
func GetMemoryAvailable() (uint64, error) {
	if err := getMemoryAvailableExt.missing(); err != nil {
		return 0, err
	}
	var result ffi.Arg
	getMemoryAvailableExt.fn.Call(unsafe.Pointer(&result))
	return uint64(result), nil
}

// ModelMoECacheHostExpertsSize returns the bytes of experts in CPU memory that a MoE cache of the model could cache.
// It is 0 if no layer assigned to a GPU keeps all of its experts in CPU memory.
func ModelMoECacheHostExpertsSize(model Model) (uint64, error) {
	if err := modelMoECacheHostExpertsSizeExt.missing(); err != nil {
		return 0, err
	}
	if model == 0 {
		return 0, errInvalidModel
	}
	var result ffi.Arg
	modelMoECacheHostExpertsSizeExt.fn.Call(unsafe.Pointer(&result), unsafe.Pointer(&model))
	return uint64(result), nil
}

// ModelMoECacheBorrowNTokens returns the largest ubatch that leaves the compute buffer of dev to the MoE cache of the model.
// It is 0 if dev does not lend its compute buffer.
func ModelMoECacheBorrowNTokens(model Model, dev GGMLBackendDevice) (uint32, error) {
	if err := modelMoECacheBorrowNTokensExt.missing(); err != nil {
		return 0, err
	}
	if model == 0 {
		return 0, errInvalidModel
	}
	if dev == 0 {
		return 0, errInvalidDevice
	}
	var result ffi.Arg
	modelMoECacheBorrowNTokensExt.fn.Call(unsafe.Pointer(&result), unsafe.Pointer(&model), unsafe.Pointer(&dev))
	return uint32(result), nil
}

// GetMoECacheBorrowSize returns the bytes of experts that the MoE cache of ctx keeps in the compute buffer of dev
// while only small ubatches run. It is 0 if none.
func GetMoECacheBorrowSize(ctx Context, dev GGMLBackendDevice) (uint64, error) {
	if err := getMoECacheBorrowSizeExt.missing(); err != nil {
		return 0, err
	}
	if ctx == 0 {
		return 0, errInvalidContext
	}
	if dev == 0 {
		return 0, errInvalidDevice
	}
	var result ffi.Arg
	getMoECacheBorrowSizeExt.fn.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), unsafe.Pointer(&dev))
	return uint64(result), nil
}

// GetComputeShareable reports whether ctx and its paired context on the same devices use the same compute buffers.
// It is false when the MoE cache keeps experts in them.
func GetComputeShareable(ctx Context) (bool, error) {
	if err := getComputeShareableExt.missing(); err != nil {
		return false, err
	}
	if ctx == 0 {
		return false, errInvalidContext
	}
	var result ffi.Arg
	getComputeShareableExt.fn.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx))
	return result.Bool(), nil
}

// UsesKVRows reports whether ctx uses fused KV rows.
func UsesKVRows(ctx Context) (bool, error) {
	if err := usesKVRowsExt.missing(); err != nil {
		return false, err
	}
	if ctx == 0 {
		return false, errInvalidContext
	}
	var result ffi.Arg
	usesKVRowsExt.fn.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx))
	return result.Bool(), nil
}

// SetEmbeddingsLayerInpAttn makes the layer inputs from [SetEmbeddingsLayerInp] read the input of the layer attention.
// It returns false if the model has no such tap. Only hyper-connection models have one.
func SetEmbeddingsLayerInpAttn(ctx Context, value bool) (bool, error) {
	if err := setEmbeddingsLayerInpAttnExt.missing(); err != nil {
		return false, err
	}
	if ctx == 0 {
		return false, errInvalidContext
	}
	var result ffi.Arg
	setEmbeddingsLayerInpAttnExt.fn.Call(unsafe.Pointer(&result), unsafe.Pointer(&ctx), &value)
	return result.Bool(), nil
}
