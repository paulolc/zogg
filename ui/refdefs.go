package ui

import (
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// This file implements zogg's reference-definition links (design
// B5): a standard Markdown reference definition, `[label]: dest`,
// makes the label itself linkable text — occurrences of the label
// become links with no link syntax at the point of use, matched the
// way implicit links match (case-sensitive, word-bounded, longest
// match wins). The definition lines are dropped from the rendering
// by the Markdown parser itself, as in standard Markdown.
//
// Scope is not document-global as in standard Markdown. A
// definition binds occurrences in the section block where it sits
// (the heading block containing it, subsections included). A block
// of definitions placed immediately after a fenced code block or a
// figure is scoped to that block instead: its labels bind only
// inside the block. Rendered mermaid diagrams are excluded: no
// links are observed inside diagram art, and a definition block
// after a mermaid block falls back to section scope.

type refDef struct {
	label   string // matchable text: the label as authored, whitespace-normalised
	dest    string // destination as authored
	first   int    // first line of the definition
	last    int    // last line the definition consumes (destination/title lines)
}

// refDefBlock is a run of definitions sharing one scope.
type refDefBlock struct {
	defs        []refDef
	first       int // first definition line of the block
	lo, hi      int // inclusive line range the block's labels bind in
	blockScoped bool // scoped to a code block or figure, not the section
	figure      bool // the block it scopes to is a figure
}

var refDefStartRe = regexp.MustCompile(`^ {0,3}\[([^\]]+)\]:[ \t]*(.*)$`)

var figureRe = regexp.MustCompile(`^!\[[^\]]*\](\([^)]*\)|\[[^\]]*\]|\[\])$`)

// parseDest parses a link destination at the start of s: the
// <...> form or a run of non-space characters. It returns the
// destination and the remainder of s.
func parseDest(s string) (dest, rest string, ok bool) {
	s = strings.TrimLeft(s, " \t")
	if s == "" {
		return "", "", false
	}
	if s[0] == '<' {
		end := strings.IndexByte(s, '>')
		if end < 0 {
			return "", "", false
		}
		return s[1:end], s[end+1:], true
	}
	end := strings.IndexAny(s, " \t")
	if end < 0 {
		return s, "", true
	}
	return s[:end], s[end:], true
}

// isTitleText reports whether s is exactly one link title:
// "title", 'title' or (title).
func isTitleText(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) < 2 {
		return false
	}
	switch {
	case s[0] == '"' && s[len(s)-1] == '"':
		return !strings.Contains(s[1:len(s)-1], "\"")
	case s[0] == '\'' && s[len(s)-1] == '\'':
		return !strings.Contains(s[1:len(s)-1], "'")
	case s[0] == '(' && s[len(s)-1] == ')':
		return !strings.ContainsAny(s[1:len(s)-1], "()")
	}
	return false
}

// parseRefDefAt parses a reference definition starting at line i.
// The definition must start its paragraph: the preceding line is
// blank, a heading, a fence/code line, another definition line, or
// the start of the document — a definition line in the middle of a
// paragraph is paragraph text, as in CommonMark.
func parseRefDefAt(a *sourceAnalysis, i int, defLines map[int]bool) (refDef, bool) {
	if a.codeLn[i] {
		return refDef{}, false
	}
	if i > 0 {
		prev := i - 1
		if !defLines[prev] && !a.headingLn[prev] && !a.codeLn[prev] &&
			strings.TrimSpace(a.lines[prev]) != "" {
			return refDef{}, false
		}
	}
	m := refDefStartRe.FindStringSubmatch(a.lines[i])
	if m == nil {
		return refDef{}, false
	}
	label := strings.Join(strings.Fields(m[1]), " ")
	if label == "" {
		return refDef{}, false
	}
	def := refDef{label: label, first: i, last: i}
	rest := m[2]
	if dest, after, ok := parseDest(rest); ok {
		after = strings.TrimSpace(after)
		switch {
		case after == "":
			def.dest = dest
			return def, true
		case isTitleText(after):
			def.dest = dest
			return def, true
		case i+1 < len(a.lines) && !a.codeLn[i+1] && isTitleText(a.lines[i+1]):
			def.dest = dest
			def.last = i + 1
			return def, true
		}
		return refDef{}, false
	}
	if strings.TrimSpace(rest) != "" {
		return refDef{}, false
	}
	// The destination sits on the next line.
	j := i + 1
	if j >= len(a.lines) || a.codeLn[j] || strings.TrimSpace(a.lines[j]) == "" {
		return refDef{}, false
	}
	dest, after, ok := parseDest(a.lines[j])
	if !ok {
		return refDef{}, false
	}
	after = strings.TrimSpace(after)
	switch {
	case after == "":
		def.dest, def.last = dest, j
		return def, true
	case isTitleText(after):
		def.dest, def.last = dest, j
		return def, true
	case j+1 < len(a.lines) && !a.codeLn[j+1] && isTitleText(a.lines[j+1]):
		def.dest, def.last = dest, j + 1
		return def, true
	}
	return refDef{}, false
}

// fenceBlock is one fenced code block in the source.
type fenceBlock struct {
	open, close int // fence lines; content is open+1 .. close-1
	info        string
	art         bool // a substituted mermaid diagram
}

// scanFences lists the document's fenced code blocks.
func scanFences(a *sourceAnalysis, art [][2]int) []fenceBlock {
	var blocks []fenceBlock
	inFence := false
	var cur fenceBlock
	var fenceChar byte
	var fenceLen int
	for i, ln := range a.lines {
		c, n, ok := fenceMarker(ln)
		if !ok {
			continue
		}
		if !inFence {
			inFence, fenceChar, fenceLen = true, c, n
			cur = fenceBlock{open: i, close: -1}
			trimmed := strings.TrimLeft(ln, " ")
			cur.info = strings.TrimSpace(trimmed[n:])
			continue
		}
		if c == fenceChar && n >= fenceLen {
			cur.close = i
			for _, r := range art {
				if cur.open >= r[0] && cur.open <= r[1] {
					cur.art = true
				}
			}
			blocks = append(blocks, cur)
			inFence = false
		}
	}
	return blocks
}

// sectionScope returns the inclusive line range of the section
// block containing line at: from its heading to just before the
// next heading of the same or a higher level.
func sectionScope(a *sourceAnalysis, at int) (int, int) {
	hi := len(a.lines) - 1
	idx := -1
	for i, h := range a.sectionHeads {
		if h.line > at {
			break
		}
		idx = i
	}
	if idx < 0 {
		if len(a.sectionHeads) > 0 {
			hi = a.sectionHeads[0].line - 1
		}
		return 0, hi
	}
	h := a.sectionHeads[idx]
	for _, next := range a.sectionHeads[idx+1:] {
		if next.level <= h.level {
			hi = next.line - 1
			break
		}
	}
	return h.line, hi
}

// parseRefDefBlocks parses the document's reference definitions,
// groups them into blocks (runs separated only by blank lines) and
// resolves each block's scope.
func parseRefDefBlocks(a *sourceAnalysis, art [][2]int) []*refDefBlock {
	defLines := map[int]bool{}
	var defs []refDef
	for i := range a.lines {
		def, ok := parseRefDefAt(a, i, defLines)
		if !ok {
			continue
		}
		defs = append(defs, def)
		for ln := def.first; ln <= def.last; ln++ {
			defLines[ln] = true
		}
	}
	if len(defs) == 0 {
		return nil
	}

	var blocks []*refDefBlock
	for _, def := range defs {
		if n := len(blocks); n > 0 {
			prev := blocks[n-1]
			blank := true
			for ln := prev.defs[len(prev.defs)-1].last + 1; ln < def.first; ln++ {
				if strings.TrimSpace(a.lines[ln]) != "" {
					blank = false
					break
				}
			}
			if blank {
				prev.defs = append(prev.defs, def)
				continue
			}
		}
		blocks = append(blocks, &refDefBlock{defs: []refDef{def}, first: def.first})
	}

	fences := scanFences(a, art)
	closeOf := map[int]fenceBlock{}
	for _, fb := range fences {
		if fb.close >= 0 {
			closeOf[fb.close] = fb
		}
	}

	for _, b := range blocks {
		// The block above: the first non-blank line before the
		// block decides between block scope and section scope.
		j := b.first - 1
		for j >= 0 && strings.TrimSpace(a.lines[j]) == "" {
			j--
		}
		if j >= 0 {
			if fb, ok := closeOf[j]; ok && firstWord(fb.info) != "mermaid" && !fb.art {
				b.lo, b.hi = fb.open+1, fb.close-1
				b.blockScoped = true
			} else if !ok && isFigureLine(a, j) {
				b.lo, b.hi = j, j
				b.blockScoped = true
				b.figure = true
			}
		}
		if !b.blockScoped {
			b.lo, b.hi = sectionScope(a, b.first)
		}
	}
	return blocks
}

// isFigureLine reports whether line j is a standalone figure: a
// one-line paragraph whose whole content is a single image.
func isFigureLine(a *sourceAnalysis, j int) bool {
	if a.codeLn[j] || a.headingLn[j] {
		return false
	}
	if j > 0 {
		prev := a.lines[j-1]
		if strings.TrimSpace(prev) != "" && !a.headingLn[j-1] && !a.codeLn[j-1] {
			return false // the paragraph starts above: not a lone figure line
		}
	}
	if j+1 < len(a.lines) {
		next := a.lines[j+1]
		if strings.TrimSpace(next) != "" && !a.headingLn[j+1] && !a.codeLn[j+1] &&
			refDefStartRe.FindStringSubmatch(next) == nil {
			// A following text line makes this a multi-line
			// paragraph. (A following definition line is the
			// block this figure scopes for.)
			return false
		}
	}
	return figureRe.MatchString(strings.TrimSpace(a.lines[j]))
}

// scanRefDefLinks finds the occurrences bound by the document's
// reference definitions, as extra links for the renderer.
func scanRefDefLinks(a *sourceAnalysis, art [][2]int) []srcLink {
	if a == nil {
		return nil
	}
	blocks := parseRefDefBlocks(a, art)
	if len(blocks) == 0 {
		return nil
	}
	defLines := map[int]bool{}
	for _, b := range blocks {
		for _, d := range b.defs {
			for ln := d.first; ln <= d.last; ln++ {
				defLines[ln] = true
			}
		}
	}
	artLines := map[int]bool{}
	for _, r := range art {
		for ln := r[0]; ln <= r[1] && ln < len(a.lines); ln++ {
			artLines[ln] = true
		}
	}

	type candidate struct {
		label, dest string
	}
	var out []srcLink
	for i, ln := range a.lines {
		if a.headingLn[i] || defLines[i] || artLines[i] {
			continue
		}
		// Candidates covering this line: block-scoped blocks
		// first (the tighter scope wins), then section-scoped
		// ones; within a kind, document order. The first
		// definition of a label wins.
		var cands []candidate
		seen := map[string]bool{}
		for _, wantBlock := range []bool{true, false} {
			for _, b := range blocks {
				if b.blockScoped != wantBlock {
					continue
				}
				if i < b.lo || i > b.hi {
					continue
				}
				if b.figure {
					// A figure's only text is its alt text,
					// which the renderer renders as the
					// image's own hyperlink; extra links are
					// never matched inside it. The block's
					// scope is still the figure — its
					// definitions bind nothing else — so
					// they contribute no candidates.
					continue
				}
				for _, d := range b.defs {
					if seen[d.label] {
						continue
					}
					seen[d.label] = true
					cands = append(cands, candidate{d.label, d.dest})
				}
			}
		}
		if len(cands) == 0 {
			continue
		}
		// Longest label first, so overlapping labels resolve to
		// the longest match; the sort is stable, so equal-length
		// labels keep their priority order.
		sort.SliceStable(cands, func(x, y int) bool {
			return len(cands[x].label) > len(cands[y].label)
		})

		intervals := allowedIntervals(a, i, ln)
		for _, iv := range intervals {
			text := ln[iv[0]:iv[1]]
			baseOff := a.lineStart[i] + iv[0]
			pos := 0
			for pos < len(text) {
				matched := false
				for _, c := range cands {
					if !strings.HasPrefix(text[pos:], c.label) {
						continue
					}
					end := pos + len(c.label)
					if pos > 0 {
						r, _ := utf8.DecodeLastRuneInString(text[:pos])
						if isWordRune(r) {
							continue
						}
					}
					if end < len(text) {
						r, _ := utf8.DecodeRuneInString(text[end:])
						if isWordRune(r) {
							continue
						}
					}
					out = append(out, srcLink{
						text:   c.label,
						dest:   c.dest,
						start:  baseOff + pos,
						refDef: true,
					})
					pos = end
					matched = true
					break
				}
				if !matched {
					_, size := utf8.DecodeRuneInString(text[pos:])
					pos += size
				}
			}
		}
	}
	return out
}
