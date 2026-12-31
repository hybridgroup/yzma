package mtmd

import (
	"os"
	"testing"

	"github.com/hybridgroup/yzma/pkg/llama"
)

func TestHelperGetMediaMeta(t *testing.T) {
	testSetup(t)
	defer testCleanup(t)

	if _, err := HelperGetMediaMeta(nil, InitOptDefault()); err == nil {
		t.Fatal("HelperGetMediaMeta with no data did not fail")
	}
	if _, err := HelperGetMediaMeta([]byte("not media"), InitOptDefault()); err == nil {
		t.Fatal("HelperGetMediaMeta with unknown data did not fail")
	}

	buf, err := os.ReadFile("../../images/domestic_llama.jpg")
	if err != nil {
		t.Fatal("could not open file")
	}
	_, x, y, err := openImageFile("../../images/domestic_llama.jpg")
	if err != nil {
		t.Fatal("could not open file")
	}

	meta, err := HelperGetMediaMeta(buf, InitOptDefault())
	if err != nil {
		t.Fatalf("HelperGetMediaMeta failed: %v", err)
	}
	if meta.Type != HelperMediaTypeImage || meta.Width != x || meta.Height != y {
		t.Fatalf("HelperGetMediaMeta returned %+v, expected an image of %dx%d", meta, x, y)
	}
}

func TestGetVideoConfig(t *testing.T) {
	modelFile := testModelFileName(t)
	mmprojFile := testMMProjFileName(t)

	testSetup(t)
	defer testCleanup(t)

	if config := GetVideoConfig(0, 640, 480, 100, 30); config != (VideoConfig{}) {
		t.Fatalf("GetVideoConfig returned %+v for a zero context", config)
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

	config := GetVideoConfig(ctx, 640, 480, -1, -1)
	if config.Tmpl < VideoTemplateDefault || config.Tmpl > VideoTemplateMuseGlimmer || config.FPS < 0 || config.NFrames < 0 {
		t.Fatalf("GetVideoConfig returned %+v", config)
	}
	t.Logf("GetVideoConfig returned %+v", config)
}
