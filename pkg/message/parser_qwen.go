package message

import (
	"encoding/json"
	"strconv"
	"strings"
)

const (
	qwenFunctionOpen  = "<function="
	qwenFunctionClose = "</function>"
	qwenParamOpen     = "<parameter="
	qwenParamClose    = "</parameter>"
)

// parseQwenTagHeader parses an opening `<function=name>` or `<parameter=name>`
// tag starting at start. It rejects headers without a closing `>` or containing
// newlines or `<` so malformed prose does not swallow following tags.
func parseQwenTagHeader(s string, start int, openTag string) (name string, bodyStart int, ok bool) {
	nameStart := start + len(openTag)
	if nameStart > len(s) {
		return "", 0, false
	}
	gtRel := strings.IndexByte(s[nameStart:], '>')
	if gtRel == -1 {
		return "", 0, false
	}
	raw := s[nameStart : nameStart+gtRel]
	if strings.ContainsAny(raw, "\n\r<") {
		return "", 0, false
	}
	return strings.TrimSpace(raw), nameStart + gtRel + 1, true
}

// findQwenFunctionClose locates the matching </function> for a <function=…>
// block whose body starts at bodyStart. It skips </function> and <function=
// sequences embedded inside <parameter=…>…</parameter> values or JSON string
// literals, and reports nextFunc when another <function= starts before a
// closing </function> (indicating either an unclosed call whose closing tag
// was omitted or plain prose mentioning <function=name>).
func findQwenFunctionClose(s string, bodyStart int) (closeStart int, nextFunc int) {
	trimmed := strings.TrimLeft(s[bodyStart:], " \t\r\n")
	if strings.HasPrefix(trimmed, "{") {
		if closePos, nextPos, closedStr := findQwenJSONClose(s, bodyStart); closedStr {
			return closePos, nextPos
		}
	}
	return findQwenXMLClose(s, bodyStart)
}

func findQwenJSONClose(s string, bodyStart int) (closeStart int, nextFunc int, closedStr bool) {
	inStr := false
	escaped := false
	for i := bodyStart; i < len(s); i++ {
		c := s[i]
		if inStr {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			continue
		}
		if c == '<' {
			if strings.HasPrefix(s[i:], qwenFunctionClose) {
				return i, -1, true
			}
			if strings.HasPrefix(s[i:], qwenFunctionOpen) {
				return -1, i, true
			}
		}
	}
	return -1, -1, !inStr
}

func findQwenXMLClose(s string, bodyStart int) (closeStart int, nextFunc int) {
	i := bodyStart
	for i < len(s) {
		closeRel := strings.Index(s[i:], qwenFunctionClose)
		paramRel := strings.Index(s[i:], qwenParamOpen)
		funcRel := strings.Index(s[i:], qwenFunctionOpen)

		earliest := -1
		kind := 0 // 1 = close, 2 = param, 3 = func
		if closeRel >= 0 {
			earliest = closeRel
			kind = 1
		}
		if paramRel >= 0 && (earliest == -1 || paramRel < earliest) {
			earliest = paramRel
			kind = 2
		}
		if funcRel >= 0 && (earliest == -1 || funcRel < earliest) {
			earliest = funcRel
			kind = 3
		}
		if earliest == -1 {
			return -1, -1
		}
		pos := i + earliest
		switch kind {
		case 1:
			return pos, -1
		case 3:
			return -1, pos
		case 2:
			if strings.TrimSpace(s[i:pos]) != "" {
				i = pos + len(qwenParamOpen)
				continue
			}
			_, valStart, ok := parseQwenTagHeader(s, pos, qwenParamOpen)
			if !ok {
				i = pos + len(qwenParamOpen)
				continue
			}
			paramCloseRel := strings.Index(s[valStart:], qwenParamClose)
			if paramCloseRel == -1 {
				i = valStart
				continue
			}
			i = valStart + paramCloseRel + len(qwenParamClose)
		}
	}
	return -1, -1
}

func hasClosedJSONStrings(s string) bool {
	inStr := false
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inStr {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inStr = false
			}
		} else if c == '"' {
			inStr = true
		}
	}
	return !inStr
}

func looksLikeQwenJSONStart(trimmed string) bool {
	if !strings.HasPrefix(trimmed, "{") {
		return false
	}
	rest := strings.TrimLeft(trimmed[1:], " \t\r\n")
	return rest == "" || rest[0] == '"' || rest[0] == '}'
}

// isQwenUnclosedCallBody reports whether the slice between an opening
// `<function=name>` and a following `<function=` is an actual XML or JSON
// tool-call body whose closing `</function>` was omitted, rather than plain
// prose mentioning `<function=name>`.
func isQwenUnclosedCallBody(body string) bool {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return false
	}
	if strings.HasPrefix(trimmed, "{") {
		var raw map[string]interface{}
		if json.Unmarshal([]byte(trimmed), &raw) == nil && raw != nil {
			return true
		}
		if hasClosedJSONStrings(trimmed) {
			if repaired := repairJSON(trimmed); repaired != trimmed {
				if json.Unmarshal([]byte(repaired), &raw) == nil && raw != nil {
					return true
				}
			}
		}
		return false
	}
	if !strings.HasPrefix(trimmed, qwenParamOpen) {
		return false
	}
	pos := 0
	for pos < len(trimmed) {
		rel := strings.Index(trimmed[pos:], qwenParamOpen)
		if rel == -1 {
			return false
		}
		pStart := pos + rel
		pName, valStart, ok := parseQwenTagHeader(trimmed, pStart, qwenParamOpen)
		if !ok {
			pos = pStart + len(qwenParamOpen)
			continue
		}
		closeRel := strings.Index(trimmed[valStart:], qwenParamClose)
		if closeRel == -1 {
			return false
		}
		if pName != "" {
			return true
		}
		pos = valStart + closeRel + len(qwenParamClose)
	}
	return false
}

// buildQwenToolCall constructs a ToolCall from a parsed Qwen function name and body.
// It supports both XML <parameter=…>…</parameter> bodies and JSON object bodies.
func buildQwenToolCall(name, funcBody string) ToolCall {
	var args map[string]string
	trimmed := strings.TrimSpace(funcBody)
	if strings.HasPrefix(trimmed, "{") {
		args = parseQwenJSONArgs(trimmed)
	}
	if len(args) == 0 && strings.Contains(funcBody, qwenParamOpen) {
		args = make(map[string]string)
		pos := 0
		for pos < len(funcBody) {
			paramRel := strings.Index(funcBody[pos:], qwenParamOpen)
			if paramRel == -1 {
				break
			}
			paramStart := pos + paramRel
			paramName, valStart, ok := parseQwenTagHeader(funcBody, paramStart, qwenParamOpen)
			if !ok {
				pos = paramStart + len(qwenParamOpen)
				continue
			}
			paramCloseRel := strings.Index(funcBody[valStart:], qwenParamClose)
			if paramCloseRel == -1 {
				break
			}
			paramClose := valStart + paramCloseRel
			if paramName != "" {
				args[paramName] = strings.TrimSpace(funcBody[valStart:paramClose])
			}
			pos = paramClose + len(qwenParamClose)
		}
	}
	if args == nil {
		args = make(map[string]string)
	}

	return ToolCall{
		Type: "function",
		Function: ToolFunction{
			Name:      name,
			Arguments: args,
		},
	}
}

func parseQwenJSONArgs(body string) map[string]string {
	args := make(map[string]string)
	trimmed := strings.TrimSpace(body)
	if !strings.HasPrefix(trimmed, "{") {
		return args
	}
	var raw map[string]interface{}
	if err := json.Unmarshal([]byte(trimmed), &raw); err != nil {
		if repaired := repairJSON(trimmed); repaired != trimmed {
			_ = json.Unmarshal([]byte(repaired), &raw)
		}
	}
	if len(raw) == 0 {
		return args
	}
	raw = flattenNestedArguments(raw)
	for k, v := range raw {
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

// stripQwenFunctionBlocks removes all <function=…>…</function> blocks from s.
func stripQwenFunctionBlocks(s string) string {
	var b strings.Builder
	pos := 0
	for pos < len(s) {
		rel := strings.Index(s[pos:], qwenFunctionOpen)
		if rel == -1 {
			if pos == 0 {
				return s
			}
			b.WriteString(s[pos:])
			return b.String()
		}
		start := pos + rel
		name, bodyStart, ok := parseQwenTagHeader(s, start, qwenFunctionOpen)
		if !ok || name == "" {
			b.WriteString(s[pos : start+len(qwenFunctionOpen)])
			pos = start + len(qwenFunctionOpen)
			continue
		}
		closeStart, nextFunc := findQwenFunctionClose(s, bodyStart)
		if closeStart >= 0 {
			b.WriteString(s[pos:start])
			pos = closeStart + len(qwenFunctionClose)
			continue
		}
		if nextFunc >= 0 {
			if isQwenUnclosedCallBody(s[bodyStart:nextFunc]) {
				b.WriteString(s[pos:start])
			} else {
				b.WriteString(s[pos:nextFunc])
			}
			pos = nextFunc
			continue
		}
		tail := strings.TrimSpace(s[bodyStart:])
		if tail == "" || strings.HasPrefix(tail, qwenParamOpen) || looksLikeQwenJSONStart(tail) {
			b.WriteString(s[pos:start])
			return b.String()
		}
		b.WriteString(s[pos:])
		return b.String()
	}
	if pos == 0 {
		return s
	}
	return b.String()
}

// parseBareQwenFunctionCalls extracts <function=…>…</function> blocks that
// are NOT already enclosed inside a <tool_call>…</tool_call> wrapper.  Some
// Qwen fine-tunes wrap the first function call in <tool_call> tags but emit
// subsequent calls as bare blocks outside any wrapper; this function collects
// the bare ones so they can be appended to the already-parsed wrapped calls.
func parseBareQwenFunctionCalls(response string) []ToolCall {
	// Build a set of byte ranges covered by <tool_call>…</tool_call> spans.
	type span struct{ start, end int }
	var wrapped []span
	r := response
	offset := 0
	for {
		s := strings.Index(r, "<tool_call>")
		if s == -1 {
			break
		}
		afterStart := s + len("<tool_call>")
		eRel := strings.Index(r[afterStart:], "</tool_call>")
		if eRel == -1 {
			// Match parseStandardToolCalls, which treats an unclosed trailing
			// <tool_call> block as extending to end-of-string.
			wrapped = append(wrapped, span{offset + s, len(response)})
			break
		}
		end := afterStart + eRel + len("</tool_call>")
		wrapped = append(wrapped, span{offset + s, offset + end})
		r = r[end:]
		offset += end
	}

	wrappedSpanEnd := func(pos int) (int, bool) {
		for _, sp := range wrapped {
			if pos >= sp.start && pos < sp.end {
				return sp.end, true
			}
		}
		return 0, false
	}

	// Scan for <function=…> blocks that start outside any wrapped span.
	var calls []ToolCall
	pos := 0
	for pos < len(response) {
		rel := strings.Index(response[pos:], qwenFunctionOpen)
		if rel == -1 {
			break
		}
		start := pos + rel
		if spEnd, ok := wrappedSpanEnd(start); ok {
			pos = spEnd
			continue
		}
		name, bodyStart, ok := parseQwenTagHeader(response, start, qwenFunctionOpen)
		if !ok || name == "" {
			pos = start + len(qwenFunctionOpen)
			continue
		}
		closeStart, nextFunc := findQwenFunctionClose(response, bodyStart)
		if closeStart == -1 {
			if nextFunc >= 0 {
				if isQwenUnclosedCallBody(response[bodyStart:nextFunc]) {
					calls = append(calls, buildQwenToolCall(name, response[bodyStart:nextFunc]))
				}
				pos = nextFunc
				continue
			}
			break
		}
		calls = append(calls, buildQwenToolCall(name, response[bodyStart:closeStart]))
		pos = closeStart + len(qwenFunctionClose)
	}
	return calls
}

// parseQwenToolCalls parses Qwen3-Coder style tool calls with XML-like tags
// or JSON object bodies.
// Format: <function=get_weather>\n<parameter=location>\nNYC\n</parameter>\n</function>
func parseQwenToolCalls(content string) []ToolCall {
	var calls []ToolCall
	pos := 0

	for pos < len(content) {
		rel := strings.Index(content[pos:], qwenFunctionOpen)
		if rel == -1 {
			break
		}
		start := pos + rel
		name, bodyStart, ok := parseQwenTagHeader(content, start, qwenFunctionOpen)
		if !ok || name == "" {
			pos = start + len(qwenFunctionOpen)
			continue
		}

		closeStart, nextFunc := findQwenFunctionClose(content, bodyStart)
		if closeStart == -1 {
			if nextFunc >= 0 {
				if isQwenUnclosedCallBody(content[bodyStart:nextFunc]) {
					calls = append(calls, buildQwenToolCall(name, content[bodyStart:nextFunc]))
				}
				pos = nextFunc
				continue
			}
			break
		}

		calls = append(calls, buildQwenToolCall(name, content[bodyStart:closeStart]))
		pos = closeStart + len(qwenFunctionClose)
	}

	return calls
}
