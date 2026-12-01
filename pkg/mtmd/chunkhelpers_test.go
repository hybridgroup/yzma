package mtmd

import (
	"testing"

	"github.com/hybridgroup/yzma/pkg/llama"
)

func TestChunkHelpersZeroHandles(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	if InputChunkGetPlaceholder(0) != 0 {
		t.Fatal("InputChunkGetPlaceholder returned a chunk for a zero chunk")
	}
	if _, err := InputChunkSave(0); err == nil {
		t.Fatal("InputChunkSave with zero chunk did not fail")
	}
	if _, err := InputChunkLoad(nil); err == nil {
		t.Fatal("InputChunkLoad with no data did not fail")
	}
	if chunk, err := InputChunkLoad([]byte("not a chunk")); err == nil {
		InputChunkFree(chunk)
		t.Fatal("InputChunkLoad with bad data did not fail")
	}
	if HelperGetNTokens(0) != 0 || HelperGetNPos(0) != 0 {
		t.Fatal("HelperGetNTokens or HelperGetNPos returned a count for zero chunks")
	}
	if HelperImageGetDecoderPos(0, 0) != nil {
		t.Fatal("HelperImageGetDecoderPos returned positions for zero image tokens")
	}
	if HelperEvalChunkSingle(0, 0, 0, 0, 0, 1, true, nil) == 0 {
		t.Fatal("HelperEvalChunkSingle with zero handles did not fail")
	}
	if HelperDecodeImageChunk(0, 0, 0, nil, 0, 0, 1, nil) == 0 {
		t.Fatal("HelperDecodeImageChunk with zero handles did not fail")
	}
}

func testImageChunks(t *testing.T) (llama.Model, Context, llama.Context, InputChunks) {
	t.Helper()
	modelFile := testModelFileName(t)
	mmprojFile := testMMProjFileName(t)

	testSetup(t)
	t.Cleanup(func() { testCleanup(t) })

	model, err := llama.ModelLoadFromFile(modelFile, llama.ModelDefaultParams())
	if err != nil {
		t.Fatalf("ModelLoadFromFile failed: %v", err)
	}
	t.Cleanup(func() { llama.ModelFree(model) })

	ctx, err := InitFromFile(mmprojFile, model, ContextParamsDefault())
	if err != nil {
		t.Fatalf("InitFromFile failed: %v", err)
	}
	t.Cleanup(func() { Free(ctx) })

	lctx, err := llama.InitFromModel(model, llama.ContextDefaultParams())
	if err != nil {
		t.Fatalf("InitFromModel failed: %v", err)
	}
	t.Cleanup(func() { llama.Free(lctx) })

	chunks := InputChunksInit()
	t.Cleanup(func() { InputChunksFree(chunks) })
	testSetupChunks(t, ctx, chunks)

	return model, ctx, lctx, chunks
}

func imageChunk(t *testing.T, chunks InputChunks) InputChunk {
	t.Helper()
	for i := range InputChunksSize(chunks) {
		chunk := InputChunksGet(chunks, i)
		if InputChunkGetType(chunk) == InputChunkTypeImage {
			return chunk
		}
	}
	t.Fatal("no image chunk")
	return 0
}

func TestHelperGetNTokensAndNPos(t *testing.T) {
	_, _, _, chunks := testImageChunks(t)

	var nTokens uint64
	var nPos llama.Pos
	for i := range InputChunksSize(chunks) {
		chunk := InputChunksGet(chunks, i)
		nTokens += InputChunkGetNTokens(chunk)
		nPos += InputChunkGetNPos(chunk)
	}
	if got := HelperGetNTokens(chunks); got != nTokens {
		t.Fatalf("HelperGetNTokens returned %d, expected %d", got, nTokens)
	}
	if got := HelperGetNPos(chunks); got != nPos {
		t.Fatalf("HelperGetNPos returned %d, expected %d", got, nPos)
	}
}

func TestInputChunkPlaceholderSaveLoad(t *testing.T) {
	_, _, _, chunks := testImageChunks(t)
	chunk := imageChunk(t, chunks)

	placeholder := InputChunkGetPlaceholder(chunk)
	if placeholder == 0 {
		t.Fatal("InputChunkGetPlaceholder failed")
	}
	defer InputChunkFree(placeholder)
	if InputChunkGetNTokens(placeholder) != InputChunkGetNTokens(chunk) {
		t.Fatal("placeholder has a different token count")
	}

	data, err := InputChunkSave(chunk)
	if err != nil || len(data) == 0 {
		t.Fatalf("InputChunkSave returned %d bytes, %v", len(data), err)
	}
	loaded, err := InputChunkLoad(data)
	if err != nil {
		t.Fatalf("InputChunkLoad failed: %v", err)
	}
	defer InputChunkFree(loaded)

	if InputChunkGetType(loaded) != InputChunkTypeImage ||
		InputChunkGetNTokens(loaded) != InputChunkGetNTokens(chunk) ||
		InputChunkGetNPos(loaded) != InputChunkGetNPos(chunk) ||
		InputChunkGetId(loaded) != InputChunkGetId(chunk) {
		t.Fatal("loaded chunk does not match the saved one")
	}
}

func TestHelperImageGetDecoderPos(t *testing.T) {
	_, _, _, chunks := testImageChunks(t)
	image := InputChunkGetTokensImage(imageChunk(t, chunks))

	const pos0 = 7
	all := HelperImageGetDecoderPos(image, pos0)
	if uint64(len(all)) != ImageTokensGetNTokens(image) {
		t.Fatalf("HelperImageGetDecoderPos returned %d positions, expected %d", len(all), ImageTokensGetNTokens(image))
	}
	for i, pos := range all {
		if want := ImageTokensGetDecoderPos(image, pos0, uint64(i)); pos != want {
			t.Fatalf("position %d is %+v, expected %+v", i, pos, want)
		}
	}
}

func TestHelperEvalChunkSingle(t *testing.T) {
	_, ctx, lctx, chunks := testImageChunks(t)

	var nPast llama.Pos
	for i := range InputChunksSize(chunks) {
		chunk := InputChunksGet(chunks, i)
		var newNPast llama.Pos
		if result := HelperEvalChunkSingle(ctx, lctx, chunk, nPast, 0, 512, true, &newNPast); result != 0 {
			t.Fatalf("HelperEvalChunkSingle on chunk %d failed with %d", i, result)
		}
		nPast = newNPast
	}
	if want := HelperGetNPos(chunks); nPast != want {
		t.Fatalf("n_past is %d after all chunks, expected %d", nPast, want)
	}
}

func TestHelperDecodeImageChunk(t *testing.T) {
	model, ctx, lctx, chunks := testImageChunks(t)
	chunk := imageChunk(t, chunks)

	if err := EncodeChunk(ctx, chunk); err != nil {
		t.Fatalf("EncodeChunk failed: %v", err)
	}
	n := int32(InputChunkGetNTokens(chunk)) * llama.ModelNEmbdInp(model)
	embd, err := GetOutputEmbd(ctx, n)
	if err != nil {
		t.Fatalf("GetOutputEmbd failed: %v", err)
	}

	var newNPast llama.Pos
	if result := HelperDecodeImageChunk(ctx, lctx, chunk, embd, 0, 0, 512, &newNPast); result != 0 {
		t.Fatalf("HelperDecodeImageChunk failed with %d", result)
	}
	if newNPast != InputChunkGetNPos(chunk) {
		t.Fatalf("n_past is %d, expected %d", newNPast, InputChunkGetNPos(chunk))
	}

	text := InputChunksGet(chunks, 0)
	if result := HelperDecodeImageChunk(ctx, lctx, text, embd, 0, 0, 512, &newNPast); result != -1 {
		t.Fatalf("HelperDecodeImageChunk on a text chunk returned %d", result)
	}
}
