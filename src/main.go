// Package main provides the entry point for the zogg CLI application.
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"mvdan.cc/sh/v3/shell"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/styles"
	"github.com/caarlos0/env/v11"
	"github.com/charmbracelet/log"
	gap "github.com/muesli/go-app-paths"
	"github.com/paulolc/zogg/src/ui"
	"github.com/paulolc/zogg/src/utils"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"golang.org/x/term"
)

var (
	// Version as provided by goreleaser; the source default identifies a
	// build from source (semantic versioning — release
	// tooling may override this via ldflags).
	Version = "2.17.2"
	// CommitSHA as provided by goreleaser.
	CommitSHA = ""

	readmeNames      = []string{"README.md", "README", "Readme.md", "Readme", "readme.md", "readme"}
	configFile       string
	pager            bool
	tui              bool
	style            string
	width            uint
	configuredWidth  uint // width as configured, before terminal-size resolution (TUI column)
	maxIndent        uint // cap for the TUI column's centring indent
	implicitLinks    bool
	historySize      int
	resume           bool
	sessionPersist   string
	mermaidRenderer  string
	mermaidTimeout   int
	htmlConverter    string
	htmlConvTimeout  int
	printLocOnExit   bool
	webCache         string
	noCache          bool
	panStep          int
	panIndicatorR    string
	panIndicatorL    string
	tocMinMargin     int
	breadcrumb       bool
	persistFolds     bool
	showImages       bool
	sidenotesMode    string
	searchTemplates  map[string]string
	shellMode        bool
	shellDeepLink    string // validated -c target (v2.9.3)
	processExitCode  int    // RESTART's code, from the TUI (v2.9.3)
	shellRootFlag    string
	shellRoot        string
	shellWeb         bool
	shellStart       string
	shellRenderers   bool
	shellAnonymous   bool
	notesDir         string
	bookmarksFile    string
	notesEditorKeys  string
	notesBackend     string
	joplinAPIURL     string
	joplinTokenFile  string
	hypTokenFile     string
	hypForcePrivate  bool
	annotationsStyle string
	explorerRoots    map[string]string
	showAllFiles     bool
	showLineNumbers  bool
	preserveNewLines bool
	mouse            bool
	prerender        bool
	prerenderOut     string
	prerenderFont    string
	prerenderFontJB  string
	prerenderTint    string

	rootCmd = &cobra.Command{
		Use:   "zogg [SOURCE|DIR]",
		Short: "Read Markdown in the terminal, following links",
		Long: paragraph(
			fmt.Sprintf("\nRead Markdown in the terminal, %s!", keyword("following links")),
		),
		SilenceErrors:    false,
		SilenceUsage:     true,
		TraverseChildren: true,
		Args:             cobra.MaximumNArgs(1),
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return nil, cobra.ShellCompDirectiveDefault
		},
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			return validateOptions(cmd)
		},
		RunE: execute,
	}
)

// source provides a readable markdown source.
type source struct {
	reader io.ReadCloser
	URL    string
}

// sourceFromArg parses an argument and creates a readable source for it.
func sourceFromArg(arg string) (*source, error) {
	// from stdin
	if arg == "-" {
		return &source{reader: os.Stdin}, nil
	}

	// a GitHub or GitLab URL (even without the protocol):
	src, err := readmeURL(arg)
	if src != nil && err == nil {
		// if there's an error, try next methods...
		return src, nil
	}

	// HTTP(S) URLs:
	if u, err := url.ParseRequestURI(arg); err == nil && strings.Contains(arg, "://") { //nolint:nestif
		if u.Scheme != "" {
			if u.Scheme != "http" && u.Scheme != "https" {
				return nil, fmt.Errorf("%s is not a supported protocol", u.Scheme)
			}
			// consumer of the source is responsible for closing the ReadCloser.
			resp, err := http.Get(u.String()) //nolint: noctx,bodyclose
			if err != nil {
				return nil, fmt.Errorf("unable to get url: %w", err)
			}
			if resp.StatusCode != http.StatusOK {
				return nil, fmt.Errorf("HTTP status %d", resp.StatusCode)
			}
			return &source{resp.Body, u.String()}, nil
		}
	}

	// a directory:
	if len(arg) == 0 {
		// use the current working dir if no argument was supplied
		arg = "."
	}
	st, err := os.Stat(arg)
	if err == nil && st.IsDir() { //nolint:nestif
		var src *source
		_ = filepath.Walk(arg, func(path string, _ os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			for _, v := range readmeNames {
				if strings.EqualFold(filepath.Base(path), v) {
					r, err := os.Open(path)
					if err != nil {
						continue
					}

					u, _ := filepath.Abs(path)
					src = &source{r, u}

					// abort filepath.Walk
					return errors.New("source found")
				}
			}
			return nil
		})

		if src != nil {
			return src, nil
		}

		return nil, errors.New("missing markdown source")
	}

	r, err := os.Open(arg)
	if err != nil {
		return nil, fmt.Errorf("unable to open file: %w", err)
	}
	u, err := filepath.Abs(arg)
	if err != nil {
		return nil, fmt.Errorf("unable to get absolute path: %w", err)
	}
	return &source{r, u}, nil
}

// validateStyle checks if the style is a default style, if not, checks that
// the custom style exists.
func validateStyle(style string) error {
	if style != "auto" && styles.DefaultStyles[style] == nil {
		style = utils.ExpandPath(style)
		if _, err := os.Stat(style); errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("specified style does not exist: %s", style)
		} else if err != nil {
			return fmt.Errorf("unable to stat file: %w", err)
		}
	}
	return nil
}

func validateOptions(cmd *cobra.Command) error {
	// grab config values from Viper
	width = viper.GetUint("width")
	configuredWidth = width
	maxIndent = viper.GetUint("max-indent")
	implicitLinks = viper.GetBool("implicit_links")
	historySize = viper.GetInt("history_size")
	resume = viper.GetBool("resume")
	sessionPersist = viper.GetString("session_persistence")
	mermaidRenderer = viper.GetString("mermaid_renderer")
	mermaidTimeout = viper.GetInt("mermaid_renderer_timeout")
	htmlConverter = viper.GetString("html_converter")
	if !viper.IsSet("html_converter") {
		// Unset selects the native converter (design B24,
		// v2.7.0); an explicit "" disables HTML loading.
		htmlConverter = "native"
	}
	htmlConvTimeout = viper.GetInt("html_converter_timeout")
	printLocOnExit = viper.GetBool("print_location_on_exit")
	webCache = viper.GetString("web_cache")
	panStep = viper.GetInt("pan_step")
	panIndicatorR = viper.GetString("pan_indicator_right")
	panIndicatorL = viper.GetString("pan_indicator_left")
	tocMinMargin = viper.GetInt("toc_min_margin")
	breadcrumb = viper.GetBool("breadcrumb")
	persistFolds = viper.GetBool("persist_folds")
	showImages = viper.GetBool("show_images")
	sidenotesMode = viper.GetString("sidenotes")
	searchTemplates = viper.GetStringMapString("search_templates")
	shellRoot = viper.GetString("shell_root")
	if shellRootFlag != "" {
		shellRoot = shellRootFlag
	}
	shellWeb = viper.GetBool("shell_web")
	shellStart = viper.GetString("shell_start")
	shellRenderers = viper.GetBool("shell_renderers")
	shellAnonymous = viper.GetBool("shell_anonymous")
	notesDir = viper.GetString("notes_dir")
	bookmarksFile = viper.GetString("bookmarks_file")
	notesEditorKeys = viper.GetString("notes_editor_keys")
	notesBackend = viper.GetString("notes_backend")
	joplinAPIURL = viper.GetString("joplin_api_url")
	joplinTokenFile = viper.GetString("joplin_token_file")
	hypTokenFile = viper.GetString("hypothesis_token_file")
	hypForcePrivate = viper.GetBool("hypothesis_force_private")
	annotationsStyle = viper.GetString("annotations_style")
	explorerRoots = viper.GetStringMapString("explorer_roots")
	mouse = viper.GetBool("mouse")
	pager = viper.GetBool("pager")
	tui = viper.GetBool("tui")
	showAllFiles = viper.GetBool("all")
	preserveNewLines = viper.GetBool("preserveNewLines")
	showLineNumbers = viper.GetBool("showLineNumbers")

	if pager && tui {
		return errors.New("cannot use both pager and tui")
	}
	if prerender && (pager || tui) {
		return errors.New("cannot use prerender with pager or tui")
	}

	// validate the glamour style
	style = viper.GetString("style")
	if err := validateStyle(style); err != nil {
		return err
	}

	isTerminal := term.IsTerminal(int(os.Stdout.Fd()))
	// We want to use a special no-TTY style, when stdout is not a terminal
	// and there was no specific style passed by arg. The
	// prerender (design B49) is exempt: it renders with the
	// configured style and width exactly, whatever terminal
	// the build runs in, so its output is deterministic.
	if !prerender && !isTerminal && !cmd.Flags().Changed("style") {
		style = "notty"
	}

	// Detect terminal width
	if !prerender && !cmd.Flags().Changed("width") { //nolint:nestif
		if isTerminal && width == 0 {
			w, _, err := term.GetSize(int(os.Stdout.Fd()))
			if err == nil {
				width = uint(w) //nolint:gosec
			}

			if width > 120 {
				width = 120
			}
		}
		if width == 0 {
			width = 80
		}
	}
	return nil
}

func stdinIsPipe() (bool, error) {
	stat, err := os.Stdin.Stat()
	if err != nil {
		return false, fmt.Errorf("unable to open file: %w", err)
	}
	if stat.Mode()&os.ModeCharDevice == 0 || stat.Size() > 0 {
		return true, nil
	}
	return false, nil
}

// runPrerender is the headless HTML prerender (design B49):
// the entry document and its recursively linked internal
// Markdown documents become static, JavaScript-free HTML
// pages under the output directory, mirroring the source
// tree. It renders with the configured style and width —
// the same stylesheet and column the guest terminal uses —
// and prints each written path.
func runPrerender(entry string) error {
	cfg := ui.Config{
		GlamourStyle:           style,
		ImplicitLinks:          implicitLinks,
		PreserveNewLines:       preserveNewLines,
		MermaidRenderer:        mermaidRenderer,
		MermaidRendererTimeout: mermaidTimeout,
		Version:                Version,
	}
	if configuredWidth > 0 {
		cfg.GlamourMaxWidth = configuredWidth
	} else {
		cfg.GlamourMaxWidth = 80
	}
	if cacheBase, err := os.UserCacheDir(); err == nil {
		cfg.MermaidCacheDir = filepath.Join(cacheBase, "zogg", "zogg-mermaid")
	}
	written, err := ui.Prerender(cfg, entry, ui.PrerenderOptions{
		OutputDir:        prerenderOut,
		FontURL:          prerenderFont,
		FontURLJetBrains: prerenderFontJB,
		Tint:             prerenderTint,
	})
	for _, path := range written {
		fmt.Println(path)
	}
	return err
}

func execute(cmd *cobra.Command, args []string) error {
	if prerender {
		if shellMode {
			return errors.New("cannot prerender in shell mode")
		}
		if len(args) != 1 {
			return errors.New("prerender takes exactly one Markdown document (or a directory holding index.md/README.md)")
		}
		return runPrerender(args[0])
	}
	// Login-shell mode (design B17): sshd execs zogg with a
	// PTY and no arguments; the session is the browser over
	// the confined root, whatever was passed.
	if shellMode {
		// A validated deep link (v2.9.3) opens instead of
		// the shell start/root; empty is the plain login.
		return runTUI(shellDeepLink, "")
	}
	// if stdin is a pipe then use stdin for input. note that you can also
	// explicitly use a - to read from stdin.
	if yes, err := stdinIsPipe(); err != nil {
		return err
	} else if yes {
		src := &source{reader: os.Stdin}
		defer src.reader.Close() //nolint:errcheck
		return executeCLI(cmd, src, os.Stdout)
	}

	switch len(args) {
	// TUI running on cwd
	case 0:
		return runTUI("", "")

	// TUI with possible dir argument
	case 1:
		// zogg: an http(s) URL argument opens the pager on that
		// URL (design B3, v1.9.0), loaded exactly as a clicked
		// external link is. A URL is never printed: when the
		// invocation would print (a pager requested, or either
		// stream is not a terminal) the command fails without
		// fetching anything — the print path's exclusion of URL
		// input stands.
		if isHTTPURL(args[0]) {
			if !pager && (tui ||
				(term.IsTerminal(int(os.Stdout.Fd())) && term.IsTerminal(int(os.Stdin.Fd())))) {
				return runTUI(args[0], "")
			}
			return fmt.Errorf("cannot print a URL argument: %s (open it in the pager instead)", args[0])
		}
		// A local file with a fragment (v2.13.4):
		// zogg book.html#id13 opens the file and jumps
		// to the anchor, as a URL argument does. Only
		// when the bare path is not itself a file, so
		// filenames containing # still open.
		if _, err := os.Stat(args[0]); err != nil {
			if i := strings.LastIndex(args[0], "#"); i > 0 {
				if info, err := os.Stat(args[0][:i]); err == nil &&
					!info.IsDir() && !pager &&
					term.IsTerminal(int(os.Stdout.Fd())) &&
					term.IsTerminal(int(os.Stdin.Fd())) {
					p, err := filepath.Abs(args[0][:i])
					if err == nil {
						return runTUI(p+args[0][i:], "")
					}
				}
			}
		}
		// Validate that the argument is a directory. If it's not treat it as
		// an argument to the non-TUI version of Glow (via fallthrough).
		info, err := os.Stat(args[0])
		if err == nil && info.IsDir() {
			p, err := filepath.Abs(args[0])
			if err == nil {
				return runTUI(p, "")
			}
		}
		// zogg: launching on a single file opens the TUI by default.
		// Printing remains the behaviour when either stream is not a
		// terminal (pipes, redirection, scripts) or a pager was
		// requested. Both streams are gated: a terminal on stdout with
		// stdin redirected (e.g. /dev/null) must not open a TUI that
		// can never receive a keypress.
		if args[0] != "-" && !pager &&
			term.IsTerminal(int(os.Stdout.Fd())) && term.IsTerminal(int(os.Stdin.Fd())) {
			tui = true
		}
		fallthrough

	// CLI
	default:
		for _, arg := range args {
			if err := executeArg(cmd, arg, os.Stdout); err != nil {
				return err
			}
		}
	}

	return nil
}

func executeArg(cmd *cobra.Command, arg string, w io.Writer) error {
	// create an io.Reader from the markdown source in cli-args
	src, err := sourceFromArg(arg)
	if err != nil {
		return err
	}
	defer src.reader.Close() //nolint:errcheck
	return executeCLI(cmd, src, w)
}

func executeCLI(cmd *cobra.Command, src *source, w io.Writer) error {
	b, err := io.ReadAll(src.reader)
	if err != nil {
		return fmt.Errorf("unable to read from reader: %w", err)
	}

	// The TUI receives the input as piped, frontmatter and all,
	// so view source shows it whole (design B19); the render
	// strips frontmatter itself. The print path below renders
	// the stripped form, as before.
	raw := string(b)
	if utils.IsHTMLFile(src.URL) {
		// A local HTML file prints through the same
		// conversion route as the pager (v2.9.3).
		converted, err := ui.LoadLocalDocumentBody(ui.Config{
			HTMLConverter:        htmlConverter,
			HTMLConverterTimeout: htmlConvTimeout,
		}, src.URL)
		if err != nil {
			return err
		}
		raw = converted
		b = []byte(converted)
	}
	b = utils.RemoveFrontmatter(b)

	// render
	var baseURL string
	u, err := url.ParseRequestURI(src.URL)
	if err == nil {
		u.Path = filepath.Dir(u.Path)
		baseURL = u.String() + "/"
	}

	isCode := !utils.IsMarkdownFile(src.URL) && !utils.IsHTMLFile(src.URL)

	// initialize glamour
	r, err := glamour.NewTermRenderer(
		utils.GlamourStyle(style, isCode),
		glamour.WithWordWrap(int(width)), //nolint:gosec
		glamour.WithBaseURL(baseURL),
		glamour.WithPreservedNewLines(),
	)
	if err != nil {
		return fmt.Errorf("unable to create renderer: %w", err)
	}

	content := string(b)
	ext := filepath.Ext(src.URL)
	if isCode {
		content = utils.WrapCodeBlock(string(b), ext)
	}

	out, err := r.Render(content)
	if err != nil {
		return fmt.Errorf("unable to render markdown: %w", err)
	}

	out = utils.ApplyTextSizing(out)

	// display
	switch {
	case pager || cmd.Flags().Changed("pager"):
		pagerCmd := os.Getenv("PAGER")
		if pagerCmd == "" {
			pagerCmd = "less -r"
		}

		fields, err := shell.Fields(pagerCmd, os.Getenv)
		if err != nil || len(fields) == 0 {
			return fmt.Errorf("unable to parse PAGER command: %s", pagerCmd)
		}
		c := exec.Command(fields[0], fields[1:]...) //nolint:gosec
		c.Stdin = strings.NewReader(out)
		c.Stdout = os.Stdout
		if err := c.Run(); err != nil {
			return fmt.Errorf("unable to run command: %w", err)
		}
		return nil
	case tui || cmd.Flags().Changed("tui"):
		path := ""
		if !isURL(src.URL) {
			path = src.URL
		}
		return runTUI(path, raw)
	default:
		if _, err = fmt.Fprint(w, out); err != nil {
			return fmt.Errorf("unable to write to writer: %w", err)
		}
		return nil
	}
}

func runTUI(path string, content string) error {
	// detect text sizing support before bubbletea takes over the terminal
	_ = utils.TextSizingEnabled()

	// Read environment to get debugging stuff
	cfg, err := env.ParseAs[ui.Config]()
	if err != nil {
		return fmt.Errorf("error parsing config: %v", err)
	}

	// use style set in env, or auto if unset
	if err := validateStyle(cfg.GlamourStyle); err != nil {
		cfg.GlamourStyle = style
	}

	cfg.Path = path
	cfg.ShowAllFiles = showAllFiles
	cfg.ShowLineNumbers = showLineNumbers
	// The TUI column is the configured width (default 80); the CLI print
	// path keeps glow's terminal-resolved width (design F3).
	if configuredWidth > 0 {
		cfg.GlamourMaxWidth = configuredWidth
	} else {
		cfg.GlamourMaxWidth = 80
	}
	cfg.MaxIndent = maxIndent
	cfg.ImplicitLinks = implicitLinks
	cfg.HistorySize = historySize
	cfg.Resume = resume
	cfg.SessionPersistence = sessionPersist
	// The session state lives beside the config file (design B11).
	if scope := gap.NewScope(gap.User, "zogg"); scope != nil {
		if dirs, err := scope.ConfigDirs(); err == nil && len(dirs) > 0 {
			cfg.StateFile = filepath.Join(dirs[0], "zogg-state.json")
		}
	}
	if cacheBase, err := os.UserCacheDir(); err == nil {
		cfg.MermaidCacheDir = filepath.Join(cacheBase, "zogg", "zogg-mermaid")
		cfg.WebCacheDir = filepath.Join(cacheBase, "zogg", "web-cache")
	}
	cfg.MermaidRenderer = mermaidRenderer
	cfg.MermaidRendererTimeout = mermaidTimeout
	cfg.HTMLConverter = htmlConverter
	cfg.HTMLConverterTimeout = htmlConvTimeout
	cfg.PrintLocationOnExit = printLocOnExit
	cfg.WebCache = webCache
	cfg.NoCache = noCache
	cfg.UserAgent = "zogg/" + Version
	cfg.Version = Version
	cfg.PanStep = panStep
	cfg.PanIndicatorRight = panIndicatorR
	cfg.PanIndicatorLeft = panIndicatorL
	cfg.TocMinMargin = tocMinMargin
	cfg.Breadcrumb = breadcrumb
	cfg.PersistFolds = persistFolds
	cfg.ShowImages = showImages
	cfg.Sidenotes = sidenotesMode
	cfg.NotesDir = notesDir
	cfg.BookmarksFile = bookmarksFile
	cfg.NotesEditorKeys = notesEditorKeys
	cfg.NotesBackend = notesBackend
	cfg.JoplinAPIURL = joplinAPIURL
	cfg.JoplinTokenFile = joplinTokenFile
	cfg.HypothesisTokenFile = hypTokenFile
	cfg.HypothesisForcePrivate = hypForcePrivate
	cfg.AnnotationsStyle = annotationsStyle
	cfg.HypothesisToken = strings.TrimSpace(os.Getenv("ZOGG_HYPOTHESIS_TOKEN"))
	if cfg.HypothesisToken == "" && hypTokenFile != "" {
		tokenPath := hypTokenFile
		if strings.HasPrefix(tokenPath, "~/") {
			if home, err := os.UserHomeDir(); err == nil {
				tokenPath = filepath.Join(home, tokenPath[2:])
			}
		}
		if data, err := os.ReadFile(tokenPath); err == nil {
			cfg.HypothesisToken = strings.TrimSpace(string(data))
		}
	}
	cfg.ExplorerRoots = explorerRoots
	// Joplin token: environment first, then the token
	// file (mode 600; never the config file itself).
	cfg.JoplinToken = strings.TrimSpace(os.Getenv("ZOGG_JOPLIN_TOKEN"))
	if cfg.JoplinToken == "" && joplinTokenFile != "" {
		tokenPath := joplinTokenFile
		if strings.HasPrefix(tokenPath, "~/") {
			if home, err := os.UserHomeDir(); err == nil {
				tokenPath = filepath.Join(home, tokenPath[2:])
			}
		}
		if data, err := os.ReadFile(tokenPath); err == nil {
			cfg.JoplinToken = strings.TrimSpace(string(data))
		}
	}
	cfg.ShellAnonymous = shellAnonymous
	cfg.SearchTemplates = searchTemplates
	cfg.SixelSupported = utils.SixelSupported()
	cfg.SixelCellW, cfg.SixelCellH = utils.CellSize()
	cfg.EnableMouse = mouse
	cfg.PreserveNewLines = preserveNewLines
	if shellMode {
		cfg.ShellMode = true
		cfg.ShellRoot = shellRoot
		cfg.ShellWeb = shellWeb
		cfg.ShellStart = shellStart
		cfg.ShellRenderers = shellRenderers
		cfg.ShowAllFiles = false
		// No shell prompt for the exit line to land at.
		cfg.PrintLocationOnExit = false
		if !shellRenderers {
			cfg.MermaidRenderer = ""
			// External converter commands stay off in
			// shell mode, but the native converter is
			// available whenever shell_web is on
			// (design B24); an explicit "" stays disabled.
			if cfg.HTMLConverter != "" {
				cfg.HTMLConverter = "native"
			}
		}
		if path == "" && content == "" && shellStart != "" {
			// A configured start document wins over resume;
			// without one, newModel resumes or falls back to
			// the root browser. A deep link (path set,
			// v2.9.3) wins over both.
			cfg.Path = cfg.ShellStartPath()
		}
	}

	// Run Bubble Tea program
	prog, cleanup := ui.NewProgram(cfg, content)
	finalModel, err := prog.Run()
	// Restore the terminal before printing anything: the exit
	// line (design B20) must land in the scrollback after the
	// TUI tears down, ready to copy and paste.
	cleanup()
	if err != nil {
		return fmt.Errorf("unable to run tui program: %w", err)
	}
	if loc := ui.FinalLocation(finalModel); loc != "" {
		fmt.Println(loc)
	}
	// RESTART in the shell-mode exit dialog (v2.9.3):
	// main leaves with this code and the wrapper loop
	// runs zogg again.
	processExitCode = ui.ExitCode(finalModel)

	return nil
}

// parseShellInvocation reports whether this process was
// invoked as a login shell (argv0 "-zogg", as sshd execs a
// login shell) or with --shell (ForceCommand /
// authorized_keys), and extracts a -c command request if
// one is present. sshd runs commands for a login-shell
// account as "<shell path> -c <command>" with argv0 set to
// the shell path, not "-zogg", so command handling must
// not depend on shell-mode detection. The normal CLI has
// no -c flag, so no legitimate invocation carries one
// except an ssh command request — which main validates as
// a deep link (v2.9.3) or refuses browse-only. The -c
// pair is stripped from the returned args so cobra never
// sees it; a --shell-root value is captured for the
// validation, which runs before flag parsing.
func parseShellInvocation(args []string) (shell bool, command string, hasCommand bool, rest []string, rootFlag string) {
	if len(args) == 0 {
		return false, "", false, args, ""
	}
	if strings.HasPrefix(filepath.Base(args[0]), "-") {
		shell = true
	}
	rest = []string{args[0]}
	for i := 1; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--shell":
			shell = true
			rest = append(rest, arg)
		case arg == "-c":
			hasCommand = true
			command = ""
			if i+1 < len(args) {
				command = args[i+1]
				i++
			}
			// Any further words are part of the command
			// request sshd would have quoted as one
			// string; joining them makes the deep-link
			// validation refuse the multi-word form.
			for i+1 < len(args) {
				command += " " + args[i+1]
				i++
			}
		case arg == "--shell-root" && i+1 < len(args):
			rootFlag = args[i+1]
			rest = append(rest, arg, args[i+1])
			i++
		case strings.HasPrefix(arg, "--shell-root="):
			rootFlag = strings.TrimPrefix(arg, "--shell-root=")
			rest = append(rest, arg)
		default:
			rest = append(rest, arg)
		}
	}
	return shell, command, hasCommand, rest, rootFlag
}

func main() {
	shell, command, hasCommand, rest, rootFlag := parseShellInvocation(os.Args)
	if rootFlag != "" {
		shellRootFlag = rootFlag
	}
	if hasCommand {
		// An ssh command request (v2.9.3): accepted only
		// as a deep link — a single http(s) URL (subject
		// to shell_web) or a path inside the served
		// root — with shell mode forced. Everything
		// else keeps the browse-only refusal (design
		// B17): scp, rsync and shell commands included.
		root := shellRootFlag
		if root == "" {
			root = viper.GetString("shell_root")
		}
		target, reason := ui.DeepLinkTarget(ui.Config{
			ShellMode: true,
			ShellRoot: root,
			ShellWeb:  viper.GetBool("shell_web"),
		}, command)
		if reason != "" {
			fmt.Fprintln(os.Stderr, "zogg: "+reason)
			os.Exit(1)
		}
		shellMode = true
		shellDeepLink = target
		os.Args = rest
	} else if shell {
		shellMode = true
		os.Args = rest
	}
	closer, err := setupLog()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	if err := rootCmd.Execute(); err != nil {
		_ = closer()
		os.Exit(1)
	}
	_ = closer()
	if processExitCode != 0 {
		os.Exit(processExitCode)
	}
}

func init() {
	tryLoadConfigFromDefaultPlaces()
	// zogg: the version report carries the program's name,
	// with the short commit sha when goreleaser provided one.
	if len(CommitSHA) >= 7 {
		rootCmd.SetVersionTemplate(fmt.Sprintf("zogg version {{.Version}} (%s)\n", CommitSHA[0:7]))
	} else {
		rootCmd.SetVersionTemplate("zogg version {{.Version}}\n")
	}
	if Version == "" {
		Version = "unknown (built from source)"
	}
	rootCmd.Version = Version
	rootCmd.InitDefaultCompletionCmd()

	// "Glow Classic" cli arguments
	rootCmd.PersistentFlags().StringVar(&configFile, "config", "", fmt.Sprintf("config file (default %s)", viper.GetViper().ConfigFileUsed()))
	rootCmd.Flags().BoolVarP(&pager, "pager", "p", false, "display with pager")
	rootCmd.Flags().BoolVarP(&tui, "tui", "t", false, "display with tui")
	rootCmd.Flags().StringVarP(&style, "style", "s", "auto", "style name or JSON path")
	rootCmd.Flags().UintVarP(&width, "width", "w", 0, "word-wrap at width (set to 0 to disable)")
	rootCmd.Flags().UintVar(&maxIndent, "max-indent", 50, "cap the centred column's left indent (TUI-mode only)")
	rootCmd.Flags().BoolVarP(&showAllFiles, "all", "a", false, "show system files and directories (TUI-mode only)")
	rootCmd.Flags().BoolVarP(&showLineNumbers, "line-numbers", "l", false, "show line numbers (TUI-mode only)")
	rootCmd.Flags().BoolVarP(&preserveNewLines, "preserve-new-lines", "n", false, "preserve newlines in the output")
	rootCmd.Flags().BoolVarP(&mouse, "mouse", "m", true, "mouse support (TUI-mode only)")
	rootCmd.Flags().BoolVar(&noCache, "no-cache", false, "run with no cache: web, diagram and image caches are neither read nor written")
	rootCmd.Flags().BoolVar(&prerender, "prerender", false, "render the document and its linked Markdown documents to static HTML (no JavaScript), exactly as shown in the terminal")
	rootCmd.Flags().StringVarP(&prerenderOut, "output", "o", ".", "prerender output directory")
	rootCmd.Flags().StringVar(&prerenderFont, "font-url", "fonts/berkeley-mono-variable.woff2", "prerender Berkeley Mono @font-face URL (relative paths resolve against the output directory)")
	rootCmd.Flags().StringVar(&prerenderFontJB, "font-url-jetbrains", "fonts/jetbrains-mono-variable.woff2", "prerender JetBrains Mono fallback @font-face URL (relative paths resolve against the output directory)")
	rootCmd.Flags().StringVar(&prerenderTint, "tint", "", "prerender phosphor tint: amber, green, white, pink or purple (omit for untinted full colour, xterm.js default palette)")
	rootCmd.Flags().BoolVar(&shellMode, "shell", false, "login-shell mode: browse-only over a confined root (for sshd; -c takes a single URL or in-root path deep link)")
	rootCmd.Flags().StringVar(&shellRootFlag, "shell-root", "", "confinement root for login-shell mode (default: home directory)")
	_ = rootCmd.Flags().MarkHidden("mouse")

	// Config bindings
	_ = viper.BindPFlag("pager", rootCmd.Flags().Lookup("pager"))
	_ = viper.BindPFlag("tui", rootCmd.Flags().Lookup("tui"))
	_ = viper.BindPFlag("style", rootCmd.Flags().Lookup("style"))
	_ = viper.BindPFlag("width", rootCmd.Flags().Lookup("width"))
	_ = viper.BindPFlag("max-indent", rootCmd.Flags().Lookup("max-indent"))
	_ = viper.BindPFlag("debug", rootCmd.Flags().Lookup("debug"))
	_ = viper.BindPFlag("mouse", rootCmd.Flags().Lookup("mouse"))
	_ = viper.BindPFlag("preserveNewLines", rootCmd.Flags().Lookup("preserve-new-lines"))
	_ = viper.BindPFlag("showLineNumbers", rootCmd.Flags().Lookup("line-numbers"))
	_ = viper.BindPFlag("all", rootCmd.Flags().Lookup("all"))

	viper.SetDefault("style", "auto")
	viper.SetDefault("mouse", true)
	viper.SetDefault("width", 0)
	viper.SetDefault("max-indent", 50)
	viper.SetDefault("all", true)
	viper.SetDefault("implicit_links", true)
	viper.SetDefault("history_size", 100)
	viper.SetDefault("resume", true)
	// No default for session_persistence (design B21): unset
	// must stay distinguishable from an explicit "disk", which
	// overrides the shell-mode memory default.
	viper.SetDefault("mermaid_renderer", "figurehead")
	viper.SetDefault("mermaid_renderer_timeout", 15)
	viper.SetDefault("html_converter_timeout", 15)
	viper.SetDefault("print_location_on_exit", true)
	viper.SetDefault("web_cache", "disk")
	viper.SetDefault("pan_step", 8)
	viper.SetDefault("pan_indicator_right", " >")
	viper.SetDefault("pan_indicator_left", "< ")
	viper.SetDefault("toc_min_margin", 50)
	viper.SetDefault("breadcrumb", true)
	viper.SetDefault("persist_folds", false)
	viper.SetDefault("show_images", false)
	viper.SetDefault("sidenotes", "tooltip")
	viper.SetDefault("shell_web", false)
	viper.SetDefault("shell_renderers", false)
	viper.SetDefault("shell_anonymous", false)
	viper.SetDefault("notes_editor_keys", "msedit")
	viper.SetDefault("notes_backend", "auto")
	viper.SetDefault("hypothesis_force_private", false)
	viper.SetDefault("annotations_style", "hyperlinked")

	rootCmd.AddCommand(configCmd, manCmd)
}

func tryLoadConfigFromDefaultPlaces() {
	// zogg (v2.0.0 rename, design B18): copy the glow-era
	// config/state/caches into their zogg homes before
	// anything reads them. The GLOW_ environment fallback
	// that 2.0.0 honoured was dropped in 2.1.0, as scheduled:
	// ZOGG_ is the only prefix.

	scope := gap.NewScope(gap.User, "zogg")
	dirs, err := scope.ConfigDirs()
	if err != nil {
		fmt.Println("Could not load find configuration directory.")
		os.Exit(1)
	}

	cacheDir := ""
	if cacheBase, err := os.UserCacheDir(); err == nil {
		cacheDir = filepath.Join(cacheBase, "zogg")
	}
	if len(dirs) > 0 {
		migrateLegacyDirs(dirs[0], cacheDir)
	}

	if c := os.Getenv("XDG_CONFIG_HOME"); c != "" {
		dirs = append([]string{filepath.Join(c, "zogg")}, dirs...)
	}

	if c := os.Getenv("ZOGG_CONFIG_HOME"); c != "" {
		dirs = append([]string{c}, dirs...)
	}

	for _, v := range dirs {
		viper.AddConfigPath(v)
	}

	viper.SetConfigName("zogg")
	viper.SetConfigType("yaml")
	viper.SetEnvPrefix("zogg")
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			log.Warn("Could not parse configuration file", "err", err)
		}
	}

	if used := viper.ConfigFileUsed(); used != "" {
		log.Debug("Using configuration file", "path", viper.ConfigFileUsed())
		return
	}

	if viper.ConfigFileUsed() == "" {
		configFile = filepath.Join(dirs[0], "zogg.yml")
	}
	if err := ensureConfigFile(); err != nil {
		log.Error("Could not create default configuration", "error", err)
	}
}
