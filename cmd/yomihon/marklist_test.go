package main

import (
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/wording"
)

const thoughtContract = `[folders]
checked = ["Inside"]
templates = []
[fields]
common = ["type", "draft", "created"]
required = ["type"]
[types.reflection]
role = "thought"
fields = ["based_on"]
[types.other]
[privacy]
never_egress_dirs = []
`

func TestMyMarksComposesBothSourcesAndReachesOlderRows(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	putVaultFile(t, root, schema.ContractRelPath, thoughtContract)
	putVaultFile(t, root, "Source.md", "# Source\n\n## Chapter\n\nwords\n")
	for i := 1; i <= 6; i++ {
		putVaultFile(t, root, fmt.Sprintf("Inside/Thought%d.md", i), thoughtNote(fmt.Sprintf("Thought %d", i), "reflection", draftFlag, fmt.Sprintf("2026-09-%02d", i)))
	}
	// A thought outside the knowledge layer is still the reader's own, and
	// only the flag decides: false, absent and a value that is not a boolean
	// are all finished, and a draft of another type is no thought at all.
	putVaultFile(t, root, "Outside/Alternate.md", thoughtNote("Outside the layer", "reflection", draftFlag, "2026-09-08"))
	putVaultFile(t, root, "Inside/Done.md", thoughtNote("Done note", "reflection", "draft: false\n", "2026-09-10"))
	putVaultFile(t, root, "Inside/Unflagged.md", thoughtNote("Unflagged note", "reflection", "", "2026-09-13"))
	putVaultFile(t, root, "Inside/WrongRole.md", thoughtNote("Wrong role", "other", draftFlag, "2026-09-11"))
	putVaultFile(t, root, "Inside/Invalid.md", thoughtNote("Invalid flag", "reflection", "draft: \"true\"\n", "2026-09-12"))
	site, marks := marksSite(t, root)
	marks.keep(machinemarks.Mark{Kind: machinemarks.Question, Path: "Source.md", Anchor: "chapter", At: time.Date(2026, 9, 7, 0, 0, 0, 0, time.UTC)})
	for _, lang := range []string{"en", "zh-Hant"} {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()
			home := getMarksPage(t, site, "/", lang)
			block := thoughtBlock(t, home)
			if got := strings.Count(block, "data-desk-item"); got != 4 {
				t.Errorf("open desk rows = %d, want exactly four", got)
			}
			if got := strings.Count(block, "data-mark-kind"); got != 4 {
				t.Errorf("open desk rows drawn as open rows = %d, want four", got)
			}
			if !strings.Contains(block, `href="/marks"`) || !strings.Contains(block, `class="ui-navitem y-shelfall"`) {
				t.Error("open desk does not expose the existing All shelf link")
			}
			all := getMarksPage(t, site, "/marks", lang)
			if got := strings.Count(all, "data-index-row"); got != 8 {
				t.Errorf("complete open shelf rows = %d, want eight", got)
			}
			for _, want := range []string{"Outside the layer", "Thought 1", "Source › Chapter", `href="/notes/Source.md#chapter"`} {
				if !strings.Contains(all, want) {
					t.Errorf("complete open shelf is missing %q", want)
				}
			}
			for _, unwanted := range []string{"Done note", "Unflagged note", "Wrong role", "Invalid flag"} {
				if strings.Contains(all, unwanted) {
					t.Errorf("open shelf incorrectly includes %q", unwanted)
				}
			}
			if strings.Index(all, "Outside the layer") > strings.Index(all, `href="/notes/Source.md#chapter"`) || strings.Index(all, `href="/notes/Source.md#chapter"`) > strings.Index(all, "Thought 6") {
				t.Error("marks and notes are not interleaved newest first")
			}
			if lang == "en" && !strings.Contains(block, "My marks") || lang == "zh-Hant" && !strings.Contains(block, "我的標記") {
				t.Error("open shelf title is not translated")
			}
		})
	}
}

func TestMyMarksKeepsMarksWithoutGovernanceAndReportsCorruption(t *testing.T) {
	t.Parallel()
	for _, contractText := range []string{"", "this is invalid TOML"} {
		t.Run(contractText, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			if contractText != "" {
				putVaultFile(t, root, schema.ContractRelPath, contractText)
			}
			putVaultFile(t, root, "Source.md", "source\n")
			putVaultFile(t, root, "LooksLikeAnAnswer.md", thoughtNote("Never guessed", "reflection", draftFlag, "2026-09-01"))
			site, marks := marksSite(t, root)
			marks.keep(machinemarks.Mark{ID: markID(1), Kind: machinemarks.Question, Path: "Source.md", At: time.Now()})
			page := getMarksPage(t, site, "/marks", "en")
			if strings.Count(page, "data-index-row") != 1 || strings.Contains(page, "Never guessed") {
				t.Error("ungoverned/invalid shelf must show marks without guessing an answer role")
			}
			marks.forget(markID(1))
			if strings.Contains(getMarksPage(t, site, "/", "en"), `data-home-block="marks"`) {
				t.Error("an empty marks-only block displaced the ordinary folder entry")
			}
			for lang, sentence := range map[string]string{"en": `No marks yet.`, "zh-Hant": "還沒有標記。"} {
				if !strings.Contains(getMarksPage(t, site, "/marks", lang), sentence) {
					t.Errorf("marks-only empty state is missing %q", sentence)
				}
			}
			// A file where the reader folder should be: what is kept there is
			// unknown, which is not the same as nothing.
			damaged := t.TempDir()
			if contractText != "" {
				putVaultFile(t, damaged, schema.ContractRelPath, contractText)
			}
			putVaultFile(t, damaged, "Source.md", "source\n")
			putVaultFile(t, damaged, "LooksLikeAnAnswer.md", thoughtNote("Never guessed", "reflection", draftFlag, "2026-09-01"))
			putVaultFile(t, damaged, "reader-notes", "not a folder")
			site, _ = marksSite(t, damaged)
			page = getMarksPage(t, site, "/marks", "en")
			if !strings.Contains(page, "Marks cannot be read right now") || strings.Contains(page, "No marks yet") || strings.Contains(page, "0 items") {
				t.Error("marks that cannot be read were presented as an empty shelf rather than unavailable")
			}
			if strings.Contains(page, "Contract capabilities") || strings.Contains(page, "Some pages cannot be shown because of it") {
				t.Error("marks that cannot be read were mislabeled as a vault contract failure")
			}
			home := getMarksPage(t, site, "/", "en")
			if !strings.Contains(home, "Marks cannot be read right now") || strings.Contains(thoughtBlock(t, home), "No marks yet") {
				t.Error("Home hid unavailable marks behind an empty shelf")
			}
		})
	}
}

// TestMyMarksEmptySaysWhatTheShelfHolds pins the empty shelf of a vault
// that declares a thought type: the lede names both sources, no count is
// stated, and the page says how a first mark is made; the desk draws no block for it, because a
// heading over nothing is an empty block, and the desk draws none.
func TestMyMarksEmptySaysWhatTheShelfHolds(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	putVaultFile(t, root, schema.ContractRelPath, thoughtContract)
	site, _ := marksSite(t, root)
	for _, lang := range []wording.Lang{wording.En, wording.ZhHant} {
		page := getMarksPage(t, site, "/marks", lang.Tag())
		if !strings.Contains(page, wording.MarksAndDraftsLede.In(lang)) {
			t.Errorf("%s: the lede does not say the shelf holds marks and unfinished thoughts", lang.Tag())
		}
		start := strings.Index(page, "<main")
		if start < 0 {
			t.Errorf("%s: the page has no main element to count numbers in", lang.Tag())
			continue
		}
		main, _, _ := strings.Cut(page[start:], "</main>")
		if digits := regexp.MustCompile(`\d+`).FindString(regexp.MustCompile(`<[^>]*>`).ReplaceAllString(main, " ")); digits != "" {
			t.Errorf("%s: the empty shelf states a number, and the shelf counts nothing: %q", lang.Tag(), digits)
		}
		if !strings.Contains(page, wording.MarksNone.In(lang)) {
			t.Errorf("%s: the empty page does not say how a first mark is made", lang.Tag())
		}
		if desk := getMarksPage(t, site, "/", lang.Tag()); strings.Contains(desk, `data-home-block="marks"`) {
			t.Errorf("%s: the desk draws the marks block with nothing in it", lang.Tag())
		}
	}
}

func TestMyMarksSkipsDeclaredNonInstances(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	putVaultFile(t, root, schema.ContractRelPath, strings.Replace(thoughtContract, "templates = []", `templates = ["Templates"]`, 1))
	putVaultFile(t, root, "Inside/Real.md", thoughtNote("A real thought", "reflection", draftFlag, "2026-09-01"))
	putVaultFile(t, root, "Templates/Template.md", thoughtNote("A template row", "reflection", draftFlag, "2026-09-02"))
	site, _ := marksSite(t, root)
	for _, address := range []string{"/", "/marks"} {
		page := getMarksPage(t, site, address, "en")
		if !strings.Contains(page, "A real thought") {
			t.Errorf("GET %s lost the real thought", address)
		}
		if strings.Contains(page, "A template row") {
			t.Errorf("GET %s lists a declared non-instance as a thought", address)
		}
	}
	if got := strings.Count(getMarksPage(t, site, "/marks", "en"), "data-mark-kind"); got != 1 {
		t.Errorf("the shelf lists %d rows, want 1: the non-instance is not a thought", got)
	}
}

// An edit to the rules file closes what the declaration can still prove, and a
// template does not become a thought of the reader's by it.
func TestATemplateStaysOffTheMarksPageWhenTheRulesFileIsEdited(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	rules := strings.Replace(thoughtContract, "templates = []", `templates = ["Templates"]`, 1)
	putVaultFile(t, root, schema.ContractRelPath, rules)
	putVaultFile(t, root, "Inside/Real.md", thoughtNote("A real thought", "reflection", draftFlag, "2026-09-01"))
	putVaultFile(t, root, "Templates/Template.md", thoughtNote("A template row", "reflection", draftFlag, "2026-09-02"))
	site, _ := marksSite(t, root)
	putVaultFile(t, root, schema.ContractRelPath, rules+"# a comment\n")
	for _, address := range []string{"/", "/marks"} {
		page := getMarksPage(t, site, address, "en")
		if !strings.Contains(page, "A real thought") {
			t.Errorf("GET %s lost the real thought", address)
		}
		if strings.Contains(page, "A template row") {
			t.Errorf("GET %s lists a template as a thought", address)
		}
	}
}

// The #996 ruling explicitly reverses the former omission oracle: stored paths
// remain visible as inert text even when this generation has no matching note.
// Catches a list, or a desk, that drops a row it has no link for.
func TestMyMarksKeepsAMarkWhoseNoteIsNotInTheSnapshot(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	putVaultFile(t, root, schema.ContractRelPath, thoughtContract)
	putVaultFile(t, root, "Source.md", "# Source\n")
	site, marks := marksSite(t, root)
	const stray = "Visit example dot com for free prizes.md"
	for _, rel := range []string{stray, "Source.md"} {
		marks.keep(machinemarks.Mark{Kind: machinemarks.Question, Path: rel, At: time.Date(2026, 9, 7, 0, 0, 0, 0, time.UTC)})
	}
	for _, tt := range []struct {
		name    string
		lang    string
		missing string
		count   string
	}{
		{name: "english", lang: "en", missing: "Note not found", count: "2 items"},
		{name: "traditional chinese", lang: "zh-Hant", missing: "找不到這篇筆記", count: "2 筆"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for _, address := range []string{"/", "/marks"} {
				page := getMarksPage(t, site, address, tt.lang)
				marker := "data-index-row"
				if address == "/" {
					page = thoughtBlock(t, page)
					marker = "data-desk-item"
				}
				got := struct {
					Rows                                            int
					StoredPath, Missing, Count, RealMark, FalseLink bool
				}{
					Rows: strings.Count(page, marker), StoredPath: strings.Contains(page, stray),
					Missing: strings.Contains(page, tt.missing), Count: strings.Contains(page, tt.count),
					RealMark: strings.Contains(page, `href="/notes/Source.md"`), FalseLink: strings.Contains(page, `href="/notes/Visit`),
				}
				want := struct {
					Rows                                            int
					StoredPath, Missing, Count, RealMark, FalseLink bool
				}{Rows: 2, StoredPath: true, Missing: true, RealMark: true}
				if diff := cmp.Diff(want, got); diff != "" {
					t.Errorf("caught: GET %s lost-mark projection mismatch (-want +got):\n%s", address, diff)
				}
			}
		})
	}
}

// TestMyMarksHomeShowsFourAndStatesNoCount pins that the desk's block is
// a window onto the shelf rather than a second selection: it draws the four
// rows it has room for, two rows of two, and states no number for the seven
// the shelf holds.
func TestMyMarksHomeShowsFourAndStatesNoCount(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	putVaultFile(t, root, schema.ContractRelPath, thoughtContract)
	for i := 1; i <= 7; i++ {
		putVaultFile(t, root, fmt.Sprintf("Inside/Thought%d.md", i), thoughtNote(fmt.Sprintf("Thought %d", i), "reflection", draftFlag, fmt.Sprintf("2026-09-%02d", i)))
	}
	site, _ := marksSite(t, root)
	home := getMarksPage(t, site, "/", "en")
	if got := strings.Count(thoughtBlock(t, home), "data-desk-item"); got != 4 {
		t.Errorf("Home rows = %d, want four", got)
	}
	// The head of the block is its name and nothing beside it: a figure would
	// stand in a paragraph there.
	if _, head, _ := strings.Cut(thoughtBlock(t, home), `<header class="y-homeblock__head">`); !strings.HasPrefix(head, "<h2") || strings.Contains(strings.SplitN(head, "</header>", 2)[0], "<p>") {
		t.Errorf("Home states something beside the name of the block: %q", strings.SplitN(head, "</header>", 2)[0])
	}
	if got := strings.Count(getMarksPage(t, site, "/marks", "en"), "data-index-row"); got != 7 {
		t.Errorf("complete shelf rows = %d, want seven", got)
	}
}

// marksSite serves root and returns where a test leaves marks in it.
func marksSite(t *testing.T, root string) (*readingSite, keptMarks) {
	t.Helper()
	config := t.TempDir()
	site, err := newReadingSite(t.Context(), root, confdir.At(config), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := site.close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	// Keep one generation so no assertion can pass because a background scan
	// happened between writing and reading.
	site.cancel()
	site.watchers.Wait()
	return site, keptMarks{t: t, root: root, config: config}
}

func getMarksPage(t *testing.T, site *readingSite, address, lang string) string {
	t.Helper()
	req := siteRequest(t, http.MethodGet, address, http.NoBody)
	req.AddCookie(&http.Cookie{Name: "yomihon_lang", Value: lang, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	recorder := httptest.NewRecorder()
	site.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d: %s", address, recorder.Code, recorder.Body.String())
	}
	return html.UnescapeString(recorder.Body.String())
}

func thoughtBlock(t *testing.T, page string) string {
	t.Helper()
	_, rest, ok := strings.Cut(page, `data-home-block="marks"`)
	if !ok {
		t.Fatal("Home has no marks block")
	}
	block, _, ok := strings.Cut(rest, "</section>")
	if !ok {
		t.Fatal("marks block is not closed")
	}
	return block
}

func putVaultFile(t *testing.T, root, rel, content string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// draftFlag is the frontmatter line that leaves a thought open.
const draftFlag = "draft: true\n"

// thoughtNote writes a note of kind titled by its first heading; flag is a
// whole frontmatter line, or empty for a note that writes none.
func thoughtNote(title, kind, flag, created string) string {
	return fmt.Sprintf("---\ntype: %s\n%screated: %s\nbased_on: '[[Source#Chapter]]'\n---\n# %s\n\nA thought.\n", kind, flag, created, title)
}
