package main

import (
	"html"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// TestASearchResultNamesTextTheNotesPageShowsSideBySide follows every result
// to its note. A text fragment asks the browser for words standing beside each
// other on the page; one built from the source instead matches nothing there
// and opens the note at its top.
func TestASearchResultNamesTextTheNotesPageShowsSideBySide(t *testing.T) {
	t.Parallel()
	const heading = "## Where the inkwell waits\n\n"
	for _, tt := range []struct {
		name, body, query string
		// context is whether the result has to name the words beside the match.
		context bool
	}{
		{"plain", "Intro.\n\n" + heading + "The shelf keeps it dry.\n", "inkwell", true},
		{"prose before a heading that ends its section", "Intro words here.\n\n" + heading + "## Next\n", "inkwell", false},
		{"entity", heading + "Tom &amp; Jerry run.\n", "inkwell", true},
		{"entity in the block before", "## First\n\nTom &amp; Jerry run.\n\n" + heading + "## Next\n", "inkwell", true},
		{"entity in the heading", "## X &amp; place\n\nThe shelf keeps it dry.\n", "place", true},
		{"escape", heading + "The snake\\_case name.\n", "inkwell", true},
		{"external link", heading + "[Go docs](https://go.dev) explains it.\n", "inkwell", true},
		{"autolink", heading + "<https://go.dev> explains it.\n", "inkwell", true},
		{"bare address", heading + "www.example.com explains it.\n", "inkwell", true},
		{"missing local link", heading + "[notes](Missing.md) explains it.\n", "inkwell", true},
		{"between links", "[甲](https://a.test)乙搜尋丙[丁](https://b.test)戊。\n", "搜尋", true},
		{"after a combining mark", "cafe\u0301 [乙](https://go.dev)丙搜尋尾。\n", "搜尋", true},
		{"link ending the block before", "## Earlier\n\nPrior words [x](https://go.dev)\n\n" + heading + "## Next\n", "inkwell", false},
		{"link ending the heading", "## Where the inkwell [waits](https://go.dev)\n\nThe shelf keeps it dry.\n", "inkwell", false},
		{"opening that also starts the note", "Shared opening words.\n\n## Zebra place\n\nShared opening words again.\n", "zebra", false},
		{"struck words", "The ~~old~~ inkwell waits.\n", "inkwell", false},
		{"entity inside the match", "Tom &amp; Jerry run.\n", `"Tom & Jerry"`, false},
		{"title after a comment", "%% prefatory %%\n# Note\n\nOpening words.\n", "note", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			site := siteOf(t, map[string]string{"Notes/Note.md": tt.body})
			results := readingPage(t, site, "/search/results?"+url.Values{"q": {tt.query}}.Encode())
			rows := regexp.MustCompile(`<a class="y-found__item" href="([^"]+)">`).FindAllStringSubmatch(results, -1)
			if len(rows) != 1 {
				t.Fatalf("the search finds %d rows, want one", len(rows))
			}
			address, directive, ok := strings.Cut(html.UnescapeString(rows[0][1]), "#:~:text=")
			if address != "/notes/Notes/Note.md" || !ok {
				t.Fatalf("the result leads to %q, want the note and a place in it", rows[0][1])
			}
			_, article, _ := strings.Cut(readingPage(t, site, address), "y-article")
			article, _, _ = strings.Cut(article, "</article>")
			_, article, _ = strings.Cut(article, ">")
			assertSideBySide(t, directive, words(article), tt.context)
		})
	}
}

// assertSideBySide reads a text directive, [prefix-,]start[,end][,-suffix],
// and looks for it in the text of the page.
func assertSideBySide(t *testing.T, directive, article string, context bool) {
	t.Helper()
	const between = `\s*`
	pattern, beside := "", false
	for i, part := range strings.Split(directive, ",") {
		prefix, isPrefix := strings.CutSuffix(part, "-")
		suffix, isSuffix := strings.CutPrefix(part, "-")
		term := part
		switch {
		case isPrefix:
			term, beside = prefix, true
		case isSuffix:
			term, beside = suffix, true
			pattern += between
		case i > 0 && !strings.HasSuffix(pattern, between):
			pattern += ".*"
		}
		decoded, err := url.PathUnescape(term)
		if err != nil || strings.TrimSpace(decoded) == "" {
			t.Fatalf("the directive %q holds an empty or broken term: %v", directive, err)
		}
		pattern += regexp.QuoteMeta(strings.Join(strings.Fields(decoded), " "))
		if isPrefix {
			pattern += between
		}
	}
	if context && !beside {
		t.Errorf("the directive %q names nothing beside the match", directive)
	}
	if !regexp.MustCompile(pattern).MatchString(article) {
		t.Errorf("the page does not show %q side by side: %s", directive, article)
	}
}
