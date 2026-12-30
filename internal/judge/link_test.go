package judge

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// citing is the note whose body the tables here vary.
const citing = "Notes/Citing.md"

// TestLinks holds which links in a note are reported: only what the page makes
// a link of, and only where it leads nowhere.
func TestLinks(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"Notes/Other note.md": "", "Notes/caf\u00e9.md": "", "Notes/lab/code/main.go": "", "Areas/Deep/Page.md": "",
		"A/Shared/Twin.md": "", "B/Shared/Twin.md": "",
		".gitignore": "drafts/\n", "drafts/plan.md": "", "drafts/figure.png": "", "node_modules/pkg/README.md": "",
		"env/pyvenv.cfg": "", "env/lib/README.md": "", ".claude/skills/SKILL.md": "", "Notes/.config/notes.md": "", ".hidden.md": "",
		"Notes/Titled.md": "%%\n# Hidden heading\n%%\n\n# Real title\n", "Notes/Overlap.md": "%%\n# Real title\n%%\n",
		"Notes/Declared.md": "---\ntitle: Written title\n---\n",
	}
	for body, want := range map[string][]string{
		// Escapes, comments and code.
		`\[[a]] \![[b]] \\[[c]] \\\[[d]]`:                           {"link.broken c"},
		`\<!-- [[a]] --> ` + "`<!--` [[b]] `[[c]]`":                 {"link.broken a", "link.broken b"},
		"[[a]]\n```\n%%\n[[b]]\n```\n[[c]]\n":                       {"link.broken a", "link.broken c"},
		"[[a]]\n> <!-- [[b]]\n> text\n\n[[c]]":                      {"link.broken a", "link.broken c"},
		"- Item\n  <!-- [[a]]\n  text\n\n[[b]]":                     {"link.broken b"},
		"%% [[a]] [b](b.md) `Notes/c.md` %%\n[[d]] <!-- [[e]]\n-->": {"link.broken d"},
		"pairs [[1,2],[1,100]]":                                     nil,
		// Names, by the end of a path too, and a heading only the author sees.
		"[[Deep/Page]] [[Nope/Page]] [[Shared/Twin]]":         {"link.broken Nope/Page", "link.broken Shared/Twin"},
		"[[Real title]] [[Hidden heading]] [[Written title]]": {"link.broken Hidden heading", "link.title_not_alias Real title", "link.title_not_alias Written title"},
		// Markdown paths start at the note, and are exact.
		"[a](Other%20note.md) [b](cafe%CC%81.md) [c](../Areas/Deep/Page.md)":         nil,
		"[a](Areas/Deep/Page.md) [b](Page.md) [c](other%20note.md)":                  {"link.broken.path Areas/Deep/Page.md", "link.broken.path Page.md", "link.broken.path other%20note.md"},
		"[a](a.MD) [b](b.markdown) [d](d.md?at=1#part)":                              {"link.broken.path a.MD", "link.broken.path b.markdown", "link.broken.path d.md"},
		"[a](Bad%2.md) [b](https://host/b.md) [c](picture.pdf) [d](lab/) [e](gone/)": nil,
		"[a](../../Outside.md)":                                                 {"link.broken.path ../../Outside.md (info)"},
		"`Notes/a.md` `Notes/Reading list/b.MD`":                                {"link.broken.path Notes/Reading list/b.MD", "link.broken.path Notes/a.md"},
		"`git show main:docs/a.md` `Reading list/b.md` `Notes/c%20c.md` `d.md`": nil,
		// What the scan leaves out is not known to be missing.
		"[a](../drafts/plan.md) [b](../node_modules/pkg/README.md) [c](../env/lib/README.md) ![d](../drafts/figure.png)":  nil,
		"[a](../.claude/skills/SKILL.md) [b](.config/notes.md) [c](../.hidden.md) `.claude/skills/SKILL.md` `.hidden.md`": nil,
	} {
		got := said(findings(t, folder{files: with(files, body)}.write(t)), "link.", "collision.")
		if diff := cmp.Diff(want, got, sorted); diff != "" {
			t.Errorf("%s\n(-want +got):\n%s", body, diff)
		}
	}
}

// with adds the citing note to files.
func with(files map[string]string, body string) map[string]string {
	all := map[string]string{citing: body}
	maps.Copy(all, files)
	return all
}

// TestAddresses holds what a link and an excerpt can reach inside a note. A link
// lands on whatever has an id on the page; an excerpt is cut to a whole section,
// so it asks for a heading of the note's own.
func TestAddresses(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"Notes/Dup.md": "", "Other/Dup.md": "", "Notes/shot.png": "",
		"Notes/BOM.md":  "\ufeff---\r\ntitle: B\r\n---\r\n# First\n",
		"Notes/Host.md": "![[Inner]]\n\n## Own\n![[Halves#Left]]\n", "Notes/Inner.md": "## Inside\n![[Deeper]]\n", "Notes/Deeper.md": "## Deep\n",
		"Notes/Halves.md": "## Left\n### Low\n## Right\n",
		"Notes/T.md": `# Top

## Real, section!
words ^blk1

### Child

## Twice

## Twice

## Twice

> ## Quoted
>
> Quoted under
> ===

- ## Listed

Setext <u title="<">under</u>
second line
===

## About [[Other|Bar]]
## Y` + "\u030a" + `
## What's new?
## Noted^[aside]
## Marked ^mark
## 基本觀念 {sequence=primary}
## 宣告 ` + "`{sequence=primary}`" + `

    ` + "```" + `

## After an example

| cell | row | ^tabled

> quoted words ^quoted

` + "```" + `
    ` + "```" + `
## Fenced
code ^fenced

Fenced under
===
` + "```" + `

<div>
## Blocked
</div>

%%
## Hidden
%%

<pre/>
## After pre
`,
	}
	for _, tt := range []struct {
		address     string
		link, embed bool // whether each reaches it
	}{
		{"T#Real, section!", true, true},
		{"T#REAL section", true, true},
		{"T#real-section", true, true},
		{"T#Nowhere", false, false},
		{"T#Twice", true, true},
		{"T#twice-3", true, false},
		{"T#twice-4", false, false},
		{"T#Quoted", true, false},
		{"T#Quoted under", true, false},
		{"T#Listed", true, false},
		{"T#setext-u-title-under-second-line", true, true},
		{"T#About Bar", true, true},
		{"T#About Other Bar", false, false},
		{"T#\u1e99", true, true}, // the same heading, composed
		{"T#\u0232", false, false},
		{"T#whats-new", true, false},
		{"T#Noted", true, true},
		{"T#Noted aside", false, false},
		{"T#Marked", true, true},
		{"T#Marked ^mark", false, false},
		{"T#基本觀念", true, true},
		{"T#基本觀念 {sequence=primary}", false, false},
		{"T#宣告 {sequence=primary}", true, true},
		{"T#After an example", true, true},
		{"T#Fenced", true, false},
		{"T#Fenced under", true, false},
		{"T#Blocked", true, false},
		{"T#Hidden", false, false},
		{"T#After pre", true, false},
		{"T#Top#Real section#Child", true, true},
		{"T#Real section#Child", true, true},
		{"T#Twice#Child", false, false},
		{"T#^blk1", true, true},
		{"T^BLK1", true, true},
		{"T#^mark", true, true},
		{"T#^quoted", true, true},
		{"T#^tabled", false, false},
		{"T#^fenced", false, false},
		{"T#^gone", false, false},
		{"T^gone#Real section", false, false},
		{"BOM#First", true, true},
		// An embedded note brings its headings, one level deep, and one embedded
		// by section brings that section's.
		{"Host#Inside", true, false},
		{"Host#Deep", false, false},
		{"Host#Own#Right", false, false},
		{"Host#Low", true, false},
		{"Host#Right", false, false},
		// Another rule's to report, or nobody's.
		{"Ghost#Part", true, true},
		{"Dup#Part", true, true},
		{"shot.png#Part", true, true},
		{"#Nowhere", true, true},
		{"T", true, true},
	} {
		kind := "section_missing "
		if strings.Contains(tt.address, "^") && !strings.HasPrefix(tt.address, "T#Marked") {
			kind = "block_missing "
		}
		var want []string
		if !tt.embed {
			want = append(want, "embed."+kind+tt.address)
		}
		if !tt.link {
			want = append(want, "link."+kind+tt.address)
		}
		body := "[[" + tt.address + "|shown]]\n![[" + tt.address + "]]\n"
		got := said(findings(t, folder{files: with(files, body)}.write(t)), "link.section", "link.block", "embed.")
		if diff := cmp.Diff(want, got, sorted); diff != "" {
			t.Errorf("%s (-want +got):\n%s", tt.address, diff)
		}
	}
}

// TestMarkdownAddresses holds the same places reached by a Markdown link, which
// also has the browser's own #top and an address in its own note.
func TestMarkdownAddresses(t *testing.T) {
	t.Parallel()

	files := map[string]string{"Notes/T.md": "## What's new?\n\ntext ^kept\n", "Notes/p.png": "", "Notes/Ring.md": "![[Citing]]\n"}
	body := "[a](T.md#whats-new) [b](T.md#What%27s%20new%3F) [c](T.md#top) [d](T.md#) [e](#here) [f](#top) [g](T.md#^kept)\n" +
		"[h](T.md#nope) [i](T.md#^lost) [j](#gone) [k](Gone.md#part) [l](p.png#page=2) [m](Ring.md#here) [n](Ring.md#nope)\n\n## Here\n\n![[Ring]]\n"
	want := []string{"link.section_missing #gone", "link.section_missing Ring.md#nope", "link.section_missing T.md#nope", "link.block_missing T.md#^lost"}
	got := said(findings(t, folder{files: with(files, body)}.write(t)), "link.section", "link.block")
	if diff := cmp.Diff(want, got, sorted); diff != "" {
		t.Errorf("(-want +got):\n%s", diff)
	}
}

// TestImages holds which images are reported missing.
func TestImages(t *testing.T) {
	t.Parallel()

	var lines []int
	for _, f := range findings(t, folder{files: with(nil, "![](a.png)\n![](b.png)\n![](c.png)\n")}.write(t)) {
		if f.RuleID == RuleLinkBrokenImage {
			lines = append(lines, *f.Line)
		}
	}
	if diff := cmp.Diff([]int{1, 2, 3}, lines); diff != "" {
		t.Errorf("lines (-want +got):\n%s", diff)
	}

	files := map[string]string{"Notes/held.png": "", "Notes/caf\u00e9.png": "", "Other/elsewhere.png": "", "A/same.png": "", "B/same.png": ""}
	for body, want := range map[string][]string{
		"![full][id] ![collapsed][] ![shortcut]\n\n[id]: a.png\n[collapsed]: b.png\n[shortcut]: c.png\n": {
			"link.broken.image Notes/a.png", "link.broken.image Notes/b.png", "link.broken.image Notes/c.png",
		},
		"`![](a.png)` %% ![](b.png) %% <!-- ![](c.png) --> \\![](d.png)\n\n```\n![](e.png)\n```\n": nil,
		"![](/root.png?size=2#view) ![](../top.png) ![](./dir/../next.png) ![](bad%25ZZ.png)": {
			"link.broken.image Notes/bad%ZZ.png", "link.broken.image Notes/next.png", "link.broken.image root.png", "link.broken.image top.png",
		},
		"![](held.png) ![](held%2Epng) ![](cafe%CC%81.png) ![[held.png]] ![[Notes/held.png]]": nil,
		"![](elsewhere.png) ![[elsewhere.png]]":                                               {"link.broken.image Notes/elsewhere.png"},
		"![](https://host/a.png) ![](//host/a.png) ![](data:image/png;base64,AAAA) ![](/raw/a.png) ![](../../out.png) ![](.hidden/a.png) ![](bad%ZZ.png)": nil,
		"![[same.png]]":              {"collision.name same.png"},
		"[[gone.png]] ![[gone.png]]": {"link.broken gone.png", "link.broken.image gone.png"},
	} {
		got := said(findings(t, folder{files: with(files, body)}.write(t)), "link.", "collision.")
		if diff := cmp.Diff(want, got, sorted); diff != "" {
			t.Errorf("%s\n(-want +got):\n%s", body, diff)
		}
	}
}

// TestSharedNames holds a name two files have to being reported only where a
// link is written against it, in the spelling the link uses.
func TestSharedNames(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"A/dup.md": "", "B/dup.md": "", "A/main.go": "", "B/main.go": "", "Lab/dup.md": "",
		"A/one.md": "---\naliases: [dup two]\n---\n", "B/two.md": "---\naliases: [dup two]\n---\n",
	}
	for body, want := range map[string][]string{
		"[a](../A/main.go) [b](../B/main.go) [[A/main.go]] nothing by name": {"collision.alias aliases dup two"},
		"[[MAIN.GO#run]]":                        {"collision.alias aliases dup two", "collision.name main.go"},
		"![[main.go]]":                           {"collision.alias aliases dup two", "collision.name main.go"},
		"```\n[[main.go]]\n```":                  {"collision.alias aliases dup two"},
		"[[dup.md]]":                             {"collision.alias aliases dup two", "collision.name dup.md"},
		"[[dup]] and [[dup.md]] and [[dup two]]": {"collision.alias aliases dup two", "collision.name dup"},
	} {
		root := folder{files: with(files, body), contract: contractText(t, nil, everyFolder, "checked = []\nignored = [\"Lab\"]")}.write(t)
		all := findings(t, root)
		if diff := cmp.Diff(want, said(all, "link.broken", "collision."), sorted); diff != "" {
			t.Errorf("%s\n(-want +got):\n%s", body, diff)
		}
		for _, f := range all {
			if len(f.CollisionMembers) > 2 {
				t.Errorf("%s: a file in an ignored folder is counted: %v", body, f.CollisionMembers)
			}
		}
	}
}

// TestDefinitionsAndCallouts holds two rules about text the page drops: a link
// definition no link uses, and markup in a callout's title.
func TestDefinitionsAndCallouts(t *testing.T) {
	t.Parallel()

	for body, want := range map[string][]string{
		"[one] and [the guide][guide]. [E1][E2]\n\n[two]: u\n[guide-old]: u\n[E1]: u\n[E2]: u\n": {
			"link.unused.definition E1 (info)", "link.unused.definition guide-old (info)", "link.unused.definition two (info)",
		},
		"[E1] [E2] [full][id] [collapsed][] ![pic][img] [x][FOLD case]\n\n[E1]: u\n[E2]: u\n[id]: u\n[collapsed]: u\n[img]: https://host/d.png\n[Fold Case]: u\n": nil,
		"Text[^n].\n\n[^n]: note\n[^lone]: cited nowhere\n\n```\n[a]: u\n```\n\n    [b]: u\n":                                                                     nil,
		"[a]: first\n[a]: second\n[b]: u\n\n[c]\n\n[c]: first\n[c]: second\n\n%% see [b] %%\n\n%%\n\n[d]: u\n\n%%\n": {
			"link.unused.definition a (info)", "link.unused.definition b (info)",
		},
		"> [!note] **a**\n\n> [!nonesuch]+ **b** ^at\n\n> [!my-callout]- **c**\n\n> [!note] Plain\n> **d**\n": {
			"callout.title_markup **a** (info)", "callout.title_markup **b** ^at (info)", "callout.title_markup **c** (info)",
		},
		"> [!] **a**\n\n> [!my.callout] **b**\n\n| > [!note] **c** |\n\n```\n> [!note] **d**\n```\n%%\n> [!note] **e**\n%%\n\n    > [!note] **f**\n": nil,
	} {
		got := said(findings(t, folder{files: with(nil, body)}.write(t)), "link.unused", "callout.")
		if diff := cmp.Diff(want, got, sorted); diff != "" {
			t.Errorf("%s\n(-want +got):\n%s", body, diff)
		}
	}
}

// TestPlannedNames holds what a note can declare as still to be written, whose
// links then only inform: the items under a gap heading and the links on a
// marked line, where the author says so in words.
func TestPlannedNames(t *testing.T) {
	t.Parallel()

	for body, want := range map[string][]string{
		"接下來 [[甲]] 與 [[乙]] 待整理。\n讀 [[丙]]。\n":                        {"甲", "乙"},
		"下一課:[[甲]]\n\n```\n[[乙]] 待整理\n```\n待建 \\[[丙]] `待建 [[丁]]`\n": {"甲"},
		"%% 待整理 [[甲]] %%\n": nil,
		"## 缺口\n- 甲\n* 乙\n+ 丙\n  丙二\n1. 丁\n- 戊\n## 別的\n- 己\n":       {"甲", "乙", "丙 丙二", "戊"},
		"## 筆記\n- 甲\n## 工具 `缺口` 對照\n- 乙\n## 缺口 `code`\n- 丙":         {"丙"},
		"## 缺口\n- [[甲|鬼]]\n- [[乙]]、[[丙]]\n- [ ] 丁\n- [x] [[戊]]\n":   {"甲", "乙", "丙", "丁", "戊"},
		"## 缺口\n- 甲、Raft / Paxos\n- TCP/IP\n- 乙（外（內）層）、丙 (draft)\n": {"甲", "Raft", "Paxos", "TCP/IP", "乙", "丙"},
		"%%\n## 缺口\n%%\n- 甲\n":        nil,
		"## 缺口\n%%\n## 別的\n%%\n- 甲\n": {"甲"},
		// The mark begins a word of the heading.
		"## 產品化缺口\n- 甲\n## 決定誰被缺口卡住\n- 乙\n## 尚待補證的書目\n- 丙\n":            nil,
		"## 缺口帳\n- 甲\n## L4 待補範圍\n- 乙\n## 【待補】清單\n- 丙\n## L4：待寫\n- 丁\n": {"甲", "乙", "丙", "丁"},
		"## 產品化缺口與事故 缺口\n- 甲\n":                                         {"甲"},
	} {
		marks := defaultPlannedMarks()
		facts := inspectBody(body, marks.heading)
		if diff := cmp.Diff(want, extractPlannedNames(body, marks, &facts)); diff != "" {
			t.Errorf("%s\n(-want +got):\n%s", body, diff)
		}
	}
}

// TestPlannedMarksComeFromTheContract holds the marks to the rules file's when
// it writes any, an empty list included, and to the built-in ones when not.
func TestPlannedMarksComeFromTheContract(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		citing:            "[[Planned elsewhere]]\n\ntodo: [[Inline]]\n\n## Gaps\n[[Under gaps]]\n\n## 缺口\n[[Under 缺口]]\n\n## Lu\u0308cke\n[[Under Lücke]]\n",
		"Notes/Ledger.md": "## Gaps\n- planned ELSEWHERE\n",
	}
	broken := func(informs ...string) []string {
		var want []string
		for _, name := range []string{"Planned elsewhere", "Inline", "Under gaps", "Under 缺口", "Under Lücke"} {
			if slices.Contains(informs, name) {
				name += " (info)"
			}
			want = append(want, "link.broken "+name)
		}
		return want
	}
	for marks, want := range map[string][]string{
		"": broken("Under 缺口"),
		"planned_gap_marks = [\"Gaps\", \"L\u00fccke\"]":            broken("Planned elsewhere", "Under gaps", "Under Lücke"),
		"planned_gap_marks = []\nplanned_inline_marks = [\"todo\"]": broken("Inline"),
		"planned_gap_marks = []\nplanned_inline_marks = []":         broken(),
	} {
		contract := contractText(t, nil, everyFolder, "checked = []", "[rules]\n", "[rules]\n"+marks+"\n")
		if diff := cmp.Diff(want, said(findings(t, folder{files: files, contract: contract}.write(t)), "link."), sorted); diff != "" {
			t.Errorf("%s (-want +got):\n%s", marks, diff)
		}
	}
}
