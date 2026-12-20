package message

import (
	"strings"
	"testing"
)

func TestParseToolCalls_SingleToolCall(t *testing.T) {
	response := `I'll help you with that.
<tool_call>
{"name": "add", "arguments": {"a": 15, "b": 27}}
</tool_call>
Let me calculate that for you.`

	calls := ParseToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(calls))
	}

	if calls[0].Function.Name != "add" {
		t.Errorf("expected function name 'add', got '%s'", calls[0].Function.Name)
	}

	if calls[0].Function.Arguments["a"] != "15" {
		t.Errorf("expected argument 'a' to be '15', got '%s'", calls[0].Function.Arguments["a"])
	}

	if calls[0].Function.Arguments["b"] != "27" {
		t.Errorf("expected argument 'b' to be '27', got '%s'", calls[0].Function.Arguments["b"])
	}

	if calls[0].Type != "function" {
		t.Errorf("expected type 'function', got '%s'", calls[0].Type)
	}
}

func TestParseToolCalls_MultipleToolCalls(t *testing.T) {
	response := `Let me solve this step by step.
<tool_call>
{"name": "add", "arguments": {"a": 15, "b": 27}}
</tool_call>
Now I'll multiply:
<tool_call>
{"name": "multiply", "arguments": {"a": 42, "b": 3}}
</tool_call>
Done!`

	calls := ParseToolCalls(response)

	if len(calls) != 2 {
		t.Fatalf("expected 2 tool calls, got %d", len(calls))
	}

	if calls[0].Function.Name != "add" {
		t.Errorf("expected first function name 'add', got '%s'", calls[0].Function.Name)
	}

	if calls[1].Function.Name != "multiply" {
		t.Errorf("expected second function name 'multiply', got '%s'", calls[1].Function.Name)
	}

	if calls[1].Function.Arguments["a"] != "42" {
		t.Errorf("expected argument 'a' to be '42', got '%s'", calls[1].Function.Arguments["a"])
	}

	if calls[1].Function.Arguments["b"] != "3" {
		t.Errorf("expected argument 'b' to be '3', got '%s'", calls[1].Function.Arguments["b"])
	}
}

func TestParseToolCalls_NoToolCalls(t *testing.T) {
	response := `The answer is 42. No tools needed for this one.`

	calls := ParseToolCalls(response)

	if len(calls) != 0 {
		t.Fatalf("expected 0 tool calls, got %d", len(calls))
	}
}

func TestParseToolCalls_StringArguments(t *testing.T) {
	response := `<tool_call>
{"name": "search", "arguments": {"query": "weather in Paris", "limit": "10"}}
</tool_call>`

	calls := ParseToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(calls))
	}

	if calls[0].Function.Name != "search" {
		t.Errorf("expected function name 'search', got '%s'", calls[0].Function.Name)
	}

	if calls[0].Function.Arguments["query"] != "weather in Paris" {
		t.Errorf("expected argument 'query' to be 'weather in Paris', got '%s'", calls[0].Function.Arguments["query"])
	}

	if calls[0].Function.Arguments["limit"] != "10" {
		t.Errorf("expected argument 'limit' to be '10', got '%s'", calls[0].Function.Arguments["limit"])
	}
}

func TestParseToolCalls_MixedArgumentTypes(t *testing.T) {
	response := `<tool_call>
{"name": "process", "arguments": {"name": "test", "count": 5, "ratio": 3.14}}
</tool_call>`

	calls := ParseToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(calls))
	}

	if calls[0].Function.Arguments["name"] != "test" {
		t.Errorf("expected argument 'name' to be 'test', got '%s'", calls[0].Function.Arguments["name"])
	}

	if calls[0].Function.Arguments["count"] != "5" {
		t.Errorf("expected argument 'count' to be '5', got '%s'", calls[0].Function.Arguments["count"])
	}

	if calls[0].Function.Arguments["ratio"] != "3.14" {
		t.Errorf("expected argument 'ratio' to be '3.14', got '%s'", calls[0].Function.Arguments["ratio"])
	}
}

func TestParseToolCalls_EmptyArguments(t *testing.T) {
	response := `<tool_call>
{"name": "get_time", "arguments": {}}
</tool_call>`

	calls := ParseToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(calls))
	}

	if calls[0].Function.Name != "get_time" {
		t.Errorf("expected function name 'get_time', got '%s'", calls[0].Function.Name)
	}

	if len(calls[0].Function.Arguments) != 0 {
		t.Errorf("expected 0 arguments, got %d", len(calls[0].Function.Arguments))
	}
}

func TestParseToolCalls_InvalidJSON(t *testing.T) {
	response := `<tool_call>
{"name": "broken", "arguments": {invalid json}
</tool_call>`

	calls := ParseToolCalls(response)

	if len(calls) != 0 {
		t.Fatalf("expected 0 tool calls for invalid JSON, got %d", len(calls))
	}
}

func TestParseToolCalls_IncompleteToolCall(t *testing.T) {
	response := `<tool_call>
{"name": "add", "arguments": {"a": 1, "b": 2}}
No closing tag here`

	calls := ParseToolCalls(response)

	if len(calls) != 0 {
		t.Fatalf("expected 0 tool calls for incomplete tag, got %d", len(calls))
	}
}

func TestParseToolCalls_NestedObjects(t *testing.T) {
	response := `<tool_call>
{"name": "complex", "arguments": {"data": {"nested": "value"}}}
</tool_call>`

	calls := ParseToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(calls))
	}

	// Nested objects should be marshaled back to JSON string
	if calls[0].Function.Arguments["data"] != `{"nested":"value"}` {
		t.Errorf("expected nested object as JSON string, got '%s'", calls[0].Function.Arguments["data"])
	}
}

func TestParseToolCalls_ArrayArgument(t *testing.T) {
	response := `<tool_call>
{"name": "batch", "arguments": {"items": [1, 2, 3]}}
</tool_call>`

	calls := ParseToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(calls))
	}

	// Arrays should be marshaled back to JSON string
	if calls[0].Function.Arguments["items"] != `[1,2,3]` {
		t.Errorf("expected array as JSON string, got '%s'", calls[0].Function.Arguments["items"])
	}
}

func TestParseToolCalls_WhitespaceHandling(t *testing.T) {
	response := `<tool_call>

    {"name": "add", "arguments": {"a": 1, "b": 2}}

</tool_call>`

	calls := ParseToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(calls))
	}

	if calls[0].Function.Name != "add" {
		t.Errorf("expected function name 'add', got '%s'", calls[0].Function.Name)
	}
}

func TestParseToolCalls_FloatPrecision(t *testing.T) {
	response := `<tool_call>
{"name": "calculate", "arguments": {"value": 123.456789}}
</tool_call>`

	calls := ParseToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(calls))
	}

	if calls[0].Function.Arguments["value"] != "123.456789" {
		t.Errorf("expected argument 'value' to be '123.456789', got '%s'", calls[0].Function.Arguments["value"])
	}
}

func TestParseToolCalls_ExactJSONNumbers(t *testing.T) {
	const args = `{"id":9007199254740993,"ids":[-9007199254740993,9223372036854775807]}`
	const call = `{"name":"lookup","arguments":` + args + `}`
	for _, tt := range []struct {
		name, response string
	}{
		{"standard", "<tool_call>" + call + "</tool_call>"},
		{"inline", "First " + call + " then reply."},
		{"Qwen", "<function=lookup>" + args + "</function>"},
		{"GPT", ".lookup <|message|>" + args},
		{"Mistral", "[TOOL_CALLS]lookup[ARGS]" + args},
		{"LFM", "<|tool_call_start|>[" + call + "]<|tool_call_end|>"},
		{"Olala", "<toolcalls><call><name>lookup</name><arguments>" + args + "</arguments></call></toolcalls>"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := ParseToolCalls(tt.response)
			if len(calls) != 1 || calls[0].Function.Name != "lookup" {
				t.Fatalf("expected one lookup call, got %+v", calls)
			}
			got := calls[0].Function.Arguments
			if got["id"] != "9007199254740993" || got["ids"] != "[-9007199254740993,9223372036854775807]" {
				t.Errorf("parsed arguments lost precision: %v", got)
			}
		})
	}
}

func TestParseToolCalls_JSONNumberRepair(t *testing.T) {
	response := `<tool_call>{"name":"scale","args":{"factor":1.234567890123456789e-8</tool_call>`
	calls := ParseToolCalls(response)
	if len(calls) != 1 || calls[0].Function.Arguments["factor"] != "1.234567890123456789e-8" {
		t.Fatalf("unexpected repaired call: %+v", calls)
	}
}

func TestParseToolCalls_TrailingJSONValue(t *testing.T) {
	response := `<tool_call>{"name":"scale","arguments":{"factor":2}}{}</tool_call>`
	if calls := ParseToolCalls(response); len(calls) != 0 {
		t.Fatalf("expected no calls, got %+v", calls)
	}
}

// ---- StripMarkup ----

func TestStripMarkup_ToolCallBlock(t *testing.T) {
	s := `<tool_call>{"name": "tool_movement", "arguments": {"command": "speak"}}</tool_call>Hello!`
	got := StripMarkup(s)
	if got != "Hello!" {
		t.Errorf("got %q, want %q", got, "Hello!")
	}
}

func TestStripMarkup_NoMarkup(t *testing.T) {
	s := "Just a normal sentence."
	got := StripMarkup(s)
	if got != s {
		t.Errorf("got %q, want %q", got, s)
	}
}

// ---- TextAfterToolCalls ----

func TestTextAfterToolCalls_Standard(t *testing.T) {
	// Thinking content precedes the tool call; spoken text follows.
	s := "Thinking Process:1.\nAnalyze the request.\n<tool_call>{\"name\":\"tool_movement\",\"arguments\":{\"command\":\"speak\"}}</tool_call>\nGreetings, human!"
	got := TextAfterToolCalls(s)
	if got != "Greetings, human!" {
		t.Errorf("got %q, want %q", got, "Greetings, human!")
	}
}

func TestTextAfterToolCalls_MultipleStandard(t *testing.T) {
	// Two tool calls; text after the last one should be returned.
	s := "<tool_call>{\"name\":\"tool_movement\",\"arguments\":{\"command\":\"speak\"}}</tool_call>Hello!<tool_call>{\"name\":\"tool_movement\",\"arguments\":{\"command\":\"wait\"}}</tool_call>Goodbye!"
	got := TextAfterToolCalls(s)
	if got != "Goodbye!" {
		t.Errorf("got %q, want %q", got, "Goodbye!")
	}
}

func TestTextAfterToolCalls_NoToolCalls(t *testing.T) {
	// No tool calls — whole string returned.
	s := "Just a normal sentence."
	got := TextAfterToolCalls(s)
	if got != s {
		t.Errorf("got %q, want %q", got, s)
	}
}

func TestTextAfterToolCalls_NoTextAfter(t *testing.T) {
	// Tool call at end — result is empty.
	s := "Thinking...\n<tool_call>{\"name\":\"tool_movement\",\"arguments\":{\"command\":\"speak\"}}</tool_call>"
	got := TextAfterToolCalls(s)
	if got != "" {
		t.Errorf("got %q, want %q", got, "")
	}
}

func TestTextAfterToolCalls_Qwen(t *testing.T) {
	s := "Thinking...\n<function=tool_movement>{\"command\":\"speak\"}</function>\nHello there!"
	got := TextAfterToolCalls(s)
	if got != "Hello there!" {
		t.Errorf("got %q, want %q", got, "Hello there!")
	}
}

func TestTextAfterToolCalls_Mistral(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "standard_without_closing_bracket",
			input: "Thinking...\n[TOOL_CALLS]get_weather[ARGS]{\"location\": \"NYC\"}\nThe weather is nice.",
			want:  "The weather is nice.",
		},
		{
			name:  "multiple_calls_without_closing_bracket",
			input: `Thinking... [TOOL_CALLS]get_weather[ARGS]{"location": "NYC"}[TOOL_CALLS]get_time[ARGS]{"tz": "UTC"}Done.`,
			want:  "Done.",
		},
		{
			name:  "with_closing_bracket",
			input: "Thinking...\n[TOOL_CALLS]get_weather[ARGS]{\"location\": \"NYC\"}[/TOOL_CALLS]\nDone.",
			want:  "Done.",
		},
		{
			name:  "no_text_after_call",
			input: "Thinking...\n[TOOL_CALLS]get_weather[ARGS]{\"location\": \"NYC\"}",
			want:  "",
		},
		{
			name:  "json_string_containing_marker_and_brace",
			input: `Thinking... [TOOL_CALLS]say[ARGS]{"text": "literal [TOOL_CALLS] and } here"}Tail`,
			want:  "Tail",
		},
		{
			name:  "json_string_containing_closing_bracket_without_outer_close",
			input: `Thinking... [TOOL_CALLS]say[ARGS]{"text": "tag [/TOOL_CALLS] inside"}Tail`,
			want:  "Tail",
		},
		{
			name:  "orphan_marker_in_prose_returns_unchanged",
			input: "Mentioning [TOOL_CALLS] in plain text.",
			want:  "Mentioning [TOOL_CALLS] in plain text.",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := TextAfterToolCalls(tc.input); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTextAfterToolCalls_GemmaQuotedBraces(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "call_marker_in_json_string",
			input: `Planning... call:save{text:"Phone call: Friday"} Done.`,
			want:  "Done.",
		},
		{
			name:  "call_example_in_gemma_string",
			input: `call:save{text:<|"|>Try call:read{id:4}<|"|>}Done.`,
			want:  "Done.",
		},
		{
			name:  "call_marker_in_last_argument_without_tail",
			input: `call:first{x:1} call:save{text:<|"|>A call: block ends with }<|"|>}`,
			want:  "",
		},
		{
			name:  "call_marker_in_trailing_text",
			input: `call:save{text:"hello"} Next call: Friday.`,
			want:  "Next call: Friday.",
		},
		{
			name:  "complete_call_after_unclosed_call",
			input: `call:first{x:1 call:second{y:2}Done.`,
			want:  "Done.",
		},
		{
			name:  "gemma_pipe_quote_unbalanced_brace",
			input: `Thinking... call:write{text:<|"|>close } brace<|"|>}Hello there!`,
			want:  "Hello there!",
		},
		{
			name:  "json_quote_unbalanced_brace",
			input: `Thinking... call:write{text:"close } brace"}Hello there!`,
			want:  "Hello there!",
		},
		{
			name:  "unquoted_value_with_paired_quotes_containing_brace",
			input: `call:say{text:it's a "} test", n:1}Tail`,
			want:  "Tail",
		},
		{
			name:  "embedded_gemma_token_before_space_and_quote",
			input: `call:say{text:<|"|>he said <|"|> "hi" ok<|"|>}Tail`,
			want:  "Tail",
		},
		{
			name:  "embedded_gemma_token_before_space_and_comma",
			input: `call:say{text:<|"|>a <|"|> , b<|"|>}Tail`,
			want:  "Tail",
		},
		{
			name:  "embedded_gemma_token_before_space_and_word_colon",
			input: `call:say{text:<|"|>x <|"|> note: y<|"|>}Tail`,
			want:  "Tail",
		},
		{
			name:  "unclosed_stray_quote_in_unquoted_value",
			input: `call:say{text:<|"|>ok<|"|>, note:say "hi}Tail`,
			want:  "Tail",
		},
		{
			name:  "unclosed_stray_quote_with_later_quote_in_tail_fallback",
			input: `call:say{text:<|"|>ok<|"|>, note:say "hi}Tail "later"`,
			want:  `Tail "later"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := TextAfterToolCalls(tc.input); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseToolCalls_NegativeNumbers(t *testing.T) {
	response := `<tool_call>
{"name": "subtract", "arguments": {"a": -10, "b": -5.5}}
</tool_call>`

	calls := ParseToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(calls))
	}

	if calls[0].Function.Arguments["a"] != "-10" {
		t.Errorf("expected argument 'a' to be '-10', got '%s'", calls[0].Function.Arguments["a"])
	}

	if calls[0].Function.Arguments["b"] != "-5.5" {
		t.Errorf("expected argument 'b' to be '-5.5', got '%s'", calls[0].Function.Arguments["b"])
	}
}

func TestParseToolCalls_EmptyResponse(t *testing.T) {
	response := ``

	calls := ParseToolCalls(response)

	if len(calls) != 0 {
		t.Fatalf("expected 0 tool calls for empty response, got %d", len(calls))
	}
}

func TestParseToolCalls_OnlyOpeningTag(t *testing.T) {
	// Phi-4 and similar models emit <tool_call>{JSON} without a closing tag
	// when generation is halted by a stop token. We must parse these anyway.
	response := "<tool_call>\n{\"name\": \"test\", \"arguments\": {}}"

	calls := ParseToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 tool call for unclosed tag with valid JSON, got %d", len(calls))
	}
	if calls[0].Function.Name != "test" {
		t.Errorf("expected name %q, got %q", "test", calls[0].Function.Name)
	}
}

func TestParseToolCalls_OnlyClosingTag(t *testing.T) {
	response := `{"name": "test", "arguments": {}}
</tool_call>`

	calls := ParseToolCalls(response)

	if len(calls) != 0 {
		t.Fatalf("expected 0 tool calls for missing opening tag, got %d", len(calls))
	}
}

func TestParseToolCalls_BooleanArguments(t *testing.T) {
	response := `<tool_call>
{"name": "toggle", "arguments": {"enabled": true, "verbose": false}}
</tool_call>`

	calls := ParseToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(calls))
	}

	if calls[0].Function.Arguments["enabled"] != "true" {
		t.Errorf("expected argument 'enabled' to be 'true', got '%s'", calls[0].Function.Arguments["enabled"])
	}

	if calls[0].Function.Arguments["verbose"] != "false" {
		t.Errorf("expected argument 'verbose' to be 'false', got '%s'", calls[0].Function.Arguments["verbose"])
	}
}

// ---- ParseToolCalls: inline JSON format ({"name":"...","args":{...}}) ----

func TestParseToolCalls_InlineJSON_ArgsField(t *testing.T) {
	// Model emits bare JSON with "args" instead of "arguments".
	response := `{"name": "tool_movement", "args": {"command": "speak"}}`
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Name != "tool_movement" {
		t.Errorf("name: got %q, want %q", calls[0].Function.Name, "tool_movement")
	}
	if calls[0].Function.Arguments["command"] != "speak" {
		t.Errorf("command: got %q, want %q", calls[0].Function.Arguments["command"], "speak")
	}
}

func TestParseToolCalls_InlineJSON_WithNumericArg(t *testing.T) {
	response := `{"name": "tool_movement", "args": {"command": "slowlook", "angle": 140}}`
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Arguments["command"] != "slowlook" {
		t.Errorf("command: got %q", calls[0].Function.Arguments["command"])
	}
	if calls[0].Function.Arguments["angle"] != "140" {
		t.Errorf("angle: got %q, want %q", calls[0].Function.Arguments["angle"], "140")
	}
}

func TestParseToolCalls_InlineJSON_EmbeddedInText(t *testing.T) {
	// Model emits JSON tool call followed by toolresult and <turn> separator then speech.
	response := `{"name": "tool_movement", "args": {"command": "speak"}}<toolresult>{"status": "success"}</toolresult><turn>Hello there!`
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Arguments["command"] != "speak" {
		t.Errorf("command: got %q", calls[0].Function.Arguments["command"])
	}
}

func TestParseToolCalls_InlineJSON_ArgumentsField(t *testing.T) {
	// Also handle "arguments" (standard field name) in inline JSON format.
	response := `{"name": "tool_movement", "arguments": {"command": "wait"}}`
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Arguments["command"] != "wait" {
		t.Errorf("command: got %q", calls[0].Function.Arguments["command"])
	}
}

func TestParseToolCalls_InlineJSON_NoToolCallField(t *testing.T) {
	// JSON with "name" but no "args"/"arguments" must NOT be treated as tool call.
	response := `{"name": "Alice", "age": 30}`
	calls := ParseToolCalls(response)
	if len(calls) != 0 {
		t.Fatalf("expected 0 calls, got %d", len(calls))
	}
}

func TestParseToolCalls_InlineJSON_SpacesInName(t *testing.T) {
	// Names with spaces are natural text, not tool calls.
	response := `{"name": "Alice Smith", "args": {"x": "y"}}`
	calls := ParseToolCalls(response)
	if len(calls) != 0 {
		t.Fatalf("expected 0 calls, got %d", len(calls))
	}
}

func TestParseToolCalls_InlineJSON_EmptyArgsRejected(t *testing.T) {
	// {"args":{}} with no keys must NOT produce a tool call (missing required args).
	response := `{"name": "tool_movement", "args": {}}`
	calls := ParseToolCalls(response)
	if len(calls) != 0 {
		t.Fatalf("expected 0 calls for empty args, got %d", len(calls))
	}
}

// TestParseToolCalls_CorruptedQwenOpener covers the pattern where the model
// emits `{"function=name>` instead of `<function=name>` inside a <tool_call>
// block — i.e. the `<` is corrupted to `{"`.
func TestParseToolCalls_CorruptedQwenOpener(t *testing.T) {
	response := "<tool_call>\n{\"function=tool_movement>\n<parameter=command>\nspeak\n</parameter>\n<parameter=angle>\n100\n</parameter>\n</function>\n</tool_call>"

	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Name != "tool_movement" {
		t.Errorf("name: got %q, want %q", calls[0].Function.Name, "tool_movement")
	}
	if calls[0].Function.Arguments["command"] != "speak" {
		t.Errorf("command: got %q, want %q", calls[0].Function.Arguments["command"], "speak")
	}
	if calls[0].Function.Arguments["angle"] != "100" {
		t.Errorf("angle: got %q, want %q", calls[0].Function.Arguments["angle"], "100")
	}
}

// TestParseToolCalls_TruncatedJSON covers the pattern emitted by some Qwen
// fine-tune models where the closing `}` of the outer JSON object is dropped,
// causing a standard json.Unmarshal to fail. repairJSON should recover it.
func TestParseToolCalls_TruncatedJSON(t *testing.T) {
	// Missing outer closing brace — exactly what was observed in production logs.
	response := "<tool_call>\n{\"name\": \"tool_movement\", \"arguments\": {\"command\": \"speak\"}}\n</tool_call>"
	// Also test the truly truncated variant (outer `}` absent).
	truncated := "<tool_call>\n{\"name\": \"tool_movement\", \"arguments\": {\"command\": \"speak\"}\n</tool_call>"

	for _, tc := range []struct {
		name  string
		input string
	}{
		{"valid", response},
		{"truncated", truncated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := ParseToolCalls(tc.input)
			if len(calls) != 1 {
				t.Fatalf("expected 1 call, got %d", len(calls))
			}
			if calls[0].Function.Name != "tool_movement" {
				t.Errorf("name: got %q, want %q", calls[0].Function.Name, "tool_movement")
			}
			if calls[0].Function.Arguments["command"] != "speak" {
				t.Errorf("command: got %q, want %q", calls[0].Function.Arguments["command"], "speak")
			}
		})
	}
}

// TestParseToolCalls_NestedArguments covers the pattern where some Qwen
// fine-tune models wrap the actual arguments inside an extra "arguments" or
// "parameters" sub-object, e.g.:
//
//	{"name":"tool_movement","arguments":{"command":"look","arguments":{"angle":90}}}
//
// flattenNestedArguments should promote the nested values to the top level.
func TestParseToolCalls_NestedArguments(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantCmd   string
		wantAngle string
	}{
		{
			name:      "nested_arguments_key",
			input:     "<tool_call>\n{\"name\": \"tool_movement\", \"arguments\": {\"command\": \"look\", \"arguments\": {\"angle\": 90}}}\n</tool_call>",
			wantCmd:   "look",
			wantAngle: "90",
		},
		{
			name:      "nested_parameters_key",
			input:     "<tool_call>\n{\"name\": \"tool_movement\", \"arguments\": {\"command\": \"look\", \"parameters\": {\"angle\": 45}}}\n</tool_call>",
			wantCmd:   "look",
			wantAngle: "45",
		},
		{
			name:    "truncated_nested",
			input:   "<tool_call>\n{\"name\": \"tool_movement\", \"arguments\": {\"command\": \"speak\", \"arguments\": {\"angle\": 90}}\n</tool_call>",
			wantCmd: "speak",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := ParseToolCalls(tc.input)
			if len(calls) != 1 {
				t.Fatalf("expected 1 call, got %d", len(calls))
			}
			if calls[0].Function.Name != "tool_movement" {
				t.Errorf("name: got %q, want %q", calls[0].Function.Name, "tool_movement")
			}
			if calls[0].Function.Arguments["command"] != tc.wantCmd {
				t.Errorf("command: got %q, want %q", calls[0].Function.Arguments["command"], tc.wantCmd)
			}
			if tc.wantAngle != "" && calls[0].Function.Arguments["angle"] != tc.wantAngle {
				t.Errorf("angle: got %q, want %q", calls[0].Function.Arguments["angle"], tc.wantAngle)
			}
		})
	}
}

func TestParseToolCalls_Phi4_PipeToolCallTag_Unclosed(t *testing.T) {
	// Phi-4 uses <|tool_call>{JSON} without a closing tag.
	response := "Hello, human. I am performing optimally today.<|tool_call>{\"name\": \"slowlook\", \"arguments\": {\"angle\": 90}}"

	calls := ParseToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(calls))
	}
	if calls[0].Function.Name != "slowlook" {
		t.Errorf("expected name %q, got %q", "slowlook", calls[0].Function.Name)
	}
	if calls[0].Function.Arguments["angle"] != "90" {
		t.Errorf("expected angle %q, got %q", "90", calls[0].Function.Arguments["angle"])
	}
}

func TestRepairJSON_NestedNestingOrder(t *testing.T) {
	// Object nested inside an array must close `}` before `]`.
	truncated := `{"name":"search","arguments":{"filters":[{"tag":"go"`
	got := repairJSON(truncated)
	want := `{"name":"search","arguments":{"filters":[{"tag":"go"}]}}`
	if got != want {
		t.Fatalf("repairJSON:\ngot  %s\nwant %s", got, want)
	}

	// End-to-end recovery via ParseToolCalls.
	calls := ParseToolCalls("<tool_call>\n" + truncated + "\n</tool_call>")
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Name != "search" {
		t.Errorf("name: got %q, want %q", calls[0].Function.Name, "search")
	}
	if calls[0].Function.Arguments["filters"] != `[{"tag":"go"}]` {
		t.Errorf("filters: got %q, want %q", calls[0].Function.Arguments["filters"], `[{"tag":"go"}]`)
	}
}

func TestParseToolCalls_StrayLeadingClosingTag(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantName string
		wantArg  string
	}{
		{
			name:     "closed_block_after_stray_close",
			input:    "</tool_call>\n<tool_call>{\"name\":\"ping\",\"arguments\":{\"host\":\"localhost\"}}</tool_call>",
			wantName: "ping",
			wantArg:  "localhost",
		},
		{
			name:     "unclosed_block_after_stray_close",
			input:    "</tool_call>\n<tool_call>{\"name\":\"ping\",\"arguments\":{\"host\":\"localhost\"}}",
			wantName: "ping",
			wantArg:  "localhost",
		},
		{
			name:     "wrapped_qwen_after_stray_close_not_duplicated",
			input:    "</tool_call>\n<tool_call><function=ping><parameter=host>localhost</parameter></function></tool_call>",
			wantName: "ping",
			wantArg:  "localhost",
		},
		{
			name:     "unclosed_wrapped_qwen_not_duplicated",
			input:    "<tool_call><function=ping><parameter=host>localhost</parameter></function>",
			wantName: "ping",
			wantArg:  "localhost",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := ParseToolCalls(tc.input)
			if len(calls) != 1 {
				t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
			}
			if calls[0].Function.Name != tc.wantName {
				t.Errorf("name: got %q, want %q", calls[0].Function.Name, tc.wantName)
			}
			if calls[0].Function.Arguments["host"] != tc.wantArg {
				t.Errorf("host: got %q, want %q", calls[0].Function.Arguments["host"], tc.wantArg)
			}
		})
	}
}

func TestParseToolCalls_UnclosedToolCallMultipleQwenFunctions(t *testing.T) {
	input := "<tool_call><function=a><parameter=x>1</parameter></function><function=b><parameter=y>2</parameter></function>"
	calls := ParseToolCalls(input)
	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d (%+v)", len(calls), calls)
	}
	if calls[0].Function.Name != "a" || calls[0].Function.Arguments["x"] != "1" {
		t.Errorf("call[0]: got %+v, want a(x=1)", calls[0])
	}
	if calls[1].Function.Name != "b" || calls[1].Function.Arguments["y"] != "2" {
		t.Errorf("call[1]: got %+v, want b(y=2)", calls[1])
	}
}

func TestParseToolCalls_StandardTagsInsideJSONStrings(t *testing.T) {
	tests := []struct {
		name     string
		response string
		wantName string
		wantArgs map[string]string
		wantText string
	}{
		{
			name:     "embedded open and close tags with escapes",
			response: `Before. <tool_call>{"name": "write_doc", "arguments": {"doc": "example <tool_call>{}</tool_call>", "quoted": "say \"</tool_call>\"", "path": "C:\\tmp\\", "ok": true}}</tool_call> After.`,
			wantName: "write_doc",
			wantArgs: map[string]string{
				"doc":    "example <tool_call>{}</tool_call>",
				"quoted": `say "</tool_call>"`,
				"path":   `C:\tmp\`,
				"ok":     "true",
			},
			wantText: "Before.  After.",
		},
		{
			name:     "truncated json with embedded close tag",
			response: `Before. <tool_call>{"name": "write_doc", "arguments": {"doc": "a </tool_call> b"}`,
			wantName: "write_doc",
			wantArgs: map[string]string{
				"doc": "a </tool_call> b",
			},
			wantText: "Before.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := ParseToolCalls(tt.response)
			if len(calls) != 1 {
				t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
			}
			if calls[0].Function.Name != tt.wantName {
				t.Errorf("name: got %q, want %q", calls[0].Function.Name, tt.wantName)
			}
			for k, want := range tt.wantArgs {
				if got := calls[0].Function.Arguments[k]; got != want {
					t.Errorf("arg %q: got %q, want %q", k, got, want)
				}
			}
			if got := StripMarkup(tt.response); got != tt.wantText {
				t.Errorf("StripMarkup: got %q, want %q", got, tt.wantText)
			}
		})
	}
}

func TestParseToolCalls_StandardMissingCloseBeforeNextOpen(t *testing.T) {
	tests := []struct {
		name     string
		response string
		wantText string
	}{
		{
			name:     "json blocks missing first closing tag",
			response: `<tool_call>{"name": "speak", "arguments": {"text": "hi"}}<tool_call>{"name": "move", "arguments": {"angle": 90}}</tool_call> Done.`,
			wantText: "Done.",
		},
		{
			name:     "truncated json block before second open tag",
			response: `<tool_call>{"name": "speak", "arguments": {"text": "hi"}<tool_call>{"name": "move", "arguments": {"angle": 90}}</tool_call> Done.`,
			wantText: "Done.",
		},
		{
			name:     "json blocks with empty second args missing first close tag",
			response: `<tool_call>{"name": "speak", "arguments": {"text": "hi"}}<tool_call>{ "name": "move", "arguments": {} }</tool_call> Done.`,
			wantText: "Done.",
		},
		{
			name:     "glm blocks missing first closing tag",
			response: `<tool_call>speak<arg_key>text</arg_key><arg_value>hi</arg_value><tool_call>move<arg_key>angle</arg_key><arg_value>90</arg_value></tool_call> Done.`,
			wantText: "Done.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := ParseToolCalls(tt.response)
			if len(calls) != 2 {
				t.Fatalf("expected 2 calls, got %d (%+v)", len(calls), calls)
			}
			if calls[0].Function.Name != "speak" || calls[0].Function.Arguments["text"] != "hi" {
				t.Errorf("call[0]: got %+v", calls[0])
			}
			if calls[1].Function.Name != "move" {
				t.Errorf("call[1]: got %+v", calls[1])
			}
			if got := StripMarkup(tt.response); got != tt.wantText {
				t.Errorf("StripMarkup: got %q, want %q", got, tt.wantText)
			}
		})
	}
}

func TestParseToolCalls_StandardSelfClosingTag(t *testing.T) {
	response := `<tool_call>{"name": "speak", "arguments": {"text": "hi"}}<tool_call> Hello!`
	calls := ParseToolCalls(response)
	if len(calls) != 1 || calls[0].Function.Name != "speak" || calls[0].Function.Arguments["text"] != "hi" {
		t.Fatalf("got %+v, want speak(text=hi)", calls)
	}
	if got := StripMarkup(response); got != "Hello!" {
		t.Errorf("StripMarkup: got %q, want %q", got, "Hello!")
	}
}

func TestParseToolCalls_StandardUnclosedJSONStringFallsBack(t *testing.T) {
	tests := []struct {
		name      string
		response  string
		wantCalls []string
		wantB     string
		wantText  string
	}{
		{
			name:      "unclosed string preserves later call and trailing text",
			response:  `<tool_call>{"name":"f","arguments":{"a":"x}</tool_call><tool_call>{"name":"g","arguments":{"b":2}}</tool_call> after`,
			wantCalls: []string{"g"},
			wantB:     "2",
			wantText:  "after",
		},
		{
			name:      "unclosed string preserves trailing quote and comma",
			response:  `<tool_call>{"name":"f","arguments":{"a":"x}</tool_call> a 12", wide`,
			wantCalls: nil,
			wantText:  `a 12", wide`,
		},
		{
			name:      "unclosed string preserves trailing quote comma and brace",
			response:  `<tool_call>{"name":"f","arguments":{"a":"x}</tool_call> a 12", wide }`,
			wantCalls: nil,
			wantText:  `a 12", wide }`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := ParseToolCalls(tt.response)
			if len(calls) != len(tt.wantCalls) {
				t.Fatalf("expected %d calls, got %d (%+v)", len(tt.wantCalls), len(calls), calls)
			}
			for i, wantName := range tt.wantCalls {
				if calls[i].Function.Name != wantName {
					t.Errorf("call[%d] name: got %q, want %q", i, calls[i].Function.Name, wantName)
				}
			}
			if tt.wantB != "" && calls[len(calls)-1].Function.Arguments["b"] != tt.wantB {
				t.Errorf("b: got %q, want %q", calls[len(calls)-1].Function.Arguments["b"], tt.wantB)
			}
			if got := StripMarkup(tt.response); got != tt.wantText {
				t.Errorf("StripMarkup: got %q, want %q", got, tt.wantText)
			}
		})
	}
}

func TestParseToolCalls_InlineJSON_SpacingAndKeyOrder(t *testing.T) {
	tests := []struct {
		name     string
		response string
		wantName string
		wantCmd  string
		wantText string
	}{
		{
			name:     "spaces after brace and before colon",
			response: `{ "name" : "tool_movement", "args" : {"command": "speak"} } Hello!`,
			wantName: "tool_movement",
			wantCmd:  "speak",
			wantText: "Hello!",
		},
		{
			name:     "arguments before name",
			response: `{"arguments": {"command": "wait"}, "name": "tool_movement"} Done.`,
			wantName: "tool_movement",
			wantCmd:  "wait",
			wantText: "Done.",
		},
		{
			name:     "preceded by stray opening brace in prose",
			response: `Note {draft} {"name": "tool_movement", "args": {"command": "look"}} OK.`,
			wantName: "tool_movement",
			wantCmd:  "look",
			wantText: "Note {draft}  OK.",
		},
		{
			name:     "preceded by unclosed brace in prose",
			response: `Note {unclosed {"name": "tool_movement", "args": {"command": "look"}} OK.`,
			wantName: "tool_movement",
			wantCmd:  "look",
			wantText: "Note {unclosed  OK.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := ParseToolCalls(tt.response)
			if len(calls) != 1 || calls[0].Function.Name != tt.wantName || calls[0].Function.Arguments["command"] != tt.wantCmd {
				t.Fatalf("ParseToolCalls: got %+v, want %s(command=%s)", calls, tt.wantName, tt.wantCmd)
			}
			if got := StripMarkup(tt.response); got != tt.wantText {
				t.Errorf("StripMarkup: got %q, want %q", got, tt.wantText)
			}
		})
	}
}

func TestParseToolCalls_InlineJSON_NestedToolCalls(t *testing.T) {
	tests := []struct {
		name     string
		response string
		wantName string
		wantArgK string
		wantArgV string
		wantText string
	}{
		{
			name:     "nested inside tool_calls envelope",
			response: `{"tool_calls":[{"name":"get","arguments":{"a":1}}]}`,
			wantName: "get",
			wantArgK: "a",
			wantArgV: "1",
			wantText: `{"tool_calls":[]}`,
		},
		{
			name:     "nested with arguments key before name",
			response: `{"tool_calls":[{"arguments":{"a":1},"name":"get"}]}`,
			wantName: "get",
			wantArgK: "a",
			wantArgV: "1",
			wantText: `{"tool_calls":[]}`,
		},
		{
			name:     "malformed outer candidate steps one byte and recovers inner call",
			response: `{"name": broken {"name":"get","args":{"a":1}}}`,
			wantName: "get",
			wantArgK: "a",
			wantArgV: "1",
			wantText: `{"name": broken }`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := ParseToolCalls(tt.response)
			if len(calls) != 1 || calls[0].Function.Name != tt.wantName || calls[0].Function.Arguments[tt.wantArgK] != tt.wantArgV {
				t.Fatalf("ParseToolCalls: got %+v, want %s(%s=%s)", calls, tt.wantName, tt.wantArgK, tt.wantArgV)
			}
			if got := StripMarkup(tt.response); got != tt.wantText {
				t.Errorf("StripMarkup: got %q, want %q", got, tt.wantText)
			}
		})
	}
}

func TestParseToolCalls_InlineJSON_ValidNonToolObjectSkippedWhole(t *testing.T) {
	noCallInputs := []struct {
		name  string
		input string
	}{
		{
			name:  "data object with whitespace name and call-shaped args",
			input: `Data {"name": "John Smith", "args": {"name":"f","args":{"a":"b"}}} end.`,
		},
		{
			name:  "data object with args before whitespace name",
			input: `Data {"args": {"name":"f","args":{"a":"b"}}, "name": "John Smith"} end.`,
		},
		{
			name:  "data object with non-string name and call-shaped args",
			input: `Data {"name": 123, "args": {"name":"f","args":{"a":"b"}}} end.`,
		},
		{
			name:  "valid non-tool object with name key and nested call-shaped element",
			input: `{"name":"wrapper","calls":[{"name":"get","args":{"a":1}}]}`,
		},
	}

	for _, tc := range noCallInputs {
		t.Run(tc.name, func(t *testing.T) {
			if calls := ParseToolCalls(tc.input); len(calls) != 0 {
				t.Fatalf("expected 0 calls, got %+v", calls)
			}
			if got := StripMarkup(tc.input); got != tc.input {
				t.Errorf("StripMarkup modified valid non-tool JSON:\n got: %q\nwant: %q", got, tc.input)
			}
		})
	}

	t.Run("skips valid non-tool object then parses following inline call", func(t *testing.T) {
		in := `Data {"name": "John Smith", "args": {"name":"f","args":{"a":"b"}}} {"name":"real","args":{"x":"1"}}`
		calls := ParseToolCalls(in)
		if len(calls) != 1 || calls[0].Function.Name != "real" || calls[0].Function.Arguments["x"] != "1" {
			t.Fatalf("ParseToolCalls: got %+v, want [real(x=1)]", calls)
		}
		wantStrip := `Data {"name": "John Smith", "args": {"name":"f","args":{"a":"b"}}}`
		if got := StripMarkup(in); got != wantStrip {
			t.Errorf("StripMarkup:\n got: %q\nwant: %q", got, wantStrip)
		}
	})
}

func TestParseToolCalls_InlineJSON_ManyUnclosedBraces(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		wantCalls int
		wantStrip string
	}{
		{
			name:      "20000 unclosed braces",
			input:     strings.Repeat("{", 20000),
			wantCalls: 0,
			wantStrip: strings.Repeat("{", 20000),
		},
		{
			name:      "unclosed brace followed by 20000 brace pairs",
			input:     "{" + strings.Repeat("{a}", 20000),
			wantCalls: 0,
			wantStrip: "{" + strings.Repeat("{a}", 20000),
		},
		{
			name:      "20000 unclosed name prefixes followed by valid inline call",
			input:     strings.Repeat(`{"name":`, 20000) + `{"name":"get","args":{"a":1}}`,
			wantCalls: 1,
			wantStrip: strings.Repeat(`{"name":`, 20000),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls := ParseToolCalls(tc.input)
			if len(calls) != tc.wantCalls {
				t.Fatalf("expected %d calls, got %d", tc.wantCalls, len(calls))
			}
			if tc.wantCalls == 1 && (calls[0].Function.Name != "get" || calls[0].Function.Arguments["a"] != "1") {
				t.Errorf("call[0]: got %+v, want get(a=1)", calls[0])
			}
			if got := StripMarkup(tc.input); got != tc.wantStrip {
				t.Errorf("StripMarkup len=%d, want len=%d", len(got), len(tc.wantStrip))
			}
		})
	}
}

func BenchmarkInlineJSON_UnclosedBraces(b *testing.B) {
	inputs := []struct {
		name string
		text string
	}{
		{"20k_unclosed_braces", strings.Repeat("{", 20000)},
		{"brace_plus_20k_pairs", "{" + strings.Repeat("{a}", 20000)},
		{"20k_unclosed_name_plus_call", strings.Repeat(`{"name":`, 20000) + `{"name":"get","args":{"a":1}}`},
	}
	for _, in := range inputs {
		b.Run(in.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				_ = ParseToolCalls(in.text)
				_ = StripMarkup(in.text)
			}
		})
	}
}

func FuzzParseStandardAndInlineToolCalls(f *testing.F) {
	f.Add(`<tool_call>{"name":"write_doc","arguments":{"doc":"<tool_call>{}</tool_call>"}}</tool_call> After.`)
	f.Add(`<tool_call>{"name":"f","arguments":{"a":"x}</tool_call> a 12", wide`)
	f.Add(`<tool_call>{"name":"a","arguments":{"x":1}}<tool_call>{"name":"b","arguments":{"y":2}}</tool_call>`)
	f.Add(`{ "arguments": {"command": "speak"}, "name": "tool_movement" } Hello!`)
	f.Fuzz(func(t *testing.T, s string) {
		parseStandardToolCalls(s)
		stripStandardToolCallBlocks(s)
		parseInlineJSONToolCalls(s)
		stripInlineJSONToolCallBlocks(s)
		ParseToolCalls(s)
		StripMarkup(s)
	})
}
