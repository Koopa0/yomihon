package report_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/report"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/shell"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/vault"
)

func TestTheShelfListsTheWrittenReportsAndNothingElse(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "System", "reports")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"2026-09-22 review.md": "# Weekly review\n", "stray.html": "<title>Stray page</title>\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	source, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := source.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	store, err := snapshot.New(t.Context(), source, slog.New(slog.DiscardHandler), nil, schema.Ungoverned())
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	report.New(func() report.Request {
		snap := store.Current()
		return report.Request{Generation: snap, Shell: shell.Project("vault", schema.CaptureAuthority(nil, schema.Ungoverned()), snap)}
	}, slog.New(slog.DiscardHandler)).Register(mux)
	got := httptest.NewRecorder()
	mux.ServeHTTP(got, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/reports", http.NoBody))
	body := got.Body.String()
	if got.Code != http.StatusOK || !strings.Contains(body, `href="/notes/System/reports/2026-09-22%20review.md"`) || strings.Contains(strings.ToLower(body), "stray") {
		t.Errorf("GET /reports = %d %q, want the written report alone", got.Code, body)
	}
}
