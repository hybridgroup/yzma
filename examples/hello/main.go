package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/hybridgroup/yzma/pkg/download"
	"github.com/hybridgroup/yzma/pkg/llama"
)

var (
	modelFile      = "SmolLM2-135M.Q4_K_M.gguf"
	prompt         = "Are you ready to go?"
	libPath        = os.Getenv("YZMA_LIB")
	responseLength = 12
)

func main() {
	llama.Load(libPath)
	llama.LogSet(llama.LogSilent())

	llama.Init()

	model, _ := llama.ModelLoadFromFile(filepath.Join(download.DefaultModelsDir(), modelFile), llama.ModelDefaultParams())
	ctx, _ := llama.InitFromModel(model, llama.ContextDefaultParams())

	vocab := llama.ModelGetVocab(model)

	tokens := llama.Tokenize(vocab, prompt, true, false)

	batch, _ := llama.BatchExtInit(ctx)
	defer llama.BatchExtFree(batch)

	sampler := llama.SamplerChainInit(llama.SamplerChainDefaultParams())
	llama.SamplerChainAdd(sampler, llama.SamplerInitGreedy())

	var pos llama.Pos
	for range responseLength {
		llama.BatchExtClear(batch)
		for _, token := range tokens {
			idx, _ := llama.BatchExtAddToken(batch, 0, token)
			llama.BatchExtSetPos(batch, idx, pos)
			pos++
		}
		llama.BatchExtSetOutputLogits(batch, int32(len(tokens)-1), true)
		llama.Process(ctx, llama.ProcessTypeDecode, batch)

		token := llama.SamplerSample(sampler, ctx, -1)

		if llama.VocabIsEOG(vocab, token) {
			fmt.Println()
			break
		}

		buf := make([]byte, 36)
		len := llama.TokenToPiece(vocab, token, buf, 0, true)

		fmt.Print(string(buf[:len]))

		tokens = []llama.Token{token}
	}

	fmt.Println()
}
