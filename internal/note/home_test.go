package note_test

import (
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/schema/schematest"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

func deskBlock(t *testing.T, body, name string) string {
	t.Helper()
	return between(t, body, `data-home-block="`+name+`"`, "</section>")
}

// identityOf is what a page carries for a note of these bytes.
func identityOf(content string) string {
	sum := vault.ContentIdentity([]byte(content))
	return hex.EncodeToString(sum[:])
}

func TestTheDeskOfAPlainFolderOffersWhatTheFolderHolds(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{"README.md": "# Vault\n\nREADME body.\n", "todo.txt": "buy coffee\n", "Notes/a.md": "words\n"}), nil)
	body := page(t, h, "/")
	holds(t, "the desk", body, "data-home-readme")
	holds(t, "the folders", deskBlock(t, body, "folders"), `href="/notes/README.md"`, `href="/notes/todo.txt"`, `href="/folders/Notes"`)
	lacks(t, "the desk", body, "README body.", "data-home-fault")

	files := deskBlock(t, page(t, open(t, writeNotes(t, map[string]string{"todo.txt": "buy coffee\n"}), nil), "/"), "folders")
	holds(t, "the desk of a folder that holds no note", files, "0 篇", `href="/notes/todo.txt"`)
	lacks(t, "the desk of a folder that holds no note", files, `data-nothing="shelf"`)

	empty := page(t, open(t, t.TempDir(), nil), "/")
	holds(t, "the desk of an empty folder", empty, `data-home-block="folders"`)
	lacks(t, "the desk of an empty folder", empty, `data-home-block="courses"`, `data-home-block="indexes"`, "vault-schema.toml", "data-desk-item")
}

func TestTheDeskOffersWhatChangedLast(t *testing.T) {
	root := t.TempDir()
	for day := 1; day <= 6; day++ {
		name := fmt.Sprintf("n%d.md", day)
		write(t, root, name, "words\n")
		if err := os.Chtimes(filepath.Join(root, name), time.Time{}, time.Date(2026, 3, day, 0, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	}
	recent := deskBlock(t, page(t, open(t, root, nil), "/"), "recent")
	holds(t, "what changed last", recent, `href="/notes/n6.md"`, `href="/notes/n2.md"`)
	lacks(t, "what changed last", recent, `href="/notes/n1.md"`)
}

func TestTheDeskShortensTheReadersHomeFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	write(t, home, "notes/note.md", "words\n")
	body := page(t, open(t, filepath.Join(home, "notes"), nil), "/")
	holds(t, "the desk", body, "<code>"+filepath.Join("~", "notes")+"</code>")
	lacks(t, "the desk", body, home)
}

func TestTheDeskSaysOnceWhichPartOfTheRulesItCannotUse(t *testing.T) {
	const (
		course, badCourse       = "[types.study-path]\nrole = \"course\"\n", "[types.study-path]\nrole = \"missing-role\"\n"
		templates, badTemplates = `["System/templates"]`, `["."]`
		courseCause             = `type "study-path" has the unknown role "missing-role"`
		templateCause           = `invalid artifact policy: templates contains "."`
	)
	for _, tt := range []struct {
		name       string
		replace    []string
		unreadable bool
		causes     []string
	}{
		{name: "roles", replace: []string{course, badCourse}, causes: []string{courseCause}},
		{name: "templates", replace: []string{templates, badTemplates}, causes: []string{templateCause}},
		{name: "both", replace: []string{course, badCourse, templates, badTemplates}, causes: []string{courseCause, templateCause}},
		{name: "none can be read", unreadable: true, causes: []string{"toml: line 42"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			from := sources(t, writeNotes(t, map[string]string{
				"Maps/path.md": "---\ntype: study-path\n---\n# Path\n\n## Part {sequence=primary}\n\n- [[Draft]]\n", "Writing/Draft.md": "---\ntype: writing\n---\n",
			}), rules(t, tt.replace...))
			if tt.unreadable {
				governance := schema.Unreadable(errors.New("toml: line 42"))
				from.Contract = nil
				from.Authority = func() schema.Authority { return schema.CaptureAuthority(nil, governance) }
				from.Snapshot = scanGoverned(t, from.Source, nil, governance).Current
			}
			h := handlerOf(from)
			desk := html.UnescapeString(page(t, h, "/"))
			for _, cause := range []string{courseCause, templateCause, "toml: line 42"} {
				want := 0
				for _, c := range tt.causes {
					if c == cause {
						want = 1
					}
				}
				if got := strings.Count(desk, cause); got != want || strings.Count(deskBlock(t, desk, "faults"), cause) != want {
					t.Errorf("the desk says %q %d times, want %d, among its faults", cause, got, want)
				}
			}
			lacks(t, "the courses", deskBlock(t, desk, "courses"), "data-desk-item")
			// Reading never waits for the rules.
			holds(t, "the folder index", page(t, h, "/folders"), `href="/folders/Writing"`)
			note := html.UnescapeString(page(t, h, "/notes/Writing/Draft.md"))
			holds(t, "the rail of a note", between(t, note, `<section class="y-navdiag"`, "</section>"), tt.causes...)
		})
	}
}

func TestTheDeskTellsACourseItCannotReadFromOneWithNoLessons(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{
		"Maps/broken.md":  "---\ntype: study-path\n---\n# Broken course\n\n## Part\n\n- [[Open]]\n",
		"Maps/prose.md":   "---\ntype: study-path\n---\n# Prose only\n\nWords.\n",
		"Maps/working.md": "---\ntype: study-path\n---\n# Working course\n\n## Part {sequence=primary}\n\n- [[Open]]\n",
		"Writing/Open.md": lessonNote,
	}), rules(t))
	courses := deskBlock(t, page(t, h, "/"), "courses")
	for title, want := range map[string]struct {
		count  string
		unread bool
	}{"Broken course": {"0 單元", true}, "Prose only": {"0 單元", false}, "Working course": {"1 單元", false}} {
		card := between(t, courses, title, "</a>")
		holds(t, "the card of "+title, card, want.count)
		if got := strings.Contains(card, "未讀到課程結構"); got != want.unread {
			t.Errorf("the card of %s says its structure was not read = %v, want %v", title, got, want.unread)
		}
	}
}

func TestTheDeskLeadsBackToTheKeptPlace(t *testing.T) {
	const lesson = "---\ntype: lesson\n---\n# Listed\n\n## Cancel the work\n\nBody.\n"
	root := writeNotes(t, map[string]string{
		"Maps/Course.md":        "---\ntype: study-path\n---\n# Course\n\n## unit | Unit one | 單元一 {sequence=primary}\n\n- [[Listed one]]\n",
		"Writing/Listed one.md": lesson, "Notes/Plain.md": "words\n",
	})
	changed, gone := wording.BookmarkNoteChanged.In(wording.ZhHant), wording.BookmarkNoteGone.In(wording.ZhHant)
	for _, tt := range []struct {
		name       string
		kept       mark.Bookmark
		says, lack []string
	}{
		{
			name: "in a lesson of a course", kept: mark.Bookmark{RelPath: "Writing/Listed one.md", Anchor: "cancel-the-work", Offset: 320, Identity: identityOf(lesson)},
			says: []string{"Course · Unit one", ">Listed</h2>", "Cancel the work", `href="/notes/Writing/Listed%20one.md?at=320#cancel-the-work"`, ">1 分鐘前</time>", "data-bookmark-remove"}, lack: []string{changed},
		},
		{
			name: "in a note that changed", kept: mark.Bookmark{RelPath: "Notes/Plain.md", Identity: identityOf("other")},
			says: []string{`<p class="y-continue__kicker">Notes</p>`, changed, "data-continue-link"}, lack: []string{"y-continue__section"},
		},
		{name: "in a note that is gone", kept: mark.Bookmark{RelPath: "Notes/vanished.md"}, says: []string{gone, "Notes/vanished.md"}, lack: []string{"data-continue-link"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			from := sources(t, root, rules(t))
			tt.kept.At = time.Now()
			from.Bookmark = func() (mark.Bookmark, bool) { return tt.kept, true }
			row := between(t, page(t, handlerOf(from), "/"), "data-home-continue", "</section>")
			holds(t, "the row", row, tt.says...)
			lacks(t, "the row", row, tt.lack...)
		})
	}
	lacks(t, "the desk of a reader who kept no place", page(t, open(t, root, nil), "/"), "data-home-continue")
}

func TestTheDeskSaysWhyTheCheckingCommandsAreClosed(t *testing.T) {
	declare := func(dirs string) []string {
		return []string{"[rules]\n", "[privacy]\nnever_egress_dirs = [" + dirs + "]\n\n[rules]\n"}
	}
	root := writeNotes(t, map[string]string{"a.md": "words\n"})
	holds(t, "the closed commands", deskBlock(t, page(t, open(t, root, rules(t, declare(`"/"`)...)), "/"), "privacy"), "never_egress_dirs")

	folder := rulesFolder(t, declare(`"Private"`)...)
	contract := schematest.Load(t, folder)
	h := open(t, root, contract)
	lacks(t, "the desk under a usable declaration", page(t, h, "/"), `data-home-block="privacy"`)
	write(t, folder, schema.ContractRelPath, rulesText(t, folder)+"\n")
	contract.PrivacyPolicy().ValidateSource()
	holds(t, "the closed commands", deskBlock(t, page(t, h, "/"), "privacy"), wording.JoinGuide(wording.ContractChanged, wording.RestartYomihon, wording.ZhHant))
}

func TestAFolderReplacedAfterTheStartIsSaidUntilItIsBack(t *testing.T) {
	root := filepath.Join(t.TempDir(), "vault<&>")
	write(t, root, "Existing.md", "old folder\n")
	from := sources(t, root, nil)
	for _, tt := range []struct {
		change func() error
		says   string
	}{
		{change: func() error { return errors.Join(os.Rename(root, root+".old"), os.Mkdir(root, 0o700)) }, says: wording.NoticeRootChangedTitle.In(wording.ZhHant)},
		{change: func() error { return os.Remove(root) }, says: wording.NoticeRootUnconfirmedTitle.In(wording.ZhHant)},
		{change: func() error { return os.Rename(root+".old", root) }},
	} {
		if err := tt.change(); err != nil {
			t.Fatal(err)
		}
		from.Snapshot = scan(t, from.Source, nil).Current
		h := handlerOf(from)
		for target, opener := range map[string]string{"/": `data-home-block="notice"`, "/health": "data-health-notice"} {
			body := page(t, h, target)
			if tt.says == "" {
				lacks(t, target, body, opener)
				continue
			}
			notice := between(t, body, opener, "</section>")
			holds(t, target, html.UnescapeString(notice), tt.says, vault.Spelled(root))
			lacks(t, target, notice, "vault<&>", "no such file")
		}
		if got := page(t, h, "/freshness/Existing.md?identity="+identityOf("old folder\n")); got != "unchanged" {
			t.Errorf("a note of the folder still being read is %s, want unchanged", got)
		}
	}
}
