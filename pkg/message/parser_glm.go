package message

import "strings"

const (
	glmKeyOpen    = "<arg_key>"
	glmKeyClose   = "</arg_key>"
	glmValueOpen  = "<arg_value>"
	glmValueClose = "</arg_value>"
)

// stripGLMToolCallLines removes GLM tool call records including multiline arg values.
func stripGLMToolCallLines(s string) string {
	if !strings.Contains(s, glmKeyOpen) {
		return s
	}
	records := splitGLMRecords(s)
	kept := make([]string, 0, len(records))
	for _, rec := range records {
		if !rec.isGLM {
			kept = append(kept, rec.text)
		}
	}
	return strings.Join(kept, "\n")
}

// parseGLMToolCalls parses GLM-style tool calls with <arg_key>/<arg_value> tags.
// Format: get_weather<arg_key>location</arg_key><arg_value>NYC</arg_value>
func parseGLMToolCalls(content string) []ToolCall {
	var calls []ToolCall

	for _, rec := range splitGLMRecords(content) {
		if !rec.isGLM {
			continue
		}
		if call, ok := parseGLMCall(rec.text); ok {
			calls = append(calls, call)
		}
	}

	return calls
}

// parseGLMCall parses a single GLM tool call record containing a function name
// followed by <arg_key>...</arg_key><arg_value>...</arg_value> pairs (either on
// one line or across separate lines, e.g. inside a <tool_call> wrapper).
func parseGLMCall(call string) (ToolCall, bool) {
	argKeyIdx := strings.Index(call, glmKeyOpen)
	if argKeyIdx == -1 {
		return ToolCall{}, false
	}

	name := strings.TrimSpace(call[:argKeyIdx])
	name = strings.TrimSpace(strings.TrimPrefix(name, "<tool_call>"))
	if name == "" {
		return ToolCall{}, false
	}
	args := make(map[string]string)

	// Parse all <arg_key>...</arg_key><arg_value>...</arg_value> pairs.
	// Each tag is searched after the one before it, so out of order tags cannot panic.
	remaining := call[argKeyIdx:]
	for {
		key, rest, ok := cutBetween(remaining, glmKeyOpen, glmKeyClose)
		if !ok {
			break
		}
		value, rest, ok := cutBetween(rest, glmValueOpen, glmValueClose)
		if !ok {
			break
		}
		args[key] = value
		remaining = rest
	}

	return ToolCall{
		Type: "function",
		Function: ToolFunction{
			Name:      name,
			Arguments: args,
		},
	}, true
}

type glmRecord struct {
	text  string
	isGLM bool
}

func indexLineEnd(s string, start int) int {
	if rel := strings.IndexByte(s[start:], '\n'); rel >= 0 {
		return start + rel
	}
	return len(s)
}

func splitGLMRecords(s string) []glmRecord {
	var records []glmRecord
	pos := 0
	for pos < len(s) {
		lineEnd := indexLineEnd(s, pos)
		line := s[pos:lineEnd]
		argKeyRel := strings.Index(line, glmKeyOpen)
		if argKeyRel == -1 {
			records = append(records, glmRecord{text: line})
		} else {
			recordEnd := scanGLMRecordEnd(s, pos+argKeyRel, lineEnd)
			records = append(records, glmRecord{text: s[pos:recordEnd], isGLM: true})
			lineEnd = recordEnd
		}
		if lineEnd >= len(s) {
			break
		}
		pos = lineEnd + 1
	}
	return records
}

// scanGLMRecordEnd advances across multiline <arg_value> tags and continuation <arg_key> lines.
func scanGLMRecordEnd(s string, cur, recordEnd int) int {
	for {
		keyRel := strings.Index(s[cur:recordEnd], glmKeyOpen)
		if keyRel == -1 {
			if recordEnd >= len(s) {
				return recordEnd
			}
			nextStart := recordEnd + 1
			nextEnd := indexLineEnd(s, nextStart)
			trimmed := strings.TrimLeft(s[nextStart:nextEnd], " \t")
			if !strings.HasPrefix(trimmed, glmKeyOpen) {
				return recordEnd
			}
			cur = nextEnd - len(trimmed)
			recordEnd = nextEnd
			continue
		}

		keyStart := cur + keyRel + len(glmKeyOpen)
		keyCloseRel := strings.Index(s[keyStart:recordEnd], glmKeyClose)
		if keyCloseRel == -1 {
			return recordEnd
		}
		afterKey := keyStart + keyCloseRel + len(glmKeyClose)

		valOpenRel := strings.Index(s[afterKey:recordEnd], glmValueOpen)
		if valOpenRel == -1 {
			if recordEnd >= len(s) {
				return recordEnd
			}
			nextStart := recordEnd + 1
			nextEnd := indexLineEnd(s, nextStart)
			trimmed := strings.TrimLeft(s[nextStart:nextEnd], " \t")
			if !strings.HasPrefix(trimmed, glmValueOpen) {
				return recordEnd
			}
			afterKey = nextEnd - len(trimmed)
			recordEnd = nextEnd
			valOpenRel = 0
		}
		valStart := afterKey + valOpenRel + len(glmValueOpen)

		valCloseRel := strings.Index(s[valStart:], glmValueClose)
		if valCloseRel == -1 {
			return len(s)
		}
		cur = valStart + valCloseRel + len(glmValueClose)
		recordEnd = indexLineEnd(s, cur)
	}
}

// cutBetween returns the text between the first start tag in s and the end tag after it,
// and the rest of s after the end tag.
func cutBetween(s, start, end string) (string, string, bool) {
	_, after, ok := strings.Cut(s, start)
	if !ok {
		return "", "", false
	}
	return strings.Cut(after, end)
}
