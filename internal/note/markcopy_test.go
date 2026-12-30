package note_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/schema"
)

const codeNote = "---\ntype: lesson\ntitle: Worker\n---\n# Worker\n\nIntro.\n\n## Loop\n\nRead *this* first.\n\n```go\nfor {\n\twork()\n}\n```\n"

const withholdsPrivate = "[privacy]\nnever_egress_dirs = [\"Private\"]\n"

// marksReader is a reader's session on a folder with an open note and one in the
// directory the rules may withhold, with a mark of each. The rules file stands in
// the folder, because a copy reads it again.
func marksReader(t *testing.T, privacySection string) (mux http.Handler, ids map[string]string, root string) {
	t.Helper()
	root = t.TempDir()
	rules, err := os.ReadFile(filepath.Join("..", "schema", "testdata", "contract.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for rel, content := range map[string]string{
		schema.ContractRelPath: string(rules) + "\n" + privacySection,
		"Worker.md":            codeNote,
		"Private/Diary.md":     "---\ntype: lesson\n---\n# Diary\n\n## Today\n\nA private sentence.\n",
	} {
		file := filepath.Join(root, filepath.FromSlash(rel))
		if err = os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	contract, err := schema.LoadFile(filepath.Join(root, filepath.FromSlash(schema.ContractRelPath)))
	if err != nil {
		t.Fatal(err)
	}
	mux, _ = readerSession(t, root, contract, t.TempDir(), nil)
	ids = map[string]string{}
	for name, body := range map[string]string{
		"code":    `{"kind":"question","path":"Worker.md","anchor":"loop","quote":"for { work() }","body":"when does it end?"}`,
		"line":    `{"kind":"highlight","path":"Worker.md","anchor":"loop","quote":"Read this first."}`,
		"section": `{"kind":"thought","path":"Worker.md","anchor":"loop","body":"about the loop"}`,
		"private": `{"kind":"thought","path":"Private/Diary.md","anchor":"today","quote":"A private sentence.","body":"private words"}`,
	} {
		ids[name], _ = keepMark(t, mux, body)
	}
	return mux, ids, root
}

// What a reader pastes is the passage, where it is from and their own words; a
// passage in a block of code comes out as the block writes it, though a mark
// keeps it with its white space run together.
func TestAMarkIsCopiedWithItsSource(t *testing.T) {
	t.Parallel()
	mux, ids, _ := marksReader(t, withholdsPrivate)
	for name, want := range map[string]string{
		"code":    "> ```go\n> for {\n> \twork()\n> }\n> ```\n\n— [Worker](Worker.md)，Loop\n\nwhen does it end?\n",
		"line":    "> Read this first.\n\n— [Worker](Worker.md)，Loop\n",
		"section": "— [Worker](Worker.md)，Loop\n\nabout the loop\n",
	} {
		got := serve(t, mux, http.MethodGet, "/mark/"+ids[name]+"/copy", "")
		if diff := cmp.Diff(want, got.Body.String()); got.Code != http.StatusOK || diff != "" {
			t.Errorf("copy of %s = %d (-want +got):\n%s", name, got.Code, diff)
		}
		if kind := got.Header().Get("Content-Type"); kind != "text/plain; charset=utf-8" {
			t.Errorf("copy of %s is served as %q", name, kind)
		}
	}
	if got := serve(t, mux, http.MethodGet, "/mark/0123456789abcdef0123456789abcdef/copy", ""); got.Code != http.StatusNotFound {
		t.Errorf("copy of a mark that is not kept = %d, want 404", got.Code)
	}
}

// The list is copied by kind, and only the kind asked for.
func TestTheListIsCopiedByKind(t *testing.T) {
	t.Parallel()
	mux, _, _ := marksReader(t, withholdsPrivate)
	all := serve(t, mux, http.MethodGet, "/marks/copy", "").Body.String()
	last := -1
	for _, want := range []string{"\n## 未解決的疑問\n", "when does it end?", "\n## 想法\n", "about the loop", "\n## 劃線\n", "Read this first."} {
		at := strings.Index(all, want)
		if at <= last {
			t.Errorf("%q is at %d, want it after %d in:\n%s", want, at, last, all)
		}
		last = at
	}
	one := serve(t, mux, http.MethodGet, "/marks/copy?kind=highlight", "").Body.String()
	if !strings.Contains(one, "Read this first.") || strings.Contains(one, "about the loop") {
		t.Errorf("the highlights alone read:\n%s", one)
	}
	if got := serve(t, mux, http.MethodGet, "/marks/copy?kind=resolved", ""); got.Code != http.StatusNotFound {
		t.Errorf("a copy of nothing = %d, want 404", got.Code)
	}
}

// A note the rules withhold is not handed out by any of the ways a copy is
// asked for, and nothing on a page offers one. A folder with no privacy
// declaration that can be read hands out nothing.
func TestAWithheldNoteIsNeverCopied(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, privacySection string
		open                 bool
	}{
		{name: "declared", privacySection: withholdsPrivate, open: true},
		{name: "undeclared"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mux, ids, _ := marksReader(t, tt.privacySection)
			const cite = `{"path":"Private/Diary.md","anchor":"today","quote":"A private sentence."}`
			for what, got := range map[string]int{
				"the mark":      serve(t, mux, http.MethodGet, "/mark/"+ids["private"]+"/copy", "").Code,
				"the selection": serveJSON(t, mux, http.MethodPost, "/cite", cite).Code,
			} {
				if got != http.StatusForbidden {
					t.Errorf("a copy of %s = %d, want 403", what, got)
				}
			}
			copied := serve(t, mux, http.MethodGet, "/marks/copy", "").Body.String()
			if strings.Contains(copied, "private") || strings.Contains(copied, "Diary") {
				t.Errorf("the copied list holds a withheld note:\n%s", copied)
			}
			if got := strings.Contains(copied, "about the loop"); got != tt.open {
				t.Errorf("the copied list holds the open note = %t, want %t", got, tt.open)
			}
			for address, want := range map[string]bool{"/notes/Private/Diary.md": false, "/notes/Worker.md": tt.open} {
				page := serve(t, mux, http.MethodGet, address, "").Body.String()
				if got := strings.Contains(page, "data-marks-cite"); got != want {
					t.Errorf("%s offers a copy = %t, want %t", address, got, want)
				}
				if got := strings.Contains(page, `data-mbar="copy"`); got != want {
					t.Errorf("%s draws the copy control = %t, want %t", address, got, want)
				}
			}
			list := serve(t, mux, http.MethodGet, "/marks", "").Body.String()
			if !strings.Contains(list, "private words") {
				t.Error("the reader's own page leaves out a mark they made")
			}
			if got := strings.Contains(markRow(t, list, ids["private"]), `data-mark-act="copy"`); got {
				t.Error("the row of a withheld mark offers a copy")
			}
			if got := strings.Contains(markRow(t, list, ids["line"]), `data-mark-act="copy"`); got != tt.open {
				t.Errorf("the row of an open mark offers a copy = %t, want %t", got, tt.open)
			}
			if got := strings.Contains(list, "data-marks-copy="); got != tt.open {
				t.Errorf("the page offers a copy of the list = %t, want %t", got, tt.open)
			}
		})
	}
}

// The rules file is read as it stands when the copy is asked for: ground withheld
// after the server started is withheld from the next copy.
func TestACopyAsksTheRulesFileAsItIsNow(t *testing.T) {
	t.Parallel()
	mux, ids, root := marksReader(t, withholdsPrivate)
	address := "/mark/" + ids["line"] + "/copy"
	if got := serve(t, mux, http.MethodGet, address, "").Code; got != http.StatusOK {
		t.Fatalf("a copy of an open note = %d, want 200", got)
	}
	file := filepath.Join(root, filepath.FromSlash(schema.ContractRelPath))
	rules, err := os.ReadFile(file) // #nosec G304 -- fixed path under this test's TempDir
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(rules), "[privacy]", "[privacy] # edited", 1)
	edited = strings.Replace(edited, "never_egress_dirs = [\"Private\"]", "never_egress_dirs = [\"\"]", 1)
	if err := os.WriteFile(file, []byte(edited), 0o600); err != nil { // #nosec G703 -- fixed path under this test's TempDir
		t.Fatal(err)
	}
	if got := serve(t, mux, http.MethodGet, address, "").Code; got != http.StatusForbidden {
		t.Errorf("a copy under a declaration that can no longer be honoured = %d, want 403", got)
	}
}

func markRow(t *testing.T, page, id string) string {
	t.Helper()
	_, row, ok := strings.Cut(page, `data-mark-row="`+id+`"`)
	if !ok {
		t.Fatalf("the list has no row of the mark %s", id)
	}
	row, _, _ = strings.Cut(row, "data-mark-row=")
	return row
}

// A selection is written out the way a mark is, and nothing is kept of it.
func TestASelectionIsCopiedWithItsSource(t *testing.T) {
	t.Parallel()
	mux, _, _ := marksReader(t, withholdsPrivate)
	before := serve(t, mux, http.MethodGet, "/marks", "").Body.String()
	for _, tt := range []struct {
		name, body, want string
		code             int
	}{
		{
			name: "two paragraphs", code: http.StatusOK,
			body: `{"path":"Worker.md","anchor":"","quote":"Intro.\n\nLoop","code":false,"language":""}`,
			want: "> Intro.\n>\n> Loop\n\n— [Worker](Worker.md)\n",
		},
		{
			name: "code", code: http.StatusOK,
			body: `{"path":"Worker.md","anchor":"loop","quote":"\twork()\n","code":true,"language":"go"}`,
			want: "> ```go\n> \twork()\n> ```\n\n— [Worker](Worker.md)，Loop\n",
		},
		{name: "nothing chosen", code: http.StatusBadRequest, body: `{"path":"Worker.md","quote":" "}`},
		{name: "not JSON", code: http.StatusBadRequest, body: `path=Worker.md`},
		{name: "no such note", code: http.StatusNotFound, body: `{"path":"Gone.md","quote":"x"}`},
		{name: "a passage past the bound", code: http.StatusBadRequest, body: `{"path":"Worker.md","quote":"` + strings.Repeat("x", 300<<10) + `"}`},
	} {
		got := serveJSON(t, mux, http.MethodPost, "/cite", tt.body)
		if got.Code != tt.code {
			t.Errorf("%s = %d, want %d", tt.name, got.Code, tt.code)
			continue
		}
		if tt.code == http.StatusOK {
			if diff := cmp.Diff(tt.want, got.Body.String()); diff != "" {
				t.Errorf("%s (-want +got):\n%s", tt.name, diff)
			}
		}
	}
	if after := serve(t, mux, http.MethodGet, "/marks", "").Body.String(); after != before {
		t.Error("copying a selection changed the list of marks")
	}
}

// The list shows one kind when one is chosen, and by note it stands under the
// name of each note.
func TestTheMarksPageIsNarrowedAndGrouped(t *testing.T) {
	t.Parallel()
	mux, ids, _ := marksReader(t, withholdsPrivate)
	thoughts := serve(t, mux, http.MethodGet, "/marks?kind=thought", "").Body.String()
	for name, want := range map[string]bool{"section": true, "private": true, "code": false, "line": false} {
		if got := strings.Contains(thoughts, `data-mark-row="`+ids[name]+`"`); got != want {
			t.Errorf("the thoughts hold %s = %t, want %t", name, got, want)
		}
	}
	byNote := serve(t, mux, http.MethodGet, "/marks?order=source", "").Body.String()
	diary, worker := strings.Index(byNote, `class="y-marksnote"`), strings.LastIndex(byNote, `class="y-marksnote"`)
	if diary < 0 || diary == worker || strings.Count(byNote, `class="y-marksnote"`) != 2 {
		t.Fatalf("by note, the headings stand at %d and %d; want one for each of two notes", diary, worker)
	}
	if at := strings.Index(byNote, `data-mark-row="`+ids["private"]+`"`); at < diary || at > worker {
		t.Error("the diary's mark is not under the diary")
	}
	if at := strings.Index(byNote, `data-mark-row="`+ids["code"]+`"`); at < worker {
		t.Error("the worker's mark is not under the worker")
	}
	// A row leads to the passage itself, and the page it leads to holds it.
	target := `/notes/Worker.md#mark-` + ids["line"]
	if !strings.Contains(byNote, `href="`+target+`"`) {
		t.Errorf("no row leads to %s", target)
	}
	if note := serve(t, mux, http.MethodGet, "/notes/Worker.md", "").Body.String(); !strings.Contains(note, `<mark id="mark-`+ids["line"]+`"`) {
		t.Error("the note does not hold the place its row leads to")
	}
}
