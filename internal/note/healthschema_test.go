package note_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/koopa0/yomihon/internal/wording"
)

// writeOneNote lays down a single note and serves the folder holding it.
func writeOneNote(t *testing.T, rel, body string) string {
	t.Helper()
	root := t.TempDir()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	return root
}

// TestHealthIsNotCleanWhileTheSchemaHasSomethingToSay is the claim the page
// makes about itself. It prints one sentence saying the folder has nothing to
// answer for, and that sentence is decided by a fixed list of findings — so a
// finding added to the page without being added to that list produces a page
// that lists faults and says all is well in the same breath.
func TestHealthIsNotCleanWhileTheSchemaHasSomethingToSay(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name        string
		rel         string
		body        string
		wantSection string
	}{
		{
			name:        "frontmatter that cannot be read",
			rel:         "Concepts/golang/Broken.md",
			body:        "---\ntype: concept\ncreated: 2026-06-01\ncreated: 2026-06-02\n---\n# Broken\n\nbody\n",
			wantSection: "frontmatter 讀不出來的筆記",
		},
		{
			name:        "frontmatter that reads and the schema rejects",
			rel:         "Concepts/golang/Bad.md",
			body:        "---\ntype: memorandum\ncreated: 2026-06-01\n---\n# Bad\n\nbody\n",
			wantSection: "不符合 schema 的筆記",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := newServerWithContract(t, writeOneNote(t, tc.rel, tc.body), loadHomeContract(t))

			code, body := get(t, srv.Client(), srv.URL+"/health")
			if code != http.StatusOK {
				t.Fatalf("health status = %d, want 200", code)
			}
			if !strings.Contains(body, tc.wantSection) {
				t.Errorf("the health page carries no %q section", tc.wantSection)
			}
			if strings.Contains(body, "沒有需要回答的問題") {
				t.Error("the page lists a finding and says the folder has nothing to answer for, in the same breath")
			}
		})
	}
}

// Each row says what is wrong with its note, whichever rule said it, so nobody
// has to open the note to learn which field to change.
func TestHealthSaysWhatIsWrongWithEachNotesFrontmatter(t *testing.T) {
	t.Parallel()

	root := writeNotes(t, map[string]string{
		"Concepts/golang/Keys.md":  "---\ntype: concept\ncreated: 2026-06-01\nbased_on: \"[[x]]\"\ntitle: T\nfoo: 1\n---\nbody\n",
		"Concepts/golang/Type.md":  "---\ntype: recipe\ncreated: 2026-06-01\n---\nbody\n",
		"Concepts/golang/Open.md":  "---\ntype: concept\nbody\n",
		"Concepts/golang/Twice.md": "---\ntype: concept\ntype: note\n---\nbody\n",
	})
	srv := newServerWithContract(t, root, loadHomeContract(t))
	page := enumGuidancePage(t, srv.Client(), srv.URL+"/health", wording.En)
	finding := func(rel string) string {
		var says []string
		for _, row := range enumElements(page, func(n *html.Node) bool { return n.Data == "tr" }) {
			if len(enumElements(row, func(n *html.Node) bool { return enumAttribute(n, "href") == "/notes/"+rel })) == 0 {
				continue
			}
			for _, detail := range enumElements(row, func(n *html.Node) bool { return enumHasClass(n, "y-findings__detail") }) {
				says = append(says, enumText(detail))
			}
		}
		return strings.Join(says, "\n")
	}
	for rel, wants := range map[string][]string{
		"Concepts/golang/Keys.md":  {"title is not a field", "foo is not a field"},
		"Concepts/golang/Type.md":  {"type is written as recipe", "Allowed type values"},
		"Concepts/golang/Open.md":  {wording.HealthFrontmatterUnclosed.In(wording.En)},
		"Concepts/golang/Twice.md": {`mapping key "type" already defined`},
	} {
		for _, want := range wants {
			if got := finding(rel); !strings.Contains(got, want) {
				t.Errorf("the row of %s says %q, want it to say %q", rel, got, want)
			}
		}
	}
}

// TestHealthStillSaysAllClearForAFolderWithNothingToAnswer is the other side:
// adding findings to the page must not make a clean folder read as a faulty
// one.
func TestHealthStillSaysAllClearForAFolderWithNothingToAnswer(t *testing.T) {
	t.Parallel()

	const body = "---\ntype: concept\ncreated: 2026-06-01\nbased_on: \"[[Fine]]\"\n---\n# Fine\n\nbody\n"
	srv := newServerWithContract(t, writeOneNote(t, "Concepts/golang/Fine.md", body), loadHomeContract(t))

	code, page := get(t, srv.Client(), srv.URL+"/health")
	if code != http.StatusOK {
		t.Fatalf("health status = %d, want 200", code)
	}
	for _, unwanted := range []string{"frontmatter 讀不出來的筆記", "不符合 schema 的筆記"} {
		if strings.Contains(page, unwanted) {
			t.Errorf("the page carries the %q section for a folder with nothing to answer for", unwanted)
		}
	}
}
