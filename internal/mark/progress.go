package mark

import (
	"fmt"
	"slices"
	"time"

	"github.com/koopa0/yomihon/internal/mark/machinemarks"
)

// stamp is the time the reader's own acts are kept at: UTC and to the
// millisecond a page's clock can say, so that a time sent round a page and back
// is the time that was kept.
func stamp() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }

// maxFinished bounds what progress.json holds: a reader finishes a few thousand
// notes in a long reading.
const maxFinished = 10000

// Bookmark is the place a reader deliberately left off at. It is a position and
// nothing more: no judgement about the note, no history, and no second one in
// the vault.
type Bookmark struct {
	// RelPath is the note, as a vault-relative slash path in NFC.
	RelPath string `json:"path"`
	// Anchor is the id of the nearest anchor above where the reader stopped —
	// any rendered id the authored body carries: a heading or block address
	// on most notes, and a footnote reference or a container elsewhere. The
	// nearest one is the most precise thing the page can name at that point,
	// whatever kind of element carries it. It is empty where the position had
	// none above it, which a short note ordinarily has; Offset is then
	// measured from the top of the document, and the mark keeps the weaker
	// promise a pixel can keep.
	Anchor string `json:"anchor,omitempty"`
	// Offset is how far below Anchor the reader was when they set the mark.
	// Landing scrolls to Anchor and adds it.
	Offset int `json:"offset"`
	// Identity is the content identity of the bytes the reader was looking at,
	// as lowercase hex: the SHA-256 of every byte of the file. A bookmark whose
	// identity no longer matches still points at the note — it is the reader's
	// best pointer — and the row that offers it says the note has changed.
	Identity string `json:"identity"`
	// At is when the bookmark was set.
	At time.Time `json:"at"`
}

// Finished is a note the reader has read to the end, by their own word. It is
// the reader's and says nothing about the note, whose status is the author's.
type Finished struct {
	// RelPath is the note, as a vault-relative slash path in NFC.
	RelPath string `json:"path"`
	// At is when the reader finished it.
	At time.Time `json:"at"`
}

func validateFinished(f *Finished) error {
	if err := validatePath(f.RelPath); err != nil {
		return err
	}
	if f.At.IsZero() {
		return fmt.Errorf("%w: finished at no time", ErrInvalid)
	}
	return nil
}

// validateBookmark reports whether b is a bookmark progress.json may hold,
// naming the part it refuses.
func validateBookmark(b *Bookmark) error {
	if err := validatePath(b.RelPath); err != nil {
		return err
	}
	if err := machinemarks.CheckAnchor(b.Anchor); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	switch {
	case b.Offset < 0 || b.Offset > maxOffset:
		return fmt.Errorf("%w: the offset is outside one document", ErrInvalid)
	case !machinemarks.ValidIdentity(b.Identity):
		return fmt.Errorf("%w: the identity is not a content identity", ErrInvalid)
	case b.At.IsZero():
		return fmt.Errorf("%w: kept at no time", ErrInvalid)
	}
	return nil
}

// Bookmark reports the bookmark kept, and whether there is one. A file that
// cannot be read is an error and not an absent bookmark: the reader is told, and
// the file is left for them to recover.
func (s *Store) Bookmark() (Bookmark, bool, error) {
	held, err := s.loadProgress()
	if err != nil || held.bookmark == nil {
		return Bookmark{}, false, err
	}
	return *held.bookmark, true, nil
}

// Expectation is what a caller who puts a bookmark back says it expects to
// replace: the bookmark set at At, or none where At is nil. A move that finds
// another is refused as ErrChanged and changes nothing, so an undo cannot
// overwrite what another page did in between.
type Expectation struct {
	At *time.Time
}

// check is nil where held, nil for none, is the bookmark e expects, and where e
// is nil, which expects nothing in particular.
func (e *Expectation) check(held *Bookmark) error {
	if e == nil || (e.At == nil && held == nil) || (e.At != nil && held != nil && held.At.Equal(*e.At)) {
		return nil
	}
	return fmt.Errorf("%w: the bookmark kept is not the one expected", ErrChanged)
}

// MoveBookmark replaces the bookmark kept with b and answers the one it
// replaced, so a page can say where the bookmark was and put it back. had is
// false where there was none. expect is nil for a move that expects nothing in
// particular. A refused bookmark, or one that did not find what was expected,
// changes nothing.
func (s *Store) MoveBookmark(b *Bookmark, expect *Expectation) (previous Bookmark, had bool, err error) {
	if invalid := validateBookmark(b); invalid != nil {
		return Bookmark{}, false, invalid
	}
	// A move that expects what is not kept changes nothing, so it is refused from
	// an unlocked read, as asking a store that holds nothing takes no lock: its
	// directory would be left behind. The locked read decides whenever it is taken.
	if held, loadErr := s.loadProgress(); loadErr == nil {
		if checkErr := expect.check(held.bookmark); checkErr != nil {
			return Bookmark{}, false, checkErr
		}
	}
	err = s.exclusive(func() error {
		held, loadErr := s.loadProgress()
		if loadErr != nil {
			return loadErr
		}
		if checkErr := expect.check(held.bookmark); checkErr != nil {
			return checkErr
		}
		if held.bookmark != nil {
			previous, had = *held.bookmark, true
		}
		held.bookmark = b
		return s.saveProgress(held)
	})
	if err != nil {
		return Bookmark{}, false, err
	}
	return previous, had, nil
}

// ClearBookmark removes the bookmark kept and answers it, so it can be set back;
// had is false where there was none. Nothing is written where there was none, so
// asking a store that has never kept anything leaves no directory behind.
func (s *Store) ClearBookmark() (removed Bookmark, had bool, err error) {
	// Asking a store that holds nothing takes no lock: its directory would be
	// left behind. The locked read below decides whenever there is something.
	if held, loadErr := s.loadProgress(); loadErr == nil && held.bookmark == nil {
		return Bookmark{}, false, nil
	}
	err = s.exclusive(func() error {
		held, loadErr := s.loadProgress()
		if loadErr != nil || held.bookmark == nil {
			return loadErr
		}
		removed, had = *held.bookmark, true
		held.bookmark = nil
		return s.saveProgress(held)
	})
	if err != nil {
		return Bookmark{}, false, err
	}
	return removed, had, nil
}

// SetFinished says whether the reader has read note to the end, with the time
// they said so. Saying what is already so changes nothing and writes nothing,
// so the first time stays the time.
func (s *Store) SetFinished(note string, finished bool) error {
	if err := validatePath(note); err != nil {
		return err
	}
	if held, err := s.loadProgress(); err == nil && !finished && !slices.ContainsFunc(held.finished, func(f Finished) bool { return f.RelPath == note }) {
		return nil
	}
	return s.exclusive(func() error {
		held, err := s.loadProgress()
		if err != nil {
			return err
		}
		at := slices.IndexFunc(held.finished, func(f Finished) bool { return f.RelPath == note })
		switch {
		case finished && at >= 0, !finished && at < 0:
			return nil
		case finished:
			if len(held.finished) >= maxFinished {
				return fmt.Errorf("%w: %d notes are already finished", ErrInvalid, len(held.finished))
			}
			held.finished = append(held.finished, Finished{RelPath: note, At: stamp()})
		default:
			held.finished = slices.Delete(held.finished, at, at+1)
		}
		return s.saveProgress(held)
	})
}

// FinishedNotes lists every note the reader has finished, the first they
// finished first.
func (s *Store) FinishedNotes() ([]Finished, error) {
	held, err := s.loadProgress()
	if err != nil {
		return nil, err
	}
	return slices.Clone(held.finished), nil
}
