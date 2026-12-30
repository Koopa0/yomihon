package note_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"

	"github.com/koopa0/yomihon/internal/note"
	"github.com/koopa0/yomihon/internal/origin"
	"github.com/koopa0/yomihon/internal/wording"
)

func TestARefusedRequestIsAPageAndARouteKeepsItsOwnAnswers(t *testing.T) {
	mux := http.NewServeMux()
	reader := note.New(sources(t, writeNotes(t, map[string]string{"a.md": "words\n"}), nil))
	reader.Register(mux)
	mux.HandleFunc("GET /own/{path...}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", "PATCH")
		http.Error(w, r.PathValue("path"), http.StatusMethodNotAllowed)
	})
	h := origin.Protect(reader.LocalizedRouter(mux))
	ask := func(method, target string) *httptest.ResponseRecorder {
		request := httptest.NewRequestWithContext(t.Context(), method, target, http.NoBody)
		request.Header.Set("Cookie", wording.CookieName+"=en")
		got := httptest.NewRecorder()
		h.ServeHTTP(got, request)
		return got
	}
	got := ask(http.MethodPost, "/notes/a.md")
	if got.Code != http.StatusMethodNotAllowed || got.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("POST /notes/a.md = %d, Allow %q; want 405, and what the address takes", got.Code, got.Header().Get("Allow"))
	}
	holds(t, "the refusal", got.Body.String(), wording.RequestMethodRefusedTitle.In(inEnglish), "<html")
	if got := ask(http.MethodGet, "/own/a%20b"); got.Code != http.StatusMethodNotAllowed || got.Header().Get("Allow") != "PATCH" || got.Body.String() != "a b\n" {
		t.Errorf("a route's own refusal = %d %v %q, want it as the route wrote it", got.Code, got.Header(), got.Body)
	}
	if got := ask(http.MethodGet, "/own"); got.Code != http.StatusTemporaryRedirect || got.Header().Get("Location") != "/own/" {
		t.Errorf("GET /own = %d %v, want the router's redirect", got.Code, got.Header())
	}

	denied := httptest.NewRecorder()
	reader.CrossOriginDenied(denied, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mark", http.NoBody))
	if denied.Code != http.StatusForbidden || !strings.Contains(denied.Body.String(), wording.RequestOriginRefusedTitle.In(wording.ZhHant)) {
		t.Errorf("a request from another site = %d, want 403 and a page that says so", denied.Code)
	}
}

// goneReader is a connection the browser closed.
type goneReader struct{ http.ResponseWriter }

func (goneReader) Write([]byte) (int, error) { return 0, fmt.Errorf("write tcp: %w", syscall.EPIPE) }

// The log is for what the owner can mend: not for an address nobody wrote, nor
// for a reader who left, but for a file that is there and cannot be read.
func TestTheLogHoldsOnlyFaults(t *testing.T) {
	root := writeNotes(t, map[string]string{"locked.md": "words\n"})
	logging := func() (http.Handler, *bytes.Buffer) {
		from := sources(t, root, nil)
		var logged bytes.Buffer
		from.Log = slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug}))
		return handlerOf(from), &logged
	}
	h, logged := logging()
	for _, rel := range []string{"missing.md", strings.Repeat("x", 10000) + ".md", "missing%3Cprivate%3E.md"} {
		if got := serve(t, h, "/notes/"+rel).Code; got != http.StatusNotFound || logged.Len() != 0 {
			t.Errorf("GET /notes/%.30s = %d and logs %q, want 404 and nothing", rel, got, logged)
		}
	}
	h.ServeHTTP(goneReader{httptest.NewRecorder()}, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/notes/missing.md", http.NoBody))
	if got := logged.String(); !strings.Contains(got, "level=DEBUG") || strings.Contains(got, "level=ERROR") {
		t.Errorf("a reader who left is logged as %q, want a line at DEBUG", got)
	}

	lock(t, root, "locked.md")
	h, logged = logging()
	serve(t, h, "/notes/locked.md")
	holds(t, "the log", logged.String(), "level=WARN", "locked.md")
}
