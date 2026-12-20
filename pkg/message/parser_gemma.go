package message

import (
	"regexp"
	"strings"
)

// gemmaKeyStartRE matches the start of a bare Gemma argument key: a word
// immediately followed by a colon, with no preceding separator. Used to
// detect when a closing quote token is immediately followed by the next
// key in a comma-less argument list.
var gemmaKeyStartRE = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*:`)

// gemmaQuoteToken is the canonical Gemma 4 string delimiter.
const gemmaQuoteToken = "<|\"|>"

// gemmaShortQuoteToken is an alternate form emitted by some Gemma 4 variants.
const gemmaShortQuoteToken = "<\">"

// gemmaBarePipeToken is the minimal pipe-delimited form emitted by Gemma 3
// models: <|> (pipe between angle brackets, no embedded quote character).
const gemmaBarePipeToken = "<|>"

// gemmaQuoteTokens lists all recognised Gemma string delimiters, longest first
// so prefix checks prefer the longer form when both could match.
var gemmaQuoteTokens = []string{gemmaQuoteToken, gemmaShortQuoteToken, gemmaBarePipeToken}

// gemma4TurnTagRE matches Gemma 4 turn boundary tokens in all observed forms:
//
//	<|turn>role  – canonical opening token (pipe-delimited)
//	<turn|>      – canonical closing token
//	<turn>role   – decoded form when TokenToPiece strips the pipe characters
//	</turn>      – alternate closing form
var gemma4TurnTagRE = regexp.MustCompile(`<\|turn>(model|user|assistant|system)?|<turn\|>|</?turn>(model|user|assistant|system)?`)

// gemma4ChannelTagRE matches Gemma 4 channel directives of the form
// <channel>channelname: (e.g. <channel>speak:) that prefix channel content.
var gemma4ChannelTagRE = regexp.MustCompile(`<channel>\w+:`)

// gemma4PipeChannelTagRE matches the pipe-delimited channel token forms:
//
//	<|channel>name  – canonical opening token (e.g. <|channel>speak)
//	<channel|>      – canonical closing token
var gemma4PipeChannelTagRE = regexp.MustCompile(`<\|channel>\w*|<channel\|>`)

// gemma4BareChannelRE matches a bare channel/command prefix at the very start
// of the string (e.g. "speak:", "wait:", "look:") emitted by Gemma 4 models
// that omit the <channel> wrapper. URL-scheme detection (http://) is handled
// in stripBareChannelPrefix rather than via a lookahead (unsupported in Go).
var gemma4BareChannelRE = regexp.MustCompile(`^[a-z][a-z0-9_]*:`)

// gemma4OrphanToolCallTagRE matches any remaining <toolcall>/<tool_call> tag
// variants (with or without pipe delimiters, with or without underscore, open
// or close forms) that survive block-level stripping. These are emitted as
// bare wrapper tokens by some Gemma 4 fine-tunes and must be cleaned up as a
// last resort so they never reach spoken/MQTT output.
var gemma4OrphanToolCallTagRE = regexp.MustCompile(`<\|?/?tool_?call\|?>`)

// gemma4OrphanToolResultTagRE matches orphaned <toolresult>, <toolresponse>,
// <toolcode>, <turnend>, and bare <turn> tags (with or without pipe delimiters,
// open or close forms) that survive block-level stripping. Also matches bare
// <turn> without a role suffix, and <turnend> which some Gemma 4 fine-tunes
// emit as a turn-boundary marker.
var gemma4OrphanToolResultTagRE = regexp.MustCompile(`<\|?/?(toolresult|toolresponse|toolcode|turnend)\|?>|<\|?turn\|?>`)

// stripBareChannelPrefix removes one or more leading channel/command prefixes
// from s (e.g. "angle:90wait:text" → "text"). Each prefix is either a bare
// word: or word:number pattern. URL schemes (followed by //) are preserved.
func stripBareChannelPrefix(s string) string {
	for {
		s = strings.TrimSpace(s)
		loc := gemma4BareChannelRE.FindStringIndex(s)
		if loc == nil {
			break
		}
		after := s[loc[1]:]
		if strings.HasPrefix(after, "//") {
			// URL scheme — leave intact.
			break
		}
		// Skip optional number suffix (e.g. angle:90 → skip "90").
		var numLen int
		for numLen < len(after) && after[numLen] >= '0' && after[numLen] <= '9' {
			numLen++
		}
		remaining := strings.TrimSpace(after[numLen:])
		if remaining == s {
			// No progress — avoid infinite loop.
			break
		}
		s = remaining
	}
	return s
}

// parseGemmaToolCalls parses Gemma 4's proprietary call: syntax.
// Format: call:funcname{key:<|"|>val<|"|>,key2:bare_val}
// Multiple calls may appear back-to-back or separated by arbitrary text.
func parseGemmaToolCalls(response string) []ToolCall {
	var calls []ToolCall

	remaining := response
	for {
		idx := strings.Index(remaining, "call:")
		if idx == -1 {
			break
		}
		remaining = remaining[idx+5:]

		// Function name ends at the opening brace.
		braceIdx := strings.Index(remaining, "{")
		if braceIdx == -1 {
			break
		}
		name := strings.TrimSpace(remaining[:braceIdx])
		remaining = remaining[braceIdx:]

		// Find the matching closing brace. When the model uses mixed
		// quoting the brace matcher can fail; in that case take
		// everything remaining as the raw args so the call still fires.
		braceEnd := findGemmaBraceEnd(remaining)
		var argsRaw string
		if braceEnd == -1 {
			argsRaw = remaining[1:]
			remaining = ""
		} else {
			argsRaw = remaining[1:braceEnd] // content between { and }
			remaining = remaining[braceEnd+1:]
		}

		args := parseGemmaArgs(argsRaw)
		// Only create a tool call when the function has a name and at least
		// one argument.  An empty brace block call:func{} is a model error —
		// skip it rather than dispatching a call that will always fail.
		if name != "" && len(args) > 0 {
			calls = append(calls, ToolCall{
				Type: "function",
				Function: ToolFunction{
					Name:      name,
					Arguments: args,
				},
			})
		}

		if remaining == "" {
			break
		}
	}

	return calls
}

// lastGemmaToolCallEnd skips each complete block so a literal call: in
// an argument cannot start another call.
func lastGemmaToolCallEnd(s string) int {
	lastEnd := -1
	rest := s
	for {
		_, after, ok := strings.Cut(rest, "call:")
		if !ok {
			break
		}
		start := strings.IndexByte(after, '{')
		if start < 0 {
			break
		}
		args := after[start:]
		end := findGemmaBraceEnd(args)
		if end < 0 {
			end = findPlainBraceEnd(args)
		}
		if end < 0 {
			// Try the final marker once if an earlier call was truncated.
			idx := strings.LastIndex(args, "call:")
			if idx < 0 {
				break
			}
			rest = args[idx:]
			continue
		}
		rest = args[end+1:]
		lastEnd = len(s) - len(rest)
	}
	return lastEnd
}

// stripGemmaCallBlocks removes all call:funcname{...} blocks from s,
// leaving only the non-tool-call text content.
func stripGemmaCallBlocks(s string) string {
	for {
		callIdx := strings.Index(s, "call:")
		if callIdx == -1 {
			break
		}
		braceStartOff := strings.Index(s[callIdx+5:], "{")
		if braceStartOff == -1 {
			break
		}
		braceStart := callIdx + 5 + braceStartOff
		braceEnd := findGemmaBraceEnd(s[braceStart:])
		if braceEnd == -1 {
			s = s[:callIdx]
			break
		}
		s = s[:callIdx] + s[braceStart+braceEnd+1:]
	}
	return s
}

// findPlainBraceEnd finds the matching closing brace for the opening brace at
// position 0 using simple brace depth counting without quote awareness. Used
// as a fallback in TextAfterToolCalls when quote-aware matching returns -1.
func findPlainBraceEnd(s string) int {
	if len(s) == 0 || s[0] != '{' {
		return -1
	}
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// findJSONStringEnd scans from an opening '"' at openIdx and returns the index
// of its matching unescaped closing '"', or -1 if no closing quote exists.
func findJSONStringEnd(s string, openIdx int) int {
	i := openIdx + 1
	for i < len(s) {
		if s[i] == '\\' {
			i += 2 // skip escaped character
			continue
		}
		if s[i] == '"' {
			return i
		}
		i++
	}
	return -1
}

// isGemmaWhitespace reports whether b is ASCII whitespace inside a Gemma call.
func isGemmaWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

// isStandardQuoteFollow reports whether b can follow a closing standard double
// quote — comma, closing brace, or ASCII whitespace.
func isStandardQuoteFollow(b byte) bool {
	return b == ',' || b == '}' || isGemmaWhitespace(b)
}

// isStructuralQuoteStart reports whether the '"' at idx begins a JSON-quoted
// key or value — i.e. the nearest preceding non-whitespace byte is a structural
// delimiter ({, [, ,, or :).
func isStructuralQuoteStart(s string, idx int) bool {
	j := idx - 1
	for j >= 0 && isGemmaWhitespace(s[j]) {
		j--
	}
	if j < 0 {
		return false
	}
	switch s[j] {
	case '{', '[', ',', ':':
		return true
	}
	return false
}

// findGemmaBraceEnd finds the closing brace that matches the opening brace at
// position 0, accounting for nested braces. Returns the index of the closing
// brace, or -1 if not found. Braces inside quoted strings are ignored so that
// content like `board[move-1] != 0 {` doesn't break the match.
//
// Two quoting modes are supported, including mixed within the same response:
//   - Gemma quote tokens from gemmaQuoteTokens (<|"|>, <">, and Gemma 3
//     gemmaBarePipeToken <|>): checked first and paired as open/close
//     delimiters; everything between them (including standard " and braces) is
//     skipped.
//   - Standard JSON " quotes: handled outside a Gemma quote span at structural
//     key/value boundaries, or as a closed whitespace-delimited quoted phrase
//     inside an unquoted value whose closing '"' is followed by ',', '}', or
//     whitespace with a closing brace still ahead. Unclosed stray quotes
//     (e.g. note:say "hi}Tail) are not allowed to swallow the closing brace.
func findGemmaBraceEnd(s string) int {
	if len(s) == 0 || s[0] != '{' {
		return -1
	}

	depth := 0
	i := 0
	for i < len(s) {
		// Pair any Gemma quote token — skip everything between open and close.
		skipped := false
		for _, tok := range gemmaQuoteTokens {
			if strings.HasPrefix(s[i:], tok) {
				i += len(tok)
				for i < len(s) {
					if strings.HasPrefix(s[i:], tok) {
						i += len(tok)
						break
					}
					i++
				}
				skipped = true
				break
			}
		}
		if skipped {
			continue
		}

		// Skip standard JSON quoted strings outside a Gemma quote span.
		// At structural boundaries ({, [, ,, : with optional whitespace) skip
		// any closed JSON string; after whitespace inside an unquoted value
		// (e.g. text:it's a "} test", n:1}) only skip when the first closing '"'
		// is followed by ',', '}', or whitespace and a '}' still follows, so a
		// stray quote (e.g. note:say "hi} call:b{z:"q"}) cannot pair with a
		// later opening quote and swallow the call's closing brace.
		if s[i] == '"' && i > 0 {
			if isStructuralQuoteStart(s, i) {
				if closeIdx := findJSONStringEnd(s, i); closeIdx >= 0 {
					i = closeIdx + 1
					continue
				}
			} else if isGemmaWhitespace(s[i-1]) {
				if closeIdx := findJSONStringEnd(s, i); closeIdx >= 0 &&
					closeIdx+1 < len(s) &&
					isStandardQuoteFollow(s[closeIdx+1]) &&
					strings.IndexByte(s[closeIdx+1:], '}') >= 0 {
					i = closeIdx + 1
					continue
				}
			}
		}

		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
		i++
	}

	return -1
}

// gemmaArgKeyValueStart reports whether s starts with a Gemma argument key
// (bare `word:` or JSON `"key":`) and returns the index immediately after the
// colon, or -1 if s does not begin with a key.
func gemmaArgKeyValueStart(s string) int {
	if loc := gemmaKeyStartRE.FindStringIndex(s); loc != nil {
		return loc[1]
	}
	if len(s) > 0 && s[0] == '"' {
		if end := findJSONStringEnd(s, 0); end > 1 && end+1 < len(s) && s[end+1] == ':' {
			return end + 2
		}
	}
	return -1
}

// isValidGemmaNextValue reports whether val (the trimmed text immediately after
// a candidate next argument's colon) begins a plausible Gemma argument value
// rather than the continuation of a single quoted string containing embedded
// quote tokens (such as `call:say{text:<|"|>a <|"|> , note: b<|"|>c<|"|>}`).
func isValidGemmaNextValue(val, token string, remainingTokens int) bool {
	if val == "" {
		return false
	}

	// Gemma-quoted next value (same or alternate Gemma delimiter).
	for _, tok := range gemmaQuoteTokens {
		if strings.HasPrefix(val, tok) {
			if tok == token {
				// Accept an even remaining token count, or a single opening
				// token for a truncated final argument.
				return remainingTokens%2 == 0 || remainingTokens == 1
			}
			return remainingTokens%2 == 0
		}
	}

	// Standard JSON-quoted next value: must close cleanly before end, ',', '}',
	// ']', or whitespace + separator/next key, with even remaining Gemma tokens.
	if val[0] == '"' {
		if remainingTokens%2 != 0 {
			return false
		}
		end := findJSONStringEnd(val, 0)
		if end == -1 {
			return false
		}
		after := strings.TrimLeft(val[end+1:], " \t\r\n")
		if after == "" || after[0] == '}' || after[0] == ']' {
			return true
		}
		if after[0] == ',' {
			afterComma := strings.TrimLeft(after[1:], " \t\r\n")
			return afterComma == "" || afterComma[0] == '}' || afterComma[0] == ']' || gemmaArgKeyValueStart(afterComma) != -1
		}
		return gemmaArgKeyValueStart(after) != -1
	}

	// Nested object value: must have a matching brace and even remaining tokens.
	if val[0] == '{' {
		return remainingTokens%2 == 0 && findGemmaBraceEnd(val) != -1
	}

	// Bare value (number, bool, identifier, etc.): read to ',' or '}' (matching
	// parseGemmaArgs). A real bare value does not contain the enclosing Gemma
	// quote token, and any comma after it must lead to end/delimiter or another
	// argument key.
	if remainingTokens%2 != 0 {
		return false
	}
	bare := val
	sepIdx := strings.IndexAny(val, ",}")
	if sepIdx != -1 {
		bare = val[:sepIdx]
	}
	if strings.Contains(bare, token) {
		return false
	}
	if sepIdx != -1 && val[sepIdx] == ',' {
		afterComma := strings.TrimLeft(val[sepIdx+1:], " \t\r\n")
		return afterComma == "" || afterComma[0] == '}' || afterComma[0] == ']' || gemmaArgKeyValueStart(afterComma) != -1
	}
	return true
}

// canCloseGemmaQuoteAfterWhitespace reports whether a candidate closing Gemma
// quote token followed by ASCII whitespace actually ends the current argument
// value rather than appearing embedded inside the string content.
//
// It accepts whitespace followed by:
//   - end of string (or closing `}` / `]` with an even remaining token count),
//   - a comma before end/closing delimiter or before a valid next argument key
//     and plausible argument value,
//   - a newline before a valid next argument key and plausible argument value
//     (pretty-printed comma-less args).
func canCloseGemmaQuoteAfterWhitespace(s, token string, afterQuote int) bool {
	next := afterQuote
	sawNewline := false
	for next < len(s) && isGemmaWhitespace(s[next]) {
		if s[next] == '\n' || s[next] == '\r' {
			sawNewline = true
		}
		next++
	}
	rest := s[next:]
	if len(rest) == 0 {
		return true
	}
	remainingTokens := strings.Count(s[afterQuote:], token)
	if rest[0] == '}' || rest[0] == ']' {
		return remainingTokens%2 == 0
	}

	var keyCand string
	switch {
	case rest[0] == ',':
		j := 1
		for j < len(rest) && isGemmaWhitespace(rest[j]) {
			j++
		}
		afterComma := rest[j:]
		if len(afterComma) == 0 || afterComma[0] == '}' || afterComma[0] == ']' {
			return remainingTokens%2 == 0
		}
		keyCand = afterComma
	case sawNewline:
		keyCand = rest
	default:
		return false
	}

	valIdx := gemmaArgKeyValueStart(keyCand)
	if valIdx == -1 {
		return false
	}
	val := strings.TrimLeft(keyCand[valIdx:], " \t\r\n")
	return isValidGemmaNextValue(val, token, remainingTokens)
}

// findClosingGemmaQuote finds the position of the closing quote token that
// ends a value. For nested structures containing their own tokens, the correct
// closing token is the one followed by a structural character (comma, closing
// brace/bracket, or double-quote for JSON transition), a bare next key,
// valid whitespace-separated argument boundary, or end of string.
func findClosingGemmaQuote(s, token string) int {
	searchFrom := 0

	for {
		idx := strings.Index(s[searchFrom:], token)
		if idx == -1 {
			return -1
		}

		pos := searchFrom + idx
		afterQuote := pos + len(token)

		if afterQuote >= len(s) {
			return pos
		}

		// Closing token if followed by a structural character.
		// Accept double-quote as a valid transition character since the
		// model may mix Gemma format with standard JSON mid-output.
		switch s[afterQuote] {
		case ',', '}', ']', '"':
			return pos
		}

		// Also accept when followed by a bare word+colon: Gemma sometimes omits
		// the comma separator between arguments, e.g.
		//   command:<|"|>slowlook<|"|>angle:135
		if gemmaKeyStartRE.MatchString(s[afterQuote:]) {
			return pos
		}

		// Accept whitespace before end/delimiter, before a comma + next key,
		// or across a newline before the next key in pretty-printed calls.
		if isGemmaWhitespace(s[afterQuote]) && canCloseGemmaQuoteAfterWhitespace(s, token, afterQuote) {
			return pos
		}

		searchFrom = afterQuote
	}
}

// findClosingStandardQuote finds the closing " that ends a JSON-like value.
// The correct closing quote is the one followed by a structural character
// (comma, closing brace) or end of string — not one embedded in content.
func findClosingStandardQuote(s string) int {
	searchFrom := 0

	for {
		idx := strings.Index(s[searchFrom:], "\"")
		if idx == -1 {
			return -1
		}

		pos := searchFrom + idx

		// Skip escaped quotes (an odd number of immediately preceding backslashes).
		backslashes := 0
		for j := pos - 1; j >= 0 && s[j] == '\\'; j-- {
			backslashes++
		}
		if backslashes%2 == 1 {
			searchFrom = pos + 1
			continue
		}

		afterQuote := pos + 1
		if afterQuote >= len(s) {
			return pos
		}

		if isStandardQuoteFollow(s[afterQuote]) {
			return pos
		}

		searchFrom = afterQuote
	}
}

// parseGemmaArgs parses the key-value pairs inside a Gemma4 tool call argument
// block. Values may be delimited by any token in gemmaQuoteTokens (<|"|>, <">,
// or Gemma 3 gemmaBarePipeToken <|>) or standard JSON double quotes.
// Format: key1:<|"|>value1<|"|>, key2:<|"|>value2<|"|>
func parseGemmaArgs(raw string) map[string]string {
	args := make(map[string]string)
	remaining := raw

	for len(remaining) > 0 {
		colonIdx := strings.Index(remaining, ":")
		if colonIdx == -1 {
			break
		}

		key := strings.TrimLeft(remaining[:colonIdx], ", \t\r\n")
		key = strings.Trim(key, "\"")
		remaining = remaining[colonIdx+1:]

		// Strip leading whitespace between the colon and the value. Models that
		// emit JSON-style key: "value" pairs (with a space after the colon) would
		// otherwise fail the quote-prefix checks below.
		remaining = strings.TrimSpace(remaining)

		// Value wrapped in any recognised Gemma quote token.
		var openToken string
		for _, tok := range gemmaQuoteTokens {
			if strings.HasPrefix(remaining, tok) {
				openToken = tok
				break
			}
		}
		if openToken != "" {
			remaining = remaining[len(openToken):]

			endQuote := findClosingGemmaQuote(remaining, openToken)
			if endQuote == -1 {
				args[key] = strings.TrimSpace(remaining)
				break
			}

			args[key] = remaining[:endQuote]
			remaining = remaining[endQuote+len(openToken):]
			continue
		}

		// Value wrapped in standard JSON double quotes.
		if strings.HasPrefix(remaining, "\"") {
			remaining = remaining[1:]

			endQuote := findClosingStandardQuote(remaining)
			if endQuote == -1 {
				args[key] = strings.TrimSpace(remaining)
				break
			}

			args[key] = remaining[:endQuote]
			remaining = remaining[endQuote+1:]
			continue
		}

		// Bare value (number, bool, etc.) — read to next comma or }.
		// If the value begins with { it is a nested object: parse it
		// recursively and merge its key-value pairs into the parent map
		// rather than storing the raw brace text.
		if strings.HasPrefix(remaining, "{") {
			nestedEnd := findGemmaBraceEnd(remaining)
			var nestedRaw string
			if nestedEnd == -1 {
				nestedRaw = remaining[1:]
				remaining = ""
			} else {
				nestedRaw = remaining[1:nestedEnd]
				remaining = remaining[nestedEnd+1:]
			}
			for k, v := range parseGemmaArgs(nestedRaw) {
				args[k] = v
			}
			if remaining == "" {
				break
			}
			continue
		}

		endIdx := strings.IndexAny(remaining, ",}")
		var v string
		if endIdx == -1 {
			v = strings.TrimSpace(remaining)
			remaining = ""
		} else {
			v = strings.TrimSpace(remaining[:endIdx])
			remaining = remaining[endIdx:]
		}
		args[key] = v

		if remaining == "" {
			break
		}
	}

	return args
}
