package main

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/mark/marktest"
	"github.com/koopa0/yomihon/internal/vault"
)

func markID(n int) string { return fmt.Sprintf("%032x", n) }

func bookmarkBody(path string) string {
	return fmt.Sprintf(`{"path":%q,"anchor":"","offset":0,"identity":%q}`, path, strings.Repeat("a", 64))
}

// keep leaves each mark in the vault, as this computer's page would.
func keep(t *testing.T, root, configDir string, marks ...machinemarks.Mark) {
	t.Helper()
	marktest.Leave(t, root, confdir.At(configDir), marks...)
}

// openMarks is what the page holds of a vault's marks.
func openMarks(t *testing.T, root, configDir string) *mark.VaultMarks {
	t.Helper()
	reader, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	store, err := mark.Open(confdir.At(configDir), reader.Name())
	if err != nil {
		t.Fatal(err)
	}
	kept := mark.OpenVaultMarks(store, reader, slog.New(slog.DiscardHandler))
	t.Cleanup(func() {
		if closeErr := kept.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		if closeErr := reader.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	return kept
}

// forget deletes the mark with this id, the way the page's delete does.
func forget(t *testing.T, root, configDir, id string) {
	t.Helper()
	kept := openMarks(t, root, configDir)
	hand, err := kept.Marks()
	if err != nil {
		t.Fatal(err)
	}
	view, err := hand.View()
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := view.Entry(id, mark.AllMarks)
	if !ok {
		t.Fatalf("no mark %s to forget", id)
	}
	if _, err = hand.Delete(t.Context(), id, entry.Seen, nil); err != nil {
		t.Fatalf("forget mark %s: %v", id, err)
	}
}

// leftForAFolderThatMoved leaves marks for a folder that is no longer there,
// and answers the path it was read under.
func leftForAFolderThatMoved(t *testing.T, configDir string, marks ...machinemarks.Mark) string {
	t.Helper()
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(parent, "earlier")
	if err = os.Mkdir(root, 0o750); err != nil {
		t.Fatal(err)
	}
	keep(t, root, configDir, marks...)
	if err = os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	return root
}

// sayAgain writes a mark as a change of the value this computer now shows.
func sayAgain(t *testing.T, root, configDir string, m *machinemarks.Mark) {
	t.Helper()
	kept := openMarks(t, root, configDir)
	hand, err := kept.Marks()
	if err != nil {
		t.Fatal(err)
	}
	view, err := hand.View()
	if err != nil {
		t.Fatal(err)
	}
	var seen machinemarks.Seen
	if entry, ok := view.Entry(m.ID, mark.AllMarks); ok {
		seen = entry.Seen
	}
	if _, err = hand.Put(t.Context(), m, seen, nil); err != nil {
		t.Fatal(err)
	}
}
