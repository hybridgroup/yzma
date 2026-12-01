package mtmd

import (
	"errors"
	"math"
	"os"
	"testing"

	"github.com/hybridgroup/yzma/pkg/llama"
)

func TestGenStateZeroHandles(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	if !hasGenState {
		if _, err := GenStateParamsDefault(); !errors.Is(err, ErrNoGenState) {
			t.Fatalf("GenStateParamsDefault without the symbols returned %v", err)
		}
		t.Skip("mtmd_gen_state not in this library")
	}

	params, err := GenStateParamsDefault()
	if err != nil {
		t.Fatalf("GenStateParamsDefault failed: %v", err)
	}
	if params.Seed != math.MaxUint32 {
		t.Fatalf("GenStateParamsDefault returned seed %d", params.Seed)
	}

	if _, err := GenStateInit(0, params); err == nil {
		t.Fatal("GenStateInit with zero context did not fail")
	}
	GenStateFree(0)
	GenStateReset(0)
	if err := GenStateSetRef(0, 0); err == nil {
		t.Fatal("GenStateSetRef with zero handles did not fail")
	}
	if _, err := GenStateGetRefCodes(0); err == nil {
		t.Fatal("GenStateGetRefCodes with zero state did not fail")
	}
}

func TestGenStateUnsupportedModel(t *testing.T) {
	modelFile := testModelFileName(t)
	mmprojFile := testMMProjFileName(t)

	testSetup(t)
	defer testCleanup(t)

	if !hasGenState {
		t.Skip("mtmd_gen_state not in this library")
	}

	model, err := llama.ModelLoadFromFile(modelFile, llama.ModelDefaultParams())
	if err != nil {
		t.Fatalf("ModelLoadFromFile failed: %v", err)
	}
	defer llama.ModelFree(model)

	ctx, err := InitFromFile(mmprojFile, model, ContextParamsDefault())
	if err != nil {
		t.Fatalf("InitFromFile failed: %v", err)
	}
	defer Free(ctx)

	params, _ := GenStateParamsDefault()
	if state, err := GenStateInit(ctx, params); err == nil {
		GenStateFree(state)
		t.Fatal("GenStateInit on a model without audio generation did not fail")
	}
}

func TestGenState(t *testing.T) {
	modelFile := os.Getenv("YZMA_TEST_GENAUDIO_MODEL")
	mmprojFile := os.Getenv("YZMA_TEST_GENAUDIO_MMPROJ")
	if modelFile == "" || mmprojFile == "" {
		t.Skip("no YZMA_TEST_GENAUDIO_MODEL or YZMA_TEST_GENAUDIO_MMPROJ skipping test")
	}

	testSetup(t)
	defer testCleanup(t)

	if !hasGenState {
		t.Skip("mtmd_gen_state not in this library")
	}

	model, err := llama.ModelLoadFromFile(modelFile, llama.ModelDefaultParams())
	if err != nil {
		t.Fatalf("ModelLoadFromFile failed: %v", err)
	}
	defer llama.ModelFree(model)

	ctx, err := InitFromFile(mmprojFile, model, ContextParamsDefault())
	if err != nil {
		t.Fatalf("InitFromFile failed: %v", err)
	}
	defer Free(ctx)

	params, _ := GenStateParamsDefault()
	params.Seed = 42
	state, err := GenStateInit(ctx, params)
	if err != nil {
		t.Fatalf("GenStateInit failed: %v", err)
	}
	defer GenStateFree(state)

	codes, err := GenStateGetRefCodes(state)
	if err != nil || codes != nil {
		t.Fatalf("GenStateGetRefCodes on a new state returned %v, %v", codes, err)
	}
	if err := GenStateSetRef(ctx, state); err == nil {
		t.Fatal("GenStateSetRef before any encode did not fail")
	}
	GenStateReset(state)
}
