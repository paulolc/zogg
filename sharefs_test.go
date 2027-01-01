package main

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/pkg/sftp"
)

// TestShareFSRoundTrip serves a temp directory over the
// share handlers and reads/writes it as zogg.io does.
func TestShareFSRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte("# Hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	clientConn, serverConn := net.Pipe()
	go func() { _ = serveSFTP(serverConn) }()
	client, err := sftp.NewClientPipe(clientConn, clientConn)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	entries, err := client.ReadDir(filepath.ToSlash(dir))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "note.md" {
		t.Fatalf("entries = %v", entries)
	}
	f, err := client.Open(filepath.ToSlash(filepath.Join(dir, "note.md")))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(f)
	f.Close()
	if string(data) != "# Hi\n" {
		t.Fatalf("data = %q", data)
	}
	// PosixRename overwrite, as outbox save does.
	tmp := filepath.ToSlash(filepath.Join(dir, ".zogg-tmp-x"))
	w, err := client.Create(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("# Bye\n")); err != nil {
		t.Fatal(err)
	}
	w.Close()
	if err := client.PosixRename(tmp, filepath.ToSlash(filepath.Join(dir, "note.md"))); err != nil {
		t.Fatalf("PosixRename: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "note.md"))
	if string(got) != "# Bye\n" {
		t.Fatalf("after rename = %q", got)
	}
}
