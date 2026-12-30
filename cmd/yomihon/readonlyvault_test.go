package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/judge"
	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/ui/pages"
)

// vaultState is every entry under root with its mode, size, time and bytes.
func vaultState(t *testing.T, root string) map[string]string {
	t.Helper()
	fsys := os.DirFS(root)
	state := map[string]string{}
	err := fs.WalkDir(fsys, ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		state[rel] = fmt.Sprintf("%v %d %d", info.Mode(), info.Size(), info.ModTime().UnixNano())
		if d.Type().IsRegular() {
			data, readErr := fs.ReadFile(fsys, rel)
			if readErr != nil {
				return readErr
			}
			state[rel] += fmt.Sprintf(" %x", sha256.Sum256(data))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("record %s: %v", root, err)
	}
	return state
}

func assertSameVault(t *testing.T, before, after map[string]string) {
	t.Helper()
	if diff := cmp.Diff(before, after); diff != "" {
		t.Errorf("the folder changed (-before +after):\n%s", diff)
	}
}

// exampleVault is a site over a copy of examples/vault, which holds one of
// everything a reader can open.
type exampleVault struct {
	site            *readingSite
	root, configDir string
}

func theExampleVault(t *testing.T) exampleVault {
	t.Helper()
	v := exampleVault{root: t.TempDir(), configDir: t.TempDir()}
	if err := os.CopyFS(v.root, os.DirFS(filepath.Join("..", "..", "examples", "vault"))); err != nil {
		t.Fatal(err)
	}
	v.site = openReadingSite(t, v.root, confdir.At(v.configDir), slog.New(slog.DiscardHandler))
	return v
}

// send makes one request as the reading page does, and fails the test unless
// it is answered below 400, so a request is never refused before the write a
// test is about.
func (v *exampleVault) send(t *testing.T, method, target, body string) string {
	t.Helper()
	req := siteRequest(t, method, target, strings.NewReader(body))
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json")
	}
	if strings.HasPrefix(body, "theme=") {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	answer := serve(v.site, req)
	if answer.Code >= http.StatusBadRequest {
		t.Fatalf("%s %s = %d %s", method, target, answer.Code, answer.Body)
	}
	return answer.Body.String()
}

// machineFile is the one file of marks this computer keeps in the vault.
func (v *exampleVault) machineFile(t *testing.T) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(v.root, filepath.FromSlash(marksFolder), "*.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatalf("the marks folder holds %v, %v; want this computer's one file", files, err)
	}
	return files[0]
}

const (
	marksFolder = "reader-notes/.yomihon/marks"
	exLesson    = "Lessons/L02 Add a rules file.md"
	exDraft     = "Notes/go/提早返回的管線.md"
	exThought   = "Notes/go/可以取消的管線的想法 2026-10-31 0900.md"
	exCourse    = "Notes/Books/Go 並行入門.md"
)

func address(prefix, rel string) string { return prefix + (&url.URL{Path: rel}).EscapedPath() }

func (v *exampleVault) readEverything(t *testing.T) {
	t.Helper()
	for _, target := range []string{
		"/", "/health", "/indexes", "/journal", "/folders", "/folders/Notes", "/courses", "/reports", "/marks", "/preferences",
		"/search?q=channel", "/search?q=draft%3Atrue", "/search/results?q=channel",
		mark.BookmarkPath,
		address("/notes/", exLesson), address("/notes/", exDraft), address("/notes/", exThought),
		address("/thought/", exDraft), address("/courses/", exCourse), address("/listen/", exCourse),
		address("/compare/", exDraft) + "?" + url.Values{pages.CompareWithParam: {exThought}}.Encode(),
		address("/raw/", exLesson), address("/preview/", exLesson),
		address("/freshness/", exLesson) + "?identity=" + strings.Repeat("a", 64),
		"/static/app.css",
	} {
		v.send(t, http.MethodGet, target, "")
	}
	// These two refuse, and are asked for all the same.
	serve(v.site, siteRequest(t, http.MethodGet, address("/embed/", exLesson), http.NoBody))
	serve(v.site, siteRequest(t, http.MethodGet, "/nowhere", http.NoBody))
}

func TestReadsWriteNothingInTheVault(t *testing.T) {
	t.Parallel()
	v := theExampleVault(t)
	before := vaultState(t, v.root)
	v.readEverything(t)
	payload, _, err := judge.RunCheck(t.Context(), &judge.CheckOptions{Root: v.root, Format: judge.FormatJSON})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = payload.WriteTo(new(bytes.Buffer)); err != nil {
		t.Fatal(err)
	}
	if err = v.site.close(); err != nil {
		t.Fatal(err)
	}
	assertSameVault(t, before, vaultState(t, v.root))
}

func TestNoRouteWritesIntoTheVaultOutsideTheMarksFolder(t *testing.T) {
	t.Parallel()
	v := theExampleVault(t)
	before := vaultState(t, v.root)
	v.readEverything(t)
	v.send(t, http.MethodPut, mark.BookmarkPath, bookmarkBody(exLesson))
	v.send(t, http.MethodPut, address(mark.FinishedPath+"/", exLesson), "")
	v.send(t, http.MethodPost, "/preferences", "theme=dark")
	v.send(t, http.MethodPost, "/mark", `{"kind":"question","path":"`+exLesson+`"}`)
	var kept struct {
		ID   string          `json:"id"`
		Seen json.RawMessage `json:"seen"`
	}
	answer := v.send(t, http.MethodPost, "/mark", `{"kind":"thought","path":"`+exLesson+`","body":"a thought of mine"}`)
	for _, step := range []struct{ method, change string }{{http.MethodPatch, `,"body":"changed"`}, {http.MethodDelete, ""}, {http.MethodPut, ""}} {
		if err := json.Unmarshal([]byte(answer), &kept); err != nil {
			t.Fatal(err)
		}
		answer = v.send(t, step.method, "/mark/"+kept.ID, `{"seen":`+string(kept.Seen)+step.change+`}`)
	}
	if err := v.site.close(); err != nil {
		t.Fatal(err)
	}

	after := vaultState(t, v.root)
	machineFile, err := filepath.Rel(v.root, v.machineFile(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, own := range []string{".", "reader-notes", "reader-notes/.yomihon", marksFolder, filepath.ToSlash(machineFile)} {
		delete(before, own)
		delete(after, own)
	}
	assertSameVault(t, before, after)
	var keptFiles strings.Builder
	for rel := range vaultState(t, v.configDir) {
		keptFiles.WriteString(rel + " ")
	}
	for _, want := range []string{"ledger.jsonl", "progress.json"} {
		if !strings.Contains(keptFiles.String(), want) {
			t.Errorf("the configuration directory holds %s and no %s, so the writes above never happened", keptFiles.String(), want)
		}
	}
}

func TestAPageThatReadsTheMarksPutsBackWhatGitTook(t *testing.T) {
	t.Parallel()
	for _, page := range []string{address("/notes/", exLesson), "/marks"} {
		v := theExampleVault(t)
		v.send(t, http.MethodPost, "/mark", `{"kind":"thought","path":"`+exLesson+`","body":"a thought of mine"}`)
		file := v.machineFile(t)
		was, err := os.ReadFile(file) // #nosec G304 -- a test's own path
		if err != nil {
			t.Fatal(err)
		}
		if err = os.Remove(file); err != nil {
			t.Fatal(err)
		}
		v.send(t, http.MethodGet, page, "")
		if got, readErr := os.ReadFile(file); readErr != nil || !bytes.Equal(got, was) { // #nosec G304 -- a test's own path
			t.Errorf("after GET %s the file of marks is %q, %v; want it as it was, %q", page, got, readErr, was)
		}
	}
}

func TestAMarkTwoComputersChangedShowsTheNewestValueAndLosesNeither(t *testing.T) {
	t.Parallel()
	a, b := theExampleVault(t), theExampleVault(t)
	// carry copies one computer's file of marks to the other, as syncing does.
	carry := func(from, to *exampleVault) {
		file := from.machineFile(t)
		data, err := os.ReadFile(file) // #nosec G304 -- a test's own path
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, to.root, marksFolder+"/"+filepath.Base(file), string(data))
	}
	var kept struct {
		ID   string          `json:"id"`
		Seen json.RawMessage `json:"seen"`
	}
	if err := json.Unmarshal([]byte(a.send(t, http.MethodPost, "/mark", `{"kind":"thought","path":"`+exLesson+`","body":"first words"}`)), &kept); err != nil {
		t.Fatal(err)
	}
	own := a.machineFile(t)
	carry(&a, &b)
	const newest, other = "words of this computer, the newest", "words of the other computer"
	b.send(t, http.MethodPatch, "/mark/"+kept.ID, `{"seen":`+string(kept.Seen)+`,"body":"`+other+`"}`)
	time.Sleep(5 * time.Millisecond)
	a.send(t, http.MethodPatch, "/mark/"+kept.ID, `{"seen":`+string(kept.Seen)+`,"body":"`+newest+`"}`)

	files, err := filepath.Glob(filepath.Join(b.root, filepath.FromSlash(marksFolder), "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if filepath.Base(file) == filepath.Base(own) {
			continue
		}
		data, readErr := os.ReadFile(file) // #nosec G304 -- a test's own path
		if readErr != nil {
			t.Fatal(readErr)
		}
		if !strings.Contains(string(data), other) {
			t.Errorf("the other computer's file no longer holds %q", other)
		}
		writeFile(t, a.root, marksFolder+"/"+filepath.Base(file), string(data))
	}
	for _, page := range []string{"/mark/" + kept.ID, "/marks", address("/notes/", exLesson)} {
		if body := a.send(t, http.MethodGet, page, ""); strings.Contains(body, other) || (strings.HasPrefix(page, "/mark/") && !strings.Contains(body, newest)) {
			t.Errorf("GET %s does not show the newest value alone: %s", page, body)
		}
	}
	if data, readErr := os.ReadFile(own); readErr != nil || !strings.Contains(string(data), newest) { // #nosec G304 -- a test's own path
		t.Errorf("this computer's file no longer holds %q, %v", newest, readErr)
	}
}
