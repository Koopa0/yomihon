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

// keptMarks is where a test leaves the marks of a vault: in the vault's own
// machine files, with the ledger under the configuration directory, the way the
// reading server leaves them.
type keptMarks struct {
	t      *testing.T
	root   string
	config string
}

// markID is the id of the n-th mark a test names by hand.
func markID(n int) string { return fmt.Sprintf("%032x", n) }

// bookmarkBody is what a page sends to set the bookmark at the top of a note.
func bookmarkBody(path string) string {
	return fmt.Sprintf(`{"path":%q,"anchor":"","offset":0,"identity":%q}`, path, strings.Repeat("a", 64))
}

// keep leaves each mark in the vault. A mark with no id is given one.
func (k keptMarks) keep(marks ...machinemarks.Mark) {
	k.t.Helper()
	marktest.Leave(k.t, k.root, confdir.At(k.config), marks...)
}

// forget deletes the mark with this id, the way the page's delete does.
func (k keptMarks) forget(id string) {
	k.t.Helper()
	reader, err := vault.Open(k.root)
	if err != nil {
		k.t.Fatal(err)
	}
	defer func() {
		if closeErr := reader.Close(); closeErr != nil {
			k.t.Error(closeErr)
		}
	}()
	store, err := mark.Open(confdir.At(k.config), reader.Name())
	if err != nil {
		k.t.Fatal(err)
	}
	kept := mark.OpenVaultMarks(store, reader, slog.New(slog.DiscardHandler))
	defer func() {
		if closeErr := kept.Close(); closeErr != nil {
			k.t.Error(closeErr)
		}
	}()
	hand, err := kept.Marks()
	if err != nil {
		k.t.Fatal(err)
	}
	view, err := hand.View()
	if err != nil {
		k.t.Fatal(err)
	}
	entry, ok := view.Entry(id, mark.AllMarks)
	if !ok {
		k.t.Fatalf("no mark %s to forget", id)
	}
	if _, err = hand.Delete(k.t.Context(), id, entry.Seen, nil); err != nil {
		k.t.Fatalf("forget mark %s: %v", id, err)
	}
}

// vaultNameOf is the name the marks of the vault at root go by: its path as the
// vault reader resolves it.
func vaultNameOf(t *testing.T, root string) string {
	t.Helper()
	reader, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	name := reader.Name()
	if err = reader.Close(); err != nil {
		t.Fatal(err)
	}
	return name
}

// keptDir is the directory under configDir that holds what is kept for the vault
// named vaultRoot, which need not exist.
func keptDir(t *testing.T, configDir, vaultRoot string) string {
	t.Helper()
	store, err := mark.Open(confdir.At(configDir), vaultRoot)
	if err != nil {
		t.Fatal(err)
	}
	return store.Dir()
}

// leftForAFolderThatMoved leaves marks in a folder and takes the folder away, so
// that what this computer keeps for its path is all there is of it. It answers
// that path.
func leftForAFolderThatMoved(t *testing.T, configDir string, marks ...machinemarks.Mark) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "earlier")
	if err := os.Mkdir(root, 0o750); err != nil {
		t.Fatal(err)
	}
	earlier := vaultNameOf(t, root)
	keptMarks{t: t, root: root, config: configDir}.keep(marks...)
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	return earlier
}

// heldQuestions is the questions the reader has open in the vault at root, read
// the way the marks command reads them.
func heldQuestions(t *testing.T, root, configDir string) []machinemarks.Mark {
	t.Helper()
	reader, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := reader.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	store, err := mark.Open(confdir.At(configDir), reader.Name())
	if err != nil {
		t.Fatal(err)
	}
	kept := mark.OpenVaultMarks(store, reader, slog.New(slog.DiscardHandler))
	defer func() {
		if closeErr := kept.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	held, err := kept.Questions()
	if err != nil {
		t.Fatal(err)
	}
	return held
}
