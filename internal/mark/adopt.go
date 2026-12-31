package mark

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/koopa0/yomihon/internal/mark/confdir"
)

// The refusals of Adopt. Nothing is written.
var (
	// ErrNothingKept means nothing is kept for the path.
	ErrNothingKept = errors.New("nothing is kept for that path")
	// ErrOwnPath means the path is this vault's own.
	ErrOwnPath = errors.New("that path is this vault's own")
	// ErrOtherVault means marks are kept for the path and the file this computer
	// wrote them in is not in this vault, so the two are not known to be one
	// folder.
	ErrOtherVault = errors.New("this vault does not hold the file of marks written at that path")
	// ErrStillThere means no mark is kept for the path, to know the folder by, and
	// another folder is there still.
	ErrStillThere = errors.New("another folder is at that path")
	// ErrEarlierUnreadable is an ErrUnreadable about what is kept for the path.
	ErrEarlierUnreadable = fmt.Errorf("%w for the earlier path", ErrUnreadable)
)

// Adopt brings what is kept on this computer for the vault at old, the absolute
// path it had before it moved, into this vault's own: the ledger and the values
// set aside, the bookmark where there is none here, and the finished notes. The
// directory of a vault is named from its path, so a vault that moved has its
// marks, which are in it, and none of the rest.
//
// The marks are taken as a file of this computer's is: the newest of each mark
// is kept, so a mark made here since the move stays. A vault that moved carries
// the file its marks were written in, and marks are taken only where that file
// is here: those of another folder, whose rules are not known here, would
// otherwise be written into this one and read out of it. Where nothing was ever
// marked there is no such file, and the bookmark and the finished notes are taken
// on the caller's word unless another folder is still at old.
//
// What is kept for old is only read, so the call can be made again.
func (vm *VaultMarks) Adopt(old string) error {
	from, err := vm.earlier(old)
	if err != nil {
		return err
	}
	return vm.store.adopt(from.progress, func() error {
		if !from.marked() {
			return nil
		}
		return vm.exclusive(func(v *View) error {
			for id := range from.marks.own {
				line := from.marks.own[id]
				line.Machine = v.Machine
				v.keep(&line)
			}
			v.losing = slices.Concat(v.losing, from.marks.losing, from.aside)
			return vm.landed(vm.write(v))
		})
	})
}

// earlier is what is kept for the path a vault had before it moved.
type earlier struct {
	marks    *View
	aside    [][]byte
	progress progress
}

func (e *earlier) marked() bool { return len(e.marks.ledger) > 0 || len(e.aside) > 0 }

// earlier reads what is kept for the vault at old, or says why it is not this
// vault's to take.
func (vm *VaultMarks) earlier(old string) (*earlier, error) {
	if !filepath.IsAbs(old) {
		return nil, fmt.Errorf("%w: the path to adopt from is not absolute", ErrInvalid)
	}
	old = filepath.Clean(old)
	if confdir.VaultID(old) == confdir.VaultID(vm.store.vaultRoot) {
		return nil, ErrOwnPath
	}
	dir, err := confdir.VaultDir(vm.store.configDir, old)
	if err != nil {
		return nil, err
	}
	there := &VaultMarks{store: &Store{dir: dir}, folder: vm.folder, log: vm.log}
	// View answers for this vault's own files too, so what is the earlier path's
	// alone is asked first.
	if _, err = there.store.machine(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrEarlierUnreadable, err)
	}
	marks, err := there.View()
	if err != nil {
		return nil, err
	}
	held, progressErr := there.store.loadProgress()
	aside, asideErr := there.aside()
	if err = errors.Join(marks.ledgerErr, progressErr, asideErr); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrEarlierUnreadable, err)
	}
	from := &earlier{marks: marks, aside: aside, progress: held}
	switch {
	case from.marked() && !marks.inVault:
		return nil, ErrOtherVault
	case !from.marked() && held.bookmark == nil && len(held.finished) == 0:
		return nil, ErrNothingKept
	case !from.marked() && vm.elsewhere(old):
		return nil, ErrStillThere
	}
	return from, nil
}

// elsewhere says a folder stands at path that is not this vault's, by whatever
// link the path leads to it.
func (vm *VaultMarks) elsewhere(path string) bool {
	there, err := os.Stat(path)
	if err != nil {
		return false
	}
	here, err := os.Stat(vm.store.vaultRoot)
	return err != nil || !os.SameFile(here, there)
}

// adopt adds the bookmark of theirs where there is none, and the finished notes
// that are not there. marks brings the marks across, once nothing is left that
// could refuse the rest and before any of it is written.
func (s *Store) adopt(theirs progress, marks func() error) error {
	if theirs.bookmark == nil && len(theirs.finished) == 0 {
		return marks()
	}
	return s.exclusive(func() error {
		held, err := s.loadProgress()
		if err != nil {
			return err
		}
		if held.bookmark == nil {
			held.bookmark = theirs.bookmark
		}
		for _, f := range theirs.finished {
			if !slices.ContainsFunc(held.finished, func(other Finished) bool { return other.RelPath == f.RelPath }) {
				held.finished = append(held.finished, f)
			}
		}
		if len(held.finished) > maxFinished {
			return fmt.Errorf("%w: more finished notes than are kept for one vault", ErrInvalid)
		}
		if err := marks(); err != nil {
			return err
		}
		return s.saveProgress(held)
	})
}
