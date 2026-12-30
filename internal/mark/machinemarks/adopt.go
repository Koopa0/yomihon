package machinemarks

import (
	"context"
	"maps"
	"slices"

	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/ledger"
)

// Earlier is what was kept under the configuration directory for the path a
// vault had before it moved.
type Earlier struct {
	// Dir is the directory it is kept in, and Events the ledger there.
	Dir    confdir.Dir
	Events []ledger.Event
	// Marks are those of the file of marks there. The ledger's word on a mark
	// is the later one: a mark it has any line of is not read from here.
	Marks []Mark
}

// adoption is one adoption: what was kept, and what of it may come.
type adoption struct {
	*Earlier

	admit func(relPath string) bool
}

// Adopt takes in the marks kept for the path this vault had before it moved,
// each only where admit lets the note it is on be read here, and writes this
// machine's file. What it brings is what no machine file holds already, a
// deleted mark included, and what is not the same act as a mark there. Nothing
// kept that may come is nothing written.
func (m *Marks) Adopt(ctx context.Context, earlier *Earlier, admit func(relPath string) bool) error {
	_, err := m.run(ctx, &adoption{Earlier: earlier, admit: admit}, func(*view) (*proposal, error) {
		return &proposal{restore: true}, nil
	})
	return err
}

// carry goes on with the ledger of the earlier path, when this vault is the one
// it was kept for: the file of marks that ledger wrote is here, and it has
// nothing to put back in it on a note admit refuses. The path the reader gives
// may as well be another folder's, whose ledger would write every mark of that
// folder into this one. It answers v as it is after.
func (m *Marks) carry(ctx context.Context, v *view, from *adoption) (after *view, carried bool, err error) {
	st := stateOf(from.Events)
	if !v.ids[st.id] {
		return v, false, nil
	}
	for _, line := range newestOf(ledgerLines(from.Events, &st)) {
		here := v.byMark[line.Mark.ID].newest[line.Writer()]
		if (here == nil || here.Rev < line.Rev) && !from.admit(line.Mark.Path) {
			return v, false, nil
		}
	}
	if carried, err = m.ledger.Carry(ctx, from.Dir); err != nil || !carried {
		return v, false, err
	}
	after, err = m.load()
	return after, true, err
}

// marks are the marks the adoption may bring: those of the earlier file and
// then those the earlier ledger holds, as this machine last left them.
func (a *adoption) marks() []Mark {
	st := stateOf(a.Events)
	recorded := merge(ledgerLines(a.Events, &st))
	var out []Mark
	for i := range a.Marks {
		if _, ok := recorded[a.Marks[i].ID]; !ok {
			out = append(out, a.Marks[i])
		}
	}
	for _, id := range slices.Sorted(maps.Keys(recorded)) {
		if mark := recorded[id].heads[0].Mark; !mark.Deleted {
			out = append(out, mark)
		}
	}
	return slices.DeleteFunc(out, func(m Mark) bool { return !a.admit(m.Path) })
}
