package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/vaults"
)

const (
	portsPerTest = 40
	firstPort    = 20000
	// The blocks end at 32000, below the ports a system hands the client's end
	// of a connection.
	blocks = 300
)

// nextBlock starts from the process's id, because several runs of these tests
// share a machine.
var nextBlock = func() *atomic.Int32 {
	var first atomic.Int32
	first.Store(int32(os.Getpid() % blocks)) // #nosec G115 -- a number below blocks
	return &first
}()

// someFreePort is a starting port whose block of ports above it is this
// test's alone: the vaults a test adds take them, and the list probes them by
// binding. A block is claimed by holding its last port, which every run on the
// machine sees.
func someFreePort(t *testing.T) int {
	t.Helper()
	free := func(port int) bool {
		for offset := range portsPerTest - 1 {
			if !portFree(t.Context(), port+offset) {
				return false
			}
		}
		return true
	}
	for range blocks {
		port := firstPort + portsPerTest*(int(nextBlock.Add(1))%blocks)
		claim, err := listenLoopback(t.Context(), strconv.Itoa(port+portsPerTest-1))
		if err != nil {
			continue
		}
		t.Cleanup(func() { _ = claim.Close() }) //nolint:errcheck // the port is released either way
		if free(port) {
			return port
		}
	}
	t.Fatal("no block of ports is free for this test")
	return 0
}

// hold is another program on the port.
func hold(t *testing.T, port int) {
	t.Helper()
	listener, err := listenLoopback(t.Context(), strconv.Itoa(port))
	if err != nil {
		t.Fatalf("hold port %d: %v", port, err)
	}
	t.Cleanup(func() { _ = listener.Close() }) //nolint:errcheck // the port is released either way
}

func newVaultFolder(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "Maps/study.md", "# Study\n")
	return root
}

func listOf(t *testing.T, configDir string) *vaults.Store {
	t.Helper()
	store, err := vaults.Open(confdir.At(configDir), func(port int) bool { return portFree(t.Context(), port) }, nil)
	if err != nil {
		t.Fatalf("open the list: %v", err)
	}
	return store
}

func addVault(t *testing.T, configDir, root string, start int) vaults.Entry {
	t.Helper()
	entry, _, err := listOf(t, configDir).Add(root, start, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return entry
}

// listed is what the list says of a folder now.
func listed(t *testing.T, configDir, root string) vaults.Entry {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	list, err := listOf(t, configDir).List()
	if err != nil {
		t.Fatal(err)
	}
	for i := range list {
		if list[i].Path == resolved {
			return list[i]
		}
	}
	t.Fatalf("%s is not in the list %+v", resolved, list)
	return vaults.Entry{}
}

func assertListLength(t *testing.T, configDir string, want int) {
	t.Helper()
	if list, err := listOf(t, configDir).List(); err != nil || len(list) != want {
		t.Errorf("the list holds %+v, %v; want %d vaults", list, err, want)
	}
}

// running is a yomihon serving a list of vaults inside this process.
type running struct {
	host    *host
	out     *lockedBuffer
	log     *lockedBuffer
	cancel  context.CancelFunc
	done    chan error
	stopped sync.Once
	result  error
}

func startRunning(t *testing.T, configDir, root string, port int) *running {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	logged := new(lockedBuffer)
	r := &running{
		host:   newHost(slog.New(slog.NewTextHandler(logged, nil)), confdir.At(configDir), listOf(t, configDir)),
		out:    new(lockedBuffer),
		log:    logged,
		cancel: cancel,
		done:   make(chan error, 1),
	}
	r.host.wait = 300 * time.Millisecond
	cfg := &config{root: root, port: strconv.Itoa(port), configDir: confdir.At(configDir)}
	go func() { r.done <- r.host.serveListed(ctx, func() {}, cfg, r.out) }()
	t.Cleanup(func() {
		_ = r.stop(t) //nolint:errcheck // a test that cares about the result stopped it itself
		if t.Failed() {
			t.Logf("the host's log:\n%s", logged.String())
		}
	})
	return r
}

var printedAddress = regexp.MustCompile(`http://\S+:\d+/`)

func (r *running) address(t *testing.T) string {
	t.Helper()
	eventually(t, "the address to be printed", func() bool {
		select {
		case err := <-r.done:
			r.stopped.Do(func() { r.result = err })
			t.Fatalf("the host ended before it printed an address: %v", err)
		default:
		}
		return printedAddress.MatchString(r.out.String())
	})
	return printedAddress.FindString(r.out.String())
}

func (r *running) stop(t *testing.T) error {
	t.Helper()
	r.stopped.Do(func() {
		r.cancel()
		select {
		case r.result = <-r.done:
		case <-time.After(30 * time.Second):
			t.Error("the host did not stop")
		}
	})
	return r.result
}

// wasRead says whether the running yomihon has read a vault.
func (r *running) wasRead(entry *vaults.Entry) bool {
	m := r.host.find(entry.ID)
	return m != nil && m.site.Load() != nil
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// ask sends one request to an address, following no redirect. A nil change is
// a client that says nothing about itself.
func ask(t *testing.T, address string, change func(*http.Request)) (status int, body string, header http.Header) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(req)
	}
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", address, err)
	}
	data, err := io.ReadAll(resp.Body)
	if err = errors.Join(err, resp.Body.Close()); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(data), resp.Header
}

func navigates(r *http.Request) {
	r.Header.Set("Sec-Fetch-Site", "same-site")
	r.Header.Set("Sec-Fetch-Dest", "document")
	r.Header.Set("Sec-Fetch-Mode", "navigate")
}

func waitForPage(t *testing.T, address string) {
	t.Helper()
	eventually(t, address+" to answer with its own page", func() bool {
		status, body, _ := ask(t, address, nil)
		return status == http.StatusOK && !strings.Contains(body, "data-scanning")
	})
}

func TestEveryListedVaultIsServedOnALoopbackPortOfItsOwn(t *testing.T) {
	t.Parallel()
	configDir, start := t.TempDir(), someFreePort(t)
	a, b, c, late := newVaultFolder(t), newVaultFolder(t), newVaultFolder(t), newVaultFolder(t)
	first := addVault(t, configDir, a, start)
	addVault(t, configDir, b, start)
	r := startRunning(t, configDir, c, start)
	printed := r.address(t)
	if first.Port != start {
		t.Errorf("the first vault is on %d, want the starting port, %d", first.Port, start)
	}
	typed := listed(t, configDir, c)
	if printed != addressOf(typed.Port) {
		t.Errorf("printed %s, want the address of the folder just given, %s", printed, addressOf(typed.Port))
	}
	eventually(t, "the folder just given to be read", func() bool { return r.wasRead(&typed) })

	added := addVault(t, configDir, late, 1024)
	eventually(t, "a vault added from the command line to be served", func() bool { return r.host.find(added.ID) != nil })
	ports := map[int]bool{}
	for _, root := range []string{a, b, c, late} {
		entry := listed(t, configDir, root)
		m := r.host.find(entry.ID)
		if m == nil {
			t.Fatalf("%s is listed and not served", root)
		}
		tcp, ok := m.listener.Addr().(*net.TCPAddr)
		if !ok || !tcp.IP.Equal(net.IPv4(127, 0, 0, 1)) || tcp.Port != entry.Port || ports[entry.Port] {
			t.Errorf("%s is served on %v, want 127.0.0.1 and port %d for it alone", root, m.listener.Addr(), entry.Port)
		}
		ports[entry.Port] = true
	}

	other := listed(t, configDir, b)
	ask(t, addressOf(other.Port), func(r *http.Request) { r.Header.Set("Sec-Fetch-Dest", "image") })
	if r.wasRead(&other) {
		t.Error("a listed vault was read before anybody opened its page")
	}
	ask(t, addressOf(other.Port), navigates)
	eventually(t, "a listed vault to be read once its page is opened", func() bool { return r.wasRead(&other) })
}

func TestARemovedVaultIsServedUntilExitAndKeepsItsPortWhenAddedAgain(t *testing.T) {
	t.Parallel()
	configDir, start := t.TempDir(), someFreePort(t)
	second := newVaultFolder(t)
	r := startRunning(t, configDir, newVaultFolder(t), start)
	r.address(t)
	entry := addVault(t, configDir, second, start)
	eventually(t, "the second vault to be served", func() bool { return r.host.find(entry.ID) != nil })
	if err := listOf(t, configDir).Remove(entry.ID); err != nil {
		t.Fatal(err)
	}
	assertListLength(t, configDir, 1)
	time.Sleep(2 * pollEvery)
	if portFree(t.Context(), entry.Port) {
		t.Fatal("the removed vault stopped being served; it is until the process ends")
	}
	addVault(t, configDir, second, start)
	eventually(t, "the list to say the vault is where it is served", func() bool { return listed(t, configDir, second).Port == entry.Port })
}

// giveTo is another yomihon started with a folder, which ends by itself: it
// hands the folder over or refuses.
func giveTo(t *testing.T, configDir, root string, port int, portSet bool, wait time.Duration) (printed string, err error) {
	t.Helper()
	h := newHost(slog.New(slog.DiscardHandler), confdir.At(configDir), listOf(t, configDir))
	h.wait = wait
	var out lockedBuffer
	cfg := &config{root: root, port: strconv.Itoa(port), portSet: portSet, configDir: confdir.At(configDir)}
	err = h.serveListed(t.Context(), func() {}, cfg, &out)
	return strings.TrimSpace(out.String()), err
}

func TestASecondYomihonGivesItsFolderToTheRunningOne(t *testing.T) {
	t.Parallel()
	configDir, start := t.TempDir(), someFreePort(t)
	r := startRunning(t, configDir, newVaultFolder(t), start)
	r.address(t)
	for _, portSet := range []bool{false, true} {
		folder := newVaultFolder(t)
		typed := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(folder, typed); err != nil {
			typed = folder
		}
		printed, err := giveTo(t, configDir, typed, start, portSet, handOffWait)
		if err != nil {
			t.Fatalf("the port named = %t: %v", portSet, err)
		}
		entry := listed(t, configDir, folder)
		if printed != addressOf(entry.Port) {
			t.Fatalf("the second yomihon printed %q, want the address the running one serves the folder on, %s", printed, addressOf(entry.Port))
		}
		// The port can be listening just before the host registers the mount.
		// A reader following the printed address immediately must get its page.
		if status, _, _ := ask(t, printed, navigates); status != http.StatusOK || r.host.find(entry.ID) == nil {
			t.Errorf("the running host did not serve the handed-over folder at %s (status %d)", printed, status)
		}
	}
}

func TestHandOffIgnoresAnotherPortCheck(t *testing.T) {
	t.Parallel()
	configDir := t.TempDir()
	entry := addVault(t, configDir, newVaultFolder(t), someFreePort(t))
	h := newHost(slog.New(slog.DiscardHandler), confdir.At(configDir), listOf(t, configDir))

	// Another invocation checking this same folder holds its port only
	// briefly. No server takes the folder.
	probe, err := listenLoopback(t.Context(), strconv.Itoa(entry.Port))
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		var out lockedBuffer
		done := make(chan error, 1)
		go func() { done <- h.handOff(t.Context(), entry.ID, &out) }()
		synctest.Wait()
		if err := probe.Close(); err != nil {
			t.Error(err)
		}
		if err := <-done; !errors.Is(err, errNotTaken) || out.String() != "" {
			t.Errorf("hand-off printed %q, %v; want no address and errNotTaken", out.String(), err)
		}
	})
}

func TestAHandOffNothingTakesSaysWhichFileToRemoveAndChangesNoList(t *testing.T) {
	t.Parallel()
	for _, known := range []int{0, 1} {
		configDir, squatted, folder := t.TempDir(), someFreePort(t), newVaultFolder(t)
		hold(t, squatted)
		if known == 1 {
			addVault(t, configDir, folder, someFreePort(t))
		}
		store := listOf(t, configDir)
		if err := store.WriteInstance(vaults.Instance{PID: os.Getpid(), Port: squatted, Started: time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
		printed, err := giveTo(t, configDir, folder, someFreePort(t), false, 300*time.Millisecond)
		if fault := operatorFault(err); fault == nil || !strings.Contains(fault.Error(), store.InstanceFile()) || !strings.Contains(fault.Error(), strconv.Itoa(squatted)) || printed != "" {
			t.Errorf("printed %q, %v; want no address and a refusal naming %s and port %d", printed, err, store.InstanceFile(), squatted)
		}
		assertListLength(t, configDir, known)
	}
}

// TestAStartThatCannotHaveItsPortIsRefused walks each port a start can be
// refused, and holds the list to what it was.
func TestAStartThatCannotHaveItsPortIsRefused(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		// prepare answers the folder and the port to start with, and what the
		// refusal has to say.
		prepare func(t *testing.T, configDir string) (root string, port int, want []string)
		listed  int
	}{
		{"named for another yomihon than the running one", func(t *testing.T, configDir string) (string, int, []string) {
			t.Helper()
			start := someFreePort(t)
			startRunning(t, configDir, newVaultFolder(t), start).address(t)
			return newVaultFolder(t), someFreePort(t), []string{"YOMIHON_PORT", strconv.Itoa(start)}
		}, 1},
		{"one of the system's", func(t *testing.T, _ string) (string, int, []string) {
			t.Helper()
			return newVaultFolder(t), 80, []string{"YOMIHON_PORT 80"}
		}, 0},
		{"held by another program", func(t *testing.T, _ string) (string, int, []string) {
			t.Helper()
			port := someFreePort(t)
			hold(t, port)
			return newVaultFolder(t), port, []string{"YOMIHON_PORT"}
		}, 0},
		{"the folder's own, held by another program", func(t *testing.T, configDir string) (string, int, []string) {
			t.Helper()
			root, port := newVaultFolder(t), someFreePort(t)
			addVault(t, configDir, root, port)
			hold(t, port)
			return root, someFreePort(t), []string{strconv.Itoa(port), "yomihon vaults remove"}
		}, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			configDir := t.TempDir()
			root, port, want := tt.prepare(t, configDir)
			_, err := giveTo(t, configDir, root, port, true, 100*time.Millisecond)
			fault := operatorFault(err)
			if fault == nil {
				t.Fatalf("the start = %v, want a refusal the reader can correct", err)
			}
			for _, part := range want {
				if !strings.Contains(fault.Error(), part) {
					t.Errorf("the refusal %q does not say %q", fault, part)
				}
			}
			assertListLength(t, configDir, tt.listed)
		})
	}
}

func TestAFolderJustAddedWhosePortIsHeldIsNotKeptInTheList(t *testing.T) {
	t.Parallel()
	configDir, start, folder := t.TempDir(), someFreePort(t), newVaultFolder(t)
	addVault(t, configDir, newVaultFolder(t), start)
	hold(t, start+1)
	// The probe sees every port free, as it did when the port was taken after
	// the look at it.
	store, err := vaults.Open(confdir.At(configDir), func(int) bool { return true }, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := newHost(slog.New(slog.DiscardHandler), confdir.At(configDir), store)
	cfg := &config{root: folder, port: strconv.Itoa(start), configDir: confdir.At(configDir)}
	if err = h.serveListed(t.Context(), func() {}, cfg, io.Discard); operatorFault(err) == nil {
		t.Fatalf("the start = %v, want a refusal the reader can correct", err)
	}
	assertListLength(t, configDir, 1)
	startRunning(t, configDir, folder, start).address(t)
	if again := listed(t, configDir, folder); again.Port == start+1 {
		t.Errorf("the folder was given port %d again, which something holds", again.Port)
	}
}

func TestAVaultWhosePortSomethingElseTookStaysOnItAndTheOthersAreServed(t *testing.T) {
	t.Parallel()
	configDir, start := t.TempDir(), someFreePort(t)
	squatted := addVault(t, configDir, newVaultFolder(t), start)
	hold(t, squatted.Port)
	r := startRunning(t, configDir, newVaultFolder(t), start+10)
	r.address(t)
	if r.host.find(squatted.ID) != nil {
		t.Error("the vault is served though something else holds its port")
	}
	if kept := listed(t, configDir, squatted.Path); kept.Port != squatted.Port {
		t.Errorf("the vault was moved from %d to %d", squatted.Port, kept.Port)
	}
}

func TestTheStartingPortSendsABrowserToAVaultListedOnAnotherPort(t *testing.T) {
	t.Parallel()
	configDir, folder := t.TempDir(), newVaultFolder(t)
	was, start := addVault(t, configDir, folder, someFreePort(t)), someFreePort(t)
	r := startRunning(t, configDir, folder, start)
	if got, want := r.address(t), addressOf(was.Port); got != want {
		t.Fatalf("the vault is at %s, want the port the list gave it, %s", got, want)
	}
	if status, _, header := ask(t, addressOf(start), nil); status != http.StatusTemporaryRedirect || header.Get("Location") != addressOf(was.Port) {
		t.Errorf("the starting port answered %d to %q, want a redirect to %s", status, header.Get("Location"), addressOf(was.Port))
	}
	if status, _, header := ask(t, addressOf(start), func(r *http.Request) { r.Host = "evil.example" }); status != http.StatusForbidden || header.Get("Location") != "" {
		t.Errorf("a request for another host name = %d, sent to %q; want 403", status, header.Get("Location"))
	}
}

func TestAVaultWhoseFolderIsPutBackIsReadAgainWithoutRestarting(t *testing.T) {
	t.Parallel()
	configDir, start, gone := t.TempDir(), someFreePort(t), newVaultFolder(t)
	entry := addVault(t, configDir, gone, start)
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	r := startRunning(t, configDir, newVaultFolder(t), start)
	r.address(t)
	eventually(t, "the vault that is gone to say it cannot be read", func() bool {
		status, body, _ := ask(t, addressOf(entry.Port), nil)
		return status == http.StatusServiceUnavailable && strings.Contains(body, `data-nothing="unreadable"`)
	})
	writeFile(t, gone, "Back.md", "# Back\n")
	waitForPage(t, addressOf(entry.Port))
	if err := r.stop(t); err != nil {
		t.Errorf("the host stopped with %v", err)
	}
}

// readLongAgo rewrites the list as though its one vault was last read in 2020.
func readLongAgo(t *testing.T, configDir string, entry *vaults.Entry) time.Time {
	t.Helper()
	long := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	past := *entry
	past.LastRead = long
	data, err := json.Marshal(map[string]any{"version": 1, "vaults": []vaults.Entry{past}})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, configDir, "yomihon/vaults.json", string(data))
	return long
}

func TestOnlyARequestForThisMachineReadsAVaultAndRecordsThat(t *testing.T) {
	t.Parallel()
	configDir, start, folder := t.TempDir(), someFreePort(t), newVaultFolder(t)
	entry := addVault(t, configDir, folder, start+5)
	long := readLongAgo(t, configDir, &entry)
	r := startRunning(t, configDir, newVaultFolder(t), start)
	r.address(t)
	status, _, _ := ask(t, addressOf(entry.Port), func(r *http.Request) {
		navigates(r)
		r.Host = "rebind.example:" + strconv.Itoa(entry.Port)
	})
	time.Sleep(500 * time.Millisecond) // a record, if one were made, is made at once and in the background
	if got := listed(t, configDir, folder).LastRead; status != http.StatusForbidden || r.wasRead(&entry) || !got.Equal(long) {
		t.Fatalf("a request for another host name = %d, read the vault = %t, recorded %v; want 403, no read and no record", status, r.wasRead(&entry), got)
	}
	ask(t, addressOf(entry.Port), navigates)
	eventually(t, "a request for this machine to be recorded", func() bool { return listed(t, configDir, folder).LastRead.After(long) })
}

func TestStoppingWaitsForTheRecordOfARead(t *testing.T) {
	t.Parallel()
	configDir, start, folder := t.TempDir(), someFreePort(t), newVaultFolder(t)
	entry := addVault(t, configDir, folder, start+5)
	long := readLongAgo(t, configDir, &entry)
	r := startRunning(t, configDir, newVaultFolder(t), start)
	r.address(t)
	home, err := confdir.Home(confdir.At(configDir))
	if err != nil {
		t.Fatal(err)
	}
	holding, held, free := make(chan struct{}), make(chan error, 1), make(chan struct{})
	go func() {
		held <- confdir.Exclusive(home, "vaults.lock", func() error {
			close(holding)
			<-free
			return nil
		})
	}()
	<-holding
	letGo := sync.OnceFunc(func() {
		close(free)
		if lockErr := <-held; lockErr != nil {
			t.Error(lockErr)
		}
	})
	t.Cleanup(letGo)
	ask(t, addressOf(entry.Port), navigates)
	stopped := make(chan error, 1)
	go func() { stopped <- r.stop(t) }()
	select {
	case err = <-stopped:
		t.Fatalf("the host ended, %v, with the record of a read still waiting to be written", err)
	case <-time.After(300 * time.Millisecond):
	}
	letGo()
	if err = <-stopped; err != nil {
		t.Fatal(err)
	}
	if got := listed(t, configDir, folder).LastRead; !got.After(long) {
		t.Errorf("the record was not written before the host ended: last read is %v", got)
	}
}

// TestAFolderIsReadWhenTheListCannotBeWritten blocks the whole configuration
// directory, then only the list's lock.
func TestAFolderIsReadWhenTheListCannotBeWritten(t *testing.T) {
	t.Parallel()
	configDir, start := t.TempDir(), someFreePort(t)
	writeFile(t, configDir, "yomihon", "")
	r := startRunning(t, configDir, newVaultFolder(t), start)
	if got := r.address(t); got != addressOf(start) {
		t.Errorf("a folder that cannot be listed is at %s, want the port asked for", got)
	}
	waitForPage(t, addressOf(start))
	if !strings.Contains(r.log.String(), "level=WARN") {
		t.Error("nothing says that the folder is not in the list")
	}

	configDir, start = t.TempDir(), someFreePort(t)
	other, folder := newVaultFolder(t), newVaultFolder(t)
	addVault(t, configDir, other, start)
	entry := addVault(t, configDir, folder, start)
	lock := filepath.Join(configDir, "yomihon", "vaults.lock")
	if err := errors.Join(os.Remove(lock), os.Mkdir(lock, 0o700)); err != nil {
		t.Fatal(err)
	}
	r = startRunning(t, configDir, folder, start)
	if got := r.address(t); got != addressOf(entry.Port) {
		t.Errorf("a listed folder is at %s, want where the list has it, %s", got, addressOf(entry.Port))
	}
	if r.host.find(listed(t, configDir, other).ID) == nil {
		t.Error("the other listed vault is not served")
	}
}

// TestTheBinaryServesAListOfVaults runs the built program: one yomihon serves
// two folders, the second handed to it by another run, until it is interrupted.
func TestTheBinaryServesAListOfVaults(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("a process on Windows cannot be sent an interrupt")
	}
	binary := buildYomihonBinary(t)
	start := someFreePort(t)
	env := append(isolatedUserEnv(t.TempDir()), "YOMIHON_PORT="+strconv.Itoa(start))
	first, second := newVaultFolder(t), newVaultFolder(t)

	server, address, exited := startYomihonBinary(t, binary, env, first)
	if address != addressOf(start) {
		t.Fatalf("the first folder is at %s, want the starting port, %s", address, addressOf(start))
	}
	exit, out, errOut := runYomihonBinary(t, binary, []string{second}, env)
	handed := strings.TrimSpace(out)
	if exit != 0 || !printedAddress.MatchString(handed) || handed == address {
		t.Fatalf("the second yomihon = exit %d, stdout %q, stderr %q; want 0 and an address of its own", exit, out, errOut)
	}
	list := func() string {
		_, stdout, _ := runYomihonBinary(t, binary, []string{"vaults", "--format", "json"}, env)
		return stdout
	}
	if out = list(); !strings.Contains(out, address) || !strings.Contains(out, handed) {
		t.Errorf("yomihon vaults lists %s, want %s and %s", out, address, handed)
	}
	waitForPage(t, address)
	if exit, _, errOut = runYomihonBinary(t, binary, []string{"vaults", "remove", second}, env); exit != 0 || !strings.Contains(errOut, stillServed) {
		t.Fatalf("yomihon vaults remove = exit %d, %q; want it to say that the vault is still served", exit, errOut)
	}
	waitForPage(t, handed)

	if err := server.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if err := <-exited; err != nil {
		t.Errorf("an interrupted yomihon ended with %v, want a clean exit", err)
	}
	for _, port := range []string{address, handed} {
		conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(t.Context(), "tcp", strings.TrimSuffix(strings.TrimPrefix(port, "http://"), "/"))
		if err == nil {
			_ = conn.Close() //nolint:errcheck // it should not have opened
			t.Errorf("%s still answers after yomihon stopped", port)
		}
	}
	if out = list(); !strings.Contains(out, address) || strings.Contains(out, handed) {
		t.Errorf("after stopping, yomihon vaults lists %s, want the one vault left", out)
	}
	if exit, out, _ = runYomihonBinary(t, binary, []string{"vaults", "remove", first}, env); exit != 0 || strings.Contains(out, stillServed) {
		t.Errorf("a removal after yomihon stopped = exit %d, %q; want nothing said of a running one", exit, out)
	}
}
