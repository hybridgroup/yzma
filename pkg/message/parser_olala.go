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
	for {
		start := strings.Index(s, olalaToolCalls)
		if start == -1 {
			return s
		}
		end := strings.Index(s[start:], olalaToolCallsEnd)
		if end == -1 {
			return s[:start]
		}
		s = s[:start] + s[start+end+len(olalaToolCallsEnd):]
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
		block, afterBlock, hasEnd := strings.Cut(rest, olalaToolCallsEnd)
		calls = append(calls, parseOlalaCallBlock(block)...)
		if !hasEnd {
			return calls
		}
		s = afterBlock
	}
}

func parseOlalaCallBlock(s string) []ToolCall {
	var calls []ToolCall
	for {
		_, rest, ok := strings.Cut(s, "<call")
		if !ok {
			return calls
		}
		body, after, _ := strings.Cut(rest, "</call>")
		s = after

		name, _, ok := cutBetween(body, "<name>", "</name>")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			continue
		}
		args := map[string]string{}
		if _, raw, ok := strings.Cut(body, "<arguments>"); ok {
			raw, _, _ = strings.Cut(raw, "</arguments>")
			args = unmarshalJSONArgs(json.RawMessage(repairJSON(strings.TrimSpace(raw))))
		}
		calls = append(calls, ToolCall{
			Type:     "function",
			Function: ToolFunction{Name: name, Arguments: args},
		})
	}
}
