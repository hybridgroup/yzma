package message

import (
	"strings"
	"testing"
)

func TestParseMistralToolCalls_Single(t *testing.T) {
	response := `[TOOL_CALLS]get_weather[ARGS]{"location": "NYC"}`

	calls := parseMistralToolCalls(response)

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

func TestParseMistralToolCalls_MultipleArguments(t *testing.T) {
	response := `[TOOL_CALLS]search[ARGS]{"query": "Go language", "limit": 10}`

	calls := parseMistralToolCalls(response)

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

func TestParseMistralToolCalls_MultipleCalls(t *testing.T) {
	response := `[TOOL_CALLS]get_weather[ARGS]{"location": "NYC"}[TOOL_CALLS]get_time[ARGS]{"timezone": "UTC"}`

	calls := parseMistralToolCalls(response)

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

func TestParseMistralToolCalls_NumericArgument(t *testing.T) {
	response := `[TOOL_CALLS]add[ARGS]{"a": 15, "b": 27}`

	calls := parseMistralToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Arguments["a"] != "15" {
		t.Errorf("a: got %q, want %q", calls[0].Function.Arguments["a"], "15")
	}
	if calls[0].Function.Arguments["b"] != "27" {
		t.Errorf("b: got %q, want %q", calls[0].Function.Arguments["b"], "27")
	}
}

func TestParseMistralToolCalls_BoolArgument(t *testing.T) {
	response := `[TOOL_CALLS]set_flag[ARGS]{"enabled": true}`

	calls := parseMistralToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Arguments["enabled"] != "true" {
		t.Errorf("enabled: got %q, want %q", calls[0].Function.Arguments["enabled"], "true")
	}
}

func TestParseMistralToolCalls_EmptyArgs(t *testing.T) {
	response := `[TOOL_CALLS]get_time[ARGS]{}`

	calls := parseMistralToolCalls(response)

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

func TestParseMistralToolCalls_NoMatch(t *testing.T) {
	response := "The answer is 42."

	calls := parseMistralToolCalls(response)

	if len(calls) != 0 {
		t.Fatalf("expected 0 calls, got %d", len(calls))
	}
}

func TestParseMistralToolCalls_ViaParseToolCall(t *testing.T) {
	// Verify parseToolCalls routes correctly to the Mistral parser.
	content := `[TOOL_CALLS]add[ARGS]{"a": "15", "b": "27"}`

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

func TestFindJSONObjectEnd_Simple(t *testing.T) {
	s := `{"key": "value"} extra`
	got := findJSONObjectEnd(s)
	if got != 16 {
		t.Errorf("got %d, want %d", got, 16)
	}
}

func TestFindJSONObjectEnd_Nested(t *testing.T) {
	s := `{"outer": {"inner": 1}} extra`
	got := findJSONObjectEnd(s)
	if got != 23 {
		t.Errorf("got %d, want %d", got, 23)
	}
}

func TestFindJSONObjectEnd_NoObject(t *testing.T) {
	s := `no object here`
	got := findJSONObjectEnd(s)
	if got != -1 {
		t.Errorf("got %d, want -1", got)
	}
}

func TestFindJSONObjectEnd_EscapedBraceInString(t *testing.T) {
	s := `{"key": "val{ue"} extra`
	got := findJSONObjectEnd(s)
	if got != 17 {
		t.Errorf("got %d, want %d", got, 17)
	}
}

func TestFindJSONObjectEnd_StrayLeadingBraceAndQuote(t *testing.T) {
	s := `} {"key": "value"} extra`
	got := findJSONObjectEnd(s)
	if got != 18 {
		t.Errorf("stray leading brace: got %d, want 18", got)
	}

	s2 := `" {"key": "value"} extra`
	got2 := findJSONObjectEnd(s2)
	if got2 != 18 {
		t.Errorf("stray leading quote: got %d, want 18", got2)
	}
}

func TestParseMistralToolCalls_SkipsEmptyName(t *testing.T) {
	calls := ParseToolCalls(`[TOOL_CALLS][ARGS]{"x":1}[TOOL_CALLS]ping[ARGS]{"host":"localhost"}`)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
	}
	if calls[0].Function.Name != "ping" || calls[0].Function.Arguments["host"] != "localhost" {
		t.Errorf("got %+v, want ping(host=localhost)", calls[0])
	}
}

func TestParseMistralToolCalls_OrphanMarkerBeforeValidCall(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name:  "orphan_prefix_before_next_call",
			input: `[TOOL_CALLS]broken[TOOL_CALLS]get_weather[ARGS]{"location": "NYC"}`,
		},
		{
			name:  "back_to_back_open_markers",
			input: `[TOOL_CALLS][TOOL_CALLS]get_weather[ARGS]{"location": "NYC"}`,
		},
		{
			name:  "closed_orphan_before_valid_call",
			input: `[TOOL_CALLS]broken[/TOOL_CALLS][TOOL_CALLS]get_weather[ARGS]{"location": "NYC"}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := ParseToolCalls(tc.input)
			if len(calls) != 1 {
				t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
			}
			if calls[0].Function.Name != "get_weather" {
				t.Errorf("name: got %q, want %q", calls[0].Function.Name, "get_weather")
			}
			if calls[0].Function.Arguments["location"] != "NYC" {
				t.Errorf("location: got %q, want %q", calls[0].Function.Arguments["location"], "NYC")
			}
		})
	}
}

func TestParseMistralToolCalls_MissingAndTruncatedArgs(t *testing.T) {
	t.Run("missing_args_object_before_next_call", func(t *testing.T) {
		input := `[TOOL_CALLS]get_time[ARGS][TOOL_CALLS]get_weather[ARGS]{"location": "NYC"}`
		calls := ParseToolCalls(input)
		if len(calls) != 2 {
			t.Fatalf("expected 2 calls, got %d (%+v)", len(calls), calls)
		}
		if calls[0].Function.Name != "get_time" || len(calls[0].Function.Arguments) != 0 {
			t.Errorf("call[0]: got %+v, want get_time({})", calls[0])
		}
		if calls[1].Function.Name != "get_weather" || calls[1].Function.Arguments["location"] != "NYC" {
			t.Errorf("call[1]: got %+v, want get_weather(location=NYC)", calls[1])
		}
	})

	t.Run("truncated_json_before_next_call", func(t *testing.T) {
		input := `[TOOL_CALLS]get_weather[ARGS]{"location": "NYC"[TOOL_CALLS]get_time[ARGS]{"tz": "UTC"}`
		calls := ParseToolCalls(input)
		if len(calls) != 2 {
			t.Fatalf("expected 2 calls, got %d (%+v)", len(calls), calls)
		}
		if calls[0].Function.Name != "get_weather" || calls[0].Function.Arguments["location"] != "NYC" {
			t.Errorf("call[0]: got %+v, want get_weather(location=NYC)", calls[0])
		}
		if calls[1].Function.Name != "get_time" || calls[1].Function.Arguments["tz"] != "UTC" {
			t.Errorf("call[1]: got %+v, want get_time(tz=UTC)", calls[1])
		}
	})

	t.Run("truncated_json_before_closing_bracket", func(t *testing.T) {
		input := `[TOOL_CALLS]get_weather[ARGS]{"location": "NYC"[/TOOL_CALLS]The weather is nice.`
		calls := ParseToolCalls(input)
		if len(calls) != 1 {
			t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
		}
		if calls[0].Function.Name != "get_weather" || calls[0].Function.Arguments["location"] != "NYC" {
			t.Errorf("got %+v, want get_weather(location=NYC)", calls[0])
		}
	})

	t.Run("truncated_json_at_eof", func(t *testing.T) {
		input := `[TOOL_CALLS]search[ARGS]{"filters": [{"tag": "go"`
		calls := ParseToolCalls(input)
		if len(calls) != 1 {
			t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
		}
		if calls[0].Function.Name != "search" {
			t.Errorf("name: got %q, want %q", calls[0].Function.Name, "search")
		}
		if calls[0].Function.Arguments["filters"] != `[{"tag":"go"}]` {
			t.Errorf("filters: got %q, want %q", calls[0].Function.Arguments["filters"], `[{"tag":"go"}]`)
		}
	})

	t.Run("truncated_json_with_marker_inside_string", func(t *testing.T) {
		input := `[TOOL_CALLS]say[ARGS]{"text": "literal [TOOL_CALLS] inside"`
		calls := ParseToolCalls(input)
		if len(calls) != 1 {
			t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
		}
		if calls[0].Function.Name != "say" || calls[0].Function.Arguments["text"] != "literal [TOOL_CALLS] inside" {
			t.Errorf("got %+v, want say(text=literal [TOOL_CALLS] inside)", calls[0])
		}
	})

	t.Run("complete_json_with_marker_inside_string_then_second_call", func(t *testing.T) {
		input := `[TOOL_CALLS]say[ARGS]{"text": "has [TOOL_CALLS]"}[TOOL_CALLS]get_time[ARGS]{"tz": "UTC"}`
		calls := ParseToolCalls(input)
		if len(calls) != 2 {
			t.Fatalf("expected 2 calls, got %d (%+v)", len(calls), calls)
		}
		if calls[0].Function.Name != "say" || calls[0].Function.Arguments["text"] != "has [TOOL_CALLS]" {
			t.Errorf("call[0]: got %+v", calls[0])
		}
		if calls[1].Function.Name != "get_time" || calls[1].Function.Arguments["tz"] != "UTC" {
			t.Errorf("call[1]: got %+v", calls[1])
		}
	})
}

func TestParseMistralToolCalls_UnclosedJSONStringFallsBack(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantCalls []ToolCall
		wantStrip string
		wantAfter string
	}{
		{
			name:  "unclosed_string_before_next_call_numeric_arg",
			input: `[TOOL_CALLS]f[ARGS]{"a":"x[TOOL_CALLS]g[ARGS]{"b":2} Done.`,
			wantCalls: []ToolCall{
				{Type: "function", Function: ToolFunction{Name: "f", Arguments: map[string]string{}}},
				{Type: "function", Function: ToolFunction{Name: "g", Arguments: map[string]string{"b": "2"}}},
			},
			wantStrip: "Done.",
			wantAfter: "Done.",
		},
		{
			name:  "unclosed_string_before_next_call_string_arg",
			input: `[TOOL_CALLS]f[ARGS]{"a":"x[TOOL_CALLS]g[ARGS]{"b":"1"} Done.`,
			wantCalls: []ToolCall{
				{Type: "function", Function: ToolFunction{Name: "f", Arguments: map[string]string{}}},
				{Type: "function", Function: ToolFunction{Name: "g", Arguments: map[string]string{"b": "1"}}},
			},
			wantStrip: "Done.",
			wantAfter: "Done.",
		},
		{
			name:  "unclosed_string_before_close_tag_with_trailing_quote_comma",
			input: `[TOOL_CALLS]f[ARGS]{"a":"x[/TOOL_CALLS] a 12", wide`,
			wantCalls: []ToolCall{
				{Type: "function", Function: ToolFunction{Name: "f", Arguments: map[string]string{}}},
			},
			wantStrip: `a 12", wide`,
			wantAfter: `a 12", wide`,
		},
		{
			name:  "unclosed_string_before_close_tag_with_trailing_quote_brace",
			input: `[TOOL_CALLS]f[ARGS]{"a":"x[/TOOL_CALLS] a 12", wide } after`,
			wantCalls: []ToolCall{
				{Type: "function", Function: ToolFunction{Name: "f", Arguments: map[string]string{}}},
			},
			wantStrip: `a 12", wide } after`,
			wantAfter: `a 12", wide } after`,
		},
		{
			name:  "unclosed_string_before_close_tag_then_second_call",
			input: `[TOOL_CALLS]f[ARGS]{"a":"x[/TOOL_CALLS][TOOL_CALLS]g[ARGS]{"b":"1"} after`,
			wantCalls: []ToolCall{
				{Type: "function", Function: ToolFunction{Name: "f", Arguments: map[string]string{}}},
				{Type: "function", Function: ToolFunction{Name: "g", Arguments: map[string]string{"b": "1"}}},
			},
			wantStrip: "after",
			wantAfter: "after",
		},
		{
			name:  "unclosed_string_before_close_tag_then_prose_and_second_call",
			input: `[TOOL_CALLS]f[ARGS]{"a":"x[/TOOL_CALLS] a 12", wide [TOOL_CALLS]g[ARGS]{"b":2} Done.`,
			wantCalls: []ToolCall{
				{Type: "function", Function: ToolFunction{Name: "f", Arguments: map[string]string{}}},
				{Type: "function", Function: ToolFunction{Name: "g", Arguments: map[string]string{"b": "2"}}},
			},
			wantStrip: `a 12", wide  Done.`,
			wantAfter: "Done.",
		},
		{
			name:  "valid_truncated_json_with_embedded_close_tag_and_second_call",
			input: `[TOOL_CALLS]echo[ARGS]{"text":"ok [/TOOL_CALLS] \"q\""[TOOL_CALLS]g[ARGS]{"b":2} Done.`,
			wantCalls: []ToolCall{
				{Type: "function", Function: ToolFunction{Name: "echo", Arguments: map[string]string{"text": `ok [/TOOL_CALLS] "q"`}}},
				{Type: "function", Function: ToolFunction{Name: "g", Arguments: map[string]string{"b": "2"}}},
			},
			wantStrip: "Done.",
			wantAfter: "Done.",
		},
		{
			name:  "valid_complete_json_with_embedded_markers_and_escapes",
			input: `[TOOL_CALLS]echo[ARGS]{"text":"has [/TOOL_CALLS] and [TOOL_CALLS]h[ARGS]{\"k\":\"v\"}"} [/TOOL_CALLS] Tail.`,
			wantCalls: []ToolCall{
				{Type: "function", Function: ToolFunction{Name: "echo", Arguments: map[string]string{"text": `has [/TOOL_CALLS] and [TOOL_CALLS]h[ARGS]{"k":"v"}`}}},
			},
			wantStrip: "Tail.",
			wantAfter: "Tail.",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := ParseToolCalls(tc.input)
			if len(calls) != len(tc.wantCalls) {
				t.Fatalf("ParseToolCalls: got %d calls (%+v), want %d", len(calls), calls, len(tc.wantCalls))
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

func TestStripMarkup_Mistral_DoesNotGlueAdjacentTokens(t *testing.T) {
	in := `[TOOL_CALLS[TOOL_CALLS]f[ARGS]{"a":1}]g[ARGS]{"b":2}`
	got := StripMarkup(in)
	want := `[TOOL_CALLS]g[ARGS]{"b":2}`
	if got != want {
		t.Errorf("StripMarkup: got %q, want %q", got, want)
	}
}

func TestParseMistralToolCalls_ManyUnclosedStrings(t *testing.T) {
	in := strings.Repeat(`[TOOL_CALLS]f[ARGS]{"a":"x`, 2000) + `[TOOL_CALLS]g[ARGS]{"b":"ok"} Done.`
	calls := ParseToolCalls(in)
	if len(calls) != 2001 {
		t.Fatalf("ParseToolCalls: got %d calls, want 2001", len(calls))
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
