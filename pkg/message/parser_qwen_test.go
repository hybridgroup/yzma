package message

import (
	"testing"
)

func TestParseQwenToolCalls_Single(t *testing.T) {
	response := "<function=get_weather>\n<parameter=location>\nNYC\n</parameter>\n</function>"

	calls := parseQwenToolCalls(response)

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

func TestParseQwenToolCalls_MultipleParameters(t *testing.T) {
	response := "<function=search>\n<parameter=query>\nGo language\n</parameter>\n<parameter=limit>\n10\n</parameter>\n</function>"

	calls := parseQwenToolCalls(response)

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

func TestParseQwenToolCalls_MultipleCalls(t *testing.T) {
	response := "<function=get_weather>\n<parameter=location>\nNYC\n</parameter>\n</function>" +
		"<function=get_time>\n<parameter=timezone>\nUTC\n</parameter>\n</function>"

	calls := parseQwenToolCalls(response)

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

func TestParseQwenToolCalls_NoParameters(t *testing.T) {
	response := "<function=get_time>\n</function>"

	calls := parseQwenToolCalls(response)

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

func TestParseQwenToolCalls_NoMatch(t *testing.T) {
	response := "The answer is 42."

	calls := parseQwenToolCalls(response)

	if len(calls) != 0 {
		t.Fatalf("expected 0 calls, got %d", len(calls))
	}
}

func TestParseQwenToolCalls_ViaParseTool(t *testing.T) {
	// Verify parseToolCalls routes correctly to the Qwen parser.
	content := "<function=add>\n<parameter=a>\n15\n</parameter>\n<parameter=b>\n27\n</parameter>\n</function>"

	calls := parseToolCalls(content)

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

func TestParseQwenToolCalls_TextBeforeFunctionBlocks(t *testing.T) {
	// Qwen models often emit spoken text first, then function blocks.
	// ParseToolCalls must detect and parse the function blocks even when
	// the response does not start with <function=.
	response := "I'm doing wonderfully today!\n" +
		"<function=tool_movement>\n<parameter=command>\nspeak\n</parameter>\n</function>\n" +
		"<function=tool_movement>\n<parameter=command>\nwait\n</parameter>\n</function>\n"

	calls := ParseToolCalls(response)

	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d", len(calls))
	}
	if calls[0].Function.Name != "tool_movement" {
		t.Errorf("call[0] name: got %q, want %q", calls[0].Function.Name, "tool_movement")
	}
	if calls[0].Function.Arguments["command"] != "speak" {
		t.Errorf("call[0] command: got %q, want %q", calls[0].Function.Arguments["command"], "speak")
	}
	if calls[1].Function.Arguments["command"] != "wait" {
		t.Errorf("call[1] command: got %q, want %q", calls[1].Function.Arguments["command"], "wait")
	}
}

func TestParseQwenToolCalls_JSONBody(t *testing.T) {
	response := "Thinking...\n<function=tool_movement>{\"command\":\"speak\",\"angle\":90}</function>\nHello there!"

	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
	}
	if calls[0].Function.Name != "tool_movement" {
		t.Errorf("name: got %q, want %q", calls[0].Function.Name, "tool_movement")
	}
	if calls[0].Function.Arguments["command"] != "speak" {
		t.Errorf("command: got %q, want %q", calls[0].Function.Arguments["command"], "speak")
	}
	if calls[0].Function.Arguments["angle"] != "90" {
		t.Errorf("angle: got %q, want %q", calls[0].Function.Arguments["angle"], "90")
	}
}

func TestParseQwenToolCalls_JSONBodyTruncatedAndEmbeddedCloseTag(t *testing.T) {
	truncated := "<function=tool_movement>{\"command\":\"speak\",\"arguments\":{\"angle\":45}</function>"
	calls := parseQwenToolCalls(truncated)
	if len(calls) != 1 {
		t.Fatalf("truncated: expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Arguments["command"] != "speak" || calls[0].Function.Arguments["angle"] != "45" {
		t.Errorf("truncated args: got %+v, want command=speak angle=45", calls[0].Function.Arguments)
	}

	embedded := "<function=write_note>{\"text\":\"literal <parameter=k> and </function> tag\"}</function>Done."
	calls = ParseToolCalls(embedded)
	if len(calls) != 1 {
		t.Fatalf("embedded: expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Arguments["text"] != "literal <parameter=k> and </function> tag" {
		t.Errorf("embedded text: got %q, want %q", calls[0].Function.Arguments["text"], "literal <parameter=k> and </function> tag")
	}
	if stripped := StripMarkup(embedded); stripped != "Done." {
		t.Errorf("StripMarkup(embedded): got %q, want %q", stripped, "Done.")
	}
}

func TestParseQwenToolCalls_EmbeddedFunctionTagsInParameterValue(t *testing.T) {
	response := "Saving example.\n" +
		"<function=write_doc>\n" +
		"<parameter=path>guide.md</parameter>\n" +
		"<parameter=content>Format: <function=demo></function></parameter>\n" +
		"</function>\nAll set."

	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
	}
	if calls[0].Function.Name != "write_doc" {
		t.Errorf("name: got %q, want %q", calls[0].Function.Name, "write_doc")
	}
	if calls[0].Function.Arguments["path"] != "guide.md" {
		t.Errorf("path: got %q, want %q", calls[0].Function.Arguments["path"], "guide.md")
	}
	wantContent := "Format: <function=demo></function>"
	if calls[0].Function.Arguments["content"] != wantContent {
		t.Errorf("content: got %q, want %q", calls[0].Function.Arguments["content"], wantContent)
	}
	if stripped := StripMarkup(response); stripped != "Saving example.\n\nAll set." {
		t.Errorf("StripMarkup: got %q, want %q", stripped, "Saving example.\n\nAll set.")
	}
}

func TestParseQwenToolCalls_UnclosedProseHeaderDoesNotSwallowNextCall(t *testing.T) {
	response := "Use <function=example> syntax:\n" +
		"<function=get_weather>\n<parameter=location>\nNYC\n</parameter>\n</function>\nDone."

	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
	}
	if calls[0].Function.Name != "get_weather" {
		t.Errorf("name: got %q, want %q", calls[0].Function.Name, "get_weather")
	}
	if calls[0].Function.Arguments["location"] != "NYC" {
		t.Errorf("location: got %q, want %q", calls[0].Function.Arguments["location"], "NYC")
	}
	if stripped := StripMarkup(response); stripped != "Use <function=example> syntax:\n\nDone." {
		t.Errorf("StripMarkup: got %q, want %q", stripped, "Use <function=example> syntax:\n\nDone.")
	}
}

func TestParseBareQwenFunctionCalls_WrappedUnclosedAndEmbeddedTags(t *testing.T) {
	response := "<tool_call>{\"name\":\"first\",\"arguments\":{\"note\":\"<function=literal>\"}}</tool_call>\n" +
		"<function=second>\n<parameter=body>see <function=x></function></parameter>\n</function>"

	calls := ParseToolCalls(response)
	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d (%+v)", len(calls), calls)
	}
	if calls[0].Function.Name != "first" {
		t.Errorf("call[0] name: got %q, want %q", calls[0].Function.Name, "first")
	}
	if calls[1].Function.Name != "second" {
		t.Errorf("call[1] name: got %q, want %q", calls[1].Function.Name, "second")
	}
	if calls[1].Function.Arguments["body"] != "see <function=x></function>" {
		t.Errorf("call[1] body: got %q, want %q", calls[1].Function.Arguments["body"], "see <function=x></function>")
	}
}

func TestParseQwenToolCalls_SkipsEmptyParamNameAndInvalidMultilineHeader(t *testing.T) {
	response := "<function=broken\nheader>\n" +
		"<function=search>\n<parameter=>skip</parameter>\n<parameter=query>go</parameter>\n</function>"

	calls := parseQwenToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
	}
	if calls[0].Function.Name != "search" {
		t.Errorf("name: got %q, want %q", calls[0].Function.Name, "search")
	}
	if _, hasEmpty := calls[0].Function.Arguments[""]; hasEmpty {
		t.Errorf("unexpected empty parameter name in %+v", calls[0].Function.Arguments)
	}
	if calls[0].Function.Arguments["query"] != "go" {
		t.Errorf("query: got %q, want %q", calls[0].Function.Arguments["query"], "go")
	}

	// Trailing unclosed Qwen call at end of output is still stripped cleanly.
	truncatedTail := "Hold on.\n<function=get_weather>\n<parameter=location>\nNYC"
	if got := StripMarkup(truncatedTail); got != "Hold on." {
		t.Errorf("StripMarkup(truncatedTail): got %q, want %q", got, "Hold on.")
	}

	// An unclosed quote inside an earlier malformed JSON body does not swallow a later call.
	unclosedQuote := "<function=broken>{\"text\":\"unclosed\n<function=ok><parameter=k>v</parameter></function>"
	calls = parseQwenToolCalls(unclosedQuote)
	if len(calls) != 1 || calls[0].Function.Name != "ok" || calls[0].Function.Arguments["k"] != "v" {
		t.Errorf("unclosedQuote: got %+v, want single ok(k=v)", calls)
	}
}
