package vault

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

const (
	cafeComposed   = "Caf\u00e9.md"
	cafeDecomposed = "Cafe\u0301.md"
)

// A scan leaves out names that begin with a dot, what the vault's own ignore
// file names, installed packages, and the folders the rules exclude. It says of
// a path that is not there whether it would have looked.
func TestAScanListsTheVaultAndKnowsWhatItLeavesOut(t *testing.T) {
	t.Parallel()
	root, reader := vaultOf(t,
		"Notes/"+cafeDecomposed, "Notes/x.log.md", "keep.log.md", "Makefile", "a c.md", "a/weird.XYZ",
		".hidden.md", "Notes/.trash/old.md",
		"drafts/b.md", "Notes/drafts/c.md", "Notes/nested/.gitignore", "Notes/nested/n.md",
		"node_modules/pkg/README.md", "Notes/node_modules/pkg/README.md",
		"env/pyvenv.cfg", "env/lib/README.md", "venv/notes.md", "odd/pyvenv.cfg/inner.md",
		"courses/C1/lab/main.go", "courses/C1/lab/notes/in.md", "courses/C1/lesson.md", "courses/lab/main.go",
	)
	write(t, root, ".gitignore", "drafts/\n*.log.md\n!keep.log.md\n")
	write(t, root, "Notes/nested/.gitignore", "*.md\n") // only the one at the top is read
	reader.SetBoundary(NewBoundary([]string{"courses/*/lab"}))
	want := []string{
		"Makefile", "Notes/" + cafeComposed, "Notes/nested/n.md", "a c.md", "a/weird.XYZ",
		"courses/C1/lesson.md", "courses/lab/main.go", "keep.log.md", "odd/pyvenv.cfg/inner.md", "venv/notes.md",
	}
	for name, scan := range scans(t, reader) {
		if diff := cmp.Diff(want, paths(scan)); diff != "" {
			t.Errorf("%s (-want +got):\n%s", name, diff)
		}
		if len(scan.Problems()) != 0 || len(scan.Skipped()) != 0 {
			t.Errorf("%s: problems %v and skipped %v, want none", name, scan.Problems(), scan.Skipped())
		}
		for _, p := range []string{
			".hidden.md", ".git/config", "Notes/.trash/old.md", "drafts/not-written-yet.md", "Notes/drafts/c.md", "Notes/x.log.md",
			"node_modules/x.md", "Notes/node_modules/pkg/README.md", "env", "env/lib/README.md", "courses/C1/lab/x.md",
		} {
			if !scan.OutsideScan(p) || scan.Contains(p) {
				t.Errorf("%s: %s counts as looked at (OutsideScan %t, Contains %t)", name, p, scan.OutsideScan(p), scan.Contains(p))
			}
		}
		for _, p := range []string{"Notes/missing.md", "a.b/c.d.md", "venv/x.md", "courses/lab/x.md", "elsewhere/gone.md"} {
			if scan.OutsideScan(p) || scan.Contains(p) {
				t.Errorf("%s: %s, which is not there, is said to be left out (%t) or there (%t)", name, p, scan.OutsideScan(p), scan.Contains(p))
			}
		}
		for _, p := range append(want, ".", "Notes", "courses/C1") {
			if !scan.Contains(p) || p != "." && scan.OutsideScan(p) {
				t.Errorf("%s does not hold %s", name, p)
			}
		}
		if entry, ok := scan.Entry("Notes/" + cafeComposed); !ok || entry.Size() != int64(len("Notes/"+cafeDecomposed)) || time.Since(entry.ModTime()) > time.Hour {
			t.Errorf("%s: Entry = %q, %t, of %d bytes at %v", name, entry.Path(), ok, entry.Size(), entry.ModTime())
		}
		if _, ok := scan.Entry("Notes/" + cafeDecomposed); ok {
			t.Errorf("%s answers to a spelling that no address has", name)
		}
	}
}

// The reader folder at the top of the vault, in any letter case, holds the
// reader's own marks and is no note, whatever the rules say.
func TestReaderFolderIsNoPartOfAScan(t *testing.T) {
	t.Parallel()
	_, reader := vaultOf(t, "reader-notes/mine.md", "notes/reader-notes/nested.md")
	for name, scan := range scans(t, reader) {
		if diff := cmp.Diff([]string{"notes/reader-notes/nested.md"}, paths(scan)); diff != "" {
			t.Errorf("%s (-want +got):\n%s", name, diff)
		}
		for p, want := range map[string]bool{
			"reader-notes/mine.md": true, "Reader-Notes/.yomihon/marks/ab.jsonl": true, "READER-NOTES/x.md": true,
			"notes/reader-notes/nested.md": false, "reader-notes": false,
		} {
			if scan.OutsideScan(p) != want || OutsideScan(p) != want {
				t.Errorf("%s: OutsideScan(%s) = %t, and with no scan %t, want %t", name, p, scan.OutsideScan(p), OutsideScan(p), want)
			}
		}
	}
}

// What a scan meets and cannot list is named, so that a reader who misses a
// note can find out why. Of two names that differ only in normalization one
// alone can have the address.
func TestAScanNamesWhatItCannotList(t *testing.T) {
	t.Parallel()
	const folderComposed, folderDecomposed = "Notes/\u30d7", "Notes/\u30d5\u309a"
	root, reader := vaultOf(t, "Notes/"+cafeComposed, "Notes/"+cafeDecomposed, folderComposed+"/a.md", folderDecomposed+"/b.md")
	if entries, err := os.ReadDir(filepath.Join(root, "Notes")); err != nil || len(entries) != 4 {
		t.Skipf("this filesystem folds the two spellings into one: %d entries, %v", len(entries), err)
	}
	if err := os.WriteFile(filepath.Join(root, "Notes")+"/100%\x95\\.md", nil, 0o600); err != nil {
		t.Skipf("this filesystem takes no name that is not UTF-8: %v", err)
	}
	link(t, filepath.Join(root, "Notes"), filepath.Join(root, "link"))
	wantSkipped := []SkipDiagnostic{
		{path: "Notes/100%25%95%5C.md", kind: SkipNotUTF8},
		{path: "Notes/" + cafeComposed, kind: SkipSameName, spelled: "Notes/" + cafeComposed, kept: "Notes/" + cafeDecomposed},
		{path: folderComposed, kind: SkipSameName, spelled: folderComposed, kept: folderDecomposed},
		{path: "link", kind: SkipSymlink},
	}
	for name, scan := range scans(t, reader) {
		if diff := cmp.Diff(wantSkipped, scan.Skipped(), cmp.AllowUnexported(SkipDiagnostic{})); diff != "" {
			t.Errorf("%s skipped (-want +got):\n%s", name, diff)
		}
		if diff := cmp.Diff([]string{"Notes/" + cafeComposed, folderComposed + "/b.md"}, paths(scan)); diff != "" || len(scan.Problems()) != 0 {
			t.Errorf("%s, with the problems %v (-want +got):\n%s", name, scan.Problems(), diff)
		}
		entry, _ := scan.Entry("Notes/" + cafeComposed)
		if words, err := reader.ReadFile(t.Context(), entry); err != nil || string(words) != "Notes/"+cafeDecomposed {
			t.Errorf("%s: the note reads %q, %v, want the one of the two that was kept", name, words, err)
		}
	}
}

// One folder that cannot be listed costs an available scan that folder, and a
// complete one everything: that one is asked for where nothing may be missing.
func TestAFolderThatCannotBeListed(t *testing.T) {
	t.Parallel()
	root, reader := vaultOf(t, "Broken/lost.md", "good.md")
	forbid(t, filepath.Join(root, "Broken"), 0)
	if _, err := reader.ScanComplete(t.Context()); !errors.Is(err, os.ErrPermission) {
		t.Errorf("ScanComplete = %v, want the folder's own error", err)
	}
	scan := available(t, reader)
	if problems := scan.Problems(); len(problems) != 1 || problems[0].Path() != "Broken" || !errors.Is(problems[0].Err(), os.ErrPermission) {
		t.Errorf("Problems() = %v, want the folder", problems)
	}
	if diff := cmp.Diff([]string{"good.md"}, paths(scan)); diff != "" {
		t.Errorf("(-want +got):\n%s", diff)
	}
}

func TestAScanThatIsCancelledOrClosedAnswersNothing(t *testing.T) {
	t.Parallel()
	_, reader := vaultOf(t, "a.md")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if scan, err := reader.ScanAvailable(ctx); !errors.Is(err, context.Canceled) || len(scan.Files()) != 0 {
		t.Errorf("cancelled, ScanAvailable = %v, %v", paths(scan), err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if scan, err := reader.ScanAvailable(t.Context()); !errors.Is(err, os.ErrClosed) || len(scan.Files()) != 0 {
		t.Errorf("closed, ScanAvailable = %v, %v", paths(scan), err)
	}
}

// SameFiles is what decides that nothing has to be read again.
func TestSameFilesSeesEveryChangeOfTheVault(t *testing.T) {
	t.Parallel()
	at := time.Unix(1_700_000_000, 0)
	for name, change := range map[string]func(root, note string) error{
		"none":         func(string, string) error { return nil },
		"later":        func(_, note string) error { return os.Chtimes(note, at, at.Add(time.Second)) },
		"longer":       func(_, note string) error { return os.WriteFile(note, []byte("a longer note"), 0o600) },
		"another mode": func(_, note string) error { return os.Chmod(note, 0o400) },
		"another file": func(root, note string) error {
			replacement := filepath.Join(root, "new")
			return errors.Join(os.WriteFile(replacement, []byte("one"), 0o600), os.Rename(replacement, note))
		},
		"another folder": func(root, note string) error {
			folder, old := filepath.Dir(note), filepath.Join(root, ".old")
			return errors.Join(os.Rename(folder, old), os.Mkdir(folder, 0o750), os.Rename(filepath.Join(old, "one.md"), note))
		},
		"one more":    func(root, _ string) error { return os.WriteFile(filepath.Join(root, "two.md"), nil, 0o600) },
		"one skipped": func(root, _ string) error { return os.Symlink("Notes", filepath.Join(root, "link")) },
		"a rule less": func(root, _ string) error { return os.WriteFile(filepath.Join(root, ".gitignore"), nil, 0o600) },
		"another spelling": func(root, _ string) error {
			return os.Rename(filepath.Join(root, cafeComposed), filepath.Join(root, cafeDecomposed))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root, reader := vaultOf(t, cafeComposed)
			note := filepath.Join(root, "Notes", "one.md")
			write(t, root, "Notes/one.md", "one")
			write(t, root, ".gitignore", "drafts/\n")
			if err := errors.Join(os.Mkdir(filepath.Join(root, "drafts"), 0o750), os.Chtimes(note, at, at)); err != nil {
				t.Fatal(err)
			}
			before := available(t, reader)
			if err := change(root, note); err != nil {
				t.Fatal(err)
			}
			if name != "later" {
				if err := os.Chtimes(note, at, at); err != nil {
					t.Fatal(err)
				}
			}
			after := available(t, reader)
			if want := name == "none"; before.SameFiles(after) != want || after.SameFiles(before) != want {
				t.Errorf("SameFiles = %t and %t, want %t", before.SameFiles(after), after.SameFiles(before), want)
			}
		})
	}
	if (Scan{}).SameFiles(Scan{}) {
		t.Error("two scans that never were are of the same files")
	}
}

func TestIgnoreRulesMatchTheWayGitReadsThem(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		rules, path string // a path that ends in a slash is a folder's
		want        bool
	}{
		{"__pycache__/", "tools/__pycache__/", true},
		{"__pycache__/", "tools/__pycache__", false},
		{"drafts", "drafts/", true},
		{"drafts", "Notes/drafts", true},
		{"*.original.txt", "work/a.original.txt", true},
		{"*.original.txt", "work/a.txt", false},
		{"a*b", "a/b", false},
		{"a**/b", "ax/y/b", false},
		{"/build", "build/", true},
		{"/build", "src/build/", false},
		{"docs/drafts", "docs/drafts/", true},
		{"docs/drafts", "site/docs/drafts/", false},
		{"note?.md", "note1.md", true},
		{"note?.md", "note.md", false},
		{"[ab].md", "a.md", true},
		{"[ab].md", "c.md", false},
		{"[!ab].md", "c.md", true},
		{"[!ab].md", "a.md", false},
		{"v[0-9].md", "v7.md", true},
		{"[abc", "a", false},
		{"[abc", "[abc", true},
		{"**/cache", "a/b/cache/", true},
		{"**/cache", "cache/", true},
		{"logs/**", "logs/today.md", true},
		{"logs/**", "logs/", false},
		{"a/**/b", "a/x/y/b", true},
		{"a/**/b", "a/b", true},
		{"*.md\n!keep.md", "Notes/keep.md", false},
		{"*.md\n!keep.md", "other.md", true},
		{"x\n!x\nx", "x", true},
		{"# drafts\n\n", "# drafts", false},
		{"\\#notes.md", "#notes.md", true},
		{"\\!important.md", "!important.md", true},
		{"drafts   ", "drafts", true},
		{"a\\ ", "a ", true},
		{"drafts\r\n", "drafts", true},
		{"Cafe\u0301/", "Caf\u00e9/", true},
		{"Build/", "build/", false},
		{"/", "a/", false},
	} {
		name, isDir := strings.CutSuffix(tt.path, "/")
		if got := parseIgnoreRules([]byte(tt.rules)).ignored(name, isDir); got != tt.want {
			t.Errorf("with the rules %q, %q is ignored = %t, want %t", tt.rules, tt.path, got, tt.want)
		}
	}
}

// Rules are read from the vault alone: a link, which may lead out of it, gives
// none, and neither does a folder of that name.
func TestWhichIgnoreFileIsRead(t *testing.T) {
	t.Parallel()
	cut := "\xEF\xBB\xBFb.md\n#"
	cut += strings.Repeat("x", maxIgnoreBytes-len(cut+"\na.md")) + "\na.md.bak\n"
	for name, tt := range map[string]struct {
		file, words string
		link        bool
		want        []string
	}{
		"a link":   {file: ".rules", words: "*.md\n", link: true, want: []string{"a.md", "b.md"}},
		"a folder": {file: ".gitignore/inner", words: "*.md\n", want: []string{"a.md", "b.md"}},
		"a byte-order mark, and a last line that is cut where the reading ends": {file: ".gitignore", words: cut, want: []string{"a.md"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root, reader := vaultOf(t, "a.md", "b.md")
			write(t, root, tt.file, tt.words)
			if tt.link {
				link(t, tt.file, filepath.Join(root, ".gitignore"))
			}
			for scanName, scan := range scans(t, reader) {
				if diff := cmp.Diff(tt.want, paths(scan)); diff != "" {
					t.Errorf("%s (-want +got):\n%s", scanName, diff)
				}
			}
		})
	}
}

func TestAnIgnoreFileThatCannotBeReadIsAProblem(t *testing.T) {
	t.Parallel()
	root, reader := vaultOf(t, ".gitignore", "a.md")
	forbid(t, filepath.Join(root, ".gitignore"), 0)
	if _, err := reader.ScanComplete(t.Context()); err == nil {
		t.Error("ScanComplete = nil, want the unreadable rules to stop it")
	}
	if problems := available(t, reader).Problems(); len(problems) != 1 || problems[0].Path() != ".gitignore" {
		t.Errorf("Problems() = %v, want the ignore file", problems)
	}
}

func TestValidExcludePattern(t *testing.T) {
	t.Parallel()
	for pattern, valid := range map[string]bool{
		"courses/*/lab": true, "agent": true,
		"": false, "/abs": false, ".": false, "a//b": false, "a/": false, "../a": false, "a\x00b": false, "[a": false,
	} {
		if why := ValidExcludePattern(pattern); (why == "") != valid {
			t.Errorf("ValidExcludePattern(%q) = %q, want it valid = %t", pattern, why, valid)
		}
	}
}
