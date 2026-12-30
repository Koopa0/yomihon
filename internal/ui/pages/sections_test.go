package pages

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/wording"
)

const sectionBody = `<p>lede</p><h3 id="first" data-level="2">First &amp; <em>one</em></h3><p id="held">text</p>` +
	`<details class="callout" data-callout="question"><summary>Q</summary><p>A</p></details>` +
	`<details class="callout" data-callout="question" open><summary>Q</summary></details>` +
	`<details class="callout" data-callout="note"><summary>N</summary></details>` +
	`<h4 id="folded">Not the author's</h4><h3 id="second" data-level="2">Second</h3><article aria-labelledby="card"><p>quoted</p></article><p>end`

func sectionPlan() *SectionPlan {
	return &SectionPlan{
		Lang: wording.En, RelPath: "Notes/Probe.md", Marks: true,
		Sections: map[string]SectionMargin{"first": {Text: "First"}, "second": {Text: "Second"}},
	}
}

func inject(t *testing.T, body string, plan *SectionPlan) string {
	t.Helper()
	got, err := InjectSections(t.Context(), body, plan)
	if err != nil {
		t.Fatalf("InjectSections: %v", err)
	}
	return got
}

// The body has been sanitised already: laying the margins over it adds them
// and moves no byte of what the author wrote.
func TestSectionsAreLaidOverTheBodyWithoutTouchingIt(t *testing.T) {
	t.Parallel()
	plan := sectionPlan()
	plan.Own = true
	got := inject(t, sectionBody, plan)
	if rows, asks := strings.Count(got, `class="y-sect"`), strings.Count(got, `class="y-predict"`); rows != 2 || asks != 1 {
		t.Errorf("%d margins and %d prompts, want the two planned headings and the one closed question: %s", rows, asks, got)
	}
	inOrder(t, got, `class="y-predict"`, `<details class="callout" data-callout="question"><summary>`)
	for _, added := range []string{`<div class="y-sect">`, `(?s)<div class="y-margin".*?</div></div>`, `(?s)<p class="y-predict".*?</p>`} {
		got = regexp.MustCompile(added).ReplaceAllString(got, "")
	}
	if got != sectionBody {
		t.Errorf("the body came back as\n%s\nwant\n%s", got, sectionBody)
	}

	nothing := sectionPlan()
	nothing.Marks = false
	for _, plan := range []*SectionPlan{nil, nothing} {
		if got := inject(t, sectionBody, plan); got != sectionBody {
			t.Errorf("with nothing to add the body came back as %s", got)
		}
	}
}

func TestASectionMarginCarriesWhatTheReaderDidThere(t *testing.T) {
	t.Parallel()
	plan := sectionPlan()
	plan.PlaceAnchor = "held"
	plan.Cards = map[string][]string{"card": {`<aside id="on-card"></aside>`}}
	plan.Sections["first"] = SectionMargin{
		Text: "First", Marked: true, MarkedOn: time.Date(2026, 11, 10, 9, 30, 0, 0, time.UTC), Line: 7,
		Notes:    []string{`<aside id="a"></aside>`, `<aside id="b"></aside>`},
		Thoughts: []ThoughtLine{{Href: "/notes/T1.md", Opening: `A "thought".`, Language: "ja", On: time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)}, {Href: "/notes/T2.md", Opening: "Undated."}},
	}
	got := inject(t, sectionBody, plan)
	first := between(t, got, `<div class="y-sect" data-source-line="7">`, `<p id="held">`)
	inOrder(t, first, `data-section-anchor="first" aria-pressed="true"`, `<time class="y-margin__date" data-section-date datetime="2026-11-10">`,
		`<time datetime="2026-10-31">`, `href="/notes/T1.md" aria-label="A &#34;thought&#34;."`, `lang="ja"`, `href="/notes/T2.md"`,
		`data-section-bookmark data-text=`, `</div><aside id="a"></aside><aside id="b"></aside></div>`)
	second := between(t, got, `id="second"`, `<article`)
	inOrder(t, second, `data-section-anchor="second" aria-pressed="false"`, `data-section-date hidden`, `data-section-bookmark hidden`)
	contains(t, got, `</article><aside id="on-card"></aside>`)

	plan.Marks = false
	got = inject(t, sectionBody, plan)
	lacks(t, got, "data-section-mark ", "y-predict", `id="second" data-level="2">Second</h3><div`)
	contains(t, got, "Undated.")
}

// A question is asked about the section it stands in, or about the note where
// it stands above every section.
func TestAClosedQuestionLeadsToAPlaceToAnswer(t *testing.T) {
	t.Parallel()
	const question = `<details data-callout="question"><summary>Q</summary></details>`
	const heading = `<h3 id="first" data-level="2">First</h3>`
	plan := sectionPlan()
	plan.Own = true
	for anchor, body := range map[string]string{"": question + heading, "first": heading + question} {
		contains(t, between(t, inject(t, body, plan), `class="y-predict"`, "</p>"), `<button type="button"`, `data-section-thought data-section-anchor="`+anchor+`"`, "disabled")
	}
}
