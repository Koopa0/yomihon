package render_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/render"
)

// The words search reads are the words the page shows, one block to a line.
func TestTheCorpusIsWhatThePageShows(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct{ body, want string }{
		"blocks":                {"# Title\n\nfirst\nline\n\n- one\n- two\n\n| A | B |\n|---|---|\n| c | d |\n", "Title\nfirst\nline\none\ntwo\nA\nB\nc\nd"},
		"marks":                 {"~~old~~ ==new== **bold** `~~code~~` \\*star* &amp;", "old new bold ~~code~~ *star* &"},
		"strong beside 中":       {"**題目：**答案", "題目：答案"},
		"a wrapped line":        {"上一行\n下一行", "上一行下一行"},
		"a forced break":        {"one<br>two  \nthree", "one\ntwo\nthree"},
		"other markup":          {"<div>kept</div>", "<div>kept</div>"},
		"code":                  {"```go\n\tfunc [[A|b]]\n```\n", "\tfunc [[A|b]]"},
		"a diagram":             {"```mermaid\nflowchart LR\n  A --> B\n```\n", "flowchart LR\n  A --> B"},
		"a link's name":         {"See [[Target|the words]] and `[[Target|as typed]]`.", "See the words and [[Target|as typed]]."},
		"an embed":              {"Before\n\n![[Other note]]\n\nafter", "Before\nafter"},
		"a picture":             {"![a heron](heron.png)", "a heron"},
		"addresses":             {"[docs](https://example.com/hidden) www.example.com", "docs www.example.com"},
		"a footnote":            {"Words[^1] here.\n\n[^1]: The note.\n", "Words here.\nThe note."},
		"a note in place":       {"Words^[The note.] here.\n", "Words here.\nThe note."},
		"a callout":             {"> [!tip] Its title\n> its body\n", "Its title\nits body"},
		"an unnamed one":        {"> [!warning]\n> its body\n", "its body"},
		"a task":                {"- [ ] \n- [x] done\n", "done"},
		"a comment":             {"seen %%unseen%% <!-- unseen -->again", "seen  again"},
		"a block address":       {"A paragraph ^here\n", "A paragraph"},
		"declared roles":        {"## Part {sequence=primary}\n\n- Row {sequence=local}\n", "Part\nRow"},
		"readings":              {"<ruby>古池<rt>ふるいけ</rt></ruby>や<ruby>蛙<rp>(</rp><rt>かわず</rt><rp>)</rp></ruby>\n\nnext", "古池や蛙\nnext"},
		"readings by character": {"<ruby>図<rt>と</rt>書<rt>しょ</rt>館<rt>かん</rt></ruby>で", "図書館で"},
		"readings unended":      {"<ruby>漢<rp>(<rt>かん<rp>)</ruby>字\n\nnext", "漢字\nnext"},
		"one form of a か゛":      {"が", "が"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, render.PlainText(tt.body)); diff != "" {
				t.Errorf("PlainText(%q) (-want +got):\n%s", tt.body, diff)
			}
		})
	}
}

// What an excerpt and a landing have to know about those words.
func TestTheCorpusSaysHowThePageShowsItsWords(t *testing.T) {
	t.Parallel()
	got := render.ReadCorpus("## A [[Path/To#Sec|b]] {sequence=none}\n\n~~cut~~ to[^1] ![[pic.png|300]]\n\n```\nx\n```\n\n```\n  \n```\n\n<ruby>字<rt>じ</rt></ruby>\n\n[^1]: n\n")
	want := render.Corpus{
		Text: "A b\ncut to\nx\n字\nn",
		Blocks: []render.Block{
			{Start: 0, End: 3, Level: 2}, {Start: 4, End: 10}, {Start: 11, End: 12, Code: true},
			{Start: 13, End: 16}, {Start: 17, End: 18},
		},
		Readings: []render.Reading{{Start: 13, End: 16, Text: "じ"}},
		Deleted:  [][2]int{{4, 7}},
		Cuts:     []render.Cut{{At: 3, Joins: true}, {At: 10, Joins: true, Number: "1"}, {At: 10}, {At: 16, Joins: true, Reading: true}, {At: 18, Joins: true}},
		Names:    []string{"Path/To#Sec b", "pic.png 300"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("ReadCorpus (-want +got):\n%s", diff)
	}
}
