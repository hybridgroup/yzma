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

func FuzzParseGLMToolCalls(f *testing.F) {
	f.Add("get_weather<arg_key>location</arg_key><arg_value>NYC</arg_value>")
	f.Add("f<arg_key>a</arg_key><arg_value>1</arg_value></arg_key><arg_key>b</arg_key>")
	f.Add("f<arg_key>a</arg_key></arg_value><arg_value>1</arg_value>")
	f.Add("write_file<arg_key>body</arg_key><arg_value>line 1\nline 2</arg_value>\nDone.")
	f.Fuzz(func(t *testing.T, s string) {
		parseGLMToolCalls(s)
		stripGLMToolCallLines(s)
	})
}
