//go:build !zogg_minimal_lexers

package ansi

import (
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// lexerFor selects the chroma lexer for a fence language,
// analysing the code when the language is unknown. The
// default build carries chroma's full embedded registry;
// the zogg_minimal_lexers build tag selects a curated
// subset instead (fork v2.2.7, zogg B25).
func lexerFor(language, code string) chroma.Lexer {
	l := lexers.Get(language)
	if l == nil {
		l = lexers.Analyse(code)
	}
	if l == nil {
		l = lexers.Fallback
	}
	return l
}
