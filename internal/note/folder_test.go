package note_test

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestAFolderPageShowsWhatTheFolderHolds(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{
		"README.md":       "# 技術自學\n",
		"教案/README.md":    "# Lessons\n\nWhat they say, **frozen**, in [the guide][guide].\n\n## More\n\n[guide]: https://example.com/guide\n",
		"教案/第十課.md":       "words\n",
		"教案/第二課.md":       "---\ntype: writing\ndraft: true\n---\n# 空氣\n",
		"教案/a/one.md":     "words\n",
		"教案/b/two.md":     "words\n",
		"short/README.md": "# Short\n\nOnly this paragraph. ![[c.html]]\n",
		"short/c.html":    "<p>drawn</p>",
		"listy/README.md": "# Listy\n\n- one\n",
	}), nil)
	body := page(t, h, "/folders/教案")
	holds(t, "the folder page", body, `<a href="/">技術自學</a>`, "What they say, <strong>frozen</strong>", `href="https://example.com/guide"`, `href="/notes/%E6%95%99%E6%A1%88/README.md"`)
	lacks(t, "the folder page", body, `>Lessons</span>`)
	var rows []string
	for _, row := range strings.Split(body, "data-list-row")[1:] {
		row, _, _ = strings.Cut(row, "</a>")
		name := regexp.MustCompile(`>(空氣|第十課|a|b)<`).FindStringSubmatch(row)
		if name == nil {
			t.Errorf("a row names nothing the folder holds: %s", row)
			continue
		}
		if strings.Contains(row, `<span class="y-lrow__tag">草稿</span>`) {
			name[1] += " (draft)"
		}
		rows = append(rows, name[1])
	}
	if got := strings.Join(rows, ", "); got != "a, b, 空氣 (draft), 第十課" {
		t.Errorf("the folder page lists %q, want its folders and then its notes, in the order of their numbers", got)
	}
	short := page(t, h, "/folders/short")
	holds(t, "a folder whose README is one paragraph", short, "Only this paragraph.")
	lacks(t, "a folder whose README is one paragraph", short, "y-cover__more", "<iframe")
	listy := page(t, h, "/folders/listy")
	holds(t, "a folder whose README opens on no paragraph", listy, ">Listy</span>")
	lacks(t, "a folder whose README opens on no paragraph", listy, "y-cover")

	fragment := serve(t, h, "/folders/教案?fragment=1")
	holds(t, "the list alone", fragment.Body.String(), "data-list-row")
	lacks(t, "the list alone", fragment.Body.String(), "<html")
	if got := fragment.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("the list alone may be cached: Cache-Control = %q", got)
	}
}

func TestTheIndexPageNamesAMapInItsOwnLanguage(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{"Maps/Map.md": "---\ntype: topic-map\nlang: ja\n---\n# Title\n\n## Branch\n\n- [[Somewhere]]\n"}), rules(t))
	holds(t, "the index page", page(t, h, "/indexes"), `<span class="y-row__title" lang="ja">Title</span>`)
}

func TestTheJournalOpensOnTheMonthTheAddressNames(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{"Diary/2026-07-31.md": "words\n"}), rules(t))
	today := time.Now().Format("2006-01")
	for query, want := range map[string]string{"?month=2026-07": "2026-07", "": today, "?month=banana": today} {
		got := map[string]bool{}
		for _, m := range regexp.MustCompile(`data-journal-day="(\d{4}-\d{2})-`).FindAllStringSubmatch(page(t, h, "/journal"+query), -1) {
			got[m[1]] = true
		}
		if len(got) != 1 || !got[want] {
			t.Errorf("GET /journal%s draws days of %v, want only %s", query, got, want)
		}
	}
	holds(t, "July", page(t, h, "/journal?month=2026-07"), `href="/notes/Diary/2026-07-31.md"`)
}
