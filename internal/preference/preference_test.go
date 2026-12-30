package preference_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/preference"
	"github.com/koopa0/yomihon/internal/ui/layouts"
)

// choice is one setting: the values offered, in order, and the one in force
// where the reader chose nothing. A value written in parentheses is offered and
// stores nothing.
type choice struct {
	values []string
	unset  string
}

// Each is kept in the cookie yomihon_ and its name, which is how the page's own
// script finds it.
var choices = map[string]choice{
	"lang":           {values: []string{"zh-Hant", "en"}, unset: "zh-Hant"},
	"theme":          {values: []string{"(system)", "light", "dark"}, unset: "system"},
	"paper":          {values: []string{"stone", "washi", "white"}, unset: "stone"},
	"textsize":       {values: []string{"m", "l", "xl"}, unset: "m"},
	"font":           {values: []string{"serif", "sans", "kai"}, unset: "serif"},
	"ruby":           {values: []string{"on", "off"}, unset: "on"},
	"rail":           {values: []string{"open", "collapsed"}, unset: "collapsed"},
	"sectionbuttons": {values: []string{"always", "hover"}, unset: "hover"},
	"position":       {values: []string{"on", "off"}, unset: "on"},
	"marks":          {values: []string{"show", "hide"}, unset: "show"},
	"shortcuts":      {values: []string{"on", "off"}, unset: "on"},
}

func answer(t *testing.T, r *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	preference.New(&preference.Dependencies{Log: slog.New(slog.DiscardHandler)}).Register(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

func page(t *testing.T, target string, cookies map[string]string) string {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, http.NoBody)
	for name, value := range cookies {
		r.Header.Add("Cookie", "yomihon_"+name+"="+value)
	}
	w := answer(t, r)
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s = %d", target, w.Code)
	}
	return w.Body.String()
}

// submit posts body and answers the status, where the reader is sent, and what
// each cookie the answer names is set to: "" is one taken away.
func submit(t *testing.T, body string) (status int, location string, kept map[string]string) {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/preferences", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := answer(t, r)
	kept = map[string]string{}
	for _, c := range w.Result().Cookies() {
		kept[strings.TrimPrefix(c.Name, "yomihon_")] = c.Value
		age := 31536000
		if c.Value == "" {
			age = -1
		}
		// The page's own script reads the cookie back, over plain http.
		if c.MaxAge != age || c.Path != "/" || c.SameSite != http.SameSiteLaxMode || c.HttpOnly || c.Secure {
			t.Errorf("the cookie is written as %q", c)
		}
	}
	return w.Code, w.Header().Get("Location"), kept
}

var option = regexp.MustCompile(`<label><input type="radio" name="([^"]*)" value="([^"]*)"( checked)?( data-pref-stores)?( data-pref-unset)?[^>]*> <span>(?:<span class="y-papersample"[^>]*></span> ?)?[^<]+</span></label>`)

// offered reads the choices off the page, and which value of each is in force.
func offered(t *testing.T, body string) (all map[string]choice, inForce map[string]string) {
	t.Helper()
	all, inForce = map[string]choice{}, map[string]string{}
	found := option.FindAllStringSubmatch(body, -1)
	if len(found) != strings.Count(body, `type="radio"`) {
		t.Fatalf("%d of the page's %d options have the parts of one", len(found), strings.Count(body, `type="radio"`))
	}
	for _, m := range found {
		field, value := all[m[1]], m[2]
		if m[5] != "" {
			field.unset += value
		}
		if m[3] != "" {
			inForce[m[1]] += value
		}
		if m[4] == "" {
			value = "(" + value + ")"
		}
		field.values = append(field.values, value)
		all[m[1]] = field
	}
	return all, inForce
}

func TestEveryOfferedValueIsKeptAndShownBack(t *testing.T) {
	all, _ := offered(t, page(t, "/preferences", nil))
	if diff := cmp.Diff(choices, all, cmp.AllowUnexported(choice{})); diff != "" {
		t.Fatalf("the page offers (-want +got):\n%s", diff)
	}
	for name, field := range choices {
		for _, value := range field.values {
			plain := strings.Trim(value, "()")
			want := map[string]string{name: plain}
			if plain != value {
				want[name] = ""
			}
			status, location, kept := submit(t, url.Values{name: {plain}, "next": {"/notes/A.md"}}.Encode())
			if diff := cmp.Diff(want, kept); diff != "" || status != http.StatusSeeOther || location != "/notes/A.md" {
				t.Errorf("%s=%s answers %d to %s and keeps (-want +got):\n%s", name, plain, status, location, diff)
			}
			if _, inForce := offered(t, page(t, "/preferences", kept)); inForce[name] != plain {
				t.Errorf("a reader who keeps %s=%s is shown %q", name, plain, inForce[name])
			}
		}
	}
}

func TestAStoredValueNobodyOffersReadsAsNoChoice(t *testing.T) {
	stored, want := map[string]string{}, map[string]string{}
	for name, field := range choices {
		stored[name], want[name] = "chartreuse", field.unset
	}
	if _, inForce := offered(t, page(t, "/preferences", stored)); !cmp.Equal(want, inForce) {
		t.Errorf("in force (-want +got):\n%s", cmp.Diff(want, inForce))
	}
}

func TestOneSubmissionKeepsAllItCarriesAndAResetTakesAllAway(t *testing.T) {
	all := map[string]string{}
	for name := range choices {
		all[name] = ""
	}
	for body, want := range map[string]map[string]string{
		"textsize=xl&font=sans&theme=system&lang=en": {"textsize": "xl", "font": "sans", "theme": "", "lang": "en"},
		"reset=1": all,
	} {
		status, _, kept := submit(t, body)
		if diff := cmp.Diff(want, kept); diff != "" || status != http.StatusSeeOther {
			t.Errorf("%s answers %d and keeps (-want +got):\n%s", body, status, diff)
		}
	}
}

func TestASubmissionThatIsNotWhollyUnderstoodKeepsNothing(t *testing.T) {
	refused := map[string]int{
		"next=/":                         http.StatusUnprocessableEntity,
		"textsize=xl&font=mincho":        http.StatusUnprocessableEntity,
		"textsize=xl&font=":              http.StatusUnprocessableEntity,
		"textsize=xl&font=sans&font=kai": http.StatusUnprocessableEntity,
		"theme=dark&reset=1":             http.StatusUnprocessableEntity,
		"reset=1&reset=1":                http.StatusUnprocessableEntity,
		"reset=yes":                      http.StatusUnprocessableEntity,
		"theme=dark&padding=" + strings.Repeat("x", 5000): http.StatusBadRequest,
	}
	for name := range choices {
		refused[name+"=ON"] = http.StatusUnprocessableEntity
	}
	for body, want := range refused {
		if status, _, kept := submit(t, body); status != want || len(kept) != 0 {
			t.Errorf("%.40s answers %d and keeps %v, want %d and nothing", body, status, kept, want)
		}
	}
}

// What an address may be is held where addresses are judged; here, that both
// ways in ask.
func TestTheReaderIsSentBackWhereTheyCameFrom(t *testing.T) {
	for _, tt := range []struct{ from, next, settings, back string }{
		{from: "/search?q=x", next: "/search?q=x", settings: "/preferences?from=%2Fsearch%3Fq%3Dx", back: "/search?q=x"},
		{from: `/./\evil.example`, next: "/", settings: "/preferences?from=%2F", back: "/"},
		{next: "/preferences", settings: "/preferences"},
	} {
		target := "/preferences"
		if tt.from != "" {
			target += "?from=" + url.QueryEscape(tt.from)
		}
		body := page(t, target, map[string]string{"lang": "en"})
		// The settings and the reset are two forms.
		_, own, _ := strings.Cut(body, `<main id="_y-main"`)
		if all, want := strings.Count(own, `name="next"`), strings.Count(own, `name="next" value="`+tt.next+`"`); all != 2 || want != 2 {
			t.Errorf("from %q, %d of %d forms return to %s, want both", tt.from, want, all, tt.next)
		}
		if !strings.Contains(own, `data-prefs-settings="`+tt.settings+`"`) {
			t.Errorf("from %q, a change of language does not come back to %s", tt.from, tt.settings)
		}
		if got := strings.Contains(own, `class="y-prefs__return"`); got != (tt.back != "") || !strings.Contains(own, `class="y-prefs__return" href="`+tt.back+`"`) && got {
			t.Errorf("from %q, the way back is drawn = %v, want one to %q", tt.from, got, tt.back)
		}
		if tt.from == "" {
			continue
		}
		if _, location, _ := submit(t, url.Values{"lang": {"en"}, "next": {tt.from}}.Encode()); location != tt.next {
			t.Errorf("a form naming %q sends the reader to %q, want %q", tt.from, location, tt.next)
		}
	}
}

// The page tells the reader what this browser keeps, in one written sentence.
func TestTheSentenceAboutCookiesCountsThemAll(t *testing.T) {
	kept := len(layouts.Preferences()) + 1
	for lang, sentence := range map[string]*regexp.Regexp{"en": regexp.MustCompile(`<li>Cookies: ([^<]*)</li>`), "zh-Hant": regexp.MustCompile(`<li>cookie 記著：([^<]*)</li>`)} {
		m := sentence.FindStringSubmatch(page(t, "/preferences", map[string]string{"lang": lang}))
		if m == nil {
			t.Fatalf("%s: the page does not say which cookies it keeps", lang)
		}
		if got := len(regexp.MustCompile(`, |、`).Split(m[1], -1)); got != kept {
			t.Errorf("%s: the page names %d cookies and keeps %d: %s", lang, got, kept, m[1])
		}
	}
}
