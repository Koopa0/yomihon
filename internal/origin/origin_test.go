package origin_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"syscall"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/origin"
	"github.com/koopa0/yomihon/internal/wording"
)

const sandbox = "sandbox; default-src 'none'; frame-ancestors 'self'"

// guarded is every header a handler may not weaken, as it must leave; the
// nonce, new for each response, stands as NONCE.
var guarded = map[string]string{
	"Content-Security-Policy": "default-src 'none'; base-uri 'none'; connect-src 'self'; font-src 'self'; " +
		"form-action 'self'; frame-ancestors 'none'; frame-src 'self'; img-src 'self' data:; " +
		"manifest-src 'none'; media-src 'self'; object-src 'none'; " +
		"script-src 'nonce-NONCE' 'strict-dynamic'; script-src-attr 'none'; " +
		"style-src 'self' 'unsafe-inline'; worker-src 'none'",
	"Cross-Origin-Resource-Policy": "same-origin",
	"Permissions-Policy":           "camera=(), microphone=(), geolocation=(), usb=(), serial=(), payment=(), display-capture=()",
	"Referrer-Policy":              "no-referrer",
	"X-Content-Type-Options":       "nosniff",
	"X-Dns-Prefetch-Control":       "off",
	"Vary":                         "Cookie, Accept-Language",
}

func send(t *testing.T, h http.HandlerFunc) (status int, header http.Header) {
	t.Helper()
	server := httptest.NewServer(origin.Protect(h))
	t.Cleanup(server.Close)
	r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := server.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, response.Header
}

func TestNoWayOfAnsweringLeavesWithoutTheHeaders(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		answer func(http.ResponseWriter) error
	}{
		{name: "a status", status: http.StatusNoContent, answer: func(w http.ResponseWriter) error { w.WriteHeader(http.StatusNoContent); return nil }},
		{name: "an error", status: http.StatusInternalServerError, answer: func(w http.ResponseWriter) error { http.Error(w, "failed", http.StatusInternalServerError); return nil }},
		{name: "a body", status: http.StatusOK, answer: func(w http.ResponseWriter) error { _, err := io.WriteString(w, "body"); return err }},
		{name: "nothing", status: http.StatusOK, answer: func(http.ResponseWriter) error { return nil }},
		{name: "a copy", status: http.StatusOK, answer: func(w http.ResponseWriter) error {
			fast, ok := w.(io.ReaderFrom)
			if !ok {
				return errors.New("the fast copy is hidden")
			}
			_, err := fast.ReadFrom(strings.NewReader("bytes"))
			return err
		}},
		{name: "a flush", status: http.StatusOK, answer: func(w http.ResponseWriter) error { return http.NewResponseController(w).Flush() }},
		{name: "a flush by the older name", status: http.StatusOK, answer: func(w http.ResponseWriter) error {
			older, ok := w.(http.Flusher)
			if !ok {
				return errors.New("the flush is hidden")
			}
			older.Flush()
			return nil
		}},
		{name: "early hints, then a status", status: http.StatusNoContent, answer: func(w http.ResponseWriter) error {
			w.WriteHeader(http.StatusEarlyHints)
			weaken(w)
			w.WriteHeader(http.StatusNoContent)
			return nil
		}},
		{name: "early hints, then nothing", status: http.StatusOK, answer: func(w http.ResponseWriter) error {
			w.WriteHeader(http.StatusEarlyHints)
			weaken(w)
			w.WriteHeader(http.StatusProcessing)
			weaken(w)
			return nil
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var nonce string
			status, header := send(t, func(w http.ResponseWriter, r *http.Request) {
				nonce = origin.Nonce(r.Context())
				weaken(w)
				if err := tt.answer(w); err != nil {
					t.Error(err)
				}
			})
			got := map[string]string{}
			for name := range guarded {
				got[name] = strings.Join(header.Values(name), " | ")
			}
			if nonce == "" {
				t.Fatal("no nonce was issued")
			}
			got["Content-Security-Policy"] = strings.Replace(got["Content-Security-Policy"], nonce, "NONCE", 1)
			if diff := cmp.Diff(guarded, got); diff != "" || status != tt.status {
				t.Errorf("status %d, want %d; headers (-want +got):\n%s", status, tt.status, diff)
			}
		})
	}
}

func weaken(w http.ResponseWriter) {
	for name := range guarded {
		w.Header().Set(name, "*")
	}
}

func TestEachResponseHasItsOwnNonceAndTheCallersContext(t *testing.T) {
	seen := map[string]bool{}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for range 2 {
		origin.Protect(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			seen[origin.Nonce(r.Context())] = true
			if r.Context().Err() == nil {
				t.Error("a request the reader left goes on")
			}
		})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/", http.NoBody))
	}
	if len(seen) != 2 {
		t.Errorf("two responses carry %d nonces", len(seen))
	}
}

func TestAPageMayBeKeptButAskedAboutUnlessItsRouteSaysMore(t *testing.T) {
	for set, want := range map[string]string{"": "private, no-cache", "no-store": "no-store"} {
		_, header := send(t, func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Cache-Control", set) })
		if got := header.Get("Cache-Control"); got != want {
			t.Errorf("a route saying %q leaves with Cache-Control %q, want %q", set, got, want)
		}
	}
}

type wrapped struct{ http.ResponseWriter }

func (w wrapped) Unwrap() http.ResponseWriter { return w.ResponseWriter }

type opaque struct{ http.ResponseWriter }

// A caller told true goes on to write bytes that are unsafe without the policy.
func TestAStricterPolicyIsReportedSetOnlyWhereItReachesTheReader(t *testing.T) {
	for _, tt := range []struct {
		name string
		wrap func(http.ResponseWriter) http.ResponseWriter
		want bool
	}{
		{name: "the response itself", wrap: func(w http.ResponseWriter) http.ResponseWriter { return w }, want: true},
		{name: "inside two wrappers", wrap: func(w http.ResponseWriter) http.ResponseWriter { return wrapped{wrapped{w}} }, want: true},
		{name: "inside one with no way back", wrap: func(w http.ResponseWriter) http.ResponseWriter { return opaque{w} }},
	} {
		var said bool
		_, header := send(t, func(w http.ResponseWriter, r *http.Request) {
			said = origin.SetContentSecurityPolicy(r.Context(), tt.wrap(w), sandbox)
		})
		if reached := header.Get("Content-Security-Policy") == sandbox; said != tt.want || reached != tt.want {
			t.Errorf("%s: the policy is said to be set = %v and is = %v, want %v", tt.name, said, reached, tt.want)
		}
	}
	bare := httptest.NewRecorder()
	if !origin.SetContentSecurityPolicy(t.Context(), bare, sandbox) || bare.Header().Get("Content-Security-Policy") != sandbox {
		t.Error("a response nothing rewrites does not carry the policy it was given")
	}
}

func TestOnlyThisMachineIsAnswered(t *testing.T) {
	for host, want := range map[string]bool{
		"127.0.0.1:9610": true, "127.0.0.1": true, "127.0.0.2:9610": true, "[::1]:9610": true, "[::1]": true,
		"LocalHost:9610": true, "localhost.:9610": true,
		"": false, "evil.example:9610": false, "evil.example": false, "localhost.evil.example:9610": false,
		"notlocalhost:9610": false, "127.0.0.1.evil.example": false, "192.168.8.225:9610": false, "0.0.0.0:9610": false, "[::]:9610": false,
	} {
		reached := false
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/notes/a.md", http.NoBody)
		r.Host = host
		r.Header.Set("Accept-Language", "en")
		w := httptest.NewRecorder()
		origin.LoopbackOnly(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })).ServeHTTP(w, r)
		if reached != want || (w.Code == http.StatusForbidden) == want {
			t.Errorf("Host %q reaches a page = %v with status %d, want %v", host, reached, w.Code, want)
		}
		if !want && strings.TrimSpace(w.Body.String()) != wording.ServerIsForThisMachine.In(wording.En) {
			t.Errorf("Host %q is refused with %q", host, w.Body)
		}
	}
}

func TestTheInterfaceSpeaksTheChosenLanguageElseTheBrowsers(t *testing.T) {
	for _, tt := range []struct {
		cookie, header string
		want           wording.Lang
	}{
		{want: wording.ZhHant},
		{header: "en-US,en;q=0.9", want: wording.En},
		{cookie: "zh-Hant", header: "en", want: wording.ZhHant},
		{cookie: "en", header: "zh-TW", want: wording.En},
		{cookie: "EN", header: "zh-TW", want: wording.ZhHant},
		{cookie: "ja", header: "en", want: wording.En},
	} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
		if tt.cookie != "" {
			r.Header.Set("Cookie", wording.CookieName+"="+tt.cookie)
		}
		r.Header.Set("Accept-Language", tt.header)
		if got := origin.Language(r); got != tt.want {
			t.Errorf("cookie %q and Accept-Language %q speak %q, want %q", tt.cookie, tt.header, got, tt.want)
		}
	}
}

func TestAReturnAddressStaysOnThisSite(t *testing.T) {
	const site = "127.0.0.1:9610"
	for next, want := range map[string]string{
		"/":                        "/",
		"/search?q=a/../b":         "/search?q=a/../b",
		"/folders/Notes/":          "/folders/Notes/",
		"/notes/%E8%AE%80.md#top":  "/notes/%E8%AE%80.md#top",
		"/notes/a/../b.md":         "/notes/b.md",
		"":                         "/",
		"notes/A.md":               "/",
		"https://evil.example/":    "/",
		"//evil.example/":          "/",
		`/\evil.example`:           "/",
		`\/evil.example`:           "/",
		`/./\evil.example/?q=1`:    "/",
		`/a/b/../../\evil.example`: "/",
		"/\t/evil.example":         "/",
		"/\n/evil.example":         "/",
		"/\x7f/evil.example":       "/",
		"/\u0085/evil.example":     "/",
		"/\u2028/evil.example":     "/",
		"/\u2029/evil.example":     "/",
		`/.\/evil.example`:         `/.\/evil.example`,
	} {
		if got := origin.LocalNext(next); got != want {
			t.Errorf("LocalNext(%q) = %q, want %q", next, got, want)
		}
		// The address is judged once more as a browser reads what is sent.
		w := httptest.NewRecorder()
		http.Redirect(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/preferences", http.NoBody), origin.LocalNext(next), http.StatusSeeOther)
		read := strings.NewReplacer("\t", "", "\n", "", "\r", "", `\`, "/").Replace(strings.TrimSpace(w.Header().Get("Location")))
		ref, err := url.Parse(read)
		if err != nil {
			t.Fatal(err)
		}
		if host := (&url.URL{Scheme: "http", Host: site, Path: "/"}).ResolveReference(ref).Host; host != site {
			t.Errorf("LocalNext(%q) sends the reader to %s", next, host)
		}
	}
}

func TestAReaderWhoLeftIsNoFault(t *testing.T) {
	left, leave := context.WithCancel(t.Context())
	leave()
	for _, tt := range []struct {
		left bool
		err  error
		want slog.Level
	}{
		{left: true, err: errors.New("write failed"), want: slog.LevelDebug},
		{err: fmt.Errorf("write tcp: %w", syscall.EPIPE), want: slog.LevelDebug},
		{err: fmt.Errorf("write tcp: %w", syscall.ECONNRESET), want: slog.LevelDebug},
		{err: errors.New("render: bad template"), want: slog.LevelError},
	} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
		if tt.left {
			r = r.WithContext(left)
		}
		if got := origin.WriteFailureLevel(r, tt.err); got != tt.want {
			t.Errorf("%v is reported at %v, want %v", tt.err, got, tt.want)
		}
	}
}
