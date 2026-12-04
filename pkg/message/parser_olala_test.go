package message

import (
	"testing"
)

func TestParseOlalaToolCalls_AfterEmptyAnswer(t *testing.T) {
	response := "I'm\nthinking<|channel_end|><|channel_start|>final<|content|><|channel_end|>" +
		`<|channel_start|>tools<|content|><toolcalls><call id="call_0"><name>get_weather</name>` +
		`<arguments>{"location": "NYC", "days": 2}</arguments></call></toolcalls><|channel_end|>`

	calls := ParseToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Type != "function" {
		t.Errorf("type: got %q, want %q", calls[0].Type, "function")
	}
	if calls[0].Function.Name != "get_weather" {
		t.Errorf("name: got %q, want %q", calls[0].Function.Name, "get_weather")
	}
	if calls[0].Function.Arguments["location"] != "NYC" || calls[0].Function.Arguments["days"] != "2" {
		t.Errorf("arguments: got %v", calls[0].Function.Arguments)
	}
}

func TestParseOlalaToolCalls_Parallel(t *testing.T) {
	response := "<|channel_end|><|channel_start|>tools<|content|><toolcalls>\n" +
		"    <call id=\"call_1\">\n        <name>speak</name>\n        <arguments>{\"text\": \"hi\"}</arguments>\n    </call>\n" +
		"    <call id=\"call_2\">\n        <name>move</name>\n        <arguments>{\"angle\": 90, \"fast\": true}</arguments>\n    </call>\n" +
		"</toolcalls><|channel_end|>"

	calls := ParseToolCalls(response)

	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d", len(calls))
	}
	if calls[0].Function.Name != "speak" || calls[0].Function.Arguments["text"] != "hi" {
		t.Errorf("first call: got %+v", calls[0])
	}
	if calls[1].Function.Name != "move" || calls[1].Function.Arguments["angle"] != "90" || calls[1].Function.Arguments["fast"] != "true" {
		t.Errorf("second call: got %+v", calls[1])
	}
}

func TestParseOlalaToolCalls_MarkupInAnswerIsContent(t *testing.T) {
	response := `<|channel_end|><|channel_start|>final<|content|>Call it like <toolcalls><call id="x"><name>f</name><arguments>{}</arguments></call></toolcalls><|channel_end|>`

	if calls := ParseToolCalls(response); len(calls) != 0 {
		t.Errorf("expected no calls, got %+v", calls)
	}
}

func TestParseOlalaToolCalls_WithoutChannelMarkers(t *testing.T) {
	response := `<toolcalls><call id="call_0"><name>look</name><arguments>{"where": "left"}</arguments></call></toolcalls>`

	calls := ParseToolCalls(response)

	if len(calls) != 1 || calls[0].Function.Name != "look" || calls[0].Function.Arguments["where"] != "left" {
		t.Errorf("got %+v", calls)
	}
	if DetectFormat(response) != FormatOlala {
		t.Errorf("DetectFormat: got %v, want FormatOlala", DetectFormat(response))
	}
}

func TestParseOlalaToolCalls_Truncated(t *testing.T) {
	response := `<|channel_end|><|channel_start|>tools<|content|><toolcalls><call id="call_0"><name>speak</name><arguments>{"text": "hello"`

	calls := ParseToolCalls(response)

	if len(calls) != 1 || calls[0].Function.Name != "speak" || calls[0].Function.Arguments["text"] != "hello" {
		t.Errorf("got %+v", calls)
	}
}

func TestStripMarkup_Olala(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "reasoning then answer",
			in:   "I'm\nthinking<|channel_end|><|channel_start|>final<|content|>Hello, world!\nWhat's up?<|channel_end|>",
			want: "Hello, world!\nWhat's up?",
		},
		{
			name: "answer then tool calls",
			in: "plan<|channel_end|><|channel_start|>final<|content|>On it.<|channel_end|>" +
				`<|channel_start|>tools<|content|><toolcalls><call id="call_0"><name>f</name><arguments>{}</arguments></call></toolcalls><|channel_end|>`,
			want: "On it.",
		},
		{
			name: "reasoning disabled",
			in:   "<|channel_start|>final<|content|>Hi<|channel_end|><|im_end|>",
			want: "Hi",
		},
		{
			name: "still reasoning",
			in:   "<|channel_start|>analysis<|content|>let me think",
			want: "",
		},
		{
			name: "unclosed answer",
			in:   "x<|channel_end|><|channel_start|>final<|content|>Partial ans",
			want: "Partial ans",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StripMarkup(tt.in); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDetectFormatFromPath_Olala(t *testing.T) {
	if got := DetectFormatFromPath("models/Olala-v1.0-mini-7A1B-Q4_K_M.gguf"); got != FormatOlala {
		t.Errorf("got %v, want FormatOlala", got)
	}
}

func TestStopMarkersFor_Olala(t *testing.T) {
	markers := StopMarkersFor(nil, FormatOlala)
	found := false
	for _, m := range markers {
		if m == "<|im_start|>" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected <|im_start|> in %v", markers)
	}
}
