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

	if !hasGenProcess {
		return
	}
	info, err := GenAudioGetInfo(ctx)
	if err != nil || info.Type == GenAudioTypeNone || info.SampleRate <= 0 || info.NChannels <= 0 {
		t.Fatalf("GenAudioGetInfo returned %+v, %v", info, err)
	}
	t.Logf("GenAudioGetInfo returned %+v", info)
	if _, err := GenInputDefault(ctx); err != nil {
		t.Fatalf("GenInputDefault failed: %v", err)
	}
	if data, err := GenAudioReadTensor(ctx, "no such tensor"); err != nil || data != nil {
		t.Fatalf("GenAudioReadTensor for an unknown tensor returned %d values, %v", len(data), err)
	}
}

func TestGenProcessZeroHandles(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	if !hasGenProcess {
		if _, err := GenAudioGetInfo(0); !errors.Is(err, ErrNoGenState) {
			t.Fatalf("GenAudioGetInfo without the symbols returned %v", err)
		}
		t.Skip("mtmd_gen_audio_process not in this library")
	}

	if _, err := GenAudioGetInfo(0); err == nil {
		t.Fatal("GenAudioGetInfo with zero context did not fail")
	}
	if _, err := GenAudioReadTensor(0, "x"); err == nil {
		t.Fatal("GenAudioReadTensor with zero context did not fail")
	}
	if _, err := GenInputDefault(0); err == nil {
		t.Fatal("GenInputDefault with zero context did not fail")
	}
	var input GenInput
	if _, err := GenAudioProcess(0, 0, &input); err == nil {
		t.Fatal("GenAudioProcess with zero handles did not fail")
	}
}

func TestGenInputSetters(t *testing.T) {
	var input GenInput
	embd := []float32{1, 2}
	codes := []int32{3, 4, 5}
	state := []byte{6}
	input.SetEmbd(embd)
	input.SetCodes(codes)
	input.SetFeats(embd)
	input.SetBackboneState(state, 9)
	if input.Embd != &embd[0] || input.Codes != &codes[0] || input.NCodes != 3 || input.Feats != &embd[0] || input.NFeats != 2 ||
		input.BackboneState != &state[0] || input.BackboneStateSize != 1 || input.BackboneNPast != 9 {
		t.Fatalf("setters gave %+v", input)
	}
	input.SetEmbd(nil)
	input.SetCodes(nil)
	input.SetFeats(nil)
	input.SetBackboneState(nil, 0)
	if input != (GenInput{}) {
		t.Fatalf("clearing gave %+v", input)
	}
}

func TestGenProcessUnsupportedModel(t *testing.T) {
	modelFile := testModelFileName(t)
	mmprojFile := testMMProjFileName(t)

	testSetup(t)
	defer testCleanup(t)

	if !hasGenProcess || !hasGenState {
		t.Skip("mtmd_gen_audio_process not in this library")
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

	info, err := GenAudioGetInfo(ctx)
	if err != nil || info.Type != GenAudioTypeNone || info.ModelVariant != "" {
		t.Fatalf("GenAudioGetInfo returned %+v, %v", info, err)
	}
	if data, err := GenAudioReadTensor(ctx, "any"); err != nil || data != nil {
		t.Fatalf("GenAudioReadTensor returned %d values, %v", len(data), err)
	}
	input, err := GenInputDefault(ctx)
	if err != nil || input.Type != GenProcessTypeGenCode || input.Speed != 1 {
		t.Fatalf("GenInputDefault returned %+v, %v", input, err)
	}
}
