// zogg is the thin client for zogg.io. It does two local
// jobs over one SSH connection: it serves the local
// filesystem to the remote zoggt over a reversed SFTP
// channel (subsystem "zogg-share"), and it proxies the
// terminal to the zoggt session. It contains no Markdown
// parser, renderer, or editor; that is zoggt, server-side.
//
// Usage: zogg [--user NAME] [path]
//
// With a file path, zoggt opens that file with its
// directory as the walk root. With a directory or no
// argument, the walk starts there / at the current
// directory. Wherever the user walks in zoggt, this
// client reads and writes there.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	"golang.org/x/term"
)

const version = "3.0.0-alpha.2"
const protocolVersion = 1

// host is fixed by ruling: thin zogg knows zogg.io.
// ZOGG_HOST exists only so integration tests can point at
// a local server; it is not a user profile mechanism.
func host() string {
	if h := os.Getenv("ZOGG_HOST"); h != "" {
		return h
	}
	return "zogg.io:22"
}

func configDir() string {
	if d := os.Getenv("ZOGG_CONFIG_HOME"); d != "" {
		return d
	}
	base, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "zogg")
}

// signer returns an SSH signer: an existing default key if
// one exists (Paulo's ruling), else the zogg-generated key,
// generating and storing it on first use.
func signer() (ssh.Signer, bool, error) {
	home, _ := os.UserHomeDir()
	candidates := []string{
		filepath.Join(home, ".ssh", "id_ed25519"),
		filepath.Join(home, ".ssh", "id_ecdsa"),
		filepath.Join(home, ".ssh", "id_rsa"),
	}
	for _, p := range candidates {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		s, err := ssh.ParsePrivateKey(data)
		if err == nil {
			return s, false, nil
		}
		// Passphrase-protected or unreadable: keep looking,
		// fall through to the generated key rather than
		// failing the whole invocation.
	}
	keyPath := filepath.Join(configDir(), "id_ed25519")
	if data, err := os.ReadFile(keyPath); err == nil {
		s, err := ssh.ParsePrivateKey(data)
		if err == nil {
			return s, true, nil
		}
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, false, err
	}
	block, err := ssh.MarshalPrivateKey(priv, "zogg")
	if err != nil {
		return nil, false, err
	}
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return nil, false, err
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(block), 0o600); err != nil {
		return nil, false, err
	}
	s, err := ssh.NewSignerFromKey(priv)
	return s, true, err
}

func hostKeyCallback() (ssh.HostKeyCallback, error) {
	khPath := filepath.Join(configDir(), "known_hosts")
	if _, err := os.Stat(khPath); err == nil {
		return knownhosts.New(khPath)
	}
	// Trust on first use: record the host key and tell the
	// user its fingerprint once.
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		line := knownhosts.Line([]string{hostname}, key)
		if err := os.MkdirAll(configDir(), 0o700); err != nil {
			return err
		}
		f, err := os.OpenFile(khPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return err
		}
		defer f.Close()
		if _, err := f.WriteString(line + "\n"); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "zogg: recorded zogg.io host key %s\n", ssh.FingerprintSHA256(key))
		return nil
	}, nil
}

func dial(user string, s ssh.Signer) (*ssh.Client, error) {
	cb, err := hostKeyCallback()
	if err != nil {
		return nil, err
	}
	cfg := &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(s)},
		HostKeyCallback: cb,
	}
	return ssh.Dial("tcp", host(), cfg)
}

// pair registers this client's generated key with an
// existing account using a pairing code issued in an
// authenticated session (`pair-code` command).
func pair(user string, s ssh.Signer, code string) error {
	client, err := dial(user, s)
	if err != nil {
		return err
	}
	defer client.Close()
	sess, err := client.NewSession()
	if err != nil {
		return err
	}
	defer sess.Close()
	out, err := sess.CombinedOutput("pair " + code)
	fmt.Fprint(os.Stderr, string(out))
	return err
}

type shareHello struct {
	Protocol  int    `json:"protocol"`
	StartDir  string `json:"start_dir"`
	StartFile string `json:"start_file,omitempty"`
	OS        string `json:"os"`
}

type shareReply struct {
	Token string `json:"token"`
	Error string `json:"error,omitempty"`
}

func writeFramed(w io.Writer, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(data)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func readFramed(r io.Reader, v any) error {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n > 1<<20 {
		return fmt.Errorf("framed message too large: %d", n)
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r, data); err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// serveShare opens the zogg-share subsystem channel,
// exchanges the hello/token handshake, then serves SFTP
// over the channel for the life of the session. The SFTP
// server is rooted at the local filesystem: seamless walk
// means zoggt may request wherever the user navigates.
func serveShare(client *ssh.Client, hello shareHello) (string, error) {
	ch, reqs, err := client.OpenChannel("session", nil)
	if err != nil {
		return "", err
	}
	go ssh.DiscardRequests(reqs)
	ok, err := ch.SendRequest("subsystem", true, ssh.Marshal(struct{ Name string }{"zogg-share"}))
	if err != nil || !ok {
		ch.Close()
		return "", fmt.Errorf("server refused zogg-share subsystem")
	}
	if err := writeFramed(ch, hello); err != nil {
		ch.Close()
		return "", err
	}
	var reply shareReply
	if err := readFramed(ch, &reply); err != nil {
		ch.Close()
		return "", err
	}
	if reply.Error != "" {
		ch.Close()
		return "", fmt.Errorf("share refused: %s", reply.Error)
	}
	go func() {
		defer ch.Close()
		srv, err := sftp.NewServer(ch)
		if err != nil {
			return
		}
		_ = srv.Serve()
	}()
	return reply.Token, nil
}

func runSession(client *ssh.Client, token string) error {
	sess, err := client.NewSession()
	if err != nil {
		return err
	}
	defer sess.Close()

	fd := int(os.Stdin.Fd())
	width, height := 80, 24
	if w, h, err := term.GetSize(fd); err == nil {
		width, height = w, h
	}
	termType := os.Getenv("TERM")
	if termType == "" {
		termType = "xterm-256color"
	}
	if err := sess.RequestPty(termType, height, width, ssh.TerminalModes{}); err != nil {
		return err
	}

	// Window resize forwarding.
	winch := make(chan os.Signal, 1)
	notifyWinch(winch)
	defer signal.Stop(winch)
	go func() {
		for range winch {
			if w, h, err := term.GetSize(fd); err == nil {
				_ = sess.WindowChange(h, w)
			}
		}
	}()

	sess.Stdin = os.Stdin
	sess.Stdout = os.Stdout
	sess.Stderr = os.Stderr

	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return fmt.Errorf("terminal: %w", err)
	}
	defer term.Restore(fd, oldState)

	return sess.Run("zoggt-share " + token)
}

// runningUser is the OS account running zogg, stripped
// of any Windows domain prefix or UPN suffix.
func runningUser() string {
	name := ""
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	if name == "" {
		name = os.Getenv("USER")
	}
	if name == "" {
		name = os.Getenv("USERNAME")
	}
	if i := strings.LastIndex(name, "\\"); i >= 0 {
		name = name[i+1:]
	}
	if i := strings.Index(name, "@"); i >= 0 {
		name = name[:i]
	}
	return strings.TrimSpace(name)
}

func main() {
	userFlag := flag.String("user", "", "zogg.io username (default: running user, as ssh)")
	loginFlag := flag.String("l", "", "zogg.io username (ssh spelling)")
	pairFlag := flag.String("pair", "", "pairing code to register this client's key")
	versionFlag := flag.Bool("version", false, "print version")
	flag.Parse()
	if *versionFlag {
		fmt.Println("zogg version " + version)
		return
	}

	// ssh semantics: the login name defaults to the
	// running user; -l/--user overrides. No prompt, no
	// stored config.
	user := *userFlag
	if user == "" {
		user = *loginFlag
	}
	if user == "" {
		user = runningUser()
	}
	if user == "" {
		fmt.Fprintln(os.Stderr, "zogg: cannot determine running user; pass -l USER")
		os.Exit(2)
	}

	s, generated, err := signer()
	if err != nil {
		fmt.Fprintln(os.Stderr, "zogg: key:", err)
		os.Exit(1)
	}

	if *pairFlag != "" {
		if err := pair(user, s, *pairFlag); err != nil {
			fmt.Fprintln(os.Stderr, "zogg: pair:", err)
			os.Exit(1)
		}
		return
	}
	_ = generated

	// Resolve the invocation point.
	startDir, startFile := "", ""
	if flag.NArg() > 0 {
		p, err := filepath.Abs(flag.Arg(0))
		if err != nil {
			fmt.Fprintln(os.Stderr, "zogg:", err)
			os.Exit(2)
		}
		info, err := os.Stat(p)
		if err != nil {
			fmt.Fprintln(os.Stderr, "zogg:", err)
			os.Exit(2)
		}
		if info.IsDir() {
			startDir = p
		} else {
			startDir = filepath.Dir(p)
			startFile = p
		}
	} else {
		startDir, _ = os.Getwd()
	}

	client, err := dial(user, s)
	if err != nil {
		fmt.Fprintln(os.Stderr, "zogg: connect zogg.io:", err)
		if generated {
			fmt.Fprintln(os.Stderr, "zogg: this client generated its own key; register it with a pairing code: zogg --pair CODE")
		}
		os.Exit(1)
	}
	defer client.Close()

	token, err := serveShare(client, shareHello{
		Protocol:  protocolVersion,
		StartDir:  filepath.ToSlash(startDir),
		StartFile: filepath.ToSlash(startFile),
		OS:        runtime.GOOS,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "zogg:", err)
		os.Exit(1)
	}

	fmt.Fprintf(os.Stderr, "zogg: sharing %s with zoggt on zogg.io (walk anywhere; Ctrl-C in zoggt to exit)\n", startDir)
	if err := runSession(client, token); err != nil {
		if exitErr, ok := err.(*ssh.ExitError); ok {
			os.Exit(exitErr.ExitStatus())
		}
		fmt.Fprintln(os.Stderr, "zogg:", err)
		os.Exit(1)
	}
}
