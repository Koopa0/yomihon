package vault

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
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
// when none does. A directory the scan does not enter at all (dot-named,
// ignored, or kept out by the boundary) is not looked in: none of its notes is
// read, so none can reach an output. A directory that is entered and cannot be
// listed answers with an error, and the look ends there: past a folder that may
// hold a rules file, the names a fault carries may be ones those rules withhold.
func (r *Reader) HoldsBelow(ctx context.Context, rel string) (string, error) {
	parts := strings.Split(rel, "/")
	found := ""
	_, err := r.scan(ctx, false, func(dir string) error {
		held, err := holdsFolded(r.root.FS(), dir, parts)
		if held {
			found = filepath.Join(r.name, filepath.FromSlash(dir))
			return fs.SkipAll
		}
		return err
	})
	return found, err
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
		if held, holdErr := holdsFolded(fsys, path.Join(dir, entry.Name()), parts[1:]); holdErr != nil || held {
			return held, holdErr
		}
	}
	return false, nil
}
