//go:build realvault

package main

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"github.com/koopa0/yomihon/internal/mark/confdir"
)

// TestEveryVaultFileOpensThroughProductionSite opens every file of the folder
// YOMIHON_ROOT names. It says nothing of what is in it: a failure gives the
// file's place in the listing and not its name.
func TestEveryVaultFileOpensThroughProductionSite(t *testing.T) {
	root := os.Getenv("YOMIHON_ROOT")
	if root == "" {
		t.Fatal("YOMIHON_ROOT is required")
	}
	site := openReadingSite(t, root, confdir.At(t.TempDir()), slog.New(slog.DiscardHandler))
	entries := site.snapshots.Current().Files()
	if len(entries) == 0 {
		t.Fatal("the folder holds no files")
	}
	for i, entry := range entries {
		t.Run(fmt.Sprintf("entry-%06d", i), func(t *testing.T) {
			for _, route := range []string{"/notes/", "/raw/"} {
				recorder := httptest.NewRecorder()
				site.ServeHTTP(recorder, siteRequest(t, http.MethodGet, (&url.URL{Path: route + entry.Path()}).EscapedPath(), http.NoBody))
				size, err := io.Copy(io.Discard, recorder.Body)
				if err != nil || recorder.Code != http.StatusOK || (size == 0 && entry.Size() != 0) {
					t.Errorf("%s = %d and %d bytes, %v; want 200 and its bytes", route, recorder.Code, size, err)
				}
			}
		})
	}
}
