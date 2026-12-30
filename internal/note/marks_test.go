package note_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/wording"
)

// thoughtRules is the shared rules file with type: writing as the thought.
func thoughtRules(t *testing.T) *schema.Contract {
	t.Helper()
	return rules(t, "[types.thought]\nrole = \"thought\"\n", "[types.thought]\n", "[types.writing]\n", "[types.writing]\nrole = \"thought\"\n")
}

type keptMark struct {
	ID   string          `json:"id"`
	Note string          `json:"note"`
	Seen json.RawMessage `json:"seen"`
}

// keep makes a mark through the route the page sends it to.
func keep(t *testing.T, h http.Handler, body string) keptMark {
	t.Helper()
	var made keptMark
	sendJSON(t, h, http.MethodPost, mark.MarkPath, body, &made)
	return made
}

// openItems is the rows of a list of marks and thoughts: each one's name, with
// the opening sentence under it.
func openItems(body string) []string {
	var rows []string
	for _, row := range strings.Split(body, `class="y-openitem"`)[1:] {
		name := regexp.MustCompile(`(?s)y-openitem__name[^>]*>(.*?)</(?:a|div|p)>`).FindStringSubmatch(row)
		if name == nil {
			rows = append(rows, "a row with no name")
			continue
		}
		words := strings.Join(strings.Fields(anyTag.ReplaceAllString(name[1], "")), " ")
		if m := regexp.MustCompile(`(?s)y-openitem__opening[^>]*>(.*?)</p>`).FindStringSubmatch(row); m != nil {
			words += ": " + html.UnescapeString(strings.TrimSpace(anyTag.ReplaceAllString(m[1], "")))
		}
		rows = append(rows, words)
	}
	return rows
}

func TestTheMarksPageListsQuestionsAndDraftedThoughts(t *testing.T) {
	const ruby = "<ruby>辞書<rt>じしょ</rt></ruby>はここにあります。次の文。"
	root := writeNotes(t, map[string]string{
		"Notes/Source.md":    "# Source\n\n## Cancel\n\nCancelling is a signal. It needs help.\n\n## Wait\n\n" + ruby + "\n",
		"Notes/Other.md":     "# Other\n\n## Part\n\nOther's opening. And more.\n",
		"Writing/Zed.md":     "---\ntype: writing\ndraft: true\ncreated: 2026-03-01\nbased_on: \"[[Other]]\"\n---\n# On other\n\nThought one. More.\n",
		"Writing/Alpha.md":   "---\ntype: writing\ndraft: true\ncreated: 2026-03-03\nbased_on: \"[[Source#Cancel]]\"\n---\n# On cancel\n\nThought two. More.\n",
		"Writing/Undated.md": "---\ntype: writing\ndraft: true\nupdated: 2026-12-31\n---\n# No day\n\nThought three.\n",
		"Writing/Settled.md": "---\ntype: writing\ncreated: 2026-03-03\n---\n# Settled\n",
	})
	from := sources(t, root, thoughtRules(t))
	on := func(day int) time.Time { return time.Date(2026, 3, day, 0, 0, 0, 0, time.UTC) }
	from.Marks = func() ([]machinemarks.Mark, error) {
		return []machinemarks.Mark{
			{Kind: machinemarks.Question, Path: "Notes/Source.md", Anchor: "cancel", At: on(2)},
			{Kind: machinemarks.Question, Path: "Notes/Source.md", Anchor: "wait", At: on(2)},
			{Kind: machinemarks.Question, Path: "Notes/Other.md", Anchor: "part", At: on(4)},
			{Kind: machinemarks.Question, Path: "Notes/Source.md", At: on(5)},
		}, nil
	}
	h := handlerOf(from)
	const (
		part, cancel, wait       = "Other › Part: Other's opening.", "Source › Cancel: Cancelling is a signal.", "Source › Wait: 辞書はここにあります。"
		onOther, onCancel, noDay = "On other: Thought one.", "On cancel: Thought two.", "No day: Thought three."
	)
	newest := []string{"Source", part, onCancel, cancel, wait, onOther, noDay}
	for query, want := range map[string]struct {
		pressed string
		rows    []string
	}{
		"":                {"Newest first", newest},
		"?order=sideways": {"Newest first", newest},
		"?order=oldest":   {"Oldest first", []string{onOther, cancel, wait, onCancel, part, "Source", noDay}},
		"?order=source":   {"By note", []string{"Part: Other's opening.", onOther, "Whole note", onCancel, "Cancel: Cancelling is a signal.", "Wait: 辞書はここにあります。", noDay}},
	} {
		body := page(t, h, "/marks"+query, inEnglish)
		if diff := cmp.Diff(want.rows, openItems(body)); diff != "" {
			t.Errorf("GET /marks%s lists (-want +got):\n%s", query, diff)
		}
		pressed := regexp.MustCompile(`aria-pressed="true">([^<]*)<`).FindAllStringSubmatch(between(t, body, `data-choices="order"`, "</form>"), -1)
		if len(pressed) != 1 || pressed[0][1] != want.pressed {
			t.Errorf("GET /marks%s presses %v, want only %q", query, pressed, want.pressed)
		}
	}
	body := page(t, h, "/marks", inEnglish)
	holds(t, "the marks page", body, ">2026-03-03<", `<a href="/notes/Notes/Source.md#cancel">Source › Cancel</a>`, `<a href="/notes/Notes/Other.md">Other</a>`)
	lacks(t, "the marks page", body, "2026-12-31", "[[", "Settled")
	rail, _ := sidebarOf(t, body)
	holds(t, "the way to the marks", between(t, rail, `href="/marks"`, "</a>"), ">7<")
}

// A mark outlives the place it was made on, and only the reader removes it.
func TestAMarkWhoseNoteOrSectionIsGoneIsKeptUntilTheReaderRemovesIt(t *testing.T) {
	const rel, words = "Lost <note>.md", "# Own title\n\n## Chapter\n\nWords.\n"
	for _, noteGone := range []bool{false, true} {
		t.Run(fmt.Sprintf("note gone %v", noteGone), func(t *testing.T) {
			root := writeNotes(t, map[string]string{rel: words})
			from := sources(t, root, nil)
			h, kept := keepingMarks(t, from, t.TempDir())
			made := keep(t, h, `{"kind":"question","path":"`+rel+`","anchor":"chapter"}`)
			missing, shown := "Section not found", []string{"Own title", "#chapter"}
			if noteGone {
				missing, shown = "Note not found", []string{"Lost &lt;note&gt;.md"}
				if err := os.Remove(filepath.Join(root, rel)); err != nil {
					t.Fatal(err)
				}
			} else {
				write(t, root, rel, strings.Replace(words, "Chapter", "Renamed", 1))
			}
			from.Snapshot = scan(t, from.Source, nil).Current
			lists := handlerOf(from)
			for _, target := range []string{"/", "/marks"} {
				body := page(t, lists, target, inEnglish)
				holds(t, target, body, append(shown, missing, "y-openitem__lost")...)
				lacks(t, target, body, `href="/notes/Lost%20%3Cnote%3E.md#chapter"`)
				if got := strings.Contains(body, `href="/notes/Lost%20%3Cnote%3E.md"`); got == noteGone {
					t.Errorf("GET %s links the note = %v, and the note is gone = %v", target, got, noteGone)
				}
			}
			if !noteGone {
				holds(t, "the note", page(t, lists, "/notes/Lost%20%3Cnote%3E.md"), `data-mnote="`+made.ID+`"`)
			}
			holds(t, "/marks", page(t, lists, "/marks", inEnglish), `data-mark-act="delete">Delete<`)
			if held, err := kept.Questions(); err != nil || len(held) != 1 || held[0].Path != rel || held[0].Anchor != "chapter" {
				t.Fatalf("the marks kept = %+v, %v; want the one that lost its place, as it was made", held, err)
			}
			sendJSON(t, h, http.MethodDelete, mark.MarkPath+"/"+made.ID, `{"seen":`+string(made.Seen)+`}`, nil)
			if held, err := kept.Questions(); err != nil || len(held) != 0 {
				t.Errorf("the marks kept after the reader removed it = %+v, %v", held, err)
			}
		})
	}
}

func TestTheDeskShowsTheNewestMarksInTheOrderTheyWereLeft(t *testing.T) {
	from := sources(t, writeNotes(t, map[string]string{
		"A.md": "# Z title\n\n## Alpha\n\n## Beta\n", "B.md": "# A title\n", "Newest.md": "words\n", "Oldest.md": "words\n",
	}), nil)
	on := func(day int) time.Time { return time.Date(2026, 9, day, 0, 0, 0, 0, time.UTC) }
	from.Marks = func() ([]machinemarks.Mark, error) {
		return []machinemarks.Mark{
			{Kind: machinemarks.Question, Path: "Oldest.md", At: on(6)}, {Kind: machinemarks.Question, Path: "B.md", At: on(7)},
			{Kind: machinemarks.Question, Path: "A.md", Anchor: "beta", At: on(7)}, {Kind: machinemarks.Question, Path: "A.md", Anchor: "alpha", At: on(7)},
			{Kind: machinemarks.Question, Path: "Newest.md", At: on(8)},
		}, nil
	}
	got := openItems(deskBlock(t, page(t, handlerOf(from), "/"), "marks"))
	if diff := cmp.Diff([]string{"Newest", "Z title › Alpha", "Z title › Beta", "A title"}, got); diff != "" {
		t.Errorf("the desk lists (-want +got):\n%s", diff)
	}
}

func TestMarksThatCannotBeReadAreSaidAndNotCalledNone(t *testing.T) {
	from := sources(t, writeNotes(t, map[string]string{"n.md": "words\n"}), nil)
	from.Marks = func() ([]machinemarks.Mark, error) { return nil, errors.New("bad marks file") }
	h := handlerOf(from)
	for _, target := range []string{"/", "/marks"} {
		body := page(t, h, target, inEnglish)
		holds(t, target, body, html.EscapeString(wording.QuestionUnavailable.In(inEnglish)))
		lacks(t, target, body, html.EscapeString(wording.MarksNone.In(inEnglish)), "bad marks file")
	}
}

const markedNote = "---\ntype: lesson\n---\n# Marked\n\nIntro.\n\n## First\n\nThe topic particle marks the topic. A second sentence follows.\n\n" +
	"> [!question]- What happens?\n> It stops.\n\n- a list item\n\n## Second\n\nPlain.\n\n##\n\nUnder nothing.\n"

// sectionsOf is the opening, the first section and the second of markedNote.
func sectionsOf(t *testing.T, body string) (title, first, second string) {
	t.Helper()
	title = between(t, body, `<h1 id="marked"`, ` id="first"`)
	first = between(t, body, ` id="first"`, ` id="second"`)
	return title, first, between(t, body, ` id="second"`, "</article>")
}

func TestTheNoteDrawsTheReadersMarksWhereTheyStand(t *testing.T) {
	root := writeNotes(t, map[string]string{"Marked.md": markedNote})
	configDir := t.TempDir()
	h, _ := keepingMarks(t, sources(t, root, thoughtRules(t)), configDir)
	highlight := keep(t, h, `{"kind":"highlight","path":"Marked.md","anchor":"first","quote":"The topic particle"}`)
	thought := keep(t, h, `{"kind":"thought","path":"Marked.md","anchor":"first","quote":"marks the topic","body":"why <b>this</b>?"}`)
	passage := keep(t, h, `{"kind":"question","path":"Marked.md","anchor":"first","quote":"a list item"}`)
	about := keep(t, h, `{"kind":"thought","path":"Marked.md","anchor":"second","body":"about all of it"}`)
	sentence := keep(t, h, `{"kind":"thought","path":"Marked.md","anchor":"first","quote":"A second sentence follows.","body":"mine"}`)
	question := keep(t, h, `{"kind":"question","path":"Marked.md","anchor":"second"}`)

	// The next day is another process over the same folder.
	h, _ = keepingMarks(t, sources(t, root, thoughtRules(t)), configDir)
	title, first, second := sectionsOf(t, page(t, h, "/notes/Marked.md"))
	holds(t, "the first section", first,
		`<mark id="mark-`+highlight.ID+`" class="y-mark" data-mark="`+highlight.ID+`" data-kind="highlight" data-state="highlight" tabindex="0" aria-label="劃線：The topic particle">The topic particle</mark>`,
		`data-mark="`+thought.ID+`" data-kind="thought"`, thought.Note, passage.Note+"</li>",
		"why &lt;b&gt;this&lt;/b&gt;?", `data-section-anchor="first" aria-pressed="false"`)
	lacks(t, "the first section", first, "<b>this</b>", `data-mnote="`+highlight.ID+`"`, "data-changed")
	holds(t, "the second section", second, about.Note, `data-text="about all of it"`, `aria-label="疑問：整節"`, `data-section-anchor="second" aria-pressed="true"`)
	lacks(t, "the second section", second, `<mark class="y-mark"`)
	lacks(t, "the title", title, "data-mnote")
	if got := strings.Count(first+second, "data-section-margin"); got != 2 {
		t.Errorf("the page draws %d margins, want one for each section with a name", got)
	}

	sendJSON(t, h, http.MethodPatch, mark.MarkPath+"/"+question.ID, `{"seen":`+string(question.Seen)+`,"resolved":true}`, nil)
	write(t, root, "Marked.md", strings.Replace(markedNote, "A second sentence follows.", "Something else entirely.", 1))
	h, _ = keepingMarks(t, sources(t, root, thoughtRules(t)), configDir)
	_, first, second = sectionsOf(t, page(t, h, "/notes/Marked.md"))
	holds(t, "the resolved question", second, `data-mnote="`+question.ID+`"`, `data-section-anchor="second" aria-pressed="false"`)
	holds(t, "the thought about words that changed", first, `data-mnote="`+sentence.ID+`"`, "data-changed", `data-text="原文已變動"`)
	lacks(t, "the first section", first, `<mark id="mark-`+sentence.ID+`"`)
	holds(t, "the marks page", page(t, h, "/marks?kind=thought", inEnglish), html.EscapeString(wording.MarksChanged.In(inEnglish)))
	resolved := page(t, h, "/marks?kind=resolved", inEnglish)
	holds(t, "the resolved questions", resolved, `data-mark-row="`+question.ID+`"`)
	lacks(t, "the resolved questions", resolved, `data-mark-row="`+passage.ID+`"`)
}

func TestAMarkOnADrillCardStandsAfterTheCard(t *testing.T) {
	h, _ := keepingMarks(t, sources(t, writeNotes(t, map[string]string{
		"Writing/L.md": "---\ntype: lesson\nslug: l\n---\nwords\n",
		"System/slots/l.yaml": "lesson: L\nslug: l\ntitle: L\npatterns:\n  - id: p1\n    template: \"{A}\"\n    gloss_zh: \"{A}\"\n    slots:\n" +
			"      A: {label_zh: \"甲\", color: topic, fills: [{jp: 一, reading: いち, zh: 一}, {jp: 二, reading: に, zh: 二}]}\n",
	}), rules(t)), t.TempDir())
	card := keep(t, h, `{"kind":"question","path":"Writing/L.md","anchor":"slot-pattern-1"}`)
	_, after, _ := strings.Cut(between(t, page(t, h, "/notes/Writing/L.md"), `<article class="y-slotcard"`, "</aside>"), "</article>")
	if !strings.HasPrefix(strings.TrimSpace(after), "<aside") || !strings.Contains(after, `data-mnote="`+card.ID+`"`) {
		t.Errorf("after the card stands %.300q, want its question", after)
	}
}

// The page keeps a bookmark, and offers a section's marks, only at a place the
// routes take.
func TestEveryPlaceOfferedForABookmarkIsOneTheRouteAccepts(t *testing.T) {
	const kanji, letters = "漢", "a"
	atLimit, over := strings.Repeat(kanji, 85)+letters, strings.Repeat(kanji, 86)
	block := "^" + strings.Repeat(letters, 256)
	h, _ := keepingMarks(t, sources(t, writeNotes(t, map[string]string{
		"n.md":     "## Plain\n\nWords. ^safe\n\n## " + atLimit + "\n\n## " + over + "\n\nWords. " + block + "\n\nWords. ^a/b?c\n\nWords. ^q\"x\n",
		"other.md": "words\n",
	}), thoughtRules(t)), t.TempDir())
	if drawn := page(t, h, "/notes/n.md"); !strings.Contains(drawn, `data-section-anchor="`+atLimit+`"`) || strings.Contains(drawn, `data-section-anchor="`+over+`"`) {
		t.Error("want a section offered for marking exactly where a mark can name it")
	}
	offered := map[string]bool{}
	for _, tag := range regexp.MustCompile(`<[^>]* id="([^"]*)"[^>]*>`).FindAllStringSubmatch(page(t, h, "/notes/n.md"), -1) {
		offered[tag[1]] = strings.Contains(tag[0], " data-mark-anchor")
	}
	for anchor, want := range map[string]bool{"plain": true, "^safe": true, atLimit: true, over: false, block: false, "^a/b?c": false, "^q&#34;x": false} {
		if offered[anchor] != want {
			t.Errorf("the page offers a bookmark at %.40q = %v, want %v", anchor, offered[anchor], want)
		}
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPut, mark.BookmarkPath, strings.NewReader(`{"path":"n.md","identity":"`+identityOf("")+`","anchor":"`+strings.ReplaceAll(anchor, "&#34;", `\"`)+`"}`))
		request.Header.Set("Content-Type", "application/json")
		got := httptest.NewRecorder()
		h.ServeHTTP(got, request)
		if (got.Code < http.StatusBadRequest) != want {
			t.Errorf("the route answers a bookmark at %.40q with %d", anchor, got.Code)
		}
	}
	// Beside another note an anchor grows by its column's prefix.
	column := between(t, page(t, h, "/compare/n.md?with=other.md"), `id="compare-a"`, `id="compare-b"`)
	if tag := between(t, column, ` id="a-`+atLimit+`"`, ">"); strings.Contains(tag, "data-mark-anchor") {
		t.Errorf("the compare page offers a bookmark at an anchor too long for the route: %.80s", tag)
	}
}

func TestAFolderThatCannotBeWrittenToOffersNoButtonToWriteInIt(t *testing.T) {
	root := writeNotes(t, map[string]string{"Marked.md": markedNote})
	from := sources(t, root, thoughtRules(t))
	lock(t, root, ".")
	if err := os.Chmod(root, 0o500); err != nil { // #nosec G302 -- read and entered, not written to
		t.Fatal(err)
	}
	h, _ := keepingMarks(t, from, t.TempDir())
	body := page(t, h, "/notes/Marked.md")
	lacks(t, "the page", body, "data-section-thought")
}

func TestALessonTheReaderFinishedSaysSo(t *testing.T) {
	from := sources(t, writeNotes(t, map[string]string{"done.md": "words\n", "open.md": "words\n"}), nil)
	from.Finished = func() map[string]bool { return map[string]bool{"done.md": true} }
	h := handlerOf(from)
	holds(t, "the finished note", between(t, page(t, h, "/notes/done.md"), `data-finish-control="done.md"`, "</button>"), `aria-pressed="true"`)
	holds(t, "the other", between(t, page(t, h, "/notes/open.md"), `data-finish-control="open.md"`, "</button>"), `aria-pressed="false"`)
	lacks(t, "a page of a program that keeps no such thing", page(t, open(t, writeNotes(t, map[string]string{"a.md": "words\n"}), nil), "/notes/a.md"), "data-finish-control")
}
