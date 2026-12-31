package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

// request opens a connection to the listener and asks for its first page.
func request(t *testing.T, listener net.Listener) net.Conn {
	t.Helper()
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() }) //nolint:errcheck // the test has read what it needs
	if _, err = io.WriteString(conn, "GET / HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestServingEndsOnlyOnceAnAcceptedRequestIsAnswered(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name    string
		stop    func(cancel func(), listener net.Listener) error
		wantErr error
	}{
		{"cancelled", func(cancel func(), _ net.Listener) error { cancel(); return nil }, nil},
		{"the listener fails", func(_ func(), listener net.Listener) error { return listener.Close() }, net.ErrClosed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			listener, err := listenLoopback(ctx, "0")
			if err != nil {
				t.Fatal(err)
			}
			started, stopping, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
			srv := newHTTPServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				close(started)
				<-release
				_, _ = io.WriteString(w, "answered") //nolint:errcheck // the client's read says whether it arrived
			}))
			srv.RegisterOnShutdown(func() { close(stopping) })
			served := make(chan error, 1)
			go func() { served <- serveHTTP(ctx, srv, listener, shutdownGrace(srv)) }()
			conn := request(t, listener)
			<-started
			if err = tt.stop(cancel, listener); err != nil {
				t.Fatal(err)
			}
			<-stopping
			select {
			case err = <-served:
				t.Fatalf("serveHTTP returned %v with a request still being answered", err)
			default:
			}
			close(release)
			if answer, readErr := io.ReadAll(conn); readErr != nil || !bytes.HasSuffix(answer, []byte("answered")) {
				t.Errorf("the accepted request was answered %q, %v", answer, readErr)
			}
			if err = <-served; !errors.Is(err, tt.wantErr) {
				t.Errorf("serveHTTP = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// TestStoppingLetsGoOfAReaderWhoStoppedReading blocks a handler on a client
// that reads nothing, so only closing the connection can end it.
func TestStoppingLetsGoOfAReaderWhoStoppedReading(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	listener, err := listenLoopback(ctx, "0")
	if err != nil {
		t.Fatal(err)
	}
	started, returned := make(chan struct{}), make(chan struct{})
	srv := newHTTPServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		defer close(returned)
		page := bytes.Repeat([]byte("yomihon "), 1<<20)
		for range 8 {
			if _, writeErr := w.Write(page); writeErr != nil {
				return
			}
		}
	}))
	served := make(chan error, 1)
	go func() { served <- serveHTTP(ctx, srv, listener, 100*time.Millisecond) }()
	request(t, listener)
	<-started
	cancel()
	if err = <-served; !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("serveHTTP = %v, want the deadline to have passed over a blocked handler", err)
	}
	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		t.Fatal("the handler is still blocked after shutdown gave up on it")
	}
}
