package message

import (
	"testing"
)

func TestParseLFMToolCalls_Single(t *testing.T) {
	response := `<|tool_call_start|>[get_weather(location="NYC")]<|tool_call_end|>`

	calls := parseLFMToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Type != "function" {
		t.Errorf("type: got %q, want %q", calls[0].Type, "function")
	}
	if calls[0].Function.Name != "get_weather" {
		t.Errorf("name: got %q, want %q", calls[0].Function.Name, "get_weather")
	}
	if calls[0].Function.Arguments["location"] != "NYC" {
		t.Errorf("location: got %q, want %q", calls[0].Function.Arguments["location"], "NYC")
	}
}

func TestParseLFMToolCalls_ArgumentTypes(t *testing.T) {
	response := `<|tool_call_start|>[move(command='look', angle=135, fast=True, slow=False, note=None, ` +
		`text='it\'s\na test', tags=["a", "b"], opts={"x": 1})]<|tool_call_end|>`

	calls := parseLFMToolCalls(response)

	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	want := map[string]string{
		"command": "look",
		"angle":   "135",
		"fast":    "true",
		"slow":    "false",
		"note":    "null",
		"text":    "it's\na test",
		"tags":    `["a", "b"]`,
		"opts":    `{"x": 1}`,
	}
	args := calls[0].Function.Arguments
	if len(args) != len(want) {
		t.Errorf("got %d arguments, want %d: %v", len(args), len(want), args)
	}
	for k, v := range want {
		if args[k] != v {
			t.Errorf("%s: got %q, want %q", k, args[k], v)
		}
	}
}

func TestParseLFMToolCalls_MultipleCalls(t *testing.T) {
	response := `<|tool_call_start|>[a(x="1, 2)"), b(), c(y=2)]<|tool_call_end|>`

	calls := parseLFMToolCalls(response)

	if len(calls) != 3 {
		t.Fatalf("expected 3 calls, got %d: %v", len(calls), calls)
	}
	for i, name := range []string{"a", "b", "c"} {
		if calls[i].Function.Name != name {
			t.Errorf("call %d name: got %q, want %q", i, calls[i].Function.Name, name)
		}
	}
	if calls[0].Function.Arguments["x"] != "1, 2)" {
		t.Errorf("x: got %q", calls[0].Function.Arguments["x"])
	}
	if len(calls[1].Function.Arguments) != 0 {
		t.Errorf("b args: got %v, want none", calls[1].Function.Arguments)
	}
	if calls[2].Function.Arguments["y"] != "2" {
		t.Errorf("y: got %q", calls[2].Function.Arguments["y"])
	}
}

func TestParseLFMToolCalls_MultipleBlocks(t *testing.T) {
	response := `<|tool_call_start|>[a()]<|tool_call_end|>Hello.<|tool_call_start|>[b()]<|tool_call_end|>`

	calls := parseLFMToolCalls(response)

	if len(calls) != 2 || calls[0].Function.Name != "a" || calls[1].Function.Name != "b" {
		t.Fatalf("got %v, want calls a and b", calls)
	}
}

func TestParseLFMToolCalls_Unclosed(t *testing.T) {
	response := `<|tool_call_start|>[get_weather(location="NYC")]`

	calls := parseLFMToolCalls(response)

	if len(calls) != 1 || calls[0].Function.Arguments["location"] != "NYC" {
		t.Fatalf("got %v, want one get_weather call", calls)
	}
}

func TestParseLFMToolCalls_JSON(t *testing.T) {
	tests := []string{
		`<|tool_call_start|>[{"name": "get_weather", "arguments": {"location": "NYC"}}]<|tool_call_end|>`,
		`<|tool_call_start|>{"name": "get_weather", "arguments": {"location": "NYC"}}<|tool_call_end|>`,
	}
	for _, response := range tests {
		calls := parseLFMToolCalls(response)
		if len(calls) != 1 {
			t.Fatalf("%s: expected 1 call, got %d", response, len(calls))
		}
		if calls[0].Function.Name != "get_weather" || calls[0].Function.Arguments["location"] != "NYC" {
			t.Errorf("%s: got %v", response, calls[0])
		}
	}
}

func TestParseLFMToolCalls_NoMatch(t *testing.T) {
	if calls := parseLFMToolCalls("Just some text."); len(calls) != 0 {
		t.Errorf("expected no calls, got %v", calls)
	}
}

func TestParseLFMToolCalls_ViaParseToolCalls(t *testing.T) {
	response := `<|tool_call_start|>[get_weather(location="NYC")]<|tool_call_end|>Checking the weather.`

	calls := ParseToolCalls(response)

	if len(calls) != 1 || calls[0].Function.Name != "get_weather" {
		t.Fatalf("got %v, want one get_weather call", calls)
	}
}

func TestLFMStripMarkup(t *testing.T) {
	response := `<|tool_call_start|>[get_weather(location="NYC")]<|tool_call_end|>Checking the weather.`

	if got := StripMarkup(response); got != "Checking the weather." {
		t.Errorf("StripMarkup: got %q", got)
	}
	if got := TextAfterToolCalls(response); got != "Checking the weather." {
		t.Errorf("TextAfterToolCalls: got %q", got)
	}
}

func TestLFMDetectFormat(t *testing.T) {
	if got := DetectFormat(`<|tool_call_start|>[a()]<|tool_call_end|>`); got != FormatLFM {
		t.Errorf("DetectFormat: got %v, want %v", got, FormatLFM)
	}
	if got := DetectFormatFromPath("models/LFM2.5-350M-Q4_K_M.gguf"); got != FormatLFM {
		t.Errorf("DetectFormatFromPath: got %v, want %v", got, FormatLFM)
	}
}

func TestLFMStopMarkers(t *testing.T) {
	markers := StopMarkersFor(nil, FormatLFM)
	for _, want := range []string{"<|im_start|>", "<|im_end|>", "<|tool_response_start|>"} {
		found := false
		for _, m := range markers {
			if m == want {
				found = true
			}
		}
		if !found {
			t.Errorf("missing stop marker %q", want)
		}
	}
}

func TestParseLFMToolCalls_PrettyJSONArray(t *testing.T) {
	response := "<|tool_call_start|>[\n  {\"name\": \"get_weather\", \"arguments\": {\"location\": \"NYC\"}},\n  {\"name\": \"get_time\", \"arguments\": {\"tz\": \"UTC\"}}\n]<|tool_call_end|>"
	calls := ParseToolCalls(response)
	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d (%+v)", len(calls), calls)
	}
	if calls[0].Function.Name != "get_weather" || calls[0].Function.Arguments["location"] != "NYC" {
		t.Errorf("call[0]: got %+v", calls[0])
	}
	if calls[1].Function.Name != "get_time" || calls[1].Function.Arguments["tz"] != "UTC" {
		t.Errorf("call[1]: got %+v", calls[1])
	}
}

func TestParseLFMToolCalls_MultilineAndTupleArgs(t *testing.T) {
	response := "<|tool_call_start|>[\n" +
		"  write_file(\n" +
		"    path=\n" +
		"      \"notes.txt\",\n" +
		"    content=\n" +
		"      \"hello, world)\",\n" +
		"    coords=(10, 20),\n" +
		"    nested=[1, (2, 3)],\n" +
		"    limit=5\n" +
		"  )\n" +
		"]<|tool_call_end|>"

	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
	}
	want := map[string]string{
		"path":    "notes.txt",
		"content": "hello, world)",
		"coords":  "(10, 20)",
		"nested":  "[1, (2, 3)]",
		"limit":   "5",
	}
	args := calls[0].Function.Arguments
	if len(args) != len(want) {
		t.Fatalf("got %d args (%+v), want %d (%+v)", len(args), args, len(want), want)
	}
	for k, v := range want {
		if args[k] != v {
			t.Errorf("%s: got %q, want %q", k, args[k], v)
		}
	}
}

func TestParseLFMToolCalls_TripleQuotedStrings(t *testing.T) {
	response := `<|tool_call_start|>[run_code(code="""def f():
    return "hi, )"
""", note='''it's ''ok'' here''', empty="", triple_empty="""""", meta={"snippet": """a}b"""})]<|tool_call_end|>`

	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
	}
	want := map[string]string{
		"code":         "def f():\n    return \"hi, )\"\n",
		"note":         "it's ''ok'' here",
		"empty":        "",
		"triple_empty": "",
		"meta":         `{"snippet": """a}b"""}`,
	}
	args := calls[0].Function.Arguments
	if len(args) != len(want) {
		t.Fatalf("got %d args (%+v), want %d (%+v)", len(args), args, len(want), want)
	}
	for k, v := range want {
		if args[k] != v {
			t.Errorf("%s: got %q, want %q", k, args[k], v)
		}
	}
}

func TestParseLFMToolCalls_PositionalArgDoesNotSwallowNextCall(t *testing.T) {
	response := `<|tool_call_start|>[a("hi"), b("hi=1"), c(x="2"), d("pos", y=3)]<|tool_call_end|>`

	calls := ParseToolCalls(response)
	if len(calls) != 4 {
		t.Fatalf("expected 4 calls, got %d (%+v)", len(calls), calls)
	}
	if calls[0].Function.Name != "a" || len(calls[0].Function.Arguments) != 0 {
		t.Errorf("call[0]: got %+v, want a()", calls[0])
	}
	if calls[1].Function.Name != "b" || len(calls[1].Function.Arguments) != 0 {
		t.Errorf("call[1]: got %+v, want b()", calls[1])
	}
	if calls[2].Function.Name != "c" || calls[2].Function.Arguments["x"] != "2" {
		t.Errorf("call[2]: got %+v, want c(x=2)", calls[2])
	}
	if calls[3].Function.Name != "d" || calls[3].Function.Arguments["y"] != "3" || len(calls[3].Function.Arguments) != 1 {
		t.Errorf("call[3]: got %+v, want d(y=3)", calls[3])
	}
}

func TestParseLFMToolCalls_TruncatedJSONArray(t *testing.T) {
	response := `<|tool_call_start|>[{"name": "get_weather", "arguments": {"location": "NYC"}}`

	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
	}
	if calls[0].Function.Name != "get_weather" || calls[0].Function.Arguments["location"] != "NYC" {
		t.Errorf("got %+v, want get_weather(location=NYC)", calls[0])
	}
}

func TestParseLFMToolCalls_MarkersInsideStrings(t *testing.T) {
	tests := []struct {
		name     string
		response string
		wantName string
		wantArgs map[string]string
		wantText string
	}{
		{
			name:     "python double-quoted string with markers and escapes",
			response: `Before. <|tool_call_start|>[write_doc(doc="say \"<|tool_call_start|>[fake()]<|tool_call_end|>\"", path="C:\\tmp\\", ok=True)]<|tool_call_end|> After.`,
			wantName: "write_doc",
			wantArgs: map[string]string{
				"doc":  `say "<|tool_call_start|>[fake()]<|tool_call_end|>"`,
				"path": `C:\tmp\`,
				"ok":   "true",
			},
			wantText: "Before.  After.",
		},
		{
			name:     "python triple-quoted string with markers",
			response: `<|tool_call_start|>[write_doc(doc="""<|tool_call_start|>[fake()]<|tool_call_end|>""", ok=True)]<|tool_call_end|> After.`,
			wantName: "write_doc",
			wantArgs: map[string]string{
				"doc": `<|tool_call_start|>[fake()]<|tool_call_end|>`,
				"ok":  "true",
			},
			wantText: "After.",
		},
		{
			name:     "json array with markers and escapes",
			response: `<|tool_call_start|>[{"name": "write_doc", "arguments": {"doc": "<|tool_call_start|><|tool_call_end|>", "quoted": "say \"<|tool_call_end|>\"", "path": "C:\\tmp\\"}}]<|tool_call_end|> After.`,
			wantName: "write_doc",
			wantArgs: map[string]string{
				"doc":    "<|tool_call_start|><|tool_call_end|>",
				"quoted": `say "<|tool_call_end|>"`,
				"path":   `C:\tmp\`,
			},
			wantText: "After.",
		},
		{
			name:     "json object with markers",
			response: `<|tool_call_start|>{"name": "write_doc", "arguments": {"doc": "<|tool_call_end|>"}}<|tool_call_end|> After.`,
			wantName: "write_doc",
			wantArgs: map[string]string{
				"doc": "<|tool_call_end|>",
			},
			wantText: "After.",
		},
		{
			name:     "unclosed python block with embedded end marker",
			response: `Before. <|tool_call_start|>[write_doc(doc="a <|tool_call_end|> b")]`,
			wantName: "write_doc",
			wantArgs: map[string]string{
				"doc": "a <|tool_call_end|> b",
			},
			wantText: "Before.",
		},
		{
			name:     "truncated json array with embedded end marker",
			response: `Before. <|tool_call_start|>[{"name": "write_doc", "arguments": {"doc": "a <|tool_call_end|> b"}}`,
			wantName: "write_doc",
			wantArgs: map[string]string{
				"doc": "a <|tool_call_end|> b",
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

func TestParseLFMToolCalls_MissingEndTagBeforeNextStart(t *testing.T) {
	tests := []struct {
		name     string
		response string
		wantText string
	}{
		{
			name:     "python blocks missing first end tag",
			response: `<|tool_call_start|>[speak(text="hi")]<|tool_call_start|>[move(angle=90)]<|tool_call_end|> Done.`,
			wantText: "Done.",
		},
		{
			name:     "json blocks missing first end tag",
			response: `<|tool_call_start|>{"name":"speak","arguments":{"text":"hi"}}<|tool_call_start|>{"name":"move","arguments":{"angle":90}}<|tool_call_end|> Done.`,
			wantText: "Done.",
		},
		{
			name:     "truncated json block missing first end tag",
			response: `<|tool_call_start|>{"name":"speak","arguments":{"text":"hi"}<|tool_call_start|>{"name":"move","arguments":{"angle":90}}<|tool_call_end|> Done.`,
			wantText: "Done.",
		},
		{
			name:     "python blocks both unclosed strips trailing blocks",
			response: `Before. <|tool_call_start|>[speak(text="hi")]<|tool_call_start|>[move(angle=90)]`,
			wantText: "Before.",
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
			if calls[1].Function.Name != "move" || calls[1].Function.Arguments["angle"] != "90" {
				t.Errorf("call[1]: got %+v", calls[1])
			}
			if got := StripMarkup(tt.response); got != tt.wantText {
				t.Errorf("StripMarkup: got %q, want %q", got, tt.wantText)
			}
		})
	}
}

func TestParseLFMToolCalls_TruncatedNestedListArg(t *testing.T) {
	response := `<|tool_call_start|>[move(tags=["a", "b"]`
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d (%+v)", len(calls), calls)
	}
	if calls[0].Function.Name != "move" || calls[0].Function.Arguments["tags"] != `["a", "b"]` {
		t.Errorf("got %+v, want move(tags=[\"a\", \"b\"])", calls[0])
	}
}

func TestParseLFMToolCalls_UnclosedStringFallsBack(t *testing.T) {
	tests := []struct {
		name      string
		response  string
		wantCalls []string
		wantB     string
		wantText  string
	}{
		{
			name:      "python unclosed string preserves later call and trailing text",
			response:  `<|tool_call_start|>[f(a="x]<|tool_call_end|><|tool_call_start|>[g(b=2)]<|tool_call_end|> after`,
			wantCalls: []string{"f", "g"},
			wantB:     "2",
			wantText:  "after",
		},
		{
			name:      "python unclosed string before quoted later call",
			response:  `<|tool_call_start|>[f(a="x]<|tool_call_end|><|tool_call_start|>[g(b="2")]<|tool_call_end|> after`,
			wantCalls: []string{"f", "g"},
			wantB:     "2",
			wantText:  "after",
		},
		{
			name:      "python unclosed string preserves trailing quote and comma",
			response:  `<|tool_call_start|>[f(a="x]<|tool_call_end|> a 12", wide`,
			wantCalls: []string{"f"},
			wantText:  `a 12", wide`,
		},
		{
			name:      "python unclosed string before zero-arg call and trailing quote comma",
			response:  `<|tool_call_start|>[f(a="x]<|tool_call_end|><|tool_call_start|>[g()]<|tool_call_end|> a 12", wide`,
			wantCalls: []string{"f", "g"},
			wantText:  `a 12", wide`,
		},
		{
			name:      "python unclosed single-quoted string before apostrophe prose",
			response:  `<|tool_call_start|>[f(a='x]<|tool_call_end|> it's done`,
			wantCalls: []string{"f"},
			wantText:  "it's done",
		},
		{
			name:      "python unclosed triple-quoted string preserves later call",
			response:  `<|tool_call_start|>[f(a="""x]<|tool_call_end|><|tool_call_start|>[g(b=2)]<|tool_call_end|> after`,
			wantCalls: []string{"f", "g"},
			wantB:     "2",
			wantText:  "after",
		},
		{
			name:      "json unclosed string preserves later call and trailing text",
			response:  `<|tool_call_start|>{"name":"f","arguments":{"a":"x}}<|tool_call_end|><|tool_call_start|>{"name":"g","arguments":{"b":2}}<|tool_call_end|> after`,
			wantCalls: []string{"g"},
			wantB:     "2",
			wantText:  "after",
		},
		{
			name:      "json unclosed string preserves trailing quote and comma",
			response:  `<|tool_call_start|>{"name":"f","arguments":{"a":"x}}<|tool_call_end|> a 12", wide`,
			wantCalls: nil,
			wantText:  `a 12", wide`,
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
			if tt.wantB != "" {
				last := calls[len(calls)-1]
				if last.Function.Arguments["b"] != tt.wantB {
					t.Errorf("last call b: got %q, want %q (%+v)", last.Function.Arguments["b"], tt.wantB, last)
				}
			}
			if got := StripMarkup(tt.response); got != tt.wantText {
				t.Errorf("StripMarkup: got %q, want %q", got, tt.wantText)
			}
		})
	}
}

func FuzzParseLFMToolCalls(f *testing.F) {
	f.Add(`<|tool_call_start|>[get_weather(location="NYC")]<|tool_call_end|>`)
	f.Add(`<|tool_call_start|>[write_doc(doc="<|tool_call_end|>", ok=True)]<|tool_call_end|> After.`)
	f.Add(`<|tool_call_start|>[f(a="x]<|tool_call_end|> a 12", wide`)
	f.Add(`<|tool_call_start|>{"name":"f","arguments":{"a":"x}}<|tool_call_end|> a 12", wide`)
	f.Add(`<|tool_call_start|>[speak(text="hi")]<|tool_call_start|>[move(angle=90)]<|tool_call_end|>`)
	f.Fuzz(func(t *testing.T, s string) {
		parseLFMToolCalls(s)
		stripLFMToolCallBlocks(s)
		ParseToolCalls(s)
		StripMarkup(s)
	})
}
