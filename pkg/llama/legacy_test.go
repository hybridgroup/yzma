package llama

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/hybridgroup/yzma/pkg/loader"
)

var legacyBatchSymbols = []string{
	"llama_batch_init",
	"llama_batch_free",
	"llama_batch_get_one",
	"llama_encode",
	"llama_decode",
}

// libWithoutLegacyBatch links the libraries into a new directory, with a copy of libllama
// that has the legacy symbols renamed.
func libWithoutLegacyBatch(t *testing.T) string {
	t.Helper()
	src, err := filepath.Abs(os.Getenv("YZMA_LIB"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()

	files, err := filepath.Glob(filepath.Join(src, "*.so*"))
	if err != nil {
		t.Fatal(err)
	}
	llamaFile := loader.GetLibraryFilename(dir, "llama")
	for _, file := range files {
		dst := filepath.Join(dir, filepath.Base(file))
		if dst == llamaFile {
			continue
		}
		if err := os.Symlink(file, dst); err != nil {
			t.Fatal(err)
		}
	}

	data, err := os.ReadFile(loader.GetLibraryFilename(src, "llama"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range legacyBatchSymbols {
		from := []byte("\x00" + name + "\x00")
		to := bytes.Replace(from, []byte("llama"), []byte("xxxxx"), 1)
		data = bytes.ReplaceAll(data, from, to)
	}
	if err := os.WriteFile(llamaFile, data, 0o755); err != nil {
		t.Fatal(err)
	}

	return dir
}

// The library stays loaded for the whole process, so the check runs in a child process.
func TestLoadWithoutLegacyBatch(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the symbols are only renamed in ELF files")
	}
	testModelFileName(t)

	if os.Getenv("YZMA_TEST_LEGACY_CHILD") != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestLoadWithoutLegacyBatch$", "-test.v")
		cmd.Env = append(os.Environ(), "YZMA_TEST_LEGACY_CHILD=1", "YZMA_LIB="+libWithoutLegacyBatch(t))
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("child process failed: %v\n%s", err, out)
		}
		return
	}

	testSetup(t)
	model, ctx := testBatchExtContext(t, ContextDefaultParams())

	lib, err := loader.LoadLibrary("", "llama")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range legacyBatchSymbols {
		if _, err := lib.Prep(name, &ffiTypeBatch); err == nil {
			t.Fatalf("library still has %s", name)
		}
	}

	if batch := BatchInit(8, 0, 1); batch != (Batch{}) {
		t.Errorf("BatchInit = %+v, want a zero Batch", batch)
	}
	batch := BatchGetOne([]Token{1})
	if batch != (Batch{}) {
		t.Errorf("BatchGetOne = %+v, want a zero Batch", batch)
	}
	if err := BatchFree(batch); !errors.Is(err, ErrNoLegacyBatch) {
		t.Errorf("BatchFree returned %v, want ErrNoLegacyBatch", err)
	}
	if _, err := Encode(ctx, batch); !errors.Is(err, ErrNoLegacyBatch) {
		t.Errorf("Encode returned %v, want ErrNoLegacyBatch", err)
	}
	if _, err := Decode(ctx, batch); !errors.Is(err, ErrNoLegacyBatch) {
		t.Errorf("Decode returned %v, want ErrNoLegacyBatch", err)
	}

	checkWarmup(t, ctx, model)

	ext, err := BatchExtInit(ctx)
	if err != nil {
		t.Fatalf("BatchExtInit failed: %v", err)
	}
	defer BatchExtFree(ext)
	if err := fillTextRows(ext, []Token{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	if rc, err := Process(ctx, ProcessTypeDecode, ext); err != nil || rc != 0 {
		t.Fatalf("Process returned %d, %v", rc, err)
	}
	logits, err := GetLogitsIth(ctx, -1, int(VocabNTokens(ModelGetVocab(model))))
	if err != nil || logits == nil {
		t.Fatalf("GetLogitsIth returned no logits: %v", err)
	}

	sampler := SamplerInitGreedy()
	defer SamplerFree(sampler)
	drafted, _, err := DraftGenerate(
		ctx, nil, ModelGetVocab(model), sampler,
		4, 3, []SeqId{0}, 2,
		true, make([]Token, 2), nil,
	)
	if err != nil || drafted == 0 {
		t.Fatalf("DraftGenerate = %d, %v, want a draft", drafted, err)
	}
}
