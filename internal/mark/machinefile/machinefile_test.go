package machinefile_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark/machinefile"
	"github.com/koopa0/yomihon/internal/vault"
)

const (
	thisMachine = "1f3a9c07"
	marksFolder = "reader-notes/.yomihon/marks/"
	machinePath = marksFolder + thisMachine + ".jsonl"
)

// snapshot is every name under root with its type and what it holds.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == root {
			return err
		}
		var data []byte
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			var target string
			target, err = os.Readlink(path)
			data = []byte(target)
		case d.Type().IsRegular():
			data, err = os.ReadFile(path) // #nosec G304 G122 -- a file of the test's own temporary vault, which nothing else changes
		}
		rel, relErr := filepath.Rel(root, path)
		tree[filepath.ToSlash(rel)] = d.Type().String() + " " + string(data)
		return errors.Join(err, relErr)
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

// wantChanged says what differs in root from before, and nothing else.
func wantChanged(t *testing.T, root string, before map[string]string, want ...string) {
	t.Helper()
	after := snapshot(t, root)
	var got []string
	for name := range before {
		if _, ok := after[name]; !ok {
			got = append(got, name+" (gone)")
		}
	}
	for name, now := range after {
		if was, ok := before[name]; !ok || was != now {
			got = append(got, name)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("the vault changed in %q, want %q", got, want)
	}
}

// aVault is a vault of one note, where nothing was ever marked.
func aVault(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, "courses/pg/vacuum.md", "# Vacuum\n")
	return root
}

func write(t *testing.T, root, rel, data string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o750), os.WriteFile(path, []byte(data), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func opened(t *testing.T, root string) *machinefile.Folder {
	t.Helper()
	r, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() }) //nolint:errcheck // the test is over
	f, err := machinefile.Open(r)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() }) //nolint:errcheck // the test is over
	return f
}

func replace(t *testing.T, f *machinefile.Folder, data string) {
	t.Helper()
	if err := f.Replace(thisMachine, []byte(data)); err != nil {
		t.Fatalf("Replace: %v", err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("this user cannot make a link: %v", err)
		}
		t.Fatal(err)
	}
}

// chmodFor gives the folder at path mode for the rest of the test, which is
// skipped where a mode holds nobody back.
func chmodFor(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a folder's mode does not stop this user")
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(path, 0o700); err != nil { // #nosec G302 -- the test's own folder, so that it can be removed
			t.Errorf("give %s its mode back: %v", path, err)
		}
	})
}

func TestAWriteMakesTheFoldersAndTheMachineFileAndNothingElse(t *testing.T) {
	t.Parallel()
	root := aVault(t)
	before := snapshot(t, root)
	f := opened(t, root)
	wantChanged(t, root, before)
	replace(t, f, "first\n")
	wantChanged(t, root, before, "reader-notes", "reader-notes/.yomihon", "reader-notes/.yomihon/marks", machinePath)

	write(t, root, "reader-notes/my essay.md", "# Mine\n")
	write(t, root, marksFolder+"c2e4b815.jsonl", "{\"other\":1}\n")
	// Another name of the file still holds the old write whole if the new one is
	// put in its place, and not if it is written over it, which a crash would
	// leave half done.
	old := filepath.Join(t.TempDir(), "old")
	if err := os.Link(filepath.Join(root, filepath.FromSlash(machinePath)), old); err != nil {
		t.Fatal(err)
	}
	before = snapshot(t, root)
	replace(t, f, "second\n")
	wantChanged(t, root, before, machinePath)
	if got := snapshot(t, root)[machinePath]; got != "---------- second\n" {
		t.Errorf("the machine file is %q, want the second write", got)
	}
	if got, err := os.ReadFile(old); err != nil || string(got) != "first\n" { // #nosec G304 -- the test's own file
		t.Errorf("the file was written over in place: the old one holds %q, %v", got, err)
	}
}

func TestAMachineIDOrALengthThatCannotBeIsRefused(t *testing.T) {
	t.Parallel()
	root := aVault(t)
	f := opened(t, root)
	before := snapshot(t, root)
	for _, id := range []string{"", "1f3a9c0", "1f3a9c070", "1F3A9C07", "../../xx", "1f3a9c07\n"} {
		if err := f.Replace(id, []byte("x\n")); !errors.Is(err, machinefile.ErrMachineID) {
			t.Errorf("Replace(%q) = %v, want ErrMachineID", id, err)
		}
	}
	if err := f.Replace(thisMachine, make([]byte, machinefile.MaxFileBytes+1)); !errors.Is(err, machinefile.ErrTooLarge) {
		t.Errorf("Replace of a byte too many = %v, want ErrTooLarge", err)
	}
	wantChanged(t, root, before)
	if err := f.Replace(thisMachine, make([]byte, machinefile.MaxFileBytes)); err != nil {
		t.Errorf("Replace of exactly the limit = %v, want nil", err)
	}
}

// TestAFolderOnTheWayThatIsALinkOrNotAFolderIsRefused: through a link the marks
// would be written among the author's notes, or outside the vault.
func TestAFolderOnTheWayThatIsALinkOrNotAFolderIsRefused(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, link, target string }{
		{"the reader folder is a link", "reader-notes", "courses"},
		{"the reader folder is a file", "", ""},
		{".yomihon is a link", "reader-notes/.yomihon", "essays"},
		{"marks is a link", "reader-notes/.yomihon/marks", "../../courses"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := aVault(t)
			if tt.link == "" {
				write(t, root, "reader-notes", "not a folder\n")
			} else {
				if tt.link != "reader-notes" {
					write(t, root, "reader-notes/essays/marks/keep.md", "# Keep\n")
				}
				if err := os.MkdirAll(filepath.Join(root, filepath.Dir(tt.link)), 0o750); err != nil {
					t.Fatal(err)
				}
				symlink(t, tt.target, filepath.Join(root, tt.link))
			}
			before := snapshot(t, root)
			r, err := vault.Open(root)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close() //nolint:errcheck // the test is over
			f, err := machinefile.Open(r)
			if !errors.Is(err, machinefile.ErrNotAFolder) || errors.Is(err, machinefile.ErrLink) != (tt.link != "") {
				t.Errorf("Open = %v, want ErrNotAFolder, and ErrLink for a link", err)
			}
			_ = f.Close() //nolint:errcheck // there is none when it was refused
			wantChanged(t, root, before)
		})
	}
}

func TestALinkPutInPlaceAfterOpenIsRefusedAtTheWrite(t *testing.T) {
	t.Parallel()
	root := aVault(t)
	f := opened(t, root)
	replace(t, f, "kept\n")
	if err := os.Rename(filepath.Join(root, "reader-notes"), filepath.Join(root, "moved")); err != nil {
		t.Fatal(err)
	}
	symlink(t, "courses", filepath.Join(root, "reader-notes"))
	before := snapshot(t, root)
	if err := f.Replace(thisMachine, []byte("new\n")); !errors.Is(err, machinefile.ErrNotAFolder) {
		t.Errorf("a write through a reader folder that became a link = %v, want ErrNotAFolder", err)
	}
	wantChanged(t, root, before)
}

func TestOpenRefusesAFolderPutWhereTheVaultWas(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "vault")
	write(t, root, "a.md", "# A\n")
	r, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close() //nolint:errcheck // the test is over
	if err = os.Rename(root, root+" elsewhere"); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("Windows does not rename a folder that is open: %v", err)
		}
		t.Fatal(err)
	}
	write(t, root, "b.md", "# B\n")
	f, err := machinefile.Open(r)
	if !errors.Is(err, machinefile.ErrMoved) {
		t.Errorf("Open of a vault moved away = %v, want ErrMoved", err)
	}
	_ = f.Close() //nolint:errcheck // there is none when it was refused
}

func TestAWriteThatFailsLeavesWhatWasThere(t *testing.T) {
	t.Parallel()
	for name, arrange := range map[string]func(t *testing.T, root string){
		"no file can be made": func(t *testing.T, root string) {
			t.Helper()
			write(t, root, machinePath, "kept\n")
			chmodFor(t, filepath.Join(root, filepath.FromSlash(marksFolder)), 0o500)
		},
		"the name is taken by a folder": func(t *testing.T, root string) {
			t.Helper()
			write(t, root, machinePath+"/inside", "kept\n")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := aVault(t)
			arrange(t, root)
			before := snapshot(t, root)
			if err := opened(t, root).Replace(thisMachine, []byte("new\n")); err == nil {
				t.Error("Replace = nil, want an error")
			}
			wantChanged(t, root, before)
		})
	}
}

// TestAStaleTemporaryFileIsRemovedAndNothingElse: ten minutes tell what a crash
// left from what another process is still writing.
func TestAStaleTemporaryFileIsRemovedAndNothingElse(t *testing.T) {
	t.Parallel()
	root := aVault(t)
	for name, age := range map[string]time.Duration{
		".tmp-0123456789ab":  20 * time.Minute,
		".tmp-0123456789abc": 20 * time.Minute, // not a name yomihon gives
		"c2e4b815.jsonl":     20 * time.Minute,
		"notes.md":           20 * time.Minute,
		".tmp-fedcba987654":  5 * time.Minute,
	} {
		write(t, root, marksFolder+name, "x")
		at := time.Now().Add(-age)
		if err := os.Chtimes(filepath.Join(root, filepath.FromSlash(marksFolder+name)), at, at); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, root)
	replace(t, opened(t, root), "new\n")
	wantChanged(t, root, before, marksFolder+".tmp-0123456789ab (gone)", machinePath)
}

// TestEveryWriteSyncsTheFoldersOnTheWay: a vault folder that can be written and
// not read lets the reader folder be made and refuses the open its sync needs.
// The write after, which finds the folder there, has to sync it all the same.
func TestEveryWriteSyncsTheFoldersOnTheWay(t *testing.T) {
	t.Parallel()
	root := aVault(t)
	f := opened(t, root)
	chmodFor(t, root, 0o300)
	for _, write := range []string{"the first write", "the next"} {
		if err := f.Replace(thisMachine, []byte("x\n")); err == nil {
			t.Errorf("%s, whose vault folder cannot be synced = nil, want an error", write)
		}
	}
}

func TestReadOnlyAsksTheDeepestFolderThatIsThere(t *testing.T) {
	t.Parallel()
	root := aVault(t)
	f := opened(t, root)
	for _, folder := range []string{"", "reader-notes"} {
		write(t, root, filepath.Join(folder, "a.md"), "x")
		before := snapshot(t, root)
		if ro, err := f.ReadOnly(); err != nil || ro {
			t.Errorf("ReadOnly with %q writable = %v, %v; want false", folder, ro, err)
		}
		wantChanged(t, root, before)
	}
	chmodFor(t, filepath.Join(root, "reader-notes"), 0o500)
	if ro, err := f.ReadOnly(); err != nil || !ro {
		t.Errorf("ReadOnly of a reader folder with no write bit = %v, %v; want true", ro, err)
	}
}
