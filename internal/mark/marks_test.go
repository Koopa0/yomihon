package mark_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/wording"
)

// Pressing twice on one passage, or asking one question twice, is one mark; a
// thought is always one more, and so are the same words at another place.
func TestAMarkIsKeptAsItWasSentAndOnce(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	passage := func(quote, before, after string) fields {
		return fields{"kind": "highlight", "path": aNote, "anchor": "section-one", "quote": quote, "before": before, "after": after}
	}
	question := func(words string) fields {
		return fields{"kind": "question", "path": aNote, "anchor": "section-one", "body": words}
	}
	thought := fields{"kind": "thought", "path": aNote, "anchor": "section-one", "body": "why <b>this</b> が?"}
	first := passage("topic particle", "In Japanese, the ", " marks what the sentence")
	second := passage("topic particle", "follows. The ", " again.")
	kept := map[string]bool{}
	for i, step := range []struct {
		send      fields
		status    int
		placement string
	}{
		{first, http.StatusCreated, "found"},
		{first, http.StatusOK, "found"},
		{second, http.StatusCreated, "found"},
		{second, http.StatusOK, "found"},
		{question("why が?"), http.StatusCreated, "section"},
		{question("why が?"), http.StatusOK, "section"},
		{question("why not は?"), http.StatusCreated, "section"},
		{thought, http.StatusCreated, "section"},
		{thought, http.StatusCreated, "section"},
	} {
		got := r.mark(step.status, http.MethodPost, "/mark", step.send)
		if kept[got.ID] == (step.status == http.StatusCreated) || len(got.ID) != 32 {
			t.Errorf("step %d was answered with the mark %s, after %v", i, got.ID, kept)
		}
		kept[got.ID] = true
		want := machinemarks.Mark{ID: got.ID, At: got.At, Identity: anIdentity}
		if err := json.Unmarshal([]byte(asJSON(t, step.send)), &want); err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(want, got.Mark); diff != "" {
			t.Errorf("step %d (-sent +kept):\n%s", i, diff)
		}
		if age := time.Since(got.At); age < -time.Second || age > time.Minute || got.At.Location() != time.UTC || !got.At.Equal(got.At.Truncate(time.Millisecond)) {
			t.Errorf("step %d was kept at %s, want now, in UTC and to the millisecond", i, got.At)
		}
		if note := string(got.Kind) + " " + step.placement + " en"; got.Placement != step.placement || got.Note != note {
			t.Errorf("step %d has the placement %q and the note %q, want %q and %q", i, got.Placement, got.Note, step.placement, note)
		}
		if diff := cmp.Diff(got, r.read(got.ID)); diff != "" {
			t.Errorf("GET after step %d (-answered +read):\n%s", i, diff)
		}
	}
	if n := len(r.lines()); n != len(kept) {
		t.Errorf("the vault holds %d lines, want the %d marks", n, len(kept))
	}
}

// A page that had no answer sends its mark again under the id it chose.
func TestAMarkSentAgainWithItsIDIsKeptOnce(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	send := fields{"id": "0123456789abcdef0123456789abcdef", "kind": "thought", "path": aNote, "body": "once"}
	statuses := make([]int, 8)
	var sends sync.WaitGroup
	for i := range statuses {
		sends.Go(func() {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mark", strings.NewReader(asJSON(t, send)))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			r.mux.ServeHTTP(response, request)
			statuses[i] = response.Code
		})
	}
	sends.Wait()
	count := map[int]int{}
	for _, status := range statuses {
		count[status]++
	}
	if !maps.Equal(count, map[int]int{http.StatusCreated: 1, http.StatusOK: 7}) {
		t.Errorf("8 sends together were answered %v, want one 201 and the rest 200", statuses)
	}

	kept := r.read("0123456789abcdef0123456789abcdef")
	r.mark(http.StatusOK, http.MethodPatch, "/mark/"+kept.ID, fields{"seen": kept.Seen, "body": "newer words"})
	if again := r.mark(http.StatusOK, http.MethodPost, "/mark", send); again.Body != "newer words" {
		t.Errorf("sent again after a change it was answered %q, want the words it has now", again.Body)
	}
	if n := len(r.lines()); n != 1 {
		t.Errorf("the vault holds %d lines, want 1", n)
	}
}

func TestAMarkThatIsRefusedWritesNothing(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	before := tree(t, r.root)
	for _, tt := range []struct {
		name string
		body any
		want int
	}{
		{"a thought that says nothing", fields{"kind": "thought", "path": aNote}, http.StatusUnprocessableEntity},
		{"an anchor the note does not render", fields{"kind": "question", "path": aNote, "anchor": "nowhere"}, http.StatusUnprocessableEntity},
		{"a thought on an anchor the note does not render", fields{"kind": "thought", "path": aNote, "anchor": "nowhere", "body": "x"}, http.StatusUnprocessableEntity},
		{"a note this vault does not hold", fields{"kind": "question", "path": "Notes/missing.md"}, http.StatusUnprocessableEntity},
		{"an id that is not one", fields{"id": strings.Repeat("A", 32), "kind": "question", "path": aNote}, http.StatusUnprocessableEntity},
		{"a field nobody knows", fields{"kind": "question", "path": aNote, "reason": "why"}, http.StatusBadRequest},
		{"two values", `{"kind":"question","path":"` + aNote + `"}{}`, http.StatusBadRequest},
		{"no JSON at all", `not json`, http.StatusBadRequest},
		{"a body past its cap", fields{"kind": "thought", "path": aNote, "body": strings.Repeat("x", 70<<10)}, http.StatusRequestEntityTooLarge},
		{"more past the cap after the value", `{"kind":"thought","path":"` + aNote + `","body":"x"}` + strings.Repeat(" ", 70<<10), http.StatusRequestEntityTooLarge},
	} {
		response := r.do(tt.want, http.MethodPost, "/mark", tt.body)
		if tt.want == http.StatusUnprocessableEntity && strings.TrimSpace(response.Body.String()) != wording.MarkNotKept.In(wording.En) {
			t.Errorf("%s was answered %q", tt.name, response.Body)
		}
	}
	form := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mark", strings.NewReader("kind=question&path="+aNote))
	form.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	r.mux.ServeHTTP(response, form)
	if response.Code != http.StatusUnsupportedMediaType {
		t.Errorf("a form = %d, want 415", response.Code)
	}
	if diff := cmp.Diff(before, tree(t, r.root)); diff != "" {
		t.Errorf("a refused mark changed the vault (-before +after):\n%s", diff)
	}
}

func TestAMarkNobodyKeptIsNotFound(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	for _, id := range []string{"x", strings.Repeat("A", 32), "..%2f..", strings.Repeat("c", 32)} {
		r.do(http.StatusNotFound, http.MethodGet, "/mark/"+id, nil)
		r.do(http.StatusNotFound, http.MethodPatch, "/mark/"+id, `{"seen":{},"body":"x"}`)
		r.do(http.StatusNotFound, http.MethodDelete, "/mark/"+id, `{"seen":{}}`)
		r.do(http.StatusNotFound, http.MethodPut, "/mark/"+id, `{"seen":{}}`)
	}
	if _, err := os.Stat(filepath.Join(r.root, "reader-notes")); err == nil {
		t.Error("asking after marks that are not there made the reader folder")
	}
}

// Every write is refused, the vault is left as it is, and the answer does not
// say where the folder is; what cannot be read is not reported as no marks.
func TestAReaderFolderThatCannotBeUsed(t *testing.T) {
	t.Parallel()
	for why, spoil := range map[string]func(folder string) error{
		mark.WritableLink:       func(folder string) error { return os.Symlink("Notes", folder) },
		mark.WritableNotAFolder: func(folder string) error { return os.WriteFile(folder, []byte("x"), 0o600) },
	} {
		t.Run(why, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			if err := spoil(filepath.Join(r.root, "reader-notes")); err != nil {
				t.Skipf("no such thing is made here: %v", err)
			}
			if got := r.vaultMarks.Writable(); got != why {
				t.Errorf("Writable() = %q, want %q", got, why)
			}
			if held, err := r.vaultMarks.Questions(); !errors.Is(err, mark.ErrUnreadable) {
				t.Errorf("Questions() = %v, %v, want ErrUnreadable", held, err)
			}
			before, id := tree(t, r.root), strings.Repeat("a", 32)
			for _, response := range []*httptest.ResponseRecorder{
				r.do(http.StatusUnprocessableEntity, http.MethodPost, "/mark", fields{"kind": "question", "path": aNote}),
				r.do(http.StatusUnprocessableEntity, http.MethodPatch, "/mark/"+id, `{"seen":{},"body":"x"}`),
				r.do(http.StatusUnprocessableEntity, http.MethodDelete, "/mark/"+id, `{"seen":{}}`),
				r.do(http.StatusUnprocessableEntity, http.MethodPut, "/mark/"+id, `{"seen":{}}`),
			} {
				if got := strings.TrimSpace(response.Body.String()); got != wording.MarkNotKept.In(wording.En) {
					t.Errorf("a write was refused with %q", got)
				}
			}
			if diff := cmp.Diff(before, tree(t, r.root)); diff != "" {
				t.Errorf("a refused write changed the vault (-before +after):\n%s", diff)
			}
		})
	}
}

func TestAChangeKeepsWhichMarkItIs(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	made := r.mark(http.StatusCreated, http.MethodPost, "/mark", fields{"kind": "highlight", "path": aNote, "anchor": "section-one", "quote": "the topic particle marks"})
	now := made
	var resolvedAt time.Time
	for i, step := range []struct {
		change   fields
		kind     machinemarks.Kind
		body     string
		resolved bool
	}{
		{fields{"kind": "thought", "body": "it marks the topic"}, machinemarks.Thought, "it marks the topic", false},
		{fields{"body": "it marks a topic"}, machinemarks.Thought, "it marks a topic", false},
		{fields{"kind": "question"}, machinemarks.Question, "it marks a topic", false},
		{fields{"resolved": true, "body": "it does"}, machinemarks.Question, "it does", true},
		{fields{"resolved": true}, machinemarks.Question, "it does", true},
		{fields{"kind": "thought"}, machinemarks.Thought, "it does", true},
		{fields{"kind": "highlight", "body": ""}, machinemarks.Highlight, "", true},
		{fields{"kind": "question"}, machinemarks.Question, "", true},
		{fields{"resolved": false}, machinemarks.Question, "", false},
	} {
		step.change["seen"] = now.Seen
		now = r.mark(http.StatusOK, http.MethodPatch, "/mark/"+made.ID, step.change)
		if resolvedAt.IsZero() {
			resolvedAt = now.Resolved
		}
		want := made.Mark
		want.Kind, want.Body = step.kind, step.body
		if step.resolved {
			want.Resolved = resolvedAt
		}
		if diff := cmp.Diff(want, now.Mark); diff != "" || now.Resolved.IsZero() == step.resolved {
			t.Errorf("step %d, resolved at %v (-want +got):\n%s", i, now.Resolved, diff)
		}
	}
	if n := len(r.lines()); n != 1 {
		t.Errorf("the vault holds %d lines, want the one a change replaces", n)
	}
}

func TestAChangeAMarkCannotTakeWritesNothing(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	thought := r.thought("words")
	question := r.mark(http.StatusCreated, http.MethodPost, "/mark", fields{"kind": "question", "path": aNote, "quote": "the topic particle marks", "body": "why?"})
	before := tree(t, r.root)
	for _, tt := range []struct {
		of     answer
		change fields
		want   int
	}{
		{thought, fields{"resolved": true}, http.StatusUnprocessableEntity},
		{thought, fields{"body": ""}, http.StatusUnprocessableEntity},
		{thought, fields{}, http.StatusUnprocessableEntity},
		{thought, fields{"body": "x", "reason": "y"}, http.StatusBadRequest},
		{question, fields{"kind": "highlight"}, http.StatusUnprocessableEntity},
		{question, fields{"kind": "highlight", "body": "", "resolved": true}, http.StatusUnprocessableEntity},
	} {
		tt.change["seen"] = tt.of.Seen
		r.do(tt.want, http.MethodPatch, "/mark/"+tt.of.ID, tt.change)
	}
	if diff := cmp.Diff(before, tree(t, r.root)); diff != "" {
		t.Errorf("a refused change wrote (-before +after):\n%s", diff)
	}
}

// The page acts on the reason: a stale page is told what to write on top of, a
// send that a later one of its own overtook is dropped, and so on.
func TestARefusalSaysWhy(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	first := r.thought("first")
	mark1 := "/mark/" + first.ID
	r.do(http.StatusBadRequest, http.MethodPatch, mark1, `{"body":"x"}`)
	r.do(http.StatusBadRequest, http.MethodDelete, mark1, `{}`)
	r.do(http.StatusBadRequest, http.MethodPut, mark1, `{"seen":null}`)
	refused := func(status int, reason, method, target string, body fields) answer {
		t.Helper()
		got := r.mark(status, method, target, body)
		if got.Reason != reason {
			t.Errorf("%s %v was refused with the reason %q, want %q", method, body, got.Reason, reason)
		}
		return got
	}

	other := r.mark(http.StatusOK, http.MethodPatch, mark1, fields{"seen": first.Seen, "body": "another tab"})
	refused(http.StatusConflict, "stale", http.MethodDelete, mark1, fields{"seen": first.Seen})
	told := refused(http.StatusConflict, "stale", http.MethodPatch, mark1, fields{"seen": first.Seen, "body": "mine"})
	if diff := cmp.Diff(other.Seen, told.Seen); diff != "" {
		t.Errorf("a stale page is told to write on top of (-what is there +told):\n%s", diff)
	}
	if got := r.read(first.ID); got.Body != "another tab" {
		t.Errorf("a refused change was written: %q", got.Body)
	}
	mine := r.mark(http.StatusOK, http.MethodPatch, mark1, fields{"seen": told.Seen, "body": "mine"})

	edit := func(seq int, words string) fields {
		return fields{"seen": mine.Seen, "edit": fields{"id": "tab", "seq": seq}, "body": words}
	}
	r.mark(http.StatusOK, http.MethodPatch, mark1, edit(2, "newest words"))
	refused(http.StatusConflict, "superseded", http.MethodPatch, mark1, edit(1, "older words"))
	if got := r.read(first.ID); got.Body != "newest words" {
		t.Errorf("a send that came late was written: %q", got.Body)
	}

	last := r.read(first.ID)
	r.mark(http.StatusOK, http.MethodDelete, mark1, fields{"seen": last.Seen})
	refused(http.StatusConflict, "gone", http.MethodDelete, mark1, fields{"seen": last.Seen})
	refused(http.StatusConflict, "gone", http.MethodPatch, mark1, fields{"seen": last.Seen, "body": "x"})
	refused(http.StatusConflict, "stale", http.MethodPut, mark1, fields{"seen": last.Seen})

	// Words that stand twice have no one place, and neither have words that are
	// not there, though what stood around them is.
	refused(http.StatusUnprocessableEntity, "place", http.MethodPost, "/mark", fields{"kind": "highlight", "path": aNote, "quote": "topic particle"})
	refused(http.StatusUnprocessableEntity, "place", http.MethodPost, "/mark", fields{
		"kind": "highlight", "path": aNote, "quote": "whole subject", "before": "In Japanese, the ", "after": " marks what the sentence is about.",
	})
	fillTo(t, r.root, machinemarks.MaxLive)
	refused(http.StatusUnprocessableEntity, "limit", http.MethodPost, "/mark", fields{"kind": "question", "path": aNote})
}

// A mark is deleted, and put back, from a page whose note is gone.
func TestADeletedMarkIsPutBackAsItWas(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	highlight := fields{"kind": "highlight", "path": aNote, "quote": "the topic particle marks"}
	made := r.mark(http.StatusCreated, http.MethodPost, "/mark", highlight)
	delete(r.notes, aNote)
	gone := r.mark(http.StatusOK, http.MethodDelete, "/mark/"+made.ID, fields{"seen": made.Seen})
	if !gone.Deleted || gone.Quote != made.Quote || gone.Note != "" {
		t.Errorf("a deletion was answered %+v, want the words, deleted, with no note", gone)
	}
	if read := r.read(made.ID); !read.Deleted {
		t.Error("a deleted mark reads as there")
	}
	back := r.mark(http.StatusOK, http.MethodPut, "/mark/"+made.ID, fields{"seen": gone.Seen})
	if diff := cmp.Diff(made.Mark, back.Mark); diff != "" || back.Placement != "changed" {
		t.Errorf("the mark put back has the placement %q (-made +back):\n%s", back.Placement, diff)
	}
	before := tree(t, r.root)
	r.mark(http.StatusOK, http.MethodPut, "/mark/"+made.ID, fields{"seen": back.Seen})
	if diff := cmp.Diff(before, tree(t, r.root)); diff != "" {
		t.Errorf("putting back what is there wrote (-before +after):\n%s", diff)
	}

	r.notes[aNote] = true
	r.mark(http.StatusOK, http.MethodDelete, "/mark/"+made.ID, fields{"seen": back.Seen})
	if again := r.mark(http.StatusCreated, http.MethodPost, "/mark", highlight); again.ID == made.ID {
		t.Error("a highlight kept after its deletion is the deleted one")
	}
}

func TestTheListsLeaveOutWhatIsDeletedOrResolved(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	kept := map[string]answer{}
	for _, mk := range []struct{ kind, path, body string }{
		{"question", aNote, "open"}, {"question", aNote, "resolved"}, {"question", aNote, "deleted"}, {"thought", aNote, "thought"}, {"question", otherNote, "elsewhere"},
	} {
		kept[mk.body] = r.mark(http.StatusCreated, http.MethodPost, "/mark", fields{"kind": mk.kind, "path": mk.path, "body": mk.body})
	}
	r.do(http.StatusOK, http.MethodDelete, "/mark/"+kept["deleted"].ID, fields{"seen": kept["deleted"].Seen})
	r.do(http.StatusOK, http.MethodPatch, "/mark/"+kept["resolved"].ID, fields{"seen": kept["resolved"].Seen, "resolved": true})
	live, liveErr := r.vaultMarks.Live(aNote)
	questions, questionsErr := r.vaultMarks.Questions()
	all, allErr := r.vaultMarks.All()
	if err := errors.Join(liveErr, questionsErr, allErr); err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct {
		held []machinemarks.Mark
		want string
	}{
		"Live":      {live, "open resolved thought"},
		"Questions": {questions, "open elsewhere"},
		"All":       {all, "open resolved thought elsewhere"},
	} {
		if got := bodies(tt.held); got != tt.want {
			t.Errorf("%s = %q, want %q", name, got, tt.want)
		}
	}
}

func bodies(marks []machinemarks.Mark) string {
	words := make([]string, len(marks))
	for i := range marks {
		words[i] = marks[i].Body
	}
	return strings.Join(words, " ")
}

// diverged is a question another computer changed to "theirs" while this one
// changed it with change and then took in their file. The second result is what
// the page of this one has read, its own change.
func diverged(t *testing.T, method string, change fields) (*rig, answer) {
	t.Helper()
	a, b := newRig(t), newRig(t)
	made := a.mark(http.StatusCreated, http.MethodPost, "/mark", fields{"kind": "question", "path": aNote, "body": "ours"})
	own := onlyFile(t, a.machineFiles())
	bring(t, a, b, "")
	change["seen"] = made.Seen
	page := a.mark(http.StatusOK, method, "/mark/"+made.ID, change)
	b.do(http.StatusOK, http.MethodPatch, "/mark/"+made.ID, fields{"seen": b.read(made.ID).Seen, "body": "theirs"})
	bring(t, b, a, own)
	return a, page
}

func onlyFile(t *testing.T, files map[string]string) string {
	t.Helper()
	if len(files) != 1 {
		t.Fatalf("the vault holds %d machine files, want 1", len(files))
	}
	for file := range files {
		return filepath.Base(file)
	}
	return ""
}

// bring copies the machine files of one vault but one into another, as git does.
func bring(t *testing.T, from, to *rig, except string) {
	t.Helper()
	for file, data := range from.machineFiles() {
		if name := filepath.Base(file); name != except {
			writeFile(t, filepath.Join(to.root, "reader-notes", ".yomihon", "marks", name), data)
		}
	}
}

// What the page sent is made of what it read, never of the other computer's
// newer words, which stay beside it; the answer shows what the reader now has,
// in the shape of any mark, and the page can go on from it.
func TestAChangeKeepsWhatAnotherComputerWroteMeanwhile(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		before fields // what the page did before the other file came
		undo   bool   // which was to delete the mark
		method string
		change fields
		wrote  string // in the line of this computer
	}{
		"resolve":  {fields{"body": "ours, changed"}, false, http.MethodPatch, fields{"resolved": true}, "resolved:ours, changed"},
		"delete":   {fields{"body": "ours, changed"}, false, http.MethodDelete, fields{}, "deleted:ours, changed"},
		"put back": {fields{}, true, http.MethodPut, fields{}, "ours"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			method := http.MethodPatch
			if tt.undo {
				method = http.MethodDelete
			}
			r, page := diverged(t, method, tt.before)
			tt.change["seen"] = page.Seen
			answered := r.mark(http.StatusOK, tt.method, "/mark/"+page.ID, tt.change)
			view, err := r.vaultMarks.View()
			if err != nil {
				t.Fatal(err)
			}
			entry, _ := view.Entry(page.ID, mark.AllMarks)
			held := map[string]bool{}
			for _, v := range entry.Values {
				words := v.Mark.Body
				if v.Mark.Deleted {
					words = "deleted:" + words
				}
				if !v.Mark.Resolved.IsZero() {
					words = "resolved:" + words
				}
				held[words] = true
			}
			if diff := cmp.Diff(map[string]bool{tt.wrote: true, "theirs": true}, held); diff != "" {
				t.Errorf("the values kept (-want +got):\n%s", diff)
			}
			if read := r.read(page.ID); answered.Body != read.Body || answered.Deleted != read.Deleted || answered.Deleted {
				t.Errorf("the change was answered %q, deleted %v; the reader now has %q", answered.Body, answered.Deleted, read.Body)
			}
			if drawn, err := r.vaultMarks.All(); err != nil || len(drawn) != 1 || drawn[0].Body != answered.Body {
				t.Errorf("the pages draw %v, %v; want the newest value alone, %q", drawn, err, answered.Body)
			}
			r.do(http.StatusOK, http.MethodPatch, "/mark/"+page.ID, fields{"seen": answered.Seen, "body": "from there on"})
			if got := r.read(page.ID).Body; got != "from there on" {
				t.Errorf("a change on top of the answer reads %q", got)
			}
		})
	}
}

// TestAMarkTheVaultCannotTakeIsKept loses the folder between the check and the
// write: the ledger has the mark by then, so it is answered as kept, is read,
// and is put in the vault once that can be written to.
func TestAMarkTheVaultCannotTakeIsKept(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a folder's mode does not stop the owner on this system")
	}
	t.Parallel()
	r := newRig(t)
	r.thought("the first")
	folder := filepath.Join(r.root, "reader-notes", ".yomihon", "marks")
	allow := func(mode os.FileMode) {
		if err := os.Chmod(folder, mode); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { allow(0o700) })
	r.onReading = func() { allow(0o500) }
	kept := r.thought("the second")
	r.onReading = nil
	if n := len(r.lines()); n != 1 {
		t.Fatalf("the vault holds %d lines: the write did not fail", n)
	}
	if got := r.read(kept.ID); got.Body != "the second" {
		t.Errorf("the mark kept reads %q", got.Body)
	}
	allow(0o700)
	r.vaultMarks.Mend()
	if n := len(r.lines()); n != 2 {
		t.Errorf("once it can be written to, the vault holds %d lines, want 2", n)
	}
}

// Leaving a page cancels its requests. One that was waiting for the lock still
// writes what the reader sent.
func TestAMarkIsKeptThoughItsPageWasLeft(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	dir, err := confdir.VaultDir(confdir.At(r.conf), r.root)
	if err != nil {
		t.Fatal(err)
	}
	held, err := confdir.Acquire(t.Context(), dir, "machine-file.lock", 0)
	if err != nil {
		t.Fatal(err)
	}
	ctx, leave := context.WithCancel(t.Context())
	request := httptest.NewRequestWithContext(ctx, http.MethodPost, "/mark", strings.NewReader(asJSON(t, fields{"kind": "thought", "path": aNote, "body": "sent as the page was left"})))
	request.Header.Set("Content-Type", "application/json")
	time.AfterFunc(50*time.Millisecond, leave)
	time.AfterFunc(150*time.Millisecond, func() {
		if releaseErr := held.Release(); releaseErr != nil {
			t.Errorf("Release: %v", releaseErr)
		}
	})
	response := httptest.NewRecorder()
	r.mux.ServeHTTP(response, request)
	if marks, readErr := r.vaultMarks.All(); readErr != nil || bodies(marks) != "sent as the page was left" {
		t.Errorf("POST = %d, and the vault keeps %q, %v", response.Code, bodies(marks), readErr)
	}
}
