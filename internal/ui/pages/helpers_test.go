package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/a-h/templ"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/vault"
)

func draw(t *testing.T, c templ.Component) string {
	t.Helper()
	var out strings.Builder
	if err := c.Render(t.Context(), &out); err != nil {
		t.Fatalf("render: %v", err)
	}
	return out.String()
}

// between is the first stretch of page that starts at open, up to closing.
func between(t *testing.T, page, open, closing string) string {
	t.Helper()
	start := strings.Index(page, open)
	if start < 0 {
		t.Fatalf("%q is not in the page: %s", open, shown(page))
	}
	end := strings.Index(page[start:], closing)
	if end < 0 {
		t.Fatalf("%q is not closed by %q: %s", open, closing, page[start:])
	}
	return page[start : start+end]
}

// shown is what a failure prints of a page: its content, not its scripts.
func shown(page string) string {
	content, _, _ := strings.Cut(page[max(strings.Index(page, "<main"), 0):], "<script")
	return content
}

func inOrder(t *testing.T, page string, wants ...string) {
	t.Helper()
	at := 0
	for _, want := range wants {
		i := strings.Index(page[at:], want)
		if i < 0 {
			t.Errorf("the page lacks %q after offset %d: %s", want, at, shown(page))
			return
		}
		at += i + len(want)
	}
}

func contains(t *testing.T, page string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q: %s", want, shown(page))
		}
	}
}

func lacks(t *testing.T, page string, unwanted ...string) {
	t.Helper()
	for _, gone := range unwanted {
		if strings.Contains(page, gone) {
			t.Errorf("the page carries %q: %s", gone, shown(page))
		}
	}
}

func contractText(t *testing.T) []byte {
	t.Helper()
	text, err := os.ReadFile("../../schema/testdata/vault/" + schema.ContractRelPath)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// contractOf is the fixture's rules with these replacements made in them.
func contractOf(t *testing.T, edits ...string) *schema.Contract {
	t.Helper()
	text := strings.NewReplacer(edits...).Replace(string(contractText(t)))
	contract, err := schema.LoadReader(t.Context(), openFolder(t, map[string]string{schema.ContractRelPath: text}))
	if err != nil {
		t.Fatal(err)
	}
	return contract
}

// folderOf writes these files into a folder of their own.
func folderOf(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func openFolder(t *testing.T, files map[string]string) *vault.Reader {
	t.Helper()
	reader, err := vault.Open(folderOf(t, files))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	})
	return reader
}

// modelOf is the navigation of a folder holding these files.
func modelOf(t *testing.T, files map[string]string) *nav.Model {
	t.Helper()
	return modelUnder(t, contractOf(t), files)
}

// modelUnder is modelOf with the folder's rules given; an empty contract is a
// folder without any.
func modelUnder(t *testing.T, c *schema.Contract, files map[string]string) *nav.Model {
	t.Helper()
	reader := openFolder(t, files)
	scan, err := reader.ScanComplete(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	notes := make(map[string]*vault.Note)
	var list []*vault.Note
	var resources []string
	for _, entry := range scan.Files() {
		if !strings.HasSuffix(entry.Path(), ".md") {
			resources = append(resources, entry.Path())
			continue
		}
		data, err := reader.ReadFile(t.Context(), entry)
		if err != nil {
			t.Fatal(err)
		}
		notes[entry.Path()] = vault.Parse(entry.Path(), data)
		list = append(list, notes[entry.Path()])
	}
	return nav.New(scan.Files(), notes, graph.New(list, resources),
		c.NavigationRoles(), c.KnowledgeScope(), c.ArtifactPolicy(), c.JournalDir(), c.ArticleLanguage(), c.AuthoredDate())
}

// withheldModel is a folder whose rules name an authority that was refused.
func withheldModel(t *testing.T) *nav.Model {
	t.Helper()
	refused := contractOf(t, `"System/templates"`, `"../escape"`, `journal = "Diary"`, `journal = "../escape"`, `role = "course"`, `role = "cours"`).Capabilities(schema.Ungoverned())
	return emptyModel(&refused)
}

func emptyModel(c *schema.Capabilities) *nav.Model {
	return nav.New(nil, nil, graph.BuildFromNotes(nil, nil), c.Navigation, c.Knowledge, c.Artifacts, c.Journal, c.Language, c.Dated)
}

func lesson(title, frontmatter string) string {
	return "---\ntitle: " + title + "\ntype: lesson\n" + frontmatter + "---\nbody\n"
}

const (
	coursePath = "Maps/Go path.md"
	lessonPath = "Writing/lessons/go/L01.md"
)

// library is one small folder with something on every shelf: a course with a
// planned and an ambiguous row, an index, a report, a journal and loose notes.
func library(t *testing.T) *nav.Model {
	t.Helper()
	return modelOf(t, map[string]string{
		coursePath: "---\ntype: study-path\n---\nFrom bytes to a source file.\n\n" +
			"## Decode {sequence=primary}\n\n- [[L01]]\n- [[L02]]\n- [[Template target]]\n- [[Unwritten Lesson]]\n- [[Repeat|Ambiguous Lesson]]\n\n" +
			"## Review {sequence=primary}\n\n- [[L01]]\n",
		"Maps/Reading map.md":                 "---\ntype: topic-map\n---\n## Themes\n\n- [[C01]]\n- [[Ghost]]\n",
		lessonPath:                            lesson("L01", "draft: true\n"),
		"Writing/lessons/go/L02.md":           lesson("L02", "draft: true\n"),
		"Concepts/go/C01.md":                  "---\ntype: concept\n---\nbody\n",
		"Concepts/go/C02.md":                  "---\ntype: concept\n---\nbody\n",
		"A/Repeat.md":                         "body\n",
		"B/Repeat.md":                         "body\n",
		"System/templates/Template target.md": "---\ntype: concept\n---\nbody\n",
		"Diary/2026-07-09.md":                 "# Earlier\n",
		"Diary/2026-07-10.md":                 "# Latest\n",
		"Reading list.md":                     "# Reading list\n",
		"System/reports/2026-07-10 audit.md":  "# Vault audit\n\nbody\n",
	})
}

func shellOf(model *nav.Model) nav.Shell {
	return nav.Shell{Nav: model, Vault: nav.Vault{Name: "example-vault", Notes: 12}, Marks: 2}
}
