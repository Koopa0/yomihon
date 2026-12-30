package sequence

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// outline writes a document one item to a line, indented by the branch it sits
// in: a branch as its role, name, line and the row it hangs from, a row as its
// state, target and line. The reports follow.
func outline(body string) string {
	doc := Parse(body, 1)
	var b strings.Builder
	var items func(items []Item, indent string)
	items = func(list []Item, indent string) {
		for _, item := range list {
			if e := item.Entry; e != nil {
				fmt.Fprintf(&b, "%s%v %s:%d\n", indent, e.State, e.Target, e.Line)
				continue
			}
			g := item.Branch
			fmt.Fprintf(&b, "%s%v %q:%d", indent, g.Role, g.Name, g.Line)
			if g.AnchorTarget != "" || !g.AnchorSpan.Zero() {
				fmt.Fprintf(&b, " from %s:%d", g.AnchorTarget, 1+strings.Count(body[:g.AnchorSpan.Start], "\n"))
			}
			if g.Projectable() {
				b.WriteString(" listed")
			}
			if g.Invalid {
				b.WriteString(" invalid")
			}
			b.WriteString("\n")
			items(g.Items, indent+"\t")
		}
	}
	for _, g := range doc.Groups {
		items([]Item{{Branch: g}}, "")
	}
	for _, d := range doc.Diagnostics {
		fmt.Fprintf(&b, "%s:%d\n", d.Rule, d.Line)
	}
	return b.String()
}

func TestACourseReadsAsItsAuthorDeclaredIt(t *testing.T) {
	t.Parallel()
	const p = "## P {sequence=primary}\n\n"
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "a main line, a side branch and a block out of the course",
			body: "## 主線 {sequence=primary}\n\n1. [[A]]\n2. [[A]]\n\t- 進階（卡住才讀） {sequence=local}\n\t\t1. [[B]]\n\t\t2. [[C]]\n3. [[D]]\n\n## 日常 {sequence=none}\n\n- [[E]]\n",
			want: "primary \"主線\":1 listed\n\taccepted A:3\n\taccepted A:4\n\tlocal \"進階（卡住才讀）\":5 from A:4 listed\n\t\taccepted B:6\n\t\taccepted C:7\n\taccepted D:8\nnone \"日常\":10\n\taccepted E:12\n",
		},
		{
			name: "a heading that only groups others, naming something that is no marker",
			body: "## Notes on {sequenceDiagram}\n\n### P {sequence=primary}\n\n- [[A]]\n",
			want: "structural \"Notes on {sequenceDiagram}\":1\n\tprimary \"P\":3 listed\n\t\taccepted A:5\n",
		},
		{
			name: "a branch that lists rows but declares nothing",
			body: "## P\n\n- [[A]]\n",
			want: "unclassified \"P\":1\n\taccepted A:3\ncourse.role_missing:1\n",
		},
		{
			name: "an undeclared branch whose one row names two notes",
			body: "## P\n\n- [[A]] and [[B]]\n",
			want: "unclassified \"P\":1\n\tmulti-target :3\ncourse.entry_multi_target:3\ncourse.role_missing:1\n",
		},
		{
			name: "an undeclared nested list, even with no link in it",
			body: p + "- [[A]]\n\t- 還沒決定\n",
			want: "primary \"P\":1 listed\n\taccepted A:3\n\tunclassified \"\":4 from A:3\ncourse.role_missing:4\n",
		},
		{
			name: "undeclared rows before the branch declared beside them",
			body: p + "- [[A]]\n\t- [[B]]\n\t- 旁支 {sequence=local}\n\t\t- [[C]]\n",
			want: "primary \"P\":1 listed\n\taccepted A:3\n\tunclassified \"\":4 from A:3\n\t\taccepted B:4\n\tlocal \"旁支\":5 from A:3 listed\n\t\taccepted C:6\ncourse.role_missing:4\n",
		},
		{
			name: "undeclared rows after the branch declared beside them",
			body: p + "- [[A]]\n\t- 旁支 {sequence=local}\n\t\t- [[C]]\n\t- [[B]]\n",
			want: "primary \"P\":1 listed\n\taccepted A:3\n\tlocal \"旁支\":4 from A:3 listed\n\t\taccepted C:5\n\tunclassified \"\":6 from A:3\n\t\taccepted B:6\ncourse.role_missing:6\n",
		},
		{
			name: "two roles on one heading",
			body: "## P {sequence=primary} {sequence=local}\n",
			want: "structural \"P {sequence=primary} {sequence=local}\":1\ncourse.role_duplicate:1\n",
		},
		{
			name: "a course branch under one declared out of the course keeps its row reports",
			body: "## Daily {sequence=none}\n\n### P {sequence=primary}\n\n- 第一課 [[A]]\n",
			want: "none \"Daily\":1\n\tprimary \"P\":3 invalid\n\t\tnoncanonical A:5\ncourse.entry_noncanonical:5\ncourse.role_conflict:3\n",
		},
		{
			name: "row shapes out of the course are not reported, at any depth",
			body: "## Daily {sequence=none}\n\n- see [[A]]\n- [[A]] or [[B]]\n\t- see [[C]]\n\n" + p + "- see [[D]]\n",
			want: "none \"Daily\":1\n\tnoncanonical A:3\n\tmulti-target :4\n\tstructural \"\":5\n\t\tnoncanonical C:5\nprimary \"P\":7 listed\n\tnoncanonical D:9\ncourse.entry_noncanonical:9\n",
		},
		{
			name: "a side branch with nothing above it",
			body: p + "- 旁支 {sequence=local}\n\t- [[A]]\n",
			want: "primary \"P\":1 listed\n\tlocal \"旁支\":3 invalid\n\t\taccepted A:4\ncourse.local_orphan:3\n",
		},
		{
			name: "a side branch under a task",
			body: p + "- [ ] [[A]]\n\t- 旁支 {sequence=local}\n\t\t- [[B]]\n",
			want: "primary \"P\":1 listed\n\tlocal \"旁支\":4 invalid\n\t\taccepted B:5\ncourse.local_orphan:4\n",
		},
		{
			name: "a side branch under a row whose link is not first",
			body: p + "- 補充 [[A]]\n\t- 旁支 {sequence=local}\n\t\t- [[B]]\n",
			want: "primary \"P\":1 listed\n\tnoncanonical A:3\n\tlocal \"旁支\":4 invalid\n\t\taccepted B:5\ncourse.entry_noncanonical:3\ncourse.local_orphan:4\n",
		},
		{
			name: "a row that is both a unit and a branch anchors nothing",
			body: "## P\n\n- [[A]] {sequence=primary}\n\t- 旁支 {sequence=local}\n\t\t- [[B]]\n",
			want: "unclassified \"P\":1\n\trole-on-entry A:3\n\tprimary \"[[A]]\":3 invalid\n\t\tlocal \"旁支\":4 invalid\n\t\t\taccepted B:5\ncourse.role_on_entry:3\ncourse.local_orphan:4\ncourse.role_missing:1\n",
		},
		{
			name: "a row that is a branch and names two notes resolves to neither",
			body: p + "- [[A]] [[B]] {sequence=primary}\n\t- [[C]]\n",
			want: "primary \"P\":1 listed\n\trole-on-entry :3\n\tprimary \"[[A]] [[B]]\":3 invalid\n\t\taccepted C:4\ncourse.role_on_entry:3\n",
		},
		{
			name: "a side branch inside a side branch",
			body: p + "- [[A]]\n\t- 旁支 {sequence=local}\n\t\t- [[B]]\n\t\t\t- 更深 {sequence=local}\n\t\t\t\t- [[C]]\n",
			want: "primary \"P\":1 listed\n\taccepted A:3\n\tlocal \"旁支\":4 from A:3 listed\n\t\taccepted B:5\n\t\tlocal \"更深\":6 from B:5 invalid\n\t\t\taccepted C:7\ncourse.nesting_too_deep:6\n",
		},
		{
			name: "a main line inside a side branch",
			body: p + "- [[A]]\n\t- 旁支 {sequence=local}\n\t\t- 主線 {sequence=primary}\n\t\t\t- [[C]]\n",
			want: "primary \"P\":1 listed\n\taccepted A:3\n\tlocal \"旁支\":4 from A:3 listed\n\t\tprimary \"主線\":5 invalid\n\t\t\taccepted C:6\ncourse.role_nested_primary:5\n",
		},
		{
			name: "values and spellings the marker does not take",
			body: "## P {sequence=main}\n\n## Q {sequence}\n\n## R {sequence:primary}\n",
			want: "structural \"P {sequence=main}\":1\nstructural \"Q {sequence}\":3\nstructural \"R {sequence:primary}\":5\ncourse.role_invalid:1\ncourse.role_invalid:3\ncourse.role_invalid:5\n",
		},
		{
			name: "markers written where nothing is declared",
			body: "# T {sequence=primary}\n\n## P {sequence=primary} 主線\n\n一段 {sequence=local}\n\n> 引用 {sequence=local}\n\n- 旁支 {sequence=local}\n",
			want: "structural \"P {sequence=primary} 主線\":3\ncourse.role_misplaced:1\ncourse.role_misplaced:3\ncourse.role_misplaced:5\ncourse.role_misplaced:7\ncourse.role_misplaced:9\n",
		},
		{
			name: "a marker below a row's own line opens no branch",
			body: p + "- [[A]]\n\t- 旁支\n\t  說明 {sequence=local}\n\t\t- [[B]]\n\n\t> [!note]\n\t> 說明 {sequence=local}\n",
			want: "primary \"P\":1 listed\n\taccepted A:3\n\tunclassified \"\":6 from A:3\n\t\tunclassified \"\":6\n\t\t\taccepted B:6\ncourse.role_misplaced:9\ncourse.role_misplaced:5\ncourse.role_missing:6\ncourse.role_missing:6\n",
		},
		{
			name: "a quoted marker declares nothing and is not reported",
			body: "## 語法 `{sequence=local}` {sequence=primary}\n\n- [[A]]\n\n`{sequence=local}` %%{sequence=none}%%\n\n```\n## P {sequence=primary}\n```\n\n## Q %%{sequence=primary}%%\n",
			want: "primary \"語法 `{sequence=local}`\":1 listed\n\taccepted A:3\nstructural \"Q %%{sequence=primary}%%\":11\n",
		},
		{
			name: "rows and branches before the first heading",
			body: "- [[A]]\n- 旁支 {sequence=primary}\n\t- [[B]]\n- 還沒\n\t- [[C]]\n\n" + p,
			want: "primary \"P\":7 listed\ncourse.entry_outside_branch:1\ncourse.entry_outside_branch:2\ncourse.entry_outside_branch:5\n",
		},
		{
			name: "a second link in the row's later paragraph, quoted or not, but not in its nested list",
			body: p + "- [[A]]\n\n  也見 [[B]]。\n- [[A]]\n\n  > 也見 [[B]]。\n- [[A]]\n\n  > 說明\n  > - [[B]]\n",
			want: "primary \"P\":1 listed\n\tmulti-target :3\n\tmulti-target :6\n\taccepted A:9\ncourse.entry_multi_target:3\ncourse.entry_multi_target:6\n",
		},
		{
			name: "an unclosed comment hides the rest of the course",
			body: p + "- [[A]]\n\n%%\n- [[B]]\n",
			want: "primary \"P\":1 listed\n\taccepted A:3\n",
		},
	}
	reported := map[Rule]bool{}
	for _, tt := range tests {
		if diff := cmp.Diff(tt.want, outline(tt.body)); diff != "" {
			t.Errorf("%s: outline mismatch (-want +got):\n%s", tt.name, diff)
		}
		for _, d := range Parse(tt.body, 1).Diagnostics {
			reported[d.Rule] = true
		}
	}
	// The judge panics on a rule missing from the set it asks for here.
	for _, rule := range Rules() {
		if !reported[rule] {
			t.Errorf("no course above draws %s", rule)
		}
		delete(reported, rule)
	}
	if len(reported) != 0 {
		t.Errorf("Rules() leaves out %v", reported)
	}
}

func TestRowsTheCourseDoesNotList(t *testing.T) {
	t.Parallel()
	for _, body := range []string{
		"This paragraph mentions [[A]] in passing.\n",
		"> - [[A]]\n",
		"```\n- [[A]]\n```\n",
		"    - [[A]]\n",
		"- `[[A]]`\n",
		"- %%[[A]]%%\n",
		"- ![[A]]\n",
		"- [[#section]]\n",
		"- [[^block]]\n",
		"- \\[[A]] 只是文字\n",
		"- [ ] [[A]]\n",
		"- [x] [[A]]\n",
		"- [X] [[A]]\n",
		"- 待建\n",
	} {
		if got, want := outline("## P {sequence=primary}\n\n"+body), "primary \"P\":1 listed\n"; got != want {
			t.Errorf("outline under a heading of %q = %q, want no row and no report", body, got)
		}
	}
}

// A row opens with its link when the link is the first thing a reader sees.
func TestTheFirstVisibleInlineDecidesWhetherARowIsAUnit(t *testing.T) {
	t.Parallel()
	for state, rows := range map[EntryState][]string{
		EntryAccepted: {
			"1. [[A#section]]",
			"- **[[A]]** 進度的一半",
			"- _[[A]]_",
			"- **_[[A]]_**",
			"- %%hidden%% [[A]]",
			"- [[A]] 寫成 \\[[B]] 的表 [[1,2],[1,100]]",
		},
		EntryNoncanonical: {
			"- 第一課 [[A]]",
			"- ![[cover]] [[A]]",
			"- [[#sec]] [[A]]",
			"- `x` [[A]]",
			"- **[[A]]",
			"- __ [[A]]",
			"- [x][[A]]",
			"- [z] [[A]]",
			"- 補充\n\n  [[A]]",
		},
	} {
		for _, row := range rows {
			entries := Parse("## P {sequence=primary}\n\n"+row+"\n", 1).Groups[0].entries()
			if len(entries) != 1 || entries[0].State != state || entries[0].Target != "A" {
				t.Errorf("row %q = %+v, want one %v row for A", row, entries, state)
			}
		}
	}
}

func TestARowCarriesTheWordsAndPlaceOfItsLink(t *testing.T) {
	t.Parallel()
	const head = "## P {sequence=none}\n\n"
	for _, tt := range []struct {
		row   string
		want  Candidate
		taken string
	}{
		{"- [[a]]   ", Candidate{Text: "a"}, "[[a]]"},
		{"- [[a|Words]] ![[b]]", Candidate{Text: "Words", Aliased: true, Gloss: "![[b]]"}, "[[a|Words]]"},
		{"- [[a|a]]：啟動工作", Candidate{Text: "a", Aliased: true, Gloss: "：啟動工作"}, "[[a|a]]"},
		{"- [[a|]]", Candidate{Text: ""}, "[[a|]]"},
		{"- [[a#Part]] — 啟動\n  工作", Candidate{Text: "a#Part", Fragment: true, Gloss: "— 啟動 工作"}, "[[a#Part]]"},
		{"- [[a#^b1|Words]] — go", Candidate{Text: "Words", Aliased: true, Fragment: true, Gloss: "— go"}, "[[a#^b1|Words]]"},
		{"- **[[a]]** · **L1** 見 [規格](https://go.dev) 啟動 %%待改寫%% 工<br>作", Candidate{Text: "a", Gloss: "· L1 見 規格 啟動  工作"}, "[[a]]"},
		{"- [[a]] — 等 `select` 和 `%%` 兩個\n\t- 下層的話", Candidate{Text: "a", Gloss: "— 等 select 和 %% 兩個"}, "[[a]]"},
	} {
		body := head + tt.row + "\n"
		entries := Parse(body, 1).Groups[0].entries()
		if len(entries) != 1 {
			t.Fatalf("row %q produced %d entries, want 1", tt.row, len(entries))
		}
		got := *entries[0]
		if taken := body[got.TargetSpan.Start:got.TargetSpan.Stop]; taken != tt.taken {
			t.Errorf("row %q says its link is %q, want %q", tt.row, taken, tt.taken)
		}
		got.Span, got.TargetSpan = Span{}, Span{}
		tt.want.Target, tt.want.Line, tt.want.State = "a", 3, EntryAccepted
		if diff := cmp.Diff(tt.want, got); diff != "" {
			t.Errorf("row %q mismatch (-want +got):\n%s", tt.row, diff)
		}
	}
}

// A map reads every live link of a body, not only course rows.
func TestLiveScanReadsTheWholeBody(t *testing.T) {
	t.Parallel()
	body := "See [[A]] and [[A#Part|Words]].\n\n" +
		"```\n    ```\n[[Fenced]]\n```\n\n" + // a marker four spaces in does not close it
		"- item\n    ```\n    [[Fenced in an item]]\n    ```\n\n" +
		"text\n\n    ```\n\n" + // an indented example of a fence opens nothing
		"`[[Quoted]]` %%[[Commented]]%% ![[Embedded]]\n\n" +
		"<div>\n[[Blocked]]\n</div>\n\n" +
		"| col |\n| --- |\n| [[B\\|《B》]] |\n"
	links, _ := LiveScan(body)
	got := make([]Link, len(links))
	for i, link := range links {
		if written := body[link.Span.Start:link.Span.Stop]; !strings.HasPrefix(written, "[["+link.Target) {
			t.Errorf("link to %s says it is written %q", link.Target, written)
		}
		link.Span = Span{}
		got[i] = link
	}
	want := []Link{
		{Target: "A", Display: "A"},
		{Target: "A", Display: "Words", Aliased: true, Fragment: true},
		{Target: "B", Display: "《B》", Aliased: true},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("LiveScan() mismatch (-want +got):\n%s", diff)
	}
}

// A page prints a heading's name through HeadingName and a course through
// Parse, so the two have to agree.
func TestHeadingNameIsWhatTheCourseCallsTheBranch(t *testing.T) {
	t.Parallel()
	for heading, want := range map[string]string{
		"基本觀念 {sequence=primary}":                  "基本觀念",
		"基本觀念 \t {sequence = none}":                "基本觀念",
		"沒有宣告":                                     "沒有宣告",
		"宣告 `{sequence=primary}`":                  "宣告 `{sequence=primary}`",
		"{sequence=primary} 開頭":                    "{sequence=primary} 開頭",
		"基本觀念 {sequence=whatever}":                 "基本觀念 {sequence=whatever}",
		"基本觀念 {sequence=primary} {sequence=local}": "基本觀念 {sequence=primary} {sequence=local}",
	} {
		if got := HeadingName(heading, 2); got != want {
			t.Errorf("HeadingName(%q, 2) = %q, want %q", heading, got, want)
		}
		if got := Parse("## "+heading+"\n", 1).Groups[0].Name; got != want {
			t.Errorf("Parse calls the branch %q %q, want %q", heading, got, want)
		}
	}
	// A title declares nothing, and a heading that is only a marker would
	// otherwise print as a blank line.
	if got := HeadingName("T {sequence=primary}", 1); got != "T {sequence=primary}" {
		t.Errorf("HeadingName at level 1 = %q, want the line as written", got)
	}
	if got := HeadingName("　{sequence=primary}", 2); got != "　{sequence=primary}" {
		t.Errorf("HeadingName of a bare marker = %q, want the line as written", got)
	}
}

func TestAMarkerThisPackageWritesIsOneItReads(t *testing.T) {
	t.Parallel()
	for _, role := range []Role{RolePrimary, RoleLocal, RoleNone} {
		if got := Parse("## P "+Marker(role)+"\n", 1).Groups[0].Role; got != role {
			t.Errorf("a heading carrying %q reads as %v, want %v", Marker(role), got, role)
		}
	}
}

func TestReportsNameTheLineOfTheFile(t *testing.T) {
	t.Parallel()
	doc := Parse("## P\n\n- [[A]]\n- see [[B]]\n", 7)
	var got []int
	for _, d := range doc.Diagnostics {
		got = append(got, d.Line)
	}
	if want := []int{10, 7}; !slices.Equal(got, want) {
		t.Errorf("a body beginning on line 7 reports on lines %v, want %v", got, want)
	}
}
