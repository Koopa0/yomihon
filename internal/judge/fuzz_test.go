package judge

import (
	"strings"
	"testing"
)

// FuzzParseNote holds a note to one of three states whatever its frontmatter
// holds: none, unreadable, or read.
func FuzzParseNote(f *testing.F) {
	for _, seed := range []string{
		"", "just text\n", "---\n---\nbody\n", "---\n- a\n---\n", "---\ntitle: \"unclosed\n---\n", "---\nouter:\n  b: 1\n  b: 2\n---\n",
		"---\nbase: &b {x: 1}\nmerged:\n  <<: *b\n---\n", "---\nnested: &a [*a]\n---\n", "---\ntype: !!str concept\nn: !!int 5\n---\n",
	} {
		f.Add([]byte(seed))
	}
	marks := defaultPlannedMarks()
	f.Fuzz(func(t *testing.T, data []byte) {
		n := parseNote("Concepts/fuzz.md", data, &marks)
		states := 0
		for _, is := range []bool{n.noFrontmatter, n.badFrontmatter, n.frontmatter != nil} {
			if is {
				states++
			}
		}
		if states != 1 {
			t.Errorf("%q is in %d of the three states: %+v", data, states, n)
		}
	})
}

// FuzzExtractLinks holds every link found in a body to being written in it, on
// a line it has.
func FuzzExtractLinks(f *testing.F) {
	for _, seed := range []string{
		"[[Target|Display]] [[A#heading]] [[B^block]] [[#anchor]]\n", "%%[[hidden]]%% [[Shown]]\n", "```\n[[no]]\n```\n[[Real]]\n",
		"[label](notes/file.md) `dir/path.md`\n", "[[a\\|b]] [[ open\n", "## 缺口\n- A、B\n[[Planned]]\n", "\u2028[[X]]\n",
	} {
		f.Add(seed)
	}
	marks := defaultPlannedMarks()
	f.Fuzz(func(t *testing.T, body string) {
		n := parseNote("Notes/fuzz.md", []byte(body), &marks)
		last := 1 + strings.Count(body, "\n")
		for _, link := range n.wikilinks {
			if link.line < 1 || link.line > last || !strings.Contains(n.body, link.target) {
				t.Errorf("%q yields the link %q on line %d", body, link.target, link.line)
			}
		}
		for _, ref := range n.pathRefs {
			if ref.line < 1 || ref.line > last {
				t.Errorf("%q yields the path %q on line %d", body, ref.target, ref.line)
			}
		}
	})
}
