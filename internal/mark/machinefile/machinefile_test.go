package machinefile_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/koopa0/yomihon/internal/mark/machinefile"
	"github.com/koopa0/yomihon/internal/vault"
)

const id = "0a1b2c3d"

func folderIn(t *testing.T, root string) machinefile.Folder {
	t.Helper()
	reader, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reader.Close() }) //nolint:errcheck // the test is over
	return machinefile.Of(reader)
}

// refused asks every method for the refusal, and that nothing was written.
func refused(t *testing.T, folder machinefile.Folder, want error, untouched string) {
	t.Helper()
	before, err := os.ReadDir(untouched)
	if err != nil {
		t.Fatal(err)
	}
	if err = folder.Writable(); !errors.Is(err, want) {
		t.Errorf("Writable = %v, want %v", err, want)
	}
	if err = folder.Replace(id, []byte("x")); !errors.Is(err, want) {
		t.Errorf("Replace = %v, want %v", err, want)
	}
	if _, err = folder.Read(); !errors.Is(err, want) {
		t.Errorf("Read = %v, want %v", err, want)
	}
	if after, err := os.ReadDir(untouched); err != nil || len(after) != len(before) {
		t.Errorf("%s holds %v, %v; want it as it was", untouched, after, err)
	}
}

func TestALinkOrAFileOnTheWayIsRefused(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"reader-notes", "reader-notes/.yomihon", "reader-notes/.yomihon/marks"} {
		for kind, put := range map[string]func(root, path string) error{
			"a link to a folder of the vault": func(root, path string) error { return os.Symlink(filepath.Join(root, "Notes"), path) },
			"a link to nothing":               func(root, path string) error { return os.Symlink(filepath.Join(root, "gone"), path) },
			"a file":                          func(_, path string) error { return os.WriteFile(path, nil, 0o600) },
		} {
			t.Run(kind+" at "+name, func(t *testing.T) {
				t.Parallel()
				root := t.TempDir()
				path := filepath.Join(root, filepath.FromSlash(name))
				if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.Mkdir(filepath.Join(root, "Notes"), 0o700)); err != nil {
					t.Fatal(err)
				}
				if err := put(root, path); err != nil {
					t.Skipf("no links here: %v", err)
				}
				refused(t, folderIn(t, root), machinefile.ErrNotAFolder, filepath.Join(root, "Notes"))
			})
		}
	}
}

// Another folder at the vault's path is not the vault.
func TestAVaultThatMovedIsRefused(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not move a folder that is open")
	}
	root := filepath.Join(t.TempDir(), "vault")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	folder := folderIn(t, root)
	if err := errors.Join(os.Rename(root, root+"-moved"), os.Mkdir(root, 0o700)); err != nil {
		t.Fatal(err)
	}
	refused(t, folder, machinefile.ErrMoved, root)
}

// What replaces the file is a file of this computer's, whatever is at its name:
// a link there is replaced and not followed.
func TestReplaceWritesTheFileAndNothingALinkLeadsTo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	folder := folderIn(t, root)
	for _, bad := range []string{"", "0A1B2C3D", "../0a1b2c", "0a1b2c3d4"} {
		if err := folder.Replace(bad, nil); err == nil {
			t.Errorf("Replace took the machine id %q", bad)
		}
	}
	if err := folder.Replace(id, make([]byte, machinefile.MaxFileBytes+1)); !errors.Is(err, machinefile.ErrTooLarge) {
		t.Errorf("Replace past the limit = %v, want ErrTooLarge", err)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Errorf("a refusal left %v, %v", entries, err)
	}
	if err := folder.Replace(id, []byte("one")); err != nil {
		t.Fatal(err)
	}
	note, file := filepath.Join(root, "note.md"), filepath.Join(root, "reader-notes", ".yomihon", "marks", id+".jsonl")
	if err := errors.Join(os.WriteFile(note, []byte("a note"), 0o600), os.Remove(file)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(note, file); err == nil {
		if files, readErr := folder.Read(); readErr != nil || len(files) != 1 || files[0].Err == nil {
			t.Errorf("Read = %+v, %v; want the link refused", files, readErr)
		}
	}
	if err := folder.Replace(id, []byte("two")); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(note); err != nil || string(data) != "a note" { // #nosec G304 -- a file under t.TempDir
		t.Errorf("the note a link led to holds %q, %v", data, err)
	}
	if files, err := folder.Read(); err != nil || len(files) != 1 || files[0].ID != id || string(files[0].Data) != "two" {
		t.Errorf("Read = %+v, %v; want the one file", files, err)
	}
}
