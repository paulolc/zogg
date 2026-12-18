package ui

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/paulolc/zogg/src/utils"
)

// Local HTML files (v2.9.3): a .html/.htm/.xhtml file in
// the listing, the Open dialog, a followed link, or as the
// start document opens through the same conversion route
// as a web page (design B3/B24) — the native converter by
// default, the configured external converter when one is
// set, and a refusal when html_converter is empty (HTML
// loading disabled). The document's identity stays its
// file path; the converter receives that path where a web
// load passes the final URL, so relative destinations in
// the converted Markdown stay relative and resolve against
// the file's directory when followed, exactly as a local
// Markdown document's links do. View source shows the
// converted Markdown, never the document source (v2.9.4).

// isHTMLPath reports whether path names a local HTML file.
func isHTMLPath(path string) bool {
	return utils.IsHTMLFile(path)
}

// convertLocalHTML converts one local HTML file's bytes to
// Markdown through the configured route.
func convertLocalHTML(cfg Config, path string, data []byte) (string, error) {
	switch converter := strings.TrimSpace(cfg.HTMLConverter); {
	case converter == "":
		return "", fmt.Errorf("HTML file and no converter configured: %s", path)
	case converter == "native":
		return convertHTMLNative(path, data)
	default:
		md, err := convertHTMLPage(context.Background(), cfg, path, data)
		if err != nil {
			return "", err
		}
		// As on the web route (v2.7.6): restore fragment
		// links/targets an external converter stripped.
		return fallbackTooLittleConversion(restoreFragmentLinks(md, data, path), path, data), nil
	}
}

// LoadLocalDocumentBody is loadLocalDocumentBody for the
// CLI print path in main.
func LoadLocalDocumentBody(cfg Config, path string) (string, error) {
	return loadLocalDocumentBody(cfg, path)
}

// loadLocalDocumentBody reads a local document file and
// returns its Markdown body: the file as-is for Markdown
// (and code) files, the converted Markdown for HTML.
func loadLocalDocumentBody(cfg Config, path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if isHTMLPath(path) {
		return convertLocalHTML(cfg, path, data)
	}
	return string(data), nil
}
