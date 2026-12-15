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

func TestParseOlalaToolCalls_MultipleBlocks(t *testing.T) {
	response := `<|channel_end|><|channel_start|>tools<|content|>` +
		`<toolcalls><call id="call_0"><name>speak</name><arguments>{"text": "hi"}</arguments></call></toolcalls>` +
		`<toolcalls><call id="call_1"><name>look</name><arguments>{"where": "left"}</arguments></call></toolcalls>` +
		`<|channel_end|>`

	calls := ParseToolCalls(response)

	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d (%+v)", len(calls), calls)
	}
	if calls[0].Function.Name != "speak" || calls[0].Function.Arguments["text"] != "hi" {
		t.Errorf("first call: got %+v", calls[0])
	}
	if calls[1].Function.Name != "look" || calls[1].Function.Arguments["where"] != "left" {
		t.Errorf("second call: got %+v", calls[1])
	}
}

func TestParseOlalaToolCalls_ChannelWithoutContentBeforeTools(t *testing.T) {
	response := `<|channel_start|>analysis<|channel_end|>` +
		`<|channel_start|>tools<|content|><toolcalls><call id="call_0"><name>look</name><arguments>{"where": "left"}</arguments></call></toolcalls><|channel_end|>`

	calls := ParseToolCalls(response)

	if len(calls) != 1 || calls[0].Function.Name != "look" || calls[0].Function.Arguments["where"] != "left" {
		t.Fatalf("got %+v", calls)
	}
}

func TestParseOlalaToolCalls_MissingCallCloseTag(t *testing.T) {
	tests := []struct {
		name     string
		response string
	}{
		{
			name: "missing closing call tag between calls",
			response: `<|channel_end|><|channel_start|>tools<|content|><toolcalls>` +
				`<call id="call_0"><name>speak</name><arguments>{"text": "hi"}</arguments>` +
				`<call id="call_1"><name>move</name><arguments>{"angle": 90}</arguments></call>` +
				`</toolcalls><|channel_end|>`,
		},
		{
			name: "missing closing arguments and call tags between calls",
			response: `<|channel_end|><|channel_start|>tools<|content|><toolcalls>` +
				`<call id="call_0"><name>speak</name><arguments>{"text": "hi"}` +
				`<call id="call_1"><name>move</name><arguments>{"angle": 90}</arguments></call>` +
				`</toolcalls><|channel_end|>`,
		},
		{
			name: "truncated json before next call",
			response: `<|channel_end|><|channel_start|>tools<|content|><toolcalls>` +
				`<call id="call_0"><name>speak</name><arguments>{"text": "hi"` +
				`<call id="call_1"><name>move</name><arguments>{"angle": 90}</arguments></call>` +
				`</toolcalls><|channel_end|>`,
		},
		{
			name: "missing closing call tag before toolcalls end",
			response: `<|channel_end|><|channel_start|>tools<|content|>` +
				`<toolcalls><call id="call_0"><name>speak</name><arguments>{"text": "hi"}</arguments></toolcalls>` +
				`<toolcalls><call id="call_1"><name>move</name><arguments>{"angle": 90}</arguments></call></toolcalls>` +
				`<|channel_end|>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := ParseToolCalls(tt.response)
			if len(calls) != 2 {
				t.Fatalf("expected 2 calls, got %d (%+v)", len(calls), calls)
			}
			if calls[0].Function.Name != "speak" || calls[0].Function.Arguments["text"] != "hi" {
				t.Errorf("first call: got %+v", calls[0])
			}
			if calls[1].Function.Name != "move" || calls[1].Function.Arguments["angle"] != "90" {
				t.Errorf("second call: got %+v", calls[1])
			}
		})
	}
}

func TestParseOlalaToolCalls_PrefixTagsIgnored(t *testing.T) {
	onlyPrefix := `<toolcalls><caller><name>fake</name><arguments>{"x": 1}</arguments></caller></toolcalls>`
	if calls := ParseToolCalls(onlyPrefix); len(calls) != 0 {
		t.Fatalf("expected 0 calls for caller tag, got %+v", calls)
	}

	mixed := `<toolcalls>` +
		`<caller><name>ignored</name><arguments>{"x": 1}</arguments></caller>` +
		`<call id="a>b"><name>look</name><callback>meta</callback><arguments>{"where": "left"}</arguments></call>` +
		`</toolcalls>`
	calls := ParseToolCalls(mixed)
	if len(calls) != 1 || calls[0].Function.Name != "look" || calls[0].Function.Arguments["where"] != "left" {
		t.Fatalf("got %+v", calls)
	}
}

func TestParseOlalaToolCalls_TagsInsideJSONArguments(t *testing.T) {
	wantExample := `<call id="x"><name>fake</name><arguments>{}</arguments></call>`
	wantClose := `</arguments></call></toolcalls>`
	wantPath := `C:\tmp\`
	wantQuoted := `say "</arguments></call></toolcalls>"`
	response := `<|channel_end|><|channel_start|>tools<|content|><toolcalls>` +
		`<call id="call_0"><name>write_doc</name>` +
		`<arguments>{"example": "<call id=\"x\"><name>fake</name><arguments>{}</arguments></call>", "close": "</arguments></call></toolcalls>", "path": "C:\\tmp\\", "quoted": "say \"</arguments></call></toolcalls>\"", "nums": [-1, 0, 3.14, 1e-5], "flags": [true, false, null], "nested": {"k": "v"}}</arguments></call>` +
		`<call id="call_1"><name>ping</name><arguments>{"ok": true}</arguments></call>` +
		`</toolcalls><|channel_end|>`

	calls := ParseToolCalls(response)
	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d (%+v)", len(calls), calls)
	}
	if calls[0].Function.Name != "write_doc" {
		t.Errorf("first name: got %q, want %q", calls[0].Function.Name, "write_doc")
	}
	if calls[0].Function.Arguments["example"] != wantExample {
		t.Errorf("example: got %q, want %q", calls[0].Function.Arguments["example"], wantExample)
	}
	if calls[0].Function.Arguments["close"] != wantClose {
		t.Errorf("close: got %q, want %q", calls[0].Function.Arguments["close"], wantClose)
	}
	if calls[0].Function.Arguments["path"] != wantPath {
		t.Errorf("path: got %q, want %q", calls[0].Function.Arguments["path"], wantPath)
	}
	if calls[0].Function.Arguments["quoted"] != wantQuoted {
		t.Errorf("quoted: got %q, want %q", calls[0].Function.Arguments["quoted"], wantQuoted)
	}
	if calls[1].Function.Name != "ping" || calls[1].Function.Arguments["ok"] != "true" {
		t.Errorf("second call: got %+v", calls[1])
	}
}

func TestParseOlalaToolCalls_UnclosedJSONStringFallsBack(t *testing.T) {
	tests := []struct {
		name      string
		response  string
		wantCalls []string
		wantB     string
		wantText  string
	}{
		{
			name:      "unclosed string cuts at closing arguments tag",
			response:  `<toolcalls><call><name>f</name><arguments>{"a":"x</arguments></call><call><name>g</name><arguments>{"b":2}</arguments></call></toolcalls> after`,
			wantCalls: []string{"f", "g"},
			wantB:     "2",
			wantText:  "after",
		},
		{
			name:      "unclosed string without closing arguments tag cuts at closing call tag",
			response:  `<toolcalls><call><name>f</name><arguments>{"a":"x</call><call><name>g</name><arguments>{"b":2}</arguments></call></toolcalls> after`,
			wantCalls: []string{"f", "g"},
			wantB:     "2",
			wantText:  "after",
		},
		{
			name:      "unclosed string without call close cuts at closing toolcalls tag",
			response:  `<toolcalls><call><name>f</name><arguments>{"a":"x</toolcalls> after`,
			wantCalls: []string{"f"},
			wantText:  "after",
		},
		{
			name:      "unclosed string followed by escaped quotes and brace in later call",
			response:  `<toolcalls><call><name>f</name><arguments>{"a":"x</arguments></call><call><name>g</name><arguments>{"b":"say \"hi}\""}</arguments></call></toolcalls> after`,
			wantCalls: []string{"f", "g"},
			wantB:     `say "hi}"`,
			wantText:  "after",
		},
		{
			name:      "unclosed string with odd quote in trailing text",
			response:  `<toolcalls><call><name>f</name><arguments>{"a":"x</arguments></call><call><name>g</name><arguments>{"b":2}</arguments></call></toolcalls> after 5" wide`,
			wantCalls: []string{"f", "g"},
			wantB:     "2",
			wantText:  `after 5" wide`,
		},
		{
			name:      "unclosed string with trailing quote and comma",
			response:  `<toolcalls><call><name>f</name><arguments>{"a":"x</arguments></call></toolcalls> a 12", wide`,
			wantCalls: []string{"f"},
			wantText:  `a 12", wide`,
		},
		{
			name:      "unclosed string with trailing quote comma and brace",
			response:  `<toolcalls><call><name>f</name><arguments>{"a":"x</arguments></call></toolcalls> a 12", wide }`,
			wantCalls: []string{"f"},
			wantText:  `a 12", wide }`,
		},
		{
			name:      "unclosed string with trailing quote comma and quoted word",
			response:  `<toolcalls><call><name>f</name><arguments>{"a":"x</arguments></call></toolcalls> a 12", "wide"`,
			wantCalls: []string{"f"},
			wantText:  `a 12", "wide"`,
		},
		{
			name:      "unclosed string with trailing quote and colon",
			response:  `<toolcalls><call><name>f</name><arguments>{"a":"x</arguments></call></toolcalls> a 12": wide`,
			wantCalls: []string{"f"},
			wantText:  `a 12": wide`,
		},
		{
			name:      "unclosed string followed by empty object call and trailing quote comma",
			response:  `<toolcalls><call><name>f</name><arguments>{"a":"x</arguments></call><call><name>g</name><arguments>{}</arguments></call></toolcalls> a 12", wide`,
			wantCalls: []string{"f", "g"},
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
			if tt.wantB != "" && calls[1].Function.Arguments["b"] != tt.wantB {
				t.Errorf("second call b: got %q, want %q (%+v)", calls[1].Function.Arguments["b"], tt.wantB, calls[1])
			}
			if got := StripMarkup(tt.response); got != tt.wantText {
				t.Errorf("StripMarkup: got %q, want %q", got, tt.wantText)
			}
		})
	}
}

func TestParseOlalaToolCalls_TruncatedJSONWithEmbeddedTag(t *testing.T) {
	response := `<|channel_end|><|channel_start|>tools<|content|><toolcalls><call id="call_0"><name>write_doc</name><arguments>{"doc": "a </arguments> b"`

	calls := ParseToolCalls(response)
	if len(calls) != 1 || calls[0].Function.Name != "write_doc" || calls[0].Function.Arguments["doc"] != "a </arguments> b" {
		t.Fatalf("got %+v", calls)
	}
}

func TestParseOlalaToolCalls_TruncatedJSONBeforeTrailingBrace(t *testing.T) {
	response := `<toolcalls>` +
		`<call id="call_0"><name>speak</name><arguments>{"text": "hi"</arguments></call>` +
		`<call id="call_1"><name>move</name><arguments>{"angle": 90}</arguments></call>` +
		`</toolcalls> note { ok }`

	calls := ParseToolCalls(response)
	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d (%+v)", len(calls), calls)
	}
	if calls[0].Function.Name != "speak" || calls[0].Function.Arguments["text"] != "hi" {
		t.Errorf("first call: got %+v", calls[0])
	}
	if calls[1].Function.Name != "move" || calls[1].Function.Arguments["angle"] != "90" {
		t.Errorf("second call: got %+v", calls[1])
	}
	if got := StripMarkup(response); got != "note { ok }" {
		t.Errorf("StripMarkup: got %q, want %q", got, "note { ok }")
	}
}

func TestParseOlalaToolCalls_MalformedCallDoesNotSwallowNext(t *testing.T) {
	response := `<toolcalls>` +
		`<call id="bad_0"><name>unclosed` +
		`<call><name>ping</name></call>` +
		`</toolcalls>`

	calls := ParseToolCalls(response)
	if len(calls) != 1 || calls[0].Function.Name != "ping" || len(calls[0].Function.Arguments) != 0 {
		t.Fatalf("got %+v", calls)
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
		{
			name: "channel without content before final",
			in:   "<|channel_start|>analysis<|channel_end|><|channel_start|>final<|content|>Hello<|channel_end|>",
			want: "Hello",
		},
		{
			name: "bare toolcalls stripped",
			in:   `Checking now. <toolcalls><call id="call_0"><name>look</name><arguments>{"where": "left"}</arguments></call></toolcalls>`,
			want: "Checking now.",
		},
		{
			name: "truncated bare toolcalls stripped",
			in:   `Checking now. <toolcalls><call id="call_0"><name>look</name><arguments>{"where": "left"`,
			want: "Checking now.",
		},
		{
			name: "multiple bare toolcalls stripped",
			in:   `<toolcalls><call id="0"><name>a</name><arguments>{}</arguments></call></toolcalls>Done.<toolcalls><call id="1"><name>b</name><arguments>{}</arguments></call></toolcalls>`,
			want: "Done.",
		},
		{
			name: "toolcalls quoted in final channel preserved",
			in:   `<|channel_end|><|channel_start|>final<|content|>Call it like <toolcalls><call id="x"><name>f</name><arguments>{}</arguments></call></toolcalls><|channel_end|>`,
			want: `Call it like <toolcalls><call id="x"><name>f</name><arguments>{}</arguments></call></toolcalls>`,
		},
		{
			name: "bare toolcalls with closing tag inside json argument stripped",
			in:   `Before. <toolcalls><call id="call_0"><name>write</name><arguments>{"doc": "</toolcalls>", "inner": "<call><name>x</name></call>", "escaped": "a\\ \"</toolcalls>\""}</arguments></call></toolcalls> After.`,
			want: "Before.  After.",
		},
		{
			name: "bare toolcalls with missing call close tag stripped",
			in:   `<toolcalls><call id="call_0"><name>look</name><arguments>{"where": "left"}</arguments></toolcalls>Done.`,
			want: "Done.",
		},
		{
			name: "bare toolcalls with unclosed json string preserves trailing text",
			in:   `<toolcalls><call><name>f</name><arguments>{"a":"x</arguments></call><call><name>g</name><arguments>{"b":2}</arguments></call></toolcalls> after`,
			want: "after",
		},
		{
			name: "bare toolcalls with unclosed json string preserves trailing quote and comma",
			in:   `<toolcalls><call><name>f</name><arguments>{"a":"x</arguments></call></toolcalls> a 12", wide`,
			want: `a 12", wide`,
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
