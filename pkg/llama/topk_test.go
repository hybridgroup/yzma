package llama

import (
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

// simpleTopKLogits keeps each token that has fewer than k earlier logits at or above it.
func simpleTopKLogits(logits []float32, k int) []TokenData {
	var out []TokenData
	for i, v := range logits {
		n := 0
		for _, e := range logits[:i] {
			if e >= v {
				n++
			}
		}
		if n < k {
			out = append(out, TokenData{Id: Token(i), Logit: v})
		}
	}
	return out
}

func TestTopKLogits(t *testing.T) {
	inf := float32(math.Inf(1))
	rng := rand.New(rand.NewPCG(1, 2))

	kinds := map[string]func(i int) float32{
		"random":     func(int) float32 { return float32(rng.NormFloat64()) },
		"ties":       func(int) float32 { return float32(rng.IntN(5)) },
		"equal":      func(int) float32 { return 1 },
		"ascending":  func(i int) float32 { return float32(i) },
		"descending": func(i int) float32 { return float32(-i) },
		"infinities": func(int) float32 { return []float32{-inf, 0, 1, inf}[rng.IntN(4)] },
	}

	var dst []TokenData
	for name, value := range kinds {
		t.Run(name, func(t *testing.T) {
			for _, n := range []int{2, 9, 64, 129, 130, 137, 1003} {
				logits := make([]float32, n)
				for i := range logits {
					logits[i] = value(i)
				}
				for _, k := range []int{1, 2, 7, 8, 40, 127, 128} {
					if k >= n {
						continue
					}
					dst = TopKLogits(logits, k, dst)
					if want := simpleTopKLogits(logits, k); !slices.Equal(dst, want) {
						t.Fatalf("n %d k %d: got %v, want %v", n, k, dst, want)
					}
				}
			}
		})
	}
}

func TestTopKLogitsNeedsFullVocabulary(t *testing.T) {
	logits := make([]float32, 200)
	for _, k := range []int{-1, 0, MaxTopKLogits + 1, 200, 201} {
		if got := TopKLogits(logits, k, nil); len(got) != 0 {
			t.Errorf("k %d: got %d tokens, want none", k, len(got))
		}
	}
	if got := TopKLogits(nil, 1, nil); len(got) != 0 {
		t.Errorf("no logits: got %d tokens, want none", len(got))
	}

	// 199 is in the partial block at the end.
	for _, i := range []int{0, 9, 10, 100, 199} {
		logits := make([]float32, 200)
		logits[i] = float32(math.NaN())
		if got := TopKLogits(logits, 10, nil); len(got) != 0 {
			t.Errorf("NaN at %d: got %d tokens, want none", i, len(got))
		}
	}
}

func TestBlockAtMost(t *testing.T) {
	nan := float32(math.NaN())
	inf := float32(math.Inf(1))
	for i := range block {
		for _, v := range []float32{-inf, 0, 1, 2, inf, nan} {
			var b [block]float32
			b[i] = v
			want := v <= 1
			if got := maxAtMost(&b, 1); got != want {
				t.Errorf("maxAtMost with %v at %d: got %v, want %v", v, i, got, want)
			}
			if got := eachAtMost(&b, 1); got != want {
				t.Errorf("eachAtMost with %v at %d: got %v, want %v", v, i, got, want)
			}
		}
	}
}

func testChain(samplers ...Sampler) Sampler {
	chain := SamplerChainInit(SamplerChainDefaultParams())
	for _, s := range samplers {
		SamplerChainAdd(chain, s)
	}
	return chain
}

func TestTopKSampler(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	model, err := ModelLoadFromFile(testModelFileName(t), ModelDefaultParams())
	if err != nil {
		t.Fatalf("ModelLoadFromFile failed: %v", err)
	}
	defer ModelFree(model)

	ctx, err := InitFromModel(model, ContextDefaultParams())
	if err != nil {
		t.Fatalf("InitFromModel failed: %v", err)
	}
	defer Free(ctx)

	vocab := ModelGetVocab(model)
	nVocab := VocabNTokens(vocab)

	fromParams := func(change func(p *SamplerParams)) Sampler {
		p := DefaultSamplerParams()
		p.Seed = 42
		change(p)
		return NewSampler(model, DefaultSamplers, p)
	}
	penalties := func() Sampler { return SamplerInitPenalties(nVocab, 64, 1.5, 0.5, 0.5) }

	cases := []struct {
		name    string
		chain   Sampler
		filters bool
	}{
		{"default", fromParams(func(*SamplerParams) {}), true},
		{"hot", fromParams(func(p *SamplerParams) { p.Temp = 3; p.TopP = 1; p.MinP = 0 }), true},
		{"xtc", fromParams(func(p *SamplerParams) { p.XTCProbability = 1; p.XTCThreshold = 0.01 }), true},
		{"greedy", testChain(SamplerInitTopK(1), SamplerInitGreedy()), true},
		{"k 128", testChain(SamplerInitTopK(128), SamplerInitDist(42)), true},
		{"penalties last", testChain(SamplerInitTopK(40), penalties(), SamplerInitDist(42)), true},
		{"k 129", testChain(SamplerInitTopK(129), SamplerInitDist(42)), false},
		{"k 0", testChain(SamplerInitTopK(0), SamplerInitDist(42)), false},
		{"penalties first", testChain(penalties(), SamplerInitTopK(1), SamplerInitGreedy()), false},
		{"temp first", testChain(SamplerInitTemp(0.5), SamplerInitTopK(40), SamplerInitDist(42)), false},
		{"no top-k", testChain(SamplerInitDist(42)), false},
		{"empty chain", testChain(), false},
		{"not a chain", SamplerInitGreedy(), false},
	}

	mem, err := GetMemory(ctx)
	if err != nil {
		t.Fatalf("GetMemory failed: %v", err)
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			defer SamplerFree(c.chain)

			s := NewTopKSampler(c.chain, vocab)
			if s.Filters() != c.filters {
				t.Fatalf("Filters is %v, want %v", s.Filters(), c.filters)
			}
			if c.name == "empty chain" {
				return
			}

			// The clone samples the same logits, so each token must match.
			native := SamplerClone(c.chain)
			defer SamplerFree(native)

			MemoryClear(mem, true)
			batch := BatchGetOne(Tokenize(vocab, "Once upon a time", true, true))
			for i := range 48 {
				if _, err := Decode(ctx, batch); err != nil {
					t.Fatalf("Decode failed: %v", err)
				}
				want := SamplerSample(native, ctx, -1)
				got := s.Sample(ctx, -1)
				if got != want {
					t.Fatalf("token %d: got %d, want %d", i, got, want)
				}
				batch = BatchGetOne([]Token{got})
			}
		})
	}

	t.Run("zero chain", func(t *testing.T) {
		if got := NewTopKSampler(0, vocab).Sample(ctx, -1); got != TokenNull {
			t.Errorf("got %d, want TokenNull", got)
		}
	})
}

func BenchmarkTopKSampler(b *testing.B) {
	if os.Getenv("YZMA_LIB") == "" {
		b.Skip("no YZMA_LIB skipping benchmark")
	}
	benchmarkSetupOnce(b)

	vocab := ModelGetVocab(benchModel)
	if _, err := Decode(benchCtx, BatchGetOne(Tokenize(vocab, "Once upon a time", true, true))); err != nil {
		b.Fatalf("Decode failed: %v", err)
	}
	Synchronize(benchCtx)

	for _, k := range []int32{20, 64} {
		chain := testChain(SamplerInitTopK(k), SamplerInitTopP(0.95, 0), SamplerInitTemp(0), SamplerInitDist(42))
		defer SamplerFree(chain)

		name := map[int32]string{20: "k20", 64: "k64"}[k]
		b.Run(name+"/SamplerSample", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				SamplerSample(chain, benchCtx, -1)
			}
		})
		b.Run(name+"/TopKSampler", func(b *testing.B) {
			s := NewTopKSampler(chain, vocab)
			b.ReportAllocs()
			for b.Loop() {
				s.Sample(benchCtx, -1)
			}
		})
	}
}

func TestTopKSamplerBackendSampling(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	model, err := ModelLoadFromFile(testModelFileName(t), ModelDefaultParams())
	if err != nil {
		t.Fatalf("ModelLoadFromFile failed: %v", err)
	}
	defer ModelFree(model)

	ctx, err := InitFromModel(model, ContextDefaultParams())
	if err != nil {
		t.Fatalf("InitFromModel failed: %v", err)
	}
	defer Free(ctx)

	mem, err := GetMemory(ctx)
	if err != nil {
		t.Fatalf("GetMemory failed: %v", err)
	}

	vocab := ModelGetVocab(model)
	prompt := Tokenize(vocab, "Once upon a time", true, true)
	decode := func(t *testing.T) {
		t.Helper()
		MemoryClear(mem, true)
		if _, err := Decode(ctx, BatchGetOne(prompt)); err != nil {
			t.Fatalf("Decode failed: %v", err)
		}
	}

	ban := func(token Token) Sampler {
		return SamplerInitLogitBias(VocabNTokens(vocab), 1, &LogitBias{Token: token, Bias: float32(math.Inf(-1))})
	}
	sample := func(chain Sampler) Token {
		defer SamplerFree(chain)
		return SamplerSample(chain, ctx, -1)
	}

	decode(t)
	best := sample(testChain(SamplerInitGreedy()))
	second := sample(testChain(ban(best), SamplerInitGreedy()))

	// The backend bans the best token and the CPU bans the second. So without the
	// fallback neither case can give the right token.
	chain := testChain(SamplerInitTopK(40), ban(second), SamplerInitGreedy())
	defer SamplerFree(chain)

	s := NewTopKSampler(chain, vocab)
	if !s.Filters() {
		t.Fatal("Filters is false, want true")
	}

	cases := []struct {
		name    string
		backend Sampler
		token   Token
	}{
		{"token", testChain(ban(best), SamplerInitGreedy()), second},
		{"logits", testChain(ban(best), SamplerInitTopK(5)), TokenNull},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			defer SamplerFree(c.backend)

			if !SetSampler(ctx, 0, c.backend) {
				t.Skip("backend sampling is not available")
			}
			defer SetSampler(ctx, 0, 0)
			decode(t)

			token, err := GetSampledTokenIth(ctx, -1)
			if err != nil {
				t.Fatalf("GetSampledTokenIth failed: %v", err)
			}
			// Metal needs an Apple7 GPU for argmax. The macOS CI runner does not have one.
			if token == TokenNull && c.token != TokenNull {
				t.Skip("the backend cannot run the greedy sampler")
			}
			if token != c.token {
				t.Fatalf("backend token is %d, want %d", token, c.token)
			}

			want := SamplerSample(chain, ctx, -1)
			if want == best {
				t.Fatalf("the backend did not ban token %d", best)
			}
			if got := s.Sample(ctx, -1); got != want {
				t.Errorf("got %d, want %d", got, want)
			}
		})
	}

	t.Run("removed", func(t *testing.T) {
		decode(t)
		if got := s.Sample(ctx, -1); got != best {
			t.Errorf("got %d, want %d", got, best)
		}
	})
}
