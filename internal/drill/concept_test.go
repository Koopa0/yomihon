package drill_test

import (
	"testing"

	"golang.org/x/text/unicode/norm"

	"github.com/koopa0/yomihon/internal/drill"
	"github.com/koopa0/yomihon/internal/vault"
)

func TestConceptIndex(t *testing.T) {
	t.Parallel()
	notes := []*vault.Note{
		vault.Parse("Concepts/japanese/"+norm.NFD.String("が (主格助詞).md"), []byte("---\ntitle: ignored\n---\n\n# が (主格)\n\nMarks the subject.\n")),
		vault.Parse("Concepts/golang/Interface.md", []byte("No heading.")),
		vault.Parse("Concepts/system-design/Interface.md", []byte("An API boundary.")),
		vault.Parse("Concepts/golang/A-B.md", nil),
		vault.Parse("Concepts/golang/A B.md", nil),
		vault.Parse("Concepts/index.md", nil),
		vault.Parse("Writing/golang/x.md", nil),
	}
	idx, err := drill.NewConceptIndex(notes)
	if err != nil {
		t.Fatalf("NewConceptIndex() error = %v", err)
	}
	// The renderer is handed the concept's own path: a sheet opens over another
	// note, whose folder is the wrong one to resolve the concept's links from.
	render := func(relPath, body string) string { return "[" + relPath + "]" + body }

	ids := map[string]bool{}
	for path, want := range map[string]drill.ConceptDoc{
		"Concepts/japanese/が (主格助詞).md":       {Title: "が (主格)", HTML: "[Concepts/japanese/が (主格助詞).md]\n# が (主格)\n\nMarks the subject.\n"},
		"Concepts/golang/Interface.md":        {Title: "Interface", HTML: "[Concepts/golang/Interface.md]No heading."},
		"Concepts/system-design/Interface.md": {Title: "Interface", HTML: "[Concepts/system-design/Interface.md]An API boundary."},
		"Concepts/golang/A-B.md":              {Title: "A-B", HTML: "[Concepts/golang/A-B.md]"},
		"Concepts/golang/A B.md":              {Title: "A B", HTML: "[Concepts/golang/A B.md]"},
	} {
		doc, ok := idx.Document(render, path)
		if !ok || doc.Title != want.Title || doc.HTML != want.HTML {
			t.Errorf("Document(%q) = %+v, %v; want title %q and body %q", path, doc, ok, want.Title, want.HTML)
		}
		// A link opens the sheet whose template carries the same ID.
		if id, _ := idx.IDForPath(path); id == "" || id != doc.ID || ids[id] {
			t.Errorf("IDForPath(%q) = %q, want the document's own %q, shared with no other concept", path, id, doc.ID)
		}
		ids[doc.ID] = true
	}
	for _, path := range []string{"Concepts/index.md", "Writing/golang/x.md", "Concepts/golang/nope.md"} {
		if _, ok := idx.IDForPath(path); ok {
			t.Errorf("IDForPath(%q) names a concept", path)
		}
	}

	if _, err := drill.NewConceptIndex([]*vault.Note{notes[1], notes[1]}); err == nil {
		t.Error("NewConceptIndex accepted one path twice")
	}
}
