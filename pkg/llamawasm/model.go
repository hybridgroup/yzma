//go:build js && wasm

package llamawasm

import (
	"fmt"
	"strings"
)

// ModelLoadFromFile loads a model from a file in the llama.cpp module
// filesystem.
//
// The file must be there before this call. Use WriteModelFile or
// FetchModelFile to put it there.
func ModelLoadFromFile(pathModel string, params ModelParams) (Model, error) {
	if !Loaded() {
		return 0, ErrNotLoaded
	}

	ptr, err := textScratch.reserve(len(pathModel) + 1)
	if err != nil {
		return 0, err
	}
	writeString(ptr, pathModel)

	if has("_yzma_model_load_params") {
		values := []int32{params.NGpuLayers, int32(params.VocabOnly), int32(params.CheckTensors)}
		vPtr, freeValues, err := allocInt32s(values)
		if err != nil {
			return 0, err
		}
		defer freeValues()

		handle, err := callErr("_yzma_model_load_params", ptr, vPtr, len(values))
		if err != nil {
			return 0, err
		}
		return Model(handle), nil
	}
	if params.VocabOnly != 0 || params.CheckTensors != 0 {
		return 0, ErrNoContextParams
	}

	handle, err := callErr("_yzma_model_load", ptr, int(params.NGpuLayers))
	if err != nil {
		return 0, err
	}
	return Model(handle), nil
}

// ModelFree frees a model.
func ModelFree(model Model) error {
	if !Loaded() {
		return ErrNotLoaded
	}
	callVoid("_yzma_model_free", int(model))
	return nil
}

// ModelGetVocab returns the vocabulary of a model.
func ModelGetVocab(model Model) Vocab {
	if !Loaded() {
		return 0
	}
	rc := call("_yzma_model_get_vocab", int(model))
	if rc <= errBadHandle {
		return 0
	}
	return Vocab(rc)
}

// ModelNEmbd returns the embedding size of the model.
func ModelNEmbd(model Model) int32 {
	if !Loaded() {
		return 0
	}
	return call("_yzma_model_n_embd", int(model))
}

// ModelNCtxTrain returns the context size the model was trained with.
func ModelNCtxTrain(model Model) int32 {
	if !Loaded() {
		return 0
	}
	return call("_yzma_model_n_ctx_train", int(model))
}

// ModelDesc returns a short description of the model type.
func ModelDesc(model Model) string {
	return modelString("_yzma_model_desc", model, 256)
}

// ModelChatTemplate returns the chat template stored in the model, or an empty
// string if the model has none. A name such as "systemone" returns the named
// template, which llama.cpp keeps in the tokenizer.chat_template.<name> metadata.
func ModelChatTemplate(model Model, name string) string {
	if name != "" {
		tmpl, _ := ModelMetaValStr(model, "tokenizer.chat_template."+name)
		return tmpl
	}
	return modelString("_yzma_model_chat_template", model, 8192)
}

// modelString reads a model string that the shim writes into a buffer.
func modelString(name string, model Model, size int) string {
	if !Loaded() {
		return ""
	}
	return callString(name, size, int(model))
}

// String returns the model handle as text, for debugging.
func (m Model) String() string {
	return fmt.Sprintf("model(%d)", int32(m))
}

// ChatMessage is one message of a chat. Unlike llama.ChatMessage it holds Go
// strings, because the shim copies them.
type ChatMessage struct {
	Role    string
	Content string
}

// NewChatMessage creates a chat message.
func NewChatMessage(role, content string) ChatMessage {
	return ChatMessage{Role: role, Content: content}
}

// ChatApplyTemplateMessages formats a chat with a template, which is the text
// of a template, such as from [ModelChatTemplate], or the name of a built-in
// template. Set addAssistant to add the start of the assistant turn.
//
// It is llama.ChatApplyTemplate without the buffer, and needs ABI version 17.
// llama.cpp only knows the built-in templates and does not run Jinja. For
// tool calling, render the template with the yzma template package.
func ChatApplyTemplateMessages(template string, chat []ChatMessage, addAssistant bool) (string, error) {
	if !Loaded() {
		return "", ErrNotLoaded
	}
	if !has("_yzma_chat_apply_template_n") {
		return "", ErrNoChat
	}

	roles := make([]string, len(chat))
	contents := make([]string, len(chat))
	size := len(template) + 512
	for i, m := range chat {
		if strings.IndexByte(m.Role, 0) >= 0 || strings.IndexByte(m.Content, 0) >= 0 {
			return "", fmt.Errorf("llamawasm: message %d holds a NUL byte", i)
		}
		roles[i], contents[i] = m.Role, m.Content
		size += len(m.Role) + len(m.Content)
	}

	tmplPtr, freeTmpl, err := allocString(template)
	if err != nil {
		return "", err
	}
	defer freeTmpl()

	rolesPtr, freeRoles, err := allocStrings(roles)
	if err != nil {
		return "", err
	}
	defer freeRoles()

	contentsPtr, freeContents, err := allocStrings(contents)
	if err != nil {
		return "", err
	}
	defer freeContents()

	for {
		outPtr, err := pieceScratch.reserve(size)
		if err != nil {
			return "", err
		}

		n := call("_yzma_chat_apply_template_n", tmplPtr, rolesPtr, contentsPtr, len(chat),
			boolToInt(addAssistant), outPtr, size)
		switch {
		case n == errTooSmall && size < 1<<24:
			size *= 4
			continue
		case n < 0:
			return "", shimError("_yzma_chat_apply_template_n", n)
		default:
			return string(readBytes(outPtr, int(n))), nil
		}
	}
}

// ChatBuiltinTemplates returns the names of the chat templates that llama.cpp
// knows. A module before ABI version 17 returns nil.
func ChatBuiltinTemplates() []string {
	blob := callString("_yzma_chat_builtin_templates", 1024)
	if blob == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(blob, "\x00"), "\x00")
}

// ChatApplyTemplate formats one message with the model chat template.
//
// One message is enough for a prompt with a question about an image. For a
// chat with more than one message, use [ChatApplyTemplateMessages].
//
// addAssistant adds the start of the assistant turn. This makes the model
// answer instead of continuing the message.
func ChatApplyTemplate(model Model, role, content string, addAssistant bool) (string, error) {
	if !Loaded() {
		return "", ErrNotLoaded
	}
	if !has("_yzma_chat_apply_template") {
		return "", ErrNoMultimodal
	}

	roleLen := len(role) + 1
	rolePtr, err := textScratch.reserve(roleLen + len(content) + 1)
	if err != nil {
		return "", err
	}
	writeString(rolePtr, role)

	contentPtr := rolePtr + roleLen
	writeString(contentPtr, content)

	size := len(content) + 512
	for {
		outPtr, err := pieceScratch.reserve(size)
		if err != nil {
			return "", err
		}

		n := call("_yzma_chat_apply_template", int(model), rolePtr, contentPtr,
			boolToInt(addAssistant), outPtr, size)
		switch {
		case n == errTooSmall && size < 1<<20:
			size *= 4
			continue
		case n < 0:
			return "", shimError("_yzma_chat_apply_template", n)
		default:
			return string(readBytes(outPtr, int(n))), nil
		}
	}
}
