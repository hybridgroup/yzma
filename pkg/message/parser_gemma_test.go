package message

import (
	"testing"
)

func TestStripMarkup_TurnMarkerOnly(t *testing.T) {
	s := `<turn>modelHello there.`
	got := StripMarkup(s)
	if got != "Hello there." {
		t.Errorf("got %q, want %q", got, "Hello there.")
	}
}

func TestStripMarkup_BareAndDoubledTurn(t *testing.T) {
	s := `<turn><turn>modelHello there.`
	got := StripMarkup(s)
	if got != "Hello there." {
		t.Errorf("got %q, want %q", got, "Hello there.")
	}
}

func TestStripMarkup_ClosingTurnTag(t *testing.T) {
	s := `</turn><turn>model<turn>model<turn>modelI'm functioning at peak efficiency.`
	got := StripMarkup(s)
	if got != "I'm functioning at peak efficiency." {
		t.Errorf("got %q, want %q", got, "I'm functioning at peak efficiency.")
	}
}

func TestStripMarkup_GemmaCallBlocks(t *testing.T) {
	s := `call:toolmovement{command:<|"|>speak<|"|>}Hello there!`
	got := StripMarkup(s)
	if got != "Hello there!" {
		t.Errorf("got %q, want %q", got, "Hello there!")
	}
}

func TestStripMarkup_GemmaCallBlocksShortToken(t *testing.T) {
	s := `call:toolmovement{command:<">speak<">}Hello there!`
	got := StripMarkup(s)
	if got != "Hello there!" {
		t.Errorf("got %q, want %q", got, "Hello there!")
	}
}

func TestStripMarkup_MultipleGemmaCallBlocks(t *testing.T) {
	s := `call:toolmovement{command:<">speak<">}call:toolmovement{command:<">look<">,angle:90}Hello!`
	got := StripMarkup(s)
	if got != "Hello!" {
		t.Errorf("got %q, want %q", got, "Hello!")
	}
}

func TestStripMarkup_ChannelDirective(t *testing.T) {
	s := `<channel>speak:Hello!`
	got := StripMarkup(s)
	if got != "Hello!" {
		t.Errorf("got %q, want %q", got, "Hello!")
	}
}

func TestStripMarkup_TurnAndChannelDirective(t *testing.T) {
	s := `<turn><channel>speak:Hello!`
	got := StripMarkup(s)
	if got != "Hello!" {
		t.Errorf("got %q, want %q", got, "Hello!")
	}
}

func TestStripMarkup_ChannelDirectiveWithToolCall(t *testing.T) {
	s := "<turn><channel>speak:Hello!\ncall:toolmovement{command:<\">slowlook<\">,angle:180}"
	got := StripMarkup(s)
	if got != "Hello!" {
		t.Errorf("got %q, want %q", got, "Hello!")
	}
}

func TestStripMarkup_BareSpeak(t *testing.T) {
	// Model emits speak:content without the <channel> wrapper.
	s := "speak:Hello there!"
	got := StripMarkup(s)
	if got != "Hello there!" {
		t.Errorf("got %q, want %q", got, "Hello there!")
	}
}

func TestStripMarkup_BareWait(t *testing.T) {
	s := "wait:Oh, relax!"
	got := StripMarkup(s)
	if got != "Oh, relax!" {
		t.Errorf("got %q, want %q", got, "Oh, relax!")
	}
}

func TestStripMarkup_BareChannelPreservesURL(t *testing.T) {
	// URL schemes must NOT be stripped.
	s := "https://example.com is a great site."
	got := StripMarkup(s)
	if got != s {
		t.Errorf("got %q, want %q", got, s)
	}
}

func TestParseGemmaToolCalls_SimpleCommand(t *testing.T) {
	response := `call:toolmovement{command:<|"|>look<|"|>,angle:90}`
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Name != "toolmovement" {
		t.Errorf("name: got %q, want %q", calls[0].Function.Name, "toolmovement")
	}
	if calls[0].Function.Arguments["command"] != "look" {
		t.Errorf("command: got %q, want %q", calls[0].Function.Arguments["command"], "look")
	}
	if calls[0].Function.Arguments["angle"] != "90" {
		t.Errorf("angle: got %q, want %q", calls[0].Function.Arguments["angle"], "90")
	}
}

func TestParseGemmaToolCalls_PipeQuoteVariant(t *testing.T) {
	response := `call:toolmovement{command:<|"|>slowlook<|"|>,angle:45}`
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Arguments["command"] != "slowlook" {
		t.Errorf("command: got %q, want %q", calls[0].Function.Arguments["command"], "slowlook")
	}
	if calls[0].Function.Arguments["angle"] != "45" {
		t.Errorf("angle: got %q, want %q", calls[0].Function.Arguments["angle"], "45")
	}
}

func TestParseGemmaToolCalls_NoArgs(t *testing.T) {
	response := `call:toolmovement{command:<|"|>wait<|"|>}`
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Arguments["command"] != "wait" {
		t.Errorf("command: got %q, want %q", calls[0].Function.Arguments["command"], "wait")
	}
}

func TestParseGemmaToolCalls_MultipleSequential(t *testing.T) {
	response := `call:toolmovement{command:<|"|>look<|"|>,angle:90}call:toolmovement{command:<|"|>wait<|"|>}`
	calls := ParseToolCalls(response)
	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d", len(calls))
	}
	if calls[0].Function.Arguments["command"] != "look" {
		t.Errorf("call[0] command: got %q", calls[0].Function.Arguments["command"])
	}
	if calls[1].Function.Arguments["command"] != "wait" {
		t.Errorf("call[1] command: got %q", calls[1].Function.Arguments["command"])
	}
}

func TestParseGemmaToolCalls_AutoDetectFallback(t *testing.T) {
	// ParseToolCalls should fall back to Gemma parser when no other grammar matches.
	response := `call:toolmovement{command:<|"|>headshake<|"|>}`
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call via auto-detect, got %d", len(calls))
	}
	if calls[0].Function.Arguments["command"] != "headshake" {
		t.Errorf("command: got %q", calls[0].Function.Arguments["command"])
	}
}

// TestParseGemmaToolCalls_ShortToken tests the <"> alternate quote form that
// some Gemma 4 model variants emit instead of <|"|>.
func TestParseGemmaToolCalls_ShortToken(t *testing.T) {
	response := `call:toolmovement{command:<">slowlook<">,angle:90}`
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Arguments["command"] != "slowlook" {
		t.Errorf("command: got %q, want %q", calls[0].Function.Arguments["command"], "slowlook")
	}
	if calls[0].Function.Arguments["angle"] != "90" {
		t.Errorf("angle: got %q, want %q", calls[0].Function.Arguments["angle"], "90")
	}
}

func TestParseGemmaToolCalls_ShortTokenMultiple(t *testing.T) {
	// Replicates the exact format observed in real model output.
	response := `call:toolmovement{command:<">speak<">}call:toolmovement{command:<">look<">,angle:90}`
	calls := ParseToolCalls(response)
	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d", len(calls))
	}
	if calls[0].Function.Arguments["command"] != "speak" {
		t.Errorf("call[0] command: got %q", calls[0].Function.Arguments["command"])
	}
	if calls[1].Function.Arguments["command"] != "look" {
		t.Errorf("call[1] command: got %q", calls[1].Function.Arguments["command"])
	}
	if calls[1].Function.Arguments["angle"] != "90" {
		t.Errorf("call[1] angle: got %q", calls[1].Function.Arguments["angle"])
	}
}

func TestParseGemmaToolCalls_NestedArgumentsObject(t *testing.T) {
	// Model wraps extra params inside an arguments:{} object.
	// call:tool_movement{command:<|"|>slowlook<|"|>,arguments:{angle:150}}
	response := "call:tool_movement{command:<|\"|>slowlook<|\"|>,arguments:{angle:150}}"
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Arguments["command"] != "slowlook" {
		t.Errorf("command: got %q, want %q", calls[0].Function.Arguments["command"], "slowlook")
	}
	if calls[0].Function.Arguments["angle"] != "150" {
		t.Errorf("angle: got %q, want %q", calls[0].Function.Arguments["angle"], "150")
	}
}

func TestParseGemmaToolCalls_NestedArgumentsObjectBareValues(t *testing.T) {
	// Same pattern without Gemma quote tokens (bare values).
	response := "call:tool_movement{command:slowlook,arguments:{angle:150}}"
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Arguments["command"] != "slowlook" {
		t.Errorf("command: got %q, want %q", calls[0].Function.Arguments["command"], "slowlook")
	}
	if calls[0].Function.Arguments["angle"] != "150" {
		t.Errorf("angle: got %q, want %q", calls[0].Function.Arguments["angle"], "150")
	}
}

func TestParseGemmaToolCalls_EmptyArgsRejected(t *testing.T) {
	// call:func{} with empty braces must not produce a tool call.
	response := "call:tool_movement{}"
	calls := ParseToolCalls(response)
	if len(calls) != 0 {
		t.Fatalf("expected 0 calls for empty Gemma args, got %d: %+v", len(calls), calls)
	}
}

func TestParseGemmaToolCalls_EmptyArgsMixedWithValid(t *testing.T) {
	// A bad call:func{} immediately before a valid call should be filtered out.
	response := `call:tool_movement{}call:tool_movement{command:<|"|>speak<|"|>}`
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d: %+v", len(calls), calls)
	}
	if calls[0].Function.Arguments["command"] != "speak" {
		t.Errorf("command: got %q, want %q", calls[0].Function.Arguments["command"], "speak")
	}
}
func TestParseGemmaToolCalls_NoCommaBetweenArgs_PipeToken(t *testing.T) {
	// Gemma sometimes omits the comma between arguments, emitting:
	//   command:<|"|>slowlook<|"|>angle:135
	// instead of the canonical:
	//   command:<|"|>slowlook<|"|>,angle:135
	response := `call:tool_movement{command:<|"|>slowlook<|"|>angle:135}`
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d: %+v", len(calls), calls)
	}
	if calls[0].Function.Arguments["command"] != "slowlook" {
		t.Errorf("command: got %q, want %q", calls[0].Function.Arguments["command"], "slowlook")
	}
	if calls[0].Function.Arguments["angle"] != "135" {
		t.Errorf("angle: got %q, want %q", calls[0].Function.Arguments["angle"], "135")
	}
}

func TestParseGemmaToolCalls_NoCommaBetweenArgs_ShortToken(t *testing.T) {
	// Same as above but with the short <"> quote token variant.
	response := `call:tool_movement{command:<">look<">angle:90}`
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d: %+v", len(calls), calls)
	}
	if calls[0].Function.Arguments["command"] != "look" {
		t.Errorf("command: got %q, want %q", calls[0].Function.Arguments["command"], "look")
	}
	if calls[0].Function.Arguments["angle"] != "90" {
		t.Errorf("angle: got %q, want %q", calls[0].Function.Arguments["angle"], "90")
	}
}

func TestParseGemmaToolCalls_NoComma_MultipleCallsInGeneration(t *testing.T) {
	// Real-world Gemma output: two tool calls, first with comma-less args.
	response := "I'm superior in every way.\ncall:tool_movement{command:<|\"|>slowlook<|\"|>angle:135}\ncall:tool_movement{command:<|\"|>headshake<|\"|>}"
	calls := ParseToolCalls(response)
	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d: %+v", len(calls), calls)
	}
	if calls[0].Function.Arguments["command"] != "slowlook" {
		t.Errorf("call[0] command: got %q, want %q", calls[0].Function.Arguments["command"], "slowlook")
	}
	if calls[0].Function.Arguments["angle"] != "135" {
		t.Errorf("call[0] angle: got %q, want %q", calls[0].Function.Arguments["angle"], "135")
	}
	if calls[1].Function.Arguments["command"] != "headshake" {
		t.Errorf("call[1] command: got %q, want %q", calls[1].Function.Arguments["command"], "headshake")
	}
}

// TestStripMarkup_GemmaPipeClosingTag_SingleBlock verifies that the
// pipe-closing tag <tool_call|> is treated as </tool_call> so the text
// that follows is preserved.
func TestStripMarkup_GemmaPipeClosingTag_SingleBlock(t *testing.T) {
	s := `<|tool_call>call:tool_movement{command:<|"|>look<|"|>,angle:90}<tool_call|>Hello there!`
	got := StripMarkup(s)
	if got != "Hello there!" {
		t.Errorf("got %q, want %q", got, "Hello there!")
	}
}

// TestStripMarkup_GemmaPipeClosingTag_InterleavedText verifies that all text
// segments between <|tool_call>…<tool_call|> blocks are preserved, not just
// the last one.
func TestStripMarkup_GemmaPipeClosingTag_InterleavedText(t *testing.T) {
	s := "<|tool_call>call:tool_movement{angle:<|\"|>180<|\"|>,command:<|\"|>slowlook<|\"|>}<tool_call|>" +
		"Oh, I'm Gemmai.\n" +
		"<|tool_call>call:tool_movement{angle:<|\"|>90<|\"|>,command:<|\"|>look<|\"|>}<tool_call|>" +
		"I'm a great model."
	got := StripMarkup(s)
	want := "Oh, I'm Gemmai.\nI'm a great model."
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestParseGemmaToolCalls_BarePipeToken tests the <|> minimal pipe-delimited
// quote form emitted by Gemma 3 models (no embedded " character).
func TestParseGemmaToolCalls_BarePipeToken(t *testing.T) {
	// Exact format observed in real Gemma 3 model output.
	response := `call:tool_movement{command:<|>look<|>angle:45}`
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Name != "tool_movement" {
		t.Errorf("name: got %q, want %q", calls[0].Function.Name, "tool_movement")
	}
	if calls[0].Function.Arguments["command"] != "look" {
		t.Errorf("command: got %q, want %q", calls[0].Function.Arguments["command"], "look")
	}
	if calls[0].Function.Arguments["angle"] != "45" {
		t.Errorf("angle: got %q, want %q", calls[0].Function.Arguments["angle"], "45")
	}
}

// TestParseGemmaToolCalls_BarePipeToken_WithComma tests the <|> form with an
// explicit comma separator between arguments.
func TestParseGemmaToolCalls_BarePipeToken_WithComma(t *testing.T) {
	response := `call:tool_movement{command:<|>look<|>,angle:90}`
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Arguments["command"] != "look" {
		t.Errorf("command: got %q, want %q", calls[0].Function.Arguments["command"], "look")
	}
	if calls[0].Function.Arguments["angle"] != "90" {
		t.Errorf("angle: got %q, want %q", calls[0].Function.Arguments["angle"], "90")
	}
}

// TestStripMarkup_BarePipeTokenCallBlock verifies that call:func{} blocks
// using the <|> quote token are stripped from spoken output.
func TestStripMarkup_BarePipeTokenCallBlock(t *testing.T) {
	s := "Hello there!\ncall:tool_movement{command:<|>look<|>angle:45}\nI looked right."
	got := StripMarkup(s)
	want := "Hello there!\n\nI looked right."
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestParseGemmaToolCalls_JSONQuotedBraceBeforeGemmaQuotedCall(t *testing.T) {
	// Call 1 uses JSON quotes containing an unbalanced closing brace, while
	// Call 2 uses Gemma quote tokens. Call 2's quote tokens must not disable
	// JSON quote handling for Call 1.
	response := `call:write{text:"close } brace"} call:speak{command:<|"|>hi<|"|>}Done.`
	calls := ParseToolCalls(response)
	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d: %+v", len(calls), calls)
	}
	if calls[0].Function.Name != "write" || calls[0].Function.Arguments["text"] != "close } brace" {
		t.Errorf("call[0]: got %+v, want write(text=%q)", calls[0], "close } brace")
	}
	if calls[1].Function.Name != "speak" || calls[1].Function.Arguments["command"] != "hi" {
		t.Errorf("call[1]: got %+v, want speak(command=%q)", calls[1], "hi")
	}
	if got := StripMarkup(response); got != "Done." {
		t.Errorf("StripMarkup: got %q, want %q", got, "Done.")
	}
}

func TestParseGemmaToolCalls_MixedQuotingWithBraces(t *testing.T) {
	response := `call:write{text:"close } brace", label:<|"|>ok<|"|>}`
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d: %+v", len(calls), calls)
	}
	if calls[0].Function.Arguments["text"] != "close } brace" {
		t.Errorf("text: got %q, want %q", calls[0].Function.Arguments["text"], "close } brace")
	}
	if calls[0].Function.Arguments["label"] != "ok" {
		t.Errorf("label: got %q, want %q", calls[0].Function.Arguments["label"], "ok")
	}
}

func TestParseGemmaToolCalls_BareValueWithInchMark(t *testing.T) {
	// A bare value containing a quote character mid-token (not at a key/value
	// boundary) must not swallow the rest of the call.
	response := `call:measure{height:5", unit:<|"|>in<|"|>}`
	calls := ParseToolCalls(response)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d: %+v", len(calls), calls)
	}
	if calls[0].Function.Arguments["height"] != `5"` {
		t.Errorf("height: got %q, want %q", calls[0].Function.Arguments["height"], `5"`)
	}
	if calls[0].Function.Arguments["unit"] != "in" {
		t.Errorf("unit: got %q, want %q", calls[0].Function.Arguments["unit"], "in")
	}
}

func TestParseGemmaToolCalls_EscapedBackslashBeforeClosingQuote(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantPath string
		wantMode string
	}{
		{
			name:     "even_backslashes_close_quote",
			input:    `call:read{path:"C:\\Users\\alice\\", mode:"fast"}`,
			wantPath: `C:\\Users\\alice\\`,
			wantMode: "fast",
		},
		{
			name:     "odd_backslash_stays_escaped",
			input:    `call:read{path:"say \"hi\"", mode:"fast"}`,
			wantPath: `say \"hi\"`,
			wantMode: "fast",
		},
		{
			name:     "three_backslashes_stay_escaped",
			input:    `call:read{path:"a\\\"b", mode:"fast"}`,
			wantPath: `a\\\"b`,
			wantMode: "fast",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := ParseToolCalls(tc.input)
			if len(calls) != 1 {
				t.Fatalf("expected 1 call, got %d: %+v", len(calls), calls)
			}
			if calls[0].Function.Arguments["path"] != tc.wantPath {
				t.Errorf("path: got %q, want %q", calls[0].Function.Arguments["path"], tc.wantPath)
			}
			if calls[0].Function.Arguments["mode"] != tc.wantMode {
				t.Errorf("mode: got %q, want %q", calls[0].Function.Arguments["mode"], tc.wantMode)
			}
		})
	}
}

func TestParseGemmaToolCalls_WhitespaceBeforeClosingBraceTwoCalls(t *testing.T) {
	// Ensure a space before '}' in the first call still splits into two calls
	// rather than merging into the second call.
	input := `call:a{x:<|"|>v<|"|> } call:b{y:<|"|>w<|"|>}`
	calls := ParseToolCalls(input)
	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d: %+v", len(calls), calls)
	}
	if calls[0].Function.Name != "a" || calls[0].Function.Arguments["x"] != "v" {
		t.Errorf("call[0]: got %+v, want a(x=%q)", calls[0], "v")
	}
	if calls[1].Function.Name != "b" || calls[1].Function.Arguments["y"] != "w" {
		t.Errorf("call[1]: got %+v, want b(y=%q)", calls[1], "w")
	}
}

func TestParseGemmaToolCalls_EmbeddedQuoteTokensFollowedBySpace(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantText string
	}{
		{
			name:     "embedded_token_before_space_and_quote",
			input:    `call:say{text:<|"|>he said <|"|> "hi" ok<|"|>}`,
			wantText: `he said <|"|> "hi" ok`,
		},
		{
			name:     "embedded_token_before_space_and_comma",
			input:    `call:say{text:<|"|>a <|"|> , b<|"|>}`,
			wantText: `a <|"|> , b`,
		},
		{
			name:     "embedded_token_before_space_and_word_colon",
			input:    `call:say{text:<|"|>x <|"|> note: y<|"|>}`,
			wantText: `x <|"|> note: y`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := ParseToolCalls(tc.input)
			if len(calls) != 1 {
				t.Fatalf("expected 1 call, got %d: %+v", len(calls), calls)
			}
			if len(calls[0].Function.Arguments) != 1 {
				t.Fatalf("expected 1 argument, got %d: %+v", len(calls[0].Function.Arguments), calls[0].Function.Arguments)
			}
			if calls[0].Function.Arguments["text"] != tc.wantText {
				t.Errorf("text: got %q, want %q", calls[0].Function.Arguments["text"], tc.wantText)
			}
		})
	}
}

func TestParseGemmaToolCalls_UnclosedStrayQuoteInUnquotedValue(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantStrip string
	}{
		{
			name:      "no_later_quote",
			input:     `call:say{text:<|"|>ok<|"|>, note:say "hi}Tail`,
			wantStrip: "Tail",
		},
		{
			name:      "later_quote_in_tail",
			input:     `call:say{text:<|"|>ok<|"|>, note:say "hi}Tail "later"`,
			wantStrip: `Tail "later"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := ParseToolCalls(tc.input)
			if len(calls) != 1 {
				t.Fatalf("expected 1 call, got %d: %+v", len(calls), calls)
			}
			if calls[0].Function.Arguments["text"] != "ok" {
				t.Errorf("text: got %q, want %q", calls[0].Function.Arguments["text"], "ok")
			}
			if calls[0].Function.Arguments["note"] != `say "hi` {
				t.Errorf("note: got %q, want %q", calls[0].Function.Arguments["note"], `say "hi`)
			}
			if got := StripMarkup(tc.input); got != tc.wantStrip {
				t.Errorf("StripMarkup: got %q, want %q", got, tc.wantStrip)
			}
		})
	}
}

func TestParseGemmaToolCalls_UnclosedStrayQuoteBeforeSecondCall(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantCall map[string]string
	}{
		{
			name:     "second_call_with_gemma_and_json_quotes",
			input:    `call:a{t:<|"|>x<|"|>, n:say "hi} call:b{y:<|"|>w<|"|>, z:"q"}`,
			wantCall: map[string]string{"y": "w", "z": "q"},
		},
		{
			name:     "second_call_with_json_quote_only",
			input:    `call:a{t:<|"|>x<|"|>, n:say "hi} call:b{z:"q"}`,
			wantCall: map[string]string{"z": "q"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := ParseToolCalls(tc.input)
			if len(calls) != 2 {
				t.Fatalf("expected 2 calls, got %d: %+v", len(calls), calls)
			}
			if calls[0].Function.Name != "a" || calls[0].Function.Arguments["t"] != "x" || calls[0].Function.Arguments["n"] != `say "hi` {
				t.Errorf("call[0]: got %+v, want a(t=%q, n=%q)", calls[0], "x", `say "hi`)
			}
			if calls[1].Function.Name != "b" {
				t.Errorf("call[1].Name: got %q, want %q", calls[1].Function.Name, "b")
			}
			for k, want := range tc.wantCall {
				if got := calls[1].Function.Arguments[k]; got != want {
					t.Errorf("call[1].Arguments[%q]: got %q, want %q", k, got, want)
				}
			}
			if got := StripMarkup(tc.input); got != "" {
				t.Errorf("StripMarkup: got %q, want %q", got, "")
			}
		})
	}
}

func TestParseGemmaToolCalls_QuotedBraceInsideUnquotedValue(t *testing.T) {
	input := `call:say{text:it's a "} test", n:1}Tail`
	braceBlock := input[len("call:say"):]
	wantEnd := len(`{text:it's a "} test", n:1}`) - 1
	if got := findGemmaBraceEnd(braceBlock); got != wantEnd {
		t.Fatalf("findGemmaBraceEnd: got %d, want %d", got, wantEnd)
	}
	if got := StripMarkup(input); got != "Tail" {
		t.Errorf("StripMarkup: got %q, want %q", got, "Tail")
	}
	if got := TextAfterToolCalls(input); got != "Tail" {
		t.Errorf("TextAfterToolCalls: got %q, want %q", got, "Tail")
	}
}

func TestParseGemmaToolCalls_WhitespaceAfterClosingQuote(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantName  string
		wantArgs  map[string]string
		wantAfter string
	}{
		{
			name:     "space_before_comma_between_quoted_args",
			input:    `call:f{a:<|"|>x<|"|> , b:<|"|>y<|"|>}`,
			wantName: "f",
			wantArgs: map[string]string{"a": "x", "b": "y"},
		},
		{
			name:     "multiline_pretty_printed_without_commas",
			input:    "call:f{\n  a:<|\"|>x<|\"|>\n  b:<|\"|>y<|\"|>\n}",
			wantName: "f",
			wantArgs: map[string]string{"a": "x", "b": "y"},
		},
		{
			name:      "multiline_pretty_printed_with_commas_and_tail",
			input:     "call:f{\n  a:<|\"|>x<|\"|>,\n  b:<|\"|>y<|\"|>\n}Tail",
			wantName:  "f",
			wantArgs:  map[string]string{"a": "x", "b": "y"},
			wantAfter: "Tail",
		},
		{
			name:     "space_before_comma_and_bare_next_value",
			input:    `call:f{a:<|"|>x<|"|> , angle: 90}`,
			wantName: "f",
			wantArgs: map[string]string{"a": "x", "angle": "90"},
		},
		{
			name:     "space_before_comma_bare_then_quoted_value",
			input:    `call:f{a:<|"|>x<|"|> , angle: 90, b:<|"|>y<|"|>}`,
			wantName: "f",
			wantArgs: map[string]string{"a": "x", "angle": "90", "b": "y"},
		},
		{
			name:     "space_before_comma_and_json_quoted_next_value",
			input:    `call:f{a:<|"|>x<|"|> , b:"y"}`,
			wantName: "f",
			wantArgs: map[string]string{"a": "x", "b": "y"},
		},
		{
			name:     "space_before_comma_and_nested_object",
			input:    `call:f{a:<|"|>x<|"|> , nested:{b:<|"|>y<|"|> }}`,
			wantName: "f",
			wantArgs: map[string]string{"a": "x", "b": "y"},
		},
		{
			name:     "trailing_space_inside_value_preserved",
			input:    `call:f{a:<|"|>x <|"|>}`,
			wantName: "f",
			wantArgs: map[string]string{"a": "x "},
		},
		{
			name:     "space_before_comma_and_json_key",
			input:    `call:f{"a":<|"|>x<|"|> , "b":<|"|>y<|"|>}`,
			wantName: "f",
			wantArgs: map[string]string{"a": "x", "b": "y"},
		},
		{
			name:     "trailing_comma_after_space",
			input:    `call:f{a:<|"|>x<|"|> , }`,
			wantName: "f",
			wantArgs: map[string]string{"a": "x"},
		},
		{
			name:     "bare_pipe_token_multiline",
			input:    "call:f{\n  a:<|>x<|>\n  b:<|>y<|>\n}",
			wantName: "f",
			wantArgs: map[string]string{"a": "x", "b": "y"},
		},
		{
			name:     "truncated_second_quoted_arg_after_space_comma",
			input:    `call:f{a:<|"|>x<|"|> , b:<|"|>trunc`,
			wantName: "f",
			wantArgs: map[string]string{"a": "x", "b": "trunc"},
		},
		{
			name:      "embedded_token_with_newline_and_colon_stays_single_value",
			input:     "call:say{text:<|\"|>line1 <|\"|>\nnote: y<|\"|>}Tail",
			wantName:  "say",
			wantArgs:  map[string]string{"text": "line1 <|\"|>\nnote: y"},
			wantAfter: "Tail",
		},
		{
			name:      "embedded_token_with_space_comma_and_colon_stays_single_value",
			input:     `call:say{text:<|"|>a <|"|> , note: b<|"|>}Tail`,
			wantName:  "say",
			wantArgs:  map[string]string{"text": `a <|"|> , note: b`},
			wantAfter: "Tail",
		},
		{
			name:     "two_embedded_tokens_with_newline_and_colon_stay_single_value",
			input:    "call:say{text:<|\"|>a <|\"|>\nnote: b<|\"|>c<|\"|>}",
			wantName: "say",
			wantArgs: map[string]string{"text": "a <|\"|>\nnote: b<|\"|>c"},
		},
		{
			name:     "two_embedded_tokens_with_space_comma_and_colon_stay_single_value",
			input:    `call:say{text:<|"|>a <|"|> , note: b<|"|>c<|"|>}`,
			wantName: "say",
			wantArgs: map[string]string{"text": `a <|"|> , note: b<|"|>c`},
		},
		{
			name:     "two_embedded_tokens_with_comma_after_bare_word_stay_single_value",
			input:    `call:say{text:<|"|>a <|"|> , note: b, <|"|>c<|"|>}`,
			wantName: "say",
			wantArgs: map[string]string{"text": `a <|"|> , note: b, <|"|>c`},
		},
		{
			name:     "two_embedded_tokens_after_json_quote_stay_single_value",
			input:    `call:say{text:<|"|>a <|"|> , note: "hi" <|"|>c<|"|>}`,
			wantName: "say",
			wantArgs: map[string]string{"text": `a <|"|> , note: "hi" <|"|>c`},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := ParseToolCalls(tc.input)
			if len(calls) != 1 {
				t.Fatalf("expected 1 call, got %d: %+v", len(calls), calls)
			}
			if calls[0].Function.Name != tc.wantName {
				t.Errorf("name: got %q, want %q", calls[0].Function.Name, tc.wantName)
			}
			if len(calls[0].Function.Arguments) != len(tc.wantArgs) {
				t.Fatalf("got %d args (%+v), want %d (%+v)", len(calls[0].Function.Arguments), calls[0].Function.Arguments, len(tc.wantArgs), tc.wantArgs)
			}
			for k, want := range tc.wantArgs {
				if got := calls[0].Function.Arguments[k]; got != want {
					t.Errorf("arg %q: got %q, want %q", k, got, want)
				}
			}
			if tc.wantAfter != "" {
				if got := TextAfterToolCalls(tc.input); got != tc.wantAfter {
					t.Errorf("TextAfterToolCalls: got %q, want %q", got, tc.wantAfter)
				}
			}
		})
	}
}

func TestTextAfterToolCalls_EmbeddedGemmaQuoteTokensWithTail(t *testing.T) {
	inputs := []string{
		`call:say{text:<|"|>he said <|"|> "hi" ok<|"|>}Tail`,
		`call:say{text:<|"|>a <|"|> , b<|"|>}Tail`,
		`call:say{text:<|"|>x <|"|> note: y<|"|>}Tail`,
	}
	for _, input := range inputs {
		if got := TextAfterToolCalls(input); got != "Tail" {
			t.Errorf("TextAfterToolCalls(%q): got %q, want %q", input, got, "Tail")
		}
	}
}

func TestParseGemmaToolCalls_TwoPrettyPrintedCalls(t *testing.T) {
	input := "call:a{\n  x:<|\"|>v<|\"|>\n  y:<|\"|>w<|\"|>\n}\ncall:b{z:<|\"|>q<|\"|> , n:1}Done."
	calls := ParseToolCalls(input)
	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d: %+v", len(calls), calls)
	}
	if calls[0].Function.Name != "a" || calls[0].Function.Arguments["x"] != "v" || calls[0].Function.Arguments["y"] != "w" {
		t.Errorf("call[0]: got %+v, want a(x=v, y=w)", calls[0])
	}
	if calls[1].Function.Name != "b" || calls[1].Function.Arguments["z"] != "q" || calls[1].Function.Arguments["n"] != "1" {
		t.Errorf("call[1]: got %+v, want b(z=q, n=1)", calls[1])
	}
	if got := TextAfterToolCalls(input); got != "Done." {
		t.Errorf("TextAfterToolCalls: got %q, want %q", got, "Done.")
	}
}

func FuzzParseGemmaToolCalls(f *testing.F) {
	f.Add(`call:a{x:<|"|>v<|"|> } call:b{y:<|"|>w<|"|>}`)
	f.Add(`call:f{a:<|"|>x<|"|> , b:<|"|>y<|"|>}`)
	f.Add("call:f{\n  a:<|\"|>x<|\"|>\n  b:<|\"|>y<|\"|>\n}")
	f.Add(`call:say{text:<|"|>he said <|"|> "hi" ok<|"|>}Tail`)
	f.Add(`call:say{text:<|"|>a <|"|> , b<|"|>}Tail`)
	f.Add(`call:say{text:<|"|>x <|"|> note: y<|"|>}Tail`)
	f.Add("call:say{text:<|\"|>a <|\"|>\nnote: b<|\"|>c<|\"|>}")
	f.Add(`call:say{text:<|"|>a <|"|> , note: b<|"|>c<|"|>}`)
	f.Add(`call:say{text:it's a "} test", n:1}Tail`)
	f.Fuzz(func(t *testing.T, s string) {
		parseGemmaToolCalls(s)
		stripGemmaCallBlocks(s)
		ParseToolCalls(s)
		TextAfterToolCalls(s)
	})
}
