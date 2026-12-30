package vault

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// vaultOf is an open vault that holds files, each with its path as its words
// unless it is given others.
func vaultOf(t *testing.T, files ...string) (root string, reader *Reader) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "vault")
	if err := os.Mkdir(root, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, rel := range files {
		write(t, root, rel, rel)
	}
	return root, open(t, root)
}

func open(t *testing.T, root string) *Reader {
	t.Helper()
	reader, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reader.Close() }) //nolint:errcheck // the test is over
	return reader
}

func write(t *testing.T, root, rel, words string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(words), 0o600); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, target, name string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, name); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("no links are made here: %v", err)
		}
		t.Fatal(err)
	}
}

func rename(t *testing.T, from, to string) {
	t.Helper()
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
}

// forbid takes the permissions of path away until the test ends.
func forbid(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a mode does not stop this user here")
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(path, 0o700); err != nil { // #nosec G302 -- the test's own folder, so that it can be removed
			t.Error(err)
		}
	})
}

// scans are both scans of the vault, which list the same where nothing fails.
func scans(t *testing.T, reader *Reader) map[string]Scan {
	t.Helper()
	complete, err := reader.ScanComplete(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return map[string]Scan{"ScanComplete": complete, "ScanAvailable": available(t, reader)}
}

func available(t *testing.T, reader *Reader) Scan {
	t.Helper()
	scan, err := reader.ScanAvailable(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return scan
}

func paths(scan Scan) []string {
	var held []string
	for _, entry := range scan.Files() {
		held = append(held, entry.Path())
	}
	return held
}

// lookup is the entry of rel, which the vault holds.
func lookup(t *testing.T, reader *Reader, rel string) Entry {
	t.Helper()
	entry, err := reader.Lookup(rel)
	if err != nil {
		t.Fatal(err)
	}
	return entry
}
