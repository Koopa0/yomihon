package lexical

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestWhereAResultLands(t *testing.T) {
	t.Parallel()
	const (
		far    = "alpha\n\nbeta\n\ngamma opens.\n\ndelta\n\n<ruby>今日<rt>きょう</rt></ruby>は晴れ、cobaltine が続く。\n"
		words  = "The ledger records molybdenum here.\n\nA read-aloud button.\n\n今日は晴れ、cobaltine が続く。\n"
		single = "An opening about one topic.\n\n"
		ruby   = "<ruby>今日<rt>きょう</rt></ruby>は雨模様、<ruby>窓<rt>まど</rt></ruby>を<ruby>開<rt>あ</rt></ruby>ける。\n"
		thirty = "一二三四五六七八九十一二三四五六七八九十一二三四五六七八九十"
		column = "庭の隅にひっそりと咲いていたのは去年の梅雨に隣の家から分けてもらった紫陽花の株で、今年も。\n\n"
	)
	for _, tt := range []struct {
		name, body, query string
		want              Landing
	}{
		// Growing to the words a match lies in.
		{"whole word", words, "molybdenum", Landing{Prefix: "The ledger records", Start: "molybdenum"}},
		{"inside a word", words, "olybden", Landing{Prefix: "ledger records m", Start: "olybdenum"}},
		{"a hyphen is an edge", words, "aloud", Landing{Prefix: "A read-", Start: "aloud"}},
		{"a hyphen inside stops neither end", words, "ead-alo", Landing{Prefix: "A r", Start: "ead-aloud"}},
		{"only the end that can grow", words, "れ、cobaltin", Landing{Prefix: "今日は晴", Start: "れ、cobaltine"}},
		{"every overlapping match", "The ledger holds lanthanum here.\n", `nthanu "nthanum here"`, Landing{Prefix: "ledger holds la", Start: "nthanum here"}},
		{"a term does not overlap itself", "`before ### after`\n", "##", Landing{Prefix: "before", Start: "##"}},
		{"folds that change length before it", strings.Repeat("Ⱥſ", 90) + " needle, x\n", "needle", Landing{Start: "needle"}},

		// The words beside it.
		{"a run back to the block", column, "紫陽", Landing{Prefix: "庭の隅にひっそりと咲いていたのは去年の梅雨に隣の家から分けてもらった", Start: "紫陽", Suffix: "花の株で"}},
		{"a run cut to its budget at a boundary", "零，" + thirty + "，接著紫陽。\n", "紫陽", Landing{Prefix: "接著", Start: "紫陽"}},
		{"a run past its budget to a boundary", "零，一" + thirty + "紫陽。\n", "紫陽", Landing{Prefix: "一" + thirty, Start: "紫陽"}},
		{"no run back over a line break", "零" + thirty + "  \n紫陽。\n", "紫陽", Landing{Start: "紫陽"}},
		{"nothing where a boundary stands before it", "零" + thirty + "。紫陽。\n", "紫陽", Landing{Start: "紫陽"}},
		{"a katakana dot is no boundary", "カフェオレ・ミルクコーヒー・エスプレッソ・ラテマキアート・カプチーノ紫陽・花。\n", "紫陽", Landing{Prefix: "カフェオレ・ミルクコーヒー・エスプレッソ・ラテマキアート・カプチーノ", Start: "紫陽", Suffix: "・花"}},
		{"a point inside a number is no boundary", "about 3.14 more\n", "3", Landing{Prefix: "about", Start: "3", Suffix: ".14"}},
		{"beside a footnote's number", "The curlew[^1] called.\n\n[^1]: n\n", "curlew", Landing{Prefix: "The", Start: "curlew1"}},
		{"across a footnote's number", "白鷺[^1]飛走了。\n\n[^1]: n\n", "白鷺飛走", Landing{Start: "白鷺"}},
		{"after a callout's label", "> [!tip] 甲乙，丙丁搜尋\n", "搜尋", Landing{Prefix: "，丙丁", Start: "搜尋"}},

		// Readings, which the page writes among the words and a reader may hide.
		{"beside a reading", ruby, "雨模", Landing{Prefix: "今日は", Start: "雨模", Suffix: "様", Read: &Landing{Prefix: "今日きょうは", Start: "雨模", Suffix: "様"}}},
		{"across readings", ruby, "窓を開け", Landing{Prefix: "今日は雨模様、", Start: "窓を開け", Suffix: "る", Read: &Landing{Prefix: "今日きょうは雨模様、", Start: "窓まどを開あけ", Suffix: "る"}}},
		{"a word by its reading", ruby, "きょう", Landing{Start: "今日", Suffix: "は雨模様", Read: &Landing{Start: "今日きょう", Suffix: "は雨模様"}}},
		{"a verb by its reading", ruby, "あける", Landing{Prefix: "今日は雨模様、窓を", Start: "開ける", Read: &Landing{Prefix: "今日きょうは雨模様、窓まどを", Start: "開あける"}}},

		// Words standing together win over an earlier single word.
		{"together later", single + "Here topic number 45 is.\n", "topic number 45", Landing{Prefix: "Here", Start: "topic number 45"}},
		{"together only in a heading", single + "A number.\n\n## Topic number 45\n\nUnder it.\n", "topic number 45", Landing{Start: "Topic number 45", Suffix: "Under it."}},
		{"never together", single + "The number.\n", "topic number", Landing{Prefix: "opening about one", Start: "topic"}},
		{"together only across blocks", single + "Ends on topic\n\nnumber opens.\n", "topic number", Landing{Prefix: "opening about one", Start: "topic"}},

		// Matches that cross blocks.
		{"a wrap is no crossing", "a bright\ncrimson heron\n", `"bright crimson"`, Landing{Prefix: "a", Start: "bright crimson"}},
		{"a break the fold drops is no crossing", "結尾鈷\n\n鷺在\n", "鈷", Landing{Prefix: "結尾", Start: "鈷"}},
		{"three blocks name the last", "cafe\u0301\n\n" + far, `"alpha beta gamm"`, Landing{Start: "alpha", End: "gamma"}},
		{"the far end grows one word", far, `"beta gamma op"`, Landing{Start: "beta", End: "gamma opens"}},
		{"the far end in a script without spaces", far, `"delta 今日"`, Landing{Start: "delta", End: "今日"}},
		{"the far end names what follows it", "鍵は銀杏\n\n並木の錠前に合う\n", "銀杏並木の錠", Landing{Prefix: "鍵は", Start: "銀杏", End: "並木の錠", Suffix: "前に合う"}},

		// Fences.
		{"prose before a fence", "```\nowns jobs\n```\n\nIt owns jobs now.\n", `"owns jobs"`, Landing{Prefix: "It", Start: "owns jobs"}},
		{"words only in a fence", "e\u0301e\u0301 Ｇｏの\n並行。\n\n```\nowns jobs\n```\n\nAfter.\n", `"owns jobs"`, Landing{Start: "owns jobs"}},
		{"a run of marks stops at a fence", "ends with alpha\n\n```\nbeta\n```\n", `alpha "alpha beta"`, Landing{Prefix: "ends with", Start: "alpha"}},

		// Headings: the contents list repeats one, so the run beside it comes
		// from outside.
		{"heading, then its opening", "## 等待者在哪裡？\n\n若把 `Wait()` 與 `close()` 移回。\n", "等待", Landing{Start: "等待者在哪裡？", Suffix: "若把 Wait() 與"}},
		{"heading, unspaced opening", "## 等待者\n\n若把等待移回主程式之前會發生什麼事情呢如果一直寫下去，就這樣。\n", "等待者", Landing{Start: "等待者", Suffix: "若把等待移回主程式之前會發生什麼事情呢如果一直寫下去"}},
		{"heading before another heading", "## First\n\nIntro words here.\n\n## Where the inkwell waits\n\n## Next\n", "inkwell", Landing{Prefix: "Intro words here.", Start: "Where the inkwell waits"}},
		{"heading, opening before a link", "## The inkwell waits\n\n[Go docs](https://go.dev) explains.\n", "inkwell", Landing{Start: "The inkwell waits", Suffix: "Go docs"}},
		{"heading that is the title", "# context\n\nOpening words.\n", "context", Landing{Start: "context"}},

		// Text the page changes, adds to or hides.
		{"struck sentence", "cafe\u0301。\n\n~~取消cafe\u0301工作。~~\n", "取消", Landing{Start: "取消", Suffix: "café工作"}},
		{"after a struck sentence", "~~撤回。~~取消工作。\n", "取消", Landing{Prefix: "撤回。", Start: "取消", Suffix: "工作"}},
		{"inside a highlight", "==取消工作。==\n", "取消", Landing{Start: "取消", Suffix: "工作"}},
		{"past the end of a struck run", "~~e\u0301e\u0301取消工作~~仍然。\n", "取消", Landing{Prefix: "éé", Start: "取消", Suffix: "工作仍然"}},
		{"between two inserted link marks", "[甲](https://a.test)乙搜尋丙[丁](https://b.test)戊。\n", "搜尋", Landing{Prefix: "乙", Start: "搜尋", Suffix: "丙丁"}},
		{"across an inserted link mark", "[alpha](https://go.dev)beta\n", "alphabeta", Landing{Start: "alpha"}},
		{"a copy the page hides", "[[needle|X]] before the real needle\n", "needle", Landing{Prefix: "before the real", Start: "needle"}},
		{"only a hidden copy", "[[needle|X]] words\n", "needle", Landing{}},
	} {
		got := soleResult(t, newIndex(noteAt("Notes/context.md", tt.body)), tt.query).Landing
		if diff := cmp.Diff(tt.want, got); diff != "" {
			t.Errorf("%s: Search(%q) landing mismatch (-want +got):\n%s", tt.name, tt.query, diff)
		}
	}
}

func TestALeadIsThePassageHoldingTheHit(t *testing.T) {
	t.Parallel()
	written := func(runs []Run) string {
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
		{name: "only a heading", body: "## About cache\n\nNothing.\n", query: "cache", lead: "About [cache]"},
		{name: "one list item", body: "- first\n- the cache item\n- third\n", query: "cache", lead: "the [cache] item"},
		{name: "one line of code", body: "none\n\n```go\nx := 1\n\tfunc cache() {}\ny := 2\n```\n", query: "cache", lead: "func [cache]() {}", code: true},
		{name: "a link's display", body: "See [[lru-cache|手寫 LRU cache]] for ~~the~~ details.\n", query: "cache", lead: "See 手寫 LRU [cache] for ~the~ details."},
		{name: "words matched by their readings", body: "いい天気。<ruby>窓<rt>まど</rt></ruby>を<ruby>開<rt>あ</rt></ruby>ける。\n", query: "まどをあけ", lead: "…[窓を開け]る。"},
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
