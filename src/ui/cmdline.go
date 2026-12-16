package ui

import (
	"fmt"
	"strings"
	"time"
)

// External renderer command lines (design B3/B14 amendment,
// v1.10.0): the html_converter and mermaid_renderer config
// values may be a full command line — a program with its own
// arguments, e.g. `mdream --origin` or
// `figurehead convert --color never` — or a script path, the
// escape hatch for anything a command line cannot express. The
// value is split into argv words here; no shell is ever run, so
// pipes, redirection and expansion do not exist.

// splitCommandLine splits a configured command line into argv
// words. Whitespace separates words; single quotes quote
// literally; double quotes quote with backslash escapes; a
// backslash outside quotes escapes the next character. An empty
// or all-whitespace value yields no words (the disabled
// configuration). An unterminated quote or a trailing backslash
// is an error.
func splitCommandLine(s string) ([]string, error) {
	var words []string
	var cur strings.Builder
	inWord := false
	flush := func() {
		if inWord {
			words = append(words, cur.String())
			cur.Reset()
			inWord = false
		}
	}
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			flush()
		case c == '\'':
			inWord = true
			closed := false
			for i++; i < len(runes); i++ {
				if runes[i] == '\'' {
					closed = true
					break
				}
				cur.WriteRune(runes[i])
			}
			if !closed {
				return nil, fmt.Errorf("unterminated single quote in command line %q", s)
			}
		case c == '"':
			inWord = true
			closed := false
			for i++; i < len(runes); i++ {
				if runes[i] == '"' {
					closed = true
					break
				}
				if runes[i] == '\\' {
					i++
					if i >= len(runes) {
						break
					}
				}
				cur.WriteRune(runes[i])
			}
			if !closed {
				return nil, fmt.Errorf("unterminated double quote in command line %q", s)
			}
		case c == '\\':
			inWord = true
			i++
			if i >= len(runes) {
				return nil, fmt.Errorf("trailing backslash in command line %q", s)
			}
			cur.WriteRune(runes[i])
		default:
			inWord = true
			cur.WriteRune(c)
		}
	}
	flush()
	return words, nil
}

// defaultRendererTimeout bounds one external renderer run when
// the configured timeout is unset or invalid (design B3/B14
// amendment, v1.10.0).
const defaultRendererTimeout = 15 * time.Second

// rendererTimeout resolves a configured renderer timeout in
// seconds: a positive value is taken as-is; zero, negative or
// invalid (viper yields 0 for an unparsable value) falls back
// to the default, so a hung renderer can never hang the pager
// indefinitely.
func rendererTimeout(seconds int) time.Duration {
	if seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	return defaultRendererTimeout
}
