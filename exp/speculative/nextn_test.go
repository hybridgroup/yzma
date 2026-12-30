package speculative

import (
	"testing"

	"github.com/hybridgroup/yzma/pkg/llama"
)

func TestNextNZeroContext(t *testing.T) {
	// The guards must hold before any library is loaded.
	SetEmbeddingsNextN(0, true, false)
	SetNextNLayerOffset(0, 0)

	if got := GetEmbeddingsNextN(0, 1, 4); got != nil {
		t.Fatalf("GetEmbeddingsNextN = %v, want nil", got)
	}

	if got := GetEmbeddingsNextNIth(0, 0, 4); got != nil {
		t.Fatalf("GetEmbeddingsNextNIth = %v, want nil", got)
	}
}

func TestAvailable(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	// An older llama.cpp build without the NextN functions is a valid state.
	t.Logf("Available returned: %v", Available())
}

func TestGetEmbeddingsNextN(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	if !Available() {
		t.Skip("NextN functions not in this llama.cpp build")
	}

	modelFile := testModelFileName(t)

	model, err := llama.ModelLoadFromFile(modelFile, llama.ModelDefaultParams())
	if err != nil {
		t.Fatalf("ModelLoadFromFile failed: %v", err)
	}
	defer llama.ModelFree(model)

	ctx, err := llama.InitFromModel(model, llama.ContextDefaultParams())
	if err != nil {
		t.Fatalf("InitFromModel failed: %v", err)
	}
	defer llama.Free(ctx)

	tokens := llama.Tokenize(llama.ModelGetVocab(model), "hello world", true, true)
	if len(tokens) == 0 {
		t.Fatal("Tokenize returned no tokens")
	}

	batch, err := llama.BatchExtInit(ctx)
	if err != nil {
		t.Fatalf("BatchExtInit failed: %v", err)
	}
	defer llama.BatchExtFree(batch)

	for i, token := range tokens {
		idx, err := llama.BatchExtAddToken(batch, 0, token)
		if err != nil {
			t.Fatalf("BatchExtAddToken failed: %v", err)
		}
		if err := llama.BatchExtSetPos(batch, idx, llama.Pos(i)); err != nil {
			t.Fatalf("BatchExtSetPos failed: %v", err)
		}
		if err := llama.BatchExtSetOutputLogits(batch, idx, true); err != nil {
			t.Fatalf("BatchExtSetOutputLogits failed: %v", err)
		}
	}

	SetEmbeddingsNextN(ctx, true, false)

	if ret, err := llama.Process(ctx, llama.ProcessTypeDecode, batch); err != nil || ret != 0 {
		t.Fatalf("Process returned %d: %v", ret, err)
	}

	nEmbd := int(llama.ModelNEmbdNextN(model))

	embd := GetEmbeddingsNextN(ctx, len(tokens), nEmbd)
	if embd == nil {
		t.Skip("model has no NextN layers")
	}

	if len(embd) != len(tokens)*nEmbd {
		t.Fatalf("len(GetEmbeddingsNextN) = %d, want %d", len(embd), len(tokens)*nEmbd)
	}

	row := GetEmbeddingsNextNIth(ctx, 0, nEmbd)
	if len(row) != nEmbd {
		t.Fatalf("len(GetEmbeddingsNextNIth) = %d, want %d", len(row), nEmbd)
	}

	for i := range row {
		if row[i] != embd[i] {
			t.Fatalf("row[%d] = %v, want %v", i, row[i], embd[i])
		}
	}
}
