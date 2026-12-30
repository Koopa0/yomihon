package mark_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/origin"
	"github.com/koopa0/yomihon/internal/wording"
)

// server is the routes over one computer's copy of a vault.
type server struct {
	*computer

	handler http.Handler
}

func newServer(t *testing.T, places mark.Places) *server {
	t.Helper()
	c := newComputer(t)
	store, marks := c.open()
	mux := http.NewServeMux()
	mark.NewHandler(store, marks, places, marksLog(c)).Register(mux)
	return &server{computer: c, handler: mux}
}

func (s *server) sendAs(contentType, method, target, body string) *httptest.ResponseRecorder {
	s.t.Helper()
	request := httptest.NewRequestWithContext(s.t.Context(), method, target, strings.NewReader(body))
	request.Header.Set("Content-Type", contentType)
	response := httptest.NewRecorder()
	s.handler.ServeHTTP(response, request)
	return response
}

func (s *server) send(method, target, body string) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.sendAs("application/json", method, target, body)
}

// want sends one request and asks for its status.
func (s *server) want(status int, method, target, body string) *httptest.ResponseRecorder {
	s.t.Helper()
	response := s.send(method, target, body)
	if response.Code != status {
		s.t.Fatalf("%s %s %s = %d %s, want %d", method, target, body, response.Code, response.Body, status)
	}
	return response
}

func decoded[T any](t *testing.T, response *httptest.ResponseRecorder) (got T) {
	t.Helper()
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatalf("the answer %q: %v", response.Body, err)
	}
	return got
}

// answer is what the routes answer of one mark, or of a refusal.
type answer struct {
	machinemarks.Mark

	Placement, Seen, Note, Reason string
}

// refusedFor sends a request that is refused with 409 or 422, and answers why.
func (s *server) refusedFor(status int, reason, method, target, body string) answer {
	s.t.Helper()
	response := s.want(status, method, target, body)
	if reason == "" {
		if words := strings.TrimSpace(response.Body.String()); words != wording.MarkNotKept.In(origin.Language(httptest.NewRequestWithContext(s.t.Context(), method, target, http.NoBody))) {
			s.t.Errorf("%s %s says %q, want the sentence for a mark that is not kept", method, body, words)
		}
		return answer{}
	}
	got := decoded[answer](s.t, response)
	if got.Reason != reason {
		s.t.Errorf("%s %s is refused as %q, want %q", method, body, got.Reason, reason)
	}
	return got
}

// drawnNotes is notes that a page draws marks beside.
type drawnNotes struct{ notes }

func (drawnNotes) Note(_ context.Context, m *machinemarks.Mark, placement string, _ wording.Lang) string {
	return placement + ": " + m.Body
}

func post(fields string) string { return `{"path":"` + aNote + `",` + fields + `}` }

func seen(a answer, fields string) string { return `{"seen":"` + a.Seen + `"` + fields + `}` } //nolint:gocritic // hugeParam: a test helper

// A mark of each kind is made and answered with where it stands and what names
// its value. The same send again, and the same act again, is the mark that is
// there.
func TestPostKeepsAMarkOnce(t *testing.T) {
	t.Parallel()
	held := notes{aNote: "the words of the note, and the words again"}
	s := newServer(t, drawnNotes{held})
	made := decoded[answer](t, s.want(http.StatusCreated, http.MethodPost, mark.MarkPath, post(`"id":"`+markID(1)+`","kind":"thought","anchor":"section-one","body":"mine"`)))
	if made.ID != markID(1) || made.Seen == "" || made.Placement != "section" || made.Note != "section: mine" || made.Identity != anIdentity ||
		time.Since(made.At).Abs() > time.Minute || !made.At.Equal(made.At.Truncate(time.Millisecond)) {
		t.Errorf("a thought is answered %+v", made)
	}
	highlight := post(`"kind":"highlight","quote":"words of the note","before":"the ","after":","`)
	first := decoded[answer](t, s.want(http.StatusCreated, http.MethodPost, mark.MarkPath, highlight))
	if again := decoded[answer](t, s.want(http.StatusOK, http.MethodPost, mark.MarkPath, highlight)); again.ID != first.ID || first.Placement != "found" || first.ID == "" {
		t.Errorf("the same highlight twice is %+v and %+v, want one mark, found", first, again)
	}
	// Sent again after the note has gone, the thought is still the answer.
	delete(held, aNote)
	s.want(http.StatusUnprocessableEntity, http.MethodPost, mark.MarkPath, highlight)
	held[aNote] = "other words"
	s.want(http.StatusOK, http.MethodPost, mark.MarkPath, post(`"id":"`+markID(1)+`","kind":"thought","anchor":"section-one","body":"mine"`))
	if got := decoded[answer](t, s.want(http.StatusOK, http.MethodGet, mark.MarkPath+"/"+first.ID, "")); got.Placement != "changed" {
		t.Errorf("a highlight whose words are gone is placed as %q, want changed", got.Placement)
	}
}

// The page closes while it is making a thought: the last words go in a send of
// their own under the same id, and are kept whichever of the two is there first,
// also where the note has changed since. No other send of that id changes it.
func TestTheLastWordsOfAThoughtBeingMadeAreKept(t *testing.T) {
	t.Parallel()
	const first, last = `"body":"half a wo","edit":{"id":"sitting","seq":1}`, `"body":"half a word","edit":{"id":"sitting","seq":2}`
	for _, order := range [][]string{{first, last}, {last, first}, {first, last, first}} {
		held := notes{aNote: "the words of the note"}
		s := newServer(t, held)
		send := func(status int, fields string) answer {
			return decoded[answer](t, s.want(status, http.MethodPost, mark.MarkPath, post(`"id":"`+markID(1)+`","kind":"thought","quote":"words of the note",`+fields)))
		}
		made := send(http.StatusCreated, order[0])
		held[aNote] = "other words"
		for _, fields := range order[1:] {
			if got := send(http.StatusOK, fields); got.Body != "half a word" || !got.At.Equal(made.At) {
				t.Errorf("sent as %q, the last answer is %+v; want the last words on the thought made at %v", order, got, made.At)
			}
		}
		s.wantShown("half a word")
		// The page goes on from there, and another page's send is not of its edit.
		if got := send(http.StatusOK, `"body":"another's","edit":{"id":"another","seq":9}`); got.Body != "half a word" {
			t.Errorf("a send of another edit is answered %q, want what is there", got.Body)
		}
		now := decoded[answer](t, s.want(http.StatusOK, http.MethodPatch, mark.MarkPath+"/"+markID(1), seen(made, `,"body":"half a word more","edit":{"id":"sitting","seq":3}`)))
		s.want(http.StatusOK, http.MethodDelete, mark.MarkPath+"/"+markID(1), seen(now, `,"edit":{"id":"sitting","seq":4}`))
		if got := send(http.StatusOK, `"body":"late","edit":{"id":"sitting","seq":5}`); !got.Deleted {
			t.Errorf("a send after the deletion is answered %+v, want the mark deleted", got)
		}
	}
}

func TestPostRefusesWhatItWillNotKeep(t *testing.T) {
	t.Parallel()
	s := newServer(t, notes{aNote: "the words of the note, and the words again"})
	s.refusedFor(http.StatusUnprocessableEntity, "", http.MethodPost, mark.MarkPath, `{"path":"gone.md","kind":"question"}`)
	s.refusedFor(http.StatusUnprocessableEntity, "", http.MethodPost, mark.MarkPath, post(`"kind":"question","anchor":"no-such-section"`))
	s.refusedFor(http.StatusUnprocessableEntity, "", http.MethodPost, mark.MarkPath, post(`"kind":"thought"`))
	s.refusedFor(http.StatusUnprocessableEntity, "", http.MethodPost, mark.MarkPath, post(`"kind":"question","id":"short"`))
	s.refusedFor(http.StatusUnprocessableEntity, "place", http.MethodPost, mark.MarkPath, post(`"kind":"highlight","quote":"the words"`))
	s.refusedFor(http.StatusUnprocessableEntity, "place", http.MethodPost, mark.MarkPath, post(`"kind":"highlight","quote":"never written"`))
	s.want(http.StatusBadRequest, http.MethodPost, mark.MarkPath, post(`"kind":"question","colour":"blue"`))
	s.want(http.StatusRequestEntityTooLarge, http.MethodPost, mark.MarkPath, post(`"kind":"question"`)+strings.Repeat(" ", 1<<20))
	if got := s.sendAs("text/plain", http.MethodPost, mark.MarkPath, post(`"kind":"question"`)); got.Code != http.StatusUnsupportedMediaType {
		t.Errorf("a body that is not sent as JSON = %d, want 415", got.Code)
	}
	if made := len(tree(t, s.root)) + len(tree(t, s.config)); made > 0 {
		t.Errorf("the refusals made %d files and folders", made)
	}
	if os.Geteuid() != 0 && runtime.GOOS != "windows" {
		if err := os.MkdirAll(s.marksFolder(), 0o700); err != nil {
			t.Fatal(err)
		}
		chmod(t, s.marksFolder(), 0o500)
		s.refusedFor(http.StatusUnprocessableEntity, "", http.MethodPost, mark.MarkPath, post(`"kind":"question"`))
	}
}

func TestAMarkIsChangedDeletedAndPutBack(t *testing.T) {
	t.Parallel()
	s := newServer(t, notes{aNote: "the words of the note"})
	made := decoded[answer](t, s.want(http.StatusCreated, http.MethodPost, mark.MarkPath, post(`"kind":"question","body":"why?"`)))
	target := mark.MarkPath + "/" + made.ID
	patch := func(on answer, fields string) answer {
		return decoded[answer](t, s.want(http.StatusOK, http.MethodPatch, target, seen(on, fields)))
	}
	reworded := patch(made, `,"body":"why so?"`)
	resolved := patch(reworded, `,"resolved":true`)
	if again := patch(resolved, `,"resolved":true`); resolved.Resolved.IsZero() || !again.Resolved.Equal(resolved.Resolved) || again.Seen != resolved.Seen {
		t.Errorf("resolved twice the question is %+v and then %+v, want no change", resolved, again)
	}
	reopened := patch(resolved, `,"resolved":false`)
	turned := patch(reopened, `,"kind":"thought"`)
	if turned.Kind != machinemarks.Thought || turned.Body != "why so?" || !turned.Resolved.IsZero() || turned.Placement != "section" {
		t.Errorf("after the changes the mark is %+v", turned)
	}
	s.refusedFor(http.StatusUnprocessableEntity, "", http.MethodPatch, target, seen(turned, ``))
	s.refusedFor(http.StatusUnprocessableEntity, "", http.MethodPatch, target, seen(turned, `,"resolved":true`))
	s.refusedFor(http.StatusUnprocessableEntity, "", http.MethodPatch, target, seen(turned, `,"body":""`))

	deleted := decoded[answer](t, s.want(http.StatusOK, http.MethodDelete, target, seen(turned, "")))
	if !deleted.Deleted || deleted.Body != "why so?" || deleted.Note != "" {
		t.Errorf("a deletion answers %+v, want the mark with its words", deleted)
	}
	if got := decoded[answer](t, s.want(http.StatusOK, http.MethodGet, target, "")); !got.Deleted || got.Seen != deleted.Seen {
		t.Errorf("GET of a deleted mark = %+v, want it deleted", got)
	}
	s.refusedFor(http.StatusConflict, "gone", http.MethodPatch, target, seen(deleted, `,"body":"x"`))
	s.refusedFor(http.StatusConflict, "gone", http.MethodDelete, target, seen(deleted, ""))
	back := decoded[answer](t, s.want(http.StatusOK, http.MethodPut, target, seen(deleted, "")))
	if back.Deleted || back.Body != "why so?" {
		t.Errorf("put back, the mark is %+v", back)
	}
	// Deleted again elsewhere: the first undo takes back its own deletion only.
	s.want(http.StatusOK, http.MethodDelete, target, seen(back, ""))
	s.refusedFor(http.StatusConflict, "gone", http.MethodPut, target, seen(deleted, ""))
	for _, id := range []string{markID(9), "not-an-id"} {
		s.want(http.StatusNotFound, http.MethodGet, mark.MarkPath+"/"+id, "")
		s.want(http.StatusNotFound, http.MethodDelete, mark.MarkPath+"/"+id, seen(made, ""))
	}
}

// The reasons a page tells apart. One told that it is stale may write on top of
// what it was told.
func TestAChangeOnAnOldValueIsRefusedWithWhatIsThere(t *testing.T) {
	t.Parallel()
	s := newServer(t, notes{aNote: ""})
	made := decoded[answer](t, s.want(http.StatusCreated, http.MethodPost, mark.MarkPath, post(`"kind":"thought","body":"first"`)))
	target := mark.MarkPath + "/" + made.ID
	theirs := decoded[answer](t, s.want(http.StatusOK, http.MethodPatch, target, seen(made, `,"body":"the other tab's"`)))
	s.want(http.StatusBadRequest, http.MethodPatch, target, `{"body":"mine"}`)
	refusal := s.refusedFor(http.StatusConflict, "stale", http.MethodPatch, target, seen(made, `,"body":"mine"`))
	if refusal.Seen != theirs.Seen {
		t.Errorf("the refusal names %q, want %q", refusal.Seen, theirs.Seen)
	}
	mine := decoded[answer](t, s.want(http.StatusOK, http.MethodPatch, target, seen(refusal, `,"body":"mine"`)))
	s.want(http.StatusOK, http.MethodPatch, target, seen(mine, `,"body":"mine, long","edit":{"id":"sitting","seq":2}`))
	s.refusedFor(http.StatusConflict, "superseded", http.MethodPatch, target, seen(mine, `,"body":"mine, lo","edit":{"id":"sitting","seq":1}`))
	s.wantShown("mine, long")
}
