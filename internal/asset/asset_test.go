package asset_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/assets"
	"github.com/koopa0/yomihon/internal/asset"
	"github.com/koopa0/yomihon/internal/wording"
)

func get(t *testing.T, address string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	asset.Register(mux)
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, address, http.NoBody)
	if len(header) == 2 {
		r.Header.Set(header[0], header[1])
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

// token is the version an address carries for these served bytes.
func token(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])[:12]
}

// The files are walked where they lie, so one added to the directory and left
// out of the embedded set or the route is named here.
func TestEveryClientFileIsServedAsItIsCommitted(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ dir, ext, served, contentType string }{
		{"js", ".js", "", "text/javascript; charset=utf-8"},
		{"js/mermaid", ".mjs", "", "text/javascript; charset=utf-8"},
		{"js/mermaid/chunks/mermaid.esm.min", ".mjs", "chunks/mermaid.esm.min/", "text/javascript; charset=utf-8"},
		{"fonts", ".woff2", "fonts/", "font/woff2"},
		{"icons", ".png", "icons/", "image/png"},
		{"art", ".png", "art/", "image/png"},
		{"brand", ".svg", "", "image/svg+xml"},
	} {
		files, err := os.ReadDir("../../assets/" + tt.dir)
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, file := range files {
			if path.Ext(file.Name()) != tt.ext {
				continue
			}
			found++
			want, err := os.ReadFile("../../assets/" + tt.dir + "/" + file.Name())
			if err != nil {
				t.Fatal(err)
			}
			w := get(t, "/static/"+tt.served+file.Name())
			if w.Code != http.StatusOK || w.Body.String() != string(want) {
				t.Errorf("%s/%s: status %d with %d bytes, want 200 with the committed %d", tt.dir, file.Name(), w.Code, w.Body.Len(), len(want))
			}
			if got := w.Header().Get("Content-Type"); got != tt.contentType || w.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("%s/%s: served as %q (%q)", tt.dir, file.Name(), got, w.Header().Get("X-Content-Type-Options"))
			}
		}
		if found == 0 {
			t.Errorf("assets/%s holds no %s file", tt.dir, tt.ext)
		}
	}
}

func TestOnlyTheRegisteredNamesAreServed(t *testing.T) {
	t.Parallel()
	for _, address := range []string{
		"/static/absent.js",
		"/static/..%2F..%2F..%2Fetc%2Fpasswd",
		"/static/%252e%252e%252fetc%252fpasswd",
		"/static/%2Fetc%2Fpasswd",
		"/static/Writing/lessons/golang/Middleware.md",
		"/static/fonts/LICENSE.txt",
		"/static/LICENSE",
		"/static/icons/SHA256SUMS",
		"/static/css/tokens.css",
	} {
		if w := get(t, address); w.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", address, w.Code)
		}
	}
	missing := get(t, "/static/absent.js", "Cookie", wording.CookieName+"=en")
	if want := wording.FileNotFound.In(wording.En); strings.TrimSpace(missing.Body.String()) != want {
		t.Errorf("a missing file says %q, want the reader's own language: %q", missing.Body, want)
	}
}

func TestOnlyTheCurrentVersionMayBeKeptWithoutAsking(t *testing.T) {
	t.Parallel()
	const forever, ask = "max-age=31536000, immutable", "no-cache"
	bare := get(t, "/static/yomihon.js")
	version := token(bare.Body.Bytes())
	chunks, err := os.ReadDir("../../assets/js/mermaid/chunks/mermaid.esm.min")
	if err != nil {
		t.Fatal(err)
	}
	chunk := "/static/chunks/mermaid.esm.min/" + chunks[0].Name()
	for address, want := range map[string]string{
		"/static/yomihon.js":                              ask,
		"/static/yomihon.js?v=000000000000":               ask,
		"/static/yomihon.js?v=" + version:                 forever,
		chunk + "?v=" + token(get(t, chunk).Body.Bytes()): ask,
	} {
		if got := get(t, address).Header().Get("Cache-Control"); got != want {
			t.Errorf("GET %s: Cache-Control = %q, want %q", address, got, want)
		}
	}
	if w := get(t, "/static/yomihon.js", "If-None-Match", bare.Header().Get("ETag")); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("an unchanged file is sent again: status %d, %d bytes", w.Code, w.Body.Len())
	}
	if w := get(t, "/static/yomihon.js", "If-None-Match", `"stale"`); w.Code != http.StatusOK {
		t.Errorf("a changed file is not sent: status %d", w.Code)
	}
	if got := asset.URL("yomihon.js"); got != "/static/yomihon.js?v="+version {
		t.Errorf("URL(yomihon.js) = %q, want the version of the served bytes", got)
	}
}

// A module left out of the map is fetched by its bare name, and a browser that
// kept an older copy would run it beside newer ones.
func TestTheImportMapGivesEveryModuleItsServedVersion(t *testing.T) {
	t.Parallel()
	want := map[string]string{}
	for _, dir := range []string{"js", "js/mermaid"} {
		files, err := os.ReadDir("../../assets/" + dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if ext := path.Ext(file.Name()); ext == ".js" || ext == ".mjs" {
				address := "/static/" + file.Name()
				want[address] = address + "?v=" + token(get(t, address).Body.Bytes())
			}
		}
	}
	var got struct{ Imports map[string]string }
	if err := json.Unmarshal([]byte(asset.ImportMap()), &got); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, got.Imports); diff != "" {
		t.Errorf("import map (-served +mapped):\n%s", diff)
	}
}

// Nothing a stylesheet asks for may come from another machine, and what it asks
// for of our own has to be the file as it is now.
func TestStylesheetsAskOnlyForServedFilesAtTheirCurrentVersion(t *testing.T) {
	t.Parallel()
	reference := regexp.MustCompile(`url\(\s*['"]?([^'")]+)['"]?\s*\)`)
	for _, sheet := range []string{"app.css", "chroma.css"} {
		w := get(t, "/static/"+sheet)
		if got := w.Header().Get("Content-Type"); w.Code != http.StatusOK || got != "text/css; charset=utf-8" {
			t.Fatalf("%s: status %d as %q", sheet, w.Code, got)
		}
		css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(w.Body.String(), "")
		if strings.Contains(css, "@import") {
			t.Errorf("%s imports another stylesheet", sheet)
		}
		found := reference.FindAllStringSubmatch(css, -1)
		if sheet == "app.css" && len(found) == 0 {
			t.Error("app.css asks for no file, and its fonts and pictures are gone")
		}
		for _, match := range found {
			if strings.HasPrefix(match[1], "data:") {
				continue
			}
			name, version, _ := strings.Cut(match[1], "?v=")
			served := get(t, name)
			if !strings.HasPrefix(name, "/static/") || served.Code != http.StatusOK || version != token(served.Body.Bytes()) {
				t.Errorf("%s asks for %s, want a served file at the version of its bytes", sheet, match[1])
			}
		}
	}
}

func TestHasPictureKnowsOnlyThePicturesThatAreServed(t *testing.T) {
	t.Parallel()
	files, err := assets.Files.ReadDir("icons")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		name, picture := strings.CutSuffix(file.Name(), ".png")
		if asset.HasPicture("icons", name) != picture {
			t.Errorf("HasPicture(icons, %q) = %v", name, !picture)
		}
	}
	if asset.HasPicture("icons", "absent") || asset.HasPicture("fonts", "Geist-Variable") {
		t.Error("a name with no picture behind it is offered as one")
	}
}
