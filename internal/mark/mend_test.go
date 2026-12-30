package mark_test

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/mark/marktest"
)

// aMarkedVault is a vault with one mark, the file that holds it, and what the
// log says of it.
func aMarkedVault(t *testing.T) (file string, kept *mark.VaultMarks, logged *bytes.Buffer) {
	t.Helper()
	root, conf := t.TempDir(), t.TempDir()
	marktest.Leave(t, root, confdir.At(conf), machinemarks.Mark{Kind: machinemarks.Thought, Path: aNote, Body: "mine"})
	files, err := filepath.Glob(filepath.Join(root, "reader-notes", ".yomihon", "marks", "*.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatalf("the vault holds %v, %v; want one machine file", files, err)
	}
	logged = &bytes.Buffer{}
	_, kept = openMarks(t, root, conf, slog.New(slog.NewTextHandler(logged, nil)))
	return files[0], kept, logged
}

// What git took out of this computer's file is put back by the next page that
// reads the marks. A mend reads every file and pages are drawn many times a
// minute, so there is at most one in a few seconds.
func TestMendPutsBackWhatGitTook(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		file, kept, logged := aMarkedVault(t)
		was := contents(t, file)
		kept.Mend()
		if contents(t, file) != was || logged.Len() != 0 {
			t.Errorf("with nothing missing the file changed or the log says %q", logged)
		}
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		kept.Mend()
		if contents(t, file) != "" {
			t.Error("a mend a second after another read the files again")
		}
		time.Sleep(10 * time.Second)
		kept.Mend()
		if diff := cmp.Diff(was, contents(t, file)); diff != "" {
			t.Errorf("the file put back is not the file taken (-was +got):\n%s", diff)
		}
		if n := strings.Count(logged.String(), "level=INFO"); n != 1 {
			t.Errorf("the log says %q, want one line that marks were put back", logged)
		}
	})
}

// A state of the files a mend can do nothing about is logged once for as long
// as it lasts, and the vault is left as it is.
func TestMendSaysWhatItCannotMendOnce(t *testing.T) {
	t.Parallel()
	for name, spoil := range map[string]func(file string) error{
		"a file another program changed": func(file string) error {
			return os.WriteFile(filepath.Join(filepath.Dir(file), "deadbeef.jsonl"), []byte("not json at all\n"), 0o600)
		},
		"a reader folder that is a file": func(file string) error {
			folder := filepath.Dir(filepath.Dir(filepath.Dir(file)))
			if err := os.RemoveAll(folder); err != nil {
				return err
			}
			return os.WriteFile(folder, []byte("not a folder"), 0o600)
		},
		"a folder that takes no file": func(file string) error {
			if err := os.Remove(file); err != nil {
				return err
			}
			return os.Chmod(filepath.Dir(file), 0o500) // #nosec G302 -- a test makes its own folder read only
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if name == "a folder that takes no file" && (runtime.GOOS == "windows" || os.Geteuid() == 0) {
				t.Skip("a folder's mode does not stop the owner on this system")
			}
			synctest.Test(t, func(t *testing.T) {
				file, kept, logged := aMarkedVault(t)
				if err := spoil(file); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := os.Chmod(filepath.Dir(file), 0o700); err != nil { // #nosec G302 -- so that the folder can be removed
						t.Log(err)
					}
				})
				root := filepath.Join(filepath.Dir(file), "..", "..", "..")
				before := tree(t, root)
				for range 3 {
					kept.Mend()
					time.Sleep(time.Minute)
				}
				if diff := cmp.Diff(before, tree(t, root)); diff != "" {
					t.Errorf("the vault changed (-before +after):\n%s", diff)
				}
				if n := strings.Count(logged.String(), "level=WARN"); n != 1 {
					t.Errorf("the log says %q, want one warning", logged)
				}
			})
		})
	}
}
