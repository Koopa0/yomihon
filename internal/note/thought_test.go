package note_test

import (
	"html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestTheThoughtPageOffersANoteThatCitesItsSource(t *testing.T) {
	const question = "> [!question]- What happens?\n> It stops.\n"
	root := writeNotes(t, map[string]string{
		"Source.md":             "---\ntype: lesson\n---\n# <img src=x onerror=alert(1)>\n\n## Chapter one\n\nNOT COPIED\n\n" + question + "\n## A | B # C [x] y\n\nWords.\n",
		`Sources/quote" & +.md`: "words\n",
		"long.markdown":         "words\n",
	})
	h := open(t, root, thoughtRules(t))
	for target, want := range map[string]string{
		"/thought/Source.md?section=chapter-one": "[[Source#Chapter one]]\"\n---\n\n看答案前，我的想法：\n",
		"/thought/Source.md?section=a-b-c-x-y":   "[[Source#A B C x y]]\"\n---\n",
		"/thought/Source.md":                     "[[Source]]\"\n---\n",
		"/thought/Sources/quote%22%20&%20+.md":   "[[Sources/quote\\\" & +]]\"\n---\n",
		"/thought/long.markdown":                 "[[long.markdown]]\"\n---\n",
	} {
		body := page(t, h, target)
		got := html.UnescapeString(strings.TrimPrefix(between(t, body, "<code data-thought-markdown>", "</code></pre>"), "<code data-thought-markdown>"))
		if want = "---\ntype: \"writing\"\ndraft: true\nbased_on: \"" + want; got != want {
			t.Errorf("GET %s offers %q, want %q", target, got, want)
		}
		lacks(t, target, body, "<img src=x", "obsidian://")
	}
	for _, target := range []string{"/thought/Source.md?section=nowhere", "/thought/Missing.md"} {
		if got := serve(t, h, target); got.Code != http.StatusNotFound || strings.Contains(got.Body.String(), "data-thought-markdown") {
			t.Errorf("GET %s = %d, want 404 and nothing offered", target, got.Code)
		}
	}
	// Without a rules file, or a type in it for a thought, there is no note to offer.
	plain := open(t, root, nil)
	lacks(t, "the note of a plain folder", page(t, plain, "/notes/Source.md"), `href="/thought/`)
	for _, without := range []http.Handler{plain, open(t, root, rules(t, "[types.thought]\nrole = \"thought\"\n", "[types.thought]\n"))} {
		if got := serve(t, without, "/thought/Source.md").Code; got != http.StatusNotFound {
			t.Errorf("GET a thought where the rules name no type for one = %d, want 404", got)
		}
	}
}

func TestAnObsidianFolderIsOfferedTheNoteUnderANameItCanHold(t *testing.T) {
	long := strings.Repeat("長", 80)
	root := writeNotes(t, map[string]string{
		"refused.md": "---\ntitle: \"..a\\\\b/c:d*e\\\"f<g>h?i|j[k]l#m^n\\t o\"\n---\nwords\n", "none.md": "---\ntitle: \"???\"\n---\nwords\n", long + ".md": "words\n",
	})
	if err := os.Mkdir(filepath.Join(root, ".obsidian"), 0o750); err != nil {
		t.Fatal(err)
	}
	h := open(t, root, thoughtRules(t))
	for rel, want := range map[string]string{
		"refused.md": `^Thought on a b c d e f g h i j k l m n o DATE$`, "none.md": `^Thought on DATE$`, long + ".md": `^Thought on 長+ DATE$`,
	} {
		link := regexp.MustCompile(`href="(obsidian://new[^"]*)"`).FindStringSubmatch(page(t, h, "/thought/"+rel, inEnglish))
		if link == nil {
			t.Fatalf("the thought about %s is not offered to Obsidian", rel)
		}
		address, err := url.Parse(html.UnescapeString(link[1]))
		if err != nil {
			t.Fatal(err)
		}
		query := address.Query()
		name := query.Get("name")
		if !regexp.MustCompile(strings.Replace(want, "DATE", `\d{4}-\d{2}-\d{2} \d{4}`, 1)).MatchString(name) || len(name+".md") > 255 {
			t.Errorf("the thought about %s is to be named %q, want %s in a file system's length", rel, name, want)
		}
		if query.Get("vault") != filepath.Base(root) || !strings.HasPrefix(query.Get("content"), "---\ntype: \"writing\"\n") || len(query) != 3 {
			t.Errorf("Obsidian is sent %v, want the folder, the name and the note", query)
		}
	}
}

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
		"draft":  {"看答案前，我的想法：\n\nIt blocks forever. Because.", "It blocks forever."},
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
