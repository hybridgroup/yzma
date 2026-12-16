//go:build js && wasm

package llamawasm

import (
	"errors"
	"reflect"
	"strings"
	"syscall/js"
	"testing"
)

// The fake ABI version 17 module records the arguments of the new calls.
const fakeABI17Source = `
globalThis.__yzmaABI17 = (function () {
	const heap = new Uint8Array(1 << 16);
	const dec = new TextDecoder();
	const enc = new TextEncoder();
	let next = 8;
	let last = null;

	function str(p) {
		let e = p;
		while (heap[e] !== 0) e++;
		return dec.decode(heap.subarray(p, e));
	}
	function strs(p, n) {
		const out = [];
		for (let i = 0; i < n; i++) { const s = str(p); out.push(s); p += enc.encode(s).length + 1; }
		return out;
	}
	function ints(p, n) {
		return Array.from(new Int32Array(heap.buffer, p, n));
	}
	function put(s, p, cap) {
		const b = enc.encode(s);
		if (b.length > cap) return -5;
		heap.set(b, p);
		return b.length;
	}

	const module = {
		HEAPU8: heap,
		_malloc: (n) => { const p = next; next += n + (8 - (n % 8)); return p; },
		_free: () => {},
		_yzma_abi_version: () => 17,
		_yzma_last_error: () => 0,
		_yzma_chat_apply_template_n: (tmpl, roles, contents, n, add, buf, cap) => {
			last = { tmpl: str(tmpl), roles: strs(roles, n), contents: strs(contents, n), add };
			let s = "";
			for (let i = 0; i < n; i++) s += "<" + last.roles[i] + ">" + last.contents[i];
			if (add) s += "<assistant>";
			return put(s, buf, cap);
		},
		_yzma_chat_builtin_templates: (buf, cap) => put("chatml\0llama3\0", buf, cap),
		_yzma_context_default_params: (out, n) => {
			const d = [512, 2048, 512, 1, 0, 4, 4, -1, -1, 1, 1, 0, 1, 1, 1, 0, 0];
			new Int32Array(heap.buffer, out, n).set(d.slice(0, n));
			return d.length;
		},
		_yzma_context_new_params: (model, values, n) => {
			last = { model, values: ints(values, n) };
			return 3;
		},
		_yzma_model_load_params: (path, values, n) => {
			last = { path: str(path), values: ints(values, n) };
			return 5;
		},
		_yzma_model_n_layer_swa: (model) => model === 1 ? 24 : -2,
		_yzma_n_spans_max: () => 1024,
		_yzma_model_dflash_variant: () => 1,
		_yzma_model_dflash_selector_top_k: () => 8,
		_yzma_model_target_layer_ids: (model, out, cap) => {
			const ids = Array.from({ length: 20 }, (_, i) => i * 2);
			new Int32Array(heap.buffer, out, Math.min(cap, ids.length)).set(ids.slice(0, cap));
			return ids.length;
		},
		_yzma_supports_mmap: () => 0,
		_yzma_supports_mlock: () => 0,
		_yzma_supports_rpc: () => 0,
		_yzma_flash_attn_type_name: (type, buf, cap) => put(["auto", "disabled", "enabled"][type + 1], buf, cap),
		_yzma_mtmd_helper_bitmap_init_from_buf: (mctx, buf, len, placeholder) => {
			const magic = Array.from(heap.subarray(buf, buf + 3));
			last = { mctx, magic, len, placeholder };
			return magic[0] === 0xff ? 4 : -4;
		},
		_yzma_mtmd_bitmap_set_mergeable: (bitmap, on) => { last = { bitmap, on }; return 0; },
		_yzma_mtmd_input_chunk_get_placeholder: (chunk) => chunk + 100,
		_yzma_mtmd_helper_get_n_tokens: () => 300,
		_yzma_mtmd_helper_get_n_pos: () => 40,
		_yzma_mtmd_log_set_verbosity: (level) => { last = { level }; },
		_yzma_detokenize: (vocab, tokens, n, buf, cap, remove, unparse) => {
			const words = ["<s>", "hello", " wonderful world"];
			let s = "";
			for (const t of ints(tokens, n)) if (!(remove && t === 0)) s += words[t];
			const b = enc.encode(s);
			if (b.length > cap) return -b.length;
			heap.set(b, buf);
			return b.length;
		},
	};

	return {
		module,
		last: () => JSON.stringify(last),
	};
})();
`

func fakeABI17(t *testing.T) js.Value {
	t.Helper()

	js.Global().Call("eval", fakeABI17Source)
	helper := js.Global().Get("__yzmaABI17")

	previous := mod
	mod = helper.Get("module")
	t.Cleanup(func() {
		mod = previous
		for _, s := range []*scratch{&tokenScratch, &textScratch, &pieceScratch, &outScratch} {
			s.ptr, s.size = 0, 0
		}
	})

	return helper
}

func TestChatApplyTemplateMessages(t *testing.T) {
	helper := fakeABI17(t)

	chat := []ChatMessage{
		NewChatMessage("system", "be brief"),
		NewChatMessage("user", "hi"),
		NewChatMessage("assistant", "hello"),
		NewChatMessage("user", "what is 2+2?"),
	}
	got, err := ChatApplyTemplateMessages("chatml", chat, true)
	if err != nil {
		t.Fatalf("ChatApplyTemplateMessages gave %v", err)
	}
	if want := "<system>be brief<user>hi<assistant>hello<user>what is 2+2?<assistant>"; got != want {
		t.Errorf("ChatApplyTemplateMessages gave %q, want %q", got, want)
	}
	want := `{"tmpl":"chatml","roles":["system","user","assistant","user"],"contents":["be brief","hi","hello","what is 2+2?"],"add":1}`
	if got := helper.Call("last").String(); got != want {
		t.Errorf("the shim got\n%s\nwant\n%s", got, want)
	}

	if _, err := ChatApplyTemplateMessages("chatml", []ChatMessage{NewChatMessage("user", "a\x00b")}, false); err == nil {
		t.Error("a NUL byte in a message gave no error")
	}
}

func TestChatBuiltinTemplates(t *testing.T) {
	fakeABI17(t)

	if got, want := ChatBuiltinTemplates(), []string{"chatml", "llama3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("ChatBuiltinTemplates gave %q, want %q", got, want)
	}
}

func TestABI17CallsOnOlderModule(t *testing.T) {
	fakeABI16(t)

	if _, err := ChatApplyTemplateMessages("chatml", nil, true); !errors.Is(err, ErrNoChat) {
		t.Errorf("ChatApplyTemplateMessages gave %v, want ErrNoChat", err)
	}
	if got := ChatBuiltinTemplates(); got != nil {
		t.Errorf("ChatBuiltinTemplates gave %q, want nil", got)
	}

	p := ContextDefaultParams()
	p.TypeK = GGMLTypeQ8_0
	if _, err := InitFromModel(Model(1), p); !errors.Is(err, ErrNoContextParams) {
		t.Errorf("InitFromModel with a q8_0 cache gave %v, want ErrNoContextParams", err)
	}
	if _, err := ModelNLayerSWA(Model(1)); !errors.Is(err, ErrModelNoNLayerSWA) {
		t.Errorf("ModelNLayerSWA gave %v, want ErrModelNoNLayerSWA", err)
	}
	if _, err := NSpansMax(Context(1)); !errors.Is(err, ErrNoNSpansMax) {
		t.Errorf("NSpansMax gave %v, want ErrNoNSpansMax", err)
	}
	if v := ModelDFlashVariant(Model(1)); v != DFlashVariantNone {
		t.Errorf("ModelDFlashVariant gave %d, want DFlashVariantNone", v)
	}

	if _, err := MtmdHelperBitmapInitFromBuf(MtmdContext(1), []byte{1}, false); !errors.Is(err, ErrNoMtmdHelpers) {
		t.Errorf("MtmdHelperBitmapInitFromBuf gave %v, want ErrNoMtmdHelpers", err)
	}

	mp := ModelDefaultParams()
	mp.VocabOnly = 1
	if _, err := ModelLoadFromFile("m.gguf", mp); !errors.Is(err, ErrNoContextParams) {
		t.Errorf("ModelLoadFromFile with VocabOnly gave %v, want ErrNoContextParams", err)
	}
}

func TestContextParams(t *testing.T) {
	helper := fakeABI17(t)

	p := ContextDefaultParams()
	if p.FlashAttentionType != FlashAttentionTypeAuto || p.TypeK != GGMLTypeF16 || p.TypeV != GGMLTypeF16 ||
		p.Offload_kqv != 1 || p.OpOffload != 1 || p.SwaFull != 0 {
		t.Errorf("ContextDefaultParams gave %+v, want the defaults of the module", p)
	}

	p.NCtx = 4096
	p.NThreads = 8
	p.NThreadsBatch = 2
	p.TypeK = GGMLTypeQ8_0
	p.TypeV = GGMLTypeQ8_0
	p.FlashAttentionType = FlashAttentionTypeEnabled
	p.Embeddings = 1
	p.KVUnified = 1
	ctx, err := InitFromModel(Model(2), p)
	if err != nil || ctx != 3 {
		t.Fatalf("InitFromModel gave %d, %v", ctx, err)
	}
	want := `{"model":2,"values":[4096,0,0,0,0,8,2,-1,1,8,8,1,1,1,1,0,1]}`
	if got := helper.Call("last").String(); got != want {
		t.Errorf("the shim got\n%s\nwant\n%s", got, want)
	}
}

func TestModelParams(t *testing.T) {
	helper := fakeABI17(t)

	p := ModelDefaultParams()
	p.NGpuLayers = 99
	p.VocabOnly = 1
	model, err := ModelLoadFromFile("m.gguf", p)
	if err != nil || model != 5 {
		t.Fatalf("ModelLoadFromFile gave %d, %v", model, err)
	}
	want := `{"path":"m.gguf","values":[99,1,0]}`
	if got := helper.Call("last").String(); got != want {
		t.Errorf("the shim got\n%s\nwant\n%s", got, want)
	}
}

func TestABI17Accessors(t *testing.T) {
	fakeABI17(t)

	if n, err := ModelNLayerSWA(Model(1)); err != nil || n != 24 {
		t.Errorf("ModelNLayerSWA gave %d, %v, want 24", n, err)
	}
	if _, err := ModelNLayerSWA(Model(9)); err == nil {
		t.Error("ModelNLayerSWA of a bad handle gave no error")
	}
	if n, err := NSpansMax(Context(1)); err != nil || n != 1024 {
		t.Errorf("NSpansMax gave %d, %v, want 1024", n, err)
	}
	if v := ModelDFlashVariant(Model(1)); v != DFlashVariantDFlash2 {
		t.Errorf("ModelDFlashVariant gave %d, want DFlashVariantDFlash2", v)
	}
	if k := ModelDFlashSelectorTopK(Model(1)); k != 8 {
		t.Errorf("ModelDFlashSelectorTopK gave %d, want 8", k)
	}
	ids := ModelTargetLayerIDs(Model(1))
	if len(ids) != 20 || ids[0] != 0 || ids[19] != 38 {
		t.Errorf("ModelTargetLayerIDs gave %v", ids)
	}
	if SupportsMmap() || SupportsMlock() || SupportsRpc() {
		t.Error("a browser module supports mmap, mlock or rpc")
	}
	if got := FlashAttnTypeName(FlashAttentionTypeEnabled); got != "enabled" {
		t.Errorf("FlashAttnTypeName gave %q, want enabled", got)
	}
}

func TestDetokenize(t *testing.T) {
	fakeABI17(t)

	tokens := []Token{0, 1, 2, 2, 2, 2, 2, 2, 2, 2}
	want := "<s>hello" + strings.Repeat(" wonderful world", 8)
	if got := Detokenize(Vocab(1), tokens, false, true); got != want {
		t.Errorf("Detokenize gave %q, want %q", got, want)
	}
	if got := Detokenize(Vocab(1), tokens, true, true); got != strings.TrimPrefix(want, "<s>") {
		t.Errorf("Detokenize with removeSpecial gave %q", got)
	}
}

func TestMtmdHelpers(t *testing.T) {
	helper := fakeABI17(t)

	bitmap, err := MtmdHelperBitmapInitFromBuf(MtmdContext(3), []byte{0xff, 0xd8, 0xff, 0xe0}, true)
	if err != nil || bitmap != 4 {
		t.Fatalf("MtmdHelperBitmapInitFromBuf gave %d, %v", bitmap, err)
	}
	if got, want := helper.Call("last").String(), `{"mctx":3,"magic":[255,216,255],"len":4,"placeholder":1}`; got != want {
		t.Errorf("the shim got %s, want %s", got, want)
	}
	if _, err := MtmdHelperBitmapInitFromBuf(MtmdContext(3), []byte("not an image"), false); err == nil {
		t.Error("bytes that do not decode gave no error")
	}

	MtmdBitmapSetMergeable(bitmap, true)
	if got, want := helper.Call("last").String(), `{"bitmap":4,"on":1}`; got != want {
		t.Errorf("the shim got %s, want %s", got, want)
	}
	if got := MtmdInputChunkGetPlaceholder(MtmdInputChunk(2)); got != 102 {
		t.Errorf("MtmdInputChunkGetPlaceholder gave %d, want 102", got)
	}
	if got := MtmdHelperGetNTokens(MtmdInputChunks(1)); got != 300 {
		t.Errorf("MtmdHelperGetNTokens gave %d, want 300", got)
	}
	if got := MtmdHelperGetNPos(MtmdInputChunks(1)); got != 40 {
		t.Errorf("MtmdHelperGetNPos gave %d, want 40", got)
	}

	MtmdLogSet(LogSilent())
	if got, want := helper.Call("last").String(), `{"level":99}`; got != want {
		t.Errorf("the shim got %s, want %s", got, want)
	}
}
