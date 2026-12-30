package layouts_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/google/go-cmp/cmp"
	"golang.org/x/net/html"

	"github.com/koopa0/yomihon/assets"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/wording"
)

func render(t *testing.T, c templ.Component) string {
	t.Helper()
	var out strings.Builder
	if err := c.Render(t.Context(), &out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// tag is the attributes of the first element that carries attribute.
func tag(t *testing.T, page, attribute string) map[string]string {
	t.Helper()
	found := tags(page, attribute)
	if len(found) == 0 {
		t.Fatalf("no element carries %s:\n%s", attribute, page)
	}
	return found[0]
}

func tags(page, attribute string) []map[string]string {
	var found []map[string]string
	for tokens := html.NewTokenizer(strings.NewReader(page)); tokens.Next() != html.ErrorToken; {
		token := tokens.Token()
		attrs := map[string]string{"": token.Data}
		for _, attr := range token.Attr {
			attrs[attr.Key] = attr.Val
		}
		if _, ok := attrs[attribute]; ok {
			found = append(found, attrs)
		}
	}
	return found
}

func TestTheTabNamesThePageAndTheVault(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		chrome layouts.Chrome
		want   string
	}{
		{layouts.Chrome{Title: "Notes & more", Vault: "技術自學"}, "Notes &amp; more — 技術自學"},
		{layouts.Chrome{Vault: "技術自學"}, "技術自學"},
		{layouts.Chrome{Title: "技術自學", Vault: "技術自學"}, "技術自學"},
		{layouts.Chrome{Title: "Notes"}, "Notes"},
		{layouts.Chrome{}, "yomihon"},
		{layouts.Chrome{Title: "Notes", Vault: "技術自學", TitleAlone: true}, "Notes"},
	} {
		if page := render(t, layouts.Base(tt.chrome)); !strings.Contains(page, "<title>"+tt.want+"</title>") {
			t.Errorf("the tab of %+v does not read %q", tt.chrome, tt.want)
		}
	}
}

// A script without the response's nonce is one the browser refuses to run, and
// a nonce that could leave its attribute would be markup of the page.
func TestEveryScriptCarriesTheResponsesNonce(t *testing.T) {
	t.Parallel()
	for _, nonce := range []string{"response-nonce", `response"><script>alert(1)</script>`} {
		page := render(t, layouts.Base(layouts.Chrome{Nonce: nonce, Diagrams: true, Reading: &layouts.ReadingNote{Vault: "v", Path: "a.md"}}))
		var kinds []string
		for tokens := html.NewTokenizer(strings.NewReader(page)); tokens.Next() != html.ErrorToken; {
			token := tokens.Token()
			if token.Type != html.StartTagToken || token.Data != "script" {
				continue
			}
			attrs := map[string]string{}
			for _, attr := range token.Attr {
				attrs[attr.Key] = attr.Val
			}
			if attrs["nonce"] != nonce {
				t.Errorf("a script carries the nonce %q, want %q: %v", attrs["nonce"], nonce, token)
			}
			kinds = append(kinds, attrs["type"])
		}
		// The import map has to come before the module it answers for.
		if diff := cmp.Diff([]string{"", "", "", "speculationrules", "importmap", "module"}, kinds); diff != "" {
			t.Errorf("the page's scripts by type (-want +got):\n%s", diff)
		}
	}
	plain := render(t, layouts.Base(layouts.Chrome{}))
	for _, only := range []string{"yomihon.positions", "yomihon.diagramHeights", "data-note-path", "y-readline"} {
		if strings.Contains(plain, only) {
			t.Errorf("a page that is no note and draws no diagram still carries %s", only)
		}
	}
}

// Reading ahead asks this server for the page a reader is about to open. It
// must not run that page, and must leave alone the addresses that are not
// reading.
func TestOnlyReadingPagesAreFetchedAhead(t *testing.T) {
	t.Parallel()
	_, script, _ := strings.Cut(render(t, layouts.Base(layouts.Chrome{})), `<script type="speculationrules"`)
	_, script, _ = strings.Cut(script, ">")
	script, _, _ = strings.Cut(script, "</script>")
	var rules map[string][]struct {
		Where     json.RawMessage
		Eagerness string
	}
	if err := json.Unmarshal([]byte(script), &rules); err != nil {
		t.Fatalf("the rules are not JSON a browser reads: %v\n%s", err, script)
	}
	if len(rules) != 1 || len(rules["prefetch"]) == 0 {
		t.Fatalf("the rules ask for more than fetching: %s", script)
	}
	for _, rule := range rules["prefetch"] {
		// Without waiting for the pointer, only the next page and the one before.
		if steps := strings.Contains(string(rule.Where), "a[rel~=prev], a[rel~=next]"); steps != (rule.Eagerness == "immediate") {
			t.Errorf("a rule of %s eagerness applies to %s", rule.Eagerness, rule.Where)
		}
		var patterns []string
		for _, m := range regexp.MustCompile(`"href_matches":"([^"]+)"`).FindAllSubmatch(rule.Where, -1) {
			patterns = append(patterns, string(m[1]))
		}
		for address, want := range map[string]bool{
			"/notes/a.md": true, "/courses/a.md": true, "/folders": true, "/folders/a": true, "/reports": true, "/courses": true, "/indexes": true, "/journal": true,
			"/": false, "/health": false, "/search": false, "/raw/a.md": false, "/freshness/a.md": false, "/preview/a.md": false,
			"/thought/a.md": false, "/marks": false, "/preferences": false, "/bookmark": false, "/static/app.css": false,
		} {
			got := false
			for _, pattern := range patterns {
				matched, err := path.Match(pattern, address)
				if err != nil {
					t.Fatal(err)
				}
				got = got || matched
			}
			if got != want {
				t.Errorf("%s is fetched ahead = %v, want %v", address, got, want)
			}
		}
	}
}

// The cookie names are written out here because a reader's choice is stored
// under them: a renamed one is a choice forgotten.
func TestEveryStoredChoiceReachesThePage(t *testing.T) {
	t.Parallel()
	choices := []struct {
		cookie, attribute string
		values            []string
		fallback          string
	}{
		{"yomihon_theme", "data-theme", []string{"light", "dark"}, ""},
		{"yomihon_ruby", "data-ruby", []string{"on", "off"}, "on"},
		{"yomihon_textsize", "data-textsize", []string{"m", "l", "xl"}, "m"},
		{"yomihon_shortcuts", "data-single-key-shortcuts", []string{"on", "off"}, "on"},
		{"yomihon_font", "data-font", []string{"serif", "sans", "kai"}, ""},
		{"yomihon_rail", "data-rail", []string{"open", "collapsed"}, "collapsed"},
		{"yomihon_sectionbuttons", "data-sectionbuttons", []string{"always", "hover"}, "hover"},
		{"yomihon_position", "data-position", []string{"on", "off"}, "on"},
		{"yomihon_paper", "data-paper", []string{"stone", "washi", "white"}, "stone"},
		{"yomihon_marks", "data-marks", []string{"show", "hide"}, "show"},
	}
	published := make([]layouts.Preference, 0, len(choices))
	for _, choice := range choices {
		published = append(published, layouts.Preference{Cookie: choice.cookie, Values: choice.values, Fallback: choice.fallback})
		for _, stored := range append([]string{"", "sepia"}, choice.values...) {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
			r.Header.Set("Cookie", choice.cookie+"="+stored)
			want := stored
			if stored == "" || stored == "sepia" {
				want = choice.fallback
			}
			root := tag(t, render(t, layouts.Base(layouts.ChromeFromRequest(r, ""))), "data-ruby")
			if got, stamped := root[choice.attribute]; got != want || stamped != (want != "") {
				t.Errorf("%s=%s stamps %s=%q (present %v), want %q", choice.cookie, stored, choice.attribute, got, stamped, want)
			}
		}
	}
	if diff := cmp.Diff(published, layouts.Preferences()); diff != "" {
		t.Errorf("Preferences() (-want +got):\n%s", diff)
	}
}

func TestTheChromeIsBuiltFromTheRequest(t *testing.T) {
	t.Parallel()
	const agent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
	named := func(method, target string) layouts.Chrome {
		var chrome layouts.Chrome
		r := httptest.NewRequestWithContext(t.Context(), method, target, http.NoBody)
		r.Header.Set("User-Agent", agent)
		handler := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { chrome = layouts.ChromeFromRequest(r, "T") })
		layouts.VaultNamed(func() string { return "Notes <&>" }, handler).ServeHTTP(httptest.NewRecorder(), r)
		return chrome
	}
	page := render(t, layouts.Base(named(http.MethodGet, "/notes/a.md?q=a&b=c")))
	for _, want := range []string{
		`<a class="y-brand__vault" href="/">Notes &lt;&amp;&gt;</a>`,
		`href="/preferences?from=%2Fnotes%2Fa.md%3Fq%3Da%26b%3Dc"`,
		`<html lang="zh-Hant"`,
		`>⌘K</span>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	// An address that answered a write cannot be gone back to.
	if got := named(http.MethodPost, "/preferences").ReturnTo; got != "/" {
		t.Errorf("a page that answers a write leads back to %q, want the desk", got)
	}
	other := render(t, layouts.Base(layouts.Chrome{Lang: wording.En, ReturnTo: "/preferences", Path: "/preferences"}))
	if !strings.Contains(other, `<html lang="en"`) || !strings.Contains(other, `>Ctrl K</span>`) || strings.Contains(other, "y-brand__vault") {
		t.Error("an English page of a vault with no name does not say so, or draws a name")
	}
	settings := tags(other, "data-carry-position")[0]
	if settings["href"] != "/preferences" || settings["aria-current"] != "page" {
		t.Errorf("on the settings page the way to it is %v, want it marked as where the reader is and leading nowhere back", settings)
	}
}

func TestTheHeaderBookmarkSaysWhatAPressDoes(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		moves, kept bool
		want        wording.Phrase
	}{
		{want: wording.BookmarkSetControl},
		{moves: true, want: wording.BookmarkMoveControl},
		{moves: true, kept: true, want: wording.BookmarkMoveControl},
	} {
		page := render(t, layouts.Base(layouts.Chrome{Lang: wording.En, Mark: &layouts.MarkOffer{
			Path: "Notes/alpha.md", Identity: "abc123", Endpoint: "/bookmark", Moves: tt.moves, Kept: tt.kept,
		}}))
		control, button := tag(t, page, "data-mark-control"), tag(t, page, "data-mark-button")
		if control["data-mark-path"] != "Notes/alpha.md" || control["data-mark-identity"] != "abc123" || control["data-mark-endpoint"] != "/bookmark" {
			t.Errorf("the control does not carry the offer it was handed: %v", control)
		}
		if _, described := button["aria-description"]; button["aria-label"] != tt.want.In(wording.En) || described != tt.kept {
			t.Errorf("moves %v, kept %v: the button is %v, want it named %q", tt.moves, tt.kept, button, tt.want.In(wording.En))
		}
	}
	if page := render(t, layouts.Base(layouts.Chrome{})); strings.Contains(page, "data-mark-control") {
		t.Error("a page with nothing to bookmark draws the control")
	}
}

func TestThePaperSwitchStoresOneGroundAndPressesTheStoredOne(t *testing.T) {
	t.Parallel()
	fields := regexp.MustCompile(`<input type="hidden" name="([a-z]+)" value="([^"]*)">`)
	for stored, want := range map[[2]string]string{
		{"light", "washi"}: "washi",
		{"dark", "washi"}:  "dark",
		{"", "stone"}:      "",
	} {
		page := render(t, layouts.Base(layouts.Chrome{Theme: stored[0], Paper: stored[1], ReturnTo: "/notes/A.md"}))
		var pressed []string
		posts := map[string]string{}
		for _, form := range strings.Split(page, `<form class="y-paperswitch__form" method="post" action="/preferences">`)[1:] {
			button := tag(t, form, "data-paper-option")
			if button["aria-pressed"] == "true" {
				pressed = append(pressed, button["data-paper-option"])
			}
			for _, field := range fields.FindAllStringSubmatch(form, -1) {
				posts[button["data-paper-option"]] += field[1] + "=" + field[2] + " "
			}
		}
		if got := strings.Join(pressed, " "); got != want {
			t.Errorf("with %v stored the switch presses %q, want %q", stored, got, want)
		}
		if diff := cmp.Diff(map[string]string{
			"stone": "theme=light paper=stone next=/notes/A.md ",
			"washi": "theme=light paper=washi next=/notes/A.md ",
			"white": "theme=light paper=white next=/notes/A.md ",
			"dark":  "theme=dark next=/notes/A.md ",
		}, posts); diff != "" {
			t.Errorf("what each ground posts (-want +got):\n%s", diff)
		}
	}
}

func TestTheSidebarButtonStatesTheColumn(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		rail     string
		keys     bool
		expanded string
		title    string
	}{
		{"open", false, "true", wording.HideRail.In(wording.En)},
		{"collapsed", true, "false", wording.ShowRail.In(wording.En) + wording.RailKeyHint.In(wording.En)},
	} {
		button := tag(t, render(t, layouts.Base(layouts.Chrome{Lang: wording.En, Rail: tt.rail, SingleKeyShortcutsEnabled: tt.keys})), "data-nav-toggle")
		_, key := button["aria-keyshortcuts"]
		if button["aria-expanded"] != tt.expanded || button["title"] != tt.title || key != tt.keys {
			t.Errorf("the button for a column that is %s, keys %v, is %v", tt.rail, tt.keys, button)
		}
	}
}

// Search has to work before any script has run and with none at all.
func TestSearchIsAFormAndItsButtonNamesTheDialogItOpens(t *testing.T) {
	t.Parallel()
	page := render(t, layouts.Base(layouts.Chrome{Lang: wording.En, SearchQuery: `a "b"`}))
	forms := tags(page, "data-live-search-form")
	if len(forms) != 2 {
		t.Fatalf("the page draws %d search forms, want the header's and the dialog's", len(forms))
	}
	for _, form := range forms {
		if form["method"] != "get" || form["action"] != "/search" {
			t.Errorf("a search form is %v", form)
		}
	}
	for i, input := range tags(page, "data-live-search-input") {
		if input["name"] != "q" || input["aria-label"] == "" || i == 0 && input["value"] != `a "b"` {
			t.Errorf("search field %d is %v", i, input)
		}
	}
	open := tag(t, page, "data-search-open")
	if dialog := tag(t, page, "data-search"); open["commandfor"] != dialog["id"] || open["command"] != "show-modal" || open["aria-label"] == "" || dialog["aria-label"] == "" {
		t.Errorf("the button %v does not open the dialog %v, or one has no name", open, dialog)
	}
	if status := tag(t, page, "data-live-search-status"); status["role"] != "status" || status["aria-live"] != "polite" {
		t.Errorf("what a search found is not announced: %v", status)
	}
}

func TestTheRunningHeadListsTheNotesSections(t *testing.T) {
	t.Parallel()
	page := render(t, layouts.Base(layouts.Chrome{RunningHead: &layouts.RunningHead{
		Language: "ja", Sections: []layouts.RunningSection{{ID: "first", Text: "第一"}, {ID: "second", Text: "第二"}},
	}}))
	button, list := tag(t, page, "data-running-head"), tag(t, page, "data-running-contents")
	if button["popovertarget"] != "_y-contents" || tag(t, page, "popover")["id"] != "_y-contents" || list["lang"] != "ja" {
		t.Errorf("the running head %v does not open its own contents in the note's language: %v", button, list)
	}
	if first, second := strings.Index(page, `href="#first"`), strings.Index(page, `href="#second"`); first < 0 || second < first {
		t.Errorf("the contents do not lead to both sections in order (%d, %d)", first, second)
	}
	if plain := render(t, layouts.Base(layouts.Chrome{})); strings.Contains(plain, "data-running-head") {
		t.Error("a page with no sections draws a running head")
	}
}

func TestTheKeyListPromisesOnlyKeysThatAnswer(t *testing.T) {
	t.Parallel()
	keys := func(c templ.Component) string {
		page := render(t, c)
		if _, help, found := strings.Cut(page, `id="_y-kbd-help"`); found {
			page, _, _ = strings.Cut(help, "</div>")
		}
		var out []string
		for _, m := range regexp.MustCompile(`<span class="ui-kbd">([^<]*)</span>`).FindAllStringSubmatch(page, -1) {
			out = append(out, m[1])
		}
		return strings.Join(out, " ")
	}
	chrome := layouts.Chrome{Apple: true}
	if got, want := keys(layouts.Base(chrome)), "⌘K Esc / [ ?"; got != want {
		t.Errorf("a page that keeps no marks lists %q, want %q", got, want)
	}
	chrome.MarkKeys, chrome.CopyKey = true, true
	const all = "⌘K Esc ⌘↵ ⌘Z / [ ? h q c Enter Delete r { } m"
	if note, settings := keys(layouts.Base(chrome)), keys(layouts.KeyboardKeys(layouts.Chrome{Apple: true})); note != all || settings != all {
		t.Errorf("a note lists %q and the settings page %q, want both to list %q", note, settings, all)
	}
}

// A name with no picture, or no rule to draw it, is a blank square on a button.
func TestEveryIconATemplateNamesIsDrawn(t *testing.T) {
	t.Parallel()
	css, err := assets.Files.ReadFile("css/components.css")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{schema.DraftField: true}
	for _, pattern := range []string{"*.templ", "../pages/*.templ", "../pages/*.go"} {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("no file is named %s (%v)", pattern, err)
		}
		for _, file := range files {
			source, err := os.ReadFile(file) // #nosec G304 -- a template of this package, by the pattern above
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range regexp.MustCompile(`\bIcon(?:\(|: )"([^"]+)"`).FindAllSubmatch(source, -1) {
				names[string(m[1])] = true
			}
		}
	}
	for name := range names {
		if !strings.Contains(string(css), ".y-icon[data-icon='"+name+"'] {\n  mask-image: url('/static/icons/"+name+".png');") {
			t.Errorf("components.css has no rule drawing %s", name)
		}
		if _, err := assets.Files.Open("icons/" + name + ".png"); err != nil {
			t.Error(err)
		}
	}
}
