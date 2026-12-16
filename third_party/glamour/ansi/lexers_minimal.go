//go:build zogg_minimal_lexers

package ansi

import (
	"embed"
	"io/fs"
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// Minimal lexer subset (fork v2.2.7, zogg B25): building
// with -tags zogg_minimal_lexers replaces chroma's full
// embedded registry (240 lexers) with the curated subset in
// lexers-subset/ — yaml, json, toml, ini, xml, python, bash,
// diff, sql, rust, c, cpp, java, javascript, typescript,
// html, css, dockerfile, makefile — plus hand-written Go and
// Markdown lexers adapted from chroma's (MIT; see
// lexers-subset/LICENSE.chroma). Unknown languages fall back
// to plain text. For small/embedded systems.

//go:embed lexers-subset/*.xml
var subsetFS embed.FS

var subsetRegistry = func() *chroma.LexerRegistry {
	reg := chroma.NewLexerRegistry()
	paths, err := fs.Glob(subsetFS, "lexers-subset/*.xml")
	if err != nil {
		panic(err)
	}
	for _, path := range paths {
		reg.Register(chroma.MustNewXMLLexer(subsetFS, path))
	}
	reg.Register(goLexer())
	if html := reg.Get("html"); html != nil {
		reg.Register(chroma.DelegatingLexer(html, markdownLexer()))
	} else {
		reg.Register(markdownLexer())
	}
	return reg
}()

var fallbackLexer chroma.Lexer = chroma.MustNewLexer(&chroma.Config{
	Name:      "fallback",
	Aliases:   []string{"fallback"},
	Filenames: []string{"*"},
}, func() chroma.Rules {
	return chroma.Rules{"root": {{Pattern: `.|\n`, Type: chroma.Text}}}
})

func lexerFor(language, code string) chroma.Lexer {
	l := subsetRegistry.Get(language)
	if l == nil {
		l = subsetRegistry.Analyse(code)
	}
	if l == nil {
		l = fallbackLexer
	}
	return l
}

func goLexer() chroma.Lexer {
	return chroma.MustNewLexer(
		&chroma.Config{
			Name:      "Go",
			Aliases:   []string{"go", "golang"},
			Filenames: []string{"*.go"},
			MimeTypes: []string{"text/x-gosrc"},
			EnsureNL:  true,
		},
		func() chroma.Rules {
			return chroma.Rules{
				"root": {
					{Pattern: `\n`, Type: chroma.Text},
					{Pattern: `\s+`, Type: chroma.Text},
					{Pattern: `//(.*?)(\n)`, Type: chroma.ByGroups(chroma.CommentSingle, chroma.Text)},
					{Pattern: `/(\\\n)?[*](.|\n)*?[*](\\\n)?/`, Type: chroma.CommentMultiline},
					{Pattern: `(import|package)\b`, Type: chroma.KeywordNamespace},
					{Pattern: `(var|func|struct|map|chan|type|interface|const)\b`, Type: chroma.KeywordDeclaration},
					{Pattern: chroma.Words(``, `\b`, `break`, `default`, `select`, `case`, `defer`, `go`, `else`, `goto`, `switch`, `fallthrough`, `if`, `range`, `continue`, `for`, `return`), Type: chroma.Keyword},
					{Pattern: `(true|false|iota|nil)\b`, Type: chroma.KeywordConstant},
					{Pattern: chroma.Words(``, `\b`, `uint`, `uint8`, `uint16`, `uint32`, `uint64`, `int`, `int8`, `int16`, `int32`, `int64`, `float`, `float32`, `float64`, `complex64`, `complex128`, `byte`, `rune`, `string`, `bool`, `error`, `uintptr`), Type: chroma.KeywordType},
					{Pattern: `\d+(\.\d+)?([eE][+-]?\d+)?i?`, Type: chroma.LiteralNumber},
					{Pattern: `0[xX][0-9a-fA-F_]+`, Type: chroma.LiteralNumberHex},
					{Pattern: "`[^`]*`", Type: chroma.LiteralString},
					{Pattern: `"(\\\\|\\"|[^"])*"`, Type: chroma.LiteralString},
					{Pattern: `'(\\\\['"\\abfnrtv]|\\x[0-9a-fA-F]{2}|\\[0-7]{1,3}|\\u[0-9a-fA-F]{4}|[^\\])'`, Type: chroma.LiteralStringChar},
					{Pattern: `([a-zA-Z_]\w*)(\s*)(\()`, Type: chroma.ByGroups(chroma.NameFunction, chroma.Text, chroma.Punctuation)},
					{Pattern: `[|^<>=!()\[\]{}.,;:~]`, Type: chroma.Punctuation},
					{Pattern: `[^\W\d]\w*`, Type: chroma.NameOther},
				},
			}
		},
	).SetAnalyser(func(text string) float32 {
		if strings.Contains(text, "fmt.") && strings.Contains(text, "package ") {
			return 0.5
		}
		if strings.Contains(text, "package ") {
			return 0.1
		}
		return 0.0
	})
}

func markdownLexer() chroma.Lexer {
	return chroma.MustNewLexer(
		&chroma.Config{
			Name:      "markdown",
			Aliases:   []string{"md", "mkd"},
			Filenames: []string{"*.md", "*.mkd", "*.markdown"},
			MimeTypes: []string{"text/x-markdown"},
		},
		func() chroma.Rules {
			return chroma.Rules{
				"root": {
					{Pattern: `^(#[^#].+\n)`, Type: chroma.ByGroups(chroma.GenericHeading)},
					{Pattern: `^(#{2,6}.+\n)`, Type: chroma.ByGroups(chroma.GenericSubheading)},
					{Pattern: `^(\s*)([*-] )(\[[ xX]\])( .+\n)`, Type: chroma.ByGroups(chroma.Text, chroma.Keyword, chroma.Keyword, chroma.UsingSelf("inline"))},
					{Pattern: `^(\s*)([*-])(\s)(.+\n)`, Type: chroma.ByGroups(chroma.Text, chroma.Keyword, chroma.Text, chroma.UsingSelf("inline"))},
					{Pattern: `^(\s*)([0-9]+\.)( .+\n)`, Type: chroma.ByGroups(chroma.Text, chroma.Keyword, chroma.UsingSelf("inline"))},
					{Pattern: `^(\s*>\s)(.+\n)`, Type: chroma.ByGroups(chroma.Keyword, chroma.GenericEmph)},
					{Pattern: "^(```\\n)([\\w\\W]*?)(^```$)", Type: chroma.ByGroups(chroma.String, chroma.Text, chroma.String)},
					chroma.Include("inline"),
				},
				"inline": {
					{Pattern: `\\.`, Type: chroma.Text},
					{Pattern: `(\s)(\*|_)((?:(?!\2).)*)(\2)((?=\W|\n))`, Type: chroma.ByGroups(chroma.Text, chroma.GenericEmph, chroma.GenericEmph, chroma.GenericEmph, chroma.Text)},
					{Pattern: `(\s)((\*\*|__).*?)\3((?=\W|\n))`, Type: chroma.ByGroups(chroma.Text, chroma.GenericStrong, chroma.GenericStrong, chroma.Text)},
					{Pattern: "`[^`]+`", Type: chroma.LiteralStringBacktick},
					{Pattern: `(!?\[)([^]]+)(\])(\()([^)]+)(\))`, Type: chroma.ByGroups(chroma.Text, chroma.NameTag, chroma.Text, chroma.Text, chroma.NameAttribute, chroma.Text)},
					{Pattern: `[^\s]+`, Type: chroma.Other},
					{Pattern: `.|\n`, Type: chroma.Other},
				},
			}
		},
	)
}
