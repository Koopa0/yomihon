package vaults

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/mark/confdir"
)

const startPort = 8800

var firstRead = time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)

func folder(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// storeIn is a list in configDir, on a computer where the taken ports are in
// use by other programs.
func storeIn(t *testing.T, configDir string, taken ...int) *Store {
	t.Helper()
	s, err := Open(confdir.At(configDir), func(port int) bool { return !slices.Contains(taken, port) }, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func writeFile(t *testing.T, s *Store, name, content string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(s.dir.Path(), 0o700), os.WriteFile(s.dir.Join(name), []byte(content), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func mustAdd(t *testing.T, s *Store, root string) Entry {
	t.Helper()
	e, added, err := s.Add(root, startPort, firstRead)
	if err != nil || !added {
		t.Fatalf("Add(%q) = %t, %v; want it new", root, added, err)
	}
	return e
}

// wantList holds the vaults s lists, each as its name and its port.
func wantList(t *testing.T, s *Store, want ...string) {
	t.Helper()
	list, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for i := range list {
		got = append(got, fmt.Sprintf("%s %d", list[i].Name, list[i].Port))
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("the list (-want +got):\n%s", diff)
	}
}

// entry is a vault as the list's file has it.
func entry(path string, port int) string {
	path, _ = filepath.Abs(filepath.FromSlash(path)) //nolint:errcheck // an absolute path but for the drive of Windows
	return fmt.Sprintf(`{"id":%q,"path":%q,"name":%q,"last_read":"2026-11-18T09:00:00Z","port":%d}`, confdir.VaultID(path), path, filepath.Base(path), port)
}

func listOf(entries ...string) string {
	return `{"version":1,"vaults":[` + strings.Join(entries, ",") + `]}`
}

func TestAVaultTakesTheFirstFreePortAndKeepsIt(t *testing.T) {
	t.Parallel()
	config, a := t.TempDir(), folder(t, "a")
	s := storeIn(t, config, 8801, 8802)
	first := mustAdd(t, s, a)
	mustAdd(t, s, folder(t, "b"))
	wantList(t, storeIn(t, config), "a 8800", "b 8803") // another process reads the choice, and no port it finds free moves a vault

	roots := []string{a}
	if link := filepath.Join(t.TempDir(), "link"); os.Symlink(a, link) == nil {
		roots = append(roots, link)
	}
	for i, root := range roots {
		read := firstRead.Add(time.Duration(i+1) * time.Hour)
		again, added, err := s.Add(root, 9900, read)
		if err != nil || added || again.ID != first.ID || again.Port != 8800 || !again.LastRead.Equal(read) {
			t.Errorf("Add of a vault that is listed, as %s = %+v, new %t, %v; want it on its port, read now", root, again, added, err)
		}
	}
	marks, err := confdir.VaultDir(confdir.At(config), first.Path)
	if err != nil || filepath.Base(marks.Path()) != first.ID {
		t.Errorf("the vault's id is %q and its marks are in %s, %v: adding it again after removing it would not find them", first.ID, marks.Path(), err)
	}
}

// TestAPortThisProcessHoldsIsFreeForTheVaultItRecords: the look at a port finds
// the process's own listener on it.
func TestAPortThisProcessHoldsIsFreeForTheVaultItRecords(t *testing.T) {
	t.Parallel()
	s := storeIn(t, t.TempDir(), 8800, 8801)
	s.Hold(8800)
	mustAdd(t, s, folder(t, "a"))
	mustAdd(t, s, folder(t, "b"))
	wantList(t, s, "a 8800", "b 8802")
}

func TestAFolderOrAPortThatCannotBeListedIsRefused(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	config, inside := filepath.Join(base, "config"), filepath.Join(base, "config", "notes")
	if err := os.MkdirAll(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	s := storeIn(t, config, 65530, 65531, 65532, 65533, 65534, 65535)
	notes := folder(t, "notes")
	for start, want := range map[int]error{0: ErrStartPort, MinPort - 1: ErrStartPort, 65536: ErrStartPort, 65530: ErrNoPort} {
		if _, _, err := s.Add(notes, start, firstRead); !errors.Is(err, want) {
			t.Errorf("Add from port %d = %v, want %v", start, err, want)
		}
	}
	for _, root := range []string{base, config, inside} {
		_, _, err := s.Add(root, startPort, firstRead)
		if _, overlaps := errors.AsType[*confdir.OverlapError](err); !overlaps {
			t.Errorf("Add(%q) = %v, want an *OverlapError", root, err)
		}
	}
	notText := base + string(filepath.Separator) + "caf\xe9"
	if os.Mkdir(notText, 0o700) == nil && runtime.GOOS != "windows" {
		if _, _, err := s.Add(notText, startPort, firstRead); err == nil {
			t.Error("Add of a folder whose name is not UTF-8 = nil, want an error: it would be read back as another")
		}
	}
	if _, err := os.Stat(s.dir.Join(listFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the list was written: %v", err)
	}
}

func TestStoresAddingAtOnceLoseNoVaultAndShareNoPort(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	var wg sync.WaitGroup
	for range 2 { // as two processes do
		s := storeIn(t, config)
		for range 6 {
			dir := folder(t, "v")
			wg.Go(func() {
				err := confdir.ErrLocked
				for errors.Is(err, confdir.ErrLocked) {
					_, _, err = s.Add(dir, startPort, firstRead)
				}
				if err != nil {
					t.Error(err)
				}
			})
		}
	}
	wg.Wait()
	list, err := storeIn(t, config).List() // which leaves out the second of two on one port
	if err != nil || len(list) != 12 {
		t.Errorf("%d vaults are listed after 12 were added at once, %v", len(list), err)
	}
}

func TestTouchMovesAVaultUpAndNamesIt(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	s := storeIn(t, config)
	a, b := mustAdd(t, s, folder(t, "a")), mustAdd(t, s, folder(t, "b"))
	for _, tt := range []struct {
		name    string
		after   time.Duration
		written bool
		want    []string
	}{
		{"", 59 * time.Second, false, []string{"a 8800", "b 8801"}},
		{"b", 59 * time.Second, false, []string{"a 8800", "b 8801"}},
		{"", 2 * time.Minute, true, []string{"b 8801", "a 8800"}},
		{" A better\n\x07name\xff ", 2 * time.Minute, true, []string{"A better name\ufffd 8801", "a 8800"}},
		{strings.Repeat("n", maxNameBytes-1) + " and more", 2 * time.Minute, true, []string{strings.Repeat("n", maxNameBytes-1) + " 8801", "a 8800"}},
	} {
		if written, err := s.Touch(b.ID, tt.name, firstRead.Add(tt.after)); err != nil || written != tt.written {
			t.Errorf("Touch with the name %q after %v = %t, %v; want %t", tt.name, tt.after, written, err, tt.written)
		}
		wantList(t, storeIn(t, config), tt.want...)
	}
	if err := s.Remove(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Touch(a.ID, "x", firstRead); !errors.Is(err, ErrUnknown) {
		t.Errorf("Touch of a vault that was removed = %v, want ErrUnknown", err)
	}
	if err := s.Remove(a.ID); !errors.Is(err, ErrUnknown) {
		t.Errorf("Remove of a vault that was removed = %v, want ErrUnknown", err)
	}
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].ID != b.ID {
		t.Errorf("after a was removed the list is %+v, %v", list, err)
	}
}

func TestATouchThatFailedIsMadeAgain(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a directory's mode does not stop this user")
	}
	s := storeIn(t, t.TempDir())
	e := mustAdd(t, s, folder(t, "a"))
	if err := os.Chmod(s.dir.Path(), 0o500); err != nil { // #nosec G302 -- the test's own temporary directory
		t.Fatal(err)
	}
	_, err := s.Touch(e.ID, "", firstRead.Add(time.Hour))
	if chmodErr := os.Chmod(s.dir.Path(), 0o700); chmodErr != nil { // #nosec G302 -- the test's own temporary directory, writable again
		t.Fatal(chmodErr)
	}
	if err == nil {
		t.Error("Touch into a directory that cannot be written = nil, want an error")
	}
	if written, err := s.Touch(e.ID, "", firstRead.Add(time.Hour+time.Second)); err != nil || !written {
		t.Errorf("Touch after one that failed = %t, %v; want it written now", written, err)
	}
}

func TestAFolderWhateverItsNameIsInTheListWhenItIsReadBack(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not keep these names")
	}
	for name, want := range map[string]string{" My\t Notes ": "My Notes 8800", "  ": `" " 8800`} {
		s := storeIn(t, t.TempDir())
		mustAdd(t, s, folder(t, name))
		wantList(t, s, want)
	}
}

func TestSetPortMovesAVaultButNotOntoAnothersPort(t *testing.T) {
	t.Parallel()
	s := storeIn(t, t.TempDir())
	mustAdd(t, s, folder(t, "a"))
	b := mustAdd(t, s, folder(t, "b"))
	if err := s.SetPort(b.ID, 9100); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		id   string
		port int
		want error
	}{{b.ID, 8800, ErrPortTaken}, {confdir.VaultID("/never/seen"), 9101, ErrUnknown}, {b.ID, MinPort - 1, ErrStartPort}} {
		if err := s.SetPort(tt.id, tt.port); !errors.Is(err, tt.want) {
			t.Errorf("SetPort(%q, %d) = %v, want %v", tt.id, tt.port, err, tt.want)
		}
	}
	wantList(t, s, "a 8800", "b 9100")
}

// TestAnEntryThatCannotBeUsedIsLeftOutAndMovesNoOther: the list as it was is
// kept beside the one the next change writes.
func TestAnEntryThatCannotBeUsedIsLeftOutAndMovesNoOther(t *testing.T) {
	t.Parallel()
	good := entry("/v/good", 8801)
	for name, bad := range map[string]string{
		"another vault's id":       strings.Replace(entry("/v/bad", 8803), confdir.VaultID("/v/bad"), confdir.VaultID("/v/marked"), 1),
		"another vault's port":     entry("/v/bad", 8801),
		"the same vault again":     entry("/v/good", 8803),
		"a port of the system's":   entry("/v/bad", MinPort-1),
		"the top of a filesystem":  entry("/", 8803),
		"a field it does not have": strings.Replace(entry("/v/bad", 8803), "{", `{"extra":1,`, 1),
		"null":                     "null",
	} {
		if runtime.GOOS == "windows" && name == "another vault's id" {
			continue // the path has a drive there
		}
		var said []string
		s := storeIn(t, t.TempDir())
		s.say = func(line string) { said = append(said, line) }
		whole := listOf(good, bad)
		writeFile(t, s, listFile, whole)
		wantList(t, s, "good 8801")
		wantList(t, s, "good 8801") // and says so once
		if len(said) != 1 {
			t.Errorf("%s: said %q, want one line", name, said)
		}
		mustAdd(t, s, folder(t, "new"))
		wantList(t, s, "good 8801", "new 8800")
		if kept, err := os.ReadFile(s.dir.Join(damagedFile)); err != nil || string(kept) != whole {
			t.Errorf("%s: the list as it was is kept as %q, %v", name, kept, err)
		}
		if len(said) != 2 || !strings.Contains(said[1], s.dir.Join(damagedFile)) {
			t.Errorf("%s: said %q, want a second line that names the file it is kept as", name, said)
		}
	}
}

func TestADamagedListIsKeptAndANewOneStarted(t *testing.T) {
	t.Parallel()
	s := storeIn(t, t.TempDir())
	damaged := func(n int) string {
		switch n {
		case 1:
			return `{"version":2,"vaults":[]}`
		case 2:
			return strings.Repeat("x", maxListBytes+1)
		default:
			return fmt.Sprintf("not a list, number %d", n)
		}
	}
	for n := 1; n <= damagedCopies+1; n++ {
		writeFile(t, s, listFile, damaged(n))
		if _, err := s.List(); !errors.Is(err, ErrDamaged) {
			t.Fatalf("List of damaged list %d = %v, want ErrDamaged", n, err)
		}
		if _, err := s.Touch("an id", "x", firstRead); !errors.Is(err, ErrUnknown) {
			t.Fatal(err)
		}
		if kept, err := os.ReadFile(s.dir.Join(listFile)); err != nil || string(kept) != damaged(n) {
			t.Fatalf("a read or a change that changed nothing moved the damaged list, %v", err)
		}
		mustAdd(t, s, folder(t, "a"))
		wantList(t, s, "a 8800")
	}
	names, err := filepath.Glob(s.dir.Join("vaults.damaged*.json"))
	if err != nil || len(names) != damagedCopies {
		t.Errorf("%d damaged lists are kept, %v; want %d", len(names), err, damagedCopies)
	}
	for n := 1; n <= damagedCopies; n++ {
		want := damaged(n)
		if n == damagedCopies { // once every name is taken the last is replaced
			want = damaged(n + 1)
		}
		if kept, readErr := os.ReadFile(s.dir.Join(damagedName(n))); readErr != nil || string(kept) != want {
			t.Errorf("damaged list %d is kept as %.30q, %v; want %.30q", n, kept, readErr, want)
		}
	}
}

// TestAVaultThatWouldMakeTheListTooLongToReadIsRefused: the next read would
// call the list damaged and every vault would be gone from it.
func TestAVaultThatWouldMakeTheListTooLongToReadIsRefused(t *testing.T) {
	t.Parallel()
	s := storeIn(t, t.TempDir())
	var list []string
	for i := range 300 {
		list = append(list, entry(fmt.Sprintf("/v/%s/%d", strings.Repeat("n", 3300), i), 9000+i))
	}
	writeFile(t, s, listFile, listOf(list...))
	var err error
	for i := 0; err == nil && i < 100; i++ {
		root := t.TempDir()
		for range 15 {
			root = filepath.Join(root, strings.Repeat("d", 200))
		}
		if mkdirErr := os.MkdirAll(root, 0o700); mkdirErr != nil {
			t.Skipf("no path this long here: %v", mkdirErr)
		}
		_, _, err = s.Add(root, startPort, firstRead)
	}
	if !errors.Is(err, ErrFull) {
		t.Errorf("Add past the length a read takes = %v, want ErrFull", err)
	}
	if kept, listErr := s.List(); listErr != nil || len(kept) < 300 {
		t.Errorf("after the refusal the list reads %d vaults, %v", len(kept), listErr)
	}
}

func TestChangedSaysWhetherAnotherWroteTheList(t *testing.T) {
	t.Parallel()
	s := storeIn(t, t.TempDir())
	want := func(when string, changed bool) {
		t.Helper()
		if got, err := s.Changed(); err != nil || got != changed {
			t.Errorf("Changed %s = %t, %v; want %t", when, got, err, changed)
		}
	}
	want("with no list", false)
	mustAdd(t, s, folder(t, "a"))
	want("after this process's own change", false)
	writeFile(t, s, listFile, "not a list at all")
	want("after another wrote it", true)
	if _, err := s.List(); !errors.Is(err, ErrDamaged) {
		t.Fatal(err)
	}
	want("once it was read", false)
}
