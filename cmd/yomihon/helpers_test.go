package main

import (
	"bytes"
	"context"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil { // #nosec G703 -- a path under the caller's own temporary folder
		t.Fatal(err)
	}
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		writeFile(t, root, rel, content)
	}
}

// fixtureRules is the rules file internal/schema's own tests read.
func fixtureRules(t *testing.T) string {
	t.Helper()
	rules, err := os.ReadFile(filepath.Join("..", "..", "internal", "schema", "testdata", "vault", filepath.FromSlash(schema.ContractRelPath)))
	if err != nil {
		t.Fatal(err)
	}
	return string(rules)
}

// newReadingSite opens the folder and composes its site as serving does.
func newReadingSite(ctx context.Context, root string, configDir confdir.ConfigDir, log *slog.Logger) (*readingSite, error) {
	source, err := vault.Open(root)
	if err != nil {
		return nil, err
	}
	return composeReadingSite(ctx, source, configDir, log, nil)
}

func openReadingSite(t *testing.T, root string, configDir confdir.ConfigDir, log *slog.Logger) *readingSite {
	t.Helper()
	site, err := newReadingSite(t.Context(), root, configDir, log)
	if err != nil {
		t.Fatalf("newReadingSite: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := site.close(); closeErr != nil {
			t.Errorf("readingSite.close() error = %v", closeErr)
		}
	})
	return site
}

func siteOver(t *testing.T, root string) *readingSite {
	t.Helper()
	return openReadingSite(t, root, confdir.At(t.TempDir()), slog.New(slog.DiscardHandler))
}

func siteOf(t *testing.T, files map[string]string) *readingSite {
	t.Helper()
	root := t.TempDir()
	writeFiles(t, root, files)
	return siteOver(t, root)
}

// governedFiles is a small folder with one of each thing the modes list.
func governedFiles(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		schema.ContractRelPath:           fixtureRules(t),
		"Maps/study.md":                  "---\ntype: study-path\n---\n\n# Study Path\n\n## Part One\n\n- [[alpha]]\n",
		"Maps/reading.md":                "---\ntype: topic-map\n---\n\n# Reading Map\n\n## Branch\n\n- [[alpha]]\n",
		"Concepts/alpha.md":              "---\ntype: concept\n---\n\n# Alpha\n",
		"Concepts/beta.md":               "---\ntype: concept\n---\n\n# Beta\n",
		"Diary/2026-07-10.md":            "# A journal entry\n",
		"System/reports/2026-09-02.md":   "# Written report\n",
		"System/reports/2026-09-03.html": "<p>briefing</p>\n",
	}
}

func siteRequest(t *testing.T, method, target string, body io.Reader) *http.Request {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, target, body)
	req.Host = "127.0.0.1:9610"
	return req
}

func serve(handler http.Handler, req *http.Request) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder
}

// pageAt asks for a page in English and answers its status and text.
func pageAt(t *testing.T, site http.Handler, target string) (code int, page string) {
	t.Helper()
	req := siteRequest(t, http.MethodGet, target, http.NoBody)
	req.Header.Set("Cookie", wording.CookieName+"="+string(wording.En))
	answer := serve(site, req)
	return answer.Code, answer.Body.String()
}

// readingPage is a page that has to be there, in English.
func readingPage(t *testing.T, site http.Handler, target string) string {
	t.Helper()
	code, page := pageAt(t, site, target)
	if code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200", target, code)
	}
	return page
}

var htmlTag = regexp.MustCompile(`<[^>]*>`)

// words is the text of a page without its markup.
func words(markup string) string {
	return strings.Join(strings.Fields(html.UnescapeString(htmlTag.ReplaceAllString(markup, ""))), " ")
}

// homeBlock is one block of Home.
func homeBlock(t *testing.T, page, mode string) string {
	t.Helper()
	_, rest, found := strings.Cut(page, `data-home-block="`+mode+`"`)
	block, _, closed := strings.Cut(rest, "</section>")
	if !found || !closed {
		t.Fatalf("Home carries no whole %s block", mode)
	}
	return block
}

// lockedBuffer collects what several goroutines write.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
