package main

import (
	"fmt"
	"path"

	"github.com/hybridgroup/yzma/pkg/llama"
	"github.com/hybridgroup/yzma/pkg/mtmd"
)

func describe(tmpFile string) error {
	llama.Init()
	defer llama.Close()

	mtmdCtxParams := mtmd.ContextParamsDefault()

	switch {
	case *verbose:
		fmt.Println("Using model", path.Join(*modelsDir, *modelFile))
	default:
		llama.LogSet(llama.LogSilent())
		mtmd.LogSet(llama.LogSilent())
	}

	model, err := llama.ModelLoadFromFile(path.Join(*modelsDir, *modelFile), llama.ModelDefaultParams())
	if err != nil {
		return fmt.Errorf("unable to load model from file %s: %v", *modelFile, err)
	}
	if model == 0 {
		return fmt.Errorf("unable to load model from file %s", *modelFile)
	}

	defer llama.ModelFree(model)

	ctxParams := llama.ContextDefaultParams()
	ctxParams.NCtx = 4096
	ctxParams.NBatch = 2048

	lctx, err := llama.InitFromModel(model, ctxParams)
	if err != nil {
		return fmt.Errorf("unable to initialize context from model: %v", err)
	}
	defer llama.Free(lctx)

	vocab := llama.ModelGetVocab(model)
	sampler := llama.NewSampler(model, llama.DefaultSamplers, llama.DefaultSamplerParams())

	mtmdCtx, err := mtmd.InitFromFile(path.Join(*modelsDir, *projFile), model, mtmdCtxParams)
	if err != nil {
		return fmt.Errorf("unable to initialize context from file: %v", err)
	}
	defer mtmd.Free(mtmdCtx)

	template = llama.ModelChatTemplate(model, "")
	messages = []llama.ChatMessage{llama.NewChatMessage("user", mtmd.DefaultMarker()+*prompt)}
	output := mtmd.InputChunksInit()
	input := mtmd.NewInputText(chatTemplate(true), true, true)

	bitmap := mtmd.BitmapInitFromFile(mtmdCtx, tmpFile, false, mtmd.InitOptDefault())
	defer mtmd.BitmapFree(bitmap.Bitmap)

	mtmd.Tokenize(mtmdCtx, output, input, []mtmd.Bitmap{bitmap.Bitmap})

	var n llama.Pos
	mtmd.HelperEvalChunks(mtmdCtx, lctx, output, 0, 0, int32(ctxParams.NBatch), true, &n)

	batch, err := llama.BatchExtInit(lctx)
	if err != nil {
		return err
	}
	defer llama.BatchExtFree(batch)

	fmt.Println()

	for i := 0; i < llama.MaxToken; i++ {
		token := llama.SamplerSample(sampler, lctx, -1)

		if llama.VocabIsEOG(vocab, token) {
			fmt.Println()
			break
		}

		buf := make([]byte, 128)
		l := llama.TokenToPiece(vocab, token, buf, 0, true)

		fmt.Print(string(buf[:l]))

		llama.BatchExtClear(batch)
		idx, _ := llama.BatchExtAddToken(batch, 0, token)
		llama.BatchExtSetPos(batch, idx, n)
		llama.BatchExtSetOutputLogits(batch, idx, true)

		llama.Process(lctx, llama.ProcessTypeDecode, batch)
		n++
	}

	return nil
}

func chatTemplate(add bool) string {
	buf := make([]byte, 1024)
	len := llama.ChatApplyTemplate(template, messages, add, buf)
	result := string(buf[:len])
	return result
}
