package vault

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The reasons are told apart, since a note that is gone, a link and a change
// under way are different news; and the path is the one that was asked for.
func TestLookupSaysWhyAPathIsNoNote(t *testing.T) {
	t.Parallel()
	root, reader := vaultOf(t, "Notes/sub/one.md", "Notes/"+cafeDecomposed, "plain")
	outside := t.TempDir()
	write(t, outside, "private.md", "private")
	link(t, filepath.Join(outside, "private.md"), filepath.Join(root, "Notes", "link.md"))
	link(t, outside, filepath.Join(root, "Linked"))
	kinds := []error{fs.ErrNotExist, ErrNotRegular, ErrNotDirectory, ErrSymbolicLink, ErrSourceChanged}
	for rel, want := range map[string]error{
		"Notes/missing.md":  fs.ErrNotExist,
		"Missing/one.md":    fs.ErrNotExist,
		"Notes/sub":         ErrNotRegular,
		"plain/one.md":      ErrNotDirectory,
		"Notes/link.md":     ErrSymbolicLink,
		"Linked/private.md": ErrSymbolicLink,
	} {
		_, err := reader.Lookup(rel)
		for _, kind := range kinds {
			if errors.Is(err, kind) != errors.Is(want, kind) {
				t.Errorf("Lookup(%q) = %v, want it to be %v alone", rel, err, want)
			}
		}
		if pathErr, ok := errors.AsType[*fs.PathError](err); !ok || !strings.HasPrefix(rel, pathErr.Path) || errors.Is(want, fs.ErrNotExist) && pathErr.Path != rel {
			t.Errorf("Lookup(%q) = %v, which does not name the path", rel, err)
		}
	}
	for _, rel := range []string{"", ".", "../vault/plain", "/plain", "Notes/" + cafeDecomposed} {
		if _, err := reader.Lookup(rel); err == nil {
			t.Errorf("Lookup(%q) = nil, want it refused", rel)
		}
	}
}

func TestReadPrefix(t *testing.T) {
	t.Parallel()
	root, reader := vaultOf(t)
	write(t, root, "a.md", "abcdef")
	entry := lookup(t, reader, "a.md")
	for limit, want := range map[int64]string{0: "", 3: "abc", 20: "abcdef"} {
		if got, err := reader.ReadPrefix(t.Context(), entry, limit); err != nil || string(got) != want {
			t.Errorf("ReadPrefix(%d) = %q, %v, want %q", limit, got, err, want)
		}
	}
	if _, err := reader.ReadPrefix(t.Context(), entry, -1); !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("ReadPrefix(-1) = %v, want ErrInvalid", err)
	}
}

// changes are the ways a path that was observed comes to name something else.
// What was withheld or left out must not be read under the name of a note that
// was not, so no byte of what is there now is given.
var changes = map[string]func(t *testing.T, root, note string){
	"another file": func(t *testing.T, _, note string) {
		t.Helper()
		rename(t, note, note+".old")
		if err := os.WriteFile(note, []byte("private"), 0o600); err != nil {
			t.Fatal(err)
		}
	},
	"other words": func(t *testing.T, _, note string) {
		t.Helper()
		if err := os.WriteFile(note, []byte("private words"), 0o600); err != nil {
			t.Fatal(err)
		}
	},
	"a link out of the vault": func(t *testing.T, root, note string) {
		t.Helper()
		write(t, filepath.Dir(root), "private.md", "private")
		rename(t, note, note+".old")
		link(t, filepath.Join(filepath.Dir(root), "private.md"), note)
	},
	"another folder": func(t *testing.T, root, note string) {
		t.Helper()
		rename(t, filepath.Dir(note), filepath.Join(root, "old"))
		write(t, root, "Notes/one.md", "private")
	},
	"a folder linked to another place": func(t *testing.T, root, note string) {
		t.Helper()
		write(t, filepath.Dir(root), "elsewhere/one.md", "private")
		rename(t, filepath.Dir(note), filepath.Join(root, "old"))
		link(t, filepath.Join(filepath.Dir(root), "elsewhere"), filepath.Dir(note))
	},
	"a folder with the same file in it": func(t *testing.T, root, note string) {
		t.Helper()
		if err := errors.Join(os.Mkdir(filepath.Join(root, "decoy"), 0o750), os.Link(note, filepath.Join(root, "decoy", "one.md"))); err != nil {
			t.Fatal(err)
		}
		rename(t, filepath.Dir(note), filepath.Join(root, "old"))
		rename(t, filepath.Join(root, "decoy"), filepath.Dir(note))
	},
}

func TestAnEntryThatChangedSinceItWasObservedIsNotRead(t *testing.T) {
	t.Parallel()
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root, reader := vaultOf(t, "Notes/one.md")
			entry := available(t, reader).Files()[0]
			change(t, root, filepath.Join(root, "Notes", "one.md"))
			whole, readErr := reader.ReadFile(t.Context(), entry)
			prefix, prefixErr := reader.ReadPrefix(t.Context(), entry, 3)
			if len(whole)+len(prefix) != 0 || !errors.Is(readErr, ErrSourceChanged) || !errors.Is(prefixErr, ErrSourceChanged) {
				t.Errorf("ReadFile = %q, %v, ReadPrefix = %q, %v, want nothing and ErrSourceChanged", whole, readErr, prefix, prefixErr)
			}
			if file, err := reader.OpenFile(t.Context(), entry); file != nil || !errors.Is(err, ErrSourceChanged) {
				t.Errorf("OpenFile = %v, %v, want nothing and ErrSourceChanged", file, err)
			}
		})
	}
}

// TestAnEntryThatChangesWhileItIsReadIsNotRead makes the same changes between
// the steps of a read. A folder replaced once the file in it is open leaves
// the file that was asked for, and is no change of it.
func TestAnEntryThatChangesWhileItIsReadIsNotRead(t *testing.T) {
	t.Parallel()
	for stage, called := range map[readStage]string{
		readAfterParentCheck: "once the folder was looked at", readAfterLeafCheck: "once the file was looked at",
		readAfterLeafOpen: "once it was opened", readAfterLeafRead: "once it was read",
	} {
		for name, change := range changes {
			if stage != readAfterParentCheck && strings.Contains(name, "folder") {
				continue
			}
			t.Run(name+" "+called, func(t *testing.T) {
				t.Parallel()
				root, reader := vaultOf(t, "Notes/one.md")
				ran := false
				got, err := reader.readFile(t.Context(), lookup(t, reader, "Notes/one.md"), func(at readStage, _ string) error {
					if at == stage {
						ran = true
						change(t, root, filepath.Join(root, "Notes", "one.md"))
					} else if ran && at == readAfterLeafOpen {
						t.Error("a file was opened in the place of the one that was looked at")
					}
					return nil
				})
				if !ran || err == nil || len(got) != 0 {
					t.Errorf("readFile = %q, %v, want nothing and an error (the change ran: %t)", got, err, ran)
				}
			})
		}
	}
}

func TestAnOpenFileStaysTheOneThatWasOpened(t *testing.T) {
	t.Parallel()
	root, reader := vaultOf(t, "Notes/one.md")
	file, err := reader.OpenFile(t.Context(), lookup(t, reader, "Notes/one.md"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }() //nolint:errcheck // the test is over
	changes["another file"](t, root, filepath.Join(root, "Notes", "one.md"))
	if got, err := io.ReadAll(file); err != nil || string(got) != "Notes/one.md" {
		t.Errorf("the open file reads %q, %v, want the note that was opened", got, err)
	}
}

// An editor saves by putting a new file in the place of the old one, and
// Refresh is how a reader comes to it.
func TestRefreshObservesWhatThePathNamesNow(t *testing.T) {
	t.Parallel()
	root, reader := vaultOf(t, "Notes/one.md")
	entry := lookup(t, reader, "Notes/one.md")
	changes["other words"](t, root, filepath.Join(root, "Notes", "one.md"))
	fresh, err := reader.Refresh(entry)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := reader.ReadFile(t.Context(), fresh); err != nil || string(got) != "private words" {
		t.Errorf("the refreshed entry reads %q, %v", got, err)
	}
}

func TestAReaderTakesNoEntryButItsOwnAndNoneOnceClosed(t *testing.T) {
	t.Parallel()
	root, reader := vaultOf(t, "one.md")
	entry := lookup(t, open(t, root), "one.md")
	if got, err := reader.ReadFile(t.Context(), entry); err == nil || len(got) != 0 {
		t.Errorf("ReadFile of another reader's entry = %q, %v", got, err)
	}
	if _, err := reader.Refresh(entry); err == nil {
		t.Error("Refresh of another reader's entry = nil")
	}
	if file, err := reader.OpenFile(t.Context(), entry); err == nil || file != nil {
		t.Errorf("OpenFile of another reader's entry = %v, %v", file, err)
	}

	own := lookup(t, reader, "one.md")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := reader.ReadFile(ctx, own); !errors.Is(err, context.Canceled) || len(got) != 0 {
		t.Errorf("ReadFile of a request that is over = %q, %v", got, err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := reader.ReadFile(t.Context(), own); !errors.Is(err, fs.ErrClosed) || len(got) != 0 {
		t.Errorf("ReadFile of a closed reader = %q, %v", got, err)
	}
}

// The folder that was opened is the vault until the end, whatever its path
// comes to name; ObserveRoot is what notices.
func TestAReaderKeepsToTheFolderItOpened(t *testing.T) {
	t.Parallel()
	parent := t.TempDir()
	first, second, selected := filepath.Join(parent, "first"), filepath.Join(parent, "second"), filepath.Join(parent, "selected")
	write(t, first, "one.md", "first")
	write(t, second, "one.md", "second")
	link(t, first, selected)
	reader := open(t, selected)
	observe := func(when string, same bool, wantErr error) {
		t.Helper()
		got, err := reader.ObserveRoot()
		if want := (RootIdentity{SelectedPath: selected, OpenedName: reader.Name(), Same: same}); got != want || !errors.Is(err, wantErr) {
			t.Errorf("%s ObserveRoot = %+v, %v, want %+v, %v", when, got, err, want, wantErr)
		}
	}
	observe("at first", true, nil)
	if err := os.Remove(selected); err != nil {
		t.Fatal(err)
	}
	observe("with the path gone", false, fs.ErrNotExist)
	link(t, second, selected)
	observe("with another folder there", false, nil)
	if got, err := reader.ReadFile(t.Context(), lookup(t, reader, "one.md")); err != nil || string(got) != "first" {
		t.Errorf("the note reads %q, %v, want the one of the folder that was opened", got, err)
	}
	for folder, want := range map[string]bool{first: true, second: false} {
		other, err := os.OpenRoot(folder)
		if err != nil {
			t.Fatal(err)
		}
		if same, err := reader.SameRoot(other); err != nil || same != want {
			t.Errorf("SameRoot(%s) = %t, %v, want %t", folder, same, err, want)
		}
		if err := other.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	observe("once closed", false, fs.ErrClosed)
}

func TestAnObsidianVaultHasTheFolderAtItsTop(t *testing.T) {
	t.Parallel()
	for file, want := range map[string]bool{".obsidian/app.json": true, ".obsidian": false, "Notes/.obsidian/app.json": false} {
		if _, reader := vaultOf(t, file); reader.HasObsidianFolder() != want {
			t.Errorf("with %s HasObsidianFolder = %t, want %t", file, !want, want)
		}
	}
}

func TestSpelledTellsTwoNamesThatPrintAlikeApart(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"plain.md":     `"plain.md"`,
		cafeComposed:   `"` + cafeComposed + `" ("Caf\u00e9.md")`,
		cafeDecomposed: `"` + cafeDecomposed + `" ("Cafe\u0301.md")`,
	} {
		if got := Spelled(name); got != want {
			t.Errorf("Spelled(%q) = %s, want %s", name, got, want)
		}
	}
}
