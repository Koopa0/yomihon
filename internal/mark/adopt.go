package mark

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"

	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/ledger"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/vault"
)

// ErrNothingKept means nothing is kept for the path Adopt was given: no
// directory is named by it, or what is there holds no bookmark, no finished note
// and no line of a ledger.
var ErrNothingKept = errors.New("nothing is kept for that path")

// ErrOwnPath means the path Adopt was given is this vault's own.
var ErrOwnPath = errors.New("that path is this vault's own")

// ErrOtherVault means the progress.json kept under the path says it is another
// vault's. The directory is named from the path and not by it, so a directory
// copied or renamed by hand is the one way the two can disagree.
var ErrOtherVault = errors.New("what is kept for that path records another folder")

// ErrEarlierUnreadable is an ErrUnreadable about what is kept for the path Adopt
// was given, and not about this vault's own files.
var ErrEarlierUnreadable = fmt.Errorf("%w for the earlier path", ErrUnreadable)

// Adopt brings what is kept on this computer for the vault at old, the path it
// had before it moved, into this vault's own: the ledger, the bookmark and the
// finished notes. A vault's directory under the configuration directory is named
// from its path, so a vault that moved has its marks, which are in the vault,
// and none of the rest until it is brought across.
//
// admit is asked, for each note a thing names, whether this vault holds that
// note and lets it be read. What it refuses stays where it was: a mark on a note
// this vault has not got has nowhere to be drawn, and one on ground this vault
// withholds must not reach an output through a list that was never asked about
// it. A nil admit refuses everything.
//
// The ledger, with the machine id this computer wrote its marks there under, is
// gone on with only in the vault it was kept for (see machinemarks.Marks.Adopt);
// for any other folder it is read for its marks.
//
// The old directory is only read, never changed, so the same call can be made
// again and brings across only what is not here. This vault's own bookmark, and
// a note finished here, stay. old has to be absolute: progress.json records the
// path it was made for, and it is that record Adopt checks old against, so a path
// as the record spells it is the path to give. What would pass its bound refuses
// the whole call with ErrInvalid, and nothing is written.
func (vm *VaultMarks) Adopt(ctx context.Context, old string, admit func(relPath string) bool) error {
	s := vm.store
	from, err := s.earlier(old)
	if err != nil {
		return err
	}
	if admit == nil {
		admit = func(string) bool { return false }
	}
	marks, err := vm.Marks()
	if err != nil {
		return err
	}
	return s.exclusive(func() error {
		held, loadErr := s.loadProgress()
		if loadErr != nil {
			return loadErr
		}
		merged, changed := adoptProgress(held, from.progress, admit)
		if len(merged.finished) > maxFinished {
			return fmt.Errorf("%w: what is kept for that path does not fit beside what is kept here", ErrInvalid)
		}
		adoptErr := marks.Adopt(ctx, from.dir, from.events, admit)
		if errors.Is(adoptErr, machinemarks.ErrLimit) {
			return fmt.Errorf("%w: the marks kept for that path do not fit beside those kept here: %w", ErrInvalid, adoptErr)
		}
		if adoptErr != nil || !changed {
			return adoptErr
		}
		return s.saveProgress(merged)
	})
}

// earlierPath is what this computer keeps for the path a vault had before it
// moved: the directory it is in, the lines of the ledger there, and what
// progress.json holds.
type earlierPath struct {
	dir      confdir.Dir
	events   []ledger.Event
	progress progress
}

// earlier is what is kept for the vault at old, or the reason there is none to
// adopt: a path that is not absolute, this vault's own, one nothing is kept for,
// or one whose directory is another vault's. Reading it writes nothing.
func (s *Store) earlier(old string) (earlierPath, error) {
	if !filepath.IsAbs(old) {
		return earlierPath{}, fmt.Errorf("%w: the path to adopt from is not absolute", ErrInvalid)
	}
	old = filepath.Clean(old)
	if confdir.VaultID(old) == confdir.VaultID(s.vaultRoot) {
		return earlierPath{}, ErrOwnPath
	}
	dir, err := confdir.VaultDir(s.configDir, old)
	if err != nil {
		return earlierPath{}, err
	}
	held, err := (&Store{dir: dir}).loadProgress()
	if err != nil {
		return earlierPath{}, fmt.Errorf("%w: %w", ErrEarlierUnreadable, err)
	}
	// No vault is recorded where there is no file.
	if held.vault != "" && vault.NormalizeNFC(filepath.Clean(held.vault)) != vault.NormalizeNFC(old) {
		return earlierPath{}, ErrOtherVault
	}
	events, changed, err := ledger.Open(dir, slog.New(slog.DiscardHandler)).Events()
	if err != nil {
		return earlierPath{}, fmt.Errorf("%w: the ledger: %w", ErrEarlierUnreadable, err)
	}
	if held.bookmark == nil && len(held.finished) == 0 && len(events) == 0 && changed == 0 {
		return earlierPath{}, ErrNothingKept
	}
	return earlierPath{dir: dir, events: events, progress: held}, nil
}

// adoptProgress is held with the bookmark of theirs when held has none, and the
// finished notes held does not have, each only when admit allows the note it
// names.
func adoptProgress(held, theirs progress, admit func(string) bool) (merged progress, changed bool) {
	merged = progress{bookmark: held.bookmark, finished: slices.Clone(held.finished)}
	if merged.bookmark == nil && theirs.bookmark != nil && admit(theirs.bookmark.RelPath) {
		merged.bookmark, changed = theirs.bookmark, true
	}
	for i := range theirs.finished {
		f := &theirs.finished[i]
		if !admit(f.RelPath) || slices.ContainsFunc(merged.finished, func(other Finished) bool { return other.RelPath == f.RelPath }) {
			continue
		}
		merged.finished, changed = append(merged.finished, *f), true
	}
	return merged, changed
}
