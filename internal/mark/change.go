package mark

import (
	"errors"

	"github.com/koopa0/yomihon/internal/mark/machinemarks"
)

// The refusals of a change to a mark. Nothing is written.
var (
	// ErrNoMark means no computer has a mark of that id.
	ErrNoMark = errors.New("there is no mark of that id")
	// ErrNoBase means a change does not say which value it was made on.
	ErrNoBase = errors.New("the change does not say which value of the mark it was made on")
	// ErrGone means the mark was deleted.
	ErrGone = errors.New("the mark is deleted")
	// ErrSuperseded means a later send of the same edit is kept already.
	ErrSuperseded = errors.New("a later send of the same edit is kept")
	// ErrFull means this computer's file holds no more.
	ErrFull = errors.New("the marks of this computer have reached the most a file may hold")
)

// StaleError means the mark was changed after the page read it.
type StaleError struct {
	// Seen names the value the mark has now.
	Seen string
}

func (*StaleError) Error() string { return "the mark was changed after it was read" }

// Base is what a change says it was made on.
type Base struct {
	// Seen names the value the page showed, as Line.Seen gave it.
	Seen string
	// Edit is the sitting the change is a send of, nil where there is none.
	Edit *machinemarks.Edit
}

// check is nil where shown, the value that counts, is the one the page showed, or
// is an earlier send of the very edit this is a later one of.
func (b *Base) check(shown *machinemarks.Line) error {
	switch {
	case b.Seen == "":
		return ErrNoBase
	case b.Seen == shown.Seen():
		return nil
	case shown.Edit.Before(b.Edit):
		return nil
	case b.Edit != nil && shown.Edit != nil && b.Edit.ID == shown.Edit.ID:
		return ErrSuperseded
	case shown.Deleted:
		return ErrGone
	}
	return &StaleError{Seen: shown.Seen()}
}

// Change gives the mark id a new value: what next makes of the one that counts,
// which has to be the one the page showed. It answers the line that counts then.
// A next that changes nothing writes nothing.
func (vm *VaultMarks) Change(id string, base Base, next func(was machinemarks.Mark) (machinemarks.Mark, error)) (line machinemarks.Line, err error) {
	err = vm.exclusive(func(v *View) error {
		values := v.Values(id)
		if len(values) == 0 {
			return ErrNoMark
		}
		line = values[0]
		if checkErr := base.check(&line); checkErr != nil {
			return checkErr
		}
		m, nextErr := next(line.Mark)
		if nextErr != nil || m == line.Mark && base.Edit == nil {
			return nextErr
		}
		var putErr error
		line, putErr = vm.put(v, &m, base.Edit)
		return putErr
	})
	return line, err
}

// Add keeps a new mark and answers its line. edit is the sitting the mark is made
// in, nil where there is none. A mark of the same id, which is the same request
// sent again, or one that is the same act of the reader's, is the answer instead
// where there is one, and added is false. A page that closes while it is making a
// thought sends it again with the last words: those of a later send of one edit
// are put on the mark that is there.
func (vm *VaultMarks) Add(m *machinemarks.Mark, edit *machinemarks.Edit) (line machinemarks.Line, added bool, err error) {
	err = vm.exclusive(func(v *View) (err error) {
		if kept := v.Values(m.ID); len(kept) > 0 {
			line = kept[0]
			if !line.Deleted && line.Edit.Before(edit) {
				again := line.Mark
				again.Body = m.Body
				line, err = vm.put(v, &again, edit)
			}
			return err
		}
		for _, values := range v.All() {
			if was := &values[0]; !was.Deleted && machinemarks.SameAct(&was.Mark, m) {
				line = *was
				return nil
			}
		}
		added = true
		line, err = vm.put(v, m, edit)
		return err
	})
	return line, added && err == nil, err
}
