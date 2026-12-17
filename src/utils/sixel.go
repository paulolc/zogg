package utils

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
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
//
// CellSize reports the terminal cell size in pixels
// (v2.8.2), from a CSI 16t query answered in the same
// probe session (CSI 6;height;width t). ZOGG_CELL_SIZE
// ("WxH") overrides; zero means unanswered and the
// caller assumes 10x20. Sizing sixel images to the real
// cell keeps them inside their reserved rows — with an
// assumed size larger than the real cell the image
// overflows its rows and bleeds into surrounding text.
type terminalProbe struct {
	sixel bool
	cellW int
	cellH int
}

var probed = sync.OnceValue(probeTerminal)

func SixelSupported() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ZOGG_SIXEL"))) {
	case "0", "false", "off", "no":
		return false
	case "1", "true", "on", "yes":
		return true
	}
	return probed().sixel
}

func CellSize() (int, int) {
	if v := strings.TrimSpace(os.Getenv("ZOGG_CELL_SIZE")); v != "" {
		var w, h int
		if _, err := fmt.Sscanf(v, "%dx%d", &w, &h); err == nil && w > 0 && h > 0 {
			return w, h
		}
	}
	p := probed()
	return p.cellW, p.cellH
}

var (
	da1Pattern  = regexp.MustCompile(`\x1b\[\?([0-9;]*)c`)
	cellPattern = regexp.MustCompile(`\x1b\[6;([0-9]+);([0-9]+)t`)
)

func probeTerminal() terminalProbe {
	var out terminalProbe
	if !term.IsTerminal(int(os.Stdout.Fd())) {
		return out
	}
	if t := os.Getenv("TERM"); t == "" || t == "dumb" {
		return out
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return out
	}
	defer func() { _ = tty.Close() }()
	fd := int(tty.Fd())
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return out
	}
	defer func() { _ = term.Restore(fd, oldState) }()
	reader, err := cancelreader.NewReader(tty)
	if err != nil {
		return out
	}
	defer func() { _ = reader.Close() }()
	if _, err := io.WriteString(tty, "\x1b[c\x1b[16t"); err != nil {
		return out
	}
	timer := time.AfterFunc(400*time.Millisecond, func() { reader.Cancel() })
	defer timer.Stop()
	var buf []byte
	tmp := make([]byte, 128)
	da1Seen := false
	for {
		if m := da1Pattern.FindSubmatch(buf); m != nil {
			da1Seen = true
			for _, attr := range strings.Split(string(m[1]), ";") {
				if attr == "4" {
					out.sixel = true
				}
			}
		}
		if m := cellPattern.FindSubmatch(buf); m != nil {
			out.cellH, _ = strconv.Atoi(string(m[1]))
			out.cellW, _ = strconv.Atoi(string(m[2]))
		}
		if da1Seen && out.cellW > 0 {
			return out
		}
		n, rerr := reader.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
		if rerr != nil {
			return out
		}
	}
}
