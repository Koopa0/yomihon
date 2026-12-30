package machinemarks

import (
	"context"
	"maps"
	"slices"

	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/ledger"
)

// Adopt goes on with the ledger kept in from, the directory of the path this
// vault had before it moved, whose lines are events.
//
// Where this vault is the one that ledger was kept for and has none of its own
// yet, the ledger is carried here whole, and this machine goes on under the id
// it had. Otherwise what comes is the marks the ledger holds, as this machine
// last left them, each as a new line of its own: those admit lets the note they
// are on be read here, that no machine file holds in any form, a deletion among
// them, and that are not the same act as a mark that is there. They come all
// together or, when the marks that are not deleted would pass the limit, not at
// all, which is ErrLimit. Nothing that may come is nothing written.
func (m *Marks) Adopt(ctx context.Context, from confdir.Dir, events []ledger.Event, admit func(relPath string) bool) error {
	return m.exclusive(ctx, func(record recorder) error {
		v, err := m.load()
		if err != nil {
			return err
		}
		st := stateOf(events)
		theirs := merge(ledgerLines(events, &st))
		carried := false
		if v.ids[st.id] && !putsBackRefused(v, theirs, admit) {
			if v, carried, err = m.carry(ctx, from); err != nil {
				return err
			}
		}
		brought := newHere(v, theirs, admit)
		if !carried && len(brought) == 0 {
			return nil
		}
		if v, err = m.settle(v, record); err != nil {
			return err
		}
		lines, err := m.linesOf(v, brought)
		if err != nil {
			return err
		}
		if len(lines) == 0 && v.held() && v.missing == 0 {
			return nil
		}
		return m.write(v, &change{lines: lines, grows: len(lines)}, record)
	})
}

// carry brings the ledger kept in from here whole, where there is none here yet,
// and answers what is read after it.
func (m *Marks) carry(ctx context.Context, from confdir.Dir) (v *view, carried bool, err error) {
	if carried, err = m.ledger.Carry(ctx, from); err != nil {
		return nil, false, err
	}
	v, err = m.load()
	return v, carried, err
}

// putsBackRefused says a line of theirs that the vault does not hold is on a
// note admit refuses. The path the reader gives may be another folder's, a copy
// among them, whose ledger would write every mark of that folder into this one.
func putsBackRefused(v *view, theirs map[string]resolved, admit func(relPath string) bool) bool {
	for id, r := range theirs {
		for _, line := range r.heads {
			here := v.byMark[id].newest[line.Writer()]
			if (here == nil || here.Rev < line.Rev) && !admit(line.Mark.Path) {
				return true
			}
		}
	}
	return false
}

// linesOf is a new line of this machine for each of marks.
func (m *Marks) linesOf(v *view, marks []Mark) ([]*rawLine, error) {
	lines := make([]*rawLine, len(marks))
	for i := range marks {
		line := m.newLine(v, &marks[i])
		var err error
		if lines[i], err = sealed(&line); err != nil {
			return nil, err
		}
	}
	return lines, nil
}

// newHere are the marks of theirs that an adoption brings, in the order of their
// ids.
func newHere(v *view, theirs map[string]resolved, admit func(relPath string) bool) []Mark {
	var out []Mark
	for _, id := range slices.Sorted(maps.Keys(theirs)) {
		mark := theirs[id].heads[0].Mark
		if _, held := v.byMark[id]; held || mark.Deleted || !admit(mark.Path) {
			continue
		}
		if len(sameMark(v, func(head *Mark) bool { return SameAct(head, &mark) })) == 0 {
			out = append(out, mark)
		}
	}
	return out
}
