package utils

import (
	"io"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/muesli/cancelreader"
	"golang.org/x/term"
)

// SixelSupported reports whether the terminal advertises
// sixel graphics (design B28): a Primary Device
// Attributes query (CSI c) whose response lists attribute
// 4. ZOGG_SIXEL=on/off overrides detection. The probe is
// cached; the override is read on every call.
var sixelDetected = sync.OnceValue(detectSixel)

func SixelSupported() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ZOGG_SIXEL"))) {
	case "0", "false", "off", "no":
		return false
	case "1", "true", "on", "yes":
		return true
	}
	return sixelDetected()
}

var da1Pattern = regexp.MustCompile(`\x1b\[\?([0-9;]*)c`)

func detectSixel() bool {
	if !term.IsTerminal(int(os.Stdout.Fd())) {
		return false
	}
	if t := os.Getenv("TERM"); t == "" || t == "dumb" {
		return false
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	defer func() { _ = tty.Close() }()
	fd := int(tty.Fd())
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return false
	}
	defer func() { _ = term.Restore(fd, oldState) }()
	reader, err := cancelreader.NewReader(tty)
	if err != nil {
		return false
	}
	defer func() { _ = reader.Close() }()
	if _, err := io.WriteString(tty, "\x1b[c"); err != nil {
		return false
	}
	timer := time.AfterFunc(400*time.Millisecond, func() { reader.Cancel() })
	defer timer.Stop()
	var buf []byte
	tmp := make([]byte, 128)
	for {
		if m := da1Pattern.FindSubmatch(buf); m != nil {
			for _, attr := range strings.Split(string(m[1]), ";") {
				if attr == "4" {
					return true
				}
			}
			return false
		}
		n, rerr := reader.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
		if rerr != nil {
			return false
		}
	}
}
