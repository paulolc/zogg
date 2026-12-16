package ui

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Wikilinks (design B23, v2.6.0): [[target]], [[target|display]],
// [[target#heading]] and [[#heading]] are rewritten to standard
// Markdown links before rendering, so they walk, click, underline
// and report in the status bar exactly like authored links, with
// the resolved destination shown. ![[file]] embeds rewrite to a
// Markdown image of the resolved file. The rewrite is
// line-preserving, so the source map and source copy keep
// addressing the original [[…]] text. Wikilinks inside fenced
// code and code spans are left alone. Precedence: a wikilink is
// an explicit link — its display text is excluded from implicit
// (F0) and reference-definition (B5) matching, as any authored
// link's text is.
//
// Resolution (local documents): the target as a path relative to
// the document's directory, ".md" appended when it carries no
// extension; when that file does not exist, the document
// directory tree is searched recursively for <basename>.md —
// exact name first, then case-insensitive, shallowest match
// winning. Shell confinement applies to every candidate. A
// target that resolves nowhere stays a link to the authored
// relative path: following it reports "Cannot open …" and does
// not navigate. Remote documents resolve the target as a
// relative URL path against the document (no tree search).

var wikilinkRe = regexp.MustCompile(`(!?)\[\[([^\[\]|#]+)?(?:#([^\[\]|]+))?(?:\|([^\[\]]*))?\]\]`)

// transformWikilinks rewrites wikilinks in src. docPath is the
// document's local path ("" for piped input, resolved against
// cwd); remoteBase non-empty marks a remote document.
func (m pagerModel) transformWikilinks(src string) string {
	if !strings.Contains(src, "[[") {
		return src
	}
	lines := strings.Split(src, "\n")
	inFence := false
	var fenceChar byte
	fenceLen := 0
	for i, line := range lines {
		if fence, _, ok := parseFenceOpen(line); ok && !inFence {
			inFence, fenceChar, fenceLen = true, fence[0], len(fence)
			continue
		}
		if inFence {
			if isFenceClose(line, strings.Repeat(string(fenceChar), fenceLen)) {
				inFence = false
			}
			continue
		}
		lines[i] = m.rewriteWikilinksInLine(line)
	}
	return strings.Join(lines, "\n")
}

// rewriteWikilinksInLine rewrites wikilinks outside code spans.
func (m pagerModel) rewriteWikilinksInLine(line string) string {
	// Split on backtick runs; odd segments are code spans.
	var out strings.Builder
	rest := line
	for {
		i := strings.Index(rest, "`")
		if i < 0 {
			out.WriteString(m.rewriteWikilinkText(rest))
			break
		}
		j := i
		for j < len(rest) && rest[j] == '`' {
			j++
		}
		ticks := rest[i:j]
		end := strings.Index(rest[j:], ticks)
		if end < 0 {
			out.WriteString(m.rewriteWikilinkText(rest))
			break
		}
		out.WriteString(m.rewriteWikilinkText(rest[:i]))
		out.WriteString(rest[i : j+end+len(ticks)])
		rest = rest[j+end+len(ticks):]
	}
	return out.String()
}

func (m pagerModel) rewriteWikilinkText(s string) string {
	return wikilinkRe.ReplaceAllStringFunc(s, func(match string) string {
		sub := wikilinkRe.FindStringSubmatch(match)
		embed := sub[1] == "!"
		target := strings.TrimSpace(sub[2])
		heading := strings.TrimSpace(sub[3])
		display := strings.TrimSpace(sub[4])
		if target == "" && heading == "" {
			return match
		}
		if display == "" {
			display = target
			if heading != "" {
				if display != "" {
					display += " › " + heading
				} else {
					display = heading
				}
			}
		}
		var dest string
		if target == "" {
			dest = "#" + slugify(heading)
		} else {
			dest = m.resolveWikilinkTarget(target)
			if heading != "" {
				dest += "#" + slugify(heading)
			}
		}
		display = strings.NewReplacer("[", `\[`, "]", `\]`).Replace(display)
		dest = "<" + strings.ReplaceAll(dest, ">", "%3E") + ">"
		if embed {
			return "![" + display + "](" + dest + ")"
		}
		return "[" + display + "](" + dest + ")"
	})
}

// resolveWikilinkTarget resolves a wikilink target to the
// destination written into the rewritten link: a path relative
// to the document's directory (local) or a relative URL path
// (remote).
func (m pagerModel) resolveWikilinkTarget(target string) string {
	authored := target
	if filepath.Ext(authored) == "" && !strings.Contains(filepath.Base(authored), ".") {
		authored += ".md"
	}
	if m.remoteBase != "" {
		return authored
	}
	docDir := m.common.cwd
	if p := m.currentDocument.localPath; p != "" && !isRemoteURL(p) {
		if abs, err := filepath.Abs(filepath.Dir(p)); err == nil {
			docDir = abs
		}
	}
	if docDir == "" {
		docDir, _ = os.Getwd()
	}
	candidate := authored
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(docDir, candidate)
	}
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() &&
		m.common.cfg.servedPath(candidate) {
		return relSlash(docDir, candidate, authored)
	}
	// Tree search for <basename> under the document directory.
	base := filepath.Base(authored)
	var exact, folded []string
	seen := 0
	_ = filepath.WalkDir(docDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		seen++
		if seen > 20000 {
			return filepath.SkipAll
		}
		if d.IsDir() {
			if path != docDir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == base {
			exact = append(exact, path)
		} else if strings.EqualFold(d.Name(), base) {
			folded = append(folded, path)
		}
		return nil
	})
	for _, group := range [][]string{exact, folded} {
		var served []string
		for _, p := range group {
			if m.common.cfg.servedPath(p) {
				served = append(served, p)
			}
		}
		if len(served) == 0 {
			continue
		}
		sort.Slice(served, func(i, j int) bool {
			di := strings.Count(served[i], string(os.PathSeparator))
			dj := strings.Count(served[j], string(os.PathSeparator))
			if di != dj {
				return di < dj
			}
			return served[i] < served[j]
		})
		return relSlash(docDir, served[0], authored)
	}
	return authored
}

// relSlash is path relative to dir in slash form, or fallback
// when it cannot be made relative.
func relSlash(dir, path, fallback string) string {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return fallback
	}
	return filepath.ToSlash(rel)
}
