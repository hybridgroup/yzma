package message

import (
	"strings"
	"testing"
)

func TestParseGPTToolCalls_Single(t *testing.T) {
	content := `.get_weather <|message|>{"location": "NYC"}`

	calls := parseGPTToolCalls(content)

	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Name != "get_weather" {
		t.Errorf("name: got %q, want %q", calls[0].Function.Name, "get_weather")
	}
	if calls[0].Function.Arguments["location"] != "NYC" {
		t.Errorf("location: got %q, want %q", calls[0].Function.Arguments["location"], "NYC")
	}
	if calls[0].Type != "function" {
		t.Errorf("type: got %q, want %q", calls[0].Type, "function")
	}
}

func TestParseGPTToolCalls_MultipleArguments(t *testing.T) {
	content := `.search <|message|>{"query": "Go language", "limit": 10}`

	calls := parseGPTToolCalls(content)

	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Name != "search" {
		t.Errorf("name: got %q, want %q", calls[0].Function.Name, "search")
	}
	if calls[0].Function.Arguments["query"] != "Go language" {
		t.Errorf("query: got %q, want %q", calls[0].Function.Arguments["query"], "Go language")
	}
	if calls[0].Function.Arguments["limit"] != "10" {
		t.Errorf("limit: got %q, want %q", calls[0].Function.Arguments["limit"], "10")
	}
}

func TestParseGPTToolCalls_MultipleCalls(t *testing.T) {
	content := `.get_weather <|message|>{"location": "NYC"}.get_time <|message|>{"timezone": "UTC"}`

	calls := parseGPTToolCalls(content)

	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d", len(calls))
	}
	if calls[0].Function.Name != "get_weather" {
		t.Errorf("call[0] name: got %q, want %q", calls[0].Function.Name, "get_weather")
	}
	if calls[1].Function.Name != "get_time" {
		t.Errorf("call[1] name: got %q, want %q", calls[1].Function.Name, "get_time")
	}
	if calls[1].Function.Arguments["timezone"] != "UTC" {
		t.Errorf("call[1] timezone: got %q, want %q", calls[1].Function.Arguments["timezone"], "UTC")
	}
}

func TestParseGPTToolCalls_BoolArgument(t *testing.T) {
	content := `.set_flag <|message|>{"enabled": true}`

	calls := parseGPTToolCalls(content)

	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Arguments["enabled"] != "true" {
		t.Errorf("enabled: got %q, want %q", calls[0].Function.Arguments["enabled"], "true")
	}
}

func TestParseGPTToolCalls_EmptyArgs(t *testing.T) {
	content := `.get_time <|message|>{}`

	calls := parseGPTToolCalls(content)

	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Name != "get_time" {
		t.Errorf("name: got %q, want %q", calls[0].Function.Name, "get_time")
	}
	if len(calls[0].Function.Arguments) != 0 {
		t.Errorf("expected 0 arguments, got %d", len(calls[0].Function.Arguments))
	}
}

func TestParseGPTToolCalls_NoMatch(t *testing.T) {
	content := "The answer is 42."

	calls := parseGPTToolCalls(content)

	if len(calls) != 0 {
		t.Fatalf("expected 0 calls, got %d", len(calls))
	}
}

func TestParseGPTToolCalls_ViaParseToolCalls(t *testing.T) {
	content := `.add <|message|>{"a": "15", "b": "27"}`

	calls := parseToolCalls(content)

	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Name != "add" {
		t.Errorf("name: got %q, want %q", calls[0].Function.Name, "add")
	}
	if calls[0].Function.Arguments["a"] != "15" {
		t.Errorf("a: got %q, want %q", calls[0].Function.Arguments["a"], "15")
	}
	if calls[0].Function.Arguments["b"] != "27" {
		t.Errorf("b: got %q, want %q", calls[0].Function.Arguments["b"], "27")
	}
}

func TestGPTFormatMarkersInArguments(t *testing.T) {
	for _, text := range []string{
		"Phone call: Friday", "[TOOL_CALLS]", "<arg_key>",
		"<toolcalls>", "<|tool_call_start|>", "<|tool_call>",
	} {
		t.Run(text, func(t *testing.T) {
			response := `Taking notes. .save <|message|>{"text":"` + text + `"}`
			if got := DetectFormat(response); got != FormatGPT {
				t.Errorf("DetectFormat = %v, want FormatGPT", got)
			}
			calls := ParseToolCalls(response)
			if len(calls) != 1 || calls[0].Function.Name != "save" || calls[0].Function.Arguments["text"] != text {
				t.Fatalf("expected save with original text %q, got %+v", text, calls)
			}
		})
	}
}

func TestGPTCallAfterProse(t *testing.T) {
	for _, tt := range []struct {
		name, response, function, key, value string
	}{
		{
			"analysis channel",
			`<|channel|>analysis<|message|>I will call: weather.<|end|><|start|>assistant<|channel|>commentary to=functions.get_weather <|constrain|>json<|message|>{"city":"Paris"}`,
			"get_weather", "city", "Paris",
		},
		{
			"plain text",
			`Note call: soon. .save <|message|>{"text":"x"}`,
			"save", "text", "x",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := DetectFormat(tt.response); got != FormatGPT {
				t.Errorf("DetectFormat = %v, want FormatGPT", got)
			}
			calls := ParseToolCalls(tt.response)
			if len(calls) != 1 || calls[0].Function.Name != tt.function || calls[0].Function.Arguments[tt.key] != tt.value {
				t.Fatalf("expected %s with %s=%q, got %+v", tt.function, tt.key, tt.value, calls)
			}
		})
	}
}

func TestGPTArgumentsResemblingAnInlineCall(t *testing.T) {
	calls := ParseToolCalls(`.describe <|message|>{"name":"weather","arguments":{"city":"Paris"}}`)
	if len(calls) != 1 || calls[0].Function.Name != "describe" {
		t.Fatalf("expected describe, got %+v", calls)
	}
	args := calls[0].Function.Arguments
	if args["name"] != "weather" || args["arguments"] != `{"city":"Paris"}` {
		t.Errorf("unexpected arguments: %v", args)
	}
}

func TestGPTExampleInsideAnotherCall(t *testing.T) {
	const example = `.example <|message|>{}`
	for _, response := range []string{
		`call:save{text:"` + example + `"}`,
		`<tool_call>{"name":"save","arguments":{"text":"` + example + `"}}</tool_call>`,
		`{"name":"save","arguments":{"text":"` + example + `"}}`,
		`save<arg_key>text</arg_key><arg_value>` + example + `</arg_value>`,
		"Taking notes. <function=save>\n<parameter=text>\n" + example + "\n</parameter>\n</function>",
	} {
		calls := ParseToolCalls(response)
		if len(calls) != 1 || calls[0].Function.Name != "save" || calls[0].Function.Arguments["text"] != example {
			t.Errorf("expected save with the GPT example intact, got %+v", calls)
		}
	}
}

func TestStripMarkup_GPT_Single(t *testing.T) {
	s := `.get_weather <|message|>{"location": "NYC"}The weather is nice.`
	got := StripMarkup(s)
	if got != "The weather is nice." {
		t.Errorf("got %q, want %q", got, "The weather is nice.")
	}
}

func TestStripMarkup_GPT_Multiple(t *testing.T) {
	s := `.get_weather <|message|>{"location": "NYC"}.get_time <|message|>{"tz": "UTC"}Done.`
	got := StripMarkup(s)
	if got != "Done." {
		t.Errorf("got %q, want %q", got, "Done.")
	}
}

func TestStripMarkup_GPT_OnlyToolCall(t *testing.T) {
	s := `.get_weather <|message|>{"location": "NYC"}`
	got := StripMarkup(s)
	if got != "" {
		t.Errorf("got %q, want %q", got, "")
	}
}

func TestParseGPTToolCalls_PrecedingProseWithPeriodsAndDecimals(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		wantName string
		wantLoc  string
	}{
		{
			name:     "sentence period before tool call",
			content:  `Let me check the weather. .get_weather <|message|>{"location": "NYC"}`,
			wantName: "get_weather",
			wantLoc:  "NYC",
		},
		{
			name:     "decimal number before tool call",
			content:  `Wait 1.5 seconds. .get_weather <|message|>{"location": "LA"}`,
			wantName: "get_weather",
			wantLoc:  "LA",
		},
		{
			name:     "newline before marker",
			content:  "Checking now.\n.get_weather\n<|message|>{\"location\": \"SF\"}",
			wantName: "get_weather",
			wantLoc:  "SF",
		},
		{
			name:     "stray marker without function name followed by valid call",
			content:  `Trailing dot. <|message|>ignored .get_weather <|message|>{"location": "BOS"}`,
			wantName: "get_weather",
			wantLoc:  "BOS",
		},
		{
			name:     "harmony constrain token between function name and marker",
			content:  `Checking 1.5x. to=functions.get_weather <|constrain|>json<|message|>{"location": "SEA"}`,
			wantName: "get_weather",
			wantLoc:  "SEA",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := parseGPTToolCalls(tc.content)
			if len(calls) != 1 {
				t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
			}
			if calls[0].Function.Name != tc.wantName {
				t.Errorf("name: got %q, want %q", calls[0].Function.Name, tc.wantName)
			}
			if calls[0].Function.Arguments["location"] != tc.wantLoc {
				t.Errorf("location: got %q, want %q", calls[0].Function.Arguments["location"], tc.wantLoc)
			}
		})
	}
}

func TestStripMarkup_GPT_PreservesPrecedingProseWithPeriods(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "sentence period before tool call",
			in:   `Let me check. .get_weather <|message|>{"location": "NYC"}`,
			want: "Let me check.",
		},
		{
			name: "decimal number before tool call",
			in:   `Wait 1.5 seconds. .get_weather <|message|>{"location": "NYC"}`,
			want: "Wait 1.5 seconds.",
		},
		{
			name: "stray marker after sentence period does not strip sentence period",
			in:   `Done. <|message|>ok`,
			want: "Done. <|message|>ok",
		},
		{
			name: "decimal followed by prose before stray marker is preserved",
			in:   `Wait 1.5 seconds <|message|>ok`,
			want: "Wait 1.5 seconds <|message|>ok",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := StripMarkup(tc.in)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseGPTToolCalls_WhitespaceAndNonJSONBoundaries(t *testing.T) {
	t.Run("whitespace before JSON object", func(t *testing.T) {
		calls := parseGPTToolCalls(".get_weather <|message|>\n  {\"location\": \"NYC\"}")
		if len(calls) != 1 || calls[0].Function.Name != "get_weather" || calls[0].Function.Arguments["location"] != "NYC" {
			t.Fatalf("unexpected calls: %+v", calls)
		}
	})

	t.Run("non-JSON payload does not emit false call or swallow later braces", func(t *testing.T) {
		inputs := []string{
			`See file.txt <|message|>hello world`,
			`See foo.bar <|message|>not json {"a": 1}`,
		}
		for _, in := range inputs {
			if calls := parseGPTToolCalls(in); len(calls) != 0 {
				t.Errorf("parseGPTToolCalls(%q): got %+v, want 0 calls", in, calls)
			}
			if got := StripMarkup(in); got != in {
				t.Errorf("StripMarkup(%q): got %q, want unchanged", in, got)
			}
			if got := TextAfterToolCalls(in); got != in {
				t.Errorf("TextAfterToolCalls(%q): got %q, want unchanged", in, got)
			}
		}
	})

	t.Run("non-JSON marker before a real call does not absorb the real call", func(t *testing.T) {
		in := `.broken <|message|>oops .get_time <|message|>{"tz": "UTC"} Done.`
		calls := parseGPTToolCalls(in)
		if len(calls) != 1 {
			t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
		}
		if calls[0].Function.Name != "get_time" || calls[0].Function.Arguments["tz"] != "UTC" {
			t.Errorf("unexpected call: %+v", calls[0])
		}
		if got := TextAfterToolCalls(in); got != "Done." {
			t.Errorf("TextAfterToolCalls: got %q, want %q", got, "Done.")
		}
	})
}

func TestParseGPTToolCalls_TruncatedAndEmbeddedStrings(t *testing.T) {
	t.Run("truncated JSON at end of stream is repaired", func(t *testing.T) {
		calls := parseGPTToolCalls(`.get_weather <|message|>{"location": "NYC"`)
		if len(calls) != 1 || calls[0].Function.Name != "get_weather" || calls[0].Function.Arguments["location"] != "NYC" {
			t.Fatalf("unexpected calls: %+v", calls)
		}
	})

	t.Run("truncated call before second call is bounded and both parse", func(t *testing.T) {
		in := `Thinking. .get_weather <|message|>{"location": "NYC" .get_time <|message|>{"tz": "UTC"} Done.`
		calls := parseGPTToolCalls(in)
		if len(calls) != 2 {
			t.Fatalf("expected 2 calls, got %d (%+v)", len(calls), calls)
		}
		if calls[0].Function.Name != "get_weather" || calls[0].Function.Arguments["location"] != "NYC" {
			t.Errorf("call[0]: got %+v", calls[0])
		}
		if calls[1].Function.Name != "get_time" || calls[1].Function.Arguments["tz"] != "UTC" {
			t.Errorf("call[1]: got %+v", calls[1])
		}
		if got := StripMarkup(in); got != "Thinking.  Done." {
			t.Errorf("StripMarkup: got %q, want %q", got, "Thinking.  Done.")
		}
		if got := TextAfterToolCalls(in); got != "Done." {
			t.Errorf("TextAfterToolCalls: got %q, want %q", got, "Done.")
		}
	})

	t.Run("nested truncated JSON before second call is repaired", func(t *testing.T) {
		in := `.set_cfg <|message|>{"opts": {"mode": "fast" .get_time <|message|>{"tz": "UTC"}`
		calls := parseGPTToolCalls(in)
		if len(calls) != 2 {
			t.Fatalf("expected 2 calls, got %d (%+v)", len(calls), calls)
		}
		if calls[0].Function.Arguments["opts"] != `{"mode":"fast"}` {
			t.Errorf("call[0] opts: got %q", calls[0].Function.Arguments["opts"])
		}
		if calls[1].Function.Name != "get_time" || calls[1].Function.Arguments["tz"] != "UTC" {
			t.Errorf("call[1]: got %+v", calls[1])
		}
	})

	t.Run("embedded marker inside JSON string is not split", func(t *testing.T) {
		in := `.echo <|message|>{"text": "sample .other <|message|>{\"x\":1}"} Tail.`
		calls := parseGPTToolCalls(in)
		if len(calls) != 1 {
			t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
		}
		if calls[0].Function.Name != "echo" || calls[0].Function.Arguments["text"] != `sample .other <|message|>{"x":1}` {
			t.Errorf("unexpected call: %+v", calls[0])
		}
		if got := StripMarkup(in); got != "Tail." {
			t.Errorf("StripMarkup: got %q, want %q", got, "Tail.")
		}
		if got := TextAfterToolCalls(in); got != "Tail." {
			t.Errorf("TextAfterToolCalls: got %q, want %q", got, "Tail.")
		}
	})

	t.Run("embedded marker inside truncated JSON string is not split", func(t *testing.T) {
		in := `.echo <|message|>{"text": "sample .other <|message|>{\"x\":1}"`
		calls := parseGPTToolCalls(in)
		if len(calls) != 1 {
			t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
		}
		if calls[0].Function.Name != "echo" || calls[0].Function.Arguments["text"] != `sample .other <|message|>{"x":1}` {
			t.Errorf("unexpected call: %+v", calls[0])
		}
	})
}

func TestTextAfterToolCalls_GPT(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "single call with preceding and trailing text",
			input: `Let me check the weather. .get_weather <|message|>{"location": "NYC"} Here is the forecast.`,
			want:  "Here is the forecast.",
		},
		{
			name:  "single call with no trailing text",
			input: `Let me check. .get_weather <|message|>{"location": "NYC"}`,
			want:  "",
		},
		{
			name:  "multiple calls with trailing text",
			input: `Planning. .get_weather <|message|>{"location": "NYC"}.get_time <|message|>{"tz": "UTC"} Both checked.`,
			want:  "Both checked.",
		},
		{
			name:  "harmony constrain call with trailing text",
			input: `Checking 1.5x. to=functions.get_weather <|constrain|>json<|message|>{"location": "SEA"} Done.`,
			want:  "Done.",
		},
		{
			name:  "unclosed trailing call leaves input unchanged",
			input: `Let me check. .get_weather <|message|>{"location": "NYC"`,
			want:  `Let me check. .get_weather <|message|>{"location": "NYC"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := TextAfterToolCalls(tc.input); got != tc.want {
				t.Errorf("TextAfterToolCalls: got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestStripMarkup_GPT_DoesNotGlueAdjacentTokens(t *testing.T) {
	in := `foo.bar.get_weather <|message|>{"location": "NYC"}<|message|>{"x":1}`
	got := StripMarkup(in)
	want := `foo.bar<|message|>{"x":1}`
	if got != want {
		t.Errorf("StripMarkup: got %q, want %q", got, want)
	}
}

func TestParseGPTToolCalls_UnclosedJSONStringFallsBack(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantCalls []ToolCall
		wantStrip string
		wantAfter string
	}{
		{
			name:  "unclosed_string_before_next_call_numeric_arg",
			input: `Pre. .f <|message|>{"a":"x .g <|message|>{"b":2} Done.`,
			wantCalls: []ToolCall{
				{Type: "function", Function: ToolFunction{Name: "f", Arguments: map[string]string{}}},
				{Type: "function", Function: ToolFunction{Name: "g", Arguments: map[string]string{"b": "2"}}},
			},
			wantStrip: "Pre.  Done.",
			wantAfter: "Done.",
		},
		{
			name:  "unclosed_string_before_next_call_string_arg",
			input: `Pre. .f <|message|>{"a":"x .g <|message|>{"b":"1"} Done.`,
			wantCalls: []ToolCall{
				{Type: "function", Function: ToolFunction{Name: "f", Arguments: map[string]string{}}},
				{Type: "function", Function: ToolFunction{Name: "g", Arguments: map[string]string{"b": "1"}}},
			},
			wantStrip: "Pre.  Done.",
			wantAfter: "Done.",
		},
		{
			name:  "unclosed_string_before_harmony_constrain_call",
			input: `.f <|message|>{"a":"x .g <|constrain|>json<|message|>{"b":"1"} Done.`,
			wantCalls: []ToolCall{
				{Type: "function", Function: ToolFunction{Name: "f", Arguments: map[string]string{}}},
				{Type: "function", Function: ToolFunction{Name: "g", Arguments: map[string]string{"b": "1"}}},
			},
			wantStrip: "Done.",
			wantAfter: "Done.",
		},
		{
			name:  "unclosed_string_with_escaped_quote_before_next_call",
			input: `.f <|message|>{"a":"say \"hi .g <|message|>{"b":2}`,
			wantCalls: []ToolCall{
				{Type: "function", Function: ToolFunction{Name: "f", Arguments: map[string]string{}}},
				{Type: "function", Function: ToolFunction{Name: "g", Arguments: map[string]string{"b": "2"}}},
			},
			wantStrip: "",
			wantAfter: "",
		},
		{
			name:  "valid_truncated_json_with_embedded_marker_before_next_call",
			input: `.echo <|message|>{"text":"has .x <|message|>{\"k\":1}" .g <|message|>{"b":2} Done.`,
			wantCalls: []ToolCall{
				{Type: "function", Function: ToolFunction{Name: "echo", Arguments: map[string]string{"text": `has .x <|message|>{"k":1}`}}},
				{Type: "function", Function: ToolFunction{Name: "g", Arguments: map[string]string{"b": "2"}}},
			},
			wantStrip: "Done.",
			wantAfter: "Done.",
		},
		{
			name:  "valid_truncated_json_with_embedded_marker_before_harmony_constrain_call",
			input: `.echo <|message|>{"text":"has .x <|message|>{\"k\":1}" .g <|constrain|>json<|message|>{"b":2} Done.`,
			wantCalls: []ToolCall{
				{Type: "function", Function: ToolFunction{Name: "echo", Arguments: map[string]string{"text": `has .x <|message|>{"k":1}`}}},
				{Type: "function", Function: ToolFunction{Name: "g", Arguments: map[string]string{"b": "2"}}},
			},
			wantStrip: "Done.",
			wantAfter: "Done.",
		},
		{
			name:  "unclosed_string_with_stray_period_after_quote_falls_back",
			input: `.f <|message|>{"a":"x .g <|message|>{"b":"1"} ". Done.`,
			wantCalls: []ToolCall{
				{Type: "function", Function: ToolFunction{Name: "f", Arguments: map[string]string{}}},
				{Type: "function", Function: ToolFunction{Name: "g", Arguments: map[string]string{"b": "1"}}},
			},
			wantStrip: `". Done.`,
			wantAfter: `". Done.`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := parseGPTToolCalls(tc.input)
			if len(calls) != len(tc.wantCalls) {
				t.Fatalf("parseGPTToolCalls: got %d calls (%+v), want %d", len(calls), calls, len(tc.wantCalls))
			}
			for i, want := range tc.wantCalls {
				if calls[i].Function.Name != want.Function.Name {
					t.Errorf("call[%d] name: got %q, want %q", i, calls[i].Function.Name, want.Function.Name)
				}
				if len(calls[i].Function.Arguments) != len(want.Function.Arguments) {
					t.Errorf("call[%d] args: got %v, want %v", i, calls[i].Function.Arguments, want.Function.Arguments)
					continue
				}
				for k, v := range want.Function.Arguments {
					if calls[i].Function.Arguments[k] != v {
						t.Errorf("call[%d] arg %q: got %q, want %q", i, k, calls[i].Function.Arguments[k], v)
					}
				}
			}
			if got := StripMarkup(tc.input); got != tc.wantStrip {
				t.Errorf("StripMarkup: got %q, want %q", got, tc.wantStrip)
			}
			if got := TextAfterToolCalls(tc.input); got != tc.wantAfter {
				t.Errorf("TextAfterToolCalls: got %q, want %q", got, tc.wantAfter)
			}
		})
	}
}

func TestParseGPTToolCalls_ManyUnclosedStrings(t *testing.T) {
	in := strings.Repeat(`.f <|message|>{"a":"x `, 2000) + `.g <|message|>{"b":"ok"} Done.`
	calls := parseGPTToolCalls(in)
	if len(calls) != 2001 {
		t.Fatalf("parseGPTToolCalls: got %d calls, want 2001", len(calls))
	}
	last := calls[len(calls)-1]
	if last.Function.Name != "g" || last.Function.Arguments["b"] != "ok" {
		t.Errorf("last call: got %+v, want g(b=ok)", last)
	}
	if got := StripMarkup(in); got != "Done." {
		t.Errorf("StripMarkup: got %q, want %q", got, "Done.")
	}
	if got := TextAfterToolCalls(in); got != "Done." {
		t.Errorf("TextAfterToolCalls: got %q, want %q", got, "Done.")
	}
}
