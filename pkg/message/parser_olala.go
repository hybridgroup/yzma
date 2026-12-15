package message

import (
	"encoding/json"
	"strings"
)

const (
	olalaChannelStart = "<|channel_start|>"
	olalaChannelEnd   = "<|channel_end|>"
	olalaContent      = "<|content|>"
	olalaToolCalls    = "<toolcalls>"
	olalaToolCallsEnd = "</toolcalls>"
	olalaCallOpen     = "<call"
	olalaCallClose    = "</call>"
	olalaNameOpen     = "<name>"
	olalaNameClose    = "</name>"
	olalaArgsOpen     = "<arguments>"
	olalaArgsClose    = "</arguments>"
	olalaToolsChannel = olalaChannelStart + "tools" + olalaContent
)

// olalaSegment is one <|channel_start|>name<|content|>text<|channel_end|> block,
// or text outside any channel when channel is false.
type olalaSegment struct {
	channel bool
	name    string
	text    string
}

// olalaSegments splits an Olala turn into channels and the text around them, in order.
// Text before an orphan <|channel_end|> belongs to the analysis channel the prompt opened.
func olalaSegments(s string) []olalaSegment {
	var segs []olalaSegment
	if end := strings.Index(s, olalaChannelEnd); end >= 0 {
		if start := strings.Index(s, olalaChannelStart); start < 0 || start > end {
			segs = append(segs, olalaSegment{channel: true, name: "analysis", text: s[:end]})
			s = s[end+len(olalaChannelEnd):]
		}
	}
	for {
		before, rest, ok := strings.Cut(s, olalaChannelStart)
		if before != "" {
			segs = append(segs, olalaSegment{text: before})
		}
		if !ok {
			return segs
		}
		block, after, closed := strings.Cut(rest, olalaChannelEnd)
		seg := olalaSegment{channel: true}
		if name, body, hasContent := strings.Cut(block, olalaContent); hasContent {
			seg.name = name
			seg.text = body
		} else {
			seg.text = block
		}
		segs = append(segs, seg)
		if !closed {
			return segs
		}
		s = after
	}
}

// stripOlalaChannels keeps the text of the final channel and drops the analysis and tools channels.
// Without channel markers it strips bare <toolcalls> blocks.
func stripOlalaChannels(s string) string {
	if !strings.Contains(s, olalaChannelStart) && !strings.Contains(s, olalaChannelEnd) {
		return stripOlalaToolCallBlocks(s)
	}
	var b strings.Builder
	for _, seg := range olalaSegments(s) {
		if !seg.channel || seg.name == "final" {
			b.WriteString(seg.text)
		}
	}
	return b.String()
}

func stripOlalaToolCallBlocks(s string) string {
	var b strings.Builder
	for {
		start := strings.Index(s, olalaToolCalls)
		if start == -1 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:start])
		rest := s[start+len(olalaToolCalls):]
		_, end, closed := scanOlalaToolCallBlock(rest)
		if !closed {
			return b.String()
		}
		s = rest[end:]
	}
}

// parseOlalaToolCalls parses the calls of the Olala tools channel.
// Tool markup in the final channel is content, so only the tools channel is read when there are channels.
func parseOlalaToolCalls(response string) []ToolCall {
	if strings.Contains(response, olalaChannelStart) || strings.Contains(response, olalaChannelEnd) {
		var calls []ToolCall
		for _, seg := range olalaSegments(response) {
			if seg.channel && seg.name == "tools" {
				calls = append(calls, parseOlalaCalls(seg.text)...)
			}
		}
		return calls
	}
	return parseOlalaCalls(response)
}

// parseOlalaCalls parses the <call> elements of all <toolcalls> blocks.
func parseOlalaCalls(s string) []ToolCall {
	var calls []ToolCall
	for {
		_, rest, ok := strings.Cut(s, olalaToolCalls)
		if !ok {
			return calls
		}
		blockCalls, end, closed := scanOlalaToolCallBlock(rest)
		calls = append(calls, blockCalls...)
		if !closed {
			return calls
		}
		s = rest[end:]
	}
}

func scanOlalaToolCallBlock(s string) ([]ToolCall, int, bool) {
	var calls []ToolCall
	pos := 0
	for pos < len(s) {
		closeRel := strings.Index(s[pos:], olalaToolCallsEnd)
		callStartRel, callBodyRel := findOlalaCallOpen(s[pos:])
		if closeRel >= 0 && (callStartRel < 0 || closeRel < callStartRel) {
			return calls, pos + closeRel + len(olalaToolCallsEnd), true
		}
		if callStartRel < 0 {
			return calls, len(s), false
		}
		bodyPos := pos + callBodyRel
		call, ok, consumed := parseOlalaCall(s[bodyPos:])
		if ok {
			calls = append(calls, call)
		}
		pos = bodyPos + consumed
	}
	return calls, len(s), false
}

type olalaToken int

const (
	olalaTokNone olalaToken = iota
	olalaTokCallClose
	olalaTokBlockClose
	olalaTokCallOpen
	olalaTokNameOpen
	olalaTokArgsOpen
)

func parseOlalaCall(s string) (ToolCall, bool, int) {
	var name string
	hasName := false
	args := map[string]string{}
	hasArgs := false
	pos := 0

loop:
	for pos < len(s) {
		kind, rel := nextOlalaCallToken(s[pos:])
		if kind == olalaTokNone {
			pos = len(s)
			break
		}
		switch kind {
		case olalaTokCallClose:
			pos += rel + len(olalaCallClose)
			break loop
		case olalaTokBlockClose, olalaTokCallOpen:
			pos += rel
			break loop
		case olalaTokNameOpen:
			nameStart := pos + rel + len(olalaNameOpen)
			closeRel := strings.Index(s[nameStart:], olalaNameClose)
			_, nextTok := nextOlalaCallToken(s[nameStart:])
			if closeRel >= 0 && (nextTok < 0 || closeRel < nextTok) {
				if !hasName {
					if trimmed := strings.TrimSpace(s[nameStart : nameStart+closeRel]); trimmed != "" {
						name = trimmed
						hasName = true
					}
				}
				pos = nameStart + closeRel + len(olalaNameClose)
			} else if nextTok >= 0 {
				pos = nameStart + nextTok
			} else {
				pos = len(s)
			}
		case olalaTokArgsOpen:
			raw, nextPos := scanOlalaArguments(s, pos+rel+len(olalaArgsOpen))
			if !hasArgs {
				args = unmarshalJSONArgs(json.RawMessage(repairJSON(raw)))
				hasArgs = true
			}
			pos = nextPos
		}
	}

	if !hasName {
		return ToolCall{}, false, pos
	}
	return ToolCall{
		Type:     "function",
		Function: ToolFunction{Name: name, Arguments: args},
	}, true, pos
}

func nextOlalaCallToken(s string) (olalaToken, int) {
	bestKind := olalaTokNone
	bestIdx := len(s)
	check := func(kind olalaToken, idx int) {
		if idx >= 0 && idx < bestIdx {
			bestKind = kind
			bestIdx = idx
		}
	}
	check(olalaTokCallClose, strings.Index(s, olalaCallClose))
	check(olalaTokBlockClose, strings.Index(s, olalaToolCallsEnd))
	callStart, _ := findOlalaCallOpen(s)
	check(olalaTokCallOpen, callStart)
	check(olalaTokNameOpen, strings.Index(s, olalaNameOpen))
	check(olalaTokArgsOpen, strings.Index(s, olalaArgsOpen))
	if bestKind == olalaTokNone {
		return olalaTokNone, -1
	}
	return bestKind, bestIdx
}

func scanOlalaArguments(s string, start int) (string, int) {
	jsonStart := start
	for jsonStart < len(s) && isASCIIWhitespace(s[jsonStart]) {
		jsonStart++
	}
	if jsonStart < len(s) && s[jsonStart] == '{' {
		if endRel, complete, hitArgsClose, ok := scanOlalaJSONObject(s[jsonStart:]); ok {
			raw := strings.TrimSpace(s[jsonStart : jsonStart+endRel])
			afterObj := jsonStart + endRel
			if complete {
				closeRel := strings.Index(s[afterObj:], olalaArgsClose)
				_, nextTok := nextOlalaCallToken(s[afterObj:])
				if closeRel >= 0 && (nextTok < 0 || closeRel < nextTok) {
					return raw, afterObj + closeRel + len(olalaArgsClose)
				}
				return raw, afterObj
			}
			if hitArgsClose {
				return raw, afterObj + len(olalaArgsClose)
			}
			return raw, afterObj
		}
	}

	closeRel := strings.Index(s[start:], olalaArgsClose)
	_, nextTok := nextOlalaCallToken(s[start:])
	if closeRel >= 0 && (nextTok < 0 || closeRel < nextTok) {
		return strings.TrimSpace(s[start : start+closeRel]), start + closeRel + len(olalaArgsClose)
	}
	if nextTok >= 0 {
		return strings.TrimSpace(s[start : start+nextTok]), start + nextTok
	}
	return strings.TrimSpace(s[start:]), len(s)
}

// scanOlalaJSONObject scans a JSON object starting at s[0] while skipping string contents.
// Truncated objects stop at the first closing or next call tag outside a string.
// ok is false if a JSON string is unclosed or malformed so callers can fall back to tag slicing.
func scanOlalaJSONObject(s string) (end int, complete bool, hitArgsClose bool, ok bool) {
	depth := 0
	inString := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inString {
			if c == '\\' {
				i++
			} else if c == '"' {
				if !isValidAfterJSONString(s[i+1:]) {
					return 0, false, false, false
				}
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
				return i + 1, true, false, true
			}
		case '<':
			if strings.HasPrefix(s[i:], olalaArgsClose) {
				return i, false, true, true
			}
			if isOlalaArgBoundary(s[i:]) {
				return i, false, false, true
			}
		}
	}
	if inString {
		return 0, false, false, false
	}
	return len(s), false, false, true
}

func isValidAfterJSONString(s string) bool {
	i := 0
	for i < len(s) && isASCIIWhitespace(s[i]) {
		i++
	}
	if i >= len(s) {
		return true
	}
	switch s[i] {
	case ':', ',', '}', ']':
		return true
	case '<':
		return isOlalaArgBoundary(s[i:])
	default:
		return false
	}
}

func isOlalaArgBoundary(s string) bool {
	return strings.HasPrefix(s, olalaArgsClose) ||
		strings.HasPrefix(s, olalaCallClose) ||
		strings.HasPrefix(s, olalaToolCallsEnd) ||
		strings.HasPrefix(s, olalaNameOpen) ||
		strings.HasPrefix(s, olalaArgsOpen) ||
		olalaCallOpenLen(s) > 0
}

func findOlalaCallOpen(s string) (start, bodyStart int) {
	offset := 0
	for {
		rel := strings.Index(s[offset:], olalaCallOpen)
		if rel < 0 {
			return -1, -1
		}
		start = offset + rel
		if n := olalaCallOpenLen(s[start:]); n > 0 {
			return start, start + n
		}
		offset = start + len(olalaCallOpen)
	}
}

func olalaCallOpenLen(s string) int {
	if !strings.HasPrefix(s, olalaCallOpen) || len(s) <= len(olalaCallOpen) {
		return 0
	}
	c := s[len(olalaCallOpen)]
	if c == '>' {
		return len(olalaCallOpen) + 1
	}
	if !isASCIIWhitespace(c) {
		return 0
	}
	quote := byte(0)
	for i := len(olalaCallOpen) + 1; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote = ch
			continue
		}
		if ch == '<' {
			return 0
		}
		if ch == '>' {
			return i + 1
		}
	}
	return 0
}

func isASCIIWhitespace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}
