package llama

import (
	"testing"
)

func TestContextDefaultParams(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	params := ContextDefaultParams()
	if params == (ContextParams{}) {
		t.Fatal("ContextDefaultParams returned empty parameters")
	}
}

// TestContextDefaultParamsLayout checks that the fields land where C put them.
//
// A field missing from the middle of ContextParams shifts everything after it
// while leaving sizeof() unchanged, because the lost bytes are reabsorbed by the
// alignment padding in front of the first pointer. That is what happened when
// b10375 added n_outputs_max_per_seq: the struct stayed 160 bytes, so the FFI
// auditor stayed green, and the only visible symptom was that PoolingType and
// Embeddings quietly stopped taking effect. Ranges rather than exact values, so
// an upstream default tweak does not fail this but a shifted field does.
func TestContextDefaultParamsLayout(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	params := ContextDefaultParams()

	// The uint32 block at the front. A shift here shows up as a wild n_ctx.
	if params.NCtx == 0 || params.NCtx > 1<<22 {
		t.Errorf("NCtx is %d, want a plausible context size", params.NCtx)
	}
	if params.NBatch == 0 || params.NBatch > 1<<22 {
		t.Errorf("NBatch is %d, want a plausible batch size", params.NBatch)
	}
	if params.NSeqMax == 0 || params.NSeqMax > 1<<16 {
		t.Errorf("NSeqMax is %d, want a plausible sequence count", params.NSeqMax)
	}

	// The enum block, which is what a missing uint32 in front of it displaces.
	if params.RopeScalingType < RopeScalingTypeUnspecified || params.RopeScalingType > RopeScalingTypeMaxValue {
		t.Errorf("RopeScalingType is %d, want a valid RopeScalingType", params.RopeScalingType)
	}
	if params.PoolingType < PoolingTypeUnspecified || params.PoolingType > PoolingTypeRank {
		t.Errorf("PoolingType is %d, want a valid PoolingType", params.PoolingType)
	}
	if params.AttentionType < AttentionTypeUnspecified || params.AttentionType > AttentionTypeNonCausal {
		t.Errorf("AttentionType is %d, want a valid AttentionType", params.AttentionType)
	}
	if params.FlashAttentionType < FlashAttentionTypeAuto || params.FlashAttentionType > FlashAttentionTypeEnabled {
		t.Errorf("FlashAttentionType is %d, want a valid FlashAttentionType", params.FlashAttentionType)
	}

	// The trailing bool block. These are 0 or 1 in C; anything else means the
	// booleans are being read out of a neighbouring field.
	for _, b := range []struct {
		name string
		val  uint8
	}{
		{"Embeddings", params.Embeddings},
		{"Offload_kqv", params.Offload_kqv},
		{"NoPerf", params.NoPerf},
		{"OpOffload", params.OpOffload},
		{"SwaFull", params.SwaFull},
		{"KVUnified", params.KVUnified},
	} {
		if b.val > 1 {
			t.Errorf("%s is %d, want 0 or 1", b.name, b.val)
		}
	}
}

func TestInitModel(t *testing.T) {
	modelFile := testModelFileName(t)

	testSetup(t)
	defer testCleanup(t)

	model, err := ModelLoadFromFile(modelFile, ModelDefaultParams())
	if err != nil {
		t.Fatalf("ModelLoadFromFile failed: %v", err)
	}
	defer ModelFree(model)

	params := ContextDefaultParams()
	ctx, err := InitFromModel(model, params)
	if err != nil {
		t.Fatalf("InitFromModel failed: %v", err)
	}

	if err := Free(ctx); err != nil {
		t.Fatalf("Free failed: %v", err)
	}
}

func TestWarmup(t *testing.T) {
	modelFile := testModelFileName(t)

	testSetup(t)
	defer testCleanup(t)

	model, err := ModelLoadFromFile(modelFile, ModelDefaultParams())
	if err != nil {
		t.Fatalf("ModelLoadFromFile failed: %v", err)
	}
	defer ModelFree(model)

	params := ContextDefaultParams()
	ctx, err := InitFromModel(model, params)
	if ctx == 0 || err != nil {
		t.Fatalf("InitFromModel failed: %v", err)
	}
	defer Free(ctx)

	checkWarmup(t, ctx, model)

	params.NBatch = 8
	small, err := InitFromModel(model, params)
	if err != nil {
		t.Fatalf("InitFromModel failed: %v", err)
	}
	defer Free(small)
	checkWarmup(t, small, model)
}

func TestWarmupEncoder(t *testing.T) {
	modelFile := testEncoderModelFileName(t)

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

	batch, err := BatchExtInit(ctx)
	if err != nil {
		t.Fatalf("BatchExtInit failed: %v", err)
	}
	defer BatchExtFree(batch)

	if err := warmupProcess(ctx, 0, batch, ProcessTypeEncode, []Token{100, 101, 102}); err != nil {
		t.Fatalf("warmupProcess failed: %v", err)
	}
}

// checkWarmup checks that Warmup decodes a batch and leaves the memory empty.
func checkWarmup(t *testing.T, ctx Context, model Model) {
	t.Helper()
	PerfContextReset(ctx)
	if err := Warmup(ctx, model); err != nil {
		t.Fatalf("Warmup failed: %v", err)
	}

	want := min(32, int32(NBatch(ctx)))
	if n := PerfContext(ctx).NPEval; n != want {
		t.Errorf("Warmup decoded %d tokens, want %d", n, want)
	}

	mem, err := GetMemory(ctx)
	if err != nil {
		t.Fatalf("GetMemory failed: %v", err)
	}
	if pos, err := MemorySeqPosMax(mem, 0); err != nil || pos != -1 {
		t.Errorf("MemorySeqPosMax after Warmup = %d, %v, want -1", pos, err)
	}
}

func TestNCtx(t *testing.T) {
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

	nCtx := NCtx(ctx)
	if nCtx == 0 {
		t.Fatal("NCtx returned 0, which is invalid")
	}
	t.Logf("NCtx returned: %d", nCtx)
}

func TestNBatch(t *testing.T) {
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

	nBatch := NBatch(ctx)
	if nBatch == 0 {
		t.Fatal("NBatch returned 0, which is invalid")
	}
	t.Logf("NBatch returned: %d", nBatch)
}

func TestNUBatch(t *testing.T) {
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

	nUBatch := NUBatch(ctx)
	if nUBatch == 0 {
		t.Fatal("NUBatch returned 0, which is invalid")
	}
	t.Logf("NUBatch returned: %d", nUBatch)
}

func TestNSeqMax(t *testing.T) {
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

	nSeqMax := NSeqMax(ctx)
	if nSeqMax == 0 {
		t.Fatal("NSeqMax returned 0, which is invalid")
	}
	t.Logf("NSeqMax returned: %d", nSeqMax)
}

func TestNRsSeq(t *testing.T) {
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

	nRsSeq := NRsSeq(ctx)
	t.Logf("NRsSeq returned: %d", nRsSeq)
}

func TestGetModel(t *testing.T) {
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

	retrievedModel := GetModel(ctx)
	if retrievedModel == (Model(0)) {
		t.Fatal("GetModel returned an empty model")
	}

	t.Logf("GetModel successfully retrieved the model: %v", retrievedModel)
}

func TestGetLogitsIth(t *testing.T) {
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

	// create batch and decode
	batch := BatchGetOne(tokens)
	Decode(ctx, batch)

	nVocab := int(VocabNTokens(vocab))
	logits, err := GetLogitsIth(ctx, -1, nVocab)
	if err != nil {
		t.Fatalf("GetLogitsIth returned an error: %v", err)
	}
	if logits == nil {
		t.Fatal("GetLogitsIth returned nil")
	}
	t.Logf("GetLogitsIth returned %d logits", len(logits))
}

func TestGetEmbeddingsIth(t *testing.T) {
	modelFile := testModelFileName(t)

	testSetup(t)
	defer testCleanup(t)

	model, err := ModelLoadFromFile(modelFile, ModelDefaultParams())
	if err != nil {
		t.Fatalf("ModelLoadFromFile failed: %v", err)
	}
	defer ModelFree(model)

	params := ContextDefaultParams()
	params.PoolingType = PoolingTypeMean
	params.Embeddings = 1

	ctx, err := InitFromModel(model, params)
	if err != nil {
		t.Fatalf("InitFromModel failed: %v", err)
	}
	defer Free(ctx)

	// Tokenize a prompt
	prompt := "This is a test"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)

	// Create batch and decode
	batch := BatchGetOne(tokens)
	Decode(ctx, batch)

	nEmbeddings := VocabNTokens(vocab)
	embeddings, err := GetEmbeddingsIth(ctx, -1, nEmbeddings) // Get embeddings for the last token
	if err != nil {
		t.Fatalf("GetEmbeddingsIth returned an error: %v", err)
	}
	if embeddings == nil {
		t.Fatal("GetEmbeddingsIth returned nil")
	}
	if len(embeddings) != int(nEmbeddings) {
		t.Fatalf("GetEmbeddingsIth returned %d embeddings, expected %d", len(embeddings), nEmbeddings)
	}
	t.Logf("GetEmbeddingsIth returned %d embeddings", len(embeddings))
}

func TestGetEmbeddingsSeq(t *testing.T) {
	modelFile := testModelFileName(t)

	testSetup(t)
	defer testCleanup(t)

	model, err := ModelLoadFromFile(modelFile, ModelDefaultParams())
	if err != nil {
		t.Fatalf("ModelLoadFromFile failed: %v", err)
	}
	defer ModelFree(model)

	params := ContextDefaultParams()
	params.PoolingType = PoolingTypeMean
	params.Embeddings = 1

	ctx, err := InitFromModel(model, params)
	if err != nil {
		t.Fatalf("InitFromModel failed: %v", err)
	}
	defer Free(ctx)

	// Tokenize a prompt
	prompt := "This is a test"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)

	// Create batch and decode
	batch := BatchGetOne(tokens)
	Decode(ctx, batch)

	seqID := SeqId(0)
	nEmbeddings := int32(VocabNTokens(vocab))
	embeddings, err := GetEmbeddingsSeq(ctx, seqID, nEmbeddings)
	if err != nil {
		t.Fatalf("GetEmbeddingsSeq returned an error: %v", err)
	}
	if embeddings == nil {
		t.Fatal("GetEmbeddingsSeq returned nil")
	}
	if len(embeddings) != int(nEmbeddings) {
		t.Fatalf("GetEmbeddingsSeq returned %d embeddings, expected %d", len(embeddings), nEmbeddings)
	}
	t.Logf("GetEmbeddingsSeq returned %d embeddings", len(embeddings))
}

func TestGetEmbeddings(t *testing.T) {
	modelFile := testModelFileName(t)

	testSetup(t)
	defer testCleanup(t)

	model, err := ModelLoadFromFile(modelFile, ModelDefaultParams())
	if err != nil {
		t.Fatalf("ModelLoadFromFile failed: %v", err)
	}
	defer ModelFree(model)

	params := ContextDefaultParams()
	params.PoolingType = PoolingTypeNone
	params.Embeddings = 1

	ctx, err := InitFromModel(model, params)
	if err != nil {
		t.Fatalf("InitFromModel failed: %v", err)
	}
	defer Free(ctx)

	// Tokenize a prompt
	prompt := "This is a test"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)

	// Create batch and decode
	batch := BatchGetOne(tokens)
	Decode(ctx, batch)

	nOutputs := len(tokens)
	nEmbeddings := int(ModelNEmbd(model))
	embeddings, err := GetEmbeddings(ctx, nOutputs, nEmbeddings)
	if err != nil {
		t.Fatalf("GetEmbeddings returned an error: %v", err)
	}
	if embeddings == nil {
		t.Fatal("GetEmbeddings returned nil")
	}
	if len(embeddings) != nOutputs*nEmbeddings {
		t.Fatalf("GetEmbeddings returned %d values, expected %d", len(embeddings), nOutputs*nEmbeddings)
	}
	t.Logf("GetEmbeddings returned %d values", len(embeddings))
}

func TestSetEmbeddings(t *testing.T) {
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

	// Enable embeddings
	SetEmbeddings(ctx, true)
	t.Log("SetEmbeddings successfully set embeddings to true")

	// Disable embeddings
	SetEmbeddings(ctx, false)
	t.Log("SetEmbeddings successfully set embeddings to false")
}

func TestSetCausalAttn(t *testing.T) {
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

	SetCausalAttn(ctx, true)
	if !GetCausalAttn(ctx) {
		t.Errorf("GetCausalAttn gave false after SetCausalAttn(true)")
	}

	SetCausalAttn(ctx, false)
	if GetCausalAttn(ctx) {
		t.Errorf("GetCausalAttn gave true after SetCausalAttn(false)")
	}
}

func TestGetLogits(t *testing.T) {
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

	// Tokenize a prompt
	prompt := "This is a test"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)

	// Create batch and decode
	batch := BatchGetOne(tokens)
	Decode(ctx, batch)

	nTokens := len(tokens)
	nVocab := int(VocabNTokens(vocab))
	logits, err := GetLogits(ctx, nTokens, nVocab)
	if err != nil {
		t.Fatalf("GetLogits returned an error: %v", err)
	}
	if logits == nil {
		t.Fatal("GetLogits returned nil")
	}
	if len(logits) != nTokens*nVocab {
		t.Fatalf("GetLogits returned %d values, expected %d", len(logits), nTokens*nVocab)
	}
	t.Logf("GetLogits returned %d values", len(logits))
}

func TestEncode(t *testing.T) {
	modelFile := testEncoderModelFileName(t)

	testSetup(t)
	defer testCleanup(t)

	model, err := ModelLoadFromFile(modelFile, ModelDefaultParams())
	if err != nil {
		t.Fatalf("ModelLoadFromFile failed: %v", err)
	}
	defer ModelFree(model)

	if !ModelHasEncoder(model) {
		t.Skip("Model does not have an encoder; skipping Encode test")
	}

	ctx, err := InitFromModel(model, ContextDefaultParams())
	if err != nil {
		t.Fatalf("InitFromModel failed: %v", err)
	}
	defer Free(ctx)

	// Tokenize a prompt
	prompt := "This is a test"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)

	// Create batch
	batch := BatchGetOne(tokens)

	// Call Encode
	result, err := Encode(ctx, batch)
	if err != nil {
		t.Fatalf("Encode returned error: %v", err)
	}
	if result != 0 {
		t.Fatalf("Encode returned non-zero result: %d", result)
	}
	t.Logf("Encode succeeded with result: %d", result)
}

func TestSynchronize(t *testing.T) {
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

	// Call Synchronize and ensure no error occurs
	if err := Synchronize(ctx); err != nil {
		t.Fatalf("Synchronize returned error: %v", err)
	}
	t.Log("Synchronize completed successfully")
}

func TestGetPoolingType(t *testing.T) {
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

	poolingType := GetPoolingType(ctx)
	t.Logf("GetPoolingType returned: %d", poolingType)
	// Optionally, check for valid enum values if known
}

func TestGetSampledTokenIth(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	modelFile := testModelFileName(t)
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

	sampler := SamplerInitGreedy()
	if sampler == (Sampler(0)) {
		t.Fatal("SamplerInitGreedy failed to initialize a greedy sampler")
	}
	defer SamplerFree(sampler)

	prompt := "Hello world"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)
	batch := BatchGetOne(tokens)
	Decode(ctx, batch)

	token := SamplerSample(sampler, ctx, -1)
	if token == TokenNull {
		t.Fatal("SamplerSample returned TokenNull")
	}

	sampledToken, err := GetSampledTokenIth(ctx, -1)
	if err != nil {
		t.Fatalf("GetSampledTokenIth returned error: %v", err)
	}

	t.Logf("GetSampledTokenIth returned token: %d", sampledToken)
}

func TestGetSampledProbsIth(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	modelFile := testModelFileName(t)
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

	prompt := "Hello world"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)
	batch := BatchGetOne(tokens)
	Decode(ctx, batch)

	nVocab := int(VocabNTokens(vocab))

	probs, err := GetSampledProbsIth(ctx, -1, nVocab)
	if err != nil {
		t.Fatalf("GetSampledProbsIth returned error: %v", err)
	}

	if probs != nil {
		t.Logf("GetSampledProbsIth returned %d probabilities", len(probs))
	} else {
		t.Log("GetSampledProbsIth returned nil (no probabilities generated)")
	}
}

func TestGetSampledProbsCountIth(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	modelFile := testModelFileName(t)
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

	prompt := "Hello world"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)
	batch := BatchGetOne(tokens)
	Decode(ctx, batch)

	count, err := GetSampledProbsCountIth(ctx, -1)
	if err != nil {
		t.Fatalf("GetSampledProbsCountIth returned error: %v", err)
	}

	t.Logf("GetSampledProbsCountIth returned count: %d", count)
}

func TestGetSampledLogitsIth(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	modelFile := testModelFileName(t)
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

	prompt := "Hello world"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)
	batch := BatchGetOne(tokens)
	Decode(ctx, batch)

	nVocab := int(VocabNTokens(vocab))

	logits, err := GetSampledLogitsIth(ctx, -1, nVocab)
	if err != nil {
		t.Fatalf("GetSampledLogitsIth returned error: %v", err)
	}

	if logits != nil {
		t.Logf("GetSampledLogitsIth returned %d logits", len(logits))
	} else {
		t.Log("GetSampledLogitsIth returned nil (no logits sampled)")
	}
}

func TestGetSampledLogitsCountIth(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	modelFile := testModelFileName(t)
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

	prompt := "Hello world"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)
	batch := BatchGetOne(tokens)
	Decode(ctx, batch)

	count, err := GetSampledLogitsCountIth(ctx, -1)
	if err != nil {
		t.Fatalf("GetSampledLogitsCountIth returned error: %v", err)
	}

	t.Logf("GetSampledLogitsCountIth returned count: %d", count)
}

func TestGetSampledCandidatesIth(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	modelFile := testModelFileName(t)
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

	prompt := "Hello world"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)
	batch := BatchGetOne(tokens)
	Decode(ctx, batch)

	nVocab := int(VocabNTokens(vocab))

	candidates, err := GetSampledCandidatesIth(ctx, -1, nVocab)
	if err != nil {
		t.Fatalf("GetSampledCandidatesIth returned error: %v", err)
	}

	if candidates != nil {
		t.Logf("GetSampledCandidatesIth returned %d candidates", len(candidates))
	} else {
		t.Log("GetSampledCandidatesIth returned nil (no candidates sampled)")
	}
}

func TestGetSampledCandidatesCountIth(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	modelFile := testModelFileName(t)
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

	prompt := "Hello world"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)
	batch := BatchGetOne(tokens)
	Decode(ctx, batch)

	count, err := GetSampledCandidatesCountIth(ctx, -1)
	if err != nil {
		t.Fatalf("GetSampledCandidatesCountIth returned error: %v", err)
	}

	t.Logf("GetSampledCandidatesCountIth returned count: %d", count)
}

func TestSetAbortCallback(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	modelFile := testModelFileName(t)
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

	callCount := 0
	abortAfter := 2

	SetAbortCallback(ctx, func() bool {
		callCount++
		return callCount >= abortAfter
	})

	prompt := "Hello world"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)
	batch := BatchGetOne(tokens)

	Decode(ctx, batch)

	if callCount == 0 {
		t.Log("Abort callback was not called during decode (may depend on model/backend)")
	} else {
		t.Logf("Abort callback was called %d times", callCount)
	}

	SetAbortCallback(ctx, nil)
	t.Log("SetAbortCallback with nil completed successfully")
}

func TestSetSamplerNilContext(t *testing.T) {
	if SetSampler(0, 0, 0) {
		t.Fatal("SetSampler should return false for nil context")
	}
	if SetSampler(0, SeqId(0), Sampler(1)) {
		t.Fatal("SetSampler should return false for nil context with non-zero sampler")
	}
}

func TestSetSamplerAttachRemove(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	modelFile := testModelFileName(t)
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

	chain := SamplerChainInit(SamplerChainDefaultParams())
	if chain == 0 {
		t.Fatal("SamplerChainInit failed")
	}
	defer SamplerFree(chain)

	greedy := SamplerInitGreedy()
	if greedy == 0 {
		t.Fatal("SamplerInitGreedy failed")
	}
	SamplerChainAdd(chain, greedy)

	sampler := chain

	if !SetSampler(ctx, 0, sampler) {
		t.Fatal("SetSampler should return true when attaching a sampler")
	}
	defer SetSampler(ctx, 0, 0)

	prompt := "Hello world"
	vocab := ModelGetVocab(model)
	tokens := Tokenize(vocab, prompt, true, true)
	batch := BatchGetOne(tokens)
	Decode(ctx, batch)

	count, err := GetSampledCandidatesCountIth(ctx, -1)
	if err != nil {
		t.Fatalf("GetSampledCandidatesCountIth failed: %v", err)
	}
	t.Logf("sampled candidates count after SetSampler: %d", count)

	if !SetSampler(ctx, 0, 0) {
		t.Fatal("SetSampler should return true when removing a sampler")
	}
}

func TestSetNThreads(t *testing.T) {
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

	SetNThreads(ctx, 2, 4)
	t.Log("SetNThreads completed successfully")
}

func TestNThreads(t *testing.T) {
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

	nThreads := NThreads(ctx)
	t.Logf("NThreads returned: %d", nThreads)
	if want := ModelThreads(model); nThreads != want {
		t.Errorf("NThreads gave %d, want %d from ModelThreads", nThreads, want)
	}
}

func TestNThreadsBatch(t *testing.T) {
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

	nThreadsBatch := NThreadsBatch(ctx)
	t.Logf("NThreadsBatch returned: %d", nThreadsBatch)
	if want := Threads(); nThreadsBatch != want {
		t.Errorf("NThreadsBatch gave %d, want %d from Threads", nThreadsBatch, want)
	}
}

func TestNCtxSeq(t *testing.T) {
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

	nCtxSeq := NCtxSeq(ctx)
	if nCtxSeq == 0 {
		t.Fatal("NCtxSeq returned 0, which is invalid")
	}
	t.Logf("NCtxSeq returned: %d", nCtxSeq)
}

func TestAttachDetachThreadpool(t *testing.T) {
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

	// Test detach with no attached threadpool (should not panic)
	DetachThreadpool(ctx)
	t.Log("DetachThreadpool completed successfully")
}

func TestSetAbortCallbackManyTimes(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	modelFile := testModelFileName(t)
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

	// purego has 2000 callback slots, so a slot per call would panic here.
	for range 2100 {
		SetAbortCallback(ctx, func() bool { return false })
	}

	aborted := false
	SetAbortCallback(ctx, func() bool {
		aborted = true
		return true
	})

	tokens := Tokenize(ModelGetVocab(model), "Hello world", true, true)
	ret, err := Decode(ctx, BatchGetOne(tokens))
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if !aborted || ret != 2 {
		t.Fatalf("Decode = %d with aborted=%v, want 2 with the last callback called", ret, aborted)
	}

	SetAbortCallback(ctx, nil)
	ret, err = Decode(ctx, BatchGetOne(tokens))
	if err != nil || ret != 0 {
		t.Fatalf("Decode after clearing the callback = %d, %v, want 0", ret, err)
	}
}

func TestGetCtxOther(t *testing.T) {
	if other := GetCtxOther(0); other != 0 {
		t.Fatalf("GetCtxOther returned %v for a zero context", other)
	}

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

	if other := GetCtxOther(ctx); other != 0 {
		t.Fatalf("GetCtxOther returned %v for an unpaired context", other)
	}
}
