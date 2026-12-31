package vaults

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark/confdir"
)

// folder is a directory standing for a vault, named so a test can tell it from
// another.
func folder(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// firstRead is when a test's clock begins.
var firstRead = time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)

// storeIn is a Store over configDir, and a clock a test moves on, which begins
// at firstRead.
func storeIn(t *testing.T, configDir string, free func(int) bool) (*Store, *time.Time) {
	t.Helper()
	s, err := Open(confdir.At(configDir), free, nil)
	if err != nil {
		t.Fatal(err)
	}
	clock := firstRead
	return s, &clock
}

// startPort is where a test's vaults begin.
const startPort = 8800

// mustAdd adds root as a vault read at firstRead.
func mustAdd(t *testing.T, s *Store, root string) Entry {
	t.Helper()
	return addAt(t, s, root, firstRead)
}

func addAt(t *testing.T, s *Store, root string, at time.Time) Entry {
	t.Helper()
	e, _, err := s.Add(root, startPort, at)
	if err != nil {
		t.Fatalf("Add(%q): %v", root, err)
	}
	return e
}

func TestTheFirstVaultTakesTheStartingPortAndEachNextTheFirstFreeOneAbove(t *testing.T) {
	t.Parallel()
	s, _ := storeIn(t, t.TempDir(), nil)

	first := mustAdd(t, s, folder(t, "a"))
	second := mustAdd(t, s, folder(t, "b"))
	third := mustAdd(t, s, folder(t, "c"))
	if first.Port != 8800 || second.Port != 8801 || third.Port != 8802 {
		t.Fatalf("ports = %d, %d, %d, want 8800, 8801, 8802", first.Port, second.Port, third.Port)
	}
}

func TestAPortSomethingElseHoldsIsSkippedAndTheChoiceIsWrittenDown(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	s, _ := storeIn(t, config, func(port int) bool { return port != 8801 && port != 8802 })

	mustAdd(t, s, folder(t, "a"))
	second := mustAdd(t, s, folder(t, "b"))
	if second.Port != 8803 {
		t.Fatalf("with 8801 and 8802 held by other programs the second vault took %d, want 8803", second.Port)
	}

	// A new process finds the port where it was left, whatever is free now.
	again, _ := storeIn(t, config, nil)
	list, err := again.List()
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(list, func(e Entry) bool { return e.ID == second.ID }); i < 0 || list[i].Port != 8803 {
		t.Fatalf("a new process reads %+v, want the second vault still on 8803", list)
	}
}

func TestAVaultTypedAgainKeepsItsPortAndIsNotNew(t *testing.T) {
	t.Parallel()
	s, clock := storeIn(t, t.TempDir(), nil)
	dir := folder(t, "a")

	first, added, err := s.Add(dir, 8800, *clock)
	if err != nil || !added {
		t.Fatalf("first Add = %+v, added %v, %v", first, added, err)
	}
	*clock = clock.Add(time.Hour)
	again, added, err := s.Add(dir, 9900, *clock)
	if err != nil || added {
		t.Fatalf("second Add = %+v, added %v, %v; want the same vault, not new", again, added, err)
	}
	if again.ID != first.ID || again.Port != 8800 {
		t.Errorf("typed again, the vault is %q on %d, want %q on 8800", again.ID, again.Port, first.ID)
	}
	if !again.LastRead.After(first.LastRead) {
		t.Errorf("typed again an hour later, last read is %v, want later than %v", again.LastRead, first.LastRead)
	}
}

func TestAVaultIsIdentifiedByItsResolvedFolder(t *testing.T) {
	t.Parallel()
	s, _ := storeIn(t, t.TempDir(), nil)
	dir := folder(t, "real")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skipf("symlinks are not available here: %v", err)
	}

	first := mustAdd(t, s, dir)
	second, added, err := s.Add(link, 8800, firstRead)
	if err != nil {
		t.Fatal(err)
	}
	if added || second.ID != first.ID {
		t.Fatalf("a folder and a symlink to it are %q and %q (new: %v), want one vault", first.ID, second.ID, added)
	}
}

func TestAVaultsIDIsTheNameOfItsDirectoryOfMarks(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	s, _ := storeIn(t, config, nil)
	e := mustAdd(t, s, folder(t, "a"))

	marks, err := confdir.VaultDir(confdir.At(config), e.Path)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(marks.Path()) != e.ID {
		t.Fatalf("the vault's marks are kept in %q but its id is %q: adding it again after removing it would not find them", filepath.Base(marks.Path()), e.ID)
	}
}

func TestTheListIsOrderedByLastReadWithTheLatestFirst(t *testing.T) {
	t.Parallel()
	s, clock := storeIn(t, t.TempDir(), nil)
	a := addAt(t, s, folder(t, "a"), *clock)
	*clock = clock.Add(time.Hour)
	b := addAt(t, s, folder(t, "b"), *clock)
	*clock = clock.Add(time.Hour)
	c := addAt(t, s, folder(t, "c"), *clock)
	*clock = clock.Add(time.Hour)
	if _, err := s.Touch(a.ID, "", *clock); err != nil {
		t.Fatal(err)
	}

	list, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range list {
		got = append(got, e.ID)
	}
	if want := []string{a.ID, c.ID, b.ID}; !slices.Equal(got, want) {
		t.Fatalf("order = %v, want a, c, b: the one read last first", got)
	}
}

func TestALastReadIsWrittenAtMostOnceAMinuteAndANewNameAtOnce(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	s, clock := storeIn(t, config, nil)
	e := mustAdd(t, s, folder(t, "a"))
	start := *clock

	// A page loaded seconds later writes nothing, and costs no file access.
	if err := os.Chmod(filepath.Join(config, "yomihon", listFile), 0o000); err != nil {
		t.Skipf("cannot make the list unreadable here: %v", err)
	}
	defer os.Chmod(filepath.Join(config, "yomihon", listFile), 0o600) //nolint:errcheck // restoring a temporary directory's file
	if written, err := s.Touch(e.ID, "", start.Add(30*time.Second)); err != nil || written {
		t.Fatalf("Touch 30s later = written %v, %v; want it answered from memory", written, err)
	}
	if written, err := s.Touch(e.ID, "a", start.Add(30*time.Second)); err != nil || written {
		t.Fatalf("Touch with the name it already has = written %v, %v; want nothing", written, err)
	}
	if err := os.Chmod(filepath.Join(config, "yomihon", listFile), 0o600); err != nil {
		t.Fatal(err)
	}

	if written, err := s.Touch(e.ID, "", start.Add(2*time.Minute)); err != nil || !written {
		t.Fatalf("Touch 2 minutes later = written %v, %v; want a write", written, err)
	}
	if written, err := s.Touch(e.ID, "A Better Name", start.Add(2*time.Minute+time.Second)); err != nil || !written {
		t.Fatalf("Touch with a new name = written %v, %v; want a write at once", written, err)
	}
	list, _ := s.List() //nolint:errcheck // asserted on below
	if len(list) != 1 || list[0].Name != "A Better Name" || !list[0].LastRead.Equal(start.Add(2*time.Minute)) {
		t.Fatalf("list = %+v, want the new name and the last read of the first write after the minute", list)
	}
}

func TestANameIsKeptAsOneLineOfValidTextThatIsNotTooLong(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ in, want string }{
		{"  two   words\t\n here ", "two words here"},
		{"bell\x07here", "bell here"},
		{"bad\xffbytes", "bad�bytes"},
		{"", ""},
	} {
		if got := cleanName(tt.in); got != tt.want {
			t.Errorf("cleanName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
	long := cleanName(strings.Repeat("字", 500))
	if len(long) > maxNameBytes || len([]rune(long)) == 0 {
		t.Errorf("a long name is %d bytes, want 1..%d", len(long), maxNameBytes)
	}
}

// Whatever a folder is called, adding it puts an entry in the list that the next
// read of the list keeps.
func TestAFolderWhateverItsNameIsStillInTheListWhenItIsReadBack(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not keep these names")
	}
	for name, want := range map[string]string{
		"My  Notes": "My Notes",
		"My\tNotes": "My Notes",
		" Notes":    "Notes",
		"Notes ":    "Notes",
		"   ":       `" "`,
		"\t":        `"\t"`,
	} {
		s, _ := storeIn(t, t.TempDir(), nil)
		added := mustAdd(t, s, folder(t, name))
		list, err := s.List()
		if err != nil || len(list) != 1 || list[0].ID != added.ID {
			t.Errorf("after adding a folder called %q the list reads %+v, %v; want it", name, list, err)
			continue
		}
		if list[0].Name != want {
			t.Errorf("a folder called %q is listed as %q, want %q", name, list[0].Name, want)
		}
	}
}

// An entry the list would not have written is left out, and the rest are kept as
// they were: one under another vault's id would hand it that vault's marks.
func TestAnEntryThatCannotBeUsedIsLeftOut(t *testing.T) {
	t.Parallel()
	good := entryAt("/v/a", 8801)
	entry := func(e Entry) string {
		data, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	other := entryAt("/v/b", 8802)
	stolen := other
	stolen.ID = confdir.VaultID("/some/other/vault")
	for name, bad := range map[string]string{
		"another vault's id":        entry(stolen),
		"the port of one before it": entry(entryAt("/v/b", good.Port)),
		"the id of one before it":   entry(entryAt("/v/a", 8802)),
		"a port of the system's":    entry(entryAt("/v/b", MinPort-1)),
		"the top of the filesystem": entry(entryAt("/", 8802)),
		"a port that is a string":   strings.Replace(entry(other), "8802", `"8802"`, 1),
		"a field it does not have":  strings.Replace(entry(other), `"id"`, `"extra": 1, "id"`, 1),
		"nothing in it":             "null",
	} {
		s := writeList(t, t.TempDir(), `{"version":1,"vaults":[`+entry(good)+","+bad+"]}")
		if list, err := s.List(); err != nil || len(list) != 1 || list[0].ID != good.ID || list[0].Port != good.Port {
			t.Errorf("beside an entry with %s List = %+v, %v; want only the good one, on its port", name, list, err)
		}
	}
}

func entryAt(path string, port int) Entry {
	path = filepath.FromSlash(path)
	if !filepath.IsAbs(path) {
		path, _ = filepath.Abs(path) //nolint:errcheck // a test path
	}
	return Entry{ID: confdir.VaultID(path), Path: path, Name: filepath.Base(path), Port: port}
}

func TestChangedLooksAtTheFileWithoutReadingIt(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	s, _ := storeIn(t, config, nil)
	if changed, err := s.Changed(); err != nil || changed {
		t.Fatalf("Changed with no list = %v, %v; want false", changed, err)
	}
	mustAdd(t, s, folder(t, "a"))
	if changed, err := s.Changed(); err != nil || changed {
		t.Fatalf("Changed after this process's own change = %v, %v; want false", changed, err)
	}

	// Another process changes it; the poller learns from the file's length and
	// time alone, and finds out what is wrong with it only when it reads.
	if err := confdir.Replace(homeAt(t, config), listFile, []byte("not a list at all, and longer")); err != nil {
		t.Fatal(err)
	}
	if changed, err := s.Changed(); err != nil || !changed {
		t.Fatalf("Changed after another process wrote it = %v, %v; want true and no error for what is inside", changed, err)
	}
	if _, err := os.Stat(filepath.Join(config, "yomihon", damagedFile)); err == nil {
		t.Fatal("Changed saved the list as damaged, so it parsed it")
	}
	if _, err := s.List(); !errors.Is(err, ErrDamaged) {
		t.Fatalf("List = %v, want ErrDamaged", err)
	}
	if changed, err := s.Changed(); err != nil || changed {
		t.Fatalf("Changed after it was read = %v, %v; want false", changed, err)
	}
}

// readFile is a file of this test's own temporary directory.
func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path) // #nosec G304 -- a file of this test's own temporary directory
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestSetPortMovesAVaultButNotOntoAnotherVaultsPort(t *testing.T) {
	t.Parallel()
	s, _ := storeIn(t, t.TempDir(), nil)
	a := mustAdd(t, s, folder(t, "a"))
	b := mustAdd(t, s, folder(t, "b"))

	if err := s.SetPort(b.ID, 9100); err != nil {
		t.Fatalf("SetPort: %v", err)
	}
	if err := s.SetPort(b.ID, a.Port); !errors.Is(err, ErrPortTaken) {
		t.Errorf("SetPort onto another vault's port = %v, want ErrPortTaken", err)
	}
	if err := s.SetPort(confdir.VaultID("/never/seen"), 9101); !errors.Is(err, ErrUnknown) {
		t.Errorf("SetPort of an unknown id = %v, want ErrUnknown", err)
	}
	for _, port := range []int{0, 80, MinPort - 1} {
		if err := s.SetPort(b.ID, port); !errors.Is(err, ErrStartPort) {
			t.Errorf("SetPort(%d) = %v, want ErrStartPort", port, err)
		}
	}
	list, _ := s.List() //nolint:errcheck // asserted on below
	for _, e := range list {
		if e.ID == b.ID && e.Port != 9100 {
			t.Errorf("the vault is on %d, want 9100", e.Port)
		}
	}
}

// The process that holds the starting port gives it to the vault it is about to
// record, which a probe cannot say is free because the probe finds the process
// itself in the way. A vault already on the port keeps it.
func TestAPortThisProcessHoldsIsFreeForTheVaultItRecordsUnlessAVaultHasIt(t *testing.T) {
	t.Parallel()
	held := map[int]bool{startPort: true, startPort + 1: true}
	s, _ := storeIn(t, t.TempDir(), func(port int) bool { return !held[port] })

	if got := mustAdd(t, s, folder(t, "a")); got.Port != startPort+2 {
		t.Fatalf("without Hold the first vault is on %d, want %d: the probe finds the process's own port in use", got.Port, startPort+2)
	}

	s2, _ := storeIn(t, t.TempDir(), func(port int) bool { return !held[port] })
	s2.Hold(startPort)
	first := mustAdd(t, s2, folder(t, "a"))
	second := mustAdd(t, s2, folder(t, "b"))
	if first.Port != startPort {
		t.Errorf("the first vault is on %d, want the port the process holds, %d", first.Port, startPort)
	}
	if second.Port != startPort+2 {
		t.Errorf("the second vault is on %d, want %d: the held port is the first vault's now, and %d is held by something else", second.Port, startPort+2, startPort+1)
	}
}

func mkdirHome(s *Store) error { return os.MkdirAll(s.dir.Path(), 0o700) }

// homeAt is the reader's directory under configDir, the one kind of directory the
// package under test is given to work in.
func homeAt(t *testing.T, configDir string) confdir.Dir {
	t.Helper()
	home, err := confdir.Home(confdir.At(configDir))
	if err != nil {
		t.Fatal(err)
	}
	return home
}

func writeList(t *testing.T, configDir, body string) *Store {
	t.Helper()
	s, _ := storeIn(t, configDir, nil)
	if err := mkdirHome(s); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.dir.Join(listFile), []byte(body), 0o600); err != nil { // #nosec G703 -- a file under t.TempDir
		t.Fatal(err)
	}
	return s
}

// The ports are what the reader's tabs and history follow. One entry that cannot
// be used does not take the others off the ports they have.
func TestOneEntryThatCannotBeUsedDoesNotMoveTheOthers(t *testing.T) {
	t.Parallel()
	configDir := t.TempDir()
	var said []string
	s := writeListReporting(t, configDir, &said, "")
	a, b := entryAt("/v/a", 8801), entryAt("/v/b", 8802)
	bad := `{"id":"x","path":"/","name":"root","last_read":"2026-11-18T09:00:00Z","port":8800}`
	body := string(mustEncode(t, []Entry{a, b}))
	body = strings.Replace(body, `"vaults": [`, `"vaults": [`+bad+`,`, 1)
	if err := os.WriteFile(s.dir.Join(listFile), []byte(body), 0o600); err != nil { // #nosec G703 -- a file under t.TempDir
		t.Fatal(err)
	}

	list, err := s.List()
	if err != nil || len(list) != 2 {
		t.Fatalf("List = %+v, %v; want the two good vaults", list, err)
	}
	for _, e := range list {
		if want := map[string]int{a.ID: 8801, b.ID: 8802}[e.ID]; e.Port != want {
			t.Errorf("%s is on %d, want %d", e.Path, e.Port, want)
		}
	}
	if len(said) != 1 || !strings.Contains(said[0], "1 entry that could not be used") {
		t.Fatalf("said %q; want one line about the entry left out", said)
	}

	// A change keeps the list as it was, and writes the rest on the ports they had.
	mustAdd(t, s, folder(t, "c"))
	kept := readFile(t, s.dir.Join(damagedFile))
	if string(kept) != body {
		t.Errorf("the list as it was is not kept whole: %q", kept)
	}
	after, err := s.List()
	if err != nil || len(after) != 3 {
		t.Fatalf("after the change List = %+v, %v; want three vaults", after, err)
	}
	for _, e := range after {
		if want, held := map[string]int{a.ID: 8801, b.ID: 8802}[e.ID]; held && e.Port != want {
			t.Errorf("%s moved to %d, want %d", e.Path, e.Port, want)
		}
	}
	if len(said) != 2 || !strings.Contains(said[1], s.dir.Join(damagedFile)) {
		t.Fatalf("said %q; the second line names the file the list is kept as", said)
	}
}

func mustEncode(t *testing.T, list []Entry) []byte {
	t.Helper()
	data, err := encode(list)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// writeListReporting is writeList for a Store that says what it did into said.
func writeListReporting(t *testing.T, configDir string, said *[]string, body string) *Store {
	t.Helper()
	s, err := Open(confdir.At(configDir), nil, func(line string) { *said = append(*said, line) })
	if err != nil {
		t.Fatal(err)
	}
	if err = mkdirHome(s); err != nil {
		t.Fatal(err)
	}
	if body != "" {
		if err = os.WriteFile(s.dir.Join(listFile), []byte(body), 0o600); err != nil { // #nosec G703 -- a file under t.TempDir
			t.Fatal(err)
		}
	}
	return s
}

// A folder that holds the configuration directory, is it, or is inside it never
// joins the list, and asking leaves the list as it was.
func TestAFolderThatOverlapsTheConfigurationDirectoryIsNotAdded(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	configDir := filepath.Join(base, "home", ".config")
	inside := filepath.Join(configDir, "notes")
	if err := os.MkdirAll(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	s, _ := storeIn(t, configDir, nil)
	beside := folder(t, "notes")
	mustAdd(t, s, beside)
	listed := filepath.Join(configDir, "yomihon", listFile)
	before, err := os.ReadFile(listed) // #nosec G304 -- the test's own temporary directory
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{filepath.Join(base, "home"), configDir, inside} {
		entry, added, addErr := s.Add(root, startPort, firstRead)
		if _, overlaps := errors.AsType[*confdir.OverlapError](addErr); !overlaps {
			t.Errorf("Add(%q) = %+v, %v, %v; want an *OverlapError", root, entry, added, addErr)
		}
	}
	after, err := os.ReadFile(listed) // #nosec G304 -- the test's own temporary directory
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("the list changed when no folder was added:\n before %s\n after  %s", before, after)
	}
}

func TestAVaultIsRefusedWhereThereIsNoPortForIt(t *testing.T) {
	t.Parallel()
	s, _ := storeIn(t, t.TempDir(), func(int) bool { return false })
	for start, want := range map[int]error{MinPort - 1: ErrStartPort, 65536: ErrStartPort, 65530: ErrNoPort} {
		if _, _, err := s.Add(folder(t, "a"), start, firstRead); !errors.Is(err, want) {
			t.Errorf("Add from port %d = %v, want %v", start, err, want)
		}
	}
}

// Two Stores over one list are the command line and the server, or two of either.
func TestVaultsAddedAtOnceAreAllInTheList(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	const each = 6
	var adding sync.WaitGroup
	for range 2 {
		s, _ := storeIn(t, config, nil)
		for range each {
			dir := folder(t, "v")
			adding.Go(func() {
				if _, _, err := s.Add(dir, startPort, firstRead); err != nil {
					t.Error(err)
				}
			})
		}
	}
	adding.Wait()
	s, _ := storeIn(t, config, nil)
	ports := map[int]bool{}
	list, err := s.List()
	for _, e := range list {
		ports[e.Port] = true
	}
	if err != nil || len(list) != 2*each || len(ports) != 2*each {
		t.Errorf("%d vaults on %d ports are listed, %v; want %d", len(list), len(ports), err, 2*each)
	}
}

// Only a change saves a damaged list, and only when it writes. The next damaged
// one takes its place, and none stops the vaults after it.
func TestADamagedListIsSetAsideByTheNextChange(t *testing.T) {
	t.Parallel()
	s := writeList(t, t.TempDir(), "not a list")
	if _, err := s.Touch(confdir.VaultID("/v/gone"), "x", firstRead); !errors.Is(err, ErrUnknown) {
		t.Errorf("Touch of a vault that is not listed = %v, want ErrUnknown", err)
	}
	if _, err := os.Stat(s.dir.Join(damagedFile)); err == nil {
		t.Fatal("the list was saved as damaged and no change was made")
	}
	for name, damaged := range map[string]string{
		"no JSON":                    "not a list",
		"a version it does not read": `{"version":2,"vaults":[]}`,
		"vaults that is not a list":  `{"version":1,"vaults":{}}`,
		"more than a list holds":     strings.Repeat("x", maxListBytes+1),
	} {
		if err := os.WriteFile(s.dir.Join(listFile), []byte(damaged), 0o600); err != nil { // #nosec G703 -- a file under t.TempDir
			t.Fatal(err)
		}
		if list, err := s.List(); !errors.Is(err, ErrDamaged) || len(list) != 0 {
			t.Errorf("%s: List = %v, %v; want no vaults and ErrDamaged", name, list, err)
		}
		e := mustAdd(t, s, folder(t, "a"))
		if got := readFile(t, s.dir.Join(damagedFile)); string(got) != damaged {
			t.Errorf("%s: the damaged list is kept as %.40q, want %.40q", name, got, damaged)
		}
		if list, err := s.List(); err != nil || len(list) != 1 || list[0].ID != e.ID {
			t.Errorf("%s: after a change the list is %v, %v; want a fresh one with the new vault", name, list, err)
		}
	}
}
