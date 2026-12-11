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

// indexNextMistralMarkerOutsideString returns the earliest byte offset of
// [TOOL_CALLS] or [/TOOL_CALLS] in s that does not appear inside a JSON string
// literal, or -1 if none is found. s must start at the opening '{' of a JSON object.
func indexNextMistralMarkerOutsideString(s string) int {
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
		if c == '"' {
			inString = true
			continue
		}
		if strings.HasPrefix(s[i:], mistralToolCallsOpen) || strings.HasPrefix(s[i:], mistralToolCallsClose) {
			return i
		}
	}
	return -1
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
	endIdx := findJSONObjectEnd(s[jsonStart:])
	if endIdx == -1 {
		if relMarker := indexNextMistralMarkerOutsideString(s[jsonStart:]); relMarker != -1 {
			end := jsonStart + relMarker
			complete := false
			if strings.HasPrefix(s[end:], mistralToolCallsClose) {
				end += len(mistralToolCallsClose)
				complete = true
			}
			return mistralSpan{
				start:    start,
				end:      end,
				name:     name,
				argsJSON: s[jsonStart : jsonStart+relMarker],
				hasCall:  true,
				complete: complete,
			}, true
		}
		return mistralSpan{
			start:    start,
			end:      len(s),
			name:     name,
			argsJSON: s[jsonStart:],
			hasCall:  true,
		}, true
	}

	end := jsonStart + endIdx
	tail := s[end:]
	if trimmed := strings.TrimLeft(tail, " \t\r\n"); strings.HasPrefix(trimmed, mistralToolCallsClose) {
		end += (len(tail) - len(trimmed)) + len(mistralToolCallsClose)
	}

	return mistralSpan{
		start:    start,
		end:      end,
		name:     name,
		argsJSON: s[jsonStart : jsonStart+endIdx],
		hasCall:  true,
		complete: true,
	}, true
}

// lastMistralToolCallEnd returns the byte offset immediately after the last
// complete Mistral tool call block in s, or -1 if none is present.
func lastMistralToolCallEnd(s string) int {
	lastEnd := -1
	offset := 0
	for {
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
	for {
		sp, ok := scanMistralSpan(s)
		if !ok {
			break
		}
		s = s[:sp.start] + s[sp.end:]
	}
	return s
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
