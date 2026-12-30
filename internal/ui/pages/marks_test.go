package pages

import (
	"slices"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/wording"
)

func drawMarks(t *testing.T, view *MarksView) string {
	t.Helper()
	return draw(t, Marks(*view, layouts.Chrome{Lang: wording.En}))
}

// A row says what was marked, in whose words, where it lies, and offers what
// can be done with that kind of mark.
func TestAMarkIsListedWithWhatCanBeDoneToIt(t *testing.T) {
	t.Parallel()
	view := MarksView{List: fullMarks(), Order: MarksNewest, MarkRoutes: "/mark"}
	view.List.Groups[0].Items[0].Language = "ja"
	view.List.Groups[0].Items[0].Quote += strings.Repeat("字", quoteRunes)
	page := drawMarks(t, &view)
	contains(t, page, `data-marks-copy="/marks/copy" data-withheld`, `data-marks-endpoint="/mark"`, "data-marks-status")
	rows := strings.Split(page, `<div class="y-openitem"`)[1:]
	if len(rows) != 4 {
		t.Fatalf("%d rows, want 4", len(rows))
	}
	for i, want := range []struct{ has, acts []string }{
		{[]string{`data-mark-row="0a"`, `href="/notes/a.md#mark-0a" lang="ja">Reads everything.`, "…", "It does not.", "Second look"}, []string{"copy", "delete"}},
		{[]string{`data-mark-row="0b"`, `href="/notes/a.md#b"`, "The second pass."}, []string{"resolve", "copy", "delete"}},
		{[]string{`data-mark-kind="resolved"`, ">gone<", "gone.md"}, []string{"reopen", "delete"}},
		{[]string{">Draft<", `href="/notes/t.md"`, `<a href="/notes/a.md">A</a>`, "<span>unwritten</span>"}, nil},
	} {
		contains(t, rows[i], want.has...)
		for _, act := range []string{"resolve", "reopen", "copy", "delete"} {
			if got := strings.Contains(rows[i], `data-mark-act="`+act+`"`); got != slices.Contains(want.acts, act) {
				t.Errorf("row %d offers to %s: %v", i, act, got)
			}
		}
	}
	lacks(t, rows[3], "data-mark-row")

	view.List.Changeable = false
	lacks(t, drawMarks(t, &view), `data-mark-act="delete"`, `data-mark-act="resolve"`)
	desk := draw(t, MarksBlock(fullMarks(), wording.En))
	contains(t, desk, `data-desk-item`, `href="/marks"`)
	lacks(t, desk, "data-mark-act")
}

func TestMarksThatCannotBeListedSaySo(t *testing.T) {
	t.Parallel()
	empty := drawMarks(t, &MarksView{List: MarkList{Empty: "No marks yet."}, Order: MarksNewest})
	contains(t, empty, "No marks yet.")
	lacks(t, empty, "data-marks-copy")
	fault := drawMarks(t, &MarksView{List: MarkList{Empty: "No marks yet.", Fault: "The file is unreadable."}, Order: MarksNewest})
	contains(t, fault, "The file is unreadable.")
	lacks(t, fault, "No marks yet.")
}

// Choosing a kind keeps the order and the other way round, and what the page
// offers is what its address accepts.
func TestTheMarksPageKeepsBothChoices(t *testing.T) {
	t.Parallel()
	view := MarksView{List: fullMarks(), Kind: MarkThought, Order: MarksOldest}
	page := drawMarks(t, &view)
	kinds := between(t, page, `data-choices="kind"`, "</form>")
	contains(t, kinds, `<input type="hidden" name="order" value="oldest">`, `name="kind" value="thought" aria-pressed="true"`, `name="kind" value="" aria-pressed="false"`)
	orders := between(t, page, `data-choices="order"`, "</form>")
	contains(t, orders, `<input type="hidden" name="kind" value="thought">`, `name="order" value="oldest" aria-pressed="true"`)
	contains(t, page, `data-marks-copy="/marks/copy?kind=thought"`)
	for _, kind := range MarkKinds {
		contains(t, kinds, `value="`+string(ParseMarkKind(string(kind)))+`"`)
	}
	for _, order := range MarkOrders {
		contains(t, orders, `value="`+string(ParseMarkOrder(string(order)))+`"`)
	}
	if kind, order := ParseMarkKind("x"), ParseMarkOrder("x"); kind != "" || order != MarksNewest {
		t.Errorf("an address the page never wrote chooses %q and %q", kind, order)
	}
}

// A mark is laid into a page of sanitised text, so nothing the reader wrote
// may leave its attribute.
func TestAMarkInTheTextCarriesTheReadersWordsAsText(t *testing.T) {
	t.Parallel()
	const hostile = `"><script>alert(1)</script>`
	for _, mark := range []MarkNote{
		{ID: hostile, Kind: hostile, Words: hostile, Quote: hostile, Changed: true, Day: now, Lang: wording.En},
		{ID: "a", Kind: "question", Quote: hostile, Section: true, Anchor: hostile, Lang: wording.En},
	} {
		note, err := mark.NoteHTML(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		span := mark.Span(3, 9)
		if whole := note + span.First + span.Rest; strings.Contains(whole, "<script") || !strings.Contains(whole, "alert(1)") {
			t.Errorf("the mark is written as %s", whole)
		}
	}

	resolved := MarkNote{ID: "0a", Kind: "question", Resolved: true, Words: "Why?", Lang: wording.En}
	span := resolved.Span(3, 9)
	if span.Start != 3 || span.End != 9 {
		t.Errorf("the mark covers %d to %d", span.Start, span.End)
	}
	contains(t, span.First, `id="mark-0a"`, `data-state="resolved"`, `tabindex="0"`, `aria-describedby="mn-0a"`, "Why?")
	lacks(t, span.Rest, "id=", "tabindex")
	plain := MarkNote{ID: "0b", Kind: "highlight", Quote: "q", Lang: wording.En}
	lacks(t, plain.Span(0, 1).First, "aria-describedby")
	if note, err := plain.NoteHTML(t.Context()); err != nil || note != "" {
		t.Errorf("a plain highlight has the note %q, %v", note, err)
	}
	// Its passage is gone from the text, so the note is all that shows it.
	plain.Changed = true
	if note, err := plain.NoteHTML(t.Context()); err != nil || !strings.Contains(note, "mn-0b") {
		t.Errorf("a highlight whose passage changed has the note %q, %v", note, err)
	}
	for anchor, want := range map[string]wording.Phrase{"": wording.WholeSource, SlotPatternID(0): wording.SlotMachineLabel, "slot-pattern-x": wording.MarksWholeSection} {
		if got := (&MarkNote{Section: true, Anchor: anchor, Lang: wording.En}).place(); got != want.In(wording.En) {
			t.Errorf("a mark on %q is said to be on %q", anchor, got)
		}
	}
}
