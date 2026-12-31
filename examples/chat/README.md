# chat

Uses `yzma` to create a simple chat program.

## Running

```shell
go run ./examples/chat/ -model ./models/qwen2.5-0.5b-instruct-fp16.gguf
```

## Sampling

This example uses `llama.TopKSampler` in place of `llama.SamplerSample`. It skips most of the vocabulary before the sampler chain runs, so it takes less time to pick each token.

It helps when top-k is the first sampler to change the candidates and k is from 1 to 128. With any other chain it does the same as `llama.SamplerSample`.

## Install

```shell
go install ./examples/chat
```
