package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/egress"
	"github.com/koopa0/yomihon/internal/judge"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/schema"
)

const marksContract = `[folders]
checked = ["Inside"]
templates = ["Templates"]
[fields]
common = ["type", "draft", "created"]
required = ["type"]
[types.reflection]
role = "thought"
fields = ["based_on"]
[types.other]
[privacy]
never_egress_dirs = ["Private", "Café"]
`

type marksResult struct {
	stdout, stderr string
	exit           int
}

func runMarksCommand(t *testing.T, root, configDir string, args ...string) marksResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	argv := append([]string{"--root", root}, args...)
	exit := runMarks(t.Context(), argv, config{configDir: confdir.At(configDir)}, &stdout, &stderr, false)
	return marksResult{stdout: stdout.String(), stderr: stderr.String(), exit: exit}
}

func assertMarks(t *testing.T, what string, got, want marksResult) {
	t.Helper()
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(marksResult{})); diff != "" {
		t.Errorf("%s (-want +got):\n%s", what, diff)
	}
}

func marksDay(day int) time.Time { return time.Date(2026, 9, day, 3, 4, 5, 0, time.UTC) }

func question(path, anchor string, day int) machinemarks.Mark {
	return machinemarks.Mark{Kind: machinemarks.Question, Path: path, Anchor: anchor, At: marksDay(day)}
}

// thoughtNote is a thought of the reader's still open, written on a day of
// September.
func thoughtNote(title string, day int) string {
	return fmt.Sprintf("---\ntype: reflection\ndraft: true\ncreated: 2026-09-%02d\nbased_on: '[[Source#Chapter]]'\n---\n# %s\n\nA thought.\n", day, title)
}

// thoughtsFolder is a folder with rules and one thought still open.
func thoughtsFolder(t *testing.T) (root, configDir string) {
	t.Helper()
	root = t.TempDir()
	writeFiles(t, root, map[string]string{
		schema.ContractRelPath: marksContract,
		"Source.md":            "# Source\n\n## Chapter\n\nwords\n",
		"Inside/Open.md":       thoughtNote("Open thought", 1),
	})
	return root, t.TempDir()
}

func TestMarksListsWhatIsOpenAndLeavesTheReadersWordsOut(t *testing.T) {
	t.Parallel()
	root, configDir := t.TempDir(), t.TempDir()
	writeFiles(t, root, map[string]string{
		schema.ContractRelPath:  marksContract,
		"Source.md":             "# Source\n\n## Chapter\n\nwords\n\n## Twice\n\none\n\n## Twice\n\ntwo\n",
		"Titled.md":             "# Titled\n\nbody\n",
		"Inside/Thought.md":     thoughtNote("A thought", 6),
		"Outside/Alternate.md":  thoughtNote("Outside the layer", 8),
		"Templates/Template.md": thoughtNote("A template", 8),
		"Inside/Done.md":        strings.Replace(thoughtNote("Done note", 10), "draft: true", "draft: false", 1),
		"Inside/Undated.md":     strings.Replace(thoughtNote("Undated", 1), "created: 2026-09-01\n", "", 1),
	})
	elsewhere := question("Source.md", "", 0)
	elsewhere.At = time.Date(2026, 9, 4, 20, 4, 5, 0, time.FixedZone("", -7*60*60))
	marks := []machinemarks.Mark{
		question("Source.md", "chapter", 7), elsewhere, question("Source.md", "vanished", 4), question("Source.md", "twice", 3),
		question("Gone.md", "x", 2), question("Titled.md", "titled", 1), question("Titled.md", "gone-heading", 0),
		{Kind: machinemarks.Thought, Path: "Source.md", Body: "READER'S WORDS", At: marksDay(9)},
	}
	marks[0].Body, marks[0].Quote = "READER'S WORDS", "words"
	keep(t, root, configDir, marks...)
	vaultBefore, configBefore := vaultState(t, root), vaultState(t, configDir)
	for format, golden := range map[string]string{"json": "list.jsonl", "human": "list.txt"} {
		want, err := os.ReadFile(filepath.Join("testdata", "marks", golden)) // #nosec G304 -- a fixture of this package
		if err != nil {
			t.Fatal(err)
		}
		assertMarks(t, "marks --format "+format, runMarksCommand(t, root, configDir, "--format", format), marksResult{stdout: string(want)})
	}
	if got := runMarksCommand(t, root, configDir, "--export"); got.exit != 0 {
		t.Errorf("marks --export = %d, %q", got.exit, got.stderr)
	}
	assertSameVault(t, vaultBefore, vaultState(t, root))
	assertSameVault(t, configBefore, vaultState(t, configDir))
}

// withheldTitles each spell withheld ground in a way the page or a person would
// still read as it; the tests of internal/egress hold the other spellings.
var withheldTitles = []string{
	"Plain words of Private/Secret plan.md",
	"On [[Private/Secret plan]]",
	"On [[secret plan]]",
	"On [[Cafe\u0301 menu]]",
	"On `[x](Secret%20plan.md)`",
	`On <a href="Secret plan.md">x</a>`,
	"On &#80;ri\u200bvate&#x2F;Secret plan",
}

// withheldFolder holds, beside two marks and a thought any rule lets out, one of
// everything that says something of withheld ground.
func withheldFolder(t *testing.T, rules string) (root, configDir string) {
	t.Helper()
	root, configDir = t.TempDir(), t.TempDir()
	if rules != "" {
		writeFile(t, root, schema.ContractRelPath, rules)
	}
	writeFiles(t, root, map[string]string{ // #nosec G101 -- notes, not credentials
		"Source.md":                 "# Source\n\n## Chapter\n\nPUBLIC-QUOTE\n",
		"Head.md":                   "# Head\n\n## About [[Private/Secret plan]]\n\ntext\n",
		"Inside/Open.md":            thoughtNote("Open thought", 1),
		"Inside/Cites.md":           strings.Replace(thoughtNote("Cites quietly", 3), "Source#Chapter", "Private/Secret plan#Hidden heading", 1),
		"Private/Secret plan.md":    "# Secret plan\n\n## Hidden heading\n\nSECRET-EMBEDDED\n",
		"Shows.md":                  "# Shows\n\n![[Secret plan]]\n\n## Hidden heading\n\nOWN-QUOTE\n",
		"Private/Hidden thought.md": thoughtNote("Hidden thought", 2),
		"Café/Café menu.md":         "# Café menu\n",
	})
	marks := []machinemarks.Mark{
		question("Source.md", "chapter", 4),
		question("Private/Secret plan.md", "hidden-heading", 5),
		question("private/Secret plan.md", "", 5),
		question("CAFÉ/Café menu.md", "", 5),
		question("Private/Gone.md", "", 5),
		question("Head.md", "about-private-secret-plan", 6),
		question("Deleted.md", "about-private-secret-plan", 9),
		question("Shows.md", "hidden-heading-2", 8),
		{Kind: machinemarks.Highlight, Path: "Shows.md", Anchor: "hidden-heading-2", Quote: "OWN-QUOTE", At: marksDay(6)},
		{Kind: machinemarks.Highlight, Path: "Shows.md", Quote: "SECRET-EMBEDDED", At: marksDay(6)},
		{Kind: machinemarks.Thought, Path: "Source.md", Quote: "PUBLIC-QUOTE", Body: "PUBLIC-WORDS", At: marksDay(1)},
		{Kind: machinemarks.Thought, Path: "Private/Secret plan.md", Quote: "SECRET-QUOTE", Body: "SECRET-BODY", At: marksDay(2)},
		{Kind: machinemarks.Thought, Path: "Source.md", Body: "see Private/Secret plan.md SECRET-PATH", At: marksDay(3)},
		{Kind: machinemarks.Thought, Path: "Source.md", Body: "a link [[Secret plan]] SECRET-LINK", At: marksDay(4)},
		{Kind: machinemarks.Highlight, Path: "Source.md", Quote: "SECRET-CITED in Private/Secret plan", At: marksDay(5)},
	}
	for i, title := range withheldTitles {
		rel := fmt.Sprintf("Raw %d.md", i)
		writeFile(t, root, rel, "# "+title+"\n\n## Sec\n\nwords\n")
		writeFile(t, root, "Inside/"+rel, thoughtNote(title, 7))
		marks = append(marks, question(rel, "sec", 7))
	}
	keep(t, root, configDir, marks...)
	return root, configDir
}

func TestMarksSaysNothingOfWithheldGround(t *testing.T) {
	t.Parallel()
	root, configDir := withheldFolder(t, marksContract)
	openRoot, openConfig := withheldFolder(t, strings.Replace(marksContract, `"Private", "Café"`, "", 1))
	for _, form := range []struct {
		args            []string
		public, control []string
	}{
		{[]string{"--format=json"}, []string{"Inside/Open.md", `"anchor":"chapter"`, "Deleted.md"}, []string{"Private/Hidden thought.md", "Inside/Cites.md", "about-private", "Inside/Raw 0.md", `"Raw 5.md"`}},
		{[]string{"--format=human"}, []string{"Inside/Open.md", "Source.md  Chapter", "Deleted.md", "Shows.md  (location not found)"}, []string{"Private/Hidden thought.md", "Inside/Cites.md", "Shows.md  Hidden heading"}},
		{[]string{"--export"}, []string{"PUBLIC-QUOTE", "PUBLIC-WORDS", "OWN-QUOTE\n\n— [Shows](Shows.md)\n"}, []string{"SECRET-EMBEDDED", "(Shows.md), Hidden heading", "SECRET-QUOTE", "SECRET-BODY", "SECRET-PATH", "SECRET-LINK", "SECRET-CITED", "<Raw 5.md>"}},
	} {
		got := runMarksCommand(t, root, configDir, form.args...)
		if got.exit != 0 || got.stderr != "" {
			t.Fatalf("marks %v = %d, %q; want 0 and no count of what was left out", form.args, got.exit, got.stderr)
		}
		for _, want := range form.public {
			if !strings.Contains(got.stdout, want) {
				t.Errorf("marks %v lost %q, which no rule withholds:\n%s", form.args, want, got.stdout)
			}
		}
		for _, word := range []string{"rivate", "PRIVATE", "Pri", "ecret", "SECRET", "idden", "Cites", "Gone", "Caf", "Raw"} {
			if strings.Contains(got.stdout, word) {
				t.Errorf("marks %v says %q of withheld ground:\n%s", form.args, word, got.stdout)
			}
		}
		open := runMarksCommand(t, openRoot, openConfig, form.args...)
		for _, word := range form.control {
			if !strings.Contains(open.stdout, word) {
				t.Errorf("with nothing withheld marks %v does not say %q, so its silence above proves nothing:\n%s", form.args, word, open.stdout)
			}
		}
	}
}

// everyForm runs the command as the list and as the export.
var everyForm = map[string][]string{"the list": {"--format=json"}, "the export": {"--export"}}

func TestMarksRefusesWithoutRulesItCanUse(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, rules, first, says string }{
		{"no privacy table", strings.Split(marksContract, "[privacy]")[0], egress.ErrUndeclared.Error(), ""},
		{"a privacy table that cannot be used", strings.Replace(marksContract, `"Private"`, `"../Private"`, 1), egress.ErrUnavailable.Error(), ""},
		{"a key nothing reads", "SecretKey = \"SECRET-token\"\n[privacy]\nnever_egress_dirs = [\"Private\"]\n", egress.ErrUnavailable.Error(), "could not use it"},
	} {
		for form, args := range everyForm {
			root, configDir := withheldFolder(t, tt.rules)
			got := runMarksCommand(t, root, configDir, args...)
			first, _, _ := strings.Cut(got.stderr, "\n")
			if got.exit != 2 || got.stdout != "" || first != "yomihon: "+tt.first || !strings.Contains(got.stderr, tt.says) {
				t.Errorf("%s, %s = %d, %q, %q; want 2, nothing, %q", form, tt.name, got.exit, got.stdout, got.stderr, tt.first)
			}
			for _, leaked := range []string{"SecretKey", "SECRET", "Private", egress.NoRulesFile} {
				if strings.Contains(got.stderr, leaked) {
					t.Errorf("%s, %s repeats %q: %q", form, tt.name, leaked, got.stderr)
				}
			}
		}
	}

	root, configDir := thoughtsFolder(t)
	writeFile(t, root, schema.ContractRelPath, strings.Replace(marksContract, `"Templates"`, `"../Quoted"`, 1))
	if got := runMarksCommand(t, root, configDir); got.exit != 2 || got.stdout != "" || !strings.Contains(got.stderr, "Correct templates in") || strings.Contains(got.stderr, "Quoted") {
		t.Errorf("template folders that cannot be used = %+v; want 2, nothing, and the key to correct", got)
	}
}

func TestMarksRefusesWhenTheRulesChangeWhileItReads(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, was, rel, now string
		beforeTheScan       bool
		says                string
	}{
		{"the rules are narrowed", marksContract, schema.ContractRelPath, strings.Replace(marksContract, `"Private"`, `"Private", "Inside"`, 1), false, egress.ErrUnavailable.Error()},
		{"rules appear", "", schema.ContractRelPath, marksContract, false, egress.ErrUnavailable.Error()},
		{"a vault is moved in", "", "Later/" + schema.ContractRelPath, marksContract, true, "Later"},
	} {
		for _, export := range []bool{false, true} {
			root, configDir := withheldFolder(t, tt.was)
			change := func() { writeFile(t, root, tt.rel, tt.now) }
			request := marksRequest{root: root, configDir: confdir.At(configDir), format: judge.FormatJSON, export: export, afterAssemble: change}
			if tt.beforeTheScan {
				request.afterRules, request.afterAssemble = change, nil
			}
			var stdout, stderr bytes.Buffer
			if exit := request.run(t.Context(), &stdout, &stderr); exit != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), tt.says) {
				t.Errorf("%s, export %t = %d, %q, %q; want 2, nothing, and %q", tt.name, export, exit, stdout.String(), stderr.String(), tt.says)
			}
		}
	}
}

func lockFolder(t *testing.T, dir string, mode os.FileMode) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("directory permissions do not hold for root")
	}
	if err := os.Chmod(dir, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o750); err != nil { // #nosec G302 -- lets cleanup remove the temporary folder
			t.Error(err)
		}
	})
}

// twoNamesThatAreOne writes two files whose names are one name to a reader.
func twoNamesThatAreOne(t *testing.T, dir string) {
	t.Helper()
	writeFile(t, dir, "\u304c.md", "words\n")
	writeFile(t, dir, "\u304b\u3099.md", "words\n")
	if entries, err := os.ReadDir(dir); err != nil || len(entries) < 2 {
		t.Skipf("this filesystem folds the two spellings into one file, %v", err)
	}
}

// TestMarksRefusesAFolderInsideOrAboveAVault holds the ways a vault beside the
// folder can be hard to see. The rules of that vault may withhold what is read
// here, so nothing is listed.
func TestMarksRefusesAFolderInsideOrAboveAVault(t *testing.T) {
	t.Parallel()
	const unlistable = "because v/System could not be listed: permission denied"
	link := func(target, name string) func(*testing.T, string) {
		return func(t *testing.T, wrap string) {
			t.Helper()
			path := filepath.Join(wrap, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(wrap, filepath.FromSlash(target)), path); err != nil {
				t.Skipf("symlinks are not available here: %v", err)
			}
		}
	}
	for _, tt := range []struct {
		name, open, rules string
		arrange           func(t *testing.T, wrap string)
		unknown           string
	}{
		{name: "inside", open: "top/v/Private", rules: "top/v/" + schema.ContractRelPath},
		{name: "above", open: "top", rules: "top/v/" + schema.ContractRelPath},
		{name: "a rules file that is a symlink", open: "top", rules: "shared/schemas/vault-schema.toml", arrange: link("shared/schemas/vault-schema.toml", "top/v/"+schema.ContractRelPath)},
		{name: "a schemas folder that is a symlink", open: "top", rules: "shared/schemas/vault-schema.toml", arrange: link("shared/schemas", "top/v/System/schemas")},
		{name: "a System folder that is a symlink", open: "top", rules: "shared/schemas/vault-schema.toml", arrange: link("shared", "top/v/System")},
		{name: "a System that is a file", open: "top", rules: "top/v/System"},
		{name: "a rules file an ignore rule hides", open: "top", rules: "top/v/" + schema.ContractRelPath, arrange: func(t *testing.T, wrap string) {
			t.Helper()
			writeFile(t, wrap, "top/.gitignore", "schemas/\n")
		}},
		{name: "names that are one", open: "top", rules: "top/v/" + schema.ContractRelPath, arrange: func(t *testing.T, wrap string) {
			t.Helper()
			twoNamesThatAreOne(t, filepath.Join(wrap, "top", "v", "Private"))
		}},
		{name: "a System folder that cannot be listed", open: "top", rules: "top/v/" + schema.ContractRelPath, unknown: unlistable, arrange: func(t *testing.T, wrap string) {
			t.Helper()
			twoNamesThatAreOne(t, filepath.Join(wrap, "top", "v", "Private"))
			lockFolder(t, filepath.Join(wrap, "top", "v", "System"), 0)
		}},
		{name: "a folder above that cannot be listed", open: "top/v/Private", rules: "top/v/notes.md", unknown: "because a folder above it could not be listed", arrange: func(t *testing.T, wrap string) {
			t.Helper()
			lockFolder(t, filepath.Join(wrap, "top", "v"), 0o100)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			wrap, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, wrap, tt.rules, marksContract)
			writeFile(t, wrap, "top/v/Private/Hidden thought.md", thoughtNote("Hidden thought", 2))
			if tt.arrange != nil {
				tt.arrange(t, wrap)
			}
			got := runMarksCommand(t, filepath.Join(wrap, filepath.FromSlash(tt.open)), t.TempDir())
			says, silent := fmt.Sprintf("the vault at %q", filepath.Join(wrap, "top", "v")), "Private"
			if tt.unknown != "" {
				says, silent = tt.unknown, wrap
			}
			if got.exit != 2 || got.stdout != "" || !strings.Contains(got.stderr, says) || strings.Contains(got.stderr, silent) {
				t.Errorf("marks = %+v; want 2, nothing, %q and no %q", got, says, silent)
			}
		})
	}
}

// TestMarksNamesWhatItCouldNotReadUnlessItIsWithheld runs the built program, so
// that a line anything in it logs is seen too.
func TestMarksNamesWhatItCouldNotReadUnlessItIsWithheld(t *testing.T) {
	t.Parallel()
	binary := buildYomihonBinary(t)
	note := func(content string) func(*testing.T, string) {
		return func(t *testing.T, dir string) { t.Helper(); writeFile(t, dir, "Broken.md", content) }
	}
	for _, tt := range []struct {
		name    string
		make    func(t *testing.T, dir string)
		says    string
		refuses bool
	}{
		{"frontmatter that does not parse", note("---\naliases: \"Broken\ntype: reflection\ndraft: true\n---\n# B\n"), unplacedFrontmatter + "Inside/Broken.md", false},
		{"frontmatter that does not close", note("---\ntype: reflection\ndraft: true\nA thought.\n"), unplacedFrontmatter + "Inside/Broken.md", false},
		{"a draft that is not yes or no", note("---\ntype: reflection\ndraft: \"true\"\n---\n# B\n"), unplacedFrontmatter + "Inside/Broken.md", false},
		{"a type that is not text", note("---\ntype: [reflection]\ndraft: true\n---\n# B\n"), unplacedFrontmatter + "Inside/Broken.md", false},
		{"a note too large", note(thoughtNote("Large", 9) + strings.Repeat("words\n", 200_000)), unplacedOversize + "Inside/Broken.md", false},
		{"two names that are one", twoNamesThatAreOne, unplacedName + "Inside/\u304c.md", false},
		{"a note that cannot be read", func(t *testing.T, dir string) {
			t.Helper()
			writeFile(t, dir, "Broken.md", thoughtNote("Locked", 9))
			lockFolder(t, filepath.Join(dir, "Broken.md"), 0)
		}, "Inside/Broken.md could not be read, so whether it is a thought still open is unknown; nothing was listed", true},
		{"a folder that cannot be listed", func(t *testing.T, dir string) {
			t.Helper()
			writeFile(t, dir, "Locked/Thought.md", thoughtNote("Locked", 9))
			lockFolder(t, filepath.Join(dir, "Locked"), 0)
		}, "Inside/Locked could not be listed, so whether it holds a thought still open is unknown; nothing was listed", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root, home := thoughtsFolder(t)
			list := func() (got marksResult) {
				got.exit, got.stdout, got.stderr = runYomihonBinary(t, binary, []string{"marks", "--root", root}, isolatedUserEnv(home))
				return got
			}
			before := list()
			if before.exit != 0 || before.stdout == "" {
				t.Fatalf("the folder lists nothing: %+v", before)
			}
			tt.make(t, filepath.Join(root, "Private"))
			assertMarks(t, "a withheld one changed the answer", list(), before)
			tt.make(t, filepath.Join(root, "Inside"))
			want := before
			want.stderr += "yomihon: " + tt.says + "\n"
			if tt.refuses {
				want = marksResult{exit: 2, stderr: "yomihon: " + tt.says + "\n"}
			}
			assertMarks(t, "one that may be said", list(), want)
		})
	}
}

func TestMarksOfAFolderWithNoRulesFileSaysNothingIsWithheld(t *testing.T) {
	t.Parallel()
	root, configDir := withheldFolder(t, "")
	list := runMarksCommand(t, root, configDir, "--format=json")
	if list.exit != 0 || strings.Contains(list.stdout+list.stderr, egress.NoRulesFile) {
		t.Errorf("a program is given %d, %q; want the list alone", list.exit, list.stderr)
	}
	if human := runMarksCommand(t, root, configDir, "--format=human"); !strings.HasPrefix(human.stdout, egress.NoRulesFile+"\n") {
		t.Errorf("a person's list opens with %.80q, want the sentence", human.stdout)
	}
	if export := runMarksCommand(t, root, configDir, "--export"); export.stderr != "yomihon: "+egress.NoRulesFile+"\n" || !strings.HasPrefix(export.stdout, "# Marks\n") {
		t.Errorf("the export opens with %.80q and says %q, want the sentence beside it", export.stdout, export.stderr)
	}
}

func TestMarksTellsNoMarksFromMarksItCannotRead(t *testing.T) {
	t.Parallel()
	const (
		none       = "yomihon: no question is listed from the marks file for this folder\n"
		noFile     = "yomihon: no question is listed; there is no marks file for this folder\n"
		unreadable = "yomihon: the marks for this folder cannot be read; nothing was listed\n"
		noMarks    = "# Marks\n\nLinks are relative to the vault's root folder.\n\nNo marks.\n"
	)
	for _, tt := range []struct {
		name         string
		arrange      func(t *testing.T, root, configDir string)
		list, export marksResult
	}{
		{"no file", func(*testing.T, string, string) {}, marksResult{stderr: noFile}, marksResult{stdout: noMarks}},
		{"every mark deleted", func(t *testing.T, root, configDir string) {
			t.Helper()
			m := question("Source.md", "", 1)
			m.ID = markID(1)
			keep(t, root, configDir, m)
			forget(t, root, configDir, m.ID)
		}, marksResult{stderr: none}, marksResult{stdout: noMarks}},
		{"only withheld marks", func(t *testing.T, root, configDir string) {
			t.Helper()
			keep(t, root, configDir, question("Private/Secret plan.md", "", 1))
		}, marksResult{stderr: none}, marksResult{stdout: noMarks}},
		{"a reader folder that is a file", func(t *testing.T, root, _ string) {
			t.Helper()
			writeFile(t, root, "reader-notes", "not a folder")
		}, marksResult{exit: 2, stderr: unreadable}, marksResult{exit: 2, stderr: unreadable}},
		{"one file that cannot be read", func(t *testing.T, root, _ string) {
			t.Helper()
			writeFile(t, root, marksFolder+"/deadbeef.jsonl/x", "")
		}, marksResult{stderr: none + "yomihon: some marks could not be read; this list may be incomplete\n"},
			marksResult{stdout: noMarks, stderr: "yomihon: Some marks could not be read; this export may be incomplete.\n"}},
	} {
		root, configDir := t.TempDir(), t.TempDir()
		writeFile(t, root, schema.ContractRelPath, marksContract)
		writeFile(t, root, "Source.md", "# Source\n")
		tt.arrange(t, root, configDir)
		before := vaultState(t, root)
		assertMarks(t, tt.name+", list", runMarksCommand(t, root, configDir, "--format=json"), tt.list)
		assertMarks(t, tt.name+", export", runMarksCommand(t, root, configDir, "--export"), tt.export)
		assertSameVault(t, before, vaultState(t, root))
	}
}

func TestMarksRefusesWhatItDoesNotTake(t *testing.T) {
	t.Parallel()
	root, configDir := thoughtsFolder(t)
	for _, tt := range []struct{ args, want string }{
		{"--all", "marks does not accept --all"},
		{"--deny error", "marks does not accept --deny"},
		{"--baseline x", "marks does not accept --baseline"},
		{"Notes", "marks takes no positional arguments"},
		{"--format md", "marks does not accept --format md; use json or human"},
		{"--export --format json", "--export writes Markdown and does not accept --format"},
		{"--export --adopt " + t.TempDir(), "--export writes nothing and does not accept --adopt"},
	} {
		assertMarks(t, "marks "+tt.args, runMarksCommand(t, root, configDir, strings.Fields(tt.args)...), marksResult{exit: 2, stderr: "yomihon: " + tt.want + "\n"})
	}
	assertMarks(t, "a folder that is not there", runMarksCommand(t, filepath.Join(root, "nobody-here"), configDir),
		marksResult{exit: 2, stderr: "yomihon: this folder cannot be opened as a vault; nothing was listed\n"})
	for _, args := range [][]string{nil, {"--export"}, {"--adopt", filepath.Join(root, "earlier")}} {
		var stdout, stderr bytes.Buffer
		exit := runMarks(t.Context(), append([]string{"--root", root}, args...), config{noConfigDir: "$HOME is not defined"}, &stdout, &stderr, false)
		if exit != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "no configuration directory") || !strings.Contains(stderr.String(), "$HOME is not defined") {
			t.Errorf("marks %v with no configuration directory = %d, %q, %q; want 2, nothing, and why", args, exit, stdout.String(), stderr.String())
		}
	}
}

func TestMarksGivesATerminalNothingItActsOn(t *testing.T) {
	t.Parallel()
	root, configDir := t.TempDir(), t.TempDir()
	writeFiles(t, root, map[string]string{
		schema.ContractRelPath: marksContract,
		"Inside/Loud.md":       thoughtNote("\x1b]0;pwned\a \u202Eevil\u200E\u200F\u061C", 2),
		"Inside/a\n2099-01-01  thought   Inside/Forged.md  Forged.md": thoughtNote("Two lines", 1),
		"Escapes.md": "# Esc\u202etitle\n\n## Sec\u202etion\n\ntext\n",
	})
	assertMarks(t, "marks --format human", runMarksCommand(t, root, configDir, "--format=human"), marksResult{
		stdout: "2026-09-02  thought   Inside/Loud.md  \\u001b]0;pwned\\u0007 \\u202eevil\\u200e\\u200f\\u061c\n" +
			"2026-09-01  thought   Inside/a\\n2099-01-01  thought   Inside/Forged.md  Forged.md  Two lines\n",
		stderr: "yomihon: no question is listed; there is no marks file for this folder\n",
	})
	keep(t, root, configDir, machinemarks.Mark{Kind: machinemarks.Thought, Path: "Escapes.md", Anchor: "sec-tion", Quote: "q\x1b[31mred\u0085x\u2028y", Body: "w\x1b]0;title\x07 w\u202ex\rline", At: marksDay(1)})
	out := runMarksCommand(t, root, configDir, "--export").stdout
	for _, r := range out {
		if r != '\n' && egress.ActsOnTerminal(r) {
			t.Fatalf("the export holds %U, which acts on a terminal:\n%q", r, out)
		}
	}
	if !strings.Contains(out, `\u001b[31mred`) || !strings.Contains(out, `[Esc\u202etitle]`) || !strings.Contains(out, `, Sec\u202etion`) {
		t.Errorf("the export does not show what it left out:\n%s", out)
	}
}

func TestExportWritesTheReadersMarks(t *testing.T) {
	t.Parallel()
	root, configDir := exportVault(t, marksContract)
	keep(t, root, configDir,
		machinemarks.Mark{ID: markID(1), Kind: machinemarks.Question, Path: exPipeline, Anchor: "two-signals", Body: "Why does cancel not wait?", At: marksDay(1)},
		machinemarks.Mark{ID: markID(2), Kind: machinemarks.Question, Path: exPipeline, Anchor: "other", At: marksDay(2)},
		machinemarks.Mark{ID: markID(3), Kind: machinemarks.Thought, Path: exSpace, Quote: "plain words", Body: "line one\r\nline two", At: marksDay(3)},
		machinemarks.Mark{ID: markID(4), Kind: machinemarks.Highlight, Path: exPipeline, Quote: "1. a\n2. b", At: marksDay(5)},
		machinemarks.Mark{ID: markID(5), Kind: machinemarks.Question, Path: exPipeline, Anchor: "other", Quote: "more", Body: "answered", Resolved: marksDay(6), At: marksDay(6)},
		machinemarks.Mark{ID: markID(6), Kind: machinemarks.Thought, Path: exPipeline, Body: "deleted words", At: marksDay(7)},
	)
	forget(t, root, configDir, markID(6))
	assertMarks(t, "marks --export", runMarksCommand(t, root, configDir, "--export"), marksResult{stdout: `# Marks

Links are relative to the vault's root folder.

## Open questions

— [Pipeline](Notes/go/Pipeline.md), Two signals

Why does cancel not wait?

— [Pipeline](Notes/go/Pipeline.md), Other

## Thoughts

> plain words

— [A title \[with\] marks](<Notes/My notes (draft)/Space.md>)

line one
line two

## Highlights

> ` + "```" + `
> 1. a
> 2. b
> ` + "```" + `

— [Pipeline](Notes/go/Pipeline.md)

## Resolved questions

> more

— [Pipeline](Notes/go/Pipeline.md), Other

answered
`})
}

const (
	exPipeline = "Notes/go/Pipeline.md"
	exSpace    = "Notes/My notes (draft)/Space.md"
)

func exportVault(t *testing.T, rules string) (root, configDir string) {
	t.Helper()
	root = t.TempDir()
	if rules != "" {
		writeFile(t, root, schema.ContractRelPath, rules)
	}
	writeFiles(t, root, map[string]string{
		exPipeline:               "# Pipeline\n\n## Two signals\n\ncancel() does not wait.\n\n## Other\n\nmore\n",
		exSpace:                  "# A title [with] *marks*\n\nplain words\n",
		"Private/Secret plan.md": "# Secret plan\n",
	})
	return root, t.TempDir()
}

// saying is one computer's change of one mark; an empty path deletes it.
type saying struct {
	on                 int // which computer, 0 or 1
	path, anchor, body string
	sync               bool // the two computers bring their files together first
}

// exportAfter is what computer 0 exports once two computers changed one
// thought, whose file each holds the other's of.
func exportAfter(t *testing.T, rules string, steps ...saying) string {
	t.Helper()
	var roots, configs [2]string
	for i := range roots {
		roots[i], configs[i] = exportVault(t, rules)
	}
	sync := func() {
		for from, root := range roots {
			view, err := openMarks(t, root, configs[from]).View()
			if err != nil {
				t.Fatal(err)
			}
			if view.Machine == "" {
				continue
			}
			rel := marksFolder + "/" + view.Machine + ".jsonl"
			data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))) // #nosec G304 -- a test's own path
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, roots[1-from], rel, string(data))
		}
	}
	for _, step := range steps {
		if step.sync {
			sync()
		}
		time.Sleep(3 * time.Millisecond) // a line's time is to the millisecond, and decides which value is shown
		if step.path == "" {
			forget(t, roots[step.on], configs[step.on], markID(1))
			continue
		}
		sayAgain(t, roots[step.on], configs[step.on], &machinemarks.Mark{ID: markID(1), Kind: machinemarks.Thought, Path: step.path, Anchor: step.anchor, Body: step.body, At: marksDay(1)})
	}
	sync()
	got := runMarksCommand(t, roots[0], configs[0], "--export")
	if got.exit != 0 || got.stderr != "" {
		t.Fatalf("marks --export = %d, %q", got.exit, got.stderr)
	}
	return regexp.MustCompile(`\d{4}-\d\d-\d\d \d\d:\d\d UTC`).ReplaceAllString(got.stdout, "<time>")
}

func TestExportPrintsEveryValueTwoComputersGaveAMark(t *testing.T) {
	t.Parallel()
	const secret = "SECRET words of Private/Secret plan.md"
	first := saying{on: 0, path: exPipeline, body: "first"}
	apart := func(one, other saying) []saying {
		other.on, other.sync = 1, true
		return []saying{first, other, one}
	}
	for _, tt := range []struct {
		name  string
		rules string
		steps []saying
		want  string // what follows the link to the note
	}{
		{"changed on the other alone", marksContract, []saying{first, {on: 1, path: exPipeline, body: "changed", sync: true}}, "\n\nchanged\n\nOther version:\n- <time>: thought. first\n"},
		{"deleted without knowing the other's words", marksContract, apart(saying{}, saying{path: exPipeline, body: "other"}), "\n\nOther versions:\n- <time>: deleted.\n- <time>: thought. other\n"},
		{"the same words on both", marksContract, apart(saying{path: exPipeline, body: "same"}, saying{path: exPipeline, body: "same"}), "\n\nsame\n"},
		{"different words", marksContract, apart(saying{path: exPipeline, body: "newest"}, saying{path: exPipeline, body: "other\nover two lines"}),
			"\n\nnewest\n\nOther version:\n- <time>: thought. other\n  over two lines\n"},
		{"deleted on the other", marksContract, apart(saying{path: exPipeline, body: "newest"}, saying{}), "\n\nnewest\n\nOther version:\n- <time>: deleted.\n"},
		{"moved on the other", marksContract, apart(saying{path: exPipeline, body: "same"}, saying{path: exSpace, body: "same"}),
			"\n\nsame\n\nOther version:\n- <time>: thought. — [A title \\[with\\] marks](<Notes/My notes (draft)/Space.md>)\n  same\n"},
		{"moved to another heading", marksContract, apart(saying{path: exPipeline, body: "same"}, saying{path: exPipeline, anchor: "other", body: "same"}),
			"\n\nsame\n\nOther version:\n- <time>: thought. — [Pipeline](Notes/go/Pipeline.md), Other\n  same\n"},
		{"set aside by this computer", marksContract, []saying{first, {on: 0, path: exPipeline, body: "mine", sync: true}, {on: 1, path: exPipeline, body: "theirs"}, {on: 0, path: exPipeline, body: "last", sync: true}},
			"\n\nlast\n\nOther versions:\n- <time>: thought. theirs\n- <time>: thought. mine\n"},
		{"withheld words on the other", marksContract, apart(saying{path: exPipeline, body: "newest"}, saying{path: exPipeline, body: secret}), ""},
		{"the same with nothing withheld", strings.Replace(marksContract, `"Private", `, ``, 1), apart(saying{path: exPipeline, body: "newest"}, saying{path: exPipeline, body: secret}),
			"\n\nnewest\n\nOther version:\n- <time>: thought. " + secret + "\n"},
		{"withheld words set aside", marksContract, []saying{first, {on: 0, path: exPipeline, body: secret, sync: true}, {on: 1, path: exPipeline, body: "theirs"}, {on: 0, path: exPipeline, body: "last", sync: true}}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			want := "# Marks\n\nLinks are relative to the vault's root folder.\n\n## Thoughts\n\n— [Pipeline](Notes/go/Pipeline.md)" + tt.want
			if tt.want == "" {
				want = "# Marks\n\nLinks are relative to the vault's root folder.\n\nNo marks.\n"
			}
			if diff := cmp.Diff(want, exportAfter(t, tt.rules, tt.steps...)); diff != "" {
				t.Errorf("marks --export (-want +got):\n%s", diff)
			}
		})
	}
}
