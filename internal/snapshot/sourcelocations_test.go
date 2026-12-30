package snapshot

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/wording"
)

func TestDeclaredSourcesPreserveAuthoredPlaces(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeNote(t, root, "Source.md", "---\n---\n# Source\n\n## Methods\n\nmethod ^Quote-1\n\n## Limitations\n\nlimits\n\n```md\n## Fiction\n```\n")
	writeNote(t, root, "Other.md", "## Observation\n\nobservation\n")
	writeNote(t, root, "A/twin.md", "a\n")
	writeNote(t, root, "B/twin.md", "b\n")
	writeNote(t, root, "Claim.md", `---
based_on:
 - "[[Source#Limitations|Limit first]]"
 - "[[Other#observation]]"
 - "[[Source#methods|Method evidence]]"
 - "[[Source#Methods|Ignored repeat]]"
 - "[[Source#^Quote-1]]"
 - "[[Source^quote-1|Ignored block repeat]]"
 - "[[Source|Ignored file alias]]"
 - "[[Source#Missing|Missing evidence]]"
 - "[[Source#^absent]]"
 - "[[Source#Fiction]]"
 - "[[Source#Source]]"
 - "[[twin]]"
 - "[[nowhere]]"
 - "[[nowhere]]"
 - ""
---
No body citation.
`)
	store, _ := newTestStore(t, root, testContract(t, root))
	got, diagnostics := store.Current().DeclaredSources("Claim.md", wording.En)
	if len(diagnostics) != 3 {
		t.Fatalf("missing-location diagnostics = %+v, want three", diagnostics)
	}
	wantKinds := []render.DiagnosticKind{render.DiagLinkSectionMissing, render.DiagLinkFragmentMissing, render.DiagLinkSectionMissing}
	for i, diagnostic := range diagnostics {
		if diagnostic.Kind != wantKinds[i] {
			t.Errorf("diagnostic[%d] = %s, want %s", i, diagnostic.Kind, wantKinds[i])
		}
	}
	// Diagnostic messages are checked at the production HTTP boundary; this
	// oracle pins location identity, ordering, labels and fallback addresses.
	for i := range got {
		for j := range got[i].Locations {
			got[i].Locations[j].Diagnostic = nil
			got[i].Locations[j].Reason = ""
		}
	}
	want := []DeclaredSource{
		{Name: "Source", RelPath: "Source.md", WholeFile: true, Locations: []render.SourceLocation{
			{Label: "Limit first", Fragment: "limitations"},
			{Label: "Method evidence", Fragment: "methods"},
			{Label: "^Quote-1", Fragment: "^quote-1"},
			{Label: "Missing evidence", Fragment: "missing"}, {Label: "^absent"}, {Label: "Fiction", Fragment: "fiction"},
			{Label: "Source", Fragment: "source"},
		}},
		{Name: "Other", RelPath: "Other.md", Locations: []render.SourceLocation{{Label: "Observation", Fragment: "observation"}}},
		{Name: "[[twin]]"}, {Name: "[[nowhere]]"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("declared source locations (-want +got):\n%s", diff)
	}
	if refs := store.Current().CitedBy("Source.md"); len(refs) != 0 {
		t.Errorf("declarations became body citations: %+v", refs)
	}
}

func TestFragmentNormalizationDeclaredSources(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeNote(t, root, "Source.md", "## Y\u030a\n\nPASSAGE\n\nQuote. ^QUOTE-1\n")
	writeNote(t, root, "Claim.md", "---\nbased_on:\n - '[[Source#Y\u030a|First heading]]'\n - '[[Source#y\u030a|Second heading]]'\n - '[[Source#\u1e99|Third heading]]'\n - '[[Source#^QUOTE-1|First block]]'\n - '[[Source#^quote-1|Second block]]'\n---\nClaim.\n")
	store, _ := newTestStore(t, root, testContract(t, root))
	got, diagnostics := store.Current().DeclaredSources("Claim.md", wording.En)
	if len(diagnostics) != 0 {
		t.Fatalf("fragment-normalization declared diagnostics = %+v, want none", diagnostics)
	}
	want := []DeclaredSource{{Name: "Source", RelPath: "Source.md", Locations: []render.SourceLocation{
		{Label: "First heading", Fragment: "\u1e99"},
		{Label: "First block", Fragment: "^quote-1"},
	}}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("fragment-normalization declared sources (-want +got):\n%s", diff)
	}
}

func TestDeclaredLocationsUseTheirCapturedGeneration(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeNote(t, root, "Source.md", "## Methods\n\nold\n")
	writeNote(t, root, "Single.md", "---\nbased_on: \"[[Source#methods]]\"\n---\nclaim\n")
	store, _ := newTestStore(t, root, testContract(t, root))
	old := store.Current()
	writeNote(t, root, "Source.md", "## Replaced\n\nnew\n")
	got, diags := old.DeclaredSources("Single.md", wording.En)
	want := []DeclaredSource{{Name: "Source", RelPath: "Source.md", Locations: []render.SourceLocation{{Label: "Methods", Fragment: "methods"}}}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("captured locations (-want +got):\n%s", diff)
	}
	if len(diags) != 0 {
		t.Errorf("live disk leaked into captured diagnostics: %+v", diags)
	}
}

// A declared source is read the way a link in the text reads the same address:
// a file this generation did not take in answers nothing about its places, and
// a heading path or a heading's GitHub anchor names the heading it names there.
func TestDeclaredSourcesReadAnAddressAsABodyLinkDoes(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeNote(t, root, "README.md", "## Setup\n\nset\n")
	writeNote(t, root, "Big.md", "## Setup\n\n"+strings.Repeat("padding padding padding\n", render.MaxSourceBytes/24+1))
	writeNote(t, root, "Source.md", "# Source\n\n## Part 1\n\n### Methods\n\n## Part 2\n\n### Methods\n\n## Notes: v1.0 (draft)\n")
	writeNote(t, root, "Claim.md", `---
based_on:
 - "[[README.md#Setup]]"
 - "[[Big#Setup]]"
 - "[[Big#^b9]]"
 - "[[Source#Part 1#Methods]]"
 - "[[Source#Part 2#Methods]]"
 - "[[Source#Source#Part 2]]"
 - "[[Source#notes-v10-draft]]"
 - "[[Source#Part 9#Methods]]"
---
No body citation.
`)
	store, _ := newTestStore(t, root, testContract(t, root))
	got, diagnostics := store.Current().DeclaredSources("Claim.md", wording.En)
	if len(diagnostics) != 1 || diagnostics[0].Section != "Part 9#Methods" {
		t.Errorf("diagnostics = %+v, want only the path no heading answers to", diagnostics)
	}
	for i := range got {
		for j := range got[i].Locations {
			got[i].Locations[j].Diagnostic = nil
			got[i].Locations[j].Reason = ""
		}
	}
	want := []DeclaredSource{
		{Name: "README", RelPath: "README.md", Locations: []render.SourceLocation{{Label: "Setup", Fragment: "setup"}}},
		{Name: "Big", RelPath: "Big.md", Locations: []render.SourceLocation{{Label: "Setup", Fragment: "setup"}, {Label: "^b9"}}},
		{Name: "Source", RelPath: "Source.md", Locations: []render.SourceLocation{
			{Label: "Part 1 › Methods", Fragment: "methods"},
			{Label: "Part 2 › Methods", Fragment: "methods-2"},
			{Label: "Source › Part 2", Fragment: "part-2"},
			{Label: "Notes: v1.0 (draft)", Fragment: "notes-v1-0-draft"},
			{Label: "Part 9 › Methods", Fragment: "part-9-methods"},
		}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("declared source locations (-want +got):\n%s", diff)
	}
}
