package message

import (
	"encoding/json"
	"strconv"
	"strings"
)

const gptMessageMarker = "<|message|>"

// A bare "call:" in prose is not a Gemma call until its opening brace.
func hasLeadingGPTCall(s string) bool {
	_, _, jsonStart := findGPTCallHeader(s)
	if jsonStart < 0 {
		return false
	}
	for _, opener := range []string{
		"{", "<tool_call>", "<|tool_call>", "<function=", "<arg_key>",
		"[TOOL_CALLS]", lfmToolCallStart, olalaToolsChannel, olalaToolCalls,
	} {
		if strings.Contains(s[:jsonStart], opener) {
			return false
		}
	}
	return true
}

// findGPTToolCallDot locates the ".FUNC_NAME" prefix immediately preceding a
// <|message|> marker within before[minIdx:]. Scanning backwards from the marker
// avoids mistaking earlier sentence periods or decimal numbers in prose for a
// tool call prefix.
func findGPTToolCallDot(before string, minIdx int) (int, string) {
	segment := before[minIdx:]
	relDot := strings.LastIndex(segment, ".")
	if relDot == -1 {
		return -1, ""
	}
	afterDot := segment[relDot+1:]
	name := afterDot
	rest := ""
	if ws := strings.IndexAny(afterDot, " \t\r\n"); ws != -1 {
		name = afterDot[:ws]
		rest = strings.TrimSpace(afterDot[ws:])
	}
	if name == "" {
		return -1, ""
	}
	if rest != "" && !strings.HasPrefix(rest, "<|") {
		return -1, ""
	}
	return minIdx + relDot, name
}

type gptSpan struct {
	start    int
	end      int
	name     string
	argsJSON string
	complete bool
}

// leadingJSONObjectOffset returns the offset of the opening '{' after optional
// whitespace, or -1 if the payload does not begin with a JSON object.
func leadingJSONObjectOffset(s string) int {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\r', '\n':
			continue
		case '{':
			return i
		default:
			return -1
		}
	}
	return -1
}

func nextGPTMarkerAt(rest string, i, minDot int) int {
	if rest[i] != '<' || !strings.HasPrefix(rest[i:], gptMessageMarker) {
		return -1
	}
	afterMarker := i + len(gptMessageMarker)
	if leadingJSONObjectOffset(rest[afterMarker:]) == -1 {
		return -1
	}
	dotIdx, name := findGPTToolCallDot(rest[:i], minDot)
	if dotIdx == -1 || name == "" {
		return -1
	}
	return dotIdx
}

// isGPTToolCallStartAt reports whether rest[j:] begins directly with a GPT
// tool call (".FUNC_NAME ...<|message|>{...}"), mirroring isMistralMarkerAt so
// truncated valid JSON ending with a string before the next call is preserved.
func isGPTToolCallStartAt(rest string, j int) bool {
	if j >= len(rest) || rest[j] != '.' {
		return false
	}
	rel := strings.Index(rest[j:], gptMessageMarker)
	if rel <= 1 {
		return false
	}
	return nextGPTMarkerAt(rest, j+rel, j) == j
}

// scanGPTJSONArgs scans a GPT JSON argument object starting at '{'.
// On unclosed strings or malformed JSON spanning another call, it falls back to the next call.
func scanGPTJSONArgs(rest string) (end int, complete bool) {
	depth := 0
	inString := false
	lastStringEnd := 0
	firstDot := -1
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
				lastStringEnd = i + 1
				if firstDot != -1 {
					j := i + 1
					for j < len(rest) && isASCIIWhitespace(rest[j]) {
						j++
					}
					if j < len(rest) && !isGPTToolCallStartAt(rest, j) {
						switch rest[j] {
						case ':', ',', '}', ']':
						default:
							return firstDot, false
						}
					}
				}
				continue
			}
			if firstDot == -1 {
				if dotIdx := nextGPTMarkerAt(rest, i, lastStringEnd); dotIdx != -1 {
					firstDot = dotIdx
				}
			}
			continue
		}
		if c == '"' {
			inString = true
			continue
		}
		if dotIdx := nextGPTMarkerAt(rest, i, lastStringEnd); dotIdx != -1 {
			if firstDot == -1 || json.Valid([]byte(repairJSON(rest[:dotIdx]))) {
				return dotIdx, false
			}
			return firstDot, false
		}
		switch c {
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
				if depth == 0 {
					if firstDot == -1 || json.Valid([]byte(rest[:i+1])) {
						return i + 1, true
					}
					return firstDot, false
				}
			}
		}
	}
	if firstDot != -1 && (inString || !json.Valid([]byte(repairJSON(rest)))) {
		return firstDot, false
	}
	return len(rest), false
}

// Skip non-call messages, such as a leading analysis channel.
func findGPTCallHeader(s string) (dot int, name string, jsonStart int) {
	searchFrom := 0
	for searchFrom < len(s) {
		relMsg := strings.Index(s[searchFrom:], gptMessageMarker)
		if relMsg == -1 {
			break
		}
		msgIdx := searchFrom + relMsg
		afterMarker := msgIdx + len(gptMessageMarker)

		dotIdx, name := findGPTToolCallDot(s[:msgIdx], searchFrom)
		if dotIdx == -1 || name == "" {
			searchFrom = afterMarker
			continue
		}

		wsOff := leadingJSONObjectOffset(s[afterMarker:])
		if wsOff == -1 {
			searchFrom = afterMarker
			continue
		}

		return dotIdx, name, afterMarker + wsOff
	}
	return -1, "", -1
}

// scanGPTSpan locates the next GPT tool call block in s and computes its span
// across parsing, markup stripping, and TextAfterToolCalls.
func scanGPTSpan(s string) (gptSpan, bool) {
	dotIdx, name, jsonStart := findGPTCallHeader(s)
	if jsonStart < 0 {
		return gptSpan{}, false
	}
	endIdx, complete := scanGPTJSONArgs(s[jsonStart:])
	return gptSpan{
		start:    dotIdx,
		end:      jsonStart + endIdx,
		name:     name,
		argsJSON: s[jsonStart : jsonStart+endIdx],
		complete: complete,
	}, true
}

// lastGPTToolCallEnd returns the byte offset after the last complete GPT tool
// call block in s, or -1 if none is present.
func lastGPTToolCallEnd(s string) int {
	lastEnd := -1
	offset := 0
	for offset < len(s) {
		sp, ok := scanGPTSpan(s[offset:])
		if !ok {
			break
		}
		if sp.complete {
			lastEnd = offset + sp.end
		}
		offset += sp.end
	}
	return lastEnd
}

// stripGPTToolCallBlocks removes all .FUNC_NAME <|message|>{...} blocks from s.
func stripGPTToolCallBlocks(s string) string {
	var b strings.Builder
	offset := 0
	for offset < len(s) {
		sp, ok := scanGPTSpan(s[offset:])
		if !ok {
			b.WriteString(s[offset:])
			break
		}
		b.WriteString(s[offset : offset+sp.start])
		offset += sp.end
	}
	return b.String()
}

// parseGPTToolCalls parses GPT-model tool calls.
// Format: .FUNC_NAME <|message|>JSON_ARGS
func parseGPTToolCalls(content string) []ToolCall {
	var calls []ToolCall

	remaining := content
	for len(remaining) > 0 {
		sp, ok := scanGPTSpan(remaining)
		if !ok {
			break
		}
		remaining = remaining[sp.end:]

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
