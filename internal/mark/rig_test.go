package mark_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/mark/sealedline"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

const (
	anIdentity = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	aNote      = "Notes/source.md"
	otherNote  = "Notes/other.md"
	aText      = "In Japanese, the topic particle marks what the sentence is about. A second sentence follows. The topic particle again."
)

// fields is a request body, sent as JSON.
type fields map[string]any

// rig is the routes over an empty vault that holds two notes, each with one
// section, "section-one".
type rig struct {
	t          *testing.T
	root, conf string
	notes      map[string]bool
	store      *mark.Store
	vaultMarks *mark.VaultMarks
	mux        *http.ServeMux
	onReading  func()
}

func newRig(t *testing.T) *rig {
	t.Helper()
	_, root, err := vault.ResolveRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, root: root, conf: t.TempDir(), notes: map[string]bool{aNote: true, otherNote: true}, mux: http.NewServeMux()}
	r.store, r.vaultMarks = openMarks(t, r.root, r.conf, slog.New(slog.DiscardHandler))
	mark.NewHandler(r.store, r.vaultMarks, r, slog.New(slog.DiscardHandler)).Register(r.mux)
	return r
}

// openMarks opens what is kept in conf and in the vault at root, as one run of
// yomihon does.
func openMarks(t *testing.T, root, conf string, log *slog.Logger) (*mark.Store, *mark.VaultMarks) {
	t.Helper()
	reader, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reader.Close() }) //nolint:errcheck // the test is over
	store, err := mark.Open(confdir.At(conf), reader.Name())
	if err != nil {
		t.Fatal(err)
	}
	kept := mark.OpenVaultMarks(store, reader, log)
	t.Cleanup(func() { _ = kept.Close() }) //nolint:errcheck // the test is over
	return store, kept
}

func (r *rig) HasPlace(rel, anchor string) bool {
	return r.notes[rel] && (anchor == "" || anchor == "section-one")
}

func (r *rig) Reading(rel string, _ wording.Lang) (mark.Page, bool) {
	if r.onReading != nil {
		r.onReading()
	}
	return mark.Page{Text: aText, Identity: anIdentity}, r.notes[rel]
}

func (r *rig) Note(_ context.Context, m *machinemarks.Mark, placement string, lang wording.Lang) string {
	return string(m.Kind) + " " + placement + " " + lang.Tag()
}

// answer is every JSON answer of the mark routes, a refusal's too.
type answer struct {
	machinemarks.Mark

	Placement string            `json:"placement"`
	Note      string            `json:"note"`
	Reason    string            `json:"reason"`
	Seen      machinemarks.Seen `json:"seen"`
}

// do sends body, a string as it is and anything else as JSON, and wants status.
func (r *rig) do(status int, method, target string, body any) *httptest.ResponseRecorder {
	r.t.Helper()
	sent, raw := body.(string)
	if !raw && body != nil {
		sent = asJSON(r.t, body)
	}
	request := httptest.NewRequestWithContext(r.t.Context(), method, target, strings.NewReader(sent))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept-Language", "en")
	response := httptest.NewRecorder()
	r.mux.ServeHTTP(response, request)
	if response.Code != status {
		r.t.Fatalf("%s %s %s = %d %q, want %d", method, target, sent, response.Code, response.Body, status)
	}
	return response
}

// mark is do for a route that answers with a mark or a reason.
func (r *rig) mark(status int, method, target string, body any) answer {
	r.t.Helper()
	return decoded[answer](r.t, r.do(status, method, target, body))
}

func (r *rig) thought(words string) answer {
	r.t.Helper()
	return r.mark(http.StatusCreated, http.MethodPost, "/mark", fields{"kind": "thought", "path": aNote, "anchor": "section-one", "body": words})
}

func (r *rig) read(id string) answer {
	r.t.Helper()
	return r.mark(http.StatusOK, http.MethodGet, "/mark/"+id, nil)
}

// machineFiles are the files of marks in the vault, by path.
func (r *rig) machineFiles() map[string]string {
	r.t.Helper()
	files, err := filepath.Glob(filepath.Join(r.root, "reader-notes", ".yomihon", "marks", "*.jsonl"))
	if err != nil {
		r.t.Fatal(err)
	}
	held := map[string]string{}
	for _, file := range files {
		held[file] = contents(r.t, file)
	}
	return held
}

func (r *rig) lines() []string {
	r.t.Helper()
	var lines []string
	for _, data := range r.machineFiles() {
		lines = append(lines, strings.Split(strings.TrimSpace(data), "\n")...)
	}
	return lines
}

// fillTo leaves n thoughts in the vault at root, as another computer's file.
func fillTo(t *testing.T, root string, n int) {
	t.Helper()
	var file strings.Builder
	for i := range n {
		line, err := sealedline.Seal(map[string]any{
			"fmt": 1, "m": "fedcba98", "s": "76543210", "rev": i + 1, "t": 1,
			"mark": machinemarks.Mark{ID: markID(1<<16 + i), Kind: machinemarks.Thought, Path: aNote, Body: "one of many", At: time.UnixMilli(1).UTC()},
		})
		if err != nil {
			t.Fatal(err)
		}
		file.Write(line)
		file.WriteByte('\n')
	}
	writeFile(t, filepath.Join(root, "reader-notes", ".yomihon", "marks", "fedcba98.jsonl"), file.String())
}

func markID(n int) string { return fmt.Sprintf("%032x", n) }

func asJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func decoded[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil {
		t.Fatalf("the answer %q is not what was expected: %v", response.Body, err)
	}
	return out
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil { // #nosec G703 -- a test's own path under t.TempDir
		t.Fatal(err)
	}
}

// contents is what path holds, and nothing where there is no file.
func contents(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path) // #nosec G304 -- a file under a directory this test made
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return string(data)
}

// tree is everything below dir, with what each file holds. Locks are left out:
// taking one is no change.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	held := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case !d.Type().IsRegular():
			held[p] = d.Type().String()
		case filepath.Ext(p) != ".lock":
			held[p] = contents(t, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return held
}
