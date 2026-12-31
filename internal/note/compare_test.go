package note_test

import (
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestTheComparePageKeepsEachNoteToItsColumn(t *testing.T) {
	const words = "Words[^one], [[は]], and [that part](#ledger).\n\n## Ledger\n\n### Entry\n\n[^one]: A footnote.\n"
	const slots = "slug: x\ntitle: T\npatterns:\n  - id: p1\n    template: \"{A}\"\n    gloss_zh: \"{A}\"\n    slots:\n" +
		"      A: {label_zh: \"甲\", color: topic, fills: [{jp: 一, reading: いち, zh: 一}, {jp: 二, reading: に, zh: 二}]}\n"
	h := open(t, writeNotes(t, map[string]string{
		"Concepts/japanese/は.md": "---\ntype: concept\n---\nMarks the topic.\n",
		"Writing/One.md":         "---\ntype: lesson\nlang: en\nslug: one\ndraft: true\n---\n# One\n\n" + words,
		"Writing/Two.md":         "---\ntype: lesson\nlang: zh-Hant\nslug: two\n---\n# Two\n\n" + words,
		"System/slots/one.yaml":  "lesson: One\n" + strings.Replace(slots, "slug: x", "slug: one", 1),
		"System/slots/two.yaml":  "lesson: Two\n" + strings.Replace(slots, "slug: x", "slug: two", 1),
	}), rules(t))
	body := page(t, h, "/compare/Writing/One.md?with=Writing%2FTwo.md")
	names := func(re, in string) []string {
		var found []string
		for _, m := range regexp.MustCompile(re).FindAllStringSubmatch(in, -1) {
			found = append(found, strings.Fields(m[1])...)
		}
		return found
	}
	all := names(` id="([^"]*)"`, body)
	slices.Sort(all)
	if once := slices.Compact(slices.Clone(all)); len(once) != len(all) {
		t.Errorf("two things on the page share a name: %v", all)
	}
	for _, column := range []struct{ from, to, holds, title, draft string }{
		{`id="compare-a"`, `id="compare-b"`, `href="/notes/Writing/One.md"`, `<h2 id="a-one"`, "data-note-draft"},
		{`id="compare-b"`, "</main>", `href="/notes/Writing/Two.md"`, `<h2 id="b-two"`, ""},
	} {
		words := between(t, body, column.from, column.to)
		holds(t, column.from, words, column.holds, column.title, "y-slotcard", column.draft)
		if got := strings.Contains(words, "data-note-draft"); got != (column.draft != "") {
			t.Errorf("the column %s is marked a draft = %v", column.from, got)
		}
		inside := names(` id="([^"]*)"`, words)
		addressed := names(` href="#([^"]*)"`, words)
		if len(addressed) < 3 {
			t.Fatalf("the column %s addresses only %v", column.from, addressed)
		}
		for _, address := range append(addressed, names(` (?:for|form|list|headers|popovertarget|aria-[a-z]*(?:by|controls|owns|details|descendant|flowto|errormessage))="([^"]*)"`, words)...) {
			to, err := url.PathUnescape(address)
			if err != nil || !slices.Contains(inside, to) {
				t.Errorf("the column %s addresses %q, which is not in it", column.from, to)
			}
		}
	}

	for _, target := range []string{"", "?with=Writing%2FOne.md", "?with=Writing%2FNobody.md", "?with=System%2Fslots%2Fone.yaml"} {
		got := serve(t, h, "/compare/Writing/One.md"+target)
		if got.Code != http.StatusFound || got.Header().Get("Location") != "/notes/Writing/One.md" || got.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("GET /compare/Writing/One.md%s = %d %v, want the one note, and never cached", target, got.Code, got.Header())
		}
	}
}

func TestANoteOffersItsOneTranslationBesideIt(t *testing.T) {
	lesson := func(lang, more string) string {
		return "---\ntype: lesson\nlang: " + lang + "\n" + more + "---\nwords\n"
	}
	h := open(t, writeNotes(t, map[string]string{
		"Writing/Alpha.md": lesson("en", ""), "Writing/Alphazh.md": lesson("zh-Hant", "based_on: \"[[Alpha]]\"\n"),
		"Writing/Beta.md": lesson("en", ""), "Writing/Betazh.md": lesson("zh-Hant", ""),
		"Writing/Gamma.md": lesson("en", ""), "Writing/Gammalong.md": lesson("en", ""),
		"Writing/Delta.md": lesson("en", ""), "Writing/Deltazh.md": lesson("zh-Hant", ""), "Writing/Deltaja.md": lesson("ja", ""),
		"Writing/Zeta.md": lesson("en", ""), "Writing/Zetazh.md": lesson("zh-Hant", ""), "Writing/Zetaja.md": lesson("ja", "based_on: \"[[Zeta]]\"\n"),
		"Writing/Epsone.md": lesson("en", ""), "Writing/Epstwo.md": lesson("en", ""), "Writing/Epszh.md": lesson("zh-Hant", ""),
		"Writing/Eps.md": lesson("en", "based_on:\n  - Epsone\n  - Epstwo\n"),
	}), rules(t))
	for name, want := range map[string]string{
		"Alpha": "Alphazh", "Alphazh": "Alpha", // declared
		"Beta": "Betazh", "Betazh": "Beta", // named alike, in two languages
		"Gamma": "",       // both in one language
		"Delta": "",       // two candidates
		"Zeta":  "Zetaja", // two candidates, one of them declared
		"Eps":   "",       // two sources declared
	} {
		got := ""
		if m := regexp.MustCompile(`href="/compare/Writing/` + name + `\.md\?with=Writing%2F([^".]*)`).FindStringSubmatch(page(t, h, "/notes/Writing/"+name+".md")); m != nil {
			got = m[1]
		}
		if got != want {
			t.Errorf("%s offers %q beside it, want %q", name, got, want)
		}
	}
}
