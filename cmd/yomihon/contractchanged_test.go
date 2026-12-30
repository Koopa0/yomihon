package main

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/wording"
)

// TestAContractEditedUnderARunningInstanceSaysToRestart is the moment the
// latch exists for, seen from the reader's chair. An author reads a diagnostic
// that invites an edit to the contract, makes it, and reloads the page they
// were on. Until yomihon is started again the contract's bytes are no longer
// the ones it read, so nothing derived from it may be shown — and what the
// reader is owed is the reason and the step, in their own language. They were
// handed a 404 that blamed the address they typed, and a line of English
// diagnostic on the desk and the course index.
//
// One comment line is the whole edit: it changes no declaration. What is under
// test is what the two course pages, the two indexes and the desk say about it:
// that the contract changed and yomihon must be restarted, with none of the
// English diagnostic the commands and the log keep. The latch is unchanged, and
// the lede a page carries above that sentence is not asserted here.
func TestAContractEditedUnderARunningInstanceSaysToRestart(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeRecoverySiteFixture(t, root)
	site := openReadingSite(t, root)

	surfaces := []struct{ name, target string }{
		{"the course page", "/courses/Maps/study.md"},
		{"the course read aloud", "/listen/Maps/study.md"},
		{"the course index", "/courses"},
		{"the maps index", "/indexes"},
		{"the folder index", "/folders"},
		{"a note's own page", "/notes/Maps/study.md"},
		{"the Health page", "/health"},
		{"a search by field", "/search?q=type:study-path"},
		{"the desk", "/"},
	}
	restartIn := func(lang wording.Lang) string {
		return wording.JoinGuide(wording.ContractChanged, wording.RestartYomihon, lang)
	}

	// The control. Before the edit every surface answers, and none says to
	// restart: otherwise the sentence below would be furniture on these pages
	// rather than news about the edit.
	for _, lang := range []wording.Lang{wording.ZhHant, wording.En} {
		for _, surface := range surfaces {
			code, page := pageIn(t, site, surface.target, lang)
			if code != http.StatusOK {
				t.Fatalf("%s in %s before the edit = %d, want 200", surface.name, lang, code)
			}
			if strings.Contains(words(page), restartIn(lang)) {
				t.Errorf("%s in %s says to restart before anything was edited", surface.name, lang)
			}
		}
	}

	contractPath := filepath.Join(root, filepath.FromSlash(schema.ContractRelPath))
	original, err := os.ReadFile(contractPath) // #nosec G304 -- the fixture this test just wrote, under t.TempDir
	if err != nil {
		t.Fatalf("read the contract: %v", err)
	}
	if err = os.WriteFile(contractPath, append(original, []byte("\n# note: a comment\n")...), 0o600); err != nil { // #nosec G703 -- fixed contract path under t.TempDir
		t.Fatalf("edit the contract under the running instance: %v", err)
	}

	for _, lang := range []wording.Lang{wording.ZhHant, wording.En} {
		for _, surface := range surfaces {
			t.Run(string(lang)+"/"+surface.name, func(t *testing.T) {
				t.Parallel()

				code, page := pageIn(t, site, surface.target, lang)
				if want := restartIn(lang); !strings.Contains(words(page), want) {
					t.Errorf("%s in %s does not say %q; status %d", surface.name, lang, want, code)
				}
				// The English diagnostic belongs to the log and to check. It is
				// not the interface's voice in either language.
				for _, raw := range []string{"source changed after startup", "until restart"} {
					if strings.Contains(page, raw) {
						t.Errorf("%s in %s prints the diagnostic constant (%q)", surface.name, lang, raw)
					}
				}
				if strings.HasPrefix(surface.target, "/courses/") || strings.HasPrefix(surface.target, "/listen/") {
					// The course exists; yomihon has stopped using what names
					// it. Neither a 404 nor its sentence about a mistyped
					// address is true of that.
					if code == http.StatusNotFound {
						t.Errorf("%s in %s answers 404 for a course that was there a moment ago", surface.name, lang)
					}
					if strings.Contains(page, `data-nothing="notfound"`) || strings.Contains(page, wording.NotFoundLede.In(lang)) {
						t.Errorf("%s in %s blames the address the reader typed", surface.name, lang)
					}
					if code != http.StatusServiceUnavailable {
						t.Errorf("%s in %s answered %d, want %d: the instance is refusing until restart", surface.name, lang, code, http.StatusServiceUnavailable)
					}
				}
			})
		}
	}
}

// TestARefusedRulesFileNamesTheRestartEverywhere holds each page that states
// the refusal to the step that ends it. A rules file refused at start is not
// read again, so an author who has mended it sees the old refusal until the
// restart, on whichever page they happen to be reading.
func TestARefusedRulesFileNamesTheRestartEverywhere(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeRecoverySiteFixture(t, root)
	contractPath := filepath.Join(root, filepath.FromSlash(schema.ContractRelPath))
	if err := os.WriteFile(contractPath, []byte("not_a_key = 1\n"), 0o600); err != nil { // #nosec G703 -- fixed contract path under t.TempDir
		t.Fatalf("write a rules file nothing accepts: %v", err)
	}
	site := openReadingSite(t, root)

	for _, lang := range []wording.Lang{wording.ZhHant, wording.En} {
		for _, target := range []string{
			"/", "/courses", "/indexes", "/journal", "/folders", "/health",
			"/courses/Maps/study.md", "/listen/Maps/study.md", "/notes/Maps/study.md", "/marks", "/search?q=type:study-path",
		} {
			t.Run(string(lang)+target, func(t *testing.T) {
				t.Parallel()

				code, page := pageIn(t, site, target, lang)
				said := words(page)
				if want := wording.RestartOnceMended.In(lang); !strings.Contains(said, want) {
					t.Errorf("the page does not say %q; status %d", want, code)
				}
				if !strings.Contains(said, "not_a_key") {
					t.Error("the page does not quote what was wrong with the file")
				}
				// The marks need no rules, so only the sidebar states a cause
				// there, over the courses, the indexes and the journal at once.
				if got := strings.Count(said, wording.RestartOnceMended.In(lang)); target == "/marks" && got != 1 {
					t.Errorf("the sidebar states one cause %d times, want once", got)
				}
				if strings.Contains(page, `data-nothing="notfound"`) {
					t.Errorf("the page blames the address the reader typed; status %d", code)
				}
			})
		}
	}
}

// TestARulesFileOutOfReachNamesWhatMendsIt covers a rules file that was read at
// start and cannot be read just now. The next page reads it again, so one that
// is there but refused needs no restart; one that is gone comes back by being
// put back, and only an author who took it away on purpose has to restart.
func TestARulesFileOutOfReachNamesWhatMendsIt(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name       string
		take, mend func(path string) error
		want       wording.Phrase
		gone       bool
	}{
		{
			name: "refused by its permissions",
			take: func(path string) error { return os.Chmod(path, 0) },
			mend: func(path string) error { return os.Chmod(path, 0o600) }, // #nosec G302 -- the fixture's own mode
			want: wording.ContractOutOfReach,
		},
		{
			name: "gone",
			take: func(path string) error { return os.Rename(path, path+".away") },
			mend: func(path string) error { return os.Rename(path+".away", path) },
			want: wording.ContractGone,
			gone: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if !tt.gone && runtime.GOOS == "windows" {
				t.Skip("a mode does not keep a file from being read on Windows")
			}
			root := t.TempDir()
			writeRecoverySiteFixture(t, root)
			site := openReadingSite(t, root)
			contractPath := filepath.Join(root, filepath.FromSlash(schema.ContractRelPath))
			if err := tt.take(contractPath); err != nil {
				t.Fatalf("take the rules file away: %v", err)
			}

			for _, lang := range []wording.Lang{wording.ZhHant, wording.En} {
				for _, target := range []string{"/", "/courses", "/indexes", "/courses/Maps/study.md"} {
					code, page := pageIn(t, site, target, lang)
					said := words(page)
					if want := tt.want.In(lang); !strings.Contains(said, want) {
						t.Errorf("GET %s in %s does not say %q; status %d", target, lang, want, code)
					}
					for _, step := range []wording.Phrase{wording.RestartYomihon, wording.RestartOnceMended} {
						if !tt.gone && strings.Contains(said, step.In(lang)) {
							t.Errorf("GET %s in %s says %q about a file the next request reads again", target, lang, step.In(lang))
						}
					}
				}
			}

			if err := tt.mend(contractPath); err != nil {
				t.Fatalf("give the rules file back: %v", err)
			}
			if code, page := pageIn(t, site, "/courses", wording.En); code != http.StatusOK || strings.Contains(page, "data-home-fault") {
				t.Errorf("the course index still states a fault once the file is back; status %d", code)
			}
		})
	}
}

func openReadingSite(t *testing.T, root string) *readingSite {
	t.Helper()
	site, err := newReadingSite(t.Context(), root, confdir.At(t.TempDir()), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("newReadingSite: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := site.close(); closeErr != nil {
			t.Errorf("readingSite.close() error = %v", closeErr)
		}
	})
	return site
}
