package main

import (
	"html"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/mark/confdir"
)

const (
	finishCourse   = "Notes/Books/Go 並行入門.md"
	finishUnit     = "Lessons/go/G02 channel 的交接.md"
	finishPlain    = "Notes/go/可以取消的管線.md"
	finishTemplate = "System/templates/單堂課模板.md"
)

var (
	finishControl = regexp.MustCompile(`(?s)data-finish-control="([^"]*)".*?aria-pressed="(true|false)"`)
	finishedSigns = regexp.MustCompile(`<span class="y-finished" role="img" aria-label="已讀完" data-finished-note="([^"]*)">`)
)

func pagePath(prefix, rel string) string {
	return prefix + (&url.URL{Path: rel}).EscapedPath()
}

// TestAFinishedUnitIsSaidAtItsEndInItsCourseAndInTheSidebar follows one press
// through the served pages: the control at the end of the unit, the unit's row
// in the course beside it, and its row on the course's own page all say so, and
// no other row does; taking it back clears all three.
func TestAFinishedUnitIsSaidAtItsEndInItsCourseAndInTheSidebar(t *testing.T) {
	t.Parallel()
	site := exampleSite(t)

	for _, step := range []struct {
		method  string
		pressed string
		signed  []string
	}{
		{"", "false", nil},
		{http.MethodPut, "true", []string{finishUnit}},
		{http.MethodDelete, "false", nil},
	} {
		if step.method != "" {
			recorder := httptest.NewRecorder()
			site.ServeHTTP(recorder, siteRequest(t, step.method, pagePath("/finished/", finishUnit), nil))
			if recorder.Code != http.StatusNoContent {
				t.Fatalf("%s = %d %s, want 204", step.method, recorder.Code, recorder.Body.String())
			}
		}
		unit := readingPage(t, site, pagePath("/notes/", finishUnit))
		control := finishControl.FindStringSubmatch(unit)
		if len(control) != 3 || html.UnescapeString(control[1]) != finishUnit || control[2] != step.pressed {
			t.Errorf("after %q the end of the unit draws %q, want its control pressed = %s", step.method, control, step.pressed)
		}
		for name, page := range map[string]string{"the sidebar": unit, "the course page": readingPage(t, site, pagePath("/courses/", finishCourse))} {
			if !strings.Contains(page, `data-finished-endpoint="/finished"`) {
				t.Errorf("%s does not say where the finished notes are read again", name)
			}
			var signed []string
			for _, row := range finishedSigns.FindAllStringSubmatch(page, -1) {
				signed = append(signed, html.UnescapeString(row[1]))
			}
			if diff := cmp.Diff(step.signed, signed); diff != "" {
				t.Errorf("after %q %s signs (-want +got):\n%s", step.method, name, diff)
			}
		}
	}
}

// TestOnlyANoteReadOnItsOwnPageIsFinished holds where the control is offered: at
// the end of an ordinary note, and not on the ways to other notes, on a
// template, or on a page of two notes, which has no single one to finish.
func TestOnlyANoteReadOnItsOwnPageIsFinished(t *testing.T) {
	t.Parallel()
	site := exampleSite(t)
	for name, tt := range map[string]struct {
		target string
		want   int
	}{
		"a unit":       {pagePath("/notes/", finishUnit), 1},
		"a plain note": {pagePath("/notes/", finishPlain), 1},
		"a course":     {pagePath("/notes/", finishCourse), 0},
		"an index":     {pagePath("/notes/", "Maps/yomihon.md"), 0},
		"two notes":    {pagePath("/compare/", finishUnit) + "?with=" + url.QueryEscape(finishPlain), 0},
		"a template":   {pagePath("/notes/", finishTemplate), 0},
	} {
		if got := len(finishControl.FindAllString(readingPage(t, site, tt.target), -1)); got != tt.want {
			t.Errorf("%s ends on %d controls that finish it, want %d", name, got, tt.want)
		}
	}
}

// A process with nowhere to keep what is finished offers to finish nothing.
func TestNothingIsFinishedWhereNothingCanBeKept(t *testing.T) {
	t.Parallel()
	site, err := newReadingSite(t.Context(), "../../examples/vault", confdir.ConfigDir{}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := site.close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	for _, target := range []string{pagePath("/notes/", finishUnit), pagePath("/courses/", finishCourse)} {
		if page := readingPage(t, site, target); strings.Contains(page, "data-finish-control") || strings.Contains(page, "data-finished-endpoint") {
			t.Errorf("%s offers to finish a note, or to read the finished ones", target)
		}
	}
}
