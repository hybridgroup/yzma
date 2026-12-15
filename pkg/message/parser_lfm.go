package message

import (
	"encoding/json"
	"strings"
)

const (
	lfmToolCallStart = "<|tool_call_start|>"
	lfmToolCallEnd   = "<|tool_call_end|>"
)

// lfmToolCallBlocks returns the content of each <|tool_call_start|>…<|tool_call_end|> block.
// An unclosed block ends before the next <|tool_call_start|> or runs to the end of s.
func lfmToolCallBlocks(s string) []string {
	var blocks []string
	for {
		start := strings.Index(s, lfmToolCallStart)
		if start == -1 {
			return blocks
		}
		rest := s[start+len(lfmToolCallStart):]
		end, next, closed := scanLFMToolCallBlock(rest)
		blocks = append(blocks, strings.TrimSpace(rest[:end]))
		if !closed {
			return blocks
		}
		s = rest[next:]
	}
}

// stripLFMToolCallBlocks removes all <|tool_call_start|>…<|tool_call_end|> blocks from s.
func stripLFMToolCallBlocks(s string) string {
	var b strings.Builder
	for {
		start := strings.Index(s, lfmToolCallStart)
		if start == -1 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:start])
		rest := s[start+len(lfmToolCallStart):]
		_, next, closed := scanLFMToolCallBlock(rest)
		if !closed {
			return b.String()
		}
		s = rest[next:]
	}
}

func isLFMJSONBlock(s string) bool {
	s = strings.TrimLeft(s, " \t\r\n")
	return strings.HasPrefix(s, "{") ||
		(strings.HasPrefix(s, "[") && strings.HasPrefix(strings.TrimLeft(s[1:], " \t\r\n"), "{"))
}

// scanLFMToolCallBlock finds the end of one LFM block starting right after <|tool_call_start|>.
// It skips markers inside valid string literals and falls back to plain marker search if a string
// is unclosed or malformed.
func scanLFMToolCallBlock(s string) (end, next int, closed bool) {
	if isLFMJSONBlock(s) {
		return scanLFMJSONBlock(s)
	}
	return scanLFMPythonBlock(s)
}

func scanLFMJSONBlock(s string) (end, next int, closed bool) {
	jsonStart := 0
	for jsonStart < len(s) && isASCIIWhitespace(s[jsonStart]) {
		jsonStart++
	}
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
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth == 0 {
				raw := strings.TrimSpace(s[jsonStart : i+1])
				if !json.Valid([]byte(raw)) {
					return fallbackLFMBlockBoundary(s)
				}
				afterJSON := i + 1
				endRel := strings.Index(s[afterJSON:], lfmToolCallEnd)
				startRel := strings.Index(s[afterJSON:], lfmToolCallStart)
				if endRel >= 0 && (startRel < 0 || endRel < startRel) {
					endPos := afterJSON + endRel
					return endPos, endPos + len(lfmToolCallEnd), true
				}
				if startRel >= 0 {
					endPos := afterJSON + startRel
					return endPos, endPos, true
				}
				return len(s), len(s), false
			}
		case '<':
			if strings.HasPrefix(s[i:], lfmToolCallEnd) {
				raw := strings.TrimSpace(s[jsonStart:i])
				if json.Valid([]byte(repairJSON(raw))) {
					return i, i + len(lfmToolCallEnd), true
				}
				return fallbackLFMBlockBoundary(s)
			}
			if strings.HasPrefix(s[i:], lfmToolCallStart) {
				raw := strings.TrimSpace(s[jsonStart:i])
				if json.Valid([]byte(repairJSON(raw))) {
					return i, i, true
				}
				return fallbackLFMBlockBoundary(s)
			}
		}
	}
	if !inString {
		raw := strings.TrimSpace(s[jsonStart:])
		if json.Valid([]byte(repairJSON(raw))) {
			return len(s), len(s), false
		}
	}
	return fallbackLFMBlockBoundary(s)
}

func scanLFMPythonBlock(s string) (end, next int, closed bool) {
	var stack []byte
	sawTagInString := false
	for i := 0; i < len(s); {
		c := s[i]
		if c == '"' || c == '\'' {
			n, ok := scanPythonString(s[i:])
			if !ok {
				return fallbackLFMBlockBoundary(s)
			}
			lit := s[i : i+n]
			if strings.Contains(lit, lfmToolCallEnd) || strings.Contains(lit, lfmToolCallStart) {
				sawTagInString = true
			}
			if !isValidAfterLFMPythonString(s[i+n:]) {
				return fallbackLFMBlockBoundary(s)
			}
			i += n
			continue
		}
		switch c {
		case '(', '[', '{':
			stack = append(stack, c)
			i++
		case ')', ']', '}':
			if len(stack) == 0 || !matchesPythonDelimiter(stack[len(stack)-1], c) {
				if sawTagInString {
					return fallbackLFMBlockBoundary(s)
				}
				i++
				continue
			}
			stack = stack[:len(stack)-1]
			i++
		case '<':
			if strings.HasPrefix(s[i:], lfmToolCallEnd) {
				if sawTagInString && len(stack) != 0 {
					return fallbackLFMBlockBoundary(s)
				}
				return i, i + len(lfmToolCallEnd), true
			}
			if strings.HasPrefix(s[i:], lfmToolCallStart) {
				if sawTagInString && len(stack) != 0 {
					return fallbackLFMBlockBoundary(s)
				}
				return i, i, true
			}
			i++
		default:
			i++
		}
	}
	if sawTagInString && len(stack) != 0 {
		return fallbackLFMBlockBoundary(s)
	}
	return len(s), len(s), false
}

func fallbackLFMBlockBoundary(s string) (end, next int, closed bool) {
	endIdx := strings.Index(s, lfmToolCallEnd)
	startIdx := strings.Index(s, lfmToolCallStart)
	if endIdx >= 0 && (startIdx < 0 || endIdx < startIdx) {
		return endIdx, endIdx + len(lfmToolCallEnd), true
	}
	if startIdx >= 0 {
		return startIdx, startIdx, true
	}
	return len(s), len(s), false
}

func isValidAfterLFMPythonString(s string) bool {
	s = strings.TrimLeft(s, " \t\r\n")
	if s == "" {
		return true
	}
	switch s[0] {
	case ',', ')', ']', '}', ':':
		return true
	case '<':
		return strings.HasPrefix(s, lfmToolCallEnd) || strings.HasPrefix(s, lfmToolCallStart)
	default:
		return false
	}
}

func matchesPythonDelimiter(open, close byte) bool {
	return (open == '(' && close == ')') ||
		(open == '[' && close == ']') ||
		(open == '{' && close == '}')
}

// parseLFMToolCalls parses LFM2 tool calls in the default Python list form or in JSON.
// <|tool_call_start|>[get_weather(location="NYC")]<|tool_call_end|>
func parseLFMToolCalls(content string) []ToolCall {
	var calls []ToolCall
	for _, block := range lfmToolCallBlocks(content) {
		if isLFMJSONBlock(block) {
			calls = append(calls, parseLFMJSONToolCalls(block)...)
			continue
		}
		calls = append(calls, parseLFMPythonToolCalls(block)...)
	}
	return calls
}

// parseLFMJSONToolCalls parses the JSON form LFM2 uses when asked for JSON tool calls.
func parseLFMJSONToolCalls(block string) []ToolCall {
	objects := []json.RawMessage{json.RawMessage(block)}
	if strings.HasPrefix(block, "[") {
		objects = nil
		if err := json.Unmarshal([]byte(block), &objects); err != nil {
			repaired := repairJSON(block)
			if repaired == block || json.Unmarshal([]byte(repaired), &objects) != nil {
				return nil
			}
		}
	}
	var calls []ToolCall
	for _, obj := range objects {
		if call := parseOneStandardToolCall(string(obj)); call != nil {
			calls = append(calls, *call)
		}
	}
	return calls
}

// parseLFMPythonToolCalls parses a list such as [a(x="1", y=2), b()].
func parseLFMPythonToolCalls(block string) []ToolCall {
	s := stripOuterLFMBrackets(strings.TrimSpace(block))

	var calls []ToolCall
	for {
		s = strings.TrimLeft(s, " \t\r\n,")
		open := strings.Index(s, "(")
		if open == -1 {
			return calls
		}
		name := strings.TrimSpace(s[:open])
		args, rest := parsePythonArgs(s[open+1:])
		if name != "" {
			calls = append(calls, ToolCall{
				Type: "function",
				Function: ToolFunction{
					Name:      name,
					Arguments: args,
				},
			})
		}
		s = rest
	}
}

// parsePythonArgs parses key=value pairs up to the closing paren and returns the text after it.
func parsePythonArgs(s string) (map[string]string, string) {
	args := make(map[string]string)
	for {
		s = strings.TrimLeft(s, " \t\r\n,")
		if s == "" {
			return args, ""
		}
		if s[0] == ')' {
			return args, s[1:]
		}
		sepIdx, sep := findPythonArgSeparator(s)
		if sepIdx == -1 {
			return args, ""
		}
		if sep == ')' {
			return args, s[sepIdx+1:]
		}
		if sep == ',' {
			s = s[sepIdx+1:]
			continue
		}
		key := strings.TrimSpace(s[:sepIdx])
		valInput := strings.TrimLeft(s[sepIdx+1:], " \t\r\n")
		value, n := parsePythonValue(valInput)
		if key != "" {
			args[key] = value
		}
		s = valInput[n:]
	}
}

// findPythonArgSeparator scans s for the next top-level '=', ',', or ')'
// outside quoted strings and nested (), [], or {} literals.
func findPythonArgSeparator(s string) (int, byte) {
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' || c == '\'' {
			_, n := parsePythonString(s[i:])
			i += n - 1
			continue
		}
		switch c {
		case '(', '[', '{':
			depth++
		case ']', '}':
			if depth > 0 {
				depth--
			}
		case ')':
			if depth == 0 {
				return i, ')'
			}
			depth--
		case '=', ',':
			if depth == 0 {
				return i, c
			}
		}
	}
	return -1, 0
}

// parsePythonValue reads one Python literal from the start of s and returns it as a string
// along with the number of bytes it used.
func parsePythonValue(s string) (string, int) {
	if s == "" {
		return "", 0
	}
	switch s[0] {
	case '"', '\'':
		return parsePythonString(s)
	case '[', '{', '(':
		depth := 0
		for i := 0; i < len(s); i++ {
			c := s[i]
			if c == '"' || c == '\'' {
				_, n := parsePythonString(s[i:])
				i += n - 1
				continue
			}
			switch c {
			case '[', '{', '(':
				depth++
			case ']', '}', ')':
				depth--
			}
			if depth == 0 {
				return s[:i+1], i + 1
			}
		}
		return s, len(s)
	}
	n := strings.IndexAny(s, ",)")
	if n == -1 {
		n = len(s)
	}
	v := strings.TrimSpace(s[:n])
	switch v {
	case "True":
		v = "true"
	case "False":
		v = "false"
	case "None":
		v = "null"
	}
	return v, n
}

// stripOuterLFMBrackets removes an outer '[' and its matching trailing ']' when closed.
// A trailing ']' belonging to a nested list inside a truncated call is preserved.
func stripOuterLFMBrackets(s string) string {
	if !strings.HasPrefix(s, "[") {
		return s
	}
	depth := 1
	for i := 1; i < len(s); {
		c := s[i]
		if c == '"' || c == '\'' {
			n, ok := scanPythonString(s[i:])
			if !ok {
				return s[1:]
			}
			i += n
			continue
		}
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth == 0 {
				if c == ']' && i == len(s)-1 {
					return s[1:i]
				}
				return s[1:]
			}
		}
		i++
	}
	return s[1:]
}

// scanPythonString scans a single-, double-, or triple-quoted Python string starting at s[0].
// It returns the number of bytes consumed and whether the closing delimiter was found.
func scanPythonString(s string) (int, bool) {
	quote := s[0]
	triple := len(s) >= 3 && s[1] == quote && s[2] == quote
	start := 1
	if triple {
		start = 3
	}
	for i := start; i < len(s); i++ {
		c := s[i]
		switch {
		case !triple && c == quote:
			return i + 1, true
		case triple && c == quote && i+2 < len(s) && s[i+1] == quote && s[i+2] == quote:
			return i + 3, true
		case c == '\\':
			i++
		}
	}
	return len(s), false
}

// parsePythonString reads a single-, double-, or triple-quoted Python string from the start of s.
func parsePythonString(s string) (string, int) {
	quote := s[0]
	triple := len(s) >= 3 && s[1] == quote && s[2] == quote
	start := 1
	if triple {
		start = 3
	}
	var b strings.Builder
	for i := start; i < len(s); i++ {
		c := s[i]
		switch {
		case !triple && c == quote:
			return b.String(), i + 1
		case triple && c == quote && i+2 < len(s) && s[i+1] == quote && s[i+2] == quote:
			return b.String(), i + 3
		case c == '\\' && i+1 < len(s):
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(s[i])
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), len(s)
}
