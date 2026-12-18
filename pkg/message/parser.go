package message

import (
	"encoding/json"
	"strconv"
	"strings"
)

// ParseToolCalls attempts to parse tool calls from a model response,
// detecting the grammar in order and returning the first match.
func ParseToolCalls(response string) []ToolCall {
	if hasLeadingGPTCall(response) {
		return parseGPTToolCalls(response)
	}

	// Normalise Phi-4's pipe-prefixed <|tool_call> opening tag to the
	// canonical <tool_call> form so parseStandardToolCalls can find it.
	// (The closing </tool_call> is already canonical in Phi-4 output.)
	response = strings.ReplaceAll(response, "<|tool_call>", "<tool_call>")

	// parseStandardToolCalls must be tried first against the full response,
	// because it matches on the outer <tool_call>…</tool_call> envelope tags.
	// DetectFormat (used by parseToolCalls) inspects the unwrapped inner
	// content and will never see those tags, so standard-format responses
	// would fall through undetected without this pre-check.
	if strings.Contains(response, lfmToolCallStart) {
		return parseLFMToolCalls(response)
	}
	if strings.Contains(response, olalaToolCalls) || strings.Contains(response, olalaToolsChannel) {
		return parseOlalaToolCalls(response)
	}
	if calls := parseStandardToolCalls(response); len(calls) > 0 {
		// Some Qwen fine-tunes wrap only the first function call in <tool_call>
		// tags while emitting subsequent calls as bare <function=…> blocks
		// outside any wrapper. Collect those extra bare blocks and append them
		// so callers see the full set of requested tool calls.
		if strings.Contains(response, "<function=") {
			bare := parseBareQwenFunctionCalls(response)
			calls = append(calls, bare...)
		}
		return calls
	}
	// parseInlineJSONToolCalls handles bare JSON tool call objects emitted by
	// models that don't wrap in <tool_call> tags, e.g. Gemma 4 fine-tunes that
	// output {"name":"func","args":{...}} inline in the generation stream.
	// Only attempt this when there are no <tool_call> wrapper tags at all:
	// if tags are present but malformed (unpaired), treat as a failed call
	// rather than falling back to parsing the JSON content directly.
	if !strings.Contains(response, "<tool_call>") && !strings.Contains(response, "</tool_call>") {
		if calls := parseInlineJSONToolCalls(response); len(calls) > 0 {
			return calls
		}
		// Detect Qwen <function=…> blocks that appear anywhere in the
		// response, not just at the start. DetectFormat uses HasPrefix so
		// it misses the common pattern where spoken text precedes the first
		// tool call block.
		if strings.Contains(response, "<function=") {
			if calls := parseQwenToolCalls(response); len(calls) > 0 {
				return calls
			}
		}
	}
	return parseToolCalls(response)
}

// parseToolCalls routes tool call content to the appropriate model-specific
// parser based on the format detected by DetectFormat.
func parseToolCalls(content string) []ToolCall {
	if len(content) == 0 {
		return nil
	}

	switch DetectFormat(content) {
	case FormatStandard:
		return parseStandardToolCalls(content)
	case FormatQwen:
		return parseQwenToolCalls(content)
	case FormatGLM:
		return parseGLMToolCalls(content)
	case FormatMistral:
		return parseMistralToolCalls(content)
	case FormatGemma:
		return parseGemmaToolCalls(content)
	case FormatGPT:
		return parseGPTToolCalls(content)
	case FormatLFM:
		return parseLFMToolCalls(content)
	case FormatOlala:
		return parseOlalaToolCalls(content)
	default:
		return nil
	}
}

// repairJSON appends missing closing braces and brackets to truncated JSON in
// reverse nesting order, skipping string contents.
func repairJSON(s string) string {
	var closers []byte
	inStr := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inStr {
			if c == '\\' {
				i++ // skip escaped character
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			closers = append(closers, '}')
		case '[':
			closers = append(closers, ']')
		case '}', ']':
			if n := len(closers); n > 0 && closers[n-1] == c {
				closers = closers[:n-1]
			}
		}
	}
	if len(closers) == 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + len(closers))
	b.WriteString(s)
	for i := len(closers) - 1; i >= 0; i-- {
		b.WriteByte(closers[i])
	}
	return b.String()
}

// flattenNestedArguments checks whether argsMap contains a single nested map
// under an "arguments" or "parameters" key alongside other scalar keys, which
// is a pattern some Qwen fine-tune models emit (e.g.
// {"command":"speak","arguments":{"angle":90}}). When detected, the nested
// map's key/value pairs are promoted to the top level.
func flattenNestedArguments(argsMap map[string]interface{}) map[string]interface{} {
	for _, key := range []string{"arguments", "parameters"} {
		nested, ok := argsMap[key]
		if !ok {
			continue
		}
		nestedMap, ok := nested.(map[string]interface{})
		if !ok {
			continue
		}
		// Promote the nested values; delete the wrapper key.
		result := make(map[string]interface{}, len(argsMap)+len(nestedMap)-1)
		for k, v := range argsMap {
			if k != key {
				result[k] = v
			}
		}
		for k, v := range nestedMap {
			if _, exists := result[k]; !exists {
				result[k] = v
			}
		}
		return result
	}
	return argsMap
}

// parseStandardToolCalls parses <tool_call>{JSON}</tool_call> blocks.
// It also handles unclosed blocks (no </tool_call>) by treating everything
// from the opening tag to end-of-string as the block content — Phi-4 and
// some other models omit the closing tag when generation is halted by an
// EOT/stop token immediately after the JSON object.
func parseStandardToolCalls(response string) []ToolCall {
	var calls []ToolCall

	for {
		start := strings.Index(response, "<tool_call>")
		if start == -1 {
			break
		}
		after := response[start+len("<tool_call>"):]
		end, next, closed := scanStandardToolCallBlock(after)
		content := strings.TrimSpace(after[:end])
		calls = append(calls, parseStandardToolCallBlock(content)...)
		if !closed {
			break
		}
		response = after[next:]
	}

	return calls
}

// scanStandardToolCallBlock locates the end of one <tool_call> block starting right after
// <tool_call>. JSON payloads skip tags inside valid string literals and fall back to plain
// tag boundaries if a JSON string is unclosed or invalid.
func scanStandardToolCallBlock(s string) (end, next int, closed bool) {
	jsonStart := 0
	for jsonStart < len(s) && isASCIIWhitespace(s[jsonStart]) {
		jsonStart++
	}
	if jsonStart < len(s) && s[jsonStart] == '{' {
		depth := 0
		inString := false
		for i := jsonStart; i < len(s); i++ {
			c := s[i]
			if inString {
				if c == '\\' {
					i++
				} else if c == '"' {
					inString = false
				}
				continue
			}
			switch c {
			case '"':
				inString = true
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					raw := strings.TrimSpace(s[jsonStart : i+1])
					if !json.Valid([]byte(raw)) {
						return fallbackStandardToolCallBoundary(s)
					}
					afterJSON := i + 1
					closeRel := strings.Index(s[afterJSON:], "</tool_call>")
					openRel := strings.Index(s[afterJSON:], "<tool_call>")
					if closeRel >= 0 && (openRel < 0 || closeRel < openRel) {
						endPos := afterJSON + closeRel
						return endPos, endPos + len("</tool_call>"), true
					}
					if openRel >= 0 {
						openPos := afterJSON + openRel
						if startsStandardToolCallPayload(s[openPos+len("<tool_call>"):]) {
							return openPos, openPos, true
						}
						return openPos, openPos + len("<tool_call>"), true
					}
					return len(s), len(s), false
				}
			case '<':
				if strings.HasPrefix(s[i:], "</tool_call>") {
					raw := strings.TrimSpace(s[jsonStart:i])
					if json.Valid([]byte(repairJSON(raw))) {
						return i, i + len("</tool_call>"), true
					}
					return fallbackStandardToolCallBoundary(s)
				}
				if strings.HasPrefix(s[i:], "<tool_call>") {
					raw := strings.TrimSpace(s[jsonStart:i])
					if json.Valid([]byte(repairJSON(raw))) {
						if startsStandardToolCallPayload(s[i+len("<tool_call>"):]) {
							return i, i, true
						}
						return i, i + len("<tool_call>"), true
					}
					return fallbackStandardToolCallBoundary(s)
				}
			}
		}
		if !inString && json.Valid([]byte(repairJSON(strings.TrimSpace(s[jsonStart:])))) {
			return len(s), len(s), false
		}
		return fallbackStandardToolCallBoundary(s)
	}
	return fallbackStandardToolCallBoundary(s)
}

func fallbackStandardToolCallBoundary(s string) (end, next int, closed bool) {
	closeIdx := strings.Index(s, "</tool_call>")
	openIdx := strings.Index(s, "<tool_call>")
	if closeIdx >= 0 && (openIdx < 0 || closeIdx < openIdx) {
		return closeIdx, closeIdx + len("</tool_call>"), true
	}
	if openIdx >= 0 {
		if startsStandardToolCallPayload(s[openIdx+len("<tool_call>"):]) {
			return openIdx, openIdx, true
		}
		return openIdx, openIdx + len("<tool_call>"), true
	}
	return len(s), len(s), false
}

// startsStandardToolCallPayload reports whether text immediately after a second <tool_call>
// tag looks like the start of another tool call block rather than a self-closing <tool_call>.
func startsStandardToolCallPayload(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return false
	}
	if strings.HasPrefix(trimmed, "{") ||
		strings.HasPrefix(trimmed, "<function=") ||
		strings.HasPrefix(trimmed, `"function=`) ||
		strings.HasPrefix(trimmed, "call:") {
		return true
	}
	if keyIdx := strings.Index(trimmed, glmKeyOpen); keyIdx >= 0 {
		if openIdx := strings.Index(trimmed, "<tool_call>"); openIdx < 0 || keyIdx < openIdx {
			return true
		}
	}
	return false
}

// parseStandardToolCallBlock parses one JSON tool call object, one or more
// Qwen <function=…> calls, or a GLM <arg_key>/<arg_value> call from the
// content inside a <tool_call> block.
func parseStandardToolCallBlock(content string) []ToolCall {
	var parsed struct {
		Name      string                 `json:"name"`
		Arguments map[string]interface{} `json:"arguments"`
		// Args is an alias used by some models (e.g. Gemma4) instead of Arguments.
		Args map[string]interface{} `json:"args"`
	}
	// Some models (e.g. Qwen fine-tunes) emit truncated JSON that is
	// missing one or more closing braces. Attempt to repair it before
	// giving up on the unmarshal.
	if err := json.Unmarshal([]byte(content), &parsed); err != nil {
		if repaired := repairJSON(content); repaired != content {
			_ = json.Unmarshal([]byte(repaired), &parsed)
		}
	}
	if parsed.Name != "" {
		argsMap := parsed.Arguments
		if argsMap == nil {
			argsMap = parsed.Args
		}
		argsMap = flattenNestedArguments(argsMap)
		args := make(map[string]string)
		for k, v := range argsMap {
			switch val := v.(type) {
			case string:
				args[k] = val
			case float64:
				args[k] = strconv.FormatFloat(val, 'f', -1, 64)
			case int:
				args[k] = strconv.Itoa(val)
			case json.Number:
				args[k] = val.String()
			default:
				if b, err := json.Marshal(v); err == nil {
					args[k] = string(b)
				}
			}
		}
		return []ToolCall{{
			Type: "function",
			Function: ToolFunction{
				Name:      parsed.Name,
				Arguments: args,
			},
		}}
	}
	// JSON parse failed — some models (e.g. Qwen fine-tunes) emit
	// <function=name>…</function> format wrapped inside <tool_call> tags,
	// sometimes with a spurious `{"` prefix, or with `"function=` in
	// place of `<function=` (the `<` is corrupted to `"`). Normalize
	// that before trying the Qwen parser as a fallback.
	normalized := strings.ReplaceAll(content, `"function=`, "<function=")
	if idx := strings.Index(normalized, "<function="); idx >= 0 {
		if qwenCalls := parseQwenToolCalls(normalized[idx:]); len(qwenCalls) > 0 {
			return qwenCalls
		}
	}
	// GLM 4.5 wraps name + <arg_key>/<arg_value> pairs inside <tool_call> tags,
	// either on one line or with the name, each key, and each value on separate lines.
	if strings.Contains(content, glmKeyOpen) {
		if call, ok := parseGLMCall(content); ok {
			return []ToolCall{call}
		}
	}
	return nil
}

// parseOneStandardToolCall parses a single JSON tool call object from content
// (the text between <tool_call> tags). Returns nil if parsing fails.
func parseOneStandardToolCall(content string) *ToolCall {
	if calls := parseStandardToolCallBlock(content); len(calls) > 0 {
		return &calls[0]
	}
	return nil
}

// unmarshalJSONArgs parses a JSON object and returns all values as strings.
// Handles string, float64, int, and json.Number values; other types are
// JSON-marshalled to their string representation.
func unmarshalJSONArgs(raw json.RawMessage) map[string]string {
	args := make(map[string]string)
	var m map[string]interface{}
	if err := json.Unmarshal(raw, &m); err != nil {
		return args
	}
	for k, v := range m {
		switch val := v.(type) {
		case string:
			args[k] = val
		case float64:
			args[k] = strconv.FormatFloat(val, 'f', -1, 64)
		case int:
			args[k] = strconv.Itoa(val)
		case json.Number:
			args[k] = val.String()
		default:
			if b, err := json.Marshal(v); err == nil {
				args[k] = string(b)
			}
		}
	}
	return args
}

func parseInlineJSONToolCallObject(objStr string) (ToolCall, bool) {
	var parsed struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
		Args      json.RawMessage `json:"args"`
	}
	if err := json.Unmarshal([]byte(objStr), &parsed); err != nil || parsed.Name == "" {
		return ToolCall{}, false
	}
	// Require a function-name-like value: no whitespace.
	if strings.ContainsAny(parsed.Name, " \t\n\r") {
		return ToolCall{}, false
	}
	// Require either "args" or "arguments" field.
	argsJSON := parsed.Arguments
	if len(argsJSON) == 0 {
		argsJSON = parsed.Args
	}
	if len(argsJSON) == 0 {
		return ToolCall{}, false
	}

	// Require a non-empty args map — an empty {} is not a valid tool call.
	parsedArgs := unmarshalJSONArgs(argsJSON)
	if len(parsedArgs) == 0 {
		return ToolCall{}, false
	}

	return ToolCall{
		Type: "function",
		Function: ToolFunction{
			Name:      parsed.Name,
			Arguments: parsedArgs,
		},
	}, true
}

func hasInlineToolCallCandidate(s string) bool {
	return strings.Contains(s, `"name"`) &&
		(strings.Contains(s, `"args"`) || strings.Contains(s, `"arguments"`)) &&
		strings.IndexByte(s, '{') >= 0 &&
		strings.IndexByte(s, '}') >= 0
}

func startsInlineToolCallObject(s string) bool {
	rest := strings.TrimLeft(s[1:], " \t\r\n")
	for _, key := range []string{`"name"`, `"arguments"`, `"args"`} {
		if after, ok := strings.CutPrefix(rest, key); ok {
			after = strings.TrimLeft(after, " \t\r\n")
			return strings.HasPrefix(after, ":")
		}
	}
	return false
}

// matchJSONObjectEnds matches '{' and '}' byte offsets in s in a single O(n) pass,
// shifting recorded offsets by base. Returns nil if an unclosed JSON string remains
// open at the end of s so callers do not rely on skewed brace matching.
func matchJSONObjectEnds(s string, base int) map[int]int {
	ends := make(map[int]int)
	var stack []int
	inString := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inString {
			if c == '\\' {
				i++
			} else if c == '"' {
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			if len(stack) > 0 {
				inString = true
			}
		case '{':
			stack = append(stack, i)
		case '}':
			if n := len(stack); n > 0 {
				open := stack[n-1]
				stack = stack[:n-1]
				ends[base+open] = base + i + 1
			}
		}
	}
	if inString {
		return nil
	}
	return ends
}

// forEachInlineJSONToolCall invokes fn for every recognized bare JSON tool call
// object in s without overlapping matches. It only starts scanning at '{' followed
// by a "name", "arguments", or "args" key and caches a single O(n) brace map if an
// unclosed candidate brace is encountered.
func forEachInlineJSONToolCall(s string, fn func(start, end int, call ToolCall)) {
	if !hasInlineToolCallCandidate(s) {
		return
	}
	lastClose := strings.LastIndexByte(s, '}')
	var braceEnds map[int]int
	braceEndsBuilt := false

	for i := 0; i < lastClose; {
		rel := strings.IndexByte(s[i:lastClose], '{')
		if rel == -1 {
			break
		}
		bracePos := i + rel
		if !startsInlineToolCallObject(s[bracePos:]) {
			i = bracePos + 1
			continue
		}

		var end int
		if braceEndsBuilt {
			absEnd, ok := braceEnds[bracePos]
			if !ok {
				i = bracePos + 1
				continue
			}
			end = absEnd - bracePos
		} else {
			end = findJSONObjectEnd(s[bracePos:])
			if end == -1 {
				if matched := matchJSONObjectEnds(s[bracePos:], bracePos); matched != nil {
					braceEnds = matched
					braceEndsBuilt = true
				}
				i = bracePos + 1
				continue
			}
		}

		objStr := s[bracePos : bracePos+end]
		if call, ok := parseInlineJSONToolCallObject(objStr); ok {
			fn(bracePos, bracePos+end, call)
			i = bracePos + end
			continue
		}
		if json.Valid([]byte(objStr)) {
			// Skip valid non-tool JSON objects whole so embedded data isn't
			// falsely extracted or stripped out of intact JSON.
			i = bracePos + end
			continue
		}
		// Only step forward one byte when the candidate does not parse as valid JSON.
		i = bracePos + 1
	}
}

// parseInlineJSONToolCalls scans s for bare JSON objects of the form
// {"name":"funcname","args":{...}} or {"name":"funcname","arguments":{...}}
// — as emitted by some Gemma 4 fine-tunes without any wrapper tags — and
// returns them as ToolCalls. Objects whose "name" value contains whitespace
// are ignored to avoid false positives on natural-language text.
func parseInlineJSONToolCalls(s string) []ToolCall {
	var calls []ToolCall
	forEachInlineJSONToolCall(s, func(_, _ int, call ToolCall) {
		calls = append(calls, call)
	})
	return calls
}

// stripInlineJSONToolCallBlocks removes bare JSON tool call objects of the form
// {"name":"funcname","args":{...}} or {"name":"funcname","arguments":{...}} from
// s, preserving all other text content. JSON objects that parseInlineJSONToolCalls
// does not recognize as tool calls are left intact.
func stripInlineJSONToolCallBlocks(s string) string {
	var b strings.Builder
	pos := 0
	forEachInlineJSONToolCall(s, func(start, end int, _ ToolCall) {
		b.WriteString(s[pos:start])
		pos = end
	})
	if pos == 0 {
		return s
	}
	b.WriteString(s[pos:])
	return b.String()
}

// stripToolResultEchoBlocks removes bare tool-result echo patterns of the form
// word{...} where the JSON object contains a "status" key. Some Gemma 4
// fine-tunes echo tool responses back into the generation stream prefixed by a
// plain word (e.g. "tool{\"status\":\"SUCCESS\",...}"). These must be stripped
// so they never reach spoken/MQTT output.
func stripToolResultEchoBlocks(s string) string {
	// Walk through the string looking for word{ patterns.
	var b strings.Builder
	i := 0
	for i < len(s) {
		// Find the next `{`.
		braceIdx := strings.Index(s[i:], "{")
		if braceIdx == -1 {
			b.WriteString(s[i:])
			break
		}
		bracePos := i + braceIdx

		// Check whether the `{` is immediately preceded by a bare word (letters,
		// digits, underscore) with no intervening space — e.g. `tool{`.
		wordStart := bracePos
		for wordStart > i && isWordChar(s[wordStart-1]) {
			wordStart--
		}
		hasWordPrefix := wordStart < bracePos

		// Find the matching closing brace.
		end := findJSONObjectEnd(s[bracePos:]) // one-past
		if end == -1 {
			b.WriteString(s[i:])
			break
		}
		objStr := s[bracePos : bracePos+end]

		// Only strip when the object looks like a tool result: contains "status".
		if hasWordPrefix && strings.Contains(objStr, `"status"`) {
			b.WriteString(s[i:wordStart]) // keep text before word prefix
		} else {
			b.WriteString(s[i : bracePos+end])
		}
		i = bracePos + end
	}
	return b.String()
}

// isWordChar reports whether c is a letter, digit, or underscore.
func isWordChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
}

// TextAfterToolCalls returns any plain-text content that follows ALL tool call
// blocks in s. This is used to extract spoken text from model responses where
// thinking or planning content precedes the tool calls: by taking only the
// text after the last tool call end marker we avoid publishing thinking content.
//
// If no tool call end markers are found in s, the whole string is returned so
// that models which don't use tool-call wrappers are not affected.
func TextAfterToolCalls(s string) string {
	// Known tool call end markers across all supported formats.
	// Longest / most-specific forms are checked first.
	endMarkers := []string{
		"</tool_call>",        // Standard
		"</function>",         // Qwen3-Coder
		"</toolcall>",         // normalised Standard (no underscore)
		mistralToolCallsClose, // Mistral closing bracket (non-standard)
		lfmToolCallEnd,        // LFM2
		olalaToolCallsEnd,
	}

	lastEnd := -1
	lastLen := 0
	for _, marker := range endMarkers {
		if idx := strings.LastIndex(s, marker); idx >= 0 {
			end := idx + len(marker)
			if end > lastEnd+lastLen {
				lastEnd = idx
				lastLen = len(marker)
			}
		}
	}

	// Also handle Mistral [TOOL_CALLS]name[ARGS]{...} blocks that omit the
	// optional [/TOOL_CALLS] closing tag.
	if end := lastMistralToolCallEnd(s); end > lastEnd+lastLen {
		lastEnd = end
		lastLen = 0
	}

	// Also handle GPT .FUNC_NAME <|message|>{...} blocks.
	if end := lastGPTToolCallEnd(s); end > lastEnd+lastLen {
		lastEnd = end
		lastLen = 0
	}

	// Also handle Gemma4 call:func{...} blocks — find the closing "}" of the
	// last call: block, respecting Gemma and JSON quoted strings. If quote-aware
	// matching fails (for example, due to an unclosed stray quote), fall back
	// to plain brace depth counting so trailing text is still preserved.
	if idx := strings.LastIndex(s, "call:"); idx >= 0 {
		if braceStart := strings.Index(s[idx:], "{"); braceStart >= 0 {
			abs := idx + braceStart
			braceEnd := findGemmaBraceEnd(s[abs:])
			if braceEnd < 0 {
				braceEnd = findPlainBraceEnd(s[abs:])
			}
			if braceEnd >= 0 {
				end := abs + braceEnd + 1
				if end > lastEnd+lastLen {
					lastEnd = abs + braceEnd
					lastLen = 1
				}
			}
		}
	}

	if lastEnd < 0 {
		// No tool call end markers found — return the whole string unchanged.
		return s
	}
	return strings.TrimSpace(s[lastEnd+lastLen:])
}

// and thinking/reasoning <think>…</think> and <|channel>thought…<channel|> blocks.
func StripMarkup(s string) string {
	// Remove <think>…</think> reasoning blocks before any other processing.
	// If <think> has no matching </think>, everything from <think> to end is stripped.
	s = stripThinkBlocks(s)

	// Remove Gemma 4 pipe-delimited <|channel>thought…<channel|> reasoning blocks.
	// These are used by some fine-tunes in place of <think> for internal reasoning.
	s = stripChannelThoughtBlocks(s)

	// Keep only the final channel of an Olala turn.
	s = stripOlalaChannels(s)

	// Remove <toolresponse>…</toolresponse>, <toolresult>…</toolresult>, and
	// <toolcode>…</toolcode> blocks. Some Gemma 4 fine-tunes use these as
	// tool-invocation or simulated-result markers / Python-style execution blocks.
	// Normalise pipe-delimited variants (<|toolresult|>, <|toolresult>, etc.) and
	// underscore variants (<tool_result>, <tool_response>) before block-stripping
	// so all forms are caught.
	s = strings.ReplaceAll(s, "<|toolresult|>", "<toolresult>")
	s = strings.ReplaceAll(s, "<|toolresult>", "<toolresult>")
	s = strings.ReplaceAll(s, "<toolresult|>", "</toolresult>")
	s = strings.ReplaceAll(s, "<tool_result>", "<toolresult>")
	s = strings.ReplaceAll(s, "</tool_result>", "</toolresult>")
	s = strings.ReplaceAll(s, "<|toolresponse|>", "<toolresponse>")
	s = strings.ReplaceAll(s, "<|toolresponse>", "<toolresponse>")
	s = strings.ReplaceAll(s, "<toolresponse|>", "</toolresponse>")
	s = strings.ReplaceAll(s, "<tool_response>", "<toolresponse>")
	s = strings.ReplaceAll(s, "</tool_response>", "</toolresponse>")
	s = stripToolResponseBlocks(s)
	s = stripToolResultBlocks(s)
	s = stripToolCodeBlocks(s)

	// Remove Gemma 4 sentence boundary markers.
	s = strings.ReplaceAll(s, "<s>", "")
	s = strings.ReplaceAll(s, "</s>", " ")

	// Normalise pipe-delimited tool-call opening tags BEFORE the Phi-4
	// <|end|> truncation below, so that <|tool_call>…</tool_call> blocks are
	// recognised and stripped even when <|end|> precedes them in the output.
	// <|tool_call> is Phi-4's variant; <|toolcall> is Gemma 4's variant.
	// Opening tags (pipe before name) → canonical <tool_call>.
	s = strings.ReplaceAll(s, "<|tool_call>", "<tool_call>")
	s = strings.ReplaceAll(s, "<|toolcall>", "<tool_call>")
	s = strings.ReplaceAll(s, "<toolcall>", "<tool_call>")
	// Closing tags (pipe after name) → canonical </tool_call>.
	// <tool_call|> is Gemma 4's closing token (with underscore).
	// <toolcall|>  is Gemma 4's closing token (without underscore).
	s = strings.ReplaceAll(s, "<tool_call|>", "</tool_call>")
	s = strings.ReplaceAll(s, "<toolcall|>", "</tool_call>")
	s = strings.ReplaceAll(s, "</toolcall>", "</tool_call>")

	// Strip ChatML / Qwen message-boundary tokens. If <|im_start|> (or its
	// decoded form <im_start>) appears it means the model started simulating
	// the next conversation turn — everything from that point onwards is
	// fabricated context and must be discarded.
	for _, marker := range []string{"<|im_start|>", "<|im_end|>", "<im_start>", "<im_end>"} {
		if idx := strings.Index(s, marker); idx >= 0 {
			s = strings.TrimSpace(s[:idx])
		}
	}

	// Strip Phi-4 turn boundary tokens. <|end|> terminates the model's turn;
	// <|user|>, <|assistant|>, and <|system|> indicate the model has started
	// simulating the next conversation turn. Truncate at the first occurrence.
	for _, marker := range []string{"<|end|>", "<|user|>", "<|assistant|>", "<|system|>"} {
		if idx := strings.Index(s, marker); idx >= 0 {
			s = strings.TrimSpace(s[:idx])
		}
	}

	// Strip Gemma 3 turn boundary tokens. <end_of_turn> is the EOT separator;
	// <start_of_turn>user and <start_of_turn>model indicate the model has
	// started simulating the next conversation turn.
	for _, marker := range []string{"<end_of_turn>", "<start_of_turn>user", "<start_of_turn>model"} {
		if idx := strings.Index(s, marker); idx >= 0 {
			s = strings.TrimSpace(s[:idx])
		}
	}

	// Remove Standard <tool_call>…</tool_call> blocks.
	s = stripStandardToolCallBlocks(s)

	// Remove Qwen <function=…>…</function> blocks.
	s = stripQwenFunctionBlocks(s)

	// Remove GLM lines that contain <arg_key>…</arg_key> tags.
	s = stripGLMToolCallLines(s)

	// Remove Mistral [TOOL_CALLS]…[ARGS]{…} blocks.
	s = stripMistralToolCallBlocks(s)

	// Remove LFM2 <|tool_call_start|>…<|tool_call_end|> blocks.
	s = stripLFMToolCallBlocks(s)

	// Remove GPT .FUNC_NAME <|message|>{…} blocks.
	s = stripGPTToolCallBlocks(s)

	// Remove Gemma 4 call:funcname{...} blocks.
	s = stripGemmaCallBlocks(s)

	// Remove bare inline JSON tool call objects: {"name":"func","args":{...}}.
	// Some Gemma 4 fine-tunes emit tool calls as raw JSON without wrapper tags,
	// interleaved with spoken text separated by bare <turn> markers.
	s = stripInlineJSONToolCallBlocks(s)

	// Remove bare tool result echo blocks: tool{...} or word{...} where the JSON
	// object contains "status" — emitted by some Gemma 4 fine-tunes that echo
	// the tool response back into the generation stream.
	s = stripToolResultEchoBlocks(s)

	// Remove all <turn> markers with optional role suffix.
	s = gemma4TurnTagRE.ReplaceAllString(s, "")

	// Remove Gemma 4 channel tags in all forms:
	//   <|channel>name  – canonical pipe-delimited opening token
	//   <channel|>      – canonical pipe-delimited closing token
	//   <channel>name:  – decoded form (pipes stripped)
	s = gemma4PipeChannelTagRE.ReplaceAllString(s, "")
	s = gemma4ChannelTagRE.ReplaceAllString(s, "")

	// Last-resort cleanup: remove any orphaned <toolcall> / <tool_call> tags
	// (with or without pipe delimiters) that survived block-level stripping.
	s = gemma4OrphanToolCallTagRE.ReplaceAllString(s, "")

	// Last-resort cleanup: remove any orphaned <toolresult>, <toolresponse>,
	// <toolcode>, or bare <turn> tags that survived block-level stripping.
	// These are emitted as unpaired markers by some Gemma 4 fine-tunes.
	s = gemma4OrphanToolResultTagRE.ReplaceAllString(s, "")

	s = strings.TrimSpace(s)

	// Strip a bare channel/command prefix (e.g. "speak:", "wait:", "look:")
	// emitted by models that omit the <channel> wrapper. URL schemes such as
	// "http://" are preserved. Must happen after trimming so the start-of-string
	// anchor in gemma4BareChannelRE is reliable.
	s = stripBareChannelPrefix(s)

	return s
}

// stripStandardToolCallBlocks removes all <tool_call>…</tool_call> blocks,
// handling self-closing <tool_call> tags as well as JSON payloads that contain
// embedded tags inside string literals.
func stripStandardToolCallBlocks(s string) string {
	var b strings.Builder
	for {
		start := strings.Index(s, "<tool_call>")
		if start < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:start])
		after := s[start+len("<tool_call>"):]
		_, next, closed := scanStandardToolCallBlock(after)
		if !closed {
			return b.String()
		}
		s = after[next:]
	}
}

// stripThinkBlocks removes <think>…</think> reasoning/thinking blocks.
// If a <think> tag has no matching </think>, everything from that tag to the
// end of the string is stripped (the block is treated as incomplete/trailing).
//
// It also handles the case where <think> was injected into the generation
// prompt rather than generated as a token (common with Qwen3 models whose
// chat template prepends <think> to the assistant turn). In that case the
// generated text starts mid-thought and contains a </think> with no preceding
// <think>; everything up to and including that orphaned </think> is stripped.
func stripThinkBlocks(s string) string {
	// Handle orphaned </think>: <think> was in the prompt, not in the
	// generated text, so the text begins with raw thinking content and
	// ends the block with </think> before the actual response.
	if closeIdx := strings.Index(s, "</think>"); closeIdx >= 0 {
		if !strings.Contains(s[:closeIdx], "<think>") {
			s = strings.TrimSpace(s[closeIdx+len("</think>"):])
		}
	}

	for {
		start := strings.Index(s, "<think>")
		if start < 0 {
			break
		}
		end := strings.Index(s[start:], "</think>")
		if end < 0 {
			// No closing tag; strip from <think> to end of string.
			s = strings.TrimSpace(s[:start])
			break
		}
		s = s[:start] + s[start+end+len("</think>"):]
	}
	return s
}

// stripChannelThoughtBlocks removes <|channel>thought…<channel|> reasoning
// blocks used by some Gemma 4 fine-tunes for internal reasoning in place of
// <think> tags. Both the canonical pipe-delimited token forms and the decoded
// forms (pipes stripped by TokenToPiece) are handled.
// If an opening tag has no matching closing tag, everything to end of string
// is stripped.
func stripChannelThoughtBlocks(s string) string {
	// openings and their corresponding closings, longest first so the more
	// specific pipe-delimited form is tried before the decoded form.
	type pair struct{ open, close string }
	variants := []pair{
		{"<|channel>thought", "<channel|>"},
		{"<channel>thought", "<channel>"},
	}
	for _, v := range variants {
		for {
			start := strings.Index(s, v.open)
			if start < 0 {
				break
			}
			searchFrom := start + len(v.open)
			end := strings.Index(s[searchFrom:], v.close)
			if end < 0 {
				s = strings.TrimSpace(s[:start])
				break
			}
			s = s[:start] + s[searchFrom+end+len(v.close):]
		}
	}
	return s
}

// stripToolResponseBlocks removes <toolresponse>…</toolresponse> blocks emitted
// by Gemma 4 fine-tunes as their tool-invocation syntax (e.g.
// <toolresponse>speak()</toolresponse>). If no closing tag is found, everything
// from the opening tag to end of string is stripped.
func stripToolResponseBlocks(s string) string {
	const open = "<toolresponse>"
	const close = "</toolresponse>"
	for {
		start := strings.Index(s, open)
		if start < 0 {
			break
		}
		end := strings.Index(s[start:], close)
		if end < 0 {
			s = strings.TrimSpace(s[:start])
			break
		}
		s = s[:start] + s[start+end+len(close):]
	}
	return s
}

// stripToolResultBlocks removes <toolresult>…</toolresult> blocks that some
// Gemma 4 fine-tunes generate inline to simulate tool execution results.
func stripToolResultBlocks(s string) string {
	const open = "<toolresult>"
	const close = "</toolresult>"
	for {
		start := strings.Index(s, open)
		if start < 0 {
			break
		}
		end := strings.Index(s[start:], close)
		if end < 0 {
			s = strings.TrimSpace(s[:start])
			break
		}
		s = s[:start] + s[start+end+len(close):]
	}
	return s
}

// stripToolCodeBlocks removes <toolcode>…</toolcode> blocks that some Gemma 4
// fine-tunes emit to represent Python-style simulated tool execution.
// Example: <toolcode>print(tool_movement(command='speak'))</toolcode>
func stripToolCodeBlocks(s string) string {
	const open = "<toolcode>"
	const close = "</toolcode>"
	for {
		start := strings.Index(s, open)
		if start < 0 {
			break
		}
		end := strings.Index(s[start:], close)
		if end < 0 {
			s = strings.TrimSpace(s[:start])
			break
		}
		s = s[:start] + s[start+end+len(close):]
	}
	return s
}
