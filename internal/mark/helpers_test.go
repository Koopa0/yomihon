package mark_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

// aNote is the note the marks of these tests are on, and anIdentity the content
// identity a page stamps it with.
const (
	aNote      = "Notes/source.md"
	anIdentity = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

var day = time.Date(2026, 9, 22, 10, 0, 0, 0, time.UTC)

func markID(n int) string { return fmt.Sprintf("%032x", n) }

// thought is a mark that says body.
func thought(n int, body string) machinemarks.Mark {
	return machinemarks.Mark{ID: markID(n), Kind: machinemarks.Thought, Path: aNote, Body: body, At: day.Add(time.Duration(n) * time.Minute)}
}

// computer is one computer's copy of a vault and its configuration directory.
type computer struct {
	t            *testing.T
	root, config string
	log          *logged
	readers      []*vault.Reader
}

func newComputer(t *testing.T) *computer {
	t.Helper()
	return &computer{t: t, root: t.TempDir(), config: t.TempDir(), log: &logged{}}
}

// logged is what the log was told.
type logged struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *logged) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(p)
}

func (l *logged) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

// open is the marks as a yomihon just started has them.
func (c *computer) open() (*mark.Store, *mark.VaultMarks) {
	c.t.Helper()
	reader, err := vault.Open(c.root)
	if err != nil {
		c.t.Fatal(err)
	}
	c.readers = append(c.readers, reader)
	c.t.Cleanup(c.leave)
	store, err := mark.Open(confdir.At(c.config), reader.Name())
	if err != nil {
		c.t.Fatal(err)
	}
	return store, mark.OpenVaultMarks(store, reader, marksLog(c))
}

// leave closes the folder, which Windows does not move or remove while it is
// open.
func (c *computer) leave() {
	c.t.Helper()
	for _, reader := range c.readers {
		if err := reader.Close(); err != nil {
			c.t.Error(err)
		}
	}
	c.readers = nil
}

func marksLog(c *computer) *slog.Logger { return slog.New(slog.NewTextHandler(c.log, nil)) }

func (c *computer) marks() *mark.VaultMarks {
	c.t.Helper()
	_, marks := c.open()
	return marks
}

// dir is the vault's directory under the configuration directory.
func (c *computer) dir() string {
	c.t.Helper()
	store, _ := c.open()
	return store.Dir()
}

func (c *computer) add(m machinemarks.Mark) machinemarks.Line { //nolint:gocritic // hugeParam: a test helper
	c.t.Helper()
	line, added, err := c.marks().Add(&m, nil)
	if err != nil || !added {
		c.t.Fatalf("Add: added %t, %v", added, err)
	}
	return line
}

// values are the lines of a mark, the one that counts first.
func (c *computer) values(n int) []machinemarks.Line {
	c.t.Helper()
	view, err := c.marks().View()
	if err != nil {
		c.t.Fatal(err)
	}
	return view.Values(markID(n))
}

// change makes a change on what the reader is shown now.
func (c *computer) change(n int, next func(*machinemarks.Mark)) machinemarks.Line {
	c.t.Helper()
	line, err := c.marks().Change(markID(n), mark.Base{Seen: c.values(n)[0].Seen()}, func(m machinemarks.Mark) (machinemarks.Mark, error) {
		next(&m)
		return m, nil
	})
	if err != nil {
		c.t.Fatal(err)
	}
	return line
}

// says gives mark 1 other words.
func (c *computer) says(body string) {
	c.t.Helper()
	c.change(1, func(m *machinemarks.Mark) { m.Body = body })
}

// shown is what the reader is shown: the words of each mark that is not deleted.
func (c *computer) shown() []string {
	c.t.Helper()
	all, err := c.marks().All()
	if err != nil {
		c.t.Fatal(err)
	}
	words := []string{}
	for i := range all {
		words = append(words, all[i].Body)
	}
	return words
}

func (c *computer) wantShown(want ...string) {
	c.t.Helper()
	if got := c.shown(); !slices.Equal(got, want) {
		c.t.Errorf("the reader is shown %q, want %q", got, want)
	}
}

// wantAside asks for the bodies of the values that were set aside.
func (c *computer) wantAside(want ...string) {
	c.t.Helper()
	aside, err := c.marks().SetAside()
	if err != nil {
		c.t.Fatal(err)
	}
	var got []string
	for i := range aside {
		got = append(got, aside[i].Body)
	}
	if !slices.Equal(got, want) {
		c.t.Errorf("set aside are %q, want %q", got, want)
	}
}

func (c *computer) marksFolder() string {
	return filepath.Join(c.root, "reader-notes", ".yomihon", "marks")
}

// file is this computer's file in the vault, once it has kept a mark.
func (c *computer) file() string {
	c.t.Helper()
	id := strings.TrimSpace(contents(c.t, filepath.Join(c.dir(), "machine-id")))
	return filepath.Join(c.marksFolder(), id+".jsonl")
}

// pull brings the file of from into this computer's vault, as git does.
func (c *computer) pull(from *computer) {
	c.t.Helper()
	writeFile(c.t, filepath.Join(c.marksFolder(), filepath.Base(from.file())), contents(c.t, from.file()))
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// contents is what a file holds, and nothing where there is none.
func contents(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path) // #nosec G304 -- a file under a directory this test made
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return string(data)
}

// tree is every file under dir with what it holds, and every folder.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		rel, _ := filepath.Rel(dir, path) //nolint:errcheck // path is under dir
		if d.IsDir() {
			out[filepath.ToSlash(rel)+"/"] = ""
			return nil
		}
		out[filepath.ToSlash(rel)] = contents(t, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// notes are the notes a route can place a mark in: each path with the words its
// page holds. Every note has one place, "section-one", and the note as a whole.
type notes map[string]string

func (n notes) HasPlace(rel, anchor string) bool {
	_, ok := n[rel]
	return ok && (anchor == "" || anchor == "section-one")
}

func (n notes) Reading(rel string, _ wording.Lang) (mark.Page, bool) {
	text, ok := n[rel]
	return mark.Page{Text: text, Identity: anIdentity}, ok
}
