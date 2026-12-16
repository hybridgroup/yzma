# Roadmap

`yzma` currently has support for over 96% of `llama.cpp` functionality.

This is a list of all functions exposed by `llama.cpp` and the current state of
the associated `yzma` wrapper. The WebAssembly column shows the state of the same
function in a browser, as explained in the [WebAssembly support](#webassembly-support)
section at the end.

## Completed wrappers

### Backend Functions

| Function | `yzma` | WebAssembly |
| --- | :-: | :-: |
| `llama_backend_free` | yes | yes |
| `llama_backend_init` | yes | yes |
| `llama_flash_attn_type_name` | yes | yes |
| `llama_ftype_name` | yes | yes |
| `llama_load_mode_from_str` | yes | no |
| `llama_load_mode_name` | yes | no |
| `llama_max_devices` | yes | yes |
| `llama_max_parallel_sequences` | yes | yes |
| `llama_max_tensor_buft_overrides` | yes | no |
| `llama_numa_init` | yes | no |
| `llama_print_system_info` | yes | yes |
| `llama_supports_gpu_offload` | yes | yes |
| `llama_supports_mlock` | yes | yes |
| `llama_supports_mmap` | yes | yes |
| `llama_supports_rpc` | yes | yes |
| `llama_time_us` | yes | yes |
| `llama_version` | yes | yes |

### Model Functions

| Function | `yzma` | WebAssembly |
| --- | :-: | :-: |
| `llama_init_from_model` | yes | yes |
| `llama_model_chat_template` | yes | yes |
| `llama_model_cls_label` | yes | yes |
| `llama_model_decoder_start_token` | yes | yes |
| `llama_model_default_params` | yes | partial |
| `llama_model_desc` | yes | yes |
| `llama_model_dflash_selector_top_k` | yes | yes |
| `llama_model_dflash_variant` | yes | yes |
| `llama_model_free` | yes | yes |
| `llama_model_ftype` | yes | yes |
| `llama_model_has_decoder` | yes | yes |
| `llama_model_has_encoder` | yes | yes |
| `llama_model_is_diffusion` | yes | yes |
| `llama_model_is_hybrid` | yes | yes |
| `llama_model_is_recurrent` | yes | yes |
| `llama_model_load_from_file` | yes | yes |
| `llama_model_load_from_splits` | yes | no |
| `llama_model_meta_arr_n` | yes | yes |
| `llama_model_meta_arr_str` | yes | yes |
| `llama_model_meta_count` | yes | yes |
| `llama_model_meta_key_by_index` | yes | yes |
| `llama_model_meta_key_str` | yes | yes |
| `llama_model_meta_val_str_by_index` | yes | yes |
| `llama_model_meta_val_str` | yes | yes |
| `llama_model_n_cls_out` | yes | yes |
| `llama_model_n_ctx_train` | yes | yes |
| `llama_model_n_embd_inp` | yes | yes |
| `llama_model_n_embd_out` | yes | yes |
| `llama_model_n_embd` | yes | yes |
| `llama_model_n_head_kv` | yes | yes |
| `llama_model_n_head` | yes | yes |
| `llama_model_n_layer_nextn` | yes | yes |
| `llama_model_n_layer_swa` | yes | yes |
| `llama_model_n_layer` | yes | yes |
| `llama_model_n_params` | yes | yes |
| `llama_model_n_swa` | yes | yes |
| `llama_model_quantize_default_params` | yes | no |
| `llama_model_quantize` | yes | no |
| `llama_model_rope_freq_scale_train` | yes | yes |
| `llama_model_rope_type` | yes | yes |
| `llama_model_save_to_file` | yes | no |
| `llama_model_size` | yes | yes |
| `llama_model_target_layer_ids_n` | yes | yes |
| `llama_model_target_layer_ids` | yes | yes |
| `llama_split_path` | yes | no |
| `llama_split_prefix` | yes | no |

### Vocab Functions

| Function | `yzma` | WebAssembly |
| --- | :-: | :-: |
| `llama_detokenize` | yes | yes |
| `llama_model_get_vocab` | yes | yes |
| `llama_token_to_piece` | yes | yes |
| `llama_tokenize` | yes | yes |
| `llama_vocab_bos` | yes | yes |
| `llama_vocab_eos` | yes | yes |
| `llama_vocab_eot` | yes | yes |
| `llama_vocab_fim_mid` | yes | yes |
| `llama_vocab_fim_pad` | yes | yes |
| `llama_vocab_fim_pre` | yes | yes |
| `llama_vocab_fim_rep` | yes | yes |
| `llama_vocab_fim_sep` | yes | yes |
| `llama_vocab_fim_suf` | yes | yes |
| `llama_vocab_get_add_bos` | yes | yes |
| `llama_vocab_get_add_eos` | yes | yes |
| `llama_vocab_get_add_sep` | yes | yes |
| `llama_vocab_get_attr` | yes | yes |
| `llama_vocab_get_score` | yes | yes |
| `llama_vocab_get_suppress_tokens` | yes | yes |
| `llama_vocab_get_text` | yes | yes |
| `llama_vocab_is_control` | yes | yes |
| `llama_vocab_is_eog` | yes | yes |
| `llama_vocab_mask` | yes | yes |
| `llama_vocab_n_tokens` | yes | yes |
| `llama_vocab_nl` | yes | yes |
| `llama_vocab_pad` | yes | yes |
| `llama_vocab_sep` | yes | yes |
| `llama_vocab_type` | yes | yes |

### Context Functions

| Function | `yzma` | WebAssembly |
| --- | :-: | :-: |
| `llama_attach_threadpool` | yes | no |
| `llama_context_default_params` | yes | partial |
| `llama_decode` | yes | yes |
| `llama_detach_threadpool` | yes | no |
| `llama_encode` | yes | yes |
| `llama_free` | yes | yes |
| `llama_get_causal_attn` | yes | yes |
| `llama_get_ctx_other` | yes | no |
| `llama_get_embeddings_ith` | yes | yes |
| `llama_get_embeddings_layer_inp` | yes | no |
| `llama_get_embeddings_pool_span` | yes | yes |
| `llama_get_embeddings_seq` | yes | yes |
| `llama_get_embeddings` | yes | yes |
| `llama_get_logits_ith` | yes | yes |
| `llama_get_logits` | yes | yes |
| `llama_get_memory` | yes | no |
| `llama_get_model` | yes | yes |
| `llama_n_batch` | yes | yes |
| `llama_n_ctx_seq` | yes | yes |
| `llama_n_ctx` | yes | yes |
| `llama_n_rs_seq` | yes | yes |
| `llama_n_seq_max` | yes | yes |
| `llama_n_spans_max` | yes | yes |
| `llama_n_threads_batch` | yes | yes |
| `llama_n_threads` | yes | yes |
| `llama_n_ubatch` | yes | yes |
| `llama_pooling_type` | yes | yes |
| `llama_set_abort_callback` | yes | partial |
| `llama_set_adapter_cvec` | yes | no |
| `llama_set_causal_attn` | yes | yes |
| `llama_set_embeddings` | yes | yes |
| `llama_set_embeddings_layer_inp_dev` | yes | no |
| `llama_set_embeddings_layer_inp` | yes | no |
| `llama_set_n_threads` | yes | yes |
| `llama_synchronize` | yes | yes |
| `llama_supports_embd_row` | yes | no |

### Backend Sampling Functions (Experimental)

| Function | `yzma` | WebAssembly |
| --- | :-: | :-: |
| `llama_get_sampled_candidates_count_ith` | yes | yes |
| `llama_get_sampled_candidates_ith` | yes | yes |
| `llama_get_sampled_logits_count_ith` | yes | yes |
| `llama_get_sampled_logits_ith` | yes | yes |
| `llama_get_sampled_probs_count_ith` | yes | yes |
| `llama_get_sampled_probs_ith` | yes | yes |
| `llama_get_sampled_token_ith` | yes | yes |

### Speculative Decoding Functions (Experimental)

These moved from the `src/llama-ext.h` staging header of `llama.cpp` into
`llama.h`. They live in the [`exp/speculative`](./exp/speculative) package.

| Function | `yzma` | WebAssembly |
| --- | :-: | :-: |
| `llama_batch_ext_set_embd_state_row` | yes | no |
| `llama_get_embeddings_nextn` | yes | no |
| `llama_get_embeddings_nextn_ith` | yes | no |
| `llama_get_embeddings_nextn_rows` | yes | no |
| `llama_set_ctx_state_src` | yes | no |
| `llama_set_embeddings_nextn` | yes | no |
| `llama_set_embeddings_nextn_dev` | yes | no |
| `llama_set_embeddings_nextn_rows` | yes | no |
| `llama_set_nextn_layer_offset` | yes | no |

### Memory Functions

| Function | `yzma` | WebAssembly |
| --- | :-: | :-: |
| `llama_memory_can_shift` | yes | yes |
| `llama_memory_clear` | yes | yes |
| `llama_memory_seq_add` | yes | yes |
| `llama_memory_seq_cp` | yes | yes |
| `llama_memory_seq_div` | yes | yes |
| `llama_memory_seq_keep` | yes | yes |
| `llama_memory_seq_pos_max` | yes | yes |
| `llama_memory_seq_pos_min` | yes | yes |
| `llama_memory_seq_rm` | yes | yes |

### Batch Functions

| Function | `yzma` | WebAssembly |
| --- | :-: | :-: |
| `llama_batch_ext_add` | yes | yes |
| `llama_batch_ext_add_embd` | yes | yes |
| `llama_batch_ext_add_embd_row` | yes | no |
| `llama_batch_ext_add_seq` | yes | yes |
| `llama_batch_ext_add_token` | yes | yes |
| `llama_batch_ext_clear` | yes | yes |
| `llama_batch_ext_free` | yes | yes |
| `llama_batch_ext_init` | yes | yes |
| `llama_batch_ext_set_attn_scope` | yes | yes |
| `llama_batch_ext_set_embd_state` | yes | yes |
| `llama_batch_ext_set_embd_token` | yes | yes |
| `llama_batch_ext_set_output_embd` | yes | yes |
| `llama_batch_ext_set_output_logits` | yes | yes |
| `llama_batch_ext_set_pool_span` | yes | yes |
| `llama_batch_ext_set_pool_span_type` | yes | yes |
| `llama_batch_ext_set_pos` | yes | yes |
| `llama_batch_free` | yes | yes |
| `llama_batch_get_one` | yes | yes |
| `llama_batch_init` | yes | partial |
| `llama_process` | yes | yes |

### Sampling Functions

| Function | `yzma` | WebAssembly |
| --- | :-: | :-: |
| `llama_sampler_accept` | yes | yes |
| `llama_sampler_apply` | yes | yes |
| `llama_sampler_chain_add` | yes | yes |
| `llama_sampler_chain_default_params` | yes | yes |
| `llama_sampler_chain_get` | yes | yes |
| `llama_sampler_chain_init` | yes | yes |
| `llama_sampler_chain_n` | yes | yes |
| `llama_sampler_chain_remove` | yes | yes |
| `llama_sampler_clone` | yes | yes |
| `llama_sampler_free` | yes | yes |
| `llama_sampler_get_seed` | yes | yes |
| `llama_sampler_init_adaptive_p` | yes | yes |
| `llama_sampler_init_dist` | yes | yes |
| `llama_sampler_init_dry` | yes | yes |
| `llama_sampler_init_grammar_lazy_patterns` | yes | yes |
| `llama_sampler_init_grammar` | yes | yes |
| `llama_sampler_init_greedy` | yes | yes |
| `llama_sampler_init_infill` | yes | yes |
| `llama_sampler_init_logit_bias` | yes | partial |
| `llama_sampler_init_min_p` | yes | yes |
| `llama_sampler_init_mirostat_v2` | yes | yes |
| `llama_sampler_init_mirostat` | yes | yes |
| `llama_sampler_init_penalties` | yes | yes |
| `llama_sampler_init_temp` | yes | yes |
| `llama_sampler_init_temp_ext` | yes | yes |
| `llama_sampler_init_top_k` | yes | yes |
| `llama_sampler_init_top_n_sigma` | yes | yes |
| `llama_sampler_init_top_p` | yes | yes |
| `llama_sampler_init_typical` | yes | yes |
| `llama_sampler_init_xtc` | yes | yes |
| `llama_sampler_name` | yes | yes |
| `llama_sampler_reset` | yes | yes |
| `llama_sampler_sample` | yes | yes |
| `llama_set_sampler` | yes | yes |

### Logging Functions

| Function | `yzma` | WebAssembly |
| --- | :-: | :-: |
| `llama_log_get` | yes | no |
| `llama_log_set` | yes | partial |

### Performance Functions

| Function | `yzma` | WebAssembly |
| --- | :-: | :-: |
| `llama_perf_context` | yes | yes |
| `llama_perf_context_print` | yes | no |
| `llama_perf_context_reset` | yes | yes |
| `llama_perf_sampler` | yes | yes |
| `llama_perf_sampler_print` | yes | no |
| `llama_perf_sampler_reset` | yes | yes |

### Chat Functions

| Function | `yzma` | WebAssembly |
| --- | :-: | :-: |
| `llama_chat_apply_template` | yes | yes |
| `llama_chat_builtin_templates` | yes | yes |

### State Functions

| Function | `yzma` | WebAssembly |
| --- | :-: | :-: |
| `llama_state_get_data` | yes | yes |
| `llama_state_get_size` | yes | yes |
| `llama_state_load_file` | yes | no |
| `llama_state_save_file` | yes | no |
| `llama_state_seq_compat_id` | yes | no |
| `llama_state_seq_get_data_ext` | yes | yes |
| `llama_state_seq_get_data` | yes | yes |
| `llama_state_seq_get_size_ext` | yes | yes |
| `llama_state_seq_get_size` | yes | yes |
| `llama_state_seq_load_file` | yes | no |
| `llama_state_seq_save_file` | yes | no |
| `llama_state_seq_set_data_ext` | yes | yes |
| `llama_state_seq_set_data` | yes | yes |
| `llama_state_set_data` | yes | yes |

### LoRA Functions

| Function | `yzma` | WebAssembly |
| --- | :-: | :-: |
| `llama_adapter_get_alora_invocation_tokens` | yes | no |
| `llama_adapter_get_alora_n_invocation_tokens` | yes | no |
| `llama_adapter_lora_free` | yes | no |
| `llama_adapter_lora_init` | yes | no |
| `llama_adapter_meta_count` | yes | no |
| `llama_adapter_meta_key_by_index` | yes | no |
| `llama_adapter_meta_val_str_by_index` | yes | no |
| `llama_adapter_meta_val_str` | yes | no |
| `llama_set_adapters_lora` | yes | no |

### `mtmd` Functions

Note that these functions are considered by `llama.cpp` to be experimental, and are subject to change.

| Function | `yzma` | WebAssembly |
| --- | :-: | :-: |
| `mtmd_audio_stream_is_seq_start` | yes | no |
| `mtmd_batch_add_chunk` | yes | yes |
| `mtmd_batch_encode` | yes | yes |
| `mtmd_batch_free` | yes | yes |
| `mtmd_batch_get_output_embd` | yes | yes |
| `mtmd_batch_init` | yes | yes |
| `mtmd_bitmap_free` | yes | yes |
| `mtmd_bitmap_get_data` | yes | yes |
| `mtmd_bitmap_get_id` | yes | yes |
| `mtmd_bitmap_get_n_bytes` | yes | yes |
| `mtmd_bitmap_get_nx` | yes | yes |
| `mtmd_bitmap_get_ny` | yes | yes |
| `mtmd_bitmap_init_from_audio` | yes | yes |
| `mtmd_bitmap_init` | yes | yes |
| `mtmd_bitmap_is_audio` | yes | yes |
| `mtmd_bitmap_is_voice` | yes | no |
| `mtmd_bitmap_set_id` | yes | yes |
| `mtmd_bitmap_set_is_video` | yes | no |
| `mtmd_bitmap_set_mergeable` | yes | yes |
| `mtmd_bitmap_set_transcript` | yes | no |
| `mtmd_context_params_default` | yes | yes |
| `mtmd_decode_use_mrope` | yes | yes |
| `mtmd_decode_use_non_causal` | yes | yes |
| `mtmd_default_marker` | yes | yes |
| `mtmd_encode_chunk` | yes | yes |
| `mtmd_encode` | yes | yes |
| `mtmd_free` | yes | yes |
| `mtmd_gen_audio_g2p` | yes | no |
| `mtmd_gen_audio_get_info` | yes | no |
| `mtmd_gen_audio_get_voice` | yes | no |
| `mtmd_gen_audio_process` | yes | no |
| `mtmd_gen_audio_read_tensor` | yes | no |
| `mtmd_gen_audio_voice_name` | yes | no |
| `mtmd_gen_inp_default` | yes | no |
| `mtmd_gen_state_free` | yes | no |
| `mtmd_gen_state_get_ref_codes` | yes | no |
| `mtmd_gen_state_init` | yes | no |
| `mtmd_gen_state_params_default` | yes | no |
| `mtmd_gen_state_reset` | yes | no |
| `mtmd_gen_state_set_ref` | yes | no |
| `mtmd_get_audio_sample_rate` | yes | yes |
| `mtmd_get_marker` | yes | yes |
| `mtmd_get_output_embd` | yes | yes |
| `mtmd_get_video_config` | yes | no |
| `mtmd_helper_audio_stream_get_logit_bias` | yes | no |
| `mtmd_helper_bitmap_init_from_buf` | yes | partial |
| `mtmd_helper_bitmap_init_from_file` | yes | no |
| `mtmd_helper_decode_image_chunk` | yes | no |
| `mtmd_helper_eval_chunk_single` | yes | no |
| `mtmd_helper_eval_chunks` | yes | yes |
| `mtmd_helper_gen_audio_flush` | yes | no |
| `mtmd_helper_gen_audio_free` | yes | no |
| `mtmd_helper_gen_audio_get_logit_bias` | yes | no |
| `mtmd_helper_gen_audio_get_output` | yes | no |
| `mtmd_helper_gen_audio_init` | yes | no |
| `mtmd_helper_gen_audio_inp_default` | yes | no |
| `mtmd_helper_gen_audio_max_frames` | yes | no |
| `mtmd_helper_gen_audio_next_is_text` | yes | no |
| `mtmd_helper_gen_audio_reset` | yes | no |
| `mtmd_helper_gen_audio_set_input` | yes | no |
| `mtmd_helper_gen_audio_step_gen` | yes | no |
| `mtmd_helper_gen_audio_step_prompt` | yes | no |
| `mtmd_helper_get_media_meta` | yes | no |
| `mtmd_helper_get_n_pos` | yes | yes |
| `mtmd_helper_get_n_tokens` | yes | yes |
| `mtmd_helper_image_get_decoder_pos` | yes | no |
| `mtmd_helper_resampler_free` | yes | no |
| `mtmd_helper_resampler_init` | yes | no |
| `mtmd_helper_resampler_process` | yes | no |
| `mtmd_helper_support_video` | yes | no |
| `mtmd_helper_video_free` | yes | no |
| `mtmd_helper_video_get_info` | yes | no |
| `mtmd_helper_video_init_from_buf` | yes | no |
| `mtmd_helper_video_init_params_default` | yes | no |
| `mtmd_helper_video_init` | yes | no |
| `mtmd_image_tokens_get_decoder_pos` | yes | yes |
| `mtmd_image_tokens_get_id` | yes | yes |
| `mtmd_image_tokens_get_n_pos` | yes | yes |
| `mtmd_image_tokens_get_n_tokens` | yes | yes |
| `mtmd_image_tokens_get_nx` | yes | yes |
| `mtmd_image_tokens_get_ny` | yes | yes |
| `mtmd_init_from_file` | yes | yes |
| `mtmd_input_chunk_copy` | yes | yes |
| `mtmd_input_chunk_free` | yes | yes |
| `mtmd_input_chunk_get_id` | yes | yes |
| `mtmd_input_chunk_get_n_pos` | yes | yes |
| `mtmd_input_chunk_get_n_tokens` | yes | yes |
| `mtmd_input_chunk_get_placeholder` | yes | yes |
| `mtmd_input_chunk_get_tokens_image` | yes | yes |
| `mtmd_input_chunk_get_tokens_text` | yes | yes |
| `mtmd_input_chunk_get_type` | yes | yes |
| `mtmd_input_chunk_load` | yes | no |
| `mtmd_input_chunk_save` | yes | no |
| `mtmd_input_chunks_free` | yes | yes |
| `mtmd_input_chunks_get` | yes | yes |
| `mtmd_input_chunks_init` | yes | yes |
| `mtmd_input_chunks_size` | yes | yes |
| `mtmd_log_set` | yes | partial |
| `mtmd_support_audio` | yes | yes |
| `mtmd_support_vision` | yes | yes |
| `mtmd_tokenize` | yes | yes |
| `mtmd_tokenize_from_parts` | yes | no |

---

## Functions in `llama.cpp` still needing wrappers

### `llama` Functions

| Function | `yzma` | WebAssembly |
| --- | :-: | :-: |
| `llama_adapter_lora_init_from_file_ptr` | no | no |
| `llama_model_init_from_user` | no | no |
| `llama_model_load_from_file_ptr` | no | no |
| `llama_opt_epoch` | no | no |
| `llama_opt_init` | no | no |
| `llama_opt_param_filter_all` | no | no |
| `llama_sampler_copy` | no | no |
| `llama_sampler_init` | no | no |

### `mtmd` Functions

| Function | `yzma` | WebAssembly |
| --- | :-: | :-: |
| `mtmd_bitmap_init_lazy` | no | no |
| `mtmd_get_cap_from_file` | no | no |
| `mtmd_helper_video_read_next` | no | no |

---

## WebAssembly support

The `pkg/llamawasm` package drives a WebAssembly build of `llama.cpp`. It does
not use the C API directly. A C shim in the
[llama-cpp-builder](https://github.com/hybridgroup/llama-cpp-builder) repository
exposes a small, versioned set of calls, currently ABI 17. So a `llama.cpp`
function only reaches the browser after the shim exports it.

The WebAssembly column of each table above shows the state of the wrapper.

| Value | Meaning |
| --- | --- |
| yes | The WebAssembly build has this function. |
| partial | The WebAssembly build has it with fewer options. See the notes. |
| no | The shim does not export it. |

247 functions reach WebAssembly, 239 complete and 8 partial, all of them among
the 338 that have a host wrapper. That is enough for text generation,
embeddings, images, audio input, the parts of a multimodal prompt, chat
templates, tool calling with a grammar, every host sampler, batches with more
than one sequence, extended batches with decision heads, context shifting when
the context is full, logits and model metadata, in-memory context state, the
performance counters, and a stop flag for a long prompt.

### Notes on the partial wrappers

- `llama_detokenize` needs ABI version 17. On an older module the Go side
  builds the text with `llama_token_to_piece` and ignores `removeSpecial`.
- `llama_log_set` cannot take a Go function as a callback. The shim holds the
  callback and the Go side only sets how much llama.cpp prints.
- `mtmd_log_set` sets how much mtmd prints, the same as `llama_log_set`.
- `mtmd_helper_bitmap_init_from_buf` takes no options and refuses video.
- `llama_sampler_init_logit_bias` takes two slices, the tokens and the biases,
  instead of a pointer to an array of `LogitBias`. A struct cannot cross the
  module boundary.
- `llama_model_default_params` has `NGpuLayers`, and with ABI version 17
  `VocabOnly` and `CheckTensors`.
- `llama_context_default_params` has `NCtx`, `NBatch`, `NUbatch`, `NSeqMax`,
  `NThreads`, `PoolingType`, `Embeddings`, `NoPerf`, `KVUnified`, and
  `NOutputsMax`. ABI version 17 adds `NThreadsBatch`, `FlashAttentionType`,
  `TypeK`, `TypeV`, `Offload_kqv`, `OpOffload`, and `SwaFull`.
- `llama_set_abort_callback` takes a bool and not a Go function. The shim
  holds one flag that `Abort` sets. The CPU backend reads it after each node,
  and the WebGPU backend does not read it. Only the build with threads shares
  its memory, so only there can the page set the flag during a decode, through
  `AbortFlagView`.
- `llama_batch_init` takes no `embd`, so a `llama_batch` only carries tokens.
  Use the extended batch for embeddings. `llama_batch_free` does nothing,
  because Go owns the batch arrays here.
- The extended batch keeps its entries in Go until `llama_process`, so
  llama.cpp checks the size of an embedding there and not when it is added.
  Embeddings need a module with ABI version 14.

### What WebAssembly still needs

In order of value.

1. **Audio output.** The `mtmd_helper_gen_audio_*` calls, the voice calls, and
   the audio stream calls.

`llama_sampler_apply` is not planned. It takes a `llama_token_data_array`, and no
struct can cross the module boundary. A browser program can read the logits with
`llama_get_logits_ith` and sample them in Go.

Audio, video, LoRA adapters, file based state calls, quantization, and the calls
that print the performance counters are not planned for WebAssembly. The
in-memory state calls do the same job, and a page can store the bytes in
IndexedDB or OPFS.
