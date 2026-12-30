// Package asset serves yomihon's fixed, compile-time-known set of static
// files: the vendored mermaid ES-module runtime, yomihon's own fixed native
// client-module graph, the canonical brand mark and the same mark on a paper
// tile, the product stylesheet assembled from its hand-written parts, and the
// generated chroma stylesheet.
//
// Its entire security property rests on one invariant: registry (built
// once, at package init, from what is compiled into the binary via
// github.com/koopa0/yomihon/assets' embed.FS, or computed in memory by
// render.ChromaCSS) is a fixed, closed map. Request membership is an exact
// lookup of r.PathValue("path") against that map; the version query selects
// only cache policy. There is no filepath.Join, no os.Open, no
// directory listing, and no way for a request to add, remove, or address
// anything outside the set decided at build time.
//
// Handing a reader arbitrary bytes out of the vault is a different problem
// with a different answer, and this package is not where it was answered.
// The route that serves a vault image or PDF lives in internal/note, and it
// admits a path by rule and by membership of the current scan rather than by
// lookup in a closed set. An audit of how vault files reach a browser has to
// read that route; nothing about this one constrains it. This package is
// narrower on purpose and must not grow into it.
package asset

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/koopa0/yomihon/assets"
	"github.com/koopa0/yomihon/internal/origin"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/wording"
)

const (
	jsContentType    = "text/javascript; charset=utf-8"
	cssContentType   = "text/css; charset=utf-8"
	svgContentType   = "image/svg+xml"
	woff2ContentType = "font/woff2"
	pngContentType   = "image/png"
)

// entry is one servable asset: its Content-Type, its bytes, and the validator
// a browser may quote back to ask whether its stored copy is still good. Every
// field is resolved before the first request, including the one asset with no
// embedded file behind it — the highlighting stylesheet is computed while the
// registry is built, because the only page shell in the tree links it from its
// head, so the first page view of any process pays for it anyway.
type entry struct {
	contentType string
	body        []byte
	etag        string
}

// etagOf is the strong validator for one asset's bytes. The quotes are
// load-bearing: http.ServeContent ignores a tag that is not quoted, which
// would leave every response looking cacheable while never once answering a
// conditional request with 304.
func etagOf(body []byte) string {
	sum := sha256.Sum256(body)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

// fixed builds an entry over bytes already known, resolving its validator at
// the same time.
func fixed(contentType string, body []byte) entry {
	return entry{contentType: contentType, body: body, etag: etagOf(body)}
}

// stylesheetParts is the product stylesheet's source files, in the order they
// are joined: the reset as the base, then the font faces, then the tokens, then
// the components that read them. No rule's outcome depends on the order, since
// the reset sits in its own cascade layer and every other rule is unlayered, but
// a sheet read from the top should open with its base and end with the rules
// that use it, and a part added later needs somewhere to go.
var stylesheetParts = []string{
	"css/reset.css",
	"css/fonts.css",
	"css/tokens.css",
	"css/components.css",
	"css/art.css",
}

// registry is yomihon's entire static-asset name space, built once at
// package init (see buildRegistry) and never mutated afterward.
var registry = buildRegistry()

// buildRegistry assembles the fixed asset set: the explicitly named product
// modules, the two brand marks, and whole vendored mermaid/ subtree from
// assets.Files (see that package's doc comment for why the mermaid tree is
// more than one file), plus render.ChromaCSS's computed stylesheet, which has
// no embedded file backing it at all.
func buildRegistry() map[string]entry {
	reg := map[string]entry{
		"chroma.css": fixed(cssContentType, []byte(render.ChromaCSS())),
	}
	for _, name := range []string{
		"yomihon.js",
		"codecopy.js",
		"preferences.js",
		"drawer.js",
		"rail.js",
		"runninghead.js",
		"sidebar.js",
		"rail-filter.js",
		"contents.js",
		"finished.js",
		"freshness.js",
		"langform.js",
		"search.js",
		"shortcuts.js",
		"shown.js",
		"diagrams.js",
		"lesson.js",
		"list.js",
		"recent.js",
		"mark.js",
		"marks.js",
		"marks-layer.js",
		"marks-list.js",
		"marks-send.js",
		"marks-status.js",
		"marks-text.js",
		"positions.js",
		"preview.js",
		"thought.js",
		"question.js",
	} {
		embedFile(reg, name, "js/"+name, jsContentType)
	}
	embedFile(reg, "yomihon-mark.svg", "brand/yomihon-mark.svg", svgContentType)
	embedFile(reg, "yomihon-mark-on-paper.svg", "brand/yomihon-mark-on-paper.svg", svgContentType)
	embedTree(reg, "js/mermaid")
	embedFiles(reg, "fonts", ".woff2", woff2ContentType)
	embedFiles(reg, "icons", ".png", pngContentType)
	embedFiles(reg, "art", ".png", pngContentType)
	embedStylesheet(reg, "app.css", stylesheetParts)
	return reg
}

// embedFile registers one embedded file under name, read once here (never
// per-request). A missing file is a build-time invariant violation (the
// embed directive in assets/assets.go and this call site have drifted
// apart) — panicking at package init surfaces that immediately, the same
// way render.New panics on a nil required dependency, rather than letting
// every request for name silently 404 forever.
func embedFile(reg map[string]entry, name, embeddedPath, contentType string) {
	b, err := assets.Files.ReadFile(embeddedPath)
	if err != nil {
		panic(fmt.Sprintf("asset: embedded file missing: %s: %v", embeddedPath, err))
	}
	reg[name] = fixed(contentType, b)
}

// embedStylesheet registers one stylesheet under name, made of the embedded
// files in parts joined in order with a newline between each. Static URL
// references are resolved against already registered entries before hashing
// the final bytes. Missing parts or unregistered references panic at startup.
func embedStylesheet(reg map[string]entry, name string, parts []string) {
	var sheet bytes.Buffer
	for i, part := range parts {
		b, err := assets.Files.ReadFile(part)
		if err != nil {
			panic(fmt.Sprintf("asset: embedded file missing: %s: %v", part, err))
		}
		if i > 0 {
			sheet.WriteByte('\n')
		}
		sheet.Write(b)
	}
	reg[name] = fixed(cssContentType, rewriteStaticURLs(reg, sheet.Bytes()))
}

var staticCSSURL = regexp.MustCompile(`url\(\s*['"]?(/static/[^)'"\s]+)['"]?\s*\)`)

// rewriteStaticURLs gives each authored static reference the addressed
// entry's current byte identity. Unknown names cannot become silent 404s.
func rewriteStaticURLs(reg map[string]entry, source []byte) []byte {
	return staticCSSURL.ReplaceAllFunc(source, func(reference []byte) []byte {
		address := staticCSSURL.FindSubmatch(reference)[1]
		name := strings.TrimPrefix(string(address), "/static/")
		e, known := reg[name]
		if !known {
			panic("asset: unknown stylesheet URL name: " + urlName(name).String())
		}
		return bytes.Replace(reference, address, []byte((Versions{}).versionedURL(name, e)), 1)
	})
}

// HasPicture reports whether the closed set holds the picture called name in
// dir, "icons" or "art" — the file without its .png. A page asks for a picture
// by name and art.css draws it, so a name that is not here would leave a blank
// where the page meant a picture.
func HasPicture(dir, name string) bool {
	e, ok := registry[dir+"/"+name+".png"]
	return ok && e.contentType == pngContentType
}

// embedFiles registers every file under dir with the extension ext, keyed by
// its full embedded path — so assets/fonts/Geist-Variable.woff2 becomes the
// URL-facing name "fonts/Geist-Variable.woff2", exactly the path fonts.css's
// @font-face src references at /static/fonts/…, and assets/icons/mark.png
// becomes "icons/mark.png", the path the generated art.css references.
// Only that extension is registered; any LICENSE, README or checksum list
// dropped beside the files is deliberately not servable, the same closed-set
// discipline as embedTree.
func embedFiles(reg map[string]entry, dir, ext, contentType string) {
	err := fs.WalkDir(assets.Files, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ext) {
			return nil
		}
		b, rerr := assets.Files.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		reg[p] = fixed(contentType, b)
		return nil
	})
	if err != nil {
		panic(fmt.Sprintf("asset: embedding %s: %v", dir, err))
	}
}

// embedTree registers every .mjs file under dir (recursively), keyed by its
// path relative to dir — so assets/js/mermaid/chunks/mermaid.esm.min/x.mjs
// becomes the URL-facing name "chunks/mermaid.esm.min/x.mjs", exactly the
// relative path mermaid's own dynamic import() calls expect next to
// mermaid.esm.min.mjs (see assets.Files's doc comment).
//
// Only .mjs is registered because only .mjs is runtime. Non-runtime files
// living in the same tree — the vendored mermaid LICENSE (embedded for
// provenance, MIT requires the notice travel with the copied code), or any
// future README / source map — are deliberately NOT servable: this keeps
// the closed set exactly the runtime it needs to be, so dropping a
// documentation file next to the bundle can never silently expose it at
// /static/ with a text/javascript content-type.
func embedTree(reg map[string]entry, dir string) {
	err := fs.WalkDir(assets.Files, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".mjs") {
			return nil
		}
		b, rerr := assets.Files.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		name := strings.TrimPrefix(p, dir+"/")
		reg[name] = fixed(jsContentType, b)
		return nil
	})
	if err != nil {
		panic(fmt.Sprintf("asset: embedding %s: %v", dir, err))
	}
}

// Register mounts the static-asset route.
func Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /static/{path...}", serve)
}

// serve answers a fixed-asset request: an exact registry lookup on the
// request path, nothing else. Any name not already a registry key —
// including anything shaped like a path-traversal attempt — is a 404;
// there is no filesystem access on this path at all, so there is nothing
// for such a name to traverse into.
func serve(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("path")
	e, ok := registry[name]
	if !ok {
		http.Error(w, wording.FileNotFound.In(origin.Language(r)), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", e.contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Only the current served-byte token authorizes immutable caching.
	// Old pages and bare names keep arriving; no-cache with the strong tag
	// lets bare or stale addresses revalidate with a bodiless 304.
	// Chunks keep their content-hashed filename identity: relative imports
	// never carry the facade's query, so a matching query does not make them
	// immutable.
	// The modification time is deliberately zero — bytes baked into the binary
	// have none, and inventing one would put a second, weaker validator beside
	// the tag. http.ServeContent owns the conditional request, the byte range
	// and the content length from here; hand-rolling that comparison gets the
	// multi-tag and weak-tag forms wrong.
	w.Header().Set("Cache-Control", "no-cache")
	if !strings.HasPrefix(name, "chunks/") && r.URL.Query().Get("v") == versionToken(e) {
		w.Header().Set("Cache-Control", "max-age=31536000, immutable")
	}
	w.Header().Set("ETag", e.etag)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(e.body))
}
