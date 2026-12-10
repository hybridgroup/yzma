package message

import (
	"maps"
	"testing"
)

func TestParseGLMToolCalls_Single(t *testing.T) {
	response := "get_weather<arg_key>location</arg_key><arg_value>NYC</arg_value>"

	calls := parseGLMToolCalls(response)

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

func TestParseGLMToolCalls_MultipleArguments(t *testing.T) {
	response := "search<arg_key>query</arg_key><arg_value>Go language</arg_value><arg_key>limit</arg_key><arg_value>10</arg_value>"

	calls := parseGLMToolCalls(response)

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

func TestParseGLMToolCalls_MultipleCalls(t *testing.T) {
	response := "get_weather<arg_key>location</arg_key><arg_value>NYC</arg_value>\n" +
		"get_time<arg_key>timezone</arg_key><arg_value>UTC</arg_value>"

	calls := parseGLMToolCalls(response)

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

func TestParseGLMToolCalls_NoMatch(t *testing.T) {
	response := "The answer is 42."

	calls := parseGLMToolCalls(response)

	if len(calls) != 0 {
		t.Fatalf("expected 0 calls, got %d", len(calls))
	}
}

func TestParseGLMToolCalls_SkipsEmptyLines(t *testing.T) {
	response := "\nget_weather<arg_key>location</arg_key><arg_value>Paris</arg_value>\n\n"

	calls := parseGLMToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Arguments["location"] != "Paris" {
		t.Errorf("location: got %q, want %q", calls[0].Function.Arguments["location"], "Paris")
	}
}

func TestParseGLMToolCalls_ViaParseToolCall(t *testing.T) {
	// Verify parseToolCalls routes correctly to the GLM parser.
	content := "add<arg_key>a</arg_key><arg_value>15</arg_value><arg_key>b</arg_key><arg_value>27</arg_value>"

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

func TestParseGLMToolCalls_OutOfOrderTags(t *testing.T) {
	tests := []struct {
		response string
		want     map[string]string
	}{
		{"f<arg_key>a</arg_key><arg_value>1</arg_value></arg_key><arg_key>b</arg_key>", map[string]string{"a": "1"}},
		{"f<arg_key>a</arg_key></arg_value><arg_value>1</arg_value>", map[string]string{"a": "1"}},
		{"f<arg_key></arg_key>a<arg_key>", map[string]string{}},
		{"f<arg_key>a</arg_value></arg_key>", map[string]string{}},
	}
	for _, tt := range tests {
		calls := ParseToolCalls(tt.response)
		if len(calls) != 1 || calls[0].Function.Name != "f" {
			t.Fatalf("ParseToolCalls(%q) gave %+v, want one call to f", tt.response, calls)
		}
		if !maps.Equal(calls[0].Function.Arguments, tt.want) {
			t.Errorf("ParseToolCalls(%q) arguments %v, want %v", tt.response, calls[0].Function.Arguments, tt.want)
		}
	}
}

func TestParseGLMToolCalls_MultilineArgValue(t *testing.T) {
	response := "write_file<arg_key>path</arg_key><arg_value>main.go</arg_value>" +
		"<arg_key>content</arg_key><arg_value>package main\n\nfunc main() {}\n</arg_value>"

	calls := ParseToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
	}
	want := map[string]string{
		"path":    "main.go",
		"content": "package main\n\nfunc main() {}\n",
	}
	if calls[0].Function.Name != "write_file" {
		t.Errorf("name: got %q, want %q", calls[0].Function.Name, "write_file")
	}
	if !maps.Equal(calls[0].Function.Arguments, want) {
		t.Errorf("arguments: got %#v, want %#v", calls[0].Function.Arguments, want)
	}
}

func TestParseGLMToolCalls_MultilineValueFollowedByMoreArgsAndCalls(t *testing.T) {
	response := "write_file<arg_key>body</arg_key><arg_value>line 1\nline 2</arg_value>" +
		"<arg_key>mode</arg_key><arg_value>0644</arg_value>\n" +
		"get_time<arg_key>timezone</arg_key><arg_value>UTC</arg_value>"

	calls := ParseToolCalls(response)

	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d (%+v)", len(calls), calls)
	}
	wantFirst := map[string]string{"body": "line 1\nline 2", "mode": "0644"}
	if calls[0].Function.Name != "write_file" || !maps.Equal(calls[0].Function.Arguments, wantFirst) {
		t.Errorf("call[0]: got %+v, want write_file %v", calls[0], wantFirst)
	}
	wantSecond := map[string]string{"timezone": "UTC"}
	if calls[1].Function.Name != "get_time" || !maps.Equal(calls[1].Function.Arguments, wantSecond) {
		t.Errorf("call[1]: got %+v, want get_time %v", calls[1], wantSecond)
	}
}

func TestParseGLMToolCalls_ContinuationArgLines(t *testing.T) {
	response := "write_file<arg_key>path</arg_key><arg_value>main.go</arg_value>\n" +
		"<arg_key>content</arg_key><arg_value>line 1\nline 2</arg_value>\n" +
		"get_time<arg_key>timezone</arg_key><arg_value>UTC</arg_value>"

	calls := ParseToolCalls(response)

	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d (%+v)", len(calls), calls)
	}
	wantFirst := map[string]string{"path": "main.go", "content": "line 1\nline 2"}
	if calls[0].Function.Name != "write_file" || !maps.Equal(calls[0].Function.Arguments, wantFirst) {
		t.Errorf("call[0]: got %+v, want write_file %v", calls[0], wantFirst)
	}
	wantSecond := map[string]string{"timezone": "UTC"}
	if calls[1].Function.Name != "get_time" || !maps.Equal(calls[1].Function.Arguments, wantSecond) {
		t.Errorf("call[1]: got %+v, want get_time %v", calls[1], wantSecond)
	}
}

func TestParseGLMToolCalls_WrappedInToolCallTags(t *testing.T) {
	tests := []struct {
		name     string
		response string
		wantName string
		wantArgs map[string]string
	}{
		{
			name: "separate_lines_glm45_template",
			response: "<tool_call>get_weather\n" +
				"<arg_key>location</arg_key>\n" +
				"<arg_value>NYC</arg_value>\n" +
				"</tool_call>",
			wantName: "get_weather",
			wantArgs: map[string]string{"location": "NYC"},
		},
		{
			name:     "inline_wrapper_strips_tool_call_tag_from_name",
			response: "<tool_call>write_file<arg_key>content</arg_key><arg_value>a</arg_value></tool_call>",
			wantName: "write_file",
			wantArgs: map[string]string{"content": "a"},
		},
		{
			name: "multiple_args_and_multiline_value_inside_tool_call",
			response: "<tool_call>write_file\n" +
				"<arg_key>path</arg_key>\n" +
				"<arg_value>main.go</arg_value>\n" +
				"<arg_key>content</arg_key>\n" +
				"<arg_value>package main\n\nfunc main() {}\n</arg_value>\n" +
				"</tool_call>",
			wantName: "write_file",
			wantArgs: map[string]string{
				"path":    "main.go",
				"content": "package main\n\nfunc main() {}\n",
			},
		},
		{
			name:     "unclosed_tool_call_wrapper",
			response: "<tool_call>get_weather\n<arg_key>location</arg_key>\n<arg_value>Paris</arg_value>",
			wantName: "get_weather",
			wantArgs: map[string]string{"location": "Paris"},
		},
		{
			name:     "bare_key_and_value_on_separate_lines",
			response: "get_weather<arg_key>location</arg_key>\n<arg_value>Tokyo</arg_value>",
			wantName: "get_weather",
			wantArgs: map[string]string{"location": "Tokyo"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := ParseToolCalls(tc.response)
			if len(calls) != 1 {
				t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
			}
			if calls[0].Function.Name != tc.wantName {
				t.Errorf("name: got %q, want %q", calls[0].Function.Name, tc.wantName)
			}
			if !maps.Equal(calls[0].Function.Arguments, tc.wantArgs) {
				t.Errorf("arguments: got %#v, want %#v", calls[0].Function.Arguments, tc.wantArgs)
			}
		})
	}
}

func TestParseGLMToolCalls_WrappedEmptyNameIgnored(t *testing.T) {
	response := "<tool_call><arg_key>location</arg_key><arg_value>NYC</arg_value></tool_call>"
	if calls := ParseToolCalls(response); len(calls) != 0 {
		t.Fatalf("expected 0 calls for missing function name, got %+v", calls)
	}
}

func TestParseGLMToolCalls_MultipleWrappedCallsAndTrailingText(t *testing.T) {
	response := "Checking.\n" +
		"<tool_call>get_weather\n<arg_key>location</arg_key>\n<arg_value>NYC</arg_value>\n</tool_call>\n" +
		"<tool_call>get_time<arg_key>timezone</arg_key><arg_value>UTC</arg_value></tool_call>\n" +
		"Done."

	calls := ParseToolCalls(response)
	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d (%+v)", len(calls), calls)
	}
	if calls[0].Function.Name != "get_weather" || calls[0].Function.Arguments["location"] != "NYC" {
		t.Errorf("call[0]: got %+v", calls[0])
	}
	if calls[1].Function.Name != "get_time" || calls[1].Function.Arguments["timezone"] != "UTC" {
		t.Errorf("call[1]: got %+v", calls[1])
	}
	if got := TextAfterToolCalls(response); got != "Done." {
		t.Errorf("TextAfterToolCalls: got %q, want %q", got, "Done.")
	}
	if got := StripMarkup(response); got != "Checking.\n\n\nDone." {
		t.Errorf("StripMarkup: got %q, want %q", got, "Checking.\n\n\nDone.")
	}
}

func FuzzParseGLMToolCalls(f *testing.F) {
	f.Add("get_weather<arg_key>location</arg_key><arg_value>NYC</arg_value>")
	f.Add("f<arg_key>a</arg_key><arg_value>1</arg_value></arg_key><arg_key>b</arg_key>")
	f.Add("f<arg_key>a</arg_key></arg_value><arg_value>1</arg_value>")
	f.Add("write_file<arg_key>body</arg_key><arg_value>line 1\nline 2</arg_value>\nDone.")
	f.Add("<tool_call>get_weather\n<arg_key>location</arg_key>\n<arg_value>NYC</arg_value>\n</tool_call>")
	f.Add("<tool_call>write_file<arg_key>content</arg_key><arg_value>a</arg_value></tool_call>")
	f.Fuzz(func(t *testing.T, s string) {
		parseGLMToolCalls(s)
		stripGLMToolCallLines(s)
		ParseToolCalls(s)
	})
}
