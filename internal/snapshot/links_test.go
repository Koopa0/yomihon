package snapshot

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/wording"
)

// ref is a row naming rel by its title, or by its file name when it has none.
func ref(name, rel string) nav.NoteRef { return nav.NoteRef{Name: name, RelPath: rel} }

// TestCitedBy holds who links to a note: once each, by title, in the order the
// titles read, whether by wikilink or by a Markdown path, and never by a name
// two notes have, by the note itself, or by a link the page does not show.
func TestCitedBy(t *testing.T) {
	t.Parallel()

	gen := open(t, map[string]string{
		"lab/target.md":       "# Target\n\nI am [[target]] and [me](target.md)\n",
		"lab/z.md":            "# 第9課\n\n[[target]], [[target|again]], [once](./target.md)\n",
		"lab/a.md":            "---\ntitle: 第10課\n---\nsee [a link][t]\n\n[t]: target.md#part\n",
		"by path.md":          "[[lab/target]]\n",
		"source.md":           "---\nbased_on: \"[[target]]\"\n---\nno link\n",
		"quoted.md":           "`[[target]]`\n\n```\n[[target]]\n```\n\n<!-- [x](lab/target.md) -->\n",
		"A/twin.md":           "",
		"B/twin.md":           "see [[twin]] and [[Deep/Name]]\n",
		"C/net work.md":       "",
		"C/links.md":          "[n](net%20work.md)\n",
		"X/Deep/Name.md":      "",
		"X/Deep/no backlinks": "",
	}, nil).Current()
	for rel, want := range map[string][]nav.NoteRef{
		"lab/target.md":  {ref("by path", "by path.md"), ref("第9課", "lab/z.md"), ref("第10課", "lab/a.md")},
		"A/twin.md":      nil,
		"B/twin.md":      nil,
		"C/net work.md":  {ref("links", "C/links.md")},
		"X/Deep/Name.md": {ref("twin", "B/twin.md")},
	} {
		if diff := cmp.Diff(want, gen.CitedBy(rel)); diff != "" {
			t.Errorf("CitedBy(%s) (-want +got):\n%s", rel, diff)
		}
	}
}

// TestBasedOn holds what a note says it draws on, both ways round: each source
// once, in the order written, by its title, with an unplaced value kept as its
// author wrote it; and for the source, every place in it that was named.
func TestBasedOn(t *testing.T) {
	t.Parallel()

	gen := open(t, map[string]string{
		"S/book.md":  "---\naliases: [Notebook]\nbased_on: '[[book#Self]]'\n---\n# The Book\n\n## One\n",
		"S/other.md": "",
		"A/twin.md":  "", "B/twin.md": "",
		"zebra.md": "---\nbased_on: '[[S/book#Missing]]'\n---\n",
		"apple.md": `---
based_on:
  - other
  - '[[book#One|shown]]'
  - '[[twin]]'
  - '[[nowhere]]'
  - '[[nowhere]]'
  - ''
  - '[[Notebook#One|other words]]'
  - book
  - '[[book#^q1]]'
  - '[[#section]]'
---
`,
	}, nil).Current()

	want := []nav.NoteRef{ref("other", "S/other.md"), ref("The Book", "S/book.md"), ref("[[twin]]", ""), ref("[[nowhere]]", ""), ref("[[#section]]", "")}
	if diff := cmp.Diff(want, gen.BasedOn("apple.md")); diff != "" {
		t.Errorf("BasedOn (-want +got):\n%s", diff)
	}
	if got := gen.BasedOn("S/other.md"); got != nil {
		t.Errorf("BasedOn of a note that names nothing = %v", got)
	}
	wantNotes := []DeclaringNote{
		{Note: ref("apple", "apple.md"), Locations: []DeclaredPlace{{Heading: "One"}, {}, {Block: "q1"}}},
		{Note: ref("zebra", "zebra.md"), Locations: []DeclaredPlace{{Heading: "Missing"}}},
	}
	if diff := cmp.Diff(wantNotes, gen.DeclaredBy("S/book.md")); diff != "" {
		t.Errorf("DeclaredBy (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]nav.NoteRef{wantNotes[0].Note, wantNotes[1].Note}, gen.BasedOnBy("S/book.md")); diff != "" {
		t.Errorf("BasedOnBy (-want +got):\n%s", diff)
	}
	if got := gen.BasedOnBy("A/twin.md"); got != nil {
		t.Errorf("BasedOnBy of a name two notes have = %v", got)
	}
}

// TestDeclaredSources holds the places a note names in its sources to the
// addresses the source's page has, each once however it was spelled, with one
// that is not there reported and one in a file nobody read left unchecked.
func TestDeclaredSources(t *testing.T) {
	t.Parallel()

	gen := open(t, map[string]string{
		"Source.md": "# Source\n\n## Methods\n\nmethod ^Quote-1\n\n## Part 2\n\n### Methods\n\n## Y\u030a\n\n```md\n## Fiction\n```\n\n## Notes: v1.0 (draft)\n",
		"README.md": "## Setup\n",
		"Big.md":    "## Setup\n\n" + strings.Repeat("padding padding padding\n", render.MaxSourceBytes/24+1),
		"Claim.md": `---
based_on:
 - "[[Source#methods|Shown]]"
 - "[[Big#Setup]]"
 - "[[Source#Methods|A repeat]]"
 - "[[Source#^Quote-1]]"
 - "[[Source^quote-1|A repeat]]"
 - "[[Source#Part 2#Methods]]"
 - "[[Source#part-2 # methods|A repeat]]"
 - "[[Source#Source#Part 2]]"
 - "[[Source#` + "\u1e99" + `]]"
 - "[[Source#` + "Y\u030a" + `|A repeat]]"
 - "[[Source#notes-v10-draft]]"
 - "[[Source#Missing|Gone]]"
 - "[[Source#^gone]]"
 - "[[Source#Fiction]]"
 - "[[README.md#Setup]]"
 - "[[Big#^b9]]"
 - "[[Source|The whole file]]"
 - ""
 - "[[nowhere]]"
---
`,
	}, shared(t)).Current()

	got, diagnostics := gen.DeclaredSources("Claim.md", wording.En)
	var kinds []render.DiagnosticKind
	for _, d := range diagnostics {
		kinds = append(kinds, d.Kind)
	}
	wantKinds := []render.DiagnosticKind{render.DiagLinkSectionMissing, render.DiagLinkFragmentMissing, render.DiagLinkSectionMissing}
	if diff := cmp.Diff(wantKinds, kinds); diff != "" {
		t.Errorf("places that are not there (-want +got):\n%s", diff)
	}
	for i := range got {
		for j := range got[i].Locations {
			got[i].Locations[j].Diagnostic, got[i].Locations[j].Reason = nil, ""
		}
	}
	want := []DeclaredSource{
		{Name: "Source", RelPath: "Source.md", WholeFile: true, Locations: []render.SourceLocation{
			{Label: "Shown", Fragment: "methods"},
			{Label: "^Quote-1", Fragment: "^quote-1"},
			{Label: "Part 2 › Methods", Fragment: "methods-2"},
			{Label: "Source › Part 2", Fragment: "part-2"},
			{Label: "Y\u030a", Fragment: "\u1e99"},
			{Label: "Notes: v1.0 (draft)", Fragment: "notes-v1-0-draft"},
			{Label: "Gone", Fragment: "missing"},
			{Label: "^gone"},
			{Label: "Fiction", Fragment: "fiction"},
		}},
		{Name: "Big", RelPath: "Big.md", Locations: []render.SourceLocation{{Label: "Setup", Fragment: "setup"}, {Label: "^b9"}}},
		{Name: "README", RelPath: "README.md", Locations: []render.SourceLocation{{Label: "Setup", Fragment: "setup"}}},
		{Name: "[[nowhere]]"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("DeclaredSources (-want +got):\n%s", diff)
	}
}
