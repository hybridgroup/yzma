package message

import (
	"encoding/json"
	"strconv"
	"strings"
)

const gptMessageMarker = "<|message|>"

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

// stripGPTToolCallBlocks removes all .FUNC_NAME <|message|>{...} blocks from s.
func stripGPTToolCallBlocks(s string) string {
	searchFrom := 0
	for searchFrom < len(s) {
		relMsg := strings.Index(s[searchFrom:], gptMessageMarker)
		if relMsg == -1 {
			break
		}
		msgIdx := searchFrom + relMsg

		dotIdx, name := findGPTToolCallDot(s[:msgIdx], searchFrom)
		if dotIdx == -1 || name == "" {
			searchFrom = msgIdx + len(gptMessageMarker)
			continue
		}

		jsonStart := msgIdx + len(gptMessageMarker)
		jsonEnd := findJSONObjectEnd(s[jsonStart:])
		if jsonEnd == -1 {
			s = s[:dotIdx]
			break
		}
		s = s[:dotIdx] + s[jsonStart+jsonEnd:]
		searchFrom = dotIdx
	}
	return s
}

// parseGPTToolCalls parses GPT-model tool calls.
// Format: .FUNC_NAME <|message|>JSON_ARGS
func parseGPTToolCalls(content string) []ToolCall {
	var calls []ToolCall

	remaining := content
	for {
		msgIdx := strings.Index(remaining, gptMessageMarker)
		if msgIdx == -1 {
			break
		}

		dotIdx, name := findGPTToolCallDot(remaining[:msgIdx], 0)
		// Move past <|message|> to get the JSON.
		jsonStart := msgIdx + len(gptMessageMarker)
		remaining = remaining[jsonStart:]

		if dotIdx == -1 || name == "" {
			continue
		}

		jsonEnd := findJSONObjectEnd(remaining)
		var argsJSON string
		switch {
		case jsonEnd == -1:
			argsJSON = remaining
			remaining = ""
		default:
			argsJSON = remaining[:jsonEnd]
			remaining = remaining[jsonEnd:]
		}

		var rawArgs map[string]any
		args := make(map[string]string)
		if err := json.Unmarshal([]byte(argsJSON), &rawArgs); err == nil {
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
				Name:      name,
				Arguments: args,
			},
		})

		if remaining == "" {
			break
		}
	}

	return calls
}
