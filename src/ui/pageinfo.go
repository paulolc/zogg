package ui

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/dustin/go-humanize"
	"github.com/mattn/go-runewidth"
	"github.com/muesli/reflow/ansi"
)

// Page info dialog (design B27, v2.7.4): `i` opens a modal
// of label/value rows about the current page — title, source
// (the clickable URL for a web page; for a file the full
// filesystem path with ~ for home, Consistency I —
// root-relative only in shell mode, whose anonymous
// account must not learn paths outside its root),
// lines, chars, words, reading time, headings, links
// internal/external, modified/fetched time, and the
// conversion route for web pages. Clicking the source row,
// or Enter, copies it to the clipboard with a confirmation
// in the dialog. A single CLOSE button; Esc or `i` closes.
// With no document loaded (EXPLORE over an empty body)
// `i` shows root info instead: the directory (relative),
// file count, and total size.

type pageInfoRow struct {
	label string
	value string
}

type pageInfoState struct {
	rows      []pageInfoRow
	copyRow   int // body row index of the copyable source row, -1 for none
	copyValue string
	copied    bool
	// focus is the R18 focus stop: 0 the source row,
	// 1 the CLOSE button. With no copyable row only
	// CLOSE is a stop.
	focus int
}

var pageInfoButtons = []dialogButton{{label: "CLOSE"}}

// openPageInfo builds and shows the dialog for whichever
// view is current.
func (m *model) openPageInfo() {
	if m.state == stateShowDocument &&
		(m.pager.renderedPath != "" || m.pager.currentDocument.localPath != "") {
		m.infoDlg = m.pagerPageInfo()
	} else {
		m.infoDlg = m.listingPageInfo()
	}
}

// infoRoot is the root file paths are shown relative to:
// the shell confinement root in shell mode, else the
// listing root.
func (m model) infoRoot() string {
	if m.common.cfg.ShellMode {
		return m.common.cfg.shellRoot()
	}
	if m.common.cwd != "" {
		return m.common.cwd
	}
	if p := m.common.cfg.Path; p != "" && !isRemoteURL(p) {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return filepath.Dir(p)
		}
		return p
	}
	cwd, _ := os.Getwd()
	return cwd
}

// rootRelative renders path relative to root, never leaking
// the full path: a path outside the root shows its base
// name only.
func rootRelative(root, path string) string {
	if path == "" {
		return ""
	}
	r, p := root, path
	if resolved, err := filepath.EvalSymlinks(r); err == nil {
		r = resolved
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		p = resolved
	}
	rel, err := filepath.Rel(r, p)
	if err != nil || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return filepath.Base(path)
	}
	return rel
}

// frontmatterField reads one scalar field from the body's
// YAML frontmatter, unquoting it.
func frontmatterField(body, field string) string {
	if !strings.HasPrefix(body, "---\n") {
		return ""
	}
	rest := body[4:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return ""
	}
	for _, line := range strings.Split(rest[:end], "\n") {
		key, value, ok := strings.Cut(line, ":")
		if ok && strings.TrimSpace(key) == field {
			value = strings.TrimSpace(value)
			if unq, err := strconv.Unquote(value); err == nil {
				return unq
			}
			return strings.Trim(value, `"'`)
		}
	}
	return ""
}

// documentTitle is the frontmatter title, else the first
// heading, else the note/base name.
func documentTitle(doc markdown) string {
	if title := frontmatterField(doc.Body, "title"); title != "" {
		return title
	}
	inFence := false
	for _, line := range strings.Split(doc.Body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if strings.HasPrefix(line, "#") {
			text := strings.TrimSpace(strings.TrimLeft(line, "#"))
			if text != "" {
				return text
			}
		}
	}
	if doc.Note != "" && !isRemoteURL(doc.Note) {
		return doc.Note
	}
	if doc.localPath != "" && !isRemoteURL(doc.localPath) {
		return filepath.Base(doc.localPath)
	}
	return "(untitled)"
}

func countHeadings(body string) int {
	count := 0
	inFence := false
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || !strings.HasPrefix(line, "#") {
			continue
		}
		rest := strings.TrimLeft(line, "#")
		if len(line)-len(rest) <= 6 && strings.HasPrefix(rest, " ") {
			count++
		}
	}
	return count
}

// pagerPageInfo builds the dialog rows for the current
// document.
func (m model) pagerPageInfo() *pageInfoState {
	doc := m.pager.currentDocument
	web := m.pager.remoteBase != "" || isRemoteURL(doc.localPath)
	source := ""
	if web {
		source = m.pager.remoteBase
		if source == "" {
			source = doc.localPath
		}
	} else if doc.joplinID != "" {
		source = "Joplin"
		if doc.joplinNotebook != "" {
			source += "/" + doc.joplinNotebook
		}
	} else if doc.localPath != "" {
		if m.common.cfg.ShellMode {
			source = rootRelative(m.infoRoot(), doc.localPath)
		} else {
			full := doc.localPath
			if abs, err := filepath.Abs(full); err == nil {
				full = abs
			}
			source = displayPath(full)
		}
	} else {
		source = "(piped input)"
	}

	words := len(strings.Fields(doc.Body))
	reading := "under a minute"
	if mins := (words + 199) / 200; mins >= 1 {
		reading = fmt.Sprintf("%d min", mins)
	}
	lines := 0
	if doc.Body != "" {
		lines = strings.Count(strings.TrimSuffix(doc.Body, "\n"), "\n") + 1
	}

	links := m.pager.canonLinks
	if len(links) == 0 {
		links = m.pager.links
	}
	internal, external := 0, 0
	for _, l := range links {
		if l.kind == kindFold || l.kind == kindSiteSearch {
			continue
		}
		if isExternalDest(l.dest, m.pager.remoteBase) {
			external++
		} else {
			internal++
		}
	}

	rows := []pageInfoRow{
		{"Title", documentTitle(doc)},
		{"Source", source},
		{"Lines", fmt.Sprintf("%d", lines)},
		{"Chars", fmt.Sprintf("%d", utf8.RuneCountInString(doc.Body))},
		{"Words", fmt.Sprintf("%d", words)},
		{"Reading time", reading},
		{"Headings", fmt.Sprintf("%d", countHeadings(doc.Body))},
		{"Links", fmt.Sprintf("%d internal, %d external", internal, external)},
	}
	if !doc.Modtime.IsZero() {
		label := "Modified"
		if web {
			label = "Fetched"
		}
		rows = append(rows, pageInfoRow{label,
			doc.Modtime.Format("2006-01-02 15:04")})
	}
	if doc.joplinID != "" {
		if doc.joplinContext != "" {
			rows = append(rows, pageInfoRow{"Opened from", doc.joplinContext})
		}
		if doc.joplinSourceURL != "" {
			rows = append(rows, pageInfoRow{"Source URL", doc.joplinSourceURL})
		}
		if len(doc.joplinAttachments) > 0 {
			names := make([]string, 0, len(doc.joplinAttachments))
			for _, r := range doc.joplinAttachments {
				names = append(names, r.displayName()+" ("+humanSize(r.Size)+")")
			}
			rows = append(rows, pageInfoRow{"Attachments", strings.Join(names, ", ")})
		}
	}
	if web {
		route := "none (Markdown direct)"
		switch conv := strings.TrimSpace(m.common.cfg.HTMLConverter); {
		case conv == "native":
			route = "native (readability)"
		case conv != "":
			route = "external converter"
		}
		rows = append(rows, pageInfoRow{"Conversion", route})
	}
	st := &pageInfoState{rows: rows, copyRow: 1}
	if source != "(piped input)" {
		st.copyValue = source
	}
	return st
}

// isExternalDest classifies a link destination for the
// internal/external count: fragments and relative
// destinations are internal; an absolute URL is external
// unless it is on the current page's host.
func isExternalDest(dest, remoteBase string) bool {
	if strings.HasPrefix(dest, "#") {
		return false
	}
	u, err := url.Parse(dest)
	if err != nil || u.Host == "" {
		return false
	}
	if remoteBase != "" {
		if base, err := url.Parse(remoteBase); err == nil &&
			strings.EqualFold(base.Host, u.Host) {
			return false
		}
	}
	return true
}

// listingPageInfo builds the root-info rows for the file
// listing.
func (m model) listingPageInfo() *pageInfoState {
	// Root info from the directory itself (v2.12.1: the
	// old listing that used to supply the count is gone).
	var total int64
	files := 0
	if entries, err := os.ReadDir(m.infoRoot()); err == nil {
		for _, e := range entries {
			if info, err := e.Info(); err == nil && !e.IsDir() {
				files++
				total += info.Size()
			}
		}
	}
	return &pageInfoState{
		rows: []pageInfoRow{
			{"Directory", "."},
			{"Files", fmt.Sprintf("%d", files)},
			{"Total size", humanize.Bytes(uint64(total))}, //nolint:gosec
		},
		copyRow:   0,
		copyValue: ".",
	}
}

// pageInfoModal renders the dialog: label/value rows, the
// source value underlined as the clickable row, a copied
// confirmation when present, and the single CLOSE button.
func (m model) pageInfoModal() []string {
	st := m.infoDlg
	labelW := 0
	desired := runewidth.StringWidth("PAGE INFO") + 4
	for _, r := range st.rows {
		labelW = max(labelW, runewidth.StringWidth(r.label))
	}
	for _, r := range st.rows {
		desired = max(desired, labelW+2+runewidth.StringWidth(r.value))
	}
	inner := modalInnerWidth(m.common.width, min(desired, 72), "PAGE INFO")
	body := make([]modalRow, 0, len(st.rows)+1)
	for i, r := range st.rows {
		value := fitModalText(r.value, max(inner-labelW-2, 1))
		if strings.HasPrefix(r.value, "~/") ||
			filepath.IsAbs(r.value) {
			// A long path middle-truncates so the file
			// name survives, as on the FILES root line.
			value = middleTruncatePath(r.value,
				max(inner-labelW-2, 1))
		}
		row := r.label + strings.Repeat(" ",
			labelW-runewidth.StringWidth(r.label)) + "  " + value
		if i == st.copyRow && st.copyValue != "" {
			// Grammar (v2.16.5): walk bold inverse
			// over the row; remembered value
			// underlined; hover bold+underline.
			if st.focus == 0 {
				row = gramWalkOn + row + gramWalkOff
			} else {
				row = r.label + strings.Repeat(" ",
					labelW-runewidth.StringWidth(r.label)) +
					"  " + gramWrap(value, gramState{
					hover:   m.pager.dlgOptHover == "copy",
					current: true,
				})
			}
		}
		body = append(body, modalRow(row))
	}
	if st.copied {
		body = append(body, modalRow("Copied."))
	}
	walk := -1
	if st.focus == 1 || st.copyRow < 0 {
		walk = 0
	}
	return modalBoxButtonsState(inner, "PAGE INFO", body,
		pageInfoButtons, m.pager.buttonState(walk, -1))
}

// copyPageInfoSource copies the source row to the clipboard
// (OSC 52 and the native clipboard, as `c` does) and marks
// the confirmation.
func (m *model) copyPageInfoSource() {
	st := m.infoDlg
	if st == nil || st.copyValue == "" {
		return
	}
	copyText(st.copyValue)
	st.copied = true
}

// pageInfoKey handles one key press while the dialog
// shows (R18/R20): Tab/Shift+Tab and Up/Down move
// between the source row and CLOSE, Enter/Space copies
// on the source row and closes on CLOSE, `c`/Alt+C is
// the CLOSE shortcut, `i`/Esc closes to the opener.
// Ctrl+C is inert: no text field here (R21).
func (m *model) pageInfoKey(msg tea.KeyPressMsg) tea.Cmd {
	st := m.infoDlg
	if st == nil {
		return nil
	}
	stops := 2
	if st.copyRow < 0 || st.copyValue == "" {
		stops = 1
		st.focus = 1
	}
	switch msg.String() {
	case keyEsc, "i":
		m.infoDlg = nil
	case "tab", "down", "right":
		if stops == 2 {
			st.focus = 1 - st.focus
		}
	case "shift+tab", "up", "left":
		if stops == 2 {
			st.focus = 1 - st.focus
		}
	case keyEnter, "space":
		if st.focus == 1 {
			m.infoDlg = nil
		} else {
			m.copyPageInfoSource()
		}
	default:
		if plainShortcut(msg, pageInfoButtons) == 0 ||
			altShortcut(msg, pageInfoButtons, false) == 0 {
			m.infoDlg = nil
		}
	}
	return nil
}

// pageInfoClick handles a mouse click while the dialog
// shows: the CLOSE button focuses and closes, the source
// row focuses and copies.
func (m *model) pageInfoClick(x, y int) {
	box := m.pageInfoModal()
	st := m.infoDlg
	if dialogButtonAtN(box, m.common.width, m.common.height, x, y, 1) == 0 {
		st.focus = 1
		m.infoDlg = nil
		return
	}
	if st.copyRow < 0 {
		return
	}
	boxX, boxY := dialogOrigin(box, m.common.width, m.common.height)
	// Body rows start two rows into the box (border, blank).
	if y == boxY+2+st.copyRow && x > boxX && x < boxX+ansi.PrintableRuneWidth(box[0])-1 {
		st.focus = 0
		m.copyPageInfoSource()
	}
}

// imageInfo builds Image Info (R20): alt, source (URL or
// root-relative), source page, dimensions/format/size where
// known, link target. Stacked over the overlay; Esc/`i`
// returns to it.
func (m *pagerModel) imageInfo(idx int) *pageInfoState {
	if idx < 0 || idx >= len(m.canonImages) {
		return &pageInfoState{rows: []pageInfoRow{{"Image", ""}}, copyRow: -1}
	}
	img := m.canonImages[idx]
	src := img.src
	if !isRemoteURL(src) && m.remoteBase == "" {
		if rel, err := filepath.Rel(m.common.cwd, src); err == nil &&
			!strings.HasPrefix(rel, "..") {
			src = rel
		} else {
			src = filepath.Base(src)
		}
	}
	rows := []pageInfoRow{{"Alt", img.alt}, {"Source", src}}
	if m.renderedPath != "" {
		page := m.renderedPath
		if filepath.IsAbs(page) {
			page = displayPath(page)
		}
		rows = append(rows, pageInfoRow{"Page", page})
	}
	if img.decoded != nil {
		b := img.decoded.Bounds()
		rows = append(rows, pageInfoRow{"Dimensions",
			fmt.Sprintf("%d×%d", b.Dx(), b.Dy())})
	}
	if ext := strings.TrimPrefix(filepath.Ext(img.src), "."); ext != "" {
		rows = append(rows, pageInfoRow{"Format", ext})
	}
	if !isRemoteURL(img.src) {
		if info, err := os.Stat(img.src); err == nil {
			rows = append(rows, pageInfoRow{"Size",
				humanize.Bytes(uint64(info.Size()))})
		}
	}
	if img.outer != "" {
		rows = append(rows, pageInfoRow{"Link", img.outer})
	}
	return &pageInfoState{rows: rows, copyRow: 1, copyValue: src}
}
