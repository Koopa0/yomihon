package note_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/note"
	"github.com/koopa0/yomihon/internal/origin"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/schema/schematest"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

// writeNotes makes a folder holding files, keyed by their paths in it.
func writeNotes(tb testing.TB, files map[string]string) string {
	tb.Helper()
	root := tb.TempDir()
	for rel, content := range files {
		write(tb, root, rel, content)
	}
	return root
}

func write(tb testing.TB, root, rel, content string) {
	tb.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil { // #nosec G703 -- a file under a test's own folder
		tb.Fatal(err)
	}
}

// rulesFolder writes the shared rules file, with each odd argument replaced by
// the one after it, into a folder of its own.
func rulesFolder(t *testing.T, replace ...string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "schema", "testdata", "vault", filepath.FromSlash(schema.ContractRelPath)))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for pair := range slices.Chunk(replace, 2) {
		if strings.Count(text, pair[0]) != 1 {
			t.Fatalf("the shared rules file does not hold %q once", pair[0])
		}
		text = strings.Replace(text, pair[0], pair[1], 1)
	}
	dir := t.TempDir()
	write(t, dir, schema.ContractRelPath, text)
	return dir
}

// rulesText is what the rules file of a folder says.
func rulesText(t *testing.T, folder string) string {
	t.Helper()
	return readFile(t, filepath.Join(folder, filepath.FromSlash(schema.ContractRelPath)))
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name) // #nosec G304 -- a file a test made
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// rules is the shared rules file loaded, with the replacements rulesFolder takes.
func rules(t *testing.T, replace ...string) *schema.Contract {
	t.Helper()
	return schematest.Load(t, rulesFolder(t, replace...))
}

// noMark is a reader who kept no place.
func noMark() (mark.Bookmark, bool) { return mark.Bookmark{}, false }

func openVault(tb testing.TB, root string) *vault.Reader {
	tb.Helper()
	source, err := vault.Open(root)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() {
		if err := source.Close(); err != nil {
			tb.Error(err)
		}
	})
	return source
}

// scan reads the folder once, under contract or under no rules file.
func scan(tb testing.TB, source *vault.Reader, contract *schema.Contract) *snapshot.Store {
	tb.Helper()
	if contract == nil {
		return scanGoverned(tb, source, nil, schema.Ungoverned())
	}
	return scanGoverned(tb, source, contract, contract.Governance())
}

func scanGoverned(tb testing.TB, source *vault.Reader, contract *schema.Contract, governance schema.Governance) *snapshot.Store {
	tb.Helper()
	store, err := snapshot.New(tb.Context(), source, slog.New(slog.DiscardHandler), contract, governance, nil)
	if err != nil {
		tb.Fatal(err)
	}
	return store
}

// sources is what the pages of root are built from. A nil contract is a folder
// with no rules file.
func sources(t *testing.T, root string, contract *schema.Contract) *note.Sources {
	t.Helper()
	source := openVault(t, root)
	return &note.Sources{
		Source: source, Contract: contract, VaultName: vault.FolderName(source.Name()),
		Authority: func() schema.Authority {
			if contract == nil {
				return schema.CaptureAuthority(nil, schema.Ungoverned())
			}
			return schema.CaptureAuthority(contract, contract.Governance())
		},
		Snapshot: scan(t, source, contract).Current,
		Bookmark: noMark,
		Log:      slog.New(slog.DiscardHandler),
	}
}

// handlerOf registers the reading routes behind the response headers the
// program sends.
func handlerOf(from *note.Sources) http.Handler {
	mux := http.NewServeMux()
	note.New(from).Register(mux)
	return origin.Protect(mux)
}

// opaqueWriter hides the response's way to its own policy, as a wrapper added
// between the program and these routes one day might.
type opaqueWriter struct{ http.ResponseWriter }

// unconfined is the routes of from where no policy can be set on a response.
func unconfined(from *note.Sources) http.Handler {
	mux := http.NewServeMux()
	note.New(from).Register(mux)
	return origin.Protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { mux.ServeHTTP(opaqueWriter{w}, r) }))
}

func open(t *testing.T, root string, contract *schema.Contract) http.Handler {
	t.Helper()
	return handlerOf(sources(t, root, contract))
}

// keepingMarks gives from a reader who keeps marks in the vault, with their
// ledger under configDir, and registers the routes that change them.
func keepingMarks(t *testing.T, from *note.Sources, configDir string) (http.Handler, *mark.VaultMarks) {
	t.Helper()
	store, err := mark.Open(confdir.At(configDir), from.Source.Name())
	if err != nil {
		t.Fatal(err)
	}
	kept := mark.OpenVaultMarks(store, from.Source, from.Log)
	t.Cleanup(func() {
		if err := kept.Close(); err != nil {
			t.Error(err)
		}
	})
	from.Marks, from.Kept = kept.All, kept
	handler := note.New(from)
	mux := http.NewServeMux()
	handler.Register(mux)
	mark.NewHandler(store, kept, handler, from.Log).Register(mux)
	return origin.Protect(mux), kept
}

// serve asks for target, in lang when one is given.
func serve(t *testing.T, h http.Handler, target string, lang ...wording.Lang) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, http.NoBody)
	if len(lang) > 0 {
		request.Header.Set("Cookie", wording.CookieName+"="+string(lang[0]))
	}
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, request)
	return recorder
}

// page is the page at target, which has to be there.
func page(t *testing.T, h http.Handler, target string, lang ...wording.Lang) string {
	t.Helper()
	got := serve(t, h, target, lang...)
	if got.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200: %.200q", target, got.Code, got.Body)
	}
	return got.Body.String()
}

// sendJSON posts, patches or deletes with body, and fails on a refusal.
func sendJSON(t *testing.T, h http.Handler, method, target, body string, answer any) {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, request)
	if recorder.Code >= http.StatusBadRequest {
		t.Fatalf("%s %s %s = %d %s", method, target, body, recorder.Code, recorder.Body)
	}
	if answer != nil {
		if err := json.Unmarshal(recorder.Body.Bytes(), answer); err != nil {
			t.Fatal(err)
		}
	}
}

// between is the part of text from the first from to the next to.
func between(t *testing.T, text, from, to string) string {
	t.Helper()
	at := strings.Index(text, from)
	if at < 0 {
		t.Fatalf("no %q in %s", from, text)
	}
	part, _, ok := strings.Cut(text[at:], to)
	if !ok {
		t.Fatalf("no %q after %q in %s", to, from, text)
	}
	return part
}

func holds(t *testing.T, where, text string, want ...string) {
	t.Helper()
	shown := text
	if len(shown) > 4000 {
		shown = "(a whole page)"
	}
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("%s does not hold %q:\n%s", where, w, shown)
		}
	}
}

func lacks(t *testing.T, where, text string, unwanted ...string) {
	t.Helper()
	for _, u := range unwanted {
		if strings.Contains(text, u) {
			t.Errorf("%s holds %q", where, u)
		}
	}
}

// lock takes every permission off rel until the test ends, and skips the test
// for a user no mode stops.
func lock(t *testing.T, root, rel string) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a file's mode does not stop this user")
	}
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.Chmod(full, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(full, 0o700); err != nil { // #nosec G302 -- so the folder can be removed
			t.Error(err)
		}
	})
}
