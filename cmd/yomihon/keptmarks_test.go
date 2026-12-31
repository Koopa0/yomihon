package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/vault"
)

func markID(n int) string { return fmt.Sprintf("%032x", n) }

func bookmarkBody(path string) string {
	return fmt.Sprintf(`{"path":%q,"anchor":"","offset":0,"identity":%q}`, path, strings.Repeat("a", 64))
}

// keep leaves each mark in the vault, as this computer's page would. A mark with
// no id is given one, and one with no time is made now.
func keep(t *testing.T, root, configDir string, marks ...machinemarks.Mark) {
	t.Helper()
	kept := openMarks(t, root, configDir)
	for i := range marks {
		m := marks[i]
		if m.ID == "" {
			b := make([]byte, 16)
			_, _ = rand.Read(b)
			m.ID = hex.EncodeToString(b)
		}
		if m.At.IsZero() {
			m.At = time.Now()
		}
		if _, added, err := kept.Add(&m, nil); err != nil || !added {
			t.Fatalf("keep a mark: added %t, %v", added, err)
		}
	}
}

// openMarks is what the page holds of a vault's marks.
func openMarks(t *testing.T, root, configDir string) *mark.VaultMarks {
	t.Helper()
	reader, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := reader.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	store, err := mark.Open(confdir.At(configDir), reader.Name())
	if err != nil {
		t.Fatal(err)
	}
	return mark.OpenVaultMarks(store, reader, slog.New(slog.DiscardHandler))
}

// forget deletes the mark with this id, the way the page's delete does.
func forget(t *testing.T, root, configDir, id string) {
	t.Helper()
	change(t, root, configDir, id, func(m machinemarks.Mark) machinemarks.Mark {
		m.Deleted = true
		return m
	})
}

// sayAgain writes a mark as a change of the value this computer now shows, or as
// new where it shows none.
func sayAgain(t *testing.T, root, configDir string, m *machinemarks.Mark) {
	t.Helper()
	view, err := openMarks(t, root, configDir).View()
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Values(m.ID)) == 0 {
		keep(t, root, configDir, *m)
		return
	}
	change(t, root, configDir, m.ID, func(machinemarks.Mark) machinemarks.Mark { return *m })
}

func change(t *testing.T, root, configDir, id string, to func(machinemarks.Mark) machinemarks.Mark) {
	t.Helper()
	marks := openMarks(t, root, configDir)
	view, err := marks.View()
	if err != nil {
		t.Fatal(err)
	}
	values := view.Values(id)
	if len(values) == 0 {
		t.Fatalf("no mark %s to change", id)
	}
	if _, err = marks.Change(id, mark.Base{Seen: values[0].Seen()}, func(m machinemarks.Mark) (machinemarks.Mark, error) { return to(m), nil }); err != nil {
		t.Fatal(err)
	}
}

// movedFolder is a folder that moved with its file of marks in it, as the file
// was when it held the first mark alone. The others are kept outside it, for the
// path it had.
func movedFolder(t *testing.T, configDir string, files map[string]string, marks ...machinemarks.Mark) (root, earlier string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	earlier, root = filepath.Join(dir, "earlier"), filepath.Join(dir, "moved")
	writeFiles(t, earlier, files)
	keep(t, earlier, configDir, marks[0])
	written, err := filepath.Glob(filepath.Join(earlier, filepath.FromSlash(marksFolder), "*.jsonl"))
	if err != nil || len(written) != 1 {
		t.Fatalf("the folder holds %v of marks, %v; want one file", written, err)
	}
	committed, err := os.ReadFile(written[0])
	if err != nil {
		t.Fatal(err)
	}
	keep(t, earlier, configDir, marks[1:]...)
	if err = os.WriteFile(written[0], committed, 0o600); err != nil { // #nosec G703 -- a test's own path
		t.Fatal(err)
	}
	if err = os.Rename(earlier, root); err != nil {
		t.Fatal(err)
	}
	return root, earlier
}
