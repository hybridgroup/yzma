//go:build js && wasm

package llamawasm

import (
	"errors"
	"reflect"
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
}
