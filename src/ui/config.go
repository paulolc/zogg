package ui

// Config contains TUI-specific configuration.
type Config struct {
	ShowAllFiles     bool
	ShowLineNumbers  bool
	Gopath           string `env:"GOPATH"`
	HomeDir          string `env:"HOME"`
	GlamourMaxWidth  uint
	MaxIndent        uint
	GlamourStyle     string `env:"GLAMOUR_STYLE"`
	EnableMouse      bool
	PreserveNewLines bool

	// Working directory or file path
	Path string

	// Version is the program version, set by main for
	// the About dialog (v2.16.5).
	Version string

	// ImplicitLinks enables zogg's implicit links (design F0).
	ImplicitLinks bool

	// HistorySize caps the pager's back/forward history stops
	// (design B6); values below 1 select the default of 100.
	HistorySize int

	// Resume reopens the previous session on a start with no file
	// argument (design B11); false opens the file browser instead.
	Resume bool

	// StateFile is where the session state is persisted (design
	// B11); empty disables persistence. Set by main, not by the
	// user.
	StateFile string

	// SessionPersistence selects where the history stack lives
	// (design B21): "disk" persists it in StateFile and resumes
	// it (B11); "memory" keeps it in RAM only — no state file
	// read or written, no resume, discarded at exit. Empty (or
	// any other value) selects the default: disk normally,
	// memory in shell mode, where concurrent ssh users share
	// one account and would otherwise clobber each other's
	// history. An explicit "disk" overrides the shell default.
	SessionPersistence string

	// MermaidRenderer is the external mermaid-to-text command
	// (design B14): a full command line or a script path
	// (v1.10.0). A bare program (one word) keeps the legacy
	// invocation — zogg appends figurehead's
	// `convert --color never`; a command line with arguments is
	// run verbatim. Empty disables diagram rendering.
	MermaidRenderer string

	// MermaidRendererTimeout bounds one renderer run, in
	// seconds (v1.10.0); values below 1 select the default of
	// 15.
	MermaidRendererTimeout int

	// MermaidCacheDir caches rendered diagrams by content hash
	// (design B14); empty selects the user's cache directory. Set
	// by main.
	MermaidCacheDir string

	// HTMLConverter selects HTML-to-Markdown conversion
	// (design B3, B24): "native" converts in-process with
	// readability extraction (the default when the config
	// value is unset); any other non-empty value is an
	// external command line or script path (v1.10.0),
	// invoked with the page's final URL appended as the
	// last argument and the HTML on stdin — so
	// `mdream --origin` works unwrapped. Empty disables HTML
	// loading (HTML links return to the OS opener); Markdown
	// targets still load.
	HTMLConverter string

	// HTMLConverterTimeout bounds one converter run, in seconds
	// (v1.10.0); values below 1 select the default of 15.
	HTMLConverterTimeout int

	// PrintLocationOnExit prints the full path or address of
	// what the TUI was showing to stdout after it quits (design
	// B20), ready to copy and paste. Default true (wired by
	// main); the non-TTY print path never prints it.
	PrintLocationOnExit bool

	// WebCache selects the remote-document cache (design B3):
	// "disk" (the default) keeps loaded pages on disk in a
	// wget-style layout; "memory" keeps them in memory only.
	WebCache string

	// WebCacheDir is the root of the on-disk web cache (design
	// B3); empty selects the user's cache directory. Set by
	// main.
	WebCacheDir string

	// NoCache (--no-cache, v2.9.10) disables every cache:
	// web pages, search-form sidecars, mermaid diagrams
	// and images are neither read nor written.
	NoCache bool

	// UserAgent identifies zogg, with its version, to web
	// servers (design B3). Set by main.
	UserAgent string

	// PanStep is the number of columns one horizontal pan moves
	// the text area (design B9); values below 1 select the
	// default of 8.
	PanStep int

	// PanIndicatorRight marks a line that continues past the
	// right edge of the text area (design B9); the default is
	// " >", and an explicitly empty value disables it.
	PanIndicatorRight string

	// PanIndicatorLeft marks a line whose content is cut at the
	// left edge because the view is panned past the line's own
	// leading blank cells (design B9); the default is "< ", and
	// an explicitly empty value disables it.
	PanIndicatorLeft string

	// PersistFolds persists folded-section state across
	// sessions (design B2), per document, in the state
	// file. Default false: fold state is session/history
	// only.
	PersistFolds bool

	// Breadcrumb shows the breadcrumb bar at the top of the
	// pager (design B12): the heading chain governing the
	// first visible line, nearest heading first. Default true
	// (wired by main); `breadcrumb: false` disables it.
	Breadcrumb bool

	// TocMinMargin is the left-margin width in columns at or
	// above which the table-of-contents panel opens by default
	// in the margin (design B1); values below 1 select the
	// default of 50.
	TocMinMargin int

	// ShellMode is login-shell mode (design B17): browse-only
	// over a confined root; exiting confirms with the
	// EXIT/STAY dialog (v2.4.5). Set by
	// main from --shell or a login-shell argv0.
	ShellMode bool

	// ShellRoot confines shell mode (design B17); empty
	// selects the user's home directory.
	ShellRoot string

	// ShellWeb allows web fetching in shell mode (design
	// B17); default off.
	ShellWeb bool

	// ShellStart names the document a shell session opens on
	// (design B17), relative to the root or absolute; empty
	// starts at the file browser over the root.
	ShellStart string

	// ShellRenderers allows the external mermaid/HTML
	// renderer commands in shell mode (design B17); default
	// off, since a configured command is command execution.
	ShellRenderers bool

	// ShowImages preloads images at render (design B28,
	// v2.8.3) so the overlay frame opens at once; false
	// (the default) loads on click/Enter. Either way the
	// image hides behind a clickable placeholder link.
	ShowImages bool

	// SixelSupported is the terminal capability probe
	// result (design B28), set by main; without it images
	// render as alt text.
	SixelSupported bool

	// SixelCellW/H is the terminal cell size in pixels
	// (CSI 16t probe, v2.8.2); zero selects the assumed
	// 10x20. Sizing images to the real cell keeps them
	// inside their reserved rows.
	SixelCellW int
	SixelCellH int

	// Sidenotes selects sidenote behaviour (design B8):
	// "tooltip" (default), "pinned", or "endnotes".
	Sidenotes string

	// NotesDir is the root of the centralized docnotes
	// store (designs B38/B41); empty selects zogg/docnotes
	// under the user's data directory
	// (~/.local/share/zogg/docnotes).
	NotesDir string

	// NotesEditorKeys selects the notes editor binding
	// set (design B40): "msedit" (default) or "vim".
	NotesEditorKeys string

	// ShellAnonymous declares this shell account the
	// shared anonymous one (design B38): notes are
	// disabled, since they would be public and homeless.
	// Default false — a shell account without it is
	// personalized (own unix user and home, own notes,
	// notes enabled), the future ssh accounts model.
	// Anonymous access itself is sshd's none-auth plus
	// this flag in the shared account's config; neither
	// is on by default.
	ShellAnonymous bool

	// NotesBackend selects where new zogg notes are stored
	// (design B34): "auto" (default) uses Joplin when it is
	// configured, else the filesystem store; "filesystem"
	// always uses the filesystem store; "joplin" requires
	// Joplin and falls back to the local outbox when the
	// API is unreachable. Existing filesystem notes remain
	// readable in every mode.
	NotesBackend string

	// JoplinAPIURL is the Joplin Data API base URL
	// (design B34), normally http://127.0.0.1:41185 for the
	// dedicated zogg profile service. Empty disables the
	// Joplin provider unless a token file is configured, in
	// which case the localhost default is used.
	JoplinAPIURL string

	// JoplinToken is the Data API token, normally loaded by
	// main from JoplinTokenFile or ZOGG_JOPLIN_TOKEN. It is
	// never written to the session state or shown in the UI.
	JoplinToken string

	// JoplinTokenFile names a file containing only the
	// Data API token. Main reads it; ui keeps the path for
	// diagnostics and tests.
	JoplinTokenFile string

	// JoplinStateDir holds the zogg-note ID cache and the
	// offline outbox. Empty selects zogg/joplin under the
	// user's data directory. Set by main beside the state
	// file when possible.
	JoplinStateDir string

	// HypothesisTokenFile names a file containing only the
	// hypothes.is API token (designs B46/B29). Main reads
	// it; the token itself never enters the config file.
	HypothesisTokenFile string

	// HypothesisToken is the hypothes.is API token, loaded
	// by main from HypothesisTokenFile. Never shown/logged.
	HypothesisToken string

	// HypothesisAPIURL overrides the hypothes.is API base
	// (tests); empty selects https://hypothes.is/api.
	HypothesisAPIURL string

	// HypothesisStateDir holds the offline reserve and
	// PATCH queue; empty selects zogg/hypothesis under the
	// user's data directory.
	HypothesisStateDir string

	// HypothesisForcePrivate makes every reference private
	// (design B46); default visibility follows the document.
	HypothesisForcePrivate bool

	// AnnotationsStyle seeds the global annotation-link
	// visibility toggle (`A`, v2.15.1) before its first
	// use: "hyperlinked" (default) or "invisible".
	// Either way enabled layers activate on walk/hover.
	AnnotationsStyle string

	// BookmarksFile is the bookmarks Markdown file (design
	// B37); empty selects zogg/bookmarks.md under the user
	// data directory (~/.local/share/zogg/bookmarks.md).
	BookmarksFile string

	// ExplorerRoots are additional named filesystem roots
	// for EXPLORE (design B33), name -> path. The current
	// document directory (or shell root) is always first.
	ExplorerRoots map[string]string

	// SearchTemplates are Open-dialog search templates
	// (design B32): prefix -> URL with %s for the query,
	// over the w:/r: defaults.
	SearchTemplates map[string]string

	// For debugging the UI
	GlamourEnabled bool `env:"ZOGG_ENABLE_GLAMOUR" envDefault:"true"`
}
