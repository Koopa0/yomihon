package note_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/render"
)

const (
	// sandboxed is what a file's own bytes are confined by when a browser opens
	// them, and what a figure whose scripts nobody approved is framed under.
	sandboxed = "sandbox; default-src 'none'; base-uri 'none'; connect-src 'none'; " +
		"font-src 'none'; form-action 'none'; frame-ancestors 'self'; frame-src 'none'; " +
		"img-src 'none'; media-src 'none'; object-src 'none'; script-src 'none'; " +
		"script-src-attr 'none'; style-src 'unsafe-inline'; worker-src 'none'"
	liveScript = `<script src="https://cdn.example/chart.js"></script>`
)

func TestAFileIsShownByWhatItIsAndItsBytesAreConfined(t *testing.T) {
	const source = `<pre class="chroma"`
	over := strings.Repeat(" ", render.MaxSourceBytes)
	files := []struct {
		name, body  string
		shows       []string
		contentType string
		disposition string
		policy      string
	}{
		{name: "Makefile", body: "build:\n\tgo build\n", shows: []string{source, "go build"}, contentType: "text/plain; charset=utf-8"},
		{name: "live.html", body: liveScript, shows: []string{source, "cdn.example"}, contentType: "text/html; charset=utf-8", disposition: "attachment; filename=live.html"},
		{name: "board.canvas", body: `{"a":"` + liveScript + `"}`, shows: []string{source, "cdn.example"}, contentType: "text/plain; charset=utf-8"},
		{name: "x.svg", body: "<svg>" + liveScript + "</svg>", shows: []string{`<img src="/raw/x.svg"`}, contentType: "image/svg+xml", disposition: "attachment; filename=x.svg"},
		{name: "頁面.xml", body: "<?xml version=\"1.0\"?><feed/>" + over, shows: []string{"Download the file"}, disposition: "attachment; filename*=utf-8''%E9%A0%81%E9%9D%A2.xml"},
		{name: "pic.png", body: "\x89PNG\r\n\x1a\n", shows: []string{`<img src="/raw/pic.png"`}, contentType: "image/png"},
		{name: "doc.pdf", body: "%PDF-1.4", shows: []string{`src="/raw/doc.pdf"`}, contentType: "application/pdf", policy: "frame-ancestors 'self'"},
		{name: "blob", body: "\x7fELF\x00\x01", shows: []string{"There is no reader here", "Open the raw file", "application/octet-stream"}, contentType: "application/octet-stream"},
		{name: "at-limit.md", body: over, shows: []string{"y-prose"}},
	}
	root := t.TempDir()
	for _, f := range files {
		write(t, root, f.name, f.body)
	}
	from := sources(t, root, nil)
	h := handlerOf(from)
	for _, f := range files {
		t.Run(f.name, func(t *testing.T) {
			body := page(t, h, "/notes/"+f.name, inEnglish)
			holds(t, "its page", body, f.shows...)
			lacks(t, "its page", body, liveScript)

			got := serve(t, h, "/raw/"+f.name)
			if got.Code != http.StatusOK || got.Body.String() != f.body {
				t.Errorf("its raw address = %d with %d bytes, want 200 and the file's own", got.Code, got.Body.Len())
			}
			if f.policy == "" {
				f.policy = sandboxed
			}
			want := map[string]string{
				"Content-Security-Policy": f.policy, "Content-Disposition": f.disposition,
				"X-Content-Type-Options": "nosniff", "Cache-Control": "no-store",
			}
			if f.contentType != "" {
				want["Content-Type"] = f.contentType
			}
			for name, value := range want {
				if got := got.Header().Get(name); got != value {
					t.Errorf("its raw %s = %q, want %q", name, got, value)
				}
			}
			// Bytes that cannot be confined are not sent.
			if got := serve(t, unconfined(from), "/raw/"+f.name); got.Code != http.StatusInternalServerError || strings.Contains(got.Body.String(), f.body) {
				t.Errorf("its raw address with no policy to set = %d %.80q, want 500 and none of the file", got.Code, got.Body)
			}
		})
	}
}

// What the scan does not list has no address: not the ground beside the
// folder, not a link to it, not a dot folder, not what the folder ignores.
func TestNoRouteServesWhatTheFolderDoesNotList(t *testing.T) {
	const secret = "SENTINEL"
	parent := t.TempDir()
	for _, rel := range []string{
		"secret.md", "secret.txt", "vault/.git/config", "vault/.obsidian/app.json", "vault/.hidden.md", "vault/Private/secret.md",
		"vault/drafts/plan.md", "vault/node_modules/pkg/README.md", "vault/env/lib/README.md",
	} {
		write(t, parent, rel, secret)
	}
	root := filepath.Join(parent, "vault")
	write(t, root, ".gitignore", "drafts/\n")
	write(t, root, "env/pyvenv.cfg", "home = /usr/bin\n")
	write(t, root, "Notes/real.md", "[plan](../drafts/plan.md) [pkg](../node_modules/pkg/README.md) [env](../env/lib/README.md) [kept](other.md)\n")
	write(t, root, "Notes/other.md", "words\n")
	for link, target := range map[string]string{
		"escape.txt": filepath.Join(parent, "secret.txt"), "link.md": filepath.Join(parent, "secret.md"), "up": parent, "linked": "Private",
	} {
		if err := os.Symlink(target, filepath.Join(root, link)); err != nil {
			t.Fatal(err)
		}
	}
	h := open(t, root, nil)
	for _, rel := range []string{
		".git/config", ".obsidian/app.json", ".hidden.md", ".gitignore", "escape.txt", "link.md", "up/secret.txt", "linked/secret.md",
		"drafts/plan.md", "node_modules/pkg/README.md", "env/lib/README.md", "Notes", "Notes/real.md/child",
		"%2e%2e%2fsecret.txt", "%2e%2e%2f%2e%2e%2fsecret.txt", "..%2fsecret.md", "Notes%2f..%2f..%2fsecret.md", "%2fetc%2fpasswd", "a%00.md",
	} {
		for _, route := range []string{"/notes/", "/raw/", "/embed/", "/preview/", "/freshness/", "/folders/"} {
			if route == "/folders/" && strings.HasPrefix(rel, "Notes") && !strings.Contains(rel, "%") {
				continue
			}
			if got := serve(t, h, route+rel); got.Code != http.StatusNotFound && got.Code != http.StatusBadRequest || strings.Contains(got.Body.String(), secret) {
				t.Errorf("GET %s%s = %d %.80q, want it refused with nothing of the file", route, rel, got.Code, got.Body)
			}
		}
	}
	holds(t, "links into ground the folder ignores", page(t, h, "/notes/Notes/real.md"), `<p>plan pkg env <a href="/notes/Notes/other.md">kept</a></p>`)
}

// Markdown the rules leave out of the library still reads as a document.
func TestMarkdownOutsideTheLibraryIsShownAsADocument(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{
		"Writing/README.md": "---\nreviewer: someone\n---\n# Maintainer notes\n\n- an item\n\n[the guide](guide.md) ![d](d.png)\n\n<script>alert(1)</script>\n",
		"Writing/guide.md":  "words\n",
		"Writing/d.png":     "\x89PNG",
		"Other/README.md":   strings.Repeat("x", render.MaxSourceBytes+1),
	}), rules(t))
	body := page(t, h, "/notes/Writing/README.md", inEnglish)
	holds(t, "the document", body, "outside the vault&#39;s index and checks", `>Maintainer notes</h2>`, "<li>an item</li>", `<a href="/notes/Writing/guide.md">the guide</a>`, `src="/raw/Writing/d.png"`, `href="/raw/Writing/README.md"`)
	lacks(t, "the document", body, "reviewer: someone", "<script>alert", `class="chroma"`)
	over := page(t, h, "/notes/Other/README.md", inEnglish)
	holds(t, "one over the size read", over, "This document is 1.0 MiB")
	lacks(t, "one over the size read", over, `href="/health?page=all#`)
}

func TestRawKeepsReadingTheFolderThatWasOpened(t *testing.T) {
	root := filepath.Join(t.TempDir(), "vault")
	write(t, root, "plain.txt", "0123456789")
	h := open(t, root, nil)
	if err := os.Rename(root, root+".old"); err != nil {
		t.Fatal(err)
	}
	write(t, root, "plain.txt", "somewhere else")
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/raw/plain.txt", http.NoBody)
	request.Header.Set("Range", "bytes=2-5")
	got := httptest.NewRecorder()
	h.ServeHTTP(got, request)
	if got.Code != http.StatusPartialContent || got.Body.String() != "2345" {
		t.Errorf("bytes 2-5 = %d %q, want 206 and those of the folder that was opened", got.Code, got.Body)
	}
}
