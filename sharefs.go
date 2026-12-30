package main

// SFTP server handlers for the share channel. Paths on
// the wire are slash form absolute local paths
// ("/home/user/Notes", "C:/Users/user/Notes"); convert
// to OS paths here. pkg/sftp's built-in server treats
// "C:/..." as relative on Windows, which is why the
// first Windows test listed nothing.

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pkg/sftp"
)

func wireToOS(p string) string {
	if runtime.GOOS == "windows" {
		// "/C:/Users/..." or "C:/Users/..."
		p = strings.TrimPrefix(p, "/")
		return filepath.FromSlash(p)
	}
	return p
}

type shareFS struct{}

func (shareFS) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	return os.Open(wireToOS(r.Filepath))
}

func (shareFS) Filewrite(r *sftp.Request) (io.WriterAt, error) {
	p := wireToOS(r.Filepath)
	if r.Pflags().Append {
		return os.OpenFile(p, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	}
	if r.Pflags().Trunc {
		return os.OpenFile(p, os.O_WRONLY|os.O_TRUNC|os.O_CREATE, 0o644)
	}
	return os.OpenFile(p, os.O_WRONLY|os.O_CREATE, 0o644)
}

func (shareFS) Filecmd(r *sftp.Request) error {
	switch r.Method {
	case "Setstat":
		return nil
	case "Rename", "PosixRename":
		return os.Rename(wireToOS(r.Filepath), wireToOS(r.Target))
	case "Rmdir":
		return os.Remove(wireToOS(r.Filepath))
	case "Remove":
		return os.Remove(wireToOS(r.Filepath))
	case "Mkdir":
		return os.Mkdir(wireToOS(r.Filepath), 0o755)
	case "Symlink":
		return os.Symlink(wireToOS(r.Target), wireToOS(r.Filepath))
	}
	return sftp.ErrSSHFxOpUnsupported
}

type listerAt []os.FileInfo

func (l listerAt) ListAt(ls []os.FileInfo, offset int64) (int, error) {
	if offset >= int64(len(l)) {
		return 0, io.EOF
	}
	n := copy(ls, l[offset:])
	if n < len(ls) {
		return n, io.EOF
	}
	return n, nil
}

func (shareFS) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	p := wireToOS(r.Filepath)
	switch r.Method {
	case "List":
		entries, err := os.ReadDir(p)
		if err != nil {
			return nil, err
		}
		infos := make([]os.FileInfo, 0, len(entries))
		for _, e := range entries {
			if info, err := e.Info(); err == nil {
				infos = append(infos, info)
			}
		}
		return listerAt(infos), nil
	case "Stat":
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		return listerAt{info}, nil
	case "Readlink":
		target, err := os.Readlink(p)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(target)
		if err != nil {
			return nil, err
		}
		return listerAt{info}, nil
	}
	return nil, sftp.ErrSSHFxOpUnsupported
}

func serveSFTP(ch io.ReadWriteCloser) error {
	handlers := sftp.Handlers{
		FileGet:  shareFS{},
		FilePut:  shareFS{},
		FileCmd:  shareFS{},
		FileList: shareFS{},
	}
	srv := sftp.NewRequestServer(ch, handlers)
	return srv.Serve()
}
