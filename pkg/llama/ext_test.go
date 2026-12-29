package llama

import (
	"errors"
	"testing"
)

func extFuncs() []*extFunc {
	return []*extFunc{
		&modelLazySizeExt, &getMemoryAvailableExt, &modelMoECacheBorrowNTokensExt, &getMoECacheBorrowSizeExt,
		&getComputeShareableExt, &usesKVRowsExt, &setEmbeddingsLayerInpAttnExt,
	}
}

func TestExtMissingSymbols(t *testing.T) {
	saved := make([]bool, 0, 7)
	for _, f := range extFuncs() {
		saved = append(saved, f.ok)
		f.ok = false
	}
	defer func() {
		for i, f := range extFuncs() {
			f.ok = saved[i]
		}
	}()

	errs := []error{}
	_, err := ModelLazySize(1)
	errs = append(errs, err)
	_, err = GetMemoryAvailable()
	errs = append(errs, err)
	_, err = ModelMoECacheBorrowNTokens(1, 1)
	errs = append(errs, err)
	_, err = GetMoECacheBorrowSize(1, 1)
	errs = append(errs, err)
	_, err = GetComputeShareable(1)
	errs = append(errs, err)
	_, err = UsesKVRows(1)
	errs = append(errs, err)
	_, err = SetEmbeddingsLayerInpAttn(1, true)
	errs = append(errs, err)

	for i, err := range errs {
		if !errors.Is(err, ErrExtNotFound) {
			t.Errorf("function %d returned %v, want ErrExtNotFound", i, err)
		}
	}
}

func TestExtFunctions(t *testing.T) {
	modelFile := testModelFileName(t)

	testSetup(t)
	defer testCleanup(t)

	for _, f := range extFuncs() {
		if !f.ok {
			t.Skipf("library does not export %s", f.name)
		}
	}

	model, err := ModelLoadFromFile(modelFile, ModelDefaultParams())
	if err != nil {
		t.Fatalf("ModelLoadFromFile failed: %v", err)
	}
	defer ModelFree(model)

	ctx, err := InitFromModel(model, ContextDefaultParams())
	if err != nil {
		t.Fatalf("InitFromModel failed: %v", err)
	}
	defer Free(ctx)

	dev := GGMLBackendDeviceGet(0)

	if _, err := ModelLazySize(model); err != nil {
		t.Errorf("ModelLazySize failed: %v", err)
	}
	if _, err := GetMemoryAvailable(); err != nil {
		t.Errorf("GetMemoryAvailable failed: %v", err)
	}

	// The test model is dense, so it has no MoE cache.
	if n, err := ModelMoECacheBorrowNTokens(model, dev); err != nil || n != 0 {
		t.Errorf("ModelMoECacheBorrowNTokens = %d, %v, want 0", n, err)
	}
	if n, err := GetMoECacheBorrowSize(ctx, dev); err != nil || n != 0 {
		t.Errorf("GetMoECacheBorrowSize = %d, %v, want 0", n, err)
	}

	if _, err := GetComputeShareable(ctx); err != nil {
		t.Errorf("GetComputeShareable failed: %v", err)
	}
	if _, err := UsesKVRows(ctx); err != nil {
		t.Errorf("UsesKVRows failed: %v", err)
	}

	// Only hyper-connection models have the attention input tap.
	if ok, err := SetEmbeddingsLayerInpAttn(ctx, true); err != nil || ok {
		t.Errorf("SetEmbeddingsLayerInpAttn = %v, %v, want false", ok, err)
	}
}

func TestExtInvalidHandles(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	for _, f := range extFuncs() {
		if !f.ok {
			t.Skipf("library does not export %s", f.name)
		}
	}

	if _, err := ModelLazySize(0); err == nil {
		t.Error("ModelLazySize with zero model returned no error")
	}
	if _, err := ModelMoECacheBorrowNTokens(1, 0); err == nil {
		t.Error("ModelMoECacheBorrowNTokens with zero device returned no error")
	}
	if _, err := GetMoECacheBorrowSize(0, 1); err == nil {
		t.Error("GetMoECacheBorrowSize with zero context returned no error")
	}
	if _, err := GetComputeShareable(0); err == nil {
		t.Error("GetComputeShareable with zero context returned no error")
	}
	if _, err := UsesKVRows(0); err == nil {
		t.Error("UsesKVRows with zero context returned no error")
	}
	if _, err := SetEmbeddingsLayerInpAttn(0, true); err == nil {
		t.Error("SetEmbeddingsLayerInpAttn with zero context returned no error")
	}
}

func TestModelNLayerOffloadMissing(t *testing.T) {
	saved := modelNLayerOffloadExt.ok
	modelNLayerOffloadExt.ok = false
	defer func() { modelNLayerOffloadExt.ok = saved }()

	if n, err := ModelNLayerOffload(1); n != 0 || !errors.Is(err, ErrExtNotFound) {
		t.Errorf("ModelNLayerOffload = %d, %v, want 0, ErrExtNotFound", n, err)
	}
}

func TestModelNLayerOffload(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	if !modelNLayerOffloadExt.ok {
		t.Skipf("library does not export %s", modelNLayerOffloadExt.name)
	}
	if _, err := ModelNLayerOffload(0); !errors.Is(err, errInvalidModel) {
		t.Errorf("ModelNLayerOffload(0) returned %v, want errInvalidModel", err)
	}

	model, err := ModelLoadFromFile(testModelFileName(t), ModelDefaultParams())
	if err != nil {
		t.Fatalf("ModelLoadFromFile failed: %v", err)
	}
	defer ModelFree(model)

	// The dense test model has one set of weights per logical layer.
	n, err := ModelNLayerOffload(model)
	if want := uint32(ModelNLayer(model)); err != nil || n != want {
		t.Errorf("ModelNLayerOffload = %d, %v, want %d, nil", n, err, want)
	}
}

func TestModelMoECacheHostExpertsSizeMissing(t *testing.T) {
	saved := modelMoECacheHostExpertsSizeExt.ok
	modelMoECacheHostExpertsSizeExt.ok = false
	defer func() { modelMoECacheHostExpertsSizeExt.ok = saved }()

	if n, err := ModelMoECacheHostExpertsSize(1); n != 0 || !errors.Is(err, ErrExtNotFound) {
		t.Errorf("ModelMoECacheHostExpertsSize = %d, %v, want 0, ErrExtNotFound", n, err)
	}
}

func TestModelMoECacheHostExpertsSize(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	if !modelMoECacheHostExpertsSizeExt.ok {
		t.Skipf("library does not export %s", modelMoECacheHostExpertsSizeExt.name)
	}
	if _, err := ModelMoECacheHostExpertsSize(0); !errors.Is(err, errInvalidModel) {
		t.Errorf("ModelMoECacheHostExpertsSize(0) returned %v, want errInvalidModel", err)
	}

	model, err := ModelLoadFromFile(testModelFileName(t), ModelDefaultParams())
	if err != nil {
		t.Fatalf("ModelLoadFromFile failed: %v", err)
	}
	defer ModelFree(model)

	// The test model is dense, so it has no experts.
	if n, err := ModelMoECacheHostExpertsSize(model); err != nil || n != 0 {
		t.Errorf("ModelMoECacheHostExpertsSize = %d, %v, want 0, nil", n, err)
	}
}
