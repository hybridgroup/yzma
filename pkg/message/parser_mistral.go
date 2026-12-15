package message

import (
	"encoding/json"
	"strconv"
	"strings"
)

const (
	mistralToolCallsOpen  = "[TOOL_CALLS]"
	mistralToolCallsClose = "[/TOOL_CALLS]"
	mistralArgsMarker     = "[ARGS]"
)

// mistralSpan describes one [TOOL_CALLS]… block scanned from s.
type mistralSpan struct {
	start    int
	end      int
	name     string
	argsJSON string
	hasCall  bool
	complete bool
}

// indexNextMistralMarker returns the earliest byte offset of [TOOL_CALLS] or
// [/TOOL_CALLS] in s, or -1 if neither appears.
func indexNextMistralMarker(s string) int {
	openIdx := strings.Index(s, mistralToolCallsOpen)
	closeIdx := strings.Index(s, mistralToolCallsClose)
	switch {
	case openIdx == -1:
		return closeIdx
	case closeIdx == -1:
		return openIdx
	case openIdx < closeIdx:
		return openIdx
	default:
		return closeIdx
	}
}

func isMistralMarkerAt(s string, i int) bool {
	return s[i] == '[' && (strings.HasPrefix(s[i:], mistralToolCallsOpen) || strings.HasPrefix(s[i:], mistralToolCallsClose))
}

// scanMistralJSONArgs scans a Mistral JSON argument object starting at '{'.
// On unclosed strings or malformed JSON spanning a marker, it falls back to the first marker.
func scanMistralJSONArgs(rest string) (end int, complete bool) {
	depth := 0
	inString := false
	firstMarker := -1
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if inString {
			if c == '\\' {
				i++
				if i >= len(rest) {
					break
				}
				continue
			}
			if c == '"' {
				inString = false
				if firstMarker != -1 {
					j := i + 1
					for j < len(rest) && isASCIIWhitespace(rest[j]) {
						j++
					}
					if j < len(rest) && !isMistralMarkerAt(rest, j) {
						switch rest[j] {
						case ':', ',', '}', ']':
						default:
							return firstMarker, false
						}
					}
				}
				continue
			}
			if firstMarker == -1 && isMistralMarkerAt(rest, i) {
				firstMarker = i
			}
			continue
		}
		if c == '"' {
			inString = true
			continue
		}
		if isMistralMarkerAt(rest, i) {
			if firstMarker == -1 || json.Valid([]byte(repairJSON(rest[:i]))) {
				return i, false
			}
			return firstMarker, false
		}
		switch c {
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
				if depth == 0 {
					if firstMarker == -1 || json.Valid([]byte(rest[:i+1])) {
						return i + 1, true
					}
					return firstMarker, false
				}
			}
		}
	}
	if firstMarker != -1 && (inString || !json.Valid([]byte(repairJSON(rest)))) {
		return firstMarker, false
	}
	return len(rest), false
}

// scanMistralSpan locates the next [TOOL_CALLS] block in s and computes its
// bounded span so orphan markers, missing/truncated JSON arguments, and
// optional [/TOOL_CALLS] closing tags are handled consistently across parsing,
// markup stripping, and TextAfterToolCalls.
func scanMistralSpan(s string) (mistralSpan, bool) {
	start := strings.Index(s, mistralToolCallsOpen)
	if start == -1 {
		return mistralSpan{}, false
	}

	afterStart := start + len(mistralToolCallsOpen)
	argsRel := strings.Index(s[afterStart:], mistralArgsMarker)
	if argsRel == -1 {
		if closeRel := strings.Index(s[afterStart:], mistralToolCallsClose); closeRel != -1 {
			return mistralSpan{
				start: start,
				end:   afterStart + closeRel + len(mistralToolCallsClose),
			}, true
		}
		return mistralSpan{start: start, end: len(s)}, true
	}

	// If another Mistral marker appears before [ARGS], this [TOOL_CALLS] is an
	// orphan prefix; stop at that marker instead of absorbing the next call's name.
	between := s[afterStart : afterStart+argsRel]
	if nextMarker := indexNextMistralMarker(between); nextMarker != -1 {
		end := afterStart + nextMarker
		if strings.HasPrefix(between[nextMarker:], mistralToolCallsClose) {
			end += len(mistralToolCallsClose)
		}
		return mistralSpan{start: start, end: end}, true
	}

	name := strings.TrimSpace(between)
	argsPos := afterStart + argsRel + len(mistralArgsMarker)
	argsContent := s[argsPos:]

	openBrace := strings.IndexByte(argsContent, '{')
	prefix := argsContent
	if openBrace != -1 {
		prefix = argsContent[:openBrace]
	}
	if nextMarker := indexNextMistralMarker(prefix); nextMarker != -1 {
		end := argsPos + nextMarker
		complete := false
		if strings.HasPrefix(argsContent[nextMarker:], mistralToolCallsClose) {
			end += len(mistralToolCallsClose)
			complete = true
		}
		return mistralSpan{
			start:    start,
			end:      end,
			name:     name,
			argsJSON: argsContent[:nextMarker],
			hasCall:  true,
			complete: complete,
		}, true
	}

	if openBrace == -1 {
		return mistralSpan{
			start:    start,
			end:      len(s),
			name:     name,
			argsJSON: argsContent,
			hasCall:  true,
		}, true
	}

	jsonStart := argsPos + openBrace
	endIdx, complete := scanMistralJSONArgs(s[jsonStart:])
	end := jsonStart + endIdx
	if complete {
		tail := s[end:]
		if trimmed := strings.TrimLeft(tail, " \t\r\n"); strings.HasPrefix(trimmed, mistralToolCallsClose) {
			end += (len(tail) - len(trimmed)) + len(mistralToolCallsClose)
		}
	} else if strings.HasPrefix(s[end:], mistralToolCallsClose) {
		end += len(mistralToolCallsClose)
		complete = true
	}

	return mistralSpan{
		start:    start,
		end:      end,
		name:     name,
		argsJSON: s[jsonStart : jsonStart+endIdx],
		hasCall:  true,
		complete: complete,
	}, true
}

// lastMistralToolCallEnd returns the byte offset immediately after the last
// complete Mistral tool call block in s, or -1 if none is present.
func lastMistralToolCallEnd(s string) int {
	lastEnd := -1
	offset := 0
	for offset < len(s) {
		sp, ok := scanMistralSpan(s[offset:])
		if !ok {
			break
		}
		if sp.hasCall && sp.name != "" && sp.complete {
			lastEnd = offset + sp.end
		}
		offset += sp.end
	}
	return lastEnd
}

// stripMistralToolCallBlocks removes all [TOOL_CALLS]…[ARGS]{…} blocks (and
// any trailing [/TOOL_CALLS] closing markers) from s.
func stripMistralToolCallBlocks(s string) string {
	var b strings.Builder
	offset := 0
	for offset < len(s) {
		sp, ok := scanMistralSpan(s[offset:])
		if !ok {
			if offset == 0 {
				return s
			}
			b.WriteString(s[offset:])
			break
		}
		b.WriteString(s[offset : offset+sp.start])
		offset += sp.end
	}
	return b.String()
}

// parseMistralToolCalls parses Mistral/Devstral style tool calls.
// Format: [TOOL_CALLS]get_weather[ARGS]{"location": "NYC"}
func parseMistralToolCalls(content string) []ToolCall {
	var calls []ToolCall

	remaining := content
	for {
		sp, ok := scanMistralSpan(remaining)
		if !ok {
			break
		}
		remaining = remaining[sp.end:]

		if !sp.hasCall || sp.name == "" {
			continue
		}

		argsJSON := strings.TrimSpace(sp.argsJSON)
		var rawArgs map[string]any
		args := make(map[string]string)
		err := json.Unmarshal([]byte(argsJSON), &rawArgs)
		if err != nil {
			if repaired := repairJSON(argsJSON); repaired != argsJSON {
				err = json.Unmarshal([]byte(repaired), &rawArgs)
			}
		}
		if err == nil {
			for k, v := range rawArgs {
				switch val := v.(type) {
				case string:
					args[k] = val
				case float64:
					args[k] = strconv.FormatFloat(val, 'f', -1, 64)
				case bool:
					args[k] = strconv.FormatBool(val)
				default:
					if b, err := json.Marshal(v); err == nil {
						args[k] = string(b)
					}
				}
			}
		}

		calls = append(calls, ToolCall{
			Type: "function",
			Function: ToolFunction{
				Name:      sp.name,
				Arguments: args,
			},
		})
	}

	return calls
}

// findJSONObjectEnd returns the index one past the closing brace of the first
// complete JSON object in s, or -1 if no complete object is found.
func findJSONObjectEnd(s string) int {
	depth := 0
	inString := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inString {
			if c == '\\' {
				i++ // skip escaped character
			} else if c == '"' {
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			if depth > 0 {
				inString = true
			}
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
				if depth == 0 {
					return i + 1
				}
			}
		}
	}
	return -1
}
