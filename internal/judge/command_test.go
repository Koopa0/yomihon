package judge

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// TestDeny holds which findings fail the command.
func TestDeny(t *testing.T) {
	t.Parallel()

	of := func(rule RuleID, severity Severity) []Finding { return []Finding{{RuleID: rule, Severity: severity}} }
	schemaError, broken, planned := of(RuleSchemaEnum, SeverityError), of(RuleLinkBroken, SeverityWarn), of(RuleLinkBroken, SeverityInfo)
	silenced := of(RuleSchemaNavigationUnavailable, SeverityError)
	for _, tt := range []struct {
		findings []Finding
		deny     []string
		want     bool
	}{
		{schemaError, nil, false},
		{schemaError, []string{"error"}, true},
		{schemaError, []string{"warn"}, true},
		{schemaError, []string{"warn", "collision.alias"}, true},
		{broken, []string{"error"}, false},
		{broken, []string{"warn"}, true},
		{broken, []string{"error", "warn"}, true},
		{broken, []string{"link.broken"}, true},
		{broken, []string{"collision.alias"}, false},
		{planned, []string{"info"}, true},
		{planned, []string{"link.broken"}, false},
		// A refused navigation table fails the gate of each rule it silenced.
		{silenced, []string{"course.role_missing"}, true},
		{silenced, []string{"course.disk_mismatch"}, true},
		{silenced, []string{"schema.navigation_unavailable"}, true},
		{silenced, []string{"link.broken"}, false},
	} {
		if got := gated(tt.findings, tt.deny); got != tt.want {
			t.Errorf("%s at %v with --deny %v fails = %v, want %v", tt.findings[0].RuleID, tt.findings[0].Severity, tt.deny, got, tt.want)
		}
	}

	root := fixture(t, "vault-report")
	for deny, want := range map[string]int{"": 0, "error": 1} {
		o := CheckOptions{Root: root}
		if deny != "" {
			o.Deny = []string{deny}
		}
		if _, exit := check(t, &o); exit != want {
			t.Errorf("check --deny %q exits %d, want %d", deny, exit, want)
		}
	}
	if _, _, err := RunCheck(t.Context(), &CheckOptions{Root: root, Deny: []string{"bogus"}}); err == nil {
		t.Error("check takes --deny bogus")
	}
}

// TestBaseline holds a baseline to dropping exactly the findings it names, and
// one that cannot be read whole to stopping the run rather than dropping less.
func TestBaseline(t *testing.T) {
	t.Parallel()

	root, dir := fixture(t, "vault-report"), t.TempDir()
	full, _ := check(t, &CheckOptions{Root: root})
	first, rest, _ := strings.Cut(full, "\n")
	for content, want := range map[string]string{full: "", first + "\n\n": rest, "": full} {
		path := filepath.Join(dir, "baseline.jsonl")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		got, exit := check(t, &CheckOptions{Root: root, Baseline: path})
		if got != want || exit != 0 {
			t.Errorf("a baseline of %d bytes leaves (-want +got):\n%s", len(content), cmp.Diff(want, got))
		}
	}
	for content, says := range map[string]string{
		`{"fingerprint":"c6a289a5d2524c77"}`: "version", first + "\nnot json": "line 2", `{"rule_id":"link.broken"}`: "line 1", `{"fingerprint":7}`: "line 1",
	} {
		path := filepath.Join(dir, "refused.jsonl")
		if err := os.WriteFile(path, []byte(content+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := RunCheck(t.Context(), &CheckOptions{Root: root, Baseline: path}); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("baseline %q = %v, want a refusal naming %q", content, err, says)
		}
	}
	if _, _, err := RunCheck(t.Context(), &CheckOptions{Root: root, Baseline: filepath.Join(dir, "none.jsonl")}); err == nil {
		t.Error("a baseline that is not there is taken for an empty one")
	}
}

// TestScope holds which notes a run is about: the folders the rules file judges,
// every folder with All, or the paths asked for, which have to be the vault's
// own spelling of something it holds.
func TestScope(t *testing.T) {
	t.Parallel()

	files := map[string]string{"Outside/c.md": "[[Gone]]\n", "Concepts/golang/a.md": "[[Gone]]\n", "Concepts/go/b.md": "[[Gone]]\n"}
	contract := contractText(t, nil, everyFolder, `checked = ["Concepts"]`)
	root := folder{files: files, contract: contract}.write(t)
	const a, b, c = "Concepts/golang/a.md", "Concepts/go/b.md", "Outside/c.md"
	for _, tt := range []struct {
		all   bool
		paths []string
		want  []string
	}{
		{false, nil, []string{b, a}},
		{true, nil, []string{b, a, c}},
		{false, []string{"."}, []string{b, a}},
		{false, []string{"Concepts/go"}, []string{b}},
		{false, []string{"./Concepts/golang/"}, []string{a}},
		{false, []string{a}, []string{a}},
		{false, []string{"Outside"}, nil},
		{true, []string{"Outside", b}, []string{b, c}},
	} {
		out, _ := check(t, &CheckOptions{Root: root, All: tt.all, Paths: tt.paths})
		var got []string
		for _, f := range decode(t, out) {
			if f.RuleID == RuleLinkBroken {
				got = append(got, f.Path)
			}
		}
		if diff := cmp.Diff(tt.want, got); diff != "" {
			t.Errorf("all %v, paths %v (-want +got):\n%s", tt.all, tt.paths, diff)
		}
	}
	for _, path := range []string{"", "/", "Concepts/gola", "Concepts/golang/none.md", "concepts/golang", root, "../Concepts", "Concepts//go", "Concepts/go/../golang"} {
		if _, _, err := RunCheck(t.Context(), &CheckOptions{Root: root, Paths: []string{path}}); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("path %q = %v, want a refusal that repeats it", path, err)
		}
	}
}

// TestNoticesOutlastTheScope holds a run that could not judge everything to
// saying so, whatever part of the vault it was asked about.
func TestNoticesOutlastTheScope(t *testing.T) {
	t.Parallel()

	root := folder{
		files:    map[string]string{"Concepts/ok.md": "", "Outside/sealed.md": ""},
		sealed:   []string{"Outside/sealed.md"},
		contract: contractText(t, nil, everyFolder, `checked = ["Concepts"]`, `role = "course"`, `role = "cours"`),
	}.write(t)
	for _, o := range []CheckOptions{{}, {All: true}, {Paths: []string{"Concepts"}}, {Paths: []string{"Concepts/ok.md"}}} {
		o.Root = root
		out, _ := check(t, &o)
		got := said(decode(t, out), "scan.unreadable", "schema.navigation_unavailable")
		if len(got) != 2 {
			t.Errorf("all %v, paths %v carries %v, want both notices", o.All, o.Paths, got)
		}
	}
}

// TestExists holds what a program asks before it writes a note: every field that
// answers to the name, by the resolver's reading of it. A name a file of another
// kind has is no note's, and one that differs only in width is near, not there.
func TestExists(t *testing.T) {
	t.Parallel()

	root := folder{files: map[string]string{
		"Concepts/指標：逃逸.md": "---\naliases: [Escape, 'Two  words']\n---\n# 指標：逃逸\n",
		"A/Shared/Twin.md":  "---\ntitle: Written\n---\n", "B/Shared/Twin.md": "",
		"Notes/Photo.md": "", "Notes/Photo": "", "Notes/main.go": "", "Notes/main.go.md": "",
		"Notes/Slash.md": "---\naliases: [Kept/Slash]\n---\n", "C/Kept/Slash.md": "", "Notes/Skip/README.md": "", "Deep/Notes/Skip/README.md": "",
		"Notes/Hides.md": "%%\n# Draft\n%%\n$$\n# Sum\n$$\n\n# Shown\n",
	}}.write(t)
	row := func(path, field, value string) string {
		return `{"path":"` + path + `","field":"` + field + `","value":"` + value + `"}`
	}
	const pointer = "Concepts/指標：逃逸.md"
	for name, want := range map[string][]string{
		"指標：逃逸":            {row(pointer, "filename", "指標：逃逸"), row(pointer, "title", "指標：逃逸")},
		"ESCAPE":           {row(pointer, "alias", "Escape")},
		"Concepts/指標：逃逸":   {row(pointer, "path", pointer)},
		"twin":             {row("A/Shared/Twin.md", "filename", "Twin"), row("B/Shared/Twin.md", "filename", "Twin")},
		"Shared/Twin":      {row("A/Shared/Twin.md", "path", "A/Shared/Twin.md"), row("B/Shared/Twin.md", "path", "B/Shared/Twin.md")},
		"b/shared/twin.md": {row("B/Shared/Twin.md", "path", "B/Shared/Twin.md")},
		"Written":          {row("A/Shared/Twin.md", "title", "Written")},
		"Shown":            {row("Notes/Hides.md", "title", "Shown")},
		"Kept/Slash":       {row("Notes/Slash.md", "alias", "Kept/Slash")}, "Notes/Skip/README.md": nil,
		"Draft": nil, "Sum": nil, "Shared": nil, "ared/Twin": nil,
	} {
		out, exit := exists(t, &ExistsOptions{Root: root, Name: name})
		if text := `{"query":"` + name + `","matches":[` + strings.Join(want, ",") + "]}\n"; out != text || (exit == 0) != (want != nil) {
			t.Errorf("exists %q, exit %d (-want +got):\n%s", name, exit, cmp.Diff(text, out))
		}
	}

	const ascii = "指標:逃逸"
	near := `{"query":"` + ascii + `","matches":[],"near_matches":[` + row(pointer, "filename", "指標：逃逸") + "," + row(pointer, "title", "指標：逃逸") + "]}\n"
	if out, exit := exists(t, &ExistsOptions{Root: root, Name: ascii}); out != near || exit != 1 {
		t.Errorf("exists of a near name, exit %d (-want +got):\n%s", exit, cmp.Diff(near, out))
	}
	human, exit := exists(t, &ExistsOptions{Root: root, Name: ascii, Format: FormatHuman})
	if exit != 1 || !strings.Contains(human, "does not exist") || !strings.Contains(human, "is near 1 note") || !strings.Contains(human, pointer) {
		t.Errorf("exists of a near name says, exit %d:\n%s", exit, human)
	}
}

// TestCoverage holds a concept to being mounted by a note of a type the rules
// file calls a map, pending when only another note cites it, and an orphan when
// nothing does.
func TestCoverage(t *testing.T) {
	t.Parallel()

	const concept = "---\ntype: concept\n---\n"
	files := map[string]string{
		"Concepts/golang/Slice.md": concept, "Concepts/golang/Idea.md": concept, "Concepts/golang/Loose.md": concept, "Concepts/Seed.md": "---\ntype: concept\nbased_on: ['[[Idea]]']\n---\n",
		"Concepts/Twin/Page.md": concept, "Other/Twin/Page.md": concept,
		"Maps/Atlas.md": "---\ntype: atlas\n---\n- [[Slice]]\n- [[Twin/Page]]\n", "Maps/Notes.md": "---\ntype: note\n---\n[[Seed]]\n",
	}
	contract := contractText(t, nil, everyFolder, `checked = ["Concepts", "Maps"]`, "[types.moc]", "[types.atlas]")
	want := `{"total_concepts":5,"domains":[{"domain":"(none)","concepts":1,"mounted":0,"pending_mount":1,"orphan":0},` +
		`{"domain":"Twin","concepts":1,"mounted":1,"pending_mount":0,"orphan":0},{"domain":"golang","concepts":3,"mounted":1,"pending_mount":1,"orphan":1}],` +
		`"pending_mount":["Concepts/Seed.md","Concepts/golang/Idea.md"],"orphans":["Concepts/golang/Loose.md"]}` + "\n"
	if got := coverage(t, &CoverageOptions{Root: folder{files: files, contract: contract}.write(t)}); got != want {
		t.Errorf("(-want +got):\n%s", cmp.Diff(want, got))
	}

	// A vault whose rules file declares no concept type has nothing to cover.
	none := folder{files: files, contract: edited(t, contract, "[types.concept]\n", "")}.write(t)
	out := coverage(t, &CoverageOptions{Root: none})
	human, whole := strings.CutSuffix(coverage(t, &CoverageOptions{Root: none, Format: FormatHuman}), "\n")
	if !whole || !strings.Contains(out, `"total_concepts":0`) || !strings.Contains(out, `"not_applicable":`+strconv.Quote(human)) {
		t.Errorf("with no concept type coverage says\n%s%s", out, human)
	}
}

// TestAnEmptyVault holds the shape a program reads when there is nothing in it.
func TestAnEmptyVault(t *testing.T) {
	t.Parallel()

	root := folder{}.write(t)
	if out, exit := check(t, &CheckOptions{Root: root}); out != "" || exit != 0 {
		t.Errorf("check = %q, exit %d", out, exit)
	}
	if got, want := coverage(t, &CoverageOptions{Root: root}), `{"total_concepts":0,"domains":[],"pending_mount":[],"orphans":[]}`+"\n"; got != want {
		t.Errorf("coverage = %s, want %s", got, want)
	}
	if out, exit := exists(t, &ExistsOptions{Root: root, Name: "Any"}); out != `{"query":"Any","matches":[]}`+"\n" || exit != 1 {
		t.Errorf("exists = %s, exit %d", out, exit)
	}
}

// TestReports holds each line of a report to its rule and its place, and the
// Markdown one to writing no link of its own out of a note's words.
func TestReports(t *testing.T) {
	t.Parallel()

	link := func(path string, line int, target string) Finding {
		return Finding{RuleID: RuleLinkBroken, Severity: SeverityWarn, Path: path, Line: &line, Target: &target, Message: "[[" + target + "]] resolves to no note"}
	}
	bare := func(field string) Finding {
		return Finding{RuleID: RuleSchemaRequired, Severity: SeverityError, Path: "Notes/Bare.md", Field: &field, Message: field + " is missing"}
	}
	for _, tt := range []struct {
		findings        []Finding
		human, markdown []string
	}{
		{
			[]Finding{link("Notes/One.md", 19, "Nobody wrote this")},
			[]string{"1 finding: ", "  [warn] link.broken  [[Nobody wrote this]] resolves to no note  (Notes/One.md:19)\n"},
			[]string{"1 finding — ", "- `warn` `link.broken` [\\[Nobody wrote this]\\] resolves to no note — Notes/One.md:19\n"},
		},
		{
			[]Finding{link("Notes/A.md", 3, "x`<b>y</b>"), link("Notes/B.md", 7, "x`<b>y</b>")},
			[]string{"2 findings: ", "(Notes/A.md:3, and 1 more place)\n"},
			[]string{"2 findings — ", " — Notes/A.md:3, and 1 more place\n", "- **×2** ``[[x`<b>y</b>]]`` (broken)"},
		},
		{
			[]Finding{link("Notes/A.md", 3, "x``y`[[In"), link("Notes/B.md", 7, "x``y`[[In")}, nil,
			[]string{"- **×2** ```[[x``y`[[In]]``` (broken)"},
		},
		{
			[]Finding{bare("slug"), bare("lang")},
			[]string{"schema.required  slug is missing  (Notes/Bare.md)\n", "schema.required  lang is missing  (Notes/Bare.md)\n"},
			[]string{"`schema.required` slug is missing — Notes/Bare.md\n", "`schema.required` lang is missing — Notes/Bare.md\n"},
		},
	} {
		human, markdown := humanReport(tt.findings, nil), markdownReport(tt.findings, nil)
		in := func(text string) func(string) bool {
			return func(part string) bool { return strings.Contains(text, part) }
		}
		if got := slices.DeleteFunc(tt.human, in(human)); len(got) != 0 {
			t.Errorf("the report lacks %q:\n%s", got, human)
		}
		if got := slices.DeleteFunc(tt.markdown, in(markdown)); len(got) != 0 {
			t.Errorf("the Markdown report lacks %q:\n%s", got, markdown)
		}
		if links := LinkTargets(markdown); len(links) != 0 {
			t.Errorf("the Markdown report writes links of its own: %v", links)
		}
	}
}
