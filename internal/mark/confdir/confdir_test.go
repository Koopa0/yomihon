package confdir_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark/confdir"
)

func homeIn(t *testing.T, configDir string) confdir.Dir {
	t.Helper()
	home, err := confdir.Home(confdir.At(configDir))
	if err != nil {
		t.Fatal(err)
	}
	return home
}

// Two folders get two directories, one folder spelled in NFC or NFD gets one, and
// the name spells nothing of the path.
func TestAVaultIsNamedByItsFolderAndSpellsNoPath(t *testing.T) {
	t.Parallel()
	config := confdir.At(t.TempDir())
	dirFor := func(root string) string {
		dir, err := confdir.VaultDir(config, root)
		if err != nil {
			t.Fatal(err)
		}
		return dir.Path()
	}
	if dirFor("/vaults/notes") == dirFor("/vaults/other") {
		t.Error("two vaults share one directory")
	}
	if dirFor("/vaults/\u30d1") != dirFor("/vaults/\u30cf\u309a") {
		t.Error("one folder spelled two ways got two directories")
	}
	home, id := filepath.Split(dirFor("/vaults/secret/notes"))
	if filepath.Clean(home) != homeIn(t, filepath.Dir(filepath.Clean(home))).Path() || id != confdir.VaultID("/vaults/secret/notes") || len(id) != 32 || strings.Trim(id, "0123456789abcdef") != "" {
		t.Errorf("the directory is %s in %s, want 32 hexadecimal digits in the reader's directory", id, home)
	}
	for name, err := range map[string]error{
		"no configuration directory": second(confdir.VaultDir(confdir.ConfigDir{}, "/vaults/notes")),
		"no vault":                   second(confdir.VaultDir(config, "")),
		"neither":                    second(confdir.Home(confdir.ConfigDir{})),
	} {
		if !errors.Is(err, confdir.ErrNotNamed) {
			t.Errorf("%s: %v, want ErrNotNamed", name, err)
		}
	}
}

func second[T any](_ T, err error) error { return err }

// A name is one file of the directory, and the zero Dir names no directory: a
// file stands at every place a bad name would reach, and none is touched.
func TestNoCallReachesOutsideItsDirectory(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	dir := homeIn(t, config)
	for _, path := range []string{filepath.Join(config, "x.json"), dir.Join("own.json"), dir.Join("sub/b.json")} {
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte("x"), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	calls := map[string]func(dir confdir.Dir, name string) error{
		"Replace":     func(dir confdir.Dir, name string) error { return confdir.Replace(dir, name, []byte("y")) },
		"Append":      func(dir confdir.Dir, name string) error { return confdir.Append(dir, name, []byte("y")) },
		"Read":        func(dir confdir.Dir, name string) error { return second(confdir.Read(dir, name, 10)) },
		"Stat":        func(dir confdir.Dir, name string) error { return second(confdir.Stat(dir, name)) },
		"Remove":      confdir.Remove,
		"Rename from": func(dir confdir.Dir, name string) error { return confdir.Rename(dir, name, "own.json") },
		"Rename to":   func(dir confdir.Dir, name string) error { return confdir.Rename(dir, "own.json", name) },
		"Exclusive": func(dir confdir.Dir, name string) error {
			return confdir.Exclusive(dir, name, func() error { return nil })
		},
	}
	for call, do := range calls {
		if err := do(confdir.Dir{}, "own.json"); !errors.Is(err, confdir.ErrNotNamed) {
			t.Errorf("%s in no directory = %v, want ErrNotNamed", call, err)
		}
		for _, name := range []string{"", ".", "..", "../x.json", "sub/b.json", `sub\b.json`, "/own.json"} {
			if err := do(dir, name); err == nil || !strings.Contains(err.Error(), "not a file name") {
				t.Errorf("%s(%q) = %v, want it refused for its name", call, name, err)
			}
		}
	}
	for _, path := range []string{filepath.Join(config, "x.json"), dir.Join("own.json"), dir.Join("sub/b.json")} {
		if got, err := os.ReadFile(path); err != nil || string(got) != "x" { // #nosec G304 -- a file under t.TempDir
			t.Errorf("%s reads %q, %v; want it as it was", path, got, err)
		}
	}
}

func TestAFileIsWrittenOwnerOnlyAndReadUpToItsLimit(t *testing.T) {
	t.Parallel()
	dir := homeIn(t, filepath.Join(t.TempDir(), "not there yet"))
	if _, err := confdir.Read(dir, "f", 10); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Read before a write = %v, want os.ErrNotExist", err)
	}
	for _, step := range []struct {
		do   func(confdir.Dir, string, []byte) error
		data string
		want string
	}{{confdir.Append, "one\n", "one\n"}, {confdir.Append, "two\n", "one\ntwo\n"}, {confdir.Replace, "3\n", "3\n"}, {confdir.Append, "4\n", "3\n4\n"}} {
		if err := step.do(dir, "f", []byte(step.data)); err != nil {
			t.Fatal(err)
		}
		if got, err := confdir.Read(dir, "f", int64(len(step.want))); err != nil || string(got) != step.want {
			t.Errorf("after %q the file reads %q, %v; want %q", step.data, got, err, step.want)
		}
	}
	if _, err := confdir.Read(dir, "f", 3); !errors.Is(err, confdir.ErrTooLarge) {
		t.Errorf("Read past the limit = %v, want ErrTooLarge", err)
	}
	if entries, err := os.ReadDir(dir.Path()); err != nil || len(entries) != 1 {
		t.Errorf("the directory holds %v, %v; want only the file", entries, err)
	}
	if runtime.GOOS != "windows" {
		for path, want := range map[string]os.FileMode{dir.Join("f"): 0o600, dir.Path(): 0o700} {
			if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
				t.Errorf("%s has mode %v, %v; want %v", path, info, err, want)
			}
		}
	}
	for range 2 {
		if err := confdir.Remove(dir, "f"); err != nil {
			t.Errorf("Remove = %v, want nil whether or not the file is there", err)
		}
	}
}

// A write that a crash cut off left its temporary file: the next one is not
// stopped by it.
func TestAFileLeftByACrashDoesNotStopTheNextWrite(t *testing.T) {
	t.Parallel()
	dir := homeIn(t, t.TempDir())
	if err := confdir.Replace(dir, "f", []byte("1")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir.Join(".f.tmp"), []byte("left"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := confdir.Replace(dir, "f", []byte("2")); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(dir.Path()); err != nil || len(entries) != 1 {
		t.Errorf("the directory holds %v, %v; want only the file", entries, err)
	}
}

// Nil means that the directory is on stable storage too. One that can be
// written and not read refuses the open its sync needs.
func TestAWriteWhoseDirectoryCannotBeSyncedIsAnError(t *testing.T) {
	t.Parallel()
	dir := homeIn(t, t.TempDir())
	if err := confdir.Replace(dir, "f", []byte("kept")); err != nil {
		t.Fatal(err)
	}
	unreadableDir(t, dir.Path(), 0o300)
	if err := confdir.Replace(dir, "f", []byte("new")); err == nil {
		t.Error("Replace = nil in a directory that cannot be synced, want an error")
	}
}

// Changes of one process and of two take turns, and one that waits for longer
// than LockWait says so.
func TestExclusiveLetsOneChangeRunAtATime(t *testing.T) {
	const each = 25
	config, held := os.Getenv("CONFDIR_TEST_CONFIG"), os.Getenv("CONFDIR_TEST_HOLD") != ""
	child := config != ""
	if !child {
		t.Parallel()
		config = t.TempDir()
	}
	dir := homeIn(t, config)
	count := func() error {
		return confdir.Exclusive(dir, "count.lock", func() error {
			data, err := confdir.Read(dir, "count", 10)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			n, _ := strconv.Atoi(string(data)) //nolint:errcheck // nothing is none
			return confdir.Replace(dir, "count", []byte(strconv.Itoa(n+1)))
		})
	}
	if held {
		err := confdir.Exclusive(dir, "count.lock", func() error {
			if err := confdir.Replace(dir, "holding", nil); err != nil {
				return err
			}
			_, err := os.Stdin.Read(make([]byte, 1)) // until the test lets it go
			return err
		})
		t.Fatal("the test ended with the lock held: ", err)
	}
	start := func(env ...string) *exec.Cmd {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestExclusiveLetsOneChangeRunAtATime$") // #nosec G204 G702 -- this test's own binary
		cmd.Env = append(append(os.Environ(), "CONFDIR_TEST_CONFIG="+config), env...)
		return cmd
	}
	var running sync.WaitGroup
	if !child {
		running.Go(func() {
			if out, err := start().CombinedOutput(); err != nil {
				t.Errorf("%v\n%s", err, out)
			}
		})
	}
	for range each {
		running.Go(func() {
			if err := count(); err != nil {
				t.Error(err)
			}
		})
	}
	running.Wait()
	if child {
		return
	}
	if data, err := confdir.Read(dir, "count", 10); err != nil || string(data) != strconv.Itoa(2*each) {
		t.Errorf("two processes counted to %s, %v; want %d", data, err, 2*each)
	}

	holder := start("CONFDIR_TEST_HOLD=1")
	pipe, err := holder.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = holder.Start(); err != nil {
		t.Fatal(err)
	}
	for !isThere(dir, "holding") {
		time.Sleep(time.Millisecond)
	}
	if err = count(); !errors.Is(err, confdir.ErrLocked) {
		t.Errorf("a change while another process holds the lock = %v, want ErrLocked", err)
	}
	// A process that is killed lets its lock go.
	if err = errors.Join(holder.Process.Kill(), pipe.Close()); err != nil {
		t.Fatal(err)
	}
	_ = holder.Wait() //nolint:errcheck // it was killed
	if err = count(); err != nil {
		t.Errorf("a change after the holder was killed = %v", err)
	}
}

func isThere(dir confdir.Dir, name string) bool {
	_, err := confdir.Stat(dir, name)
	return err == nil
}

// unreadableDir gives path mode until the test ends. It skips where a mode
// refuses nothing: on Windows, and for a privileged user.
func unreadableDir(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not refuse a directory by its permission bits")
	}
	if err := os.Chmod(path, mode); err != nil { // #nosec G302 -- the test's own temporary directory
		t.Fatal(err)
	}
	t.Cleanup(func() { // so that the directory can be removed
		if err := os.Chmod(path, 0o700); err != nil { // #nosec G302 -- a directory needs its execute bit
			t.Error(err)
		}
	})
	if opened, err := os.Open(path); err == nil { // #nosec G304 -- the test's own temporary directory
		_ = opened.Close() //nolint:errcheck // only whether it opened matters
		t.Skip("this user opens a directory it may not read")
	}
}
