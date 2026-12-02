//go:build js && wasm

package llamawasm

import (
	"errors"
	"syscall/js"
	"testing"
)

// The fake ABI version 16 module reads the arrays of yzma_process_span and
// gives the span id times 10 as the result of a span.
const fakeABI16Source = `
globalThis.__yzmaABI16 = (function () {
	const heap = new Uint8Array(1 << 16);
	let next = 8;
	let last = null;

	function ints(p, n) {
		return p === 0 ? null : Array.from(new Int32Array(heap.buffer, p, n));
	}

	return {
		module: {
			HEAPU8: heap,
			_malloc: (n) => { const p = next; next += n + (8 - (n % 8)); return p; },
			_free: () => {},
			_yzma_abi_version: () => 16,
			_yzma_last_error: () => 0,
			_yzma_context_n_batch: () => 8,
			_yzma_context_n_seq_max: () => 2,
			_yzma_process: () => { last = "process"; return 0; },
			_yzma_process_embd: () => { last = "process_embd"; return 0; },
			_yzma_process_ext: () => { last = "process_ext"; return 0; },
			_yzma_process_span: (ctx, type, tokens, pos, nPos, nSeq, seqs, nSeqMax, outputs, span, types, nTypes, scope, embd, desc, n) => {
				last = {
					ctx, type, nPos,
					tokens: ints(tokens, n),
					span: ints(span, n),
					types: ints(types, nTypes),
					scope: ints(scope, n),
					embd: embd !== 0,
				};
				return 0;
			},
			_yzma_get_embeddings_pool_span: (ctx, span, out, n) => {
				new Float32Array(heap.buffer, out, n).fill(span * 10);
				return n;
			},
		},
		last: () => JSON.stringify(last),
	};
})();
`

func fakeABI16(t *testing.T) js.Value {
	t.Helper()

	js.Global().Call("eval", fakeABI16Source)
	helper := js.Global().Get("__yzmaABI16")

	previous := mod
	mod = helper.Get("module")
	t.Cleanup(func() {
		mod = previous
		for _, s := range []*scratch{&tokenScratch, &posScratch, &nSeqScratch, &seqScratch, &logitScratch,
			&orderScratch, &embdInScratch, &descScratch, &groupScratch, &outScratch, &spanScratch, &spanTypeScratch} {
			s.ptr, s.size = 0, 0
		}
	})

	return helper
}

func TestProcessPoolSpan(t *testing.T) {
	helper := fakeABI16(t)

	bt, err := BatchExtInit(Context(7))
	if err != nil {
		t.Fatalf("BatchExtInit gave %v", err)
	}
	for i, tok := range []Token{4, 5, 6, 7} {
		idx, _ := BatchExtAddToken(bt, 0, tok)
		BatchExtSetPos(bt, idx, Pos(i))
	}
	for idx, span := range []int32{0, 1, 2, 2} {
		if err := BatchExtSetPoolSpan(bt, int32(idx), span); err != nil {
			t.Fatalf("BatchExtSetPoolSpan gave %v", err)
		}
	}
	if err := BatchExtSetPoolSpanType(bt, 1, PoolSpanTypeDecisionQuestionChoice); err != nil {
		t.Fatalf("BatchExtSetPoolSpanType gave %v", err)
	}
	if err := BatchExtSetPoolSpanType(bt, 2, PoolSpanTypeDecisionOption); err != nil {
		t.Fatalf("BatchExtSetPoolSpanType gave %v", err)
	}
	if err := BatchExtSetAttnScope(bt, 3, 1); err != nil {
		t.Fatalf("BatchExtSetAttnScope gave %v", err)
	}

	if err := BatchExtSetPoolSpan(bt, 0, -1); !errors.Is(err, ErrBatchExtRejected) {
		t.Errorf("a negative span gave %v, want ErrBatchExtRejected", err)
	}
	if err := BatchExtSetPoolSpan(bt, 4, 1); !errors.Is(err, ErrBatchExtRejected) {
		t.Errorf("an index past the end gave %v, want ErrBatchExtRejected", err)
	}
	for _, span := range []int32{0, 9} {
		if err := BatchExtSetPoolSpanType(bt, span, PoolSpanTypeDecisionOption); !errors.Is(err, ErrBatchExtRejected) {
			t.Errorf("the type of span %d gave %v, want ErrBatchExtRejected", span, err)
		}
	}
	if err := BatchExtSetPoolSpanType(bt, 1, PoolSpanType(5)); !errors.Is(err, ErrBatchExtRejected) {
		t.Errorf("an unknown type gave %v, want ErrBatchExtRejected", err)
	}

	if ret, err := Process(Context(7), ProcessTypeDecode, bt); err != nil || ret != 0 {
		t.Fatalf("Process gave %d, %v", ret, err)
	}
	want := `{"ctx":7,"type":1,"nPos":1,"tokens":[4,5,6,7],"span":[0,1,2,2],"types":[2,4],"scope":[0,0,0,1],"embd":false}`
	if got := helper.Call("last").String(); got != want {
		t.Errorf("the shim got\n%s\nwant\n%s", got, want)
	}

	e, err := GetEmbeddingsPoolSpan(Context(7), 2, 1)
	if err != nil || len(e) != 1 || e[0] != 20 {
		t.Errorf("GetEmbeddingsPoolSpan gave %v, %v, want [20]", e, err)
	}

	BatchExtSetDecisionOrder(bt, 1, DecisionOrderOption)
	if _, err := Process(Context(7), ProcessTypeDecode, bt); !errors.Is(err, ErrBatchExtRejected) {
		t.Errorf("a decision order with spans gave %v, want ErrBatchExtRejected", err)
	}

	BatchExtClear(bt)
	idx, _ := BatchExtAddToken(bt, 0, 4)
	BatchExtSetPos(bt, idx, 0)
	if _, err := Process(Context(7), ProcessTypeDecode, bt); err != nil {
		t.Fatalf("Process gave %v", err)
	}
	if got := helper.Call("last").String(); got != `"process"` {
		t.Errorf("a batch with no spans went to %s, want yzma_process", got)
	}
}

func TestPoolSpanOldModule(t *testing.T) {
	fakeABI15(t)

	bt, _ := BatchExtInit(Context(7))
	idx, _ := BatchExtAddToken(bt, 0, 4)
	if err := BatchExtSetPoolSpan(bt, idx, 1); !errors.Is(err, ErrNoPoolSpan) {
		t.Errorf("BatchExtSetPoolSpan gave %v, want ErrNoPoolSpan", err)
	}
	if err := BatchExtSetPoolSpanType(bt, 1, PoolSpanTypeDecisionOption); !errors.Is(err, ErrNoPoolSpan) {
		t.Errorf("BatchExtSetPoolSpanType gave %v, want ErrNoPoolSpan", err)
	}
	if _, err := GetEmbeddingsPoolSpan(Context(7), 1, 1); !errors.Is(err, ErrNoPoolSpan) {
		t.Errorf("GetEmbeddingsPoolSpan gave %v, want ErrNoPoolSpan", err)
	}
	if err := BatchExtSetAttnScope(bt, idx, 1); err != nil {
		t.Errorf("BatchExtSetAttnScope gave %v on ABI 15", err)
	}
}
