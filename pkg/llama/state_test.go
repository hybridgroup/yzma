package llama

import (
	"errors"
	"os"
	"slices"
	"testing"
	"unsafe"

	"github.com/jupiterrider/ffi"
)

func TestStateSaveFile(t *testing.T) {
	modelFile := testModelFileName(t)

	testSetup(t)
	defer testCleanup(t)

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

	// tokenize prompt
	prompt := "This is a test"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)

	if len(tokens) == 0 {
		t.Fatal("Tokenize returned zero tokens")
	}

	// create batch and decode
	batch := BatchGetOne(tokens)
	Decode(ctx, batch)

	// Use a temporary file for testing
	tmp, err := os.CreateTemp("", "test_state_save.bin")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	tmpFile := tmp.Name()
	defer os.Remove(tmpFile)
	tmp.Close()

	ok := StateSaveFile(ctx, tmpFile, tokens)
	if !ok {
		t.Fatal("StateSaveFile failed")
	}

	// Check if file was created
	if _, err := os.Stat(tmpFile); err != nil {
		t.Fatalf("StateSaveFile did not create file: %v", err)
	}

	t.Logf("StateSaveFile created file: %s", tmpFile)
}

func TestStateLoadFile(t *testing.T) {
	modelFile := testModelFileName(t)

	testSetup(t)
	defer testCleanup(t)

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

	// tokenize prompt and decode, then save state
	prompt := "This is a test"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)
	batch := BatchGetOne(tokens)
	Decode(ctx, batch)

	tmp, err := os.CreateTemp("", "test_state_load.bin")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	tmpFile := tmp.Name()
	defer os.Remove(tmpFile)
	tmp.Close()

	ok := StateSaveFile(ctx, tmpFile, tokens)
	if !ok {
		t.Fatal("StateSaveFile failed")
	}

	// Prepare output buffer for loading
	if _, ok := StateLoadFile(ctx, tmpFile, nil); ok {
		t.Fatal("StateLoadFile with no room for tokens succeeded")
	}
	if _, ok := StateLoadFile(ctx, tmpFile, make([]Token, len(tokens)-1)); ok {
		t.Fatal("StateLoadFile with a short token slice succeeded")
	}

	outTokens := make([]Token, len(tokens)+4)
	nTokenCountOut, ok := StateLoadFile(ctx, tmpFile, outTokens)
	if !ok {
		t.Fatal("StateLoadFile failed")
	}
	if nTokenCountOut != uint64(len(tokens)) {
		t.Fatalf("StateLoadFile loaded %d tokens, want %d", nTokenCountOut, len(tokens))
	}
	if !slices.Equal(outTokens[:nTokenCountOut], tokens) {
		t.Fatalf("StateLoadFile loaded tokens %v, want %v", outTokens[:nTokenCountOut], tokens)
	}

	t.Logf("StateLoadFile loaded %d tokens from %s", nTokenCountOut, tmpFile)
}

func TestStateGetSize(t *testing.T) {
	modelFile := testModelFileName(t)

	testSetup(t)
	defer testCleanup(t)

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

	size := StateGetSize(ctx)
	t.Logf("StateGetSize returned: %d bytes", size)
	if size == 0 {
		t.Fatal("StateGetSize returned 0, expected non-zero state size")
	}
}

func TestStateGetData(t *testing.T) {
	modelFile := testModelFileName(t)

	testSetup(t)
	defer testCleanup(t)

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

	// Get the required state size
	size := StateGetSize(ctx)
	if size == 0 {
		t.Fatal("StateGetSize returned 0, expected non-zero state size")
	}

	// Allocate a buffer
	buf := make([]byte, size)
	nCopied := StateGetData(ctx, buf)
	t.Logf("StateGetData copied %d bytes", nCopied)
	if nCopied == 0 || nCopied > size {
		t.Fatalf("StateGetData copied an unexpected number of bytes: %d", nCopied)
	}
}

func TestStateSetData(t *testing.T) {
	modelFile := testModelFileName(t)

	testSetup(t)
	defer testCleanup(t)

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

	// Save state to buffer
	size := StateGetSize(ctx)
	if size == 0 {
		t.Fatal("StateGetSize returned 0, expected non-zero state size")
	}
	buf := make([]byte, size)
	nCopied := StateGetData(ctx, buf)
	if nCopied == 0 || nCopied > size {
		t.Fatalf("StateGetData copied an unexpected number of bytes: %d", nCopied)
	}

	// Set state from buffer
	nRead := StateSetData(ctx, buf)
	t.Logf("StateSetData read %d bytes", nRead)
	if nRead == 0 || nRead > size {
		t.Fatalf("StateSetData read an unexpected number of bytes: %d", nRead)
	}
}

func TestStateSeqGetSizeAndData(t *testing.T) {
	modelFile := testModelFileName(t)
	testSetup(t)
	defer testCleanup(t)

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

	// Tokenize and decode
	prompt := "This is a test"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)
	batch := BatchGetOne(tokens)
	Decode(ctx, batch)

	seqId := SeqId(1)
	size := StateSeqGetSize(ctx, seqId)
	if size == 0 {
		t.Fatal("StateSeqGetSize returned 0")
	}
	buf := make([]byte, size)
	nCopied := StateSeqGetData(ctx, buf, seqId)
	if nCopied == 0 || nCopied > size {
		t.Fatalf("StateSeqGetData copied unexpected number of bytes: %d", nCopied)
	}

	nRead := StateSeqSetData(ctx, buf, seqId)
	if nRead == 0 || nRead > size {
		t.Fatalf("StateSeqSetData read unexpected number of bytes: %d", nRead)
	}
}

func TestStateSeqSaveLoadFile(t *testing.T) {
	modelFile := testModelFileName(t)
	testSetup(t)
	defer testCleanup(t)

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

	// Tokenize and decode
	prompt := "This is a test"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)
	batch := BatchGetOne(tokens)
	Decode(ctx, batch)

	seqId := SeqId(1)
	tmp, err := os.CreateTemp("", "test_state_seq_save.bin")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	tmpFile := tmp.Name()
	defer os.Remove(tmpFile)
	tmp.Close()

	nSaved := StateSeqSaveFile(ctx, tmpFile, seqId, tokens)
	if nSaved == 0 {
		t.Fatal("StateSeqSaveFile failed")
	}

	if nLoaded, n := StateSeqLoadFile(ctx, tmpFile, seqId, nil); nLoaded == 0 || n != uint64(len(tokens)) {
		t.Fatalf("StateSeqLoadFile token count query gave %d bytes and %d tokens, want %d tokens", nLoaded, n, len(tokens))
	}
	if nLoaded, _ := StateSeqLoadFile(ctx, tmpFile, seqId, make([]Token, len(tokens)-1)); nLoaded != 0 {
		t.Fatal("StateSeqLoadFile with a short token slice succeeded")
	}

	outTokens := make([]Token, len(tokens)+4)
	nLoaded, nTokenCountOut := StateSeqLoadFile(ctx, tmpFile, seqId, outTokens)
	if nLoaded == 0 {
		t.Fatal("StateSeqLoadFile failed")
	}
	if nTokenCountOut != uint64(len(tokens)) {
		t.Fatalf("StateSeqLoadFile loaded %d tokens, want %d", nTokenCountOut, len(tokens))
	}
	if !slices.Equal(outTokens[:nTokenCountOut], tokens) {
		t.Fatalf("StateSeqLoadFile loaded tokens %v, want %v", outTokens[:nTokenCountOut], tokens)
	}
}

func TestStateSeqGetSizeDataExt(t *testing.T) {
	modelFile := testModelFileName(t)
	testSetup(t)
	defer testCleanup(t)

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

	seqId := SeqId(1)
	flags := uint32(1) // e.g. LLAMA_STATE_SEQ_FLAGS_SWA_ONLY
	size := StateSeqGetSizeExt(ctx, seqId, flags)
	if size == 0 {
		t.Fatal("StateSeqGetSizeExt returned 0")
	}
	buf := make([]byte, size)
	nCopied := StateSeqGetDataExt(ctx, buf, seqId, flags)
	if nCopied == 0 || nCopied > size {
		t.Fatalf("StateSeqGetDataExt copied unexpected number of bytes: %d", nCopied)
	}

	nRead := StateSeqSetDataExt(ctx, buf, seqId, flags)
	if nRead == 0 || nRead > size {
		t.Fatalf("StateSeqSetDataExt read unexpected number of bytes: %d", nRead)
	}
}

func TestStateFileNULPath(t *testing.T) {
	modelFile := testModelFileName(t)

	testSetup(t)
	defer testCleanup(t)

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

	path := "state\x00.bin"
	tokens := make([]Token, 8)

	if StateSaveFile(ctx, path, tokens) {
		t.Error("StateSaveFile with NUL path succeeded")
	}
	if _, ok := StateLoadFile(ctx, path, tokens); ok {
		t.Error("StateLoadFile with NUL path succeeded")
	}
	if got := StateSeqSaveFile(ctx, path, 0, tokens); got != 0 {
		t.Errorf("StateSeqSaveFile with NUL path = %d, want 0", got)
	}
	if got, _ := StateSeqLoadFile(ctx, path, 0, tokens); got != 0 {
		t.Errorf("StateSeqLoadFile with NUL path = %d, want 0", got)
	}
}

func TestStateSeqCompatIDInvalidContext(t *testing.T) {
	orig := hasStateSeqCompatID
	t.Cleanup(func() { hasStateSeqCompatID = orig })

	for _, has := range []bool{false, true} {
		hasStateSeqCompatID = has
		if id, err := StateSeqCompatID(0); id != 0 || !errors.Is(err, errInvalidContext) {
			t.Fatalf("StateSeqCompatID(0) with hasStateSeqCompatID=%v returned (%d, %v), want (0, errInvalidContext)", has, id, err)
		}
	}
}

func TestStateSeqCompatIDMissingSymbol(t *testing.T) {
	orig := hasStateSeqCompatID
	t.Cleanup(func() { hasStateSeqCompatID = orig })

	hasStateSeqCompatID = false
	if id, err := StateSeqCompatID(Context(1)); id != 0 || !errors.Is(err, ErrNoStateSeqCompatID) {
		t.Fatalf("StateSeqCompatID without symbol returned (%d, %v), want (0, ErrNoStateSeqCompatID)", id, err)
	}
}

func TestStateSeqCompatIDPreserves64Bits(t *testing.T) {
	origFunc := stateSeqCompatIDFunc
	origHas := hasStateSeqCompatID
	t.Cleanup(func() {
		stateSeqCompatIDFunc = origFunc
		hasStateSeqCompatID = origHas
	})

	const (
		wantCtx = Context(0x123456789abcdef0)
		wantID  = uint64(0xfedcba9876543210)
	)
	var gotCtx Context

	var code unsafe.Pointer
	closure := ffi.ClosureAlloc(unsafe.Sizeof(ffi.Closure{}), &code)
	if closure == nil {
		t.Fatal("ClosureAlloc returned nil")
	}
	defer ffi.ClosureFree(closure)

	cb := ffi.NewCallback(func(cif *ffi.Cif, ret unsafe.Pointer, args *unsafe.Pointer, userData unsafe.Pointer) uintptr {
		arg := unsafe.Slice(args, cif.NArgs)[0]
		gotCtx = *(*Context)(arg)
		*(*uint64)(ret) = wantID
		return 0
	})

	var cif ffi.Cif
	if status := ffi.PrepCif(&cif, ffi.DefaultAbi, 1, &ffi.TypeUint64, &ffi.TypePointer); status != ffi.OK {
		t.Fatalf("PrepCif failed: %v", status)
	}
	if status := ffi.PrepClosureLoc(closure, &cif, cb, nil, code); status != ffi.OK {
		t.Fatalf("PrepClosureLoc failed: %v", status)
	}

	stateSeqCompatIDFunc = ffi.Fun{Addr: uintptr(code), Cif: &cif}
	hasStateSeqCompatID = true

	got, err := StateSeqCompatID(wantCtx)
	if err != nil {
		t.Fatalf("StateSeqCompatID failed: %v", err)
	}
	if gotCtx != wantCtx {
		t.Fatalf("callback saw context %#x, want %#x", gotCtx, wantCtx)
	}
	if got != wantID {
		t.Fatalf("StateSeqCompatID = %#016x, want %#016x", got, wantID)
	}
}

func TestStateSeqCompatID(t *testing.T) {
	modelFile := testModelFileName(t)
	testSetup(t)
	defer testCleanup(t)

	model, err := ModelLoadFromFile(modelFile, ModelDefaultParams())
	if err != nil {
		t.Fatalf("ModelLoadFromFile failed: %v", err)
	}
	defer ModelFree(model)

	baseParams := ContextDefaultParams()
	baseParams.NCtx = 64

	ctx1, err := InitFromModel(model, baseParams)
	if err != nil {
		t.Fatalf("InitFromModel failed: %v", err)
	}
	defer Free(ctx1)

	id1, err := StateSeqCompatID(ctx1)
	if errors.Is(err, ErrNoStateSeqCompatID) {
		t.Skip("library has no llama_state_seq_compat_id")
	}
	if err != nil {
		t.Fatalf("StateSeqCompatID failed: %v", err)
	}
	if id1 == 0 {
		t.Fatal("StateSeqCompatID returned 0")
	}

	ctx2, err := InitFromModel(model, baseParams)
	if err != nil {
		t.Fatalf("InitFromModel failed: %v", err)
	}
	defer Free(ctx2)

	id2, err := StateSeqCompatID(ctx2)
	if err != nil {
		t.Fatalf("StateSeqCompatID failed: %v", err)
	}
	if id2 != id1 {
		t.Fatalf("equivalent contexts gave %#016x and %#016x", id1, id2)
	}

	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, "This is a test", true, true)
	if len(tokens) == 0 {
		t.Fatal("Tokenize returned zero tokens")
	}
	if rc, err := Decode(ctx1, BatchGetOne(tokens)); err != nil || rc != 0 {
		t.Fatalf("Decode failed: rc=%d err=%v", rc, err)
	}
	idAfterDecode, err := StateSeqCompatID(ctx1)
	if err != nil {
		t.Fatalf("StateSeqCompatID after decode failed: %v", err)
	}
	if idAfterDecode != id1 {
		t.Fatalf("StateSeqCompatID changed after decode from %#016x to %#016x", id1, idAfterDecode)
	}

	ropeParams := baseParams
	ropeParams.RopeFreqBase = 12345
	ctxRoPE, err := InitFromModel(model, ropeParams)
	if err != nil {
		t.Fatalf("InitFromModel with custom RoPE base failed: %v", err)
	}
	defer Free(ctxRoPE)

	idRoPE, err := StateSeqCompatID(ctxRoPE)
	if err != nil {
		t.Fatalf("StateSeqCompatID with custom RoPE base failed: %v", err)
	}
	if idRoPE == id1 {
		t.Fatalf("StateSeqCompatID did not change for different RoPE base (%#016x)", idRoPE)
	}
	t.Logf("StateSeqCompatID default=%#016x rope=%#016x", id1, idRoPE)
}
