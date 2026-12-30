package pages

import (
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/wording"
)

// drawnRow is one row as the page draws it for a reader who can change marks.
func drawnRow(t *testing.T, m *MarkItem) string {
	t.Helper()
	return renderShelf(t, markRow(*m, true, wording.En, false))
}

// inOrder fails unless page carries every one of wants, one after another.
func inOrder(t *testing.T, page string, wants ...string) {
	t.Helper()
	at := 0
	for _, want := range wants {
		i := strings.Index(page[at:], want)
		if i < 0 {
			t.Fatalf("the row lacks %q after offset %d, in order: %s", want, at, page)
		}
		at += i
	}
}

// A mark is read for what it stands on: a passage is the row's name and its way
// to the words, with the reader's own under it and where it is from last. A mark
// of a whole section, and a note, have no passage, so where they are names them.
func TestARowIsNamedByWhatTheMarkStandsOn(t *testing.T) {
	t.Parallel()
	passage := drawnRow(t, &MarkItem{
		ID: "a", Kind: MarkThought, When: "2026-11-10", Href: "/notes/g.md#mark-a", Language: "en",
		Quote: "main takes one value.", Words: "Two, with a buffer.", Title: "G04", Place: RowPlace{Text: "Wait", Language: "en"},
	})
	inOrder(t, passage, `data-mark-kind="thought"`, `>Thought</span>`, `datetime="2026-11-10"`,
		`href="/notes/g.md#mark-a" lang="en">main takes one value.</a>`,
		`<p class="y-openitem__words">Two, with a buffer.</p>`,
		`<p class="y-openitem__from" lang="en">`, `>G04</span>`, `>Wait</span>`)

	draft := drawnRow(t, &MarkItem{
		Kind: MarkThought, Draft: true, When: "2026-10-31", Href: "/notes/t.md", Title: "On cancelling",
		Opening: "I thought cancel() had stopped it.", Sources: []MarkSource{{Text: "Pipelines › Cancel", Href: "/notes/p.md#cancel"}},
	})
	inOrder(t, draft, `>Thought</span>`, `>Draft</span>`, `href="/notes/t.md"`, `>On cancelling</span>`,
		`<p class="y-openitem__opening">I thought cancel() had stopped it.</p>`,
		`<span>Sources</span> <a href="/notes/p.md#cancel">Pipelines › Cancel</a>`)
	if strings.Contains(draft, "data-mark-act") {
		t.Errorf("a note is offered the actions of a mark: %s", draft)
	}
	if got := strings.Count(draft, "<a "); got != 2 {
		t.Errorf("the note's row has %d links, want its name and its one source: %s", got, draft)
	}
}

// What a row offers follows what the mark is and what may be done with it: only a
// question is resolved, only a resolved one reopened, a mark of a withheld note
// is not copied, and nothing is changed where nothing can be written. A row whose
// note is gone leads nowhere and can still be deleted.
func TestARowOffersWhatCanBeDoneWithItsMark(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name       string
		item       MarkItem
		changeable bool
		want       string
	}{
		{"an open question", MarkItem{ID: "a", Kind: MarkQuestion, Copyable: true}, true, "resolve copy delete"},
		{"a resolved question", MarkItem{ID: "a", Kind: MarkResolved, Copyable: true}, true, "reopen copy delete"},
		{"a highlight", MarkItem{ID: "a", Kind: MarkHighlight, Copyable: true}, true, "copy delete"},
		{"a mark in a withheld note", MarkItem{ID: "a", Kind: MarkThought}, true, "delete"},
		{"a mark where nothing can be written", MarkItem{ID: "a", Kind: MarkQuestion, Copyable: true}, false, "copy"},
		{"a mark whose note is gone", MarkItem{ID: "a", Kind: MarkHighlight, Copyable: true, Lost: "Note not found"}, true, "copy delete"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.item.Title = "Lost <note>.md"
			row := renderShelf(t, markRow(tt.item, tt.changeable, wording.En, false))
			var got []string
			for _, act := range strings.Split(row, `data-mark-act="`)[1:] {
				name, _, _ := strings.Cut(act, `"`)
				got = append(got, name)
			}
			if strings.Join(got, " ") != tt.want {
				t.Errorf("the row offers %v, want %q", got, tt.want)
			}
			if strings.Contains(row, "<a ") || !strings.Contains(row, "Lost &lt;note&gt;.md") {
				t.Errorf("a row that leads nowhere is not plain text: %s", row)
			}
			if desk := renderShelf(t, markRow(tt.item, tt.changeable, wording.En, true)); strings.Contains(desk, "data-mark-act") {
				t.Errorf("the desk offers actions: %s", desk)
			}
		})
	}
}

// Choosing a kind keeps the order and choosing an order keeps the kind, with no
// script: each form carries what the other has chosen, and the one in force is
// the one pressed.
func TestChoosingInOneGroupKeepsTheOther(t *testing.T) {
	t.Parallel()
	view := MarksView{Kind: MarkHighlight, Order: MarksOldest}
	kinds := renderShelf(t, choices(view.kinds(wording.En), MarksAddress))
	orders := renderShelf(t, choices(view.orders(wording.En), MarksAddress))
	for form, wants := range map[string][]string{
		kinds:  {`method="get" action="/marks" role="group" aria-labelledby="choices-kind"`, `<input type="hidden" name="order" value="oldest">`, `name="kind" value="highlight" aria-pressed="true">Highlight<`, `name="kind" value="" aria-pressed="false">All<`},
		orders: {`<input type="hidden" name="kind" value="highlight">`, `name="order" value="oldest" aria-pressed="true">Oldest first<`},
	} {
		for _, want := range wants {
			if !strings.Contains(form, want) {
				t.Errorf("the form lacks %q: %s", want, form)
			}
		}
		if got := strings.Count(form, `aria-pressed="true"`); got != 1 {
			t.Errorf("%d choices are pressed, want one: %s", got, form)
		}
	}
	if plain := renderShelf(t, choices((&MarksView{Order: MarksNewest}).kinds(wording.En), MarksAddress)); strings.Contains(plain, "hidden") {
		t.Errorf("the page as it opens carries a choice nobody made: %s", plain)
	}
}

func TestOnlyTheClosedSetsAreReadFromARequest(t *testing.T) {
	t.Parallel()
	for value, want := range map[string]MarkOrder{
		"": MarksNewest, "newest": MarksNewest, "source": MarksByNote, "oldest": MarksOldest,
		"Oldest": MarksNewest, "random": MarksNewest, "source,oldest": MarksNewest,
	} {
		if got := ParseMarkOrder(value); got != want {
			t.Errorf("ParseMarkOrder(%q) = %q, want %q", value, got, want)
		}
	}
	for value, want := range map[string]MarkKind{
		"": "", "question": MarkQuestion, "thought": MarkThought, "highlight": MarkHighlight, "resolved": MarkResolved, "Question": "", "all": "",
	} {
		if got := ParseMarkKind(value); got != want {
			t.Errorf("ParseMarkKind(%q) = %q, want %q", value, got, want)
		}
	}
}
