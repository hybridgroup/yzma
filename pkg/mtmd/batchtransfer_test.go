package mtmd

import (
	"errors"
	"testing"

	"github.com/hybridgroup/yzma/pkg/llama"
)

func TestBatchTransferMissingSymbols(t *testing.T) {
	saved := hasBatchTransfer
	hasBatchTransfer = false
	defer func() { hasBatchTransfer = saved }()

	if err := BatchClear(1); !errors.Is(err, ErrNoBatchTransfer) {
		t.Fatalf("BatchClear = %v, want ErrNoBatchTransfer", err)
	}
	if _, err := BatchTransferOutput(1, 1, 1, 0, 0, 0, 1); !errors.Is(err, ErrNoBatchTransfer) {
		t.Fatalf("BatchTransferOutput = %v, want ErrNoBatchTransfer", err)
	}
	if got := HelperDecodeBatchChunk(1, 1, 1, 1, 0, 0, 1, nil, nil); got != -1 {
		t.Fatalf("HelperDecodeBatchChunk = %d, want -1", got)
	}
}

// encodedImageBatch encodes the image chunk of the test prompt in a new batch.
func encodedImageBatch(t *testing.T) (llama.Model, Context, llama.Context, InputChunk, Batch) {
	t.Helper()
	model, ctx, lctx, chunks := testImageChunks(t)
	if !HasBatchTransfer() {
		t.Skip("library has no batch transfer API")
	}
	chunk := imageChunk(t, chunks)

	batch, err := BatchInit(ctx)
	if err != nil {
		t.Fatalf("BatchInit failed: %v", err)
	}
	t.Cleanup(func() { BatchFree(batch) })

	if result := BatchAddChunk(batch, chunk); result != BatchAddSuccess {
		t.Fatalf("BatchAddChunk returned %d", result)
	}
	if err := BatchEncode(batch); err != nil {
		t.Fatalf("BatchEncode failed: %v", err)
	}
	return model, ctx, lctx, chunk, batch
}

func newBatchExt(t *testing.T, lctx llama.Context) llama.BatchExt {
	t.Helper()
	dst, err := llama.BatchExtInit(lctx)
	if err != nil {
		t.Fatalf("BatchExtInit failed: %v", err)
	}
	t.Cleanup(func() { llama.BatchExtFree(dst) })
	return dst
}

func TestBatchTransferOutputSplit(t *testing.T) {
	_, _, lctx, chunk, batch := encodedImageBatch(t)
	dst := newBatchExt(t, lctx)

	n := int32(InputChunkGetNTokens(chunk))
	if n < 2 {
		t.Skipf("image chunk has %d rows, need 2", n)
	}
	half := n / 2

	first, err := BatchTransferOutput(batch, chunk, dst, 0, 10, 0, half)
	if err != nil {
		t.Fatalf("first BatchTransferOutput failed: %v", err)
	}
	if first != 0 {
		t.Fatalf("first index is %d, want 0", first)
	}

	second, err := BatchTransferOutput(batch, chunk, dst, 0, 10, half, n-half)
	if err != nil {
		t.Fatalf("second BatchTransferOutput failed: %v", err)
	}
	if second != half {
		t.Fatalf("second index is %d, want %d", second, half)
	}

	if result, err := llama.Process(lctx, llama.ProcessTypeDecode, dst); err != nil || result != 0 {
		t.Fatalf("decoding the transferred rows returned %d, %v", result, err)
	}
}

func TestBatchTransferOutputInvalidRanges(t *testing.T) {
	_, _, lctx, chunk, batch := encodedImageBatch(t)
	dst := newBatchExt(t, lctx)
	n := int32(InputChunkGetNTokens(chunk))

	tests := []struct {
		name            string
		offset, nTokens int32
	}{
		{"negative offset", -1, 1},
		{"no rows", 0, 0},
		{"past the end", n - 1, 2},
		{"offset at the end", n, 1},
	}
	for _, tt := range tests {
		if _, err := BatchTransferOutput(batch, chunk, dst, 0, 0, tt.offset, tt.nTokens); err == nil {
			t.Errorf("%s: BatchTransferOutput returned no error", tt.name)
		}
	}

	// A failed transfer leaves dst empty, so the next row goes to index 0.
	first, err := BatchTransferOutput(batch, chunk, dst, 0, 0, 0, 1)
	if err != nil {
		t.Fatalf("BatchTransferOutput failed: %v", err)
	}
	if first != 0 {
		t.Fatalf("first index is %d after failed transfers, want 0", first)
	}

	if _, err := BatchTransferOutput(0, chunk, dst, 0, 0, 0, 1); err == nil {
		t.Error("BatchTransferOutput with zero batch returned no error")
	}
	if _, err := BatchTransferOutput(batch, chunk, 0, 0, 0, 0, 1); err == nil {
		t.Error("BatchTransferOutput with zero destination returned no error")
	}
}

func TestBatchClearAndReuse(t *testing.T) {
	model, _, lctx, chunk, batch := encodedImageBatch(t)
	dst := newBatchExt(t, lctx)

	if err := BatchClear(batch); err != nil {
		t.Fatalf("BatchClear failed: %v", err)
	}
	if _, err := BatchTransferOutput(batch, chunk, dst, 0, 0, 0, 1); err == nil {
		t.Fatal("BatchTransferOutput after BatchClear returned no error")
	}

	if result := BatchAddChunk(batch, chunk); result != BatchAddSuccess {
		t.Fatalf("BatchAddChunk after BatchClear returned %d", result)
	}
	if err := BatchEncode(batch); err != nil {
		t.Fatalf("BatchEncode after BatchClear failed: %v", err)
	}
	size := llama.ModelNEmbdInp(model) * int32(InputChunkGetNTokens(chunk))
	if _, err := BatchGetOutputEmbd(batch, chunk, size); err != nil {
		t.Fatalf("BatchGetOutputEmbd after reuse failed: %v", err)
	}
	if _, err := BatchTransferOutput(batch, chunk, dst, 0, 0, 0, 1); err != nil {
		t.Fatalf("BatchTransferOutput after reuse failed: %v", err)
	}

	if err := BatchClear(0); err == nil {
		t.Error("BatchClear with zero batch returned no error")
	}
}

func TestHelperDecodeBatchChunk(t *testing.T) {
	_, ctx, lctx, chunk, batch := encodedImageBatch(t)
	n := int32(InputChunkGetNTokens(chunk))

	const nBatch = 16
	var next int32
	callback := func(offset, nTokens int32) int32 {
		if offset != next || nTokens <= 0 || nTokens > nBatch {
			t.Errorf("callback got offset %d and %d rows, want offset %d and 1 to %d rows", offset, nTokens, next, nBatch)
		}
		next = offset + nTokens
		return 0
	}

	var newNPast llama.Pos
	if result := HelperDecodeBatchChunk(ctx, lctx, chunk, batch, 5, 0, nBatch, &newNPast, callback); result != 0 {
		t.Fatalf("HelperDecodeBatchChunk returned %d", result)
	}
	if next != n {
		t.Fatalf("callback covered %d rows, want %d", next, n)
	}
	if want := 5 + InputChunkGetNPos(chunk); newNPast != want {
		t.Fatalf("n_past is %d, want %d", newNPast, want)
	}

	// A nonzero callback result stops the decode.
	calls := 0
	stop := func(int32, int32) int32 {
		calls++
		return 7
	}
	clearMemory(t, lctx)
	if result := HelperDecodeBatchChunk(ctx, lctx, chunk, batch, 0, 0, nBatch, nil, stop); result != 7 {
		t.Fatalf("HelperDecodeBatchChunk with a stopping callback returned %d, want 7", result)
	}
	if calls != 1 {
		t.Fatalf("stopping callback ran %d times, want 1", calls)
	}

	clearMemory(t, lctx)
	if result := HelperDecodeBatchChunk(ctx, lctx, chunk, batch, 0, 0, nBatch, nil, nil); result != 0 {
		t.Fatalf("HelperDecodeBatchChunk with no callback returned %d", result)
	}
}

func clearMemory(t *testing.T, lctx llama.Context) {
	t.Helper()
	mem, err := llama.GetMemory(lctx)
	if err != nil {
		t.Fatalf("GetMemory failed: %v", err)
	}
	if err := llama.MemoryClear(mem, true); err != nil {
		t.Fatalf("MemoryClear failed: %v", err)
	}
}
