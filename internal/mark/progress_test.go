package mark_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark"
)

func aPlace() *mark.Bookmark {
	return &mark.Bookmark{RelPath: aNote, Anchor: "section-one", Offset: 420, Identity: anIdentity, At: time.Date(2026, 9, 17, 10, 0, 0, 0, time.UTC)}
}

func progressPath(s *mark.Store) string { return filepath.Join(s.Dir(), "progress.json") }

func finishedNotes(t *testing.T, s *mark.Store) (names []string) {
	t.Helper()
	held, err := s.FinishedNotes()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range held {
		names = append(names, f.RelPath)
	}
	return names
}

// The bookmark and the finished notes are in one file, and neither replaces the
// other. What is already so writes nothing.
func TestTheBookmarkAndTheFinishedNotesAreKept(t *testing.T) {
	t.Parallel()
	c := newComputer(t)
	store, _ := c.open()
	if _, had, err := store.ClearBookmark(); had || err != nil {
		t.Errorf("ClearBookmark where there is none = %t, %v", had, err)
	}
	if err := store.SetFinished("Notes/a.md", false); err != nil {
		t.Error(err)
	}
	if made := tree(t, c.config); len(made) > 0 {
		t.Errorf("changing nothing made %v", made)
	}
	for _, note := range []string{"Notes/c.md", "Notes/a.md", "Notes/b.md"} {
		if err := store.SetFinished(note, true); err != nil {
			t.Fatal(err)
		}
	}
	first, later := aPlace(), aPlace()
	later.RelPath, later.At = "Notes/z.md", first.At.Add(time.Hour)
	if _, had, err := store.MoveBookmark(first, nil); had || err != nil {
		t.Fatalf("the first MoveBookmark = %t, %v; want nothing replaced", had, err)
	}
	before := contents(t, progressPath(store))
	if err := store.SetFinished("Notes/a.md", true); err != nil || contents(t, progressPath(store)) != before {
		t.Errorf("finishing a finished note changed the file, %v", err)
	}
	if previous, had, err := store.MoveBookmark(later, nil); !had || err != nil || previous != *first {
		t.Errorf("MoveBookmark = %v, %t, %v; want the one it replaced", previous, had, err)
	}
	again, _ := c.open()
	if held, found, err := again.Bookmark(); !found || err != nil || held != *later {
		t.Errorf("the bookmark is %v, %t, %v; want the later", held, found, err)
	}
	if removed, had, err := again.ClearBookmark(); !had || err != nil || removed != *later {
		t.Errorf("ClearBookmark = %v, %t, %v; want the later", removed, had, err)
	}
	if err := again.SetFinished("Notes/a.md", false); err != nil {
		t.Error(err)
	}
	if got, want := finishedNotes(t, store), []string{"Notes/c.md", "Notes/b.md"}; !slices.Equal(got, want) {
		t.Errorf("the finished notes are %q, want %q", got, want)
	}
}

func TestWhatTheProgressFileCannotHoldIsRefused(t *testing.T) {
	t.Parallel()
	c := newComputer(t)
	store, _ := c.open()
	for name, spoil := range map[string]func(*mark.Bookmark){
		"a path that climbs out":               func(b *mark.Bookmark) { b.RelPath = "../outside.md" },
		"an anchor that could cut the address": func(b *mark.Bookmark) { b.Anchor = "here#elsewhere" },
		"an offset past any document":          func(b *mark.Bookmark) { b.Offset = 1 << 30 },
		"an identity that is not one":          func(b *mark.Bookmark) { b.Identity = "not-a-digest" },
		"no time":                              func(b *mark.Bookmark) { b.At = time.Time{} },
	} {
		b := aPlace()
		spoil(b)
		if _, _, err := store.MoveBookmark(b, nil); !errors.Is(err, mark.ErrInvalid) {
			t.Errorf("MoveBookmark with %s = %v, want ErrInvalid", name, err)
		}
	}
	if err := store.SetFinished("../outside.md", true); !errors.Is(err, mark.ErrInvalid) {
		t.Errorf("SetFinished of a path that climbs out = %v, want ErrInvalid", err)
	}
	if made := tree(t, c.config); len(made) > 0 {
		t.Errorf("a refusal made %v", made)
	}
	var many []string
	for i := range 10000 {
		many = append(many, `{"path":"n`+strconv.Itoa(i)+`.md","at":"2026-09-17T10:00:00Z"}`)
	}
	writeFile(t, progressPath(store), `{"version":1,"vault":"/v","finished":[`+strings.Join(many, ",")+`]}`)
	if err := store.SetFinished("one-more.md", true); !errors.Is(err, mark.ErrInvalid) {
		t.Errorf("finishing more notes than the file may hold = %v, want ErrInvalid", err)
	}
}

// The file is the reader's only record of where they were. One that cannot be
// read is said to be so and is not written over.
func TestAProgressFileThatCannotBeReadIsNotReplaced(t *testing.T) {
	t.Parallel()
	finished := `{"path":"a.md","at":"2026-09-17T10:00:00Z"}`
	for name, body := range map[string]string{
		"not JSON":              "this is not a file yomihon wrote\n",
		"empty":                 "",
		"another version":       `{"version":99,"vault":"/v","finished":[` + finished + `]}`,
		"no vault":              `{"version":1,"finished":[` + finished + `]}`,
		"two values":            `{"version":1,"vault":"/v"} {}`,
		"a bookmark of nothing": `{"version":1,"vault":"/v","bookmark":{}}`,
		"an unknown field":      `{"version":1,"vault":"/v","streak":3}`,
		"a note twice":          `{"version":1,"vault":"/v","finished":[` + finished + `,` + finished + `]}`,
		"a path that climbs":    `{"version":1,"vault":"/v","finished":[{"path":"../a.md","at":"2026-09-17T10:00:00Z"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store, _ := newComputer(t).open()
			writeFile(t, progressPath(store), body)
			if _, _, err := store.Bookmark(); !errors.Is(err, mark.ErrUnreadable) {
				t.Errorf("Bookmark = %v, want ErrUnreadable", err)
			}
			if _, _, err := store.MoveBookmark(aPlace(), nil); !errors.Is(err, mark.ErrUnreadable) {
				t.Errorf("MoveBookmark = %v, want ErrUnreadable", err)
			}
			if got := contents(t, progressPath(store)); got != body {
				t.Errorf("the file changed to %q", got)
			}
		})
	}
}

// bookmarkAnswer is what setting a bookmark answers.
type bookmarkAnswer struct {
	Bookmark mark.Bookmark  `json:"bookmark"`
	Previous *mark.Bookmark `json:"previous"`
}

// asSent is a bookmark as a page sends it to put it back, on top of what replaces
// says is there.
func asSent(t *testing.T, b *mark.Bookmark, replaces any) string {
	t.Helper()
	return asJSON(t, map[string]any{"path": b.RelPath, "anchor": b.Anchor, "offset": b.Offset, "identity": b.Identity, "at": b.At, "replaces": replaces})
}

func aBookmarkIn(path string) string {
	return `{"path":"` + path + `","anchor":"section-one","offset":420,"identity":"` + anIdentity + `"}`
}

// An undo of a move or of a clear is taken only where what it replaces is what
// the page left, so another page's move is not lost.
func TestTheBookmarkRoutesMoveClearAndPutBack(t *testing.T) {
	t.Parallel()
	s := newServer(t, notes{"a.md": "", "b.md": "", "c.md": ""})
	s.want(http.StatusNoContent, http.MethodGet, mark.BookmarkPath, "")
	s.want(http.StatusNotFound, http.MethodDelete, mark.BookmarkPath, "")
	first := decoded[bookmarkAnswer](t, s.want(http.StatusOK, http.MethodPut, mark.BookmarkPath, aBookmarkIn("a.md")))
	if at := first.Bookmark.At; first.Previous != nil || time.Since(at).Abs() > time.Minute || at.Location() != time.UTC || !at.Equal(at.Truncate(time.Millisecond)) {
		t.Errorf("the first bookmark was answered %+v, want none before it and a time in UTC to the millisecond", first)
	}
	answered := s.want(http.StatusOK, http.MethodGet, mark.BookmarkPath, "")
	said := decoded[map[string]any](t, answered)
	delete(said, "at")
	if asJSON(t, said) != `{"anchor":"section-one","offset":420,"path":"a.md"}` || answered.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("GET says %v with %v, want the place and nothing else, and no copy kept", said, answered.Header())
	}

	time.Sleep(2 * time.Millisecond) // an undo tells two moves apart by their milliseconds
	second := decoded[bookmarkAnswer](t, s.want(http.StatusOK, http.MethodPut, mark.BookmarkPath, aBookmarkIn("b.md")))
	if second.Previous == nil || *second.Previous != first.Bookmark {
		t.Fatalf("a move answers %+v, want the bookmark it replaced", second)
	}
	s.want(http.StatusConflict, http.MethodPut, mark.BookmarkPath, asSent(t, &first.Bookmark, first.Bookmark.At))
	s.want(http.StatusConflict, http.MethodPut, mark.BookmarkPath, asSent(t, &first.Bookmark, nil))
	back := decoded[bookmarkAnswer](t, s.want(http.StatusOK, http.MethodPut, mark.BookmarkPath, asSent(t, &first.Bookmark, second.Bookmark.At)))
	if back.Bookmark != first.Bookmark {
		t.Errorf("the bookmark put back is %+v, want %+v", back.Bookmark, first.Bookmark)
	}
	if cleared := decoded[mark.Bookmark](t, s.want(http.StatusOK, http.MethodDelete, mark.BookmarkPath, "")); cleared != first.Bookmark {
		t.Errorf("DELETE answers %+v, want what was kept", cleared)
	}
	s.want(http.StatusConflict, http.MethodPut, mark.BookmarkPath, asSent(t, &first.Bookmark, second.Bookmark.At))
	s.want(http.StatusOK, http.MethodPut, mark.BookmarkPath, asSent(t, &first.Bookmark, nil))
	if inVault := tree(t, s.root); len(inVault) > 0 {
		t.Errorf("the routes made %v in the vault", inVault)
	}
}

func TestTheBookmarkRouteRefusesWhatItWillNotKeep(t *testing.T) {
	t.Parallel()
	s := newServer(t, notes{"a.md": "", "b.md": ""})
	s.want(http.StatusOK, http.MethodPut, mark.BookmarkPath, aBookmarkIn("b.md"))
	before := tree(t, s.config)
	with := func(field string) string { return strings.TrimSuffix(aBookmarkIn("a.md"), "}") + "," + field + "}" }
	for name, tt := range map[string]struct {
		body string
		want int
	}{
		"a note the vault does not hold": {aBookmarkIn("gone.md"), http.StatusUnprocessableEntity},
		"a path that climbs out":         {aBookmarkIn("../a.md"), http.StatusUnprocessableEntity},
		"a time a day ahead":             {with(`"at":"` + time.Now().Add(24*time.Hour).Format(time.RFC3339) + `"`), http.StatusUnprocessableEntity},
		"what is no time":                {with(`"replaces":"yesterday"`), http.StatusBadRequest},
		"a field nobody knows":           {with(`"colour":"blue"`), http.StatusBadRequest},
		"two values":                     {aBookmarkIn("a.md") + "{}", http.StatusBadRequest},
		"more than a bookmark needs":     {with(`"colour":"` + strings.Repeat("a", 5000) + `"`), http.StatusRequestEntityTooLarge},
	} {
		if got := s.send(http.MethodPut, mark.BookmarkPath, tt.body); got.Code != tt.want {
			t.Errorf("%s = %d %q, want %d", name, got.Code, got.Body, tt.want)
		}
	}
	if got := s.sendAs("text/plain", http.MethodPut, mark.BookmarkPath, aBookmarkIn("a.md")); got.Code != http.StatusUnsupportedMediaType {
		t.Errorf("a body that is not sent as JSON = %d, want 415", got.Code)
	}
	if after := tree(t, s.config); asJSON(t, after) != asJSON(t, before) {
		t.Error("a refusal changed what is kept")
	}
}

func TestTheFinishedRoutes(t *testing.T) {
	t.Parallel()
	held := notes{"Notes/a.md": "", "Notes/b.md": ""}
	s := newServer(t, held)
	for _, step := range []struct {
		method, note string
		status       int
		want         string
	}{
		{http.MethodDelete, "Notes/a.md", http.StatusNoContent, `[]`},
		{http.MethodPut, "Notes/b.md", http.StatusNoContent, `["Notes/b.md"]`},
		{http.MethodPut, "Notes/a.md", http.StatusNoContent, `["Notes/b.md","Notes/a.md"]`},
		{http.MethodPut, "Notes/gone.md", http.StatusNotFound, `["Notes/b.md","Notes/a.md"]`},
		{http.MethodPut, "Notes/a%0A.md", http.StatusUnprocessableEntity, `["Notes/b.md","Notes/a.md"]`},
		{http.MethodDelete, "Notes/b.md", http.StatusNoContent, `["Notes/a.md"]`},
	} {
		s.want(step.status, step.method, mark.FinishedPath+"/"+step.note, "")
		got := s.want(http.StatusOK, http.MethodGet, mark.FinishedPath, "")
		if strings.TrimSpace(got.Body.String()) != step.want || got.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("after %s %s the finished notes are %s, want %s", step.method, step.note, got.Body, step.want)
		}
	}
	// A note that is gone from the vault can still be said not to be finished.
	delete(held, "Notes/a.md")
	s.want(http.StatusNoContent, http.MethodDelete, mark.FinishedPath+"/Notes/a.md", "")

	store, _ := s.open()
	const damaged = `{"version":1,"finished":[`
	writeFile(t, progressPath(store), damaged)
	for _, request := range [][2]string{{http.MethodPut, mark.BookmarkPath}, {http.MethodDelete, mark.BookmarkPath}, {http.MethodPut, mark.FinishedPath + "/Notes/b.md"}} {
		s.want(http.StatusInternalServerError, request[0], request[1], aBookmarkIn("Notes/b.md"))
	}
	s.want(http.StatusNoContent, http.MethodGet, mark.BookmarkPath, "")
	s.want(http.StatusNoContent, http.MethodGet, mark.FinishedPath, "")
	if contents(t, progressPath(store)) != damaged {
		t.Error("the damaged file was changed")
	}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
