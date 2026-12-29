package llama

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
)

func testBatchExtContext(t *testing.T, params ContextParams) (Model, Context) {
	t.Helper()
	modelFile := testModelFileName(t)

	testSetup(t)
	t.Cleanup(func() { testCleanup(t) })

	model, err := ModelLoadFromFile(modelFile, ModelDefaultParams())
	if err != nil {
		t.Fatalf("ModelLoadFromFile failed: %v", err)
	}
	t.Cleanup(func() { ModelFree(model) })

	ctx, err := InitFromModel(model, params)
	if err != nil {
		t.Fatalf("InitFromModel failed: %v", err)
	}
	t.Cleanup(func() { Free(ctx) })

	return model, ctx
}

func TestBatchExtInvalidHandles(t *testing.T) {
	if _, err := BatchExtInit(0); err == nil {
		t.Fatal("BatchExtInit accepted a zero context")
	}
	if err := BatchExtFree(0); err == nil {
		t.Fatal("BatchExtFree accepted a zero batch")
	}
	if err := BatchExtSetDecisionOrder(0, 0, DecisionOrderOption); err == nil {
		t.Fatal("BatchExtSetDecisionOrder accepted a zero batch")
	}
	if err := BatchExtSetDecisionGroup(0, 0, 1); err == nil {
		t.Fatal("BatchExtSetDecisionGroup accepted a zero batch")
	}
	if err := BatchExtSetPoolSpan(0, 0, 1); err == nil {
		t.Fatal("BatchExtSetPoolSpan accepted a zero batch")
	}
	if err := BatchExtSetPoolSpanType(0, 1, PoolSpanTypeDecisionOption); err == nil {
		t.Fatal("BatchExtSetPoolSpanType accepted a zero batch")
	}
	if err := BatchExtSetAttnScope(0, 0, 1); err == nil {
		t.Fatal("BatchExtSetAttnScope accepted a zero batch")
	}
	if _, err := GetEmbeddingsPoolSpan(0, 1, 1); err == nil {
		t.Fatal("GetEmbeddingsPoolSpan accepted a zero context")
	}
	if _, err := NSpansMax(0); err == nil {
		t.Fatal("NSpansMax accepted a zero context")
	}
	if _, err := BatchExtAddToken(0, 0, 1); err == nil {
		t.Fatal("BatchExtAddToken accepted a zero batch")
	}
	if _, err := Process(0, ProcessTypeDecode, 1); err == nil {
		t.Fatal("Process accepted a zero context")
	}
}

func TestBatchExtProcessMatchesDecode(t *testing.T) {
	testModelFileName(t)
	testSetup(t)
	model, ctx := testBatchExtContext(t, ContextDefaultParams())

	vocab := ModelGetVocab(model)
	nVocab := int(VocabNTokens(vocab))
	tokens := Tokenize(vocab, "This is a test", true, true)
	if len(tokens) == 0 {
		t.Fatal("Tokenize returned zero tokens")
	}

	if rc, _ := Decode(ctx, BatchGetOne(tokens)); rc != 0 {
		t.Fatalf("Decode returned %d", rc)
	}
	logits, _ := GetLogitsIth(ctx, -1, nVocab)
	want := slices.Clone(logits)

	mem, err := GetMemory(ctx)
	if err != nil {
		t.Fatalf("GetMemory failed: %v", err)
	}
	MemoryClear(mem, true)

	batch, err := BatchExtInit(ctx)
	if err != nil {
		t.Fatalf("BatchExtInit failed: %v", err)
	}
	defer BatchExtFree(batch)

	for i, tok := range tokens {
		idx, err := BatchExtAddToken(batch, 0, tok)
		if err != nil {
			t.Fatalf("BatchExtAddToken failed: %v", err)
		}
		if idx != int32(i) {
			t.Fatalf("BatchExtAddToken returned index %d, want %d", idx, i)
		}
		if err := BatchExtSetPos(batch, idx, Pos(i)); err != nil {
			t.Fatalf("BatchExtSetPos failed: %v", err)
		}
	}
	if err := BatchExtSetOutputLogits(batch, int32(len(tokens)-1), true); err != nil {
		t.Fatalf("BatchExtSetOutputLogits failed: %v", err)
	}

	rc, err := Process(ctx, ProcessTypeDecode, batch)
	if err != nil || rc != 0 {
		t.Fatalf("Process returned %d, %v", rc, err)
	}

	got, _ := GetLogitsIth(ctx, -1, nVocab)
	if got == nil {
		t.Fatal("GetLogitsIth returned no logits after Process")
	}
	for i := range want {
		if d := got[i] - want[i]; d > 1e-3 || d < -1e-3 {
			t.Fatalf("logit %d is %v after Process, %v after Decode", i, got[i], want[i])
		}
	}

	if err := BatchExtClear(batch); err != nil {
		t.Fatalf("BatchExtClear failed: %v", err)
	}
	if err := BatchExtSetPos(batch, 0, 0); !errors.Is(err, ErrBatchExtRejected) {
		t.Fatalf("BatchExtSetPos on a cleared batch returned %v, want ErrBatchExtRejected", err)
	}
}

func fillTextRows(batch BatchExt, tokens []Token) error {
	if err := BatchExtClear(batch); err != nil {
		return err
	}
	for i, tok := range tokens {
		idx, err := BatchExtAddToken(batch, 0, tok)
		if err != nil {
			return err
		}
		if idx != int32(i) {
			return fmt.Errorf("row %d has index %d", i, idx)
		}
		if err := BatchExtSetPos(batch, idx, Pos(i)); err != nil {
			return err
		}
		if err := BatchExtSetOutputLogits(batch, idx, i == len(tokens)-1); err != nil {
			return err
		}
	}
	return nil
}

func TestBatchExtAllocations(t *testing.T) {
	testModelFileName(t)
	testSetup(t)
	_, ctx := testBatchExtContext(t, ContextDefaultParams())

	batch, err := BatchExtInit(ctx)
	if err != nil {
		t.Fatalf("BatchExtInit failed: %v", err)
	}
	defer BatchExtFree(batch)

	// The race detector makes sync.Pool drop items, so allow up to 2 per row.
	tokens := make([]Token, 512)
	allocs := testing.AllocsPerRun(20, func() {
		if err := fillTextRows(batch, tokens); err != nil {
			t.Fatal(err)
		}
	})
	if allocs > float64(2*len(tokens)) {
		t.Fatalf("%v allocations for %d rows", allocs, len(tokens))
	}
}

func TestBatchExtConcurrentFill(t *testing.T) {
	testModelFileName(t)
	testSetup(t)
	model, ctx := testBatchExtContext(t, ContextDefaultParams())
	nVocab := int(VocabNTokens(ModelGetVocab(model)))
	mem, err := GetMemory(ctx)
	if err != nil {
		t.Fatalf("GetMemory failed: %v", err)
	}

	const nBatches = 8
	tokens := make([][]Token, nBatches)
	batches := make([]BatchExt, nBatches)
	for i := range batches {
		for j := range 64 {
			tokens[i] = append(tokens[i], Token(100+i*64+j))
		}
		if batches[i], err = BatchExtInit(ctx); err != nil {
			t.Fatalf("BatchExtInit failed: %v", err)
		}
		defer BatchExtFree(batches[i])
	}

	process := func(batch BatchExt) []float32 {
		t.Helper()
		MemoryClear(mem, true)
		if rc, err := Process(ctx, ProcessTypeDecode, batch); err != nil || rc != 0 {
			t.Fatalf("Process returned %d, %v", rc, err)
		}
		logits, err := GetLogitsIth(ctx, -1, nVocab)
		if err != nil || logits == nil {
			t.Fatalf("GetLogitsIth returned no logits: %v", err)
		}
		return slices.Clone(logits)
	}

	want := make([][]float32, nBatches)
	for i, batch := range batches {
		if err := fillTextRows(batch, tokens[i]); err != nil {
			t.Fatal(err)
		}
		want[i] = process(batch)
	}

	var wg sync.WaitGroup
	for i, batch := range batches {
		wg.Go(func() {
			for range 50 {
				if err := fillTextRows(batch, tokens[i]); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	if t.Failed() {
		return
	}

	for i, batch := range batches {
		got := process(batch)
		for j := range got {
			if d := got[j] - want[i][j]; d > 1e-3 || d < -1e-3 {
				t.Fatalf("batch %d logit %d is %v after a concurrent fill, want %v", i, j, got[j], want[i][j])
			}
		}
	}
}

func BenchmarkBatchExtTextRows(b *testing.B) {
	benchmarkSetupOnce(b)
	batch, err := BatchExtInit(benchCtx)
	if err != nil {
		b.Fatal(err)
	}
	defer BatchExtFree(batch)

	for _, n := range []int{1, 128, 1024} {
		tokens := make([]Token, n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := fillTextRows(batch, tokens); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestBatchExtErrors(t *testing.T) {
	testModelFileName(t)
	testSetup(t)
	params := ContextDefaultParams()
	params.NBatch = 2
	params.NUbatch = 2
	model, ctx := testBatchExtContext(t, params)

	batch, err := BatchExtInit(ctx)
	if err != nil {
		t.Fatalf("BatchExtInit failed: %v", err)
	}
	defer BatchExtFree(batch)

	if _, err := BatchExtAddToken(batch, SeqId(NSeqMax(ctx)), 1); !errors.Is(err, ErrBatchExtInvalidSeqID) {
		t.Fatalf("out of range sequence ID returned %v, want ErrBatchExtInvalidSeqID", err)
	}
	if _, err := BatchExtAddToken(batch, 0, Token(VocabNTokens(ModelGetVocab(model)))); !errors.Is(err, ErrBatchExtInvalidToken) {
		t.Fatalf("out of range token returned %v, want ErrBatchExtInvalidToken", err)
	}

	// The rejected token above still took a slot, so clear before filling.
	BatchExtClear(batch)

	nEmbd := int(ModelNEmbdInp(model))
	idx, err := BatchExtAddEmbd(batch, 0, make([]float32, nEmbd), nEmbd)
	if err != nil {
		t.Fatalf("BatchExtAddEmbd failed: %v", err)
	}
	if err := BatchExtSetEmbdToken(batch, idx, make([]float32, nEmbd), nEmbd); !errors.Is(err, ErrBatchExtRejected) {
		t.Fatalf("second embedding for one entry returned %v, want ErrBatchExtRejected", err)
	}
	if err := BatchExtSetEmbdState(batch, idx, make([]float32, nEmbd), nEmbd); !errors.Is(err, ErrBatchExtRejected) {
		t.Fatalf("BatchExtSetEmbdState returned %v, want ErrBatchExtRejected", err)
	}
	if _, err := BatchExtAddEmbd(batch, 0, make([]float32, 3), 2); !errors.Is(err, ErrBatchExtInvalidToken) {
		t.Fatalf("ragged embedding returned %v, want ErrBatchExtInvalidToken", err)
	}
	if err := BatchExtSetPos(batch, idx, 0, 0, 0, 0, 0); !errors.Is(err, ErrBatchExtRejected) {
		t.Fatalf("five positions returned %v, want ErrBatchExtRejected", err)
	}
	if err := BatchExtSetPos(batch, 99, 0); !errors.Is(err, ErrBatchExtRejected) {
		t.Fatalf("out of range index returned %v, want ErrBatchExtRejected", err)
	}
	if err := BatchExtAddSeq(batch, idx, 0); err != nil {
		t.Fatalf("BatchExtAddSeq failed: %v", err)
	}
	testDecisionSetters(t, batch, idx)
	if err := BatchExtSetOutputEmbd(batch, idx, true); err != nil {
		t.Fatalf("BatchExtSetOutputEmbd failed: %v", err)
	}

	if _, err := BatchExtAdd(batch, 0); err != nil {
		t.Fatalf("BatchExtAdd failed: %v", err)
	}
	if _, err := BatchExtAddToken(batch, 0, 1); !errors.Is(err, ErrBatchFull) {
		t.Fatalf("third entry in a batch of 2 returned %v, want ErrBatchFull", err)
	}
}

// testDecisionSetters checks the decision setters that the library has.
// llama.cpp b12921 replaces the decision order and group with pool spans and attention scopes.
func testDecisionSetters(t *testing.T, batch BatchExt, idx int32) {
	t.Helper()

	if err := BatchExtSetDecisionOrder(batch, idx, DecisionOrderOption); !errors.Is(err, ErrBatchExtNoDecisionOrder) {
		if err != nil {
			t.Fatalf("BatchExtSetDecisionOrder failed: %v", err)
		}
		if err := BatchExtSetDecisionOrder(batch, 99, DecisionOrderOption); !errors.Is(err, ErrBatchExtRejected) {
			t.Fatalf("out of range decision order index returned %v, want ErrBatchExtRejected", err)
		}
		BatchExtSetDecisionOrder(batch, idx, DecisionOrderNone)
	}
	if err := BatchExtSetDecisionGroup(batch, idx, 1); !errors.Is(err, ErrBatchExtNoDecisionGroup) {
		if err != nil {
			t.Fatalf("BatchExtSetDecisionGroup failed: %v", err)
		}
		if err := BatchExtSetDecisionGroup(batch, 99, 1); !errors.Is(err, ErrBatchExtRejected) {
			t.Fatalf("out of range decision group index returned %v, want ErrBatchExtRejected", err)
		}
		if err := BatchExtSetDecisionGroup(batch, idx, -1); !errors.Is(err, ErrBatchExtRejected) {
			t.Fatalf("negative decision group returned %v, want ErrBatchExtRejected", err)
		}
		BatchExtSetDecisionGroup(batch, idx, 0)
	}

	if err := BatchExtSetPoolSpan(batch, idx, 1); !errors.Is(err, ErrBatchExtNoPoolSpan) {
		if err != nil {
			t.Fatalf("BatchExtSetPoolSpan failed: %v", err)
		}
		if err := BatchExtSetPoolSpan(batch, 99, 1); !errors.Is(err, ErrBatchExtRejected) {
			t.Fatalf("out of range pool span index returned %v, want ErrBatchExtRejected", err)
		}
		if err := BatchExtSetPoolSpan(batch, idx, -1); !errors.Is(err, ErrBatchExtRejected) {
			t.Fatalf("negative pool span returned %v, want ErrBatchExtRejected", err)
		}
		if err := BatchExtSetPoolSpanType(batch, 1, PoolSpanTypeDecisionOption); err != nil {
			t.Fatalf("BatchExtSetPoolSpanType failed: %v", err)
		}
		if err := BatchExtSetPoolSpanType(batch, 0, PoolSpanTypeDecisionOption); !errors.Is(err, ErrBatchExtRejected) {
			t.Fatalf("pool span 0 returned %v, want ErrBatchExtRejected", err)
		}
		if err := BatchExtSetPoolSpanType(batch, 1, PoolSpanType(99)); !errors.Is(err, ErrBatchExtRejected) {
			t.Fatalf("unknown pool span type returned %v, want ErrBatchExtRejected", err)
		}
		BatchExtSetPoolSpan(batch, idx, 0)
	}
	if err := BatchExtSetAttnScope(batch, idx, 1); !errors.Is(err, ErrBatchExtNoAttnScope) {
		if err != nil {
			t.Fatalf("BatchExtSetAttnScope failed: %v", err)
		}
		if err := BatchExtSetAttnScope(batch, 99, 1); !errors.Is(err, ErrBatchExtRejected) {
			t.Fatalf("out of range attention scope index returned %v, want ErrBatchExtRejected", err)
		}
		if err := BatchExtSetAttnScope(batch, idx, -1); !errors.Is(err, ErrBatchExtRejected) {
			t.Fatalf("negative attention scope returned %v, want ErrBatchExtRejected", err)
		}
		BatchExtSetAttnScope(batch, idx, 0)
	}
}

func TestNSpansMaxMissingSymbol(t *testing.T) {
	orig := hasNSpansMax
	t.Cleanup(func() { hasNSpansMax = orig })

	hasNSpansMax = false
	if n, err := NSpansMax(Context(1)); n != 0 || !errors.Is(err, ErrNoNSpansMax) {
		t.Fatalf("NSpansMax without symbol returned (%d, %v), want (0, ErrNoNSpansMax)", n, err)
	}
}

// llama.cpp accepts 64 spans when the context pools, and 1024 for decision heads otherwise.
func TestNSpansMax(t *testing.T) {
	tests := []struct {
		name       string
		pooling    PoolingType
		embeddings uint8
		want       uint32
	}{
		{"pooling", PoolingTypeMean, 1, 64},
		{"decision", PoolingTypeNone, 0, 1024},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testModelFileName(t)
			testSetup(t)
			params := ContextDefaultParams()
			params.NCtx = 64
			params.PoolingType = tt.pooling
			params.Embeddings = tt.embeddings
			_, ctx := testBatchExtContext(t, params)

			n, err := NSpansMax(ctx)
			if errors.Is(err, ErrNoNSpansMax) {
				t.Skip("library has no llama_n_spans_max")
			}
			if err != nil {
				t.Fatalf("NSpansMax failed: %v", err)
			}
			if n != tt.want {
				t.Fatalf("NSpansMax = %d, want %d", n, tt.want)
			}
		})
	}
}
