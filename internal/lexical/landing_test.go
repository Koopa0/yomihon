package lexical

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// landing is where a result's link arrives: the matched stretch, the same
// stretch grown to whole words, the far end of a match that crosses blocks,
// and the words named on either side so a browser finds this copy of it.
type landing struct {
	Prefix, Landing, Bare, End, Suffix string
	Crossing, Fence                    bool
}

func TestWhereAResultLands(t *testing.T) {
	t.Parallel()
	const (
		far    = "alpha\n\nbeta\n\ngamma opens.\n\ndelta\n\n<ruby>今日<rt>きょう</rt></ruby>は晴れ、cobaltine が続く。\n"
		words  = "The ledger records molybdenum here.\n\nA read-aloud button.\n\n今日は晴れ、cobaltine が続く。\n"
		single = "An opening about one topic.\n\n"
		thirty = "一二三四五六七八九十一二三四五六七八九十一二三四五六七八九十"
		column = "庭の隅にひっそりと咲いていたのは去年の梅雨に隣の家から分けてもらった紫陽花の株で、今年も。\n\n"
	)
	for _, tt := range []struct {
		name, body, query string
		want              landing
	}{
		// Growing to the words a match lies in.
		{"whole word", words, "molybdenum", landing{Prefix: "The ledger records", Landing: "molybdenum"}},
		{"inside a word", words, "olybden", landing{Prefix: "ledger records m", Landing: "olybdenum", Bare: "molybdenum"}},
		{"a hyphen is an edge", words, "aloud", landing{Prefix: "A read-", Landing: "aloud"}},
		{"a hyphen inside stops neither end", words, "ead-alo", landing{Prefix: "A r", Landing: "ead-aloud", Bare: "read-aloud"}},
		{"only the end that can grow", words, "れ、cobaltin", landing{Prefix: "今日は晴", Landing: "れ、cobaltine"}},
		{"every overlapping match", "The ledger holds lanthanum here.\n", `nthanu "nthanum here"`, landing{Prefix: "ledger holds la", Landing: "nthanum here", Bare: "lanthanum here"}},
		{"a term does not overlap itself", "`before ### after`\n", "##", landing{Prefix: "before", Landing: "##"}},
		{"folds that change length before it", strings.Repeat("Ⱥſ", 90) + " needle, x\n", "needle", landing{Landing: "needle"}},

		// The words beside it.
		{"a run back to the block", column, "紫陽", landing{Prefix: "庭の隅にひっそりと咲いていたのは去年の梅雨に隣の家から分けてもらった", Landing: "紫陽", Suffix: "花の株で"}},
		{"a run cut to its budget at a boundary", "零，" + thirty + "，接著紫陽。\n", "紫陽", landing{Prefix: "接著", Landing: "紫陽"}},
		{"a run past its budget to a boundary", "零，一" + thirty + "紫陽。\n", "紫陽", landing{Prefix: "一" + thirty, Landing: "紫陽"}},
		{"no run back over a line break", "零" + thirty + "  \n紫陽。\n", "紫陽", landing{Landing: "紫陽"}},
		{"nothing where a boundary stands before it", "零" + thirty + "。紫陽。\n", "紫陽", landing{Landing: "紫陽"}},
		{"a katakana dot is no boundary", "カフェオレ・ミルクコーヒー・エスプレッソ・ラテマキアート・カプチーノ紫陽・花。\n", "紫陽", landing{Prefix: "カフェオレ・ミルクコーヒー・エスプレッソ・ラテマキアート・カプチーノ", Landing: "紫陽", Suffix: "・花"}},
		{"a point inside a number is no boundary", "about 3.14 more\n", "3", landing{Prefix: "about", Landing: "3", Suffix: ".14"}},
		{"a block the page draws differently", "<ruby>今日<rt>きょう</rt></ruby>は雨模様、窓。\n", "雨模", landing{Landing: "雨模"}},

		// Words standing together win over an earlier single word.
		{"together later", single + "Here topic number 45 is.\n", "topic number 45", landing{Prefix: "Here", Landing: "topic number 45"}},
		{"together only in a heading", single + "A number.\n\n## Topic number 45\n\nUnder it.\n", "topic number 45", landing{Landing: "Topic number 45", Suffix: "Under it."}},
		{"never together", single + "The number.\n", "topic number", landing{Prefix: "opening about one", Landing: "topic"}},
		{"together only across blocks", single + "Ends on topic\n\nnumber opens.\n", "topic number", landing{Prefix: "opening about one", Landing: "topic"}},

		// Matches that cross blocks.
		{"a wrap is no crossing", "a bright\ncrimson heron\n", `"bright crimson"`, landing{Prefix: "a", Landing: "bright crimson"}},
		{"a break the fold drops is no crossing", "結尾鈷\n\n鷺在\n", "鈷", landing{Prefix: "結尾", Landing: "鈷"}},
		{"three blocks name the last", "cafe\u0301\n\n" + far, `"alpha beta gamm"`, landing{Landing: "alpha", End: "gamma", Crossing: true}},
		{"the far end grows one word", far, `"beta gamma op"`, landing{Landing: "beta", End: "gamma opens", Crossing: true}},
		{"the far end in a script without spaces", far, `"delta 今日"`, landing{Landing: "delta", End: "今日", Crossing: true}},
		{"the far end names what follows it", "鍵は銀杏\n\n並木の錠前に合う\n", "銀杏並木の錠", landing{Prefix: "鍵は", Landing: "銀杏", End: "並木の錠", Suffix: "前に合う", Crossing: true}},

		// Fences.
		{"prose before a fence", "```\nowns jobs\n```\n\nIt owns jobs now.\n", `"owns jobs"`, landing{Prefix: "It", Landing: "owns jobs"}},
		{"words only in a fence", "e\u0301e\u0301 Ｇｏの\n並行。\n\n```\nowns jobs\n```\n\nAfter.\n", `"owns jobs"`, landing{Landing: "owns jobs", Fence: true}},
		{"a run of marks stops at a fence", "ends with alpha\n\n```\nbeta\n```\n", `alpha "alpha beta"`, landing{Prefix: "ends with", Landing: "alpha"}},

		// Headings: the contents list repeats one, so the run beside it comes
		// from outside.
		{"heading, then its opening", "## 等待者在哪裡？\n\n若把 `Wait()` 與 `close()` 移回。\n", "等待", landing{Landing: "等待者在哪裡？", Suffix: "若把 Wait() 與"}},
		{"heading, unspaced opening", "## 等待者\n\n若把等待移回主程式之前會發生什麼事情呢如果一直寫下去，就這樣。\n", "等待者", landing{Landing: "等待者", Suffix: "若把等待移回主程式之前會發生什麼事情呢如果一直寫下去"}},
		{"heading before another heading", "## First\n\nIntro words here.\n\n## Where the inkwell waits\n\n## Next\n", "inkwell", landing{Prefix: "Intro words here.", Landing: "Where the inkwell waits"}},
		{"heading, opening before a link", "## The inkwell waits\n\n[Go docs](https://go.dev) explains.\n", "inkwell", landing{Landing: "inkwell waits", Suffix: "Go docs"}},
		{"heading that is the title", "# context\n\nOpening words.\n", "context", landing{Landing: "context"}},

		// Text the page changes, adds to or hides.
		{"struck sentence", "cafe\u0301。\n\n~~取消cafe\u0301工作。~~\n", "取消", landing{Landing: "取消", Suffix: "café工作"}},
		{"after a struck sentence", "~~撤回。~~取消工作。\n", "取消", landing{Landing: "取消", Suffix: "工作"}},
		{"a consumed highlight", "==取消工作。==\n", "取消", landing{Landing: "取消"}},
		{"no certain edge at a removed mark", "~~e\u0301e\u0301取消工作~~仍然。\n", "取消", landing{Landing: "取消"}},
		{"between two inserted link marks", "[甲](https://a.test)乙搜尋丙[丁](https://b.test)戊。\n", "搜尋", landing{Prefix: "乙", Landing: "搜尋", Suffix: "丙丁"}},
		{"across an inserted link mark", "[alpha](https://go.dev)beta\n", "alphabeta", landing{}},
		{"a character composed over a link mark", "[e](https://go.dev)\u0301 tail\n", "é", landing{}},
		{"a hidden copy first", "[[needle|X]] before the real needle\n", "needle", landing{Landing: "needle"}},
		{"only a hidden copy", "[[needle|X]] words\n", "needle", landing{}},
	} {
		r := soleResult(t, newIndex(noteAt("Notes/context.md", tt.body)), tt.query)
		if tt.want.Bare == "" {
			tt.want.Bare = tt.want.Landing
		}
		got := landing{r.LandingPrefix, r.Landing, r.LandingBare, r.LandingEnd, r.LandingSuffix, r.BlockCrossing, r.FromFence}
		if diff := cmp.Diff(tt.want, got); diff != "" {
			t.Errorf("%s: Search(%q) landing mismatch (-want +got):\n%s", tt.name, tt.query, diff)
		}
	}
}

func TestALeadIsThePassageHoldingTheHit(t *testing.T) {
	t.Parallel()
	written := func(runs []ExcerptRun) string {
		var b strings.Builder
		for _, r := range runs {
			switch {
			case r.Hit:
				b.WriteString("[" + r.Text + "]")
			case r.Deleted:
				b.WriteString("~" + r.Text + "~")
			default:
				b.WriteString(r.Text)
			}
		}
		return b.String()
	}
	long := strings.Repeat("filler ", 60)
	for _, tt := range []struct {
		name, body, query, lead, near string
		code                          bool
	}{
		{name: "from its sentence on", body: "First we greet. Then cache is hard. After that more.\n", query: "cache", lead: "…Then [cache] is hard. After that more."},
		{name: "a fullwidth stop", body: "這是第一句。快取失效。第三句。\n", query: "快取", lead: "…[快取]失效。第三句。"},
		{name: "the paragraph, not the heading or its neighbours", body: "## About cache\n\nNothing.\n\nThe cache is here.\n\nA third.\n", query: "cache", lead: "The [cache] is here."},
		{name: "only a heading", body: "## About cache\n\nNothing.\n", query: "cache"},
		{name: "one list item", body: "- first\n- the cache item\n- third\n", query: "cache", lead: "the [cache] item"},
		{name: "one line of code", body: "none\n\n```go\nx := 1\nfunc cache() {}\n```\n", query: "x", lead: "[x] := 1…", code: true},
		{name: "a link's display", body: "See [[lru-cache|手寫 LRU cache]] for ~~the~~ details.\n", query: "cache", lead: "See 手寫 LRU [cache] for ~the~ details."},
		{name: "words under the heading they stand together in", body: "A topic.\n\n## Topic number 45\n\nUnder topic 45.\n", query: "topic number 45", lead: "Under [topic] [45]."},
		{
			name: "far into a sentence", body: "Every sentence like this one wanders before it reaches the cache, and ends.\n", query: "cache",
			lead: "Every sentence like this one wanders before it reaches the [cache], and ends.", near: "…reaches the [cache], and ends.",
		},
		{
			name: "far into a run with no stop", body: long + "deep semantic\nretrieval marker " + long, query: `"semantic retrieval"`,
			lead: "…" + strings.Repeat("filler ", 17) + "deep [semantic retrieval] marker" + strings.Repeat(" filler", 13) + "…",
			near: "…filler deep [semantic retrieval] marker" + strings.Repeat(" filler", 8) + "…",
		},
	} {
		got := soleResult(t, newIndex(noteAt("Notes/q.md", tt.body)), tt.query).Lead
		if written(got.Runs) != tt.lead || written(got.Near) != tt.near || got.Code != tt.code {
			t.Errorf("%s: lead %q, near %q, code %t; want %q, %q, %t", tt.name, written(got.Runs), written(got.Near), got.Code, tt.lead, tt.near, tt.code)
		}
	}
}
