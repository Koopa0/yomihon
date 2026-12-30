package note_test

import (
	"errors"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/note"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

var (
	healthGroup = regexp.MustCompile(`(?s)<section class="y-healthgroup".*?<h2[^>]*>(?:<[^>]*>)*([^<]*)`)
	healthRow   = regexp.MustCompile(`(?s)<tr><td class="y-findings__file".*?</tr>`)
	rowCount    = regexp.MustCompile(`<td class="y-findings__count"[^>]*>(\d+)</td>`)
	anyTag      = regexp.MustCompile(`<[^>]*>`)
)

// healthOf is what the health page reports under each of its headings: its
// rows, as text beside the notes they link to.
func healthOf(t *testing.T, body string) map[string]string {
	t.Helper()
	found := map[string]string{}
	for _, group := range strings.Split(body, `<section class="y-healthgroup"`)[1:] {
		group = `<section class="y-healthgroup"` + group
		heading := healthGroup.FindStringSubmatch(group)
		if heading == nil {
			t.Fatalf("a group of the health page has no heading: %.300s", group)
		}
		for _, row := range healthRow.FindAllString(group, -1) {
			row = regexp.MustCompile(` (?:href|lang)="[^"]*"`).ReplaceAllStringFunc(row, func(a string) string { return ">" + a + " <x" })
			found[html.UnescapeString(strings.TrimSpace(heading[1]))] += html.UnescapeString(anyTag.ReplaceAllString(row, "")) + "\n"
		}
	}
	return found
}

func TestHealthListsWhatEachNoteOwes(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{
		"Concepts/Citing.md":    "---\ntype: concept\ncreated: 2026-06-01\nbased_on: \"[[x]]\"\nlang: ja\n---\n[[Nowhere]] [[Planned]] [[A Written Note]] [[Twin]] [[Citing]]\n",
		"Concepts/Titled.md":    "---\ntype: concept\ncreated: 2026-06-01\nbased_on: \"[[x]]\"\n---\n# A Written Note\n",
		"Concepts/Faulty.md":    "---\ntype: memorandum\nslug: Not Kebab\nfoo: 1\ncreated: 2026-06-01\n---\n[[Citing]]\n",
		"Concepts/Open.md":      "---\ntype: concept\nbody\n",
		"Concepts/Twice.md":     "---\ntype: concept\ntype: note\n---\n",
		"A/Twin.md":             "one\n",
		"B/Twin.md":             "two\n",
		"Maps/Ledger.md":        "---\ntype: topic-map\ncreated: 2026-06-01\n---\n## Gaps\n- Planned\n\n## Empty\n",
		"Maps/Course.md":        "---\ntype: study-path\ncreated: 2026-06-01\n---\n## Unit\n- [[Listed]]\n",
		"Writing/Listed.md":     "---\nslug: listed\ntype: lesson\ncreated: 2026-06-01\n---\nwords\n",
		"System/templates/T.md": "---\ntype: template\n---\n[[PLACEHOLDER]]\n",
	}), rules(t, "[rules]\n", "[rules]\nplanned_gap_marks = [\"Gaps\"]\n"))
	body := page(t, h, "/health?page=all", inEnglish)
	found := healthOf(t, body)
	for heading, want := range map[wording.Phrase][]string{
		wording.UnwrittenTitle:         {"/notes/Concepts/Citing.md", "Nowhere", `lang="ja"`},
		wording.TitleOnlyTitle:         {"A Written Note", "/notes/Concepts/Titled.md"},
		wording.CollisionsTitle:        {"/notes/A/Twin.md", "/notes/B/Twin.md"},
		wording.IslandsTitle:           {"/notes/Concepts/Faulty.md"},
		wording.HealthSchemaTitle:      {"type is written as memorandum", "Allowed type values", "type-only fields cannot be judged", "foo is not a field"},
		wording.HealthFrontmatterTitle: {wording.HealthFrontmatterUnclosed.In(inEnglish), `mapping key "type" already defined`},
	} {
		holds(t, "the group "+heading.In(inEnglish), found[heading.In(inEnglish)], want...)
	}
	lacks(t, "the links to nothing", found[wording.UnwrittenTitle.In(inEnglish)], "Planned", "PLACEHOLDER", "Written")
	lacks(t, "the notes nothing links to", found[wording.IslandsTitle.In(inEnglish)], "Course.md", "Ledger.md", "Listed.md", "Citing.md", "Titled.md")

	holds(t, "the branches with no notes", between(t, body, wording.HealthEmptyBranchesTitle.In(inEnglish), "</section>"), "/notes/Maps/Ledger.md", "Empty")

	total := 0
	for _, m := range rowCount.FindAllStringSubmatch(body, -1) {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			t.Fatal(err)
		}
		total += n
	}
	holds(t, "the count over the table", between(t, body, `<span class="y-healthshape__total">`, "</span>"), ">"+strconv.Itoa(total)+" ")
}

// A list the page could not make is not a list with nothing in it.
func TestHealthSaysWhatItCouldNotCheck(t *testing.T) {
	const fine = "---\ntype: concept\ncreated: 2026-06-01\nbased_on: \"[[Fine]]\"\n---\n"
	notes := map[string]string{"A.md": fine + "[[B]]\n", "B.md": fine + "[[A]]\n", "System/templates/T.md": "---\ntype: template\n---\n"}
	allClear := wording.HealthAllClear.In(inEnglish)
	read := func(change func(from *note.Sources), replace ...string) string {
		from := sources(t, writeNotes(t, notes), rules(t, replace...))
		if change != nil {
			change(from)
		}
		return html.UnescapeString(page(t, handlerOf(from), "/health", inEnglish))
	}
	holds(t, "health with nothing to say", read(nil), allClear)
	for name, tt := range map[string]struct {
		page string
		says string
	}{
		"rules that cannot tell a template":  {page: read(nil, `["System/templates"]`, `["../outside"]`), says: `templates contains "../outside"`},
		"a private folder that is not there": {page: read(nil, "[rules]\n", "[privacy]\nnever_egress_dirs = [\"a\", \"Diray\"]\n\n[rules]\n"), says: "Diray"},
		"rules that cannot be read": {
			page: read(func(from *note.Sources) {
				from.Contract = nil
				unreadable := schema.Unreadable(errors.New("bad toml"))
				from.Authority = func() schema.Authority { return schema.CaptureAuthority(nil, unreadable) }
				from.Snapshot = scanGoverned(t, from.Source, nil, unreadable).Current
			}),
			says: wording.HealthScopesUnknown.In(inEnglish),
		},
		"rules that arrived after the start": {
			page: func() string {
				root := writeNotes(t, notes)
				write(t, root, schema.ContractRelPath, "# rules\n")
				return html.UnescapeString(page(t, open(t, root, nil), "/health", inEnglish))
			}(),
			says: wording.JoinGuide(wording.IndexContractUnloaded, wording.RestartYomihon, inEnglish),
		},
	} {
		holds(t, name, tt.page, tt.says)
		lacks(t, name, tt.page, allClear)
	}
}

func TestHealthNamesTheFilesTheScanPassedOver(t *testing.T) {
	const composed, decomposed, notUTF8 = "Notes/\u304c.md", "Notes/\u304b\u3099.md", "Notes/\x93\xfa.md"
	root := writeNotes(t, map[string]string{
		"Real.md": "words\n", "huge.md": "sits here\n" + strings.Repeat("padding\n", render.MaxSourceBytes/8), composed: "# Composed\n", decomposed: "# Decomposed\n",
	})
	if err := os.Symlink("Real.md", filepath.Join(root, "Linked.md")); err != nil {
		t.Fatal(err)
	}
	h := open(t, root, nil)
	says := []string{"Linked.md", "symbolic link", "huge.md", "over the source bound"}
	if err := os.WriteFile(filepath.Join(root, notUTF8), []byte("x"), 0o600); err == nil {
		if entries, err := os.ReadDir(filepath.Join(root, "Notes")); err == nil && len(entries) == 3 {
			h = open(t, root, nil)
			says = append(says, "Notes/%93%FA.md", wording.SkippedNotUTF8.In(inEnglish), vault.Spelled(decomposed))
		}
	}
	holds(t, "the health page", html.UnescapeString(page(t, h, "/health", inEnglish)), says...)
	if got := serve(t, h, "/notes/Linked.md").Code; got != http.StatusNotFound {
		t.Errorf("GET the link = %d, want 404: reporting it does not follow it", got)
	}
	huge := page(t, h, "/notes/huge.md", inEnglish)
	holds(t, "the page of the oversize note", huge, wording.FileInfoLabel.In(inEnglish), `href="/raw/huge.md"`)
	_, row, _ := strings.Cut(between(t, huge, `href="/health?page=all#`, `">`), "#")
	holds(t, "the row its page leads to", between(t, page(t, h, "/health?page=all"), `id="`+row+`"`, "</tr>"), "huge.md")
	lacks(t, "the page of the oversize note", huge, "sits here", wording.NotReadableLede.In(inEnglish))
}
