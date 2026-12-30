package search

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/koopa0/yomihon/internal/lexical"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/ui/pages"
	"github.com/koopa0/yomihon/internal/wording"
)

// narrowingSnapshot is an answer long enough to be narrowed: three kinds of
// note over nested folders, a kind that lives in one top folder only, and a
// second word only two of the notes hold.
func narrowingSnapshot(t *testing.T) RequestSnapshot {
	t.Helper()
	var docs []lexical.Document
	add := func(folder, noteType, body string, n int) {
		for i := range n {
			docs = append(docs, lexical.Document{
				RelPath: fmt.Sprintf("%s/%s %s %d.md", folder, filepath.Base(folder), noteType, i),
				Title:   fmt.Sprintf("%s %d", noteType, i), NoteType: noteType, PlainText: body,
			})
		}
	}
	add("Concepts/Books", "concept", "word", 5)
	add("Concepts/Go", "concept", "word", 3)
	add("Notes", "lesson", "word", 4)
	add("Notes", "drill", "word rare", 2)
	contract, err := schema.LoadFile(filepath.Join("..", "schema", "testdata", "contract.toml"))
	if err != nil {
		t.Fatalf("schema.LoadFile: %v", err)
	}
	return RequestSnapshot{Index: lexical.NewIndex(docs, contract.ArtifactPolicy()), Roles: contract.NavigationRoles()}
}

func narrowedView(t *testing.T, snap *RequestSnapshot, address string) (pages.SearchView, pages.SearchState) {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), "GET", address, http.NoBody)
	st := readState(r, r.URL.Query().Get("q"))
	h := NewHandler(func() RequestSnapshot { return *snap }, slog.New(slog.DiscardHandler))
	return answerView(snap, h.query(snap.Index, st.Query, wording.En, wholeAnswer), st, wording.En), st
}

func pressed(rows []pages.SearchChoice) (label string) {
	for _, row := range rows {
		if row.Active {
			return row.Label
		}
	}
	return ""
}

// Every address the rows can lead to has to show what it narrowed the answer
// to, or a shorter answer looks like the whole of it.
func TestAFilterInForceIsAlwaysShownPressed(t *testing.T) {
	t.Parallel()

	snap := narrowingSnapshot(t)
	seen := map[string]bool{}
	next := []string{"/search?q=word", "/search?kind=drill&q=rare", "/search?in=Notes&q=rare"}
	for len(next) > 0 {
		address := next[0]
		next = next[1:]
		if seen[address] {
			continue
		}
		seen[address] = true
		view, st := narrowedView(t, &snap, address)
		if st.Kind != "" {
			if got, want := pressed(view.Kinds), kindWord(st.Kind, wording.En); got != want {
				t.Errorf("%s: pressed kind = %q, want %q", address, got, want)
			}
		}
		if st.In != "" {
			if got, want := pressed(view.Locations), filepath.Base(st.In); got != want {
				t.Errorf("%s: pressed place = %q, want %q", address, got, want)
			}
		}
		for _, row := range append(view.Kinds, view.Locations...) {
			next = append(next, row.Href)
			if got, _ := narrowedView(t, &snap, row.Href); got.Total != row.Count {
				t.Errorf("%s: %q promises %d notes and gives %d", address, row.Label, row.Count, got.Total)
			}
		}
	}
	if len(seen) < 10 {
		t.Errorf("walked %d addresses, want the rows to have led further", len(seen))
	}
}

func TestAFilterThatHoldsNothingReadsAsItsDefault(t *testing.T) {
	t.Parallel()

	snap := narrowingSnapshot(t)
	view, _ := narrowedView(t, &snap, "/search?in=Concepts&kind=unit&q=word")
	if view.Total != 14 || pressed(view.Kinds) != wording.SearchAll.In(wording.En) || pressed(view.Locations) != wording.SearchAll.In(wording.En) {
		t.Errorf("Total = %d, pressed = %q and %q, want every note the words match and nothing narrowed",
			view.Total, pressed(view.Kinds), pressed(view.Locations))
	}
}

func TestAThoughtIsTheTypeTheRulesGiveTheRole(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "vault-schema.toml")
	rules := "[types.thought]\n\n[types.reflection]\nrole = \"thought\"\nfields = [\"based_on\"]\n"
	if err := os.WriteFile(path, []byte(rules), 0o600); err != nil {
		t.Fatal(err)
	}
	contract, err := schema.LoadFile(path)
	if err != nil {
		t.Fatalf("schema.LoadFile: %v", err)
	}
	var none *schema.Contract
	for _, tt := range []struct {
		name, noteType string
		roles          schema.NavigationRoles
		want           string
	}{
		{name: "the type holding the role", noteType: "reflection", roles: contract.NavigationRoles(), want: kindThought},
		{name: "a plain type of that name", noteType: "thought", roles: contract.NavigationRoles(), want: kindNote},
		{name: "no rules file", noteType: "thought", roles: none.NavigationRoles(), want: kindThought},
		{name: "no type", roles: contract.NavigationRoles(), want: kindNote},
		{name: "no type and no roles", want: kindNote},
	} {
		if got := kindOf(&lexical.Result{NoteType: tt.noteType}, tt.roles); got != tt.want {
			t.Errorf("%s: kindOf(%q) = %q, want %q", tt.name, tt.noteType, got, tt.want)
		}
	}
}
