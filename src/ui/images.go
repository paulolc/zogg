package ui

import (
	"bytes"
	"context"
	"crypto/md5"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	_ "golang.org/x/image/webp"
)

// Inline images (design B28, v2.8.0; overlay frame
// v2.8.3): with sixel support an image hides behind a
// clickable placeholder link; activating it loads the
// image into a centred frame overlaying the text
// (scrolling blocked), Enter/Esc/click closes, `z`
// zooms full-screen centred. Config `show_images: true`
// preloads images at render so the overlay opens at
// once (default false, Paulo Dec 17, 2026); it does not
// auto-open an overlay. Without sixel the document is
// untouched and images render as alt text, as before.

type docImage struct {
	alt   string
	src   string // as authored
	outer string // wrapping link destination, if any
	// canonLine is the placeholder's canonical line.
	canonLine int
	rows      int // overlay-frame image size in cells
	cols      int
	fullRows  int // full-screen size in cells
	fullCols  int
	overlay   string // sixel sequence, frame size
	full      string // sixel sequence, full-screen size
	decoded   image.Image
}

var (
	linkedImageRe = regexp.MustCompile(`\[!\[([^\]]*)\]\(([^)\s]+)(?:\s+"[^"]*")?\)\]\(([^)]+)\)`)
	imageRe       = regexp.MustCompile(`!\[([^\]]*)\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
)

// transformImages rewrites image syntax as placeholder
// links (zogg-image:N). SVG sources are left alone (alt
// text) — no rasteriser is wired in v2.8.0.
func transformImages(md string) (string, []docImage) {
	var images []docImage
	add := func(alt, src, outer string) string {
		if strings.HasSuffix(strings.ToLower(strings.Split(src, "?")[0]), ".svg") {
			return ""
		}
		images = append(images, docImage{alt: alt, src: src, outer: outer, canonLine: -1})
		label := strings.TrimSpace(alt)
		if label == "" {
			label = "image"
		}
		label = strings.NewReplacer("[", "(", "]", ")").Replace(label)
		return fmt.Sprintf("[🖼 %s](zogg-image:%d)", label, len(images)-1)
	}
	lines := strings.Split(md, "\n")
	inFence := false
	for i, line := range lines {
		if isFenceLine(line) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		line = linkedImageRe.ReplaceAllStringFunc(line, func(s string) string {
			mm := linkedImageRe.FindStringSubmatch(s)
			if out := add(mm[1], mm[2], mm[3]); out != "" {
				return out
			}
			return s
		})
		line = imageRe.ReplaceAllStringFunc(line, func(s string) string {
			mm := imageRe.FindStringSubmatch(s)
			if out := add(mm[1], mm[2], ""); out != "" {
				return out
			}
			return s
		})
		lines[i] = line
	}
	return strings.Join(lines, "\n"), images
}

// loadImageBytes fetches an image source: local relative
// to the document (shell-confined), or http(s) — remote
// documents resolve relative sources against their base;
// shell mode fetches only with shell_web.
func (m pagerModel) loadImageBytes(src string) ([]byte, error) {
	cfg := m.common.cfg
	if strings.HasPrefix(src, ":/") {
		// Joplin resource image (B34), through the API.
		if !joplinConfigured(cfg) {
			return nil, fmt.Errorf("Joplin is not configured")
		}
		return newJoplinClient(cfg).resourceFile(
			context.Background(), strings.TrimPrefix(src, ":/"))
	}
	resolveRemote := func(raw string) (string, error) {
		if isRemoteURL(raw) {
			return raw, nil
		}
		if m.remoteBase == "" {
			return "", fmt.Errorf("not remote")
		}
		base, err := url.Parse(m.remoteBase)
		if err != nil {
			return "", err
		}
		ref, err := url.Parse(raw)
		if err != nil {
			return "", err
		}
		return base.ResolveReference(ref).String(), nil
	}
	if isRemoteURL(src) || m.remoteBase != "" {
		raw, err := resolveRemote(src)
		if err == nil && isRemoteURL(raw) {
			if !cfg.webAllowed() {
				return nil, fmt.Errorf("web fetching is disabled in shell mode")
			}
			return fetchImageBytes(raw, cfg)
		}
		if m.remoteBase != "" {
			return nil, fmt.Errorf("cannot resolve %s", src)
		}
	}
	if schemeRe.MatchString(src) {
		return nil, fmt.Errorf("cannot load %s", src)
	}
	path := src
	if u, err := url.PathUnescape(path); err == nil {
		path = u
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(filepath.Dir(m.currentDocument.localPath), path)
	}
	path = filepath.Clean(path)
	if !cfg.servedPath(path) {
		return nil, fmt.Errorf("cannot open %s", src)
	}
	return os.ReadFile(path) //nolint:gosec // path is document-relative / shell-confined above
}

func fetchImageBytes(raw string, cfg Config) ([]byte, error) {
	// Disk cache beside the web cache, keyed by URL hash
	// through the same layout helper family: a flat file
	// per URL under <cache>/zogg/image-cache.
	cacheDir := cfg.WebCacheDir
	if cacheDir == "" {
		if d, err := os.UserCacheDir(); err == nil {
			cacheDir = filepath.Join(d, "zogg", "web-cache")
		}
	}
	var cachePath string
	if cacheDir != "" && cfg.WebCache != "memory" && !cfg.NoCache {
		sum := fmt.Sprintf("%x", md5.Sum([]byte(raw)))
		cachePath = filepath.Join(filepath.Dir(cacheDir), "image-cache", sum)
		if data, err := os.ReadFile(cachePath); err == nil { //nolint:gosec
			return data, nil
		}
	}
	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest(http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	if cfg.UserAgent != "" {
		req.Header.Set("User-Agent", cfg.UserAgent)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("%s: %s", raw, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if err != nil {
		return nil, err
	}
	if cachePath != "" {
		_ = os.MkdirAll(filepath.Dir(cachePath), 0o755)
		_ = os.WriteFile(cachePath, data, 0o644)
	}
	return data, nil
}

// decodeImage decodes PNG/JPEG/GIF (first frame)/WebP.
func decodeImage(data []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

// prepareOverlay encodes the frame sixel: fitted inside
// a centred bordered frame with margins to the screen
// edges, aspect preserved, never upscaled.
func (im *docImage) prepareOverlay(termCols, termRows, cellW, cellH int) {
	if im.decoded == nil {
		return
	}
	b := im.decoded.Bounds()
	pw, ph, rows := fitImageSize(b.Dx(), b.Dy(),
		max(termCols-8, 10), max(termRows-6, 3), cellW, cellH)
	if pw == 0 {
		return
	}
	im.overlay = encodeSixel(resizeImage(im.decoded, pw, ph))
	im.rows = rows
	cw, _ := cellSize(cellW, cellH)
	im.cols = (pw + cw - 1) / cw
}

// prepareFull encodes the zoom sixel: fills the screen
// inside its frame (border + padding, v2.9.2), aspect
// preserved, upscaling small images (v2.9.1). One row
// stays for the status bar, which carries the owner/Esc
// hint — the frame itself carries none (R25).
func (im *docImage) prepareFull(termCols, termRows, cellW, cellH int) {
	if im.decoded == nil {
		return
	}
	b := im.decoded.Bounds()
	pw, ph, rows := fillImageSize(b.Dx(), b.Dy(), max(termCols-4, 10), max(termRows-3, 3), cellW, cellH)
	if pw == 0 {
		return
	}
	im.full = encodeSixel(resizeImage(im.decoded, pw, ph))
	im.fullRows = rows
	cw, _ := cellSize(cellW, cellH)
	im.fullCols = (pw + cw - 1) / cw
}
