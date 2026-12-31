package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/wording"
)

type fakeCount struct {
	done, total int
	folder      string
}

func (f fakeCount) Files() (done, total int) { return f.done, f.total }
func (f fakeCount) Folder() string           { return f.folder }

// waitingFront is what a vault's address serves before the vault is read.
func waitingFront(count fakeCount, grace time.Duration) *startup {
	return newStartup("notes<img>", "/home/reader/notes", count, grace, slog.New(slog.DiscardHandler))
}

func TestListeningTakesLoopbackAndNamesTheSettingThatMovesAHeldPort(t *testing.T) {
	t.Parallel()
	listener, err := listenLoopback(t.Context(), "0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() }) //nolint:errcheck // the port is released either way
	host, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil || host != "127.0.0.1" {
		t.Errorf("the listener is bound to %q, %v; want 127.0.0.1 and nothing else", host, err)
	}
	_, err = listenLoopback(t.Context(), port)
	if refused, ok := errors.AsType[*listenError](err); !ok || !strings.Contains(refused.Error(), "YOMIHON_PORT") || !errors.Is(err, syscall.EADDRINUSE) {
		t.Errorf("a port already held gives %v, want a refusal naming YOMIHON_PORT and keeping its cause", err)
	}
}

// heldWriter keeps the address from being printed until it is let go.
type heldWriter struct {
	printed *lockedBuffer
	reached chan struct{}
	release chan struct{}
}

func (w heldWriter) Write(p []byte) (int, error) {
	close(w.reached)
	<-w.release
	return w.printed.Write(p)
}

func TestServingGivesTheAddressBeforeTheVaultIsRead(t *testing.T) {
	t.Parallel()
	for _, listed := range []bool{false, true} {
		t.Run(fmt.Sprintf("in the list of vaults %t", listed), func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeFile(t, root, "Note.md", "# Note\n")
			cfg := &config{root: root, port: "0", configDir: confdir.At(t.TempDir())}
			if listed {
				cfg.port, cfg.portSet = strconv.Itoa(someFreePort(t)), true
			}
			var logged lockedBuffer
			out := heldWriter{printed: new(lockedBuffer), reached: make(chan struct{}), release: make(chan struct{})}
			letGo := sync.OnceFunc(func() { close(out.release) })
			defer letGo()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			served := make(chan error, 1)
			go func() { served <- serveVault(ctx, func() {}, slog.New(slog.NewTextHandler(&logged, nil)), cfg, out) }()
			<-out.reached
			time.Sleep(300 * time.Millisecond)
			if strings.Contains(logged.String(), "vault snapshot built") {
				t.Fatal("the vault was read before its address was printed")
			}
			letGo()
			eventually(t, "the vault to be read", func() bool { return strings.Contains(logged.String(), "vault snapshot built") })
			cancel()
			if err := <-served; err != nil {
				t.Fatal(err)
			}
			if got := out.printed.String(); !regexp.MustCompile(`^http://127\.0\.0\.1:\d+/\n$`).MatchString(got) {
				t.Errorf("serving printed %q, want one address to open", got)
			}
		})
	}
}

func TestAVaultStillBeingReadAnswersThatItIs(t *testing.T) {
	t.Parallel()
	front := waitingFront(fakeCount{done: 1204, total: 2413, folder: "courses/system-design"}, 0)
	page := serve(front, siteRequest(t, http.MethodGet, "/notes/anything.md", http.NoBody))
	if page.Code != http.StatusServiceUnavailable || page.Header().Get("Retry-After") == "" || page.Header().Get("Content-Security-Policy") == "" {
		t.Errorf("a page = %d with headers %v, want 503, when to ask again and the browser policy", page.Code, page.Header())
	}
	for _, want := range []string{"data-scanning-count", "notes&lt;img&gt;", "/home/reader/notes", "1,204 / 2,413", "courses/system-design"} {
		if !strings.Contains(page.Body.String(), want) {
			t.Errorf("the page does not carry %q", want)
		}
	}
	if strings.Contains(page.Body.String(), "<img>") {
		t.Error("the folder's name reached the page as markup")
	}
	unwalked := serve(waitingFront(fakeCount{}, 0), siteRequest(t, http.MethodGet, "/", http.NoBody))
	if strings.Contains(unwalked.Body.String(), "0 / 0") {
		t.Error("the page states a count nobody has yet")
	}

	req := siteRequest(t, http.MethodGet, "/scan", http.NoBody)
	req.Header.Set("Cookie", wording.CookieName+"=en")
	if state := serve(front, req); strings.TrimSpace(state.Body.String()) != `{"done":1204,"total":2413,"text":"1,204 / 2,413 files","folder":"courses/system-design"}` {
		t.Errorf("GET /scan = %d %s", state.Code, state.Body)
	}
	if style := serve(front, siteRequest(t, http.MethodGet, "/static/app.css", http.NoBody)); style.Code != http.StatusOK {
		t.Errorf("the page's own stylesheet = %d, want 200", style.Code)
	}
	if write := serve(front, siteRequest(t, http.MethodPost, "/mark", http.NoBody)); write.Code != http.StatusServiceUnavailable {
		t.Errorf("a write = %d, want 503: nothing that would keep it is there yet", write.Code)
	}
}

func TestAPageWaitsForAShortReadAndNoLonger(t *testing.T) {
	t.Parallel()
	quick := waitingFront(fakeCount{}, 10*time.Second)
	site := siteOf(t, nil)
	go func() {
		time.Sleep(50 * time.Millisecond)
		quick.open(site)
	}()
	if page := serve(quick, siteRequest(t, http.MethodGet, "/", http.NoBody)); page.Code != http.StatusOK || strings.Contains(page.Body.String(), "data-scanning") {
		t.Errorf("a page asked for just before the read ended = %d, want the vault's own", page.Code)
	}
	if scan := serve(quick, siteRequest(t, http.MethodGet, "/scan", http.NoBody)); scan.Code != http.StatusNotFound {
		t.Errorf("GET /scan once the vault is read = %d, want 404, which tells a waiting page to reload", scan.Code)
	}

	slow := waitingFront(fakeCount{}, time.Minute)
	slow.began = time.Now().Add(-2 * time.Minute)
	asked := time.Now()
	page := serve(slow, siteRequest(t, http.MethodGet, "/", http.NoBody))
	if waited := time.Since(asked); page.Code != http.StatusServiceUnavailable || waited > 10*time.Second {
		t.Errorf("a page asked for late in a long read = %d after %v, want 503 at once", page.Code, waited)
	}
}

func TestAVaultThatCannotBeReadAnswersWithWhy(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		err  error
		want string
	}{
		{&fs.PathError{Op: "open", Path: "/x", Err: fs.ErrNotExist}, "The folder cannot be found"},
		{fmt.Errorf("open vault root: %w", fs.ErrPermission), "No permission to read it"},
		{errors.New("something else"), "The folder cannot be read"},
	} {
		front := waitingFront(fakeCount{}, 0)
		front.fail(tt.err)
		code, page := pageAt(t, front, "/notes/anything.md")
		if code != http.StatusServiceUnavailable || !strings.Contains(page, tt.want) || !strings.Contains(page, "/home/reader/notes") {
			t.Errorf("after %v = %d, want 503 saying %q and where the folder is", tt.err, code, tt.want)
		}
		if strings.Contains(page, tt.err.Error()) {
			t.Errorf("the page shows %q, which is not written for a reader", tt.err)
		}
	}
}

func TestOnlyANavigationToThePageBeginsAVaultsRead(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, site, dest, mode, purpose, host string
		begins                                bool
	}{
		{name: "a client that says nothing", begins: true},
		{name: "an address typed", site: "none", dest: "document", mode: "navigate", begins: true},
		{name: "a link from another site", site: "cross-site", dest: "document", mode: "navigate", begins: true},
		{name: "the waiting page asking how far it is", site: "same-origin", dest: "empty", mode: "cors"},
		{name: "a picture on another site", site: "cross-site", dest: "image", mode: "no-cors"},
		{name: "a frame on another vault's page", site: "same-site", dest: "iframe", mode: "navigate"},
		{name: "a prefetch", site: "cross-site", dest: "document", mode: "navigate", purpose: "prefetch"},
		{name: "a prerender", site: "same-site", dest: "document", mode: "navigate", purpose: "prefetch;prerender"},
		{name: "another host name", host: "rebind.example:9610"},
	} {
		front := waitingFront(fakeCount{}, 0)
		begun := 0
		front.whenAsked(func() { begun++ })
		req := siteRequest(t, http.MethodGet, "/", http.NoBody)
		if tt.host != "" {
			req.Host = tt.host
		}
		for name, value := range map[string]string{"Sec-Fetch-Site": tt.site, "Sec-Fetch-Dest": tt.dest, "Sec-Fetch-Mode": tt.mode, "Sec-Purpose": tt.purpose} {
			if value != "" {
				req.Header.Set(name, value)
			}
		}
		answer := serve(front, req)
		if (begun == 1) != tt.begins {
			t.Errorf("%s began %d reads, want one = %t", tt.name, begun, tt.begins)
		}
		if tt.host != "" && (answer.Code != http.StatusForbidden || strings.Contains(answer.Body.String(), "/home/reader")) {
			t.Errorf("%s = %d %s, want 403 and nothing about the vault", tt.name, answer.Code, answer.Body)
		}
	}
}

func TestAFailedReadIsBegunAgainOnlyAfterTheGap(t *testing.T) {
	t.Parallel()
	front := waitingFront(fakeCount{}, 0)
	var begun atomic.Int32
	front.whenAsked(func() { begun.Add(1) })
	ask := func() string { return serve(front, siteRequest(t, http.MethodGet, "/", http.NoBody)).Body.String() }
	ask()
	ask()
	if got := begun.Load(); got != 1 {
		t.Fatalf("two requests during one read began %d reads", got)
	}
	front.fail(fs.ErrNotExist)
	if page := ask(); begun.Load() != 1 || !strings.Contains(page, `data-nothing="unreadable"`) {
		t.Fatalf("a request just after the failure began %d reads, want the failure's page and no new one", begun.Load())
	}
	front.retryGap = 0
	if page := ask(); begun.Load() != 2 || strings.Contains(page, `data-nothing="unreadable"`) {
		t.Errorf("a request after the gap began %d reads in all, want 2 and a page that waits", begun.Load())
	}
}
