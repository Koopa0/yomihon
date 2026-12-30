package render_test

import (
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/wording"
)

// conceptLookup is a tiny hand-written stand-in for the concept index: the set
// of concept paths and their sheet IDs. Asserted on outputs only.
func conceptLookup(paths map[string]string) func(string) (string, bool) {
	return func(rel string) (string, bool) {
		s, ok := paths[rel]
		return s, ok
	}
}

func TestInjectConceptTriggersMarksConceptLink(t *testing.T) {
	t.Parallel()
	// A resolved wikilink to a concept note, as renderWikilink emits it (the
	// href is url.PathEscape'd per segment — note the %20 for the space).
	in := `read <a href="/notes/Concepts/japanese/%E3%81%AF%20%28%E4%B8%BB%E9%A1%8C%29.md" class="wikilink">は</a> here`
	lookup := conceptLookup(map[string]string{"Concepts/japanese/は (主題).md": "topic-ha"})
	out, refs := render.InjectConceptTriggers(in, lookup)

	if !strings.Contains(out, `class="wikilink concept-link" data-concept="topic-ha"`) {
		t.Errorf("concept link not marked with data-concept; got:\n%s", out)
	}
	// The href and display survive — it is still a real navigable link.
	if !strings.Contains(out, `href="/notes/Concepts/japanese/%E3%81%AF%20%28%E4%B8%BB%E9%A1%8C%29.md"`) || !strings.Contains(out, `>は</a>`) {
		t.Errorf("concept trigger lost its href or display (must stay navigable); got:\n%s", out)
	}
	if len(refs) != 1 || refs[0] != "Concepts/japanese/は (主題).md" {
		t.Errorf("refs = %v, want [Concepts/japanese/は (主題).md]", refs)
	}
}

func TestInjectConceptTriggersLeavesNonConceptLink(t *testing.T) {
	t.Parallel()
	// A resolved wikilink to a NON-concept note must stay exactly as rendered.
	in := `see <a href="/notes/Writing/lessons/japanese/L02.md" class="wikilink">L02</a>`
	out, refs := render.InjectConceptTriggers(in, conceptLookup(map[string]string{"Concepts/japanese/は.md": "ha"}))
	if out != in {
		t.Errorf("non-concept wikilink was altered:\nwant %q\ngot  %q", in, out)
	}
	if len(refs) != 0 {
		t.Errorf("refs = %v, want none for a non-concept link", refs)
	}
}

func TestInjectConceptTriggersDedupesRepeats(t *testing.T) {
	t.Parallel()
	// The same concept linked twice in a body yields one ref (one <template>).
	link := `<a href="/notes/Concepts/japanese/%E3%81%AF.md" class="wikilink">は</a>`
	in := link + " and again " + link
	out, refs := render.InjectConceptTriggers(in, conceptLookup(map[string]string{"Concepts/japanese/は.md": "ha"}))
	if n := strings.Count(out, "data-concept"); n != 2 {
		t.Errorf("both occurrences should be marked; got %d data-concept, want 2", n)
	}
	if len(refs) != 1 {
		t.Errorf("refs = %v, want a single deduped entry", refs)
	}
}

func TestInjectConceptTriggersIgnoresAmbiguousAndBroken(t *testing.T) {
	t.Parallel()
	// Ambiguous/broken wikilinks are <span>, never <a class="wikilink"> — they
	// can never become triggers. The lookup returns true for everything to prove
	// the shape, not the path, is what gates it.
	in := `<span class="wikilink-ambiguous" title="a, b">X</span><span class="wikilink-broken">Y</span>`
	out, refs := render.InjectConceptTriggers(in, func(string) (string, bool) { return "x", true })
	if out != in || len(refs) != 0 {
		t.Errorf("ambiguous/broken wikilinks must not become triggers:\ngot %q refs %v", out, refs)
	}
}

// TestInjectConceptTriggersReadsAnEscapedHref keeps the concept pass on the
// same side of the attribute boundary as the renderer that wrote the link. A
// concept note named with "&" reaches here spelled "&amp;", and a pass that
// takes that spelling for the path looks up a note nobody has: the term stays
// a plain link and its sheet never opens.
func TestInjectConceptTriggersReadsAnEscapedHref(t *testing.T) {
	t.Parallel()

	in := `read <a href="/notes/Concepts/Q&amp;A.md" class="wikilink">Q&amp;A</a> here`
	out, refs := render.InjectConceptTriggers(in, conceptLookup(map[string]string{"Concepts/Q&A.md": "q-and-a"}))

	if !strings.Contains(out, `data-concept="q-and-a"`) {
		t.Errorf("concept link with an ampersand was not marked; got:\n%s", out)
	}
	if !strings.Contains(out, `href="/notes/Concepts/Q&amp;A.md"`) {
		t.Errorf("concept trigger lost or re-spelled its href; got:\n%s", out)
	}
	if len(refs) != 1 || refs[0] != "Concepts/Q&A.md" {
		t.Errorf("refs = %v, want [Concepts/Q&A.md]", refs)
	}
}

// TestInjectConceptTriggersFollowsTheNoteNotTheFragment is the lock for a
// wikilink that names a section of a concept note. The trigger follows the
// note: a fragment is an address inside it, not a different destination, and
// the alias form is the same citation with a different face. The rows are
// markdown the page actually writes, rendered through HTML so the fragment is
// folded where a wikilink becomes an href, then handed to the trigger pass. A
// lock that started from a pre-folded anchor would leave that fold unexercised.
func TestInjectConceptTriggersFollowsTheNoteNotTheFragment(t *testing.T) {
	t.Parallel()

	const rel = "Concepts/golang/Section probe.md"
	dest := "## One section\n\nwords\n\n## Part 1\n\n### Usage\n\n## Part 2\n\n### Usage\n"
	r := newRenderer(t, []graph.NoteInput{{RelPath: rel}}, nil, transclusions{rel: dest})
	lookup := conceptLookup(map[string]string{rel: "section-probe"})
	href := `/notes/Concepts/golang/Section%20probe.md`
	sectionHref := href + "#one-section"

	rows := []struct {
		name, md, href string
	}{
		{"plain", "[[Section probe]]", href},
		{"alias", "[[Section probe|概念]]", href},
		{"section", "[[Section probe#One section]]", sectionHref},
		{"alias with section", "[[Section probe#One section|概念]]", sectionHref},
		{"heading path", "[[Section probe#Part 2#Usage]]", href + "#usage-2"},
		{"alias with heading path", "[[Section probe#Part 2#Usage|用法]]", href + "#usage-2"},
	}

	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()

			page := r.HTML("note.md", "", row.md+"\n", wording.ZhHant)
			out, refs := render.InjectConceptTriggers(page.HTML, lookup)
			if !strings.Contains(out, `class="wikilink concept-link" data-concept="section-probe"`) {
				t.Errorf("concept trigger missing; got:\n%s", out)
			}
			if !strings.Contains(out, `href="`+row.href+`"`) {
				t.Errorf("the href did not survive with its fragment; got:\n%s", out)
			}
			if len(refs) != 1 || refs[0] != rel {
				t.Errorf("refs = %v, want [%s]", refs, rel)
			}
		})
	}
}
