//go:build js && wasm

package llamawasm

import (
	"slices"
	"strings"
	"syscall/js"
	"testing"
)

// The fake module records the name and the arguments of each sampler added to the chain.
// Tokens 3 and 5 end the generation.
const fakeNewSamplerSource = `
globalThis.__yzmaNewSampler = (function () {
	const heap = new Uint8Array(1 << 16);
	let next = 8;
	let made = [];
	let chain = [];

	const module = {
		HEAPU8: heap,
		_malloc: (n) => { const p = next; next += n + (8 - (n % 8)); return p; },
		_free: () => {},
		_yzma_abi_version: () => 17,
		_yzma_last_error: () => 0,
		_yzma_model_get_vocab: () => 1,
		_yzma_vocab_n_tokens: () => 8,
		_yzma_vocab_is_eog: (vocab, token) => (token === 3 || token === 5) ? 1 : 0,
		_yzma_model_n_ctx_train: () => 2048,
		_yzma_sampler_chain_new: () => { made = []; chain = []; return 1000; },
		_yzma_sampler_chain_add: (c, s) => { chain.push(made[s - 1]); },
		_yzma_sampler_logit_bias: (n, tokens, biases, count) => {
			const t = Array.from(new Int32Array(heap.buffer, tokens, count));
			const b = Array.from(new Float32Array(heap.buffer, biases, count));
			return made.push("logit_bias " + t.join() + " " + b.join());
		},
		_yzma_sampler_dry: (vocab, mult, base, allowed, last) => made.push("dry " + last),
	};
	for (const name of ["dist", "temp", "temp_ext", "top_k", "top_p", "min_p", "typical", "xtc",
		"top_n_sigma", "penalties", "mirostat", "mirostat_v2", "adaptive_p", "infill"]) {
		module["_yzma_sampler_" + name] = () => made.push(name);
	}

	return { module, chain: () => chain.join("|") };
})();
`

func TestNewSampler(t *testing.T) {
	js.Global().Call("eval", fakeNewSamplerSource)
	helper := js.Global().Get("__yzmaNewSampler")

	previous := mod
	mod = helper.Get("module")
	t.Cleanup(func() { mod = previous })

	params := func(change func(p *SamplerParams)) *SamplerParams {
		p := DefaultSamplerParams()
		change(p)
		return p
	}
	defaults := params(func(*SamplerParams) {})

	if s := NewSampler(1, DefaultSamplers, nil); s != 0 {
		t.Errorf("nil params gave sampler %d, want 0", s)
	}
	if s := NewSampler(0, DefaultSamplers, defaults); s != 0 {
		t.Errorf("no model gave sampler %d, want 0", s)
	}
	if s := NewSampler(1, nil, defaults); s != 0 {
		t.Errorf("no samplers gave sampler %d, want 0", s)
	}
	if s := NewSampler(1, DefaultSamplers, params(func(p *SamplerParams) { p.Mirostat = 3 })); s != 0 {
		t.Errorf("Mirostat 3 gave sampler %d, want 0", s)
	}

	cases := []struct {
		name     string
		samplers []SamplerType
		params   *SamplerParams
		want     []string
	}{
		{"default", DefaultSamplers, defaults, []string{"penalties", "dry 2048", "top_n_sigma", "top_k",
			"typical", "top_p", "min_p", "xtc", "temp_ext", "dist"}},
		{"ignore eos", []SamplerType{SamplerTypeTopK}, params(func(p *SamplerParams) { p.IgnoreEos = true }),
			[]string{"logit_bias 3,5 -Infinity,-Infinity", "top_k", "dist"}},
		{"infill", []SamplerType{SamplerTypeTopK, SamplerTypeInfill}, defaults, []string{"top_k", "infill", "dist"}},
		{"adaptive-p last", []SamplerType{SamplerTypeAdaptiveP, SamplerTypeTopK}, defaults, []string{"top_k", "adaptive_p"}},
		{"mirostat", DefaultSamplers, params(func(p *SamplerParams) { p.Mirostat = 1 }), []string{"temp", "mirostat"}},
		{"mirostat v2", DefaultSamplers, params(func(p *SamplerParams) { p.Mirostat = 2 }), []string{"temp", "mirostat_v2"}},
	}
	for _, c := range cases {
		if s := NewSampler(1, c.samplers, c.params); s == 0 {
			t.Errorf("%s: got no sampler", c.name)
			continue
		}
		if got := strings.Split(helper.Call("chain").String(), "|"); !slices.Equal(got, c.want) {
			t.Errorf("%s: chain is %v, want %v", c.name, got, c.want)
		}
	}
}
