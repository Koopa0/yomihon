package note_test

import (
	"strings"
	"testing"
)

// Beside the section a thought cites stands its opening sentence.
func TestTheNoteShowsTheThoughtsThatCiteItsSections(t *testing.T) {
	files := map[string]string{
		"Marked.md":   markedNote,
		"On whole.md": "---\ntype: writing\ncreated: 2026-11-02\nbased_on: \"[[Marked]]\"\n---\nI have not grasped the split. Nor this.\n",
		"Lesson.md":   "---\ntype: lesson\nbased_on: \"[[Marked#First]]\"\n---\nNot a thought.\n",
	}
	thoughts := map[string][2]string{
		"zh":     {"我原本以為 cancel() 之後就停了。後來才知道不是。", "我原本以為 cancel() 之後就停了。"},
		"number": {"Go 1.26 did this. It did not.", "Go 1.26 did this."},
		"asked":  {"Who closes it? The sender.", "Who closes it?"},
		"markup": {"I **think** this is `wrong`. Maybe.", "I think this is wrong."},
		"open":   {"an unfinished thought", "an unfinished thought"},
		"long":   {strings.Repeat("字", 200) + "。", strings.Repeat("字", 120) + "…"},
	}
	for name, thought := range thoughts {
		files[name+".md"] = "---\ntype: writing\ncreated: 2026-10-31\nbased_on: \"[[Marked#First]]\"\n---\n" + thought[0] + "\n"
	}
	h, _ := keepingMarks(t, sources(t, writeNotes(t, files), thoughtRules(t)), t.TempDir())
	title, first, second := sectionsOf(t, page(t, h, "/notes/Marked.md"))
	for name, thought := range thoughts {
		holds(t, "the first section", first, `<time datetime="2026-10-31"></time> <a class="y-margin__opening" href="/notes/`+name+`.md" aria-label="`+thought[1]+`"`)
	}
	holds(t, "the question of the first section", first, "看答案前，可以先試著回答", `data-section-thought data-section-anchor="first"`)
	holds(t, "the title", title, `<a class="y-margin__opening" href="/notes/On%20whole.md" aria-label="I have not grasped the split."`)
	lacks(t, "the title and the first section", title+first, "Not a thought", "Lesson.md")
	lacks(t, "the second section", second, "y-margin__opening", "看答案前")
}
