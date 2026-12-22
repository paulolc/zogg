package ui

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
)

// Dialog contents cache (v2.16.3): Esc/CANCEL closes a
// dialog immediately — no DISCARD/KEEP EDITING prompt —
// and its contents are cached for the session, restored
// when the dialog opens again. A successful submit clears
// the cache entry. Scope: one cache each for Open, Save
// As and site-search; bookmark and annotation keyed by
// document identity, annotation also by selection, so a
// draft never lands on the wrong document or passage.
// Text inputs keep Up/Down history recall under the Open
// dialog's pattern. All session-only, nothing on disk.

type saveAsDraft struct {
	value     string
	rendered  bool
	sourceExt string
}

type bookmarkDraft struct {
	title  string
	second string
}

type annDraft struct {
	body          string
	hyperlink     string
	layer         string
	global        bool
	layerCreating bool
	layerInput    string
}

type dialogCacheState struct {
	open       string
	openCached bool
	saveAs     *saveAsDraft
	siteSearch string
	siteCached bool
	bookmark   map[string]bookmarkDraft
	annotation map[string]annDraft
	// fieldHistory is per-field submitted/cancelled
	// values, most recent first, for Up/Down recall.
	fieldHistory map[string][]string
}

func (c *commonModel) dialogCache() *dialogCacheState {
	if c.dlgCache == nil {
		c.dlgCache = &dialogCacheState{
			bookmark:     map[string]bookmarkDraft{},
			annotation:   map[string]annDraft{},
			fieldHistory: map[string][]string{},
		}
	}
	return c.dlgCache
}

const fieldHistoryCap = 20

// recordFieldHistory remembers a field value for recall:
// most recent first, deduplicated, capped, session-only.
func (c *commonModel) recordFieldHistory(field, value string) {
	value = strings.TrimSpace(value)
	if field == "" || value == "" {
		return
	}
	dc := c.dialogCache()
	hist := []string{value}
	for _, h := range dc.fieldHistory[field] {
		if h != value && len(hist) < fieldHistoryCap {
			hist = append(hist, h)
		}
	}
	dc.fieldHistory[field] = hist
}

func (c *commonModel) fieldHistory(field string) []string {
	return c.dialogCache().fieldHistory[field]
}

// fieldHistoryWalk walks a field's history: up older,
// down newer, past the newest restoring the typed text.
// Reports whether it moved.
func fieldHistoryWalk(ti *textinput.Model, fe *fieldEdit,
	history []string, histIdx *int, saved *string, up bool) bool {
	if len(history) == 0 {
		return false
	}
	if up {
		if *histIdx < 0 {
			*saved = ti.Value()
			*histIdx = 0
		} else if *histIdx < len(history)-1 {
			*histIdx++
		} else {
			return true // already at the oldest
		}
	} else {
		if *histIdx < 0 {
			return false
		}
		*histIdx--
	}
	fe.ghost = ""
	if *histIdx < 0 {
		fe.setInputValue(ti, *saved, false)
	} else {
		fe.setInputValue(ti, history[*histIdx], false)
	}
	ti.CursorEnd()
	return true
}
