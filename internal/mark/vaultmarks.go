package mark

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/machinefile"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/vault"
)

// The files of the ledger, which is this computer's own keeping of the marks
// outside the vault, in the vault's directory under the configuration directory.
const (
	// ledgerFile holds exactly the lines this computer's file in the vault should
	// hold. It is written first, so whatever becomes of the other, nothing is lost.
	ledgerFile = "ledger.jsonl"
	// asideFile is only ever added to: the values, and the lines that could not
	// be read, that a write was about to take out of the two files.
	asideFile = "set-aside.jsonl"
	// machineFile holds the random id this computer's file in the vault is named
	// by.
	machineFile = "machine-id"
	marksLock   = "marks.lock"
)

// VaultMarks is the reader's highlights, thoughts and questions: one file in the
// vault for each computer, and the ledger beside it on this one. It holds no
// mark in memory: every read reads the files and every change is made, under a
// lock, on what they hold then.
type VaultMarks struct {
	store  *Store
	folder machinefile.Folder
	log    *slog.Logger

	mu       sync.Mutex
	mendedAt time.Time
	// said is the trouble the log was last told of.
	said string
}

// OpenVaultMarks names the marks of the vault source holds, whose directory under
// the configuration directory is store's. It reads and writes nothing.
func OpenVaultMarks(store *Store, source *vault.Reader, log *slog.Logger) *VaultMarks {
	return &VaultMarks{store: store, folder: machinefile.Of(source), log: log}
}

// View is the marks as the files held them when they were read.
type View struct {
	// Machine is this computer's id, empty until it has kept a mark here.
	Machine string
	// Problems says, for the log, which files or lines could not be read.
	Problems []string

	// own is the newest of this computer's lines of each mark, from the ledger
	// and its file in the vault together, and others the lines of every other
	// computer.
	own    map[string]machinemarks.Line
	others map[string][]machinemarks.Line
	// behind says the file in the vault has not got a line of the ledger.
	behind bool
	// inVault says this computer's file is in the vault.
	inVault bool
	// losing is what the next write takes out of this computer's two files, to be
	// set aside first.
	losing [][]byte
	// ledger is the ledger file as it was read, and ledgerErr and fileErr why it,
	// or this computer's file in the vault, could not be.
	ledger             []byte
	ledgerErr, fileErr error
}

// View reads the marks of every computer. It writes nothing and makes nothing. An
// error means the marks are not known, which is not the same as none.
func (vm *VaultMarks) View() (*View, error) {
	files, err := vm.folder.Read()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	v := &View{own: map[string]machinemarks.Line{}, others: map[string][]machinemarks.Line{}}
	if v.Machine, err = vm.store.machine(); err != nil {
		return nil, err
	}
	v.ledger, v.ledgerErr = confdir.Read(vm.store.dir, ledgerFile, machinefile.MaxFileBytes)
	if errors.Is(v.ledgerErr, fs.ErrNotExist) {
		v.ledgerErr = nil
	}
	kept := v.parse(ledgerFile, v.ledger, v.Machine, v.ledgerErr)
	var inFile []machinemarks.Line
	for _, file := range files {
		lines := v.parse(file.ID, file.Data, file.ID, file.Err)
		if file.ID == v.Machine {
			inFile, v.inVault, v.fileErr = lines, true, file.Err
			continue
		}
		for i := range lines {
			v.others[lines[i].ID] = append(v.others[lines[i].ID], lines[i])
		}
	}
	v.unite(kept, inFile)
	return v, nil
}

// machine is the id this computer's file in the vault is named by, or nothing
// where none was made.
func (s *Store) machine() (string, error) {
	data, err := confdir.Read(s.dir, machineFile, 64)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w: %s: %w", ErrUnreadable, machineFile, err)
	}
	if id := strings.TrimSpace(string(data)); machinefile.ValidID(id) {
		return id, nil
	}
	return "", nil
}

// unite makes own the newest of each mark in the ledger, which holds kept, and in
// this computer's file in the vault.
func (v *View) unite(kept, inFile []machinemarks.Line) {
	for i := range kept {
		v.keep(&kept[i])
	}
	newest := map[string]*machinemarks.Line{}
	for i := range inFile {
		line := &inFile[i]
		v.keep(line)
		if was := newest[line.ID]; was == nil || machinemarks.Compare(line, was) > 0 {
			newest[line.ID] = line
		}
	}
	for i := range kept {
		if held := newest[kept[i].ID]; held == nil || machinemarks.Compare(held, &kept[i]) < 0 {
			v.behind = true
		}
	}
}

// maxUnreadable is how many lines of another computer's file may be damaged
// before the rest of it is left unread. A file at its bound holds millions, and
// every page would wait for them.
const maxUnreadable = 1000

// parse reads the lines of one file. A line that cannot be read costs that line:
// it is counted among the problems, and one of this computer's own is set aside
// by the next write, for which its files are always read to the end.
func (v *View) parse(name string, data []byte, machine string, readErr error) (lines []machinemarks.Line) {
	if readErr != nil {
		v.Problems = append(v.Problems, fmt.Sprintf("%s: %v", name, readErr))
		return nil
	}
	bad, first := 0, ""
	for number, raw := range machinemarks.Lines(data) {
		line, err := machinemarks.Decode(raw, machine)
		if err == nil {
			lines = append(lines, line)
			continue
		}
		bad++
		if bad == 1 {
			first = fmt.Sprintf("line %d: %v", number, err)
		}
		if machine == v.Machine {
			v.losing = append(v.losing, raw)
		} else if bad == maxUnreadable {
			first += "; the rest of the file is not read"
			break
		}
	}
	if bad > 0 {
		v.Problems = append(v.Problems, fmt.Sprintf("%s: %d lines cannot be read, the first %s", name, bad, first))
	}
	return lines
}

// keep puts one of this computer's lines among its own, where it counts over the
// one that is there. The other of the two loses.
func (v *View) keep(line *machinemarks.Line) {
	held, ok := v.own[line.ID]
	if ok && machinemarks.Compare(line, &held) <= 0 {
		v.lose(line, &held.Mark)
		return
	}
	v.own[line.ID] = *line
	if ok {
		v.lose(&held, &line.Mark)
	}
}

// lose has line set aside by the next write, unless what stays says the same.
func (v *View) lose(line *machinemarks.Line, stays *machinemarks.Mark) {
	if !machinemarks.SameWords(&line.Mark, stays) {
		v.losing = append(v.losing, line.Raw)
	}
}

// Values are the lines of the mark id, one for each computer that has one and
// the one that counts first, or none where no computer has it.
func (v *View) Values(id string) []machinemarks.Line {
	values := slices.Clone(v.others[id])
	if own, ok := v.own[id]; ok {
		values = append(values, own)
	}
	slices.SortFunc(values, func(a, b machinemarks.Line) int { return machinemarks.Compare(&b, &a) })
	return values
}

// All is the Values of every mark, deleted ones among them, in the order the
// marks were made.
func (v *View) All() [][]machinemarks.Line {
	ids := maps.Clone(v.others)
	for id := range v.own {
		ids[id] = nil
	}
	all := make([][]machinemarks.Line, 0, len(ids))
	for id := range ids {
		all = append(all, v.Values(id))
	}
	slices.SortFunc(all, func(a, b []machinemarks.Line) int {
		return cmp.Or(a[0].At.Compare(b[0].At), strings.Compare(a[0].ID, b[0].ID))
	})
	return all
}

// SetAside is the values that were set aside, oldest first. A line that was set
// aside because it could not be read is left out.
func (vm *VaultMarks) SetAside() ([]machinemarks.Line, error) {
	raws, err := vm.aside()
	if err != nil {
		return nil, err
	}
	var lines []machinemarks.Line
	for _, raw := range raws {
		if line, err := machinemarks.Decode(raw, ""); err == nil {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

func (vm *VaultMarks) aside() (raws [][]byte, err error) {
	data, err := confdir.Read(vm.store.dir, asideFile, machinefile.MaxFileBytes)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s: %w", ErrUnreadable, asideFile, err)
	}
	for _, raw := range machinemarks.Lines(data) {
		raws = append(raws, raw)
	}
	return raws, nil
}

// Writable is nil where this computer's file can be written to, and why not
// otherwise. It writes nothing: a control to mark something is drawn only where
// it is nil.
func (vm *VaultMarks) Writable() error { return vm.folder.Writable() }

// Questions is the questions the reader has open: the ones that are not
// resolved.
func (vm *VaultMarks) Questions() ([]machinemarks.Mark, error) {
	return vm.live(func(m *machinemarks.Mark) bool {
		return m.Kind == machinemarks.Question && m.Resolved.IsZero()
	})
}

// Live is the marks of one note.
func (vm *VaultMarks) Live(rel string) ([]machinemarks.Mark, error) {
	return vm.live(func(m *machinemarks.Mark) bool { return m.Path == rel })
}

// All is every mark.
func (vm *VaultMarks) All() ([]machinemarks.Mark, error) {
	return vm.live(func(*machinemarks.Mark) bool { return true })
}

// live is the marks want asks for that are not deleted, each as the value that
// counts, in the order they were made.
func (vm *VaultMarks) live(want func(*machinemarks.Mark) bool) ([]machinemarks.Mark, error) {
	view, err := vm.View()
	if err != nil {
		return nil, err
	}
	var out []machinemarks.Mark
	for _, values := range view.All() {
		if m := &values[0].Mark; !m.Deleted && want(m) {
			out = append(out, *m)
		}
	}
	return out, nil
}

// mendEvery is the least time between two mends of one process.
const mendEvery = 5 * time.Second

// Mend puts back the lines git took out of this computer's file in the vault
// before they were committed. It is called as a page that reads the marks is
// drawn, and writes only when a line is missing. The reader is told of nothing
// here; the log is told of a trouble once for as long as it stays.
func (vm *VaultMarks) Mend() {
	if !vm.mu.TryLock() {
		return
	}
	defer vm.mu.Unlock()
	now := time.Now()
	if now.Sub(vm.mendedAt) < mendEvery {
		return
	}
	vm.mendedAt = now
	var trouble []string
	view, err := vm.View()
	if err == nil {
		trouble = view.Problems
		if view.behind {
			if err = vm.exclusive(vm.write); err == nil {
				vm.log.Info("put back marks that were no longer in the vault", "directory", vm.store.Dir())
			}
		}
	}
	if err != nil {
		trouble = append(trouble, err.Error())
	}
	said := vm.said
	if vm.said = strings.Join(trouble, "; "); vm.said != "" && vm.said != said {
		vm.log.Warn("the reader's marks have a trouble", "directory", vm.store.Dir(), "trouble", vm.said)
	}
}

// exclusive runs change on the marks as they are now, as the only writer of this
// computer's files in this process and any other, with an id to write them under.
// A ledger that cannot be read refuses it, since writing would replace what it
// holds.
func (vm *VaultMarks) exclusive(change func(v *View) error) error {
	return confdir.Exclusive(vm.store.dir, marksLock, func() error {
		v, err := vm.View()
		if err != nil {
			return err
		}
		if v.ledgerErr != nil {
			return fmt.Errorf("%w: %s: %w", ErrUnreadable, ledgerFile, v.ledgerErr)
		}
		if err := vm.named(v); err != nil {
			return err
		}
		return change(v)
	})
}

// errNotInVault means a change is kept in the ledger and the vault did not take
// it. The next page that reads the marks puts it there.
var errNotInVault = errors.New("the vault did not take the marks, which are kept outside it")

// write makes this computer's files hold v.own. What they lose is set aside
// first, then the ledger is replaced, and then the file in the vault: a machine
// that stops between any two of these has lost nothing.
func (vm *VaultMarks) write(v *View) error {
	data := machinemarks.Encode(maps.Values(v.own))
	if len(data) > machinefile.MaxFileBytes {
		return ErrFull
	}
	if err := vm.setAside(v.losing); err != nil {
		return err
	}
	if !bytes.Equal(data, v.ledger) {
		if err := confdir.Replace(vm.store.dir, ledgerFile, data); err != nil {
			return err
		}
	}
	// A file that could not be read may hold lines the ledger has not got.
	err := v.fileErr
	if err == nil {
		err = vm.folder.Replace(v.Machine, data)
	}
	if err != nil {
		return fmt.Errorf("%w: %w", errNotInVault, err)
	}
	return nil
}

// setAside adds lines to the file of the values set aside, without the ones it
// has. It begins with a line end, so that what a crash cut off spoils no line
// after it.
func (vm *VaultMarks) setAside(lines [][]byte) error {
	if len(lines) == 0 {
		return nil
	}
	held, err := vm.aside()
	// One that is too long to read is added to all the same.
	if err != nil && !errors.Is(err, confdir.ErrTooLarge) {
		return err
	}
	known := map[string]bool{}
	for _, raw := range held {
		known[string(raw)] = true
	}
	var added bytes.Buffer
	for _, raw := range lines {
		if !known[string(raw)] {
			known[string(raw)] = true
			added.WriteByte('\n')
			added.Write(raw)
		}
	}
	if added.Len() == 0 {
		return nil
	}
	added.WriteByte('\n')
	return confdir.Append(vm.store.dir, asideFile, added.Bytes())
}

// named gives this computer an id for this vault where it has none.
func (vm *VaultMarks) named(v *View) error {
	if v.Machine != "" {
		return nil
	}
	var id [4]byte
	_, _ = rand.Read(id[:]) // crypto/rand.Read never returns an error
	v.Machine = hex.EncodeToString(id[:])
	return confdir.Replace(vm.store.dir, machineFile, []byte(v.Machine+"\n"))
}

// put writes m as a new line of this computer's, later than every line of it. A
// line of its own that is replaced while another computer's was the one shown is
// a value the reader did not see go, and is set aside.
func (vm *VaultMarks) put(v *View, m *machinemarks.Mark, edit *machinemarks.Edit) (machinemarks.Line, error) {
	at := time.Now()
	values := v.Values(m.ID)
	if len(values) > 0 {
		at = machinemarks.Next(at, values[0].Written)
	}
	line, err := machinemarks.NewLine(m, at, edit, v.Machine)
	if err != nil {
		return machinemarks.Line{}, err
	}
	if held, ok := v.own[m.ID]; ok && !machinemarks.SameWords(&held.Mark, &values[0].Mark) {
		v.lose(&held, m)
	}
	v.own[m.ID] = line
	return line, vm.landed(vm.write(v))
}

// landed says a change that is in the ledger is made, whether or not the vault
// took it just now. The log is told, and not the reader: sent again, the change
// would be made twice.
func (vm *VaultMarks) landed(err error) error {
	if errors.Is(err, errNotInVault) {
		vm.log.Warn("the marks are kept, and are not in the vault yet", "error", err)
		return nil
	}
	return err
}
