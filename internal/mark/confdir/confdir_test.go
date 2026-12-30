package confdir

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestPlatformIsAnAbsoluteDirectoryOrARefusal(t *testing.T) {
	home := t.TempDir()
	name := func(dir string) (ConfigDir, error) {
		t.Setenv("HOME", dir)
		t.Setenv("home", dir)
		t.Setenv("XDG_CONFIG_HOME", "")
		t.Setenv("AppData", dir)
		return Platform()
	}
	if dir, err := name(home); err != nil || !strings.HasPrefix(dir.dir, home) {
		t.Errorf("Platform() = %q, %v; want a directory of %s", dir.dir, err, home)
	}
	if dir, err := name("relative"); !errors.Is(err, ErrNotAbsolute) || !dir.IsZero() {
		t.Errorf("Platform() in a home that is not absolute = %q, %v; want ErrNotAbsolute", dir.dir, err)
	}
	if dir, err := name(""); err == nil || !dir.IsZero() {
		t.Errorf("Platform() with no home = %q, %v; want a refusal", dir.dir, err)
	}
}

func TestAVaultIsNamedByItsFolderAndSpellsNoPath(t *testing.T) {
	t.Parallel()
	config := At(t.TempDir())
	id := func(root string) string {
		dir, err := VaultDir(config, root)
		if err != nil {
			t.Fatal(err)
		}
		return filepath.Base(dir.Path())
	}
	if got := id("/vaults/\u30d1"); len(got) != 32 || strings.Trim(got, "0123456789abcdef") != "" {
		t.Errorf("the directory is named %q, want 32 digits that say nothing of its path", got)
	}
	if id("/vaults/\u30d1") != id("/vaults/\u30cf\u309a") {
		t.Error("the same folder spelled two ways got two directories")
	}
	if id("/vaults/notes") == id("/vaults/other") {
		t.Error("two vaults share one directory")
	}
	for name, dirOf := range map[string]func() (Dir, error){
		"no configuration directory": func() (Dir, error) { return VaultDir(ConfigDir{}, "/vaults/notes") },
		"no vault root":              func() (Dir, error) { return VaultDir(config, "") },
	} {
		if dir, err := dirOf(); !errors.Is(err, ErrNotNamed) {
			t.Errorf("%s: VaultDir = %q, %v; want ErrNotNamed", name, dir.Path(), err)
		}
	}
}

func TestEveryCallRefusesAnythingButAFileNameInADirectory(t *testing.T) {
	t.Parallel()
	dir := homeIn(t)
	outside := filepath.Join(filepath.Dir(dir.Path()), "x.json")
	for _, path := range []string{outside, dir.Join("abs.json")} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for call, do := range map[string]func(dir Dir, name string) error{
		"Replace":         func(dir Dir, name string) error { return Replace(dir, name, []byte("y")) },
		"Append":          func(dir Dir, name string) error { return Append(dir, name, []byte("y")) },
		"Read":            func(dir Dir, name string) error { _, err := Read(dir, name, 10); return err },
		"Stat":            func(dir Dir, name string) error { _, err := Stat(dir, name); return err },
		"Remove":          Remove,
		"Rename from":     func(dir Dir, name string) error { return Rename(dir, name, "own.json") },
		"Rename to":       func(dir Dir, name string) error { return Rename(dir, "abs.json", name) },
		"RemoveLeftovers": RemoveLeftovers,
		"Acquire":         func(dir Dir, name string) error { _, err := Acquire(t.Context(), dir, name, 0); return err },
	} {
		for _, name := range []string{"", ".", "..", "../x.json", `sub\b.json`, "/abs.json"} {
			if err := do(dir, name); err == nil || errors.Is(err, ErrNotRegular) || errors.Is(err, os.ErrNotExist) {
				t.Errorf("%s(%q) = %v, want it refused for its name", call, name, err)
			}
		}
		if err := do(Dir{}, "f.json"); !errors.Is(err, ErrNotNamed) {
			t.Errorf("%s in no directory = %v, want ErrNotNamed", call, err)
		}
	}
	if got, err := os.ReadFile(outside); err != nil || string(got) != "x" { // #nosec G304 -- a file under t.TempDir
		t.Errorf("the file beside the directory reads %q, %v; want it as it was", got, err)
	}
}

func TestWhatIsWrittenIsTheOwnersAloneAndNothingIsLeftBesideIt(t *testing.T) {
	t.Parallel()
	for want, write := range map[string]func(Dir, string, []byte) error{"second": Replace, "firstsecond": Append} {
		dir, err := VaultDir(At(t.TempDir()), "/vaults/v")
		if err != nil {
			t.Fatal(err)
		}
		if err = errors.Join(write(dir, "f.json", []byte("first")), write(dir, "f.json", []byte("second"))); err != nil {
			t.Fatal(err)
		}
		wantFiles(t, dir, "f.json")
		if got, readErr := Read(dir, "f.json", int64(len(want))); readErr != nil || string(got) != want {
			t.Errorf("Read = %q, %v; want %q", got, readErr, want)
		}
		if _, err = Read(dir, "f.json", int64(len(want))-1); !errors.Is(err, ErrTooLarge) {
			t.Errorf("Read past the limit = %v, want ErrTooLarge", err)
		}
		if runtime.GOOS == "windows" {
			continue
		}
		file, fileErr := os.Stat(dir.Join("f.json"))
		folder, folderErr := os.Stat(dir.Path())
		if err = errors.Join(fileErr, folderErr); err != nil {
			t.Fatal(err)
		}
		if file.Mode().Perm() != 0o600 || folder.Mode().Perm() != 0o700 {
			t.Errorf("the file's mode is %v and the directory's %v, want 600 and 700", file.Mode(), folder.Mode())
		}
	}
}

func wantFiles(t *testing.T, dir Dir, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir.Path())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the directory holds %q, want %q", got, want)
	}
}

// chmodFor gives a directory a mode until the test ends, and skips the test
// where a mode holds nobody back.
func chmodFor(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a directory's mode does not stop this user")
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(path, 0o700); err != nil { // #nosec G302 -- the test's own directory, so that it can be removed
			t.Error(err)
		}
	})
}

// TestAWriteWhoseDirectoryCannotBeSyncedIsRefused: a name can be made in a
// directory that can be written and not read, and the directory not opened to
// sync it, so a power cut could take the file whose write was said to be kept.
func TestAWriteWhoseDirectoryCannotBeSyncedIsRefused(t *testing.T) {
	t.Parallel()
	replace := func(dir Dir) error { return Replace(dir, "f.json", []byte("new")) }
	appendTo := func(dir Dir) error { return Append(dir, "f.json", []byte("new")) }
	for _, tt := range []struct {
		name    string
		arrange func(dir Dir) error
		write   func(dir Dir) error
		above   bool // the directory is still to be made, in one that cannot be synced
		want    string
	}{
		{"Replace of a file", func(dir Dir) error { return Replace(dir, "f.json", []byte("kept")) }, replace, false, "kept"},
		{"the first Replace", nil, replace, true, ""},
		{"the first Append", nil, appendTo, false, ""},
		{"Append to a file another made", func(dir Dir) error { return os.WriteFile(dir.Join("f.json"), []byte("kept"), 0o600) }, appendTo, false, "kept"},
		{"Append to a file another replaced since", func(dir Dir) error {
			return errors.Join(Append(dir, "f.json", []byte("kept")),
				os.WriteFile(dir.Join("g.json"), []byte("kept"), 0o600), os.Rename(dir.Join("g.json"), dir.Join("f.json")))
		}, appendTo, false, "kept"},
		{"a lock that makes the directory", nil, func(dir Dir) error {
			return Exclusive(t.Context(), dir, "x.lock", 0, func() error { return replace(dir) })
		}, true, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := homeIn(t)
			if tt.arrange != nil {
				if err := tt.arrange(dir); err != nil {
					t.Fatal(err)
				}
			}
			shut := dir.Path()
			if tt.above {
				if err := os.Remove(shut); err != nil {
					t.Fatal(err)
				}
				shut = filepath.Dir(shut)
			}
			chmodFor(t, shut, 0o300)
			if err := tt.write(dir); err == nil {
				t.Error("the write = nil, want an error")
			}
			if got, err := os.ReadFile(dir.Join("f.json")); string(got) != tt.want || (tt.want == "") != errors.Is(err, os.ErrNotExist) {
				t.Errorf("after it the file reads %q, %v; want %q", got, err, tt.want)
			}
			if err := os.Chmod(shut, 0o700); err != nil { // #nosec G302 -- the test's own directory, to be read again
				t.Fatal(err)
			}
			if tt.want != "" {
				wantFiles(t, dir, "f.json")
			}
		})
	}
}

func TestWhatIsNotARegularFileIsNeitherReadNorAppendedTo(t *testing.T) {
	t.Parallel()
	dir := homeIn(t)
	if err := os.Mkdir(dir.Join("folder"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(dir, "folder", 1); !errors.Is(err, ErrNotRegular) {
		t.Errorf("Read of a folder = %v, want ErrNotRegular", err)
	}
	outside := filepath.Join(t.TempDir(), "elsewhere")
	names := []string{"folder"}
	if err := os.Symlink(outside, dir.Join("link")); err == nil {
		names = append(names, "link")
	}
	for _, name := range names {
		if err := Append(dir, name, []byte("x")); !errors.Is(err, ErrNotRegular) {
			t.Errorf("Append to a %s = %v, want ErrNotRegular", name, err)
		}
	}
	if _, err := os.Lstat(outside); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Append made a file through a link: %v", err)
	}
}

func TestRemoveLeftoversTakesOnlyWhatReplaceLeftForThatName(t *testing.T) {
	t.Parallel()
	dir := homeIn(t)
	left, err := os.CreateTemp(dir.Path(), temporaryPattern("ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err = left.Close(); err != nil {
		t.Fatal(err)
	}
	kept := []string{
		"ledger.jsonl", "ledger.damaged.jsonl", ".progress-123.json", ".ledger.damaged-123.jsonl",
		".ledger-123.jsonl.bak", "x.ledger-123.jsonl", ".ledger-12a.jsonl", ".ledger-.jsonl", ".ledger-12345678901.jsonl",
	}
	for _, name := range kept {
		if err = os.WriteFile(dir.Join(name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err = os.Mkdir(dir.Join(".ledger-7.jsonl"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err = RemoveLeftovers(dir, "ledger.jsonl"); err != nil {
		t.Fatal(err)
	}
	wantFiles(t, dir, append(kept, ".ledger-7.jsonl")...)
}
