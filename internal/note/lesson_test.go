package note_test

import (
	"html"
	"os"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/wording"
)

const lessonAt = "Writing/lessons/japanese/Lesson.md"

// lessonFiles is a lesson that has everything a lesson can be given (a drill
// sidecar, a link to a concept, words to read aloud), filed at rel.
func lessonFiles(rel, noteType string) map[string]string {
	return map[string]string{
		rel: "---\ntype: " + noteType + "\nslug: jp-l01\n---\n# L01\n\n| A | B |\n|---|---|\n| x | y |\n\n" +
			"After the table.\n\n<!-- read-aloud: ja -->\n<ruby>今日<rt>きょう</rt></ruby>は晴れ。\n\nThe particle [[は]].\n",
		"Concepts/japanese/は.md": "---\ntype: concept\n---\n# は\n\nMarks the topic.\n",
		"System/slots/l01.yaml": "lesson: L01\nslug: jp-l01\ntitle: t\npatterns:\n" +
			"  - id: p1\n    template: \"{A}は {B}です\"\n    gloss_zh: \"A is B\"\n    slots:\n" +
			"      A: {label_zh: \"主題\", color: topic, fills: [{jp: わたし, reading: わたし, zh: 我}]}\n" +
			"      B: {label_zh: \"述語\", color: pred, fills: [{jp: 学生, reading: がくせい, zh: 學生}]}\n",
	}
}

// lessonParts are what the page adds to a lesson: the words to read aloud
// without their readings, the drill, and the concept opened beside the text.
var lessonParts = []string{`data-tts="今日は晴れ。"`, `class="y-slotcard"`, `class="wikilink concept-link"`, "data-concept-sheet"}

func TestOnlyALessonIsGivenItsDrillItsSheetsAndItsVoice(t *testing.T) {
	for _, tt := range []struct {
		name, rel, noteType string
		ungoverned, lesson  bool
		replace             []string
		says                string
	}{
		{name: "a lesson", rel: lessonAt, noteType: "lesson", lesson: true},
		{name: "a unit where no rules file says otherwise", rel: lessonAt, noteType: "unit", ungoverned: true, lesson: true},
		{name: "a template of a lesson", rel: "System/templates/Lesson.md", noteType: "lesson"},
		{name: "another type", rel: lessonAt, noteType: "concept"},
		{
			name: "a lesson when templates cannot be told apart", rel: lessonAt, noteType: "lesson",
			replace: []string{`["System/templates"]`, `["."]`}, says: `invalid artifact policy: templates contains "."`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			contract := rules(t, tt.replace...)
			if tt.ungoverned {
				contract = nil
			}
			body := page(t, open(t, writeNotes(t, lessonFiles(tt.rel, tt.noteType)), contract), "/notes/"+tt.rel)
			holds(t, "the page", html.UnescapeString(body), "After the table.", "<rt>きょう</rt>", `href="/notes/Concepts/japanese/%E3%81%AF.md"`, tt.says)
			if !tt.lesson {
				lacks(t, "the page", body, "data-tts=", "y-slotmachine", "data-concept=", "data-concept-sheet")
				return
			}
			holds(t, "the lesson", body, append(lessonParts, "Marks the topic.")...)
			table, drill, after := strings.Index(body, "</table>"), strings.Index(body, "y-slotmachine"), strings.Index(body, "After the table.")
			if table > drill || drill > after {
				t.Errorf("the drill stands at %d, want it after the table at %d and before the text at %d", drill, table, after)
			}
		})
	}
}

func TestReadAloudWithALanguageThatIsNoneIsLeftOut(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{
		"Lesson.md": "---\ntype: lesson\n---\n<!-- read-aloud: en -->\nSpoken.\n\n<!-- read-aloud: en_US -->\nNot spoken.\n",
	}), nil)
	body := page(t, h, "/notes/Lesson.md")
	holds(t, "the lesson", body, `<div class="y-reading" lang="en">`, "Not spoken.")
	lacks(t, "the lesson", body, "read-aloud:")
	if got := strings.Count(body, `data-tts="`); got != 1 {
		t.Errorf("%d paragraphs can be read aloud, want the one that names a language", got)
	}
}

func TestRulesThatChangedCloseWhatRestsOnThemUntilARestart(t *testing.T) {
	files := lessonFiles(lessonAt, "lesson")
	files["Writing/Odd.md"] = "---\ntype: memorandum\ncreated: 2026-06-01\n---\nbody\n"
	path := contractPath(t)
	h := open(t, writeNotes(t, files), loadContract(t, path))
	holds(t, "the lesson", page(t, h, "/notes/"+lessonAt), lessonParts...)
	holds(t, "the note of an unknown type", page(t, h, "/notes/Writing/Odd.md"), "study-path")

	changed, err := os.ReadFile(path) // #nosec G304 -- the file this test wrote
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(changed, '\n'), 0o600); err != nil { // #nosec G703 -- the file this test wrote
		t.Fatal(err)
	}
	restart := wording.JoinGuide(wording.ContractChanged, wording.RestartYomihon, wording.ZhHant)
	lesson := page(t, h, "/notes/"+lessonAt)
	holds(t, "the lesson after the change", lesson, restart)
	lacks(t, "the lesson after the change", lesson, "data-tts=", "y-slotmachine", "data-concept=", "data-concept-sheet")
	lacks(t, "the note of an unknown type after the change", page(t, h, "/notes/Writing/Odd.md"), "study-path")
	folders := html.UnescapeString(page(t, h, "/folders"))
	holds(t, "the folder index after the change", folders, `href="/folders/Writing"`)
	if got := strings.Count(folders, restart); got != 1 {
		t.Errorf("the folder index says to restart %d times, want once", got)
	}
}
