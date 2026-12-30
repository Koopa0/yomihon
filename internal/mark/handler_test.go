package mark_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/koopa0/yomihon/internal/mark"
)

// aSaidPlace is what the route says of the place kept now.
type aSaidPlace struct {
	Path   string    `json:"path"`
	Anchor string    `json:"anchor"`
	Offset int       `json:"offset"`
	At     time.Time `json:"at"`
}

var ignoreTime = cmpopts.IgnoreFields(aSaidPlace{}, "At")

// saidPlace reads the route's answer as exactly the four fields it names. The
// identity of the bytes the reader was looking at is not among them, and a
// field the page does not know is an error.
func saidPlace(t *testing.T, body []byte) aSaidPlace {
	t.Helper()
	var said aSaidPlace
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&said); err != nil {
		t.Fatalf("the answer %q is not the place: %v", body, err)
	}
	if time.Since(said.At) > time.Minute || time.Until(said.At) > time.Minute {
		t.Errorf("the place was said to be kept at %s, which is not now", said.At)
	}
	return said
}

// TestTheRouteSaysWhereThePlaceIsKept holds what a page shown again from the
// browser's cache is given to draw from: the note, the anchor, how far below it
// and when, of the place kept now, and nothing the page has to be trusted with
// beyond them. The answer must not be one the browser keeps, or the page would
// be redrawn from the staleness this reads past.
func TestTheRouteSaysWhereThePlaceIsKept(t *testing.T) {
	t.Parallel()

	srv := newServer(t, nil)
	_, handler := srv.store, srv.handler
	if posted := putBookmark(t, handler, aBookmarkBody("Notes/alpha.md", "first-heading")); posted.Code != http.StatusOK {
		t.Fatalf("PUT %s = %d %q, want %d", mark.BookmarkPath, posted.Code, posted.Body.String(), http.StatusOK)
	}
	response := send(t, handler, http.MethodGet, mark.BookmarkPath, "", "")
	if response.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want %d", mark.BookmarkPath, response.Code, http.StatusOK)
	}
	if got, want := response.Header().Get("Cache-Control"), "no-store"; got != want {
		t.Errorf("GET %s Cache-Control = %q, want %q", mark.BookmarkPath, got, want)
	}
	if got, want := response.Header().Get("Content-Type"), "application/json; charset=utf-8"; got != want {
		t.Errorf("GET %s Content-Type = %q, want %q", mark.BookmarkPath, got, want)
	}
	if diff := cmp.Diff(aSaidPlace{Path: "Notes/alpha.md", Anchor: "first-heading", Offset: 420}, saidPlace(t, response.Body.Bytes()), ignoreTime); diff != "" {
		t.Errorf("GET %s body (-want +got):\n%s", mark.BookmarkPath, diff)
	}

	// Keeping another place replaces the first, and the answer follows.
	if posted := putBookmark(t, handler, aBookmarkBody("Notes/beta.md", "")); posted.Code != http.StatusOK {
		t.Fatalf("PUT %s = %d %q, want %d", mark.BookmarkPath, posted.Code, posted.Body.String(), http.StatusOK)
	}
	again := send(t, handler, http.MethodGet, mark.BookmarkPath, "", "")
	if diff := cmp.Diff(aSaidPlace{Path: "Notes/beta.md", Offset: 420}, saidPlace(t, again.Body.Bytes()), ignoreTime); diff != "" {
		t.Errorf("GET %s after keeping another place (-want +got):\n%s", mark.BookmarkPath, diff)
	}
}

// TestTheRouteSaysNothingWhereNoPlaceIsKept holds the other answer: no content,
// not an empty note name, so a page cannot take silence for a place. A file the
// reader damaged answers the same, is reported to the log, and the read changes
// nothing.
func TestTheRouteSaysNothingWhereNoPlaceIsKept(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body *string
	}{
		{"no file at all", nil},
		{"a file that is not JSON", new("this is not a file yomihon wrote\n")},
		{"a place the shape refuses", new(`{"version":1,"vault":"/v","bookmark":{"path":"../outside.md","offset":0,"identity":"` + anIdentity + `","at":"2026-09-17T10:00:00Z"}}`)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := newServer(t, nil)
			file, handler := srv.store, srv.handler
			if tt.body != nil {
				if err := os.MkdirAll(filepath.Dir(progressPath(file)), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(progressPath(file), []byte(*tt.body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			response := send(t, handler, http.MethodGet, mark.BookmarkPath, "", "")
			if response.Code != http.StatusNoContent {
				t.Errorf("GET %s (%s) = %d, want %d", mark.BookmarkPath, tt.name, response.Code, http.StatusNoContent)
			}
			if got, want := response.Header().Get("Cache-Control"), "no-store"; got != want {
				t.Errorf("GET %s (%s) Cache-Control = %q, want %q", mark.BookmarkPath, tt.name, got, want)
			}
			if body := response.Body.String(); body != "" {
				t.Errorf("GET %s (%s) sent %q, want an empty body", mark.BookmarkPath, tt.name, body)
			}
			if after, found, err := file.Bookmark(); found || (tt.body == nil) != (err == nil) {
				t.Errorf("reading the place (%s) left %v, %v", tt.name, found, after)
			}
			if tt.body != nil {
				if data, err := os.ReadFile(progressPath(file)); err != nil || string(data) != *tt.body {
					t.Errorf("the read changed the file to %q: %v", data, err)
				}
			}
		})
	}
}

// TestTheRouteKeepsAPlaceOnlyInANoteTheVaultHolds holds what the route asks of
// the vault, and the one reply it gives to a refusal of either kind. The vault
// holds one note; the others are a note it does not have and a sentence that is
// a perfectly good path and names nothing — the shape of the text a visitor to
// a shared instance would want printed on the desk.
func TestTheRouteKeepsAPlaceOnlyInANoteTheVaultHolds(t *testing.T) {
	t.Parallel()

	places := vaultPlaces{{"Notes/real.md", ""}: true}
	// The sentence the route gives a shape it refuses, which a refusal for the
	// vault not holding the note must be indistinguishable from: the reader
	// cannot act on which field was wrong, and a visitor is told nothing about
	// what the vault holds.
	shaped := newServer(t, places).handler
	shaping := putBookmark(t, shaped, aBookmarkBody("../x.md", ""))
	shapeStatus, shapeRefusal := shaping.Code, shaping.Body.String()
	if shapeStatus != http.StatusUnprocessableEntity || shapeRefusal == "" {
		t.Fatalf("a path that climbs out = %d %q, want a refusal with words", shapeStatus, shapeRefusal)
	}
	tests := []struct {
		name string
		path string
		want int
	}{
		{"a note the vault holds", "Notes/real.md", http.StatusOK},
		{"a note the vault does not hold", "Notes/nope.md", http.StatusUnprocessableEntity},
		{"a sentence that names no note", "Visit spam.example for free prizes", http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := newServer(t, places)
			file, handler := srv.store, srv.handler
			posted := putBookmark(t, handler, aBookmarkBody(tt.path, ""))
			status, body := posted.Code, posted.Body.String()
			if status != tt.want {
				t.Errorf("PUT %s over %q = %d %q, want %d", mark.BookmarkPath, tt.path, status, body, tt.want)
			}
			got, kept := bookmarkOf(t, file)
			if wantKept := tt.want == http.StatusOK; kept != wantKept {
				t.Errorf("PUT over %q kept a place = %t, want %t", tt.path, kept, wantKept)
			}
			if kept && got.RelPath != tt.path {
				t.Errorf("the route kept %q, want %q", got.RelPath, tt.path)
			}
			if tt.want == http.StatusUnprocessableEntity {
				if body != shapeRefusal {
					t.Errorf("a path the vault does not hold was answered %q, want the one refusal %q", body, shapeRefusal)
				}
				if strings.Contains(body, tt.path) {
					t.Errorf("the refusal %q echoes the submitted path", body)
				}
			}
		})
	}
}

// TestTheRouteAsksTheVaultAboutTheNoteAndNotTheAnchor holds the scope of the
// question. The vault answers for an anchor only where it is a heading, and a
// reading page stamps the nearest id of any kind above the window — a block
// address, a footnote. The vault here holds the note and nothing else, so a
// route that asked it about the anchor too would refuse a place the page
// honestly sent.
func TestTheRouteAsksTheVaultAboutTheNoteAndNotTheAnchor(t *testing.T) {
	t.Parallel()

	srv := newServer(t, vaultPlaces{{"Notes/real.md", ""}: true})
	file, handler := srv.store, srv.handler
	posted := putBookmark(t, handler, aBookmarkBody("Notes/real.md", "fn-3"))
	status, body := posted.Code, posted.Body.String()
	if status != http.StatusOK {
		t.Fatalf("PUT %s over a real note under an id that is no heading = %d %q, want %d",
			mark.BookmarkPath, status, body, http.StatusOK)
	}
	if got, ok := bookmarkOf(t, file); !ok || got.Anchor != "fn-3" {
		t.Errorf("the route kept %+v, %t, want the place under fn-3", got, ok)
	}
}

// TestAPlaceTheVaultDoesNotHoldLeavesTheKeptPlaceAlone is the half the table
// above cannot see: a refusal that wiped the file would look the same as one
// that stored nothing, and only a file that already holds a place shows it.
func TestAPlaceTheVaultDoesNotHoldLeavesTheKeptPlaceAlone(t *testing.T) {
	t.Parallel()

	srv := newServer(t, vaultPlaces{{"Notes/real.md", ""}: true})
	file, handler := srv.store, srv.handler
	if posted := putBookmark(t, handler, aBookmarkBody("Notes/real.md", "one")); posted.Code != http.StatusOK {
		t.Fatalf("keep the first place = %d %q, want %d", posted.Code, posted.Body.String(), http.StatusOK)
	}
	if posted := putBookmark(t, handler, aBookmarkBody("Notes/nope.md", "two")); posted.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a note the vault does not hold = %d, want %d", posted.Code, http.StatusUnprocessableEntity)
	}
	got, ok := bookmarkOf(t, file)
	if !ok || got.RelPath != "Notes/real.md" || got.Anchor != "one" {
		t.Errorf("after the refusal the file holds %+v, %t, want the first place", got, ok)
	}
}

// Making a question needs its place to be there and taking one away does not: a
// question about a section that has since gone can still be put down.
func TestAQuestionAboutAPlaceThatIsGoneCanStillBeTakenAway(t *testing.T) {
	t.Parallel()
	places := vaultPlaces{{"Notes/real.md", "one"}: true}
	srv := newServer(t, places)
	made := send(t, srv.handler, http.MethodPost, mark.MarkPath, jsonBody, `{"kind":"question","path":"Notes/real.md","anchor":"one"}`)
	wantStatus(t, made, http.StatusCreated)
	kept := decoded[answer](t, made)
	delete(places, [2]string{"Notes/real.md", "one"})
	wantStatus(t, send(t, srv.handler, http.MethodDelete, mark.MarkPath+"/"+kept.ID, jsonBody, `{"seen":`+seenJSON(t, kept.Seen)+`}`), http.StatusOK)
	if held, err := srv.vaultMarks.Questions(); err != nil || len(held) != 0 {
		t.Fatalf("the questions after it was taken away = %v, %v; want none", held, err)
	}
}
