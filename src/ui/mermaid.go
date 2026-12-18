package ui

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/log"
)

// Mermaid diagrams (design B14): a fenced block tagged "mermaid"
// is handed to an external mermaid-to-text renderer — figurehead —
// and its ASCII/Unicode output replaces the block, wrapped in a
// plain fence so glamour shows it as preformatted text. The
// substitution happens here, at the zogg layer, before glamour
// renders; the fork is untouched. A renderer that is missing or
// fails leaves the source block as-is.

// substituteMermaidDiagrams replaces every mermaid block in the
// document with its rendered diagram. It is a no-op when no
// renderer is configured or the document mentions no mermaid
// block. The line ranges of the substituted diagrams, in the
// returned document, are recorded in m.mermaidArt. The second
// result maps every line of the returned document to the
// original source line range it came from (design B10): an art
// line maps to the whole mermaid fence, every other line to
// itself.
func (m *pagerModel) substituteMermaidDiagrams(markdown string) (string, []srcRange) {
	m.mermaidArt = nil
	identity := func() []srcRange {
		lines := strings.Split(markdown, "\n")
		ranges := make([]srcRange, len(lines))
		for i := range ranges {
			ranges[i] = srcRange{i, i}
		}
		return ranges
	}
	if strings.TrimSpace(m.common.cfg.MermaidRenderer) == "" {
		return markdown, identity()
	}
	if !strings.Contains(strings.ToLower(markdown), "mermaid") {
		return markdown, identity()
	}
	lines := strings.Split(markdown, "\n")
	var out []string
	var ranges []srcRange
	outLines := 0 // lines emitted so far (an art string spans several)
	appendLine := func(s string, r srcRange) {
		out = append(out, s)
		n := strings.Count(s, "\n") + 1
		for k := 0; k < n; k++ {
			ranges = append(ranges, r)
		}
		outLines += n
	}
	for i := 0; i < len(lines); {
		fence, info, ok := parseFenceOpen(lines[i])
		if !ok {
			appendLine(lines[i], srcRange{i, i})
			i++
			continue
		}
		// Find the closing fence (a line of at least as many
		// backticks and nothing else).
		j := i + 1
		for j < len(lines) && !isFenceClose(lines[j], fence) {
			j++
		}
		if j >= len(lines) {
			// Unterminated block: copy the rest verbatim.
			for k, ln := range lines[i:] {
				appendLine(ln, srcRange{i + k, i + k})
			}
			break
		}
		if firstWord(info) == "mermaid" {
			src := strings.Join(lines[i+1:j], "\n")
			if art, ok := m.renderMermaidDiagram(src); ok {
				start := outLines
				f := fenceFor(art)
				appendLine(f, srcRange{i, j})
				appendLine(art, srcRange{i, j})
				appendLine(f, srcRange{i, j})
				m.mermaidArt = append(m.mermaidArt, [2]int{start, outLines - 1})
				i = j + 1
				continue
			}
		}
		for k, ln := range lines[i : j+1] {
			appendLine(ln, srcRange{i + k, i + k})
		}
		i = j + 1
	}
	return strings.Join(out, "\n"), ranges
}

// parseFenceOpen reports whether a line opens a fenced code block,
// returning the fence (its backticks) and the info string.
func parseFenceOpen(line string) (fence, info string, ok bool) {
	t := strings.TrimSpace(line)
	n := 0
	for n < len(t) && t[n] == '`' {
		n++
	}
	if n < 3 {
		return "", "", false
	}
	return t[:n], strings.TrimSpace(t[n:]), true
}

func isFenceClose(line, fence string) bool {
	t := strings.TrimSpace(line)
	if len(t) < len(fence) {
		return false
	}
	for i := 0; i < len(t); i++ {
		if t[i] != '`' {
			return false
		}
	}
	return true
}

func firstWord(s string) string {
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		s = s[:i]
	}
	return strings.ToLower(s)
}

// fenceFor picks a fence that the diagram art cannot close early.
func fenceFor(art string) string {
	for _, line := range strings.Split(art, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			return "````"
		}
	}
	return "```"
}

// mermaidArgv resolves the configured renderer value to the
// argv to run (v1.10.0): a bare program — one word — keeps the
// legacy invocation, zogg appending figurehead's
// `convert --color never`, so existing bare-path configs keep
// working; a command line with arguments runs verbatim, so
// `figurehead convert --color never` in the config does exactly
// what it says, and any other renderer can carry its own flags.
func mermaidArgv(renderer string) ([]string, error) {
	argv, err := splitCommandLine(renderer)
	if err != nil {
		return nil, err
	}
	if len(argv) == 1 {
		argv = append(argv, "convert", "--color", "never")
	}
	return argv, nil
}

// renderMermaidDiagram runs the configured renderer on one
// diagram's source, with a content-hash cache keyed by the
// full command string and the source. The second result is
// false when the diagram should be shown as source instead.
// The run is bounded by mermaid_renderer_timeout and by the
// render's context, which Esc cancels (v1.10.0).
func (m *pagerModel) renderMermaidDiagram(src string) (string, bool) {
	renderer := m.common.cfg.MermaidRenderer
	argv, err := mermaidArgv(renderer)
	if err != nil || len(argv) == 0 {
		log.Debug("mermaid renderer command line invalid; keeping source", "err", err)
		return "", false
	}
	keyMaterial := renderer + "\x00" + src
	sum := sha256.Sum256([]byte(keyMaterial))
	cacheFile := ""
	if dir := m.mermaidCacheDir(); dir != "" {
		cacheFile = filepath.Join(dir, hex.EncodeToString(sum[:])+".txt")
		if data, err := os.ReadFile(cacheFile); err == nil && len(data) > 0 {
			return strings.TrimRight(string(data), "\n"), true
		}
	}

	parent := m.renderCtx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, rendererTimeout(m.common.cfg.MermaidRendererTimeout))
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // the renderer is the user's own configured command
	cmd.WaitDelay = time.Second                           // grandchildren holding stdout must not outwait the timeout
	cmd.Stdin = strings.NewReader(src)
	out, err := cmd.Output()
	if err != nil {
		log.Debug("mermaid renderer failed; keeping source", "err", err)
		return "", false
	}
	art := strings.TrimRight(string(out), "\n")
	if strings.TrimSpace(art) == "" {
		return "", false
	}
	if cacheFile != "" {
		if err := os.MkdirAll(filepath.Dir(cacheFile), 0o755); err == nil { //nolint:gosec
			_ = os.WriteFile(cacheFile, []byte(art), 0o644) //nolint:gosec
		}
	}
	return art, true
}

func (m *pagerModel) mermaidCacheDir() string {
	if m.common.cfg.NoCache {
		return ""
	}
	if m.common.cfg.MermaidCacheDir != "" {
		return m.common.cfg.MermaidCacheDir
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "zogg", "zogg-mermaid")
}
