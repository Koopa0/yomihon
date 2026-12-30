package vault

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// A folder is only known to have no rules file when the places a rules file
// would govern it from are empty too. AncestorHolds asks above the root, where
// a command started inside a vault's folder is governed by that vault's rules,
// and HoldsBelow asks inside it, where a command started above a vault would
// read that vault's withheld folders as ordinary ones. Both look by name in the
// raw directory listing, at any letter case, and neither trusts what a scan
// chose to list: a scan leaves out symlinks, ignored folders and ones it could
// not open, which are exactly the shapes a rules file hides behind.

// AncestorHolds is the nearest directory above the folder this Reader was opened
// on that holds rel, with each part of it spelled at any letter case, or "" when
// none does.
//
// Both the path the Reader was given and the one it resolved are walked, since
// a symlinked working directory has a different set of parents under each. A
// parent that cannot be listed answers with an error, never with "no": silence
// about a place that could hold the rules is not a verdict.
func (r *Reader) AncestorHolds(rel string) (string, error) {
	if r == nil {
		return "", errors.New("no vault root")
	}
	parts := strings.Split(rel, "/")
	seen := map[string]bool{}
	for _, start := range []string{r.name, r.selectedPath} {
		for dir := filepath.Dir(start); !seen[dir]; dir = filepath.Dir(dir) {
			seen[dir] = true
			held, err := holdsFolded(os.DirFS(dir), ".", parts)
			if err != nil {
				return "", err
			}
			if held {
				return dir, nil
			}
			if filepath.Dir(dir) == dir {
				break
			}
		}
	}
	return "", nil
}

// HoldsBelow is the first directory a scan of the root enters, the root itself
// first of all, that holds rel with each part spelled at any letter case, or ""
// when none does. A directory the scan
// does not enter at all (dot-named, ignored, or kept out by the boundary) is not
// looked in: none of its notes is read, so none can reach an output. A directory
// that is entered and cannot be listed answers with an error.
//
// It also leaves the reader watching for rel, so this is the first look and not
// the only one: see WatchFor.
func (r *Reader) HoldsBelow(ctx context.Context, rel string) (string, error) {
	r.WatchFor(rel)
	_, scanErr := r.scan(ctx, scanAvailable)
	// What the walk had already found answers before what stopped it: past a
	// rules file, or a folder that may hold one, the names a fault carries may
	// be ones those rules withhold.
	if held, err := r.Watched(); held != "" || err != nil {
		return held, err
	}
	return "", scanErr
}

// WatchFor makes every walk of this Reader from now on note whether a folder it
// enters holds rel, in the one listing of that folder the walk reads anyway. A
// look made once and finished before the notes are read leaves a window in which
// a vault moved in is read as ordinary ground; a look made by the walk the notes
// are read from has none, because the folder it asked is the folder it read.
// Watched reports what the walks have found.
func (r *Reader) WatchFor(rel string) {
	r.watch.Store(&rulesWatch{parts: strings.Split(rel, "/")})
}

// Watched is the first folder any walk since WatchFor entered that holds the
// watched path, or an error when one could not be listed. Both answers stay once
// given. A Reader that was never asked to watch answers "".
func (r *Reader) Watched() (string, error) {
	if r == nil {
		return "", errors.New("no vault root")
	}
	watch := r.watch.Load()
	if watch == nil {
		return "", nil
	}
	found, err := watch.result()
	if found == "" {
		return "", err
	}
	return filepath.Join(r.name, filepath.FromSlash(found)), nil
}

// rulesWatch is what a Reader's walks have found of the one path they were asked
// to watch for.
type rulesWatch struct {
	parts []string
	mu    sync.Mutex
	// found is the folder that holds it, from the root.
	found string
	err   error
}

// lookIn asks one entered directory, by its raw listing, for the path.
func (w *rulesWatch) lookIn(fsys fs.FS, dir string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.found != "" || w.err != nil {
		return
	}
	held, err := holdsFolded(fsys, dir, w.parts)
	w.err = err
	if held {
		w.found = dir
	}
}

func (w *rulesWatch) result() (found string, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.found, w.err
}

// holdsFolded reports whether dir, in fsys, holds parts as a path with any part
// at any letter case. A name is matched however many entries fold to it, since a
// case-sensitive filesystem keeps System and system apart and a synced vault may
// carry either. Whatever stands where a part should be counts: a symlink at any
// level is a rules file somebody shared, and following it out of the folder is
// not this look's to do, and a file where a folder should be is refused as the
// loader refuses it at the root.
func holdsFolded(fsys fs.FS, dir string, parts []string) (bool, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if !strings.EqualFold(entry.Name(), parts[0]) {
			continue
		}
		if len(parts) == 1 || !entry.IsDir() {
			return true, nil
		}
		if held, holdErr := holdsFolded(fsys, joinSlash(dir, entry.Name()), parts[1:]); holdErr != nil || held {
			return held, holdErr
		}
	}
	return false, nil
}

func joinSlash(dir, name string) string {
	if dir == "." {
		return name
	}
	return dir + "/" + name
}
