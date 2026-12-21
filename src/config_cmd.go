package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/charmbracelet/x/editor"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

const defaultConfig = `# style name or JSON path (default "auto")
style: "auto"
# mouse support (TUI-mode only)
mouse: true
# use pager to display markdown
pager: false
# word-wrap at width
width: 80
# show all files, including hidden and ignored.
all: false
# implicit links: link strings to files laid out by the heading tree (TUI-mode only)
implicit_links: true
# maximum number of back/forward history stops in the pager
history_size: 100
# resume the previous session (full history) when starting without a file argument
resume: true
# where the history stack lives: "disk" persists and resumes it, "memory"
# keeps it in RAM only, discarded at exit. Unset means disk normally
# and in a personalized login-shell account, memory only in the
# anonymous shared shell (concurrent ssh users share one account);
# an explicit value overrides either default
#session_persistence: disk
# external mermaid-to-text renderer for mermaid blocks: a full command line
# or a script path (a bare program keeps the legacy "convert --color never"
# arguments; empty disables)
mermaid_renderer: figurehead
# seconds before a mermaid renderer run is killed (below 1 means 15)
mermaid_renderer_timeout: 15
# HTML-to-Markdown conversion for http(s) links: "native" (the default
# when unset) converts in-process with readability extraction; a full
# command line or script path runs externally with the page URL as last
# argument and the HTML on stdin, e.g. "mdream --origin"; empty disables
# HTML loading (HTML links open in the browser)
html_converter: "native"
# seconds before an HTML converter run is killed (below 1 means 15)
html_converter_timeout: 15
# print the full path or address being shown to stdout after quitting
print_location_on_exit: true
# breadcrumb bar at the top of the pager: the heading chain of the visible
# text, nearest heading first (false disables)
breadcrumb: true
# persist folded-section state across sessions, per document
persist_folds: false
# preload images so the overlay frame opens at once (sixel terminals
# only); false loads on click/Enter — either way each image hides behind
# a clickable link; Enter/Esc/click closes the frame, z zooms
show_images: false
# sidenotes: tooltip (hidden behind the marker, pin to the margin),
# pinned (all in the margin), or endnotes
sidenotes: tooltip
# Open-dialog search templates: w: term searches Wikipedia, r: term
# Rosetta Code; add or override prefixes here (%s is the query)
# search_templates:
#   w: "https://en.wikipedia.org/w/index.php?search=%s"
# login-shell mode (zogg as an SSH login shell, browse-only): confinement
# root (empty means the home directory), a document to open on login
# (empty means EXPLORE over the root), web fetching, and the
# external renderer commands — the last two default off in shell mode
shell_root: ""
shell_start: ""
shell_web: false
shell_renderers: false
# notes sidepanel (m toggles, M opens the notes index): one Markdown
# note per document/URL, stored centrally in a mirrored tree under
# notes_dir (empty means ~/.local/share/zogg/docnotes), with a snapshot
# of the source version each note was written against
#notes_dir: ""
# bookmarks (Ctrl+B adds, B browses): one Markdown file, folders as
# headings, bookmarks as list links (empty means
# ~/.local/share/zogg/bookmarks.md)
#bookmarks_file: ""
# notes editor keybindings: msedit (Shift-selection, Ctrl+Z/Y/X/C/V,
# Ctrl+F/H find/replace, Ctrl+G go to line) or vim (normal/insert/
# visual subset: hjkl w b e 0 $ gg G, d/c/y operators, / search)
notes_editor_keys: msedit
# declare this shell account the shared anonymous one: notes are
# disabled there (they would be public). Off by default — a shell
# account without it is personalized (own home, own notes). Anonymous
# access itself also needs sshd none-auth for the account; neither
# is enabled by default
shell_anonymous: false
# EXPLORE tab (e opens it; Tab cycles EXPLORE/TOC): accordion of
# BOOKMARKS, FILES, NOTES (Joplin, when configured:
# Notebooks/Tags/Recent/Todos/Search/Conflicts/Trash) and HISTORY.
# Extra named filesystem roots for EXPLORE:
# explorer_roots:
#   dev: "~/dev"
# Joplin Data API of a dedicated profile running
# "joplin server start" (localhost by default). The token
# comes from ZOGG_JOPLIN_TOKEN or this file (mode 600) —
# never put the token itself in this config.
#joplin_api_url: "http://127.0.0.1:41185"
#joplin_token_file: "~/.config/zogg/joplin-token"
# Where new zogg notes go: auto (Joplin when configured,
# else filesystem), filesystem, or joplin. With Joplin,
# new notes are created in Joplin's Zogg/Notes notebook;
# existing filesystem notes still open locally.
notes_backend: auto
# hypothes.is references (Ctrl+r writes / Ctrl+R collects a passage
# reference into the docnote) and annotations (a annotates a
# selection; layers in EXPLORE > ANNOTATIONS). The token comes from
# this file (mode 600) — never put the token itself in this config.
#hypothesis_token_file: "~/.config/hypothesis/api-token"
#hypothesis_force_private: false
# annotation links at rest: hyperlinked or invisible; seeds the
# A toggle before its first use (enabled layers always activate
# on walk/hover either way)
annotations_style: hyperlinked
`

var configCmd = &cobra.Command{
	Use:     "config",
	Hidden:  false,
	Short:   "Edit the zogg config file",
	Long:    paragraph(fmt.Sprintf("\n%s the zogg config file. We’ll use EDITOR to determine which editor to use. If the config file doesn't exist, it will be created.", keyword("Edit"))),
	Example: paragraph("zogg config\nzogg config --config path/to/config.yml"),
	Args:    cobra.NoArgs,
	RunE: func(*cobra.Command, []string) error {
		if err := ensureConfigFile(); err != nil {
			return err
		}

		c, err := editor.Cmd("Zogg", configFile)
		if err != nil {
			return fmt.Errorf("unable to set config file: %w", err)
		}
		c.Stdin = os.Stdin
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return fmt.Errorf("unable to run command: %w", err)
		}

		fmt.Println("Wrote config file to:", configFile)
		return nil
	},
}

func ensureConfigFile() error {
	if configFile == "" {
		configFile = viper.GetViper().ConfigFileUsed()
		if err := os.MkdirAll(filepath.Dir(configFile), 0o755); err != nil { //nolint:gosec
			return fmt.Errorf("could not write configuration file: %w", err)
		}
	}

	if ext := path.Ext(configFile); ext != ".yaml" && ext != ".yml" {
		return fmt.Errorf("'%s' is not a supported configuration type: use '%s' or '%s'", ext, ".yaml", ".yml")
	}

	if _, err := os.Stat(configFile); errors.Is(err, fs.ErrNotExist) {
		// File doesn't exist yet, create all necessary directories and
		// write the default config file
		if err := os.MkdirAll(filepath.Dir(configFile), 0o700); err != nil {
			return fmt.Errorf("unable create directory: %w", err)
		}

		f, err := os.Create(configFile)
		if err != nil {
			return fmt.Errorf("unable to create config file: %w", err)
		}
		defer func() { _ = f.Close() }()

		if _, err := f.WriteString(defaultConfig); err != nil {
			return fmt.Errorf("unable to write config file: %w", err)
		}
	} else if err != nil { // some other error occurred
		return fmt.Errorf("unable to stat config file: %w", err)
	}
	return nil
}
