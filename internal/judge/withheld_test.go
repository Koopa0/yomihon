package judge

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/text/unicode/norm"

	"github.com/koopa0/yomihon/internal/egress"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/vault"
)

var everyCommand = []string{"check", "coverage", "exists"}

// run drives one command, calling reached at each moment inside it. A refused
// run has published nothing.
func run(ctx context.Context, tb testing.TB, command, root, name string, reached func(moment)) (string, error) {
	tb.Helper()
	var payload egress.Payload
	var exit int
	var err error
	switch command {
	case "check":
		payload, exit, err = RunCheck(ctx, &CheckOptions{Root: root, reached: reached})
	case "coverage":
		payload, exit, err = RunCoverage(ctx, &CoverageOptions{Root: root, reached: reached})
	default:
		payload, exit, err = RunExists(ctx, &ExistsOptions{Root: root, Name: name, reached: reached})
	}
	out, _ := written(tb, payload, exit, nil)
	if err != nil && out != "" {
		tb.Errorf("%s publishes %q beside its refusal", command, out)
	}
	return out, err
}

// at calls do when a run reaches when.
func at(when moment, do func()) func(moment) {
	return func(m moment) {
		if m == when {
			do()
		}
	}
}

// TestNoCommandShowsWithheldGround fills a withheld folder with everything a
// readable note could meet: its names, titles and aliases shared, its links
// broken, its plans, its maps, its images. Whatever the scope and the format,
// nothing of it is printed, and nothing the readable notes are told is changed
// by it. exists says only that a withheld note answers.
func TestNoCommandShowsWithheldGround(t *testing.T) {
	t.Parallel()

	const front = "---\ntype: note\ncreated: 2026-01-01\n"
	root := folder{withheld: []string{"Private"}, files: map[string]string{
		"Notes/pair.md":  front + "aliases: [shared]\n---\n# Shared title\n",
		"Lab/pair.md":    front + "aliases: [shared]\n---\n",
		"Notes/lone.md":  front + "aliases: [mine]\n---\n",
		"Notes/title.md": "%%\n# Hush heading\n%%\n",
		"Notes/cites.md": front + "based_on: [unit-slug]\n---\n[[pair]] [[lone]] [[Shared title]] [[Hush's title]] [[Planned there]] [[Hush#Gone]] [x](../Private/unit.md#gone) [y](../Private/none.md)\n" +
			"![](../Private/hush.png) ![[Private/none.png]] ![](/Priv%61te/none.png) `Private/none.md`\n",
		"Notes/twin.md": "", "Lab/twin.md": "",
		"Notes/idea.md":   "---\ntype: concept\nsource_locator: p\ncreated: 2026-01-01\n---\n",
		"Private/pair.md": front + "aliases: [shared, mine]\n---\n# Shared title\n",
		"Private/lone.md": "", "Private/deep/Hush.md": "---\ntype: hush\n---\n# Hush's title\n\n[[Hush missing]] [z](../../Notes/hush-missing.md) ![](hush-image.png) [[lone#Hush]] [[twin]]\n\n> [!note] **Hush**\n\n[hush]: u\n",
		"Private/unit.md":  "---\ntype: lesson\nslug: unit-slug\n---\n",
		"Private/map.md":   "---\ntype: moc\n---\n- [[idea]]\n\n## 缺口\n- Planned there\n",
		"Private/kept.md":  "---\ntype: concept\n---\n",
		"Private/hush.png": "",
	}}.write(t)

	want := []string{
		"collision.name pair", "collision.alias aliases shared", "link.title_not_alias Shared title",
		"link.broken Hush's title", "link.broken Planned there", "provenance.unresolved based_on unit-slug",
	}
	all := findings(t, root)
	if diff := cmp.Diff(want, said(all), sorted); diff != "" {
		t.Errorf("check (-want +got):\n%s", diff)
	}
	for _, f := range all {
		if f.RuleID == RuleCollisionName && len(f.CollisionMembers) != 2 || f.RuleID == RuleLinkTitleNotAlias && len(f.CollisionMembers) != 0 {
			t.Errorf("a withheld file is counted: %+v", f)
		}
	}
	hidden := func(what, out string) {
		t.Helper()
		for _, word := range []string{"Private", "hush.png", "Hush.md", "hush-", "Hush missing", "Hush heading", "**Hush**"} {
			if strings.Contains(out, word) {
				t.Errorf("%s prints %q:\n%s", what, word, out)
			}
		}
	}
	for _, format := range []Format{FormatJSON, FormatHuman, FormatMarkdown} {
		for _, o := range []CheckOptions{{}, {All: true}, {Paths: []string{"Notes"}}, {All: true, Paths: []string{"Notes"}}} {
			o.Root, o.Format = root, format
			out, _ := check(t, &o)
			hidden(fmt.Sprintf("check %+v", o), out)
			if !strings.Contains(out, "Planned there") {
				t.Errorf("check %+v lost what the readable note is told:\n%s", o, out)
			}
		}
		if format == FormatMarkdown {
			continue
		}
		out := coverage(t, &CoverageOptions{Root: root, Format: format})
		hidden("coverage", out)
		if !strings.Contains(out, "Notes/idea.md") {
			t.Errorf("a withheld map mounts a readable concept:\n%s", out)
		}
		for name, exit := range map[string]int{"Hush": 0, "Hush's title": 0, "deep/Hush": 0, "ｈｕｓｈ": 1, "Hush heading": 1} {
			out, got := exists(t, &ExistsOptions{Root: root, Name: name, Format: format})
			if got != exit {
				t.Errorf("exists %q exits %d, want %d", name, got, exit)
			}
			hidden("exists "+name, strings.Replace(out, name, "", 1))
			if want := fmt.Sprintf(`{"query":%q,"matches":[],"withheld":true}`+"\n", name); format == FormatJSON && exit == 0 && out != want {
				t.Errorf("exists %q = %s, want %s", name, out, want)
			}
		}
	}
	out, _ := exists(t, &ExistsOptions{Root: root, Name: "mine"})
	if want := `{"query":"mine","matches":[{"path":"Notes/lone.md","field":"alias","value":"mine"}],"withheld":true}` + "\n"; out != want {
		t.Errorf("exists = %s, want %s", out, want)
	}
	for _, scope := range []string{"Private", "Private/deep/Hush.md"} {
		if _, _, err := RunCheck(t.Context(), &CheckOptions{Root: root, Paths: []string{scope}}); err == nil || !strings.Contains(err.Error(), "withholds") {
			t.Errorf("check over %s = %v, want it to say the folder is withheld", scope, err)
		}
	}
}

// TestALinkIntoWithheldGroundIsNeverAnswered holds the report to one text
// whether or not the withheld file is there, however the link spells it.
func TestALinkIntoWithheldGroundIsNeverAnswered(t *testing.T) {
	t.Parallel()

	body := "---\ntype: note\ncreated: 2026-01-01\nbased_on: [\"[[Private/n]]\"]\n---\n" + strings.Join([]string{
		"![](missing.png) [[Missing]]",
		"![](../Private/a.png)", "![](/Priv%61te/a.png)", "![](/Private/cafe%CC%81.png)", "![[Private/a.png]]",
		"[a](../Private/n.md)", "[a](../Private/n.md#gone)", "[a](../Private/n.md#^gone)", "`Private/n.md`",
		"[[Private/n]]", "[[private/n.md#gone]]", "![[Private/n]]",
	}, "\n\n")
	bare := folder{withheld: []string{"Private"}, files: map[string]string{citing: body}}
	held := folder{withheld: []string{"Private"}, files: with(map[string]string{"Private/a.png": "", "Private/caf\u00e9.png": "", "Private/n.md": "## A\n"}, body)}
	without, _ := check(t, &CheckOptions{Root: bare.write(t), All: true})
	present, _ := check(t, &CheckOptions{Root: held.write(t), All: true})
	if without != present || strings.Contains(without, "Private") {
		t.Errorf("the report shows whether a withheld file is there:\nabsent  %s\npresent %s", without, present)
	}
	if got := said(decode(t, without)); len(got) != 2 {
		t.Errorf("findings = %v, want the two about readable ground", got)
	}
}

// TestNoAnswerDependsOnWhatAWithheldNoteHolds holds every command to one answer
// about readable notes whatever is written in the withheld ones they reach: a
// note they embed, whose headings and block addresses would land on their pages,
// and a course of their own domain.
func TestNoAnswerDependsOnWhatAWithheldNoteHolds(t *testing.T) {
	t.Parallel()

	answers := func(hush, course string) (checked, covered string) {
		root := folder{withheld: []string{"Private", "Concepts/go/Aside", "Concepts/go/Zen"}, files: map[string]string{
			"Private/Hush.md": hush, "Concepts/go/Aside/Path.md": course, "Concepts/go/Zen/Path.md": course,
			"Notes/relay.md": "![[Hush]]\n\n## Own\n\n[a](#absent) [b](#absent-1) [c](#own#absent) [d](#^absent)\n",
			"Notes/part.md":  "![[Hush#Absent]] ![[Hush#^absent]]\n\n[[Hush#Absent]]\n",
			"Notes/twice.md": "![[relay]]\n\n[a](#absent)\n",
			"Notes/cites.md": "[[relay#Absent]] [[relay#absent-1]] [[relay#Own#Absent]] [[relay#^absent]] [[relay#Own]] [[part#Absent]] ![[relay#Absent]]\n" +
				"[x](relay.md#absent) [y](relay.md#own#absent) [z](relay.md#^absent)\n",
			"Concepts/go/Course.md": "---\ntype: study-path\n---\n## A {sequence=primary}\n\n- [[One]]\n", "Concepts/go/One.md": "---\ntype: lesson\n---\n", "Concepts/go/Two.md": "---\ntype: lesson\n---\n",
		}}.write(t)
		checked, _ = check(t, &CheckOptions{Root: root, All: true})
		return checked, coverage(t, &CoverageOptions{Root: root})
	}
	checked, covered := answers("", "")
	for _, held := range [][2]string{
		{"## Absent\n\n### Absent\n\nwords ^absent\n", "---\ntype: study-path\n---\n## A {sequence=primary}\n\n- [[Two]]\n"},
		{"## Own\n\nwords\n\n## Absent\n", "---\ntype: study-path\n---\n"},
	} {
		if again, counted := answers(held[0], held[1]); again != checked || counted != covered {
			t.Errorf("the answer changes with %q (-empty +held):\n%s%s", held, cmp.Diff(checked, again), cmp.Diff(covered, counted))
		}
	}
	want := []string{"link.block_missing #^absent", "link.block_missing relay#^absent", "link.block_missing relay.md#^absent", "embed.section_missing relay#Absent", "link.section_missing #absent"}
	if diff := cmp.Diff(want, said(decode(t, checked), "link.", "embed."), sorted); diff != "" {
		t.Errorf("(-want +got):\n%s", diff)
	}
	if got := said(decode(t, checked), "course.disk"); len(got) != 1 {
		t.Errorf("the unit no readable course lists is not reported once: %v", got)
	}
}

// TestARunWithoutItsRulesPublishesNothing holds every command to refusing when
// the rules file cannot be honoured, at the start or at any moment before the
// output, and to a refusal that shows nothing the rules close.
func TestARunWithoutItsRulesPublishesNothing(t *testing.T) {
	t.Parallel()

	const note = "Hushed/Secret Plan.md"
	hushed := contractText(t, []string{"Hushed"})
	open := contractText(t, nil)
	replace := func(text string) func(string) {
		return func(root string) { write(t, root, schema.ContractRelPath, text) }
	}
	holding := func(rules string) map[string]string {
		return map[string]string{note: "# Secret Plan\n", "Notes/a.md": "", schema.ContractRelPath: rules}
	}
	nested := map[string]string{"v/" + schema.ContractRelPath: hushed, "v/" + note: "# Secret Plan\n"}
	lose := func(root string) {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(note))); err != nil {
			t.Error(err)
		}
	}
	for _, tt := range []struct {
		name  string
		files map[string]string
		from  string // the folder below the root the command is given

		when   moment
		change func(root string) // what happens to the folder then

		want  error
		names string // the path below the root the refusal has to name
	}{
		{name: "no folder", from: "none", want: errVaultScan},
		{name: "no privacy table", files: holding(strings.Replace(open, "[privacy]\nnever_egress_dirs = []\n", "", 1)), want: egress.ErrUnavailable},
		{name: "a refused privacy table", files: holding(strings.Replace(open, "dirs = []", `dirs = ["."]`, 1)), want: egress.ErrUnavailable},
		{name: "rules that are not TOML", files: holding(open + "\n[malformed"), want: egress.ErrUnavailable},
		{name: "inside a vault", files: nested, from: "v/Hushed", want: egress.ErrRulesFileNearby, names: "v"},
		{name: "above a vault", files: nested, want: egress.ErrRulesFileNearby, names: "v"},
		{
			name: "a vault moved in", files: map[string]string{"Notes/a.md": ""}, want: egress.ErrRulesFileNearby,
			when: rulesRead, change: func(root string) {
				write(t, root, "Later/"+schema.ContractRelPath, hushed)
				write(t, root, "Later/"+note, "# Secret Plan\n")
			},
		},
		{name: "rules that appear", files: map[string]string{note: ""}, when: scanned, change: replace(hushed), want: egress.ErrUnavailable},
		{name: "rules narrowed", files: holding(open), when: scanned, change: replace(hushed), want: egress.ErrUnavailable},
		{name: "rules narrowed once the output exists", files: holding(open), when: answered, change: replace(hushed), want: egress.ErrUnavailable},
		{name: "rules narrowed, and a note lost", files: holding(open), when: scanned, change: func(root string) { replace(hushed)(root); lose(root) }, want: egress.ErrUnavailable},
		{name: "a withheld note lost", files: holding(hushed), when: scanned, change: lose, want: errWithheldUnreadable},
	} {
		for _, command := range everyCommand {
			t.Run(tt.name+"/"+command, func(t *testing.T) {
				t.Parallel()
				root := t.TempDir()
				for rel, text := range tt.files {
					write(t, root, rel, text)
				}
				_, err := run(t.Context(), t, command, filepath.Join(root, filepath.FromSlash(tt.from)), "Secret Plan", at(tt.when, func() {
					if tt.change != nil {
						tt.change(root)
					}
				}))
				if !errors.Is(err, tt.want) {
					t.Fatalf("error = %v, want %v", err, tt.want)
				}
				for _, word := range []string{"Hushed", "Secret", "malformed", "expected"} {
					if strings.Contains(err.Error(), word) {
						t.Errorf("the refusal says %q: %v", word, err)
					}
				}
				if tt.names != "" {
					resolved, linkErr := filepath.EvalSymlinks(root)
					if linkErr != nil {
						t.Fatal(linkErr)
					}
					if !strings.Contains(err.Error(), strconv.Quote(filepath.Join(resolved, tt.names))) {
						t.Errorf("the refusal does not name the vault's own folder: %v", err)
					}
				}
			})
		}
	}
}

// TestAFolderWithNoRulesWithholdsNothing holds the other side: a folder nobody
// wrote rules for is answered about whole, and told so.
func TestAFolderWithNoRulesWithholdsNothing(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, root, "Private/Secret.md", "[[Missing]]\n")
	checked, _ := check(t, &CheckOptions{Root: root, Format: FormatHuman})
	found, _ := exists(t, &ExistsOptions{Root: root, Name: "Secret", Format: FormatHuman})
	for out, lead := range map[string]string{
		checked: noRulesChecks + "\n", found: egress.NoRulesFile + "\n",
		coverage(t, &CoverageOptions{Root: root, Format: FormatHuman}): egress.NoRulesFile,
	} {
		if !strings.HasPrefix(out, lead) {
			t.Errorf("the output does not open with %q:\n%s", lead, out)
		}
	}
	if !strings.Contains(checked, "Private/Secret.md") || !strings.Contains(found, "Private/Secret.md") || strings.Contains(found, "withholds") {
		t.Errorf("a note is held back from a folder with no rules:\n%s\n%s", checked, found)
	}
}

// TestAWithheldFileThatCannotBeReadIsNotDescribed holds what a failure may say:
// for readable ground the path and the cause, for withheld ground neither, and
// not how many files there were.
func TestAWithheldFileThatCannotBeReadIsNotDescribed(t *testing.T) {
	t.Parallel()

	hush := norm.NFD.String("だ体")
	days := func(sealed ...string) folder {
		return folder{withheld: []string{"だ体"}, sealed: sealed, files: map[string]string{
			"Notes/ok.md": "[[Ghost]] [[Twin]] [[a#Gone]]\n", "Notes/a.md": "# Readable\n",
			hush + "/1.md": "# Kept\n", hush + "/2.md": "# Kept\n",
		}}
	}
	one, _ := check(t, &CheckOptions{Root: days(hush + "/1.md").write(t)})
	two, _ := check(t, &CheckOptions{Root: days(hush+"/1.md", hush+"/2.md").write(t)})
	if one != two {
		t.Errorf("the report counts the withheld files:\n%s\n%s", one, two)
	}
	all := decode(t, one)
	if diff := cmp.Diff([]string{"scan.unreadable", "link.section_missing a#Gone"}, said(all), sorted); diff != "" {
		t.Errorf("check (-want +got):\n%s", diff)
	}
	if strings.Contains(one, "だ体") || strings.Contains(one, hush) || strings.Contains(one, "denied") || all[0].Path != "" {
		t.Errorf("the report describes withheld ground:\n%s", one)
	}
	for _, format := range []Format{FormatHuman, FormatMarkdown} {
		out, _ := check(t, &CheckOptions{Root: days(hush + "/1.md").write(t), Format: format})
		if strings.Contains(out, "()") || strings.Contains(out, "— \n") || strings.Contains(out, "—\n") || strings.Contains(out, "だ体") {
			t.Errorf("a line about no path trails off, or names one:\n%s", out)
		}
	}

	readable := folder{files: map[string]string{"Notes/bad/a.md": "", "Notes/ok.md": ""}}
	for _, tt := range []struct {
		folder

		refused bool // whether check refuses too
		says    []string
	}{
		{days(hush + "/1.md"), false, nil},
		{days(hush), true, nil},
		{folder{files: readable.files, sealed: []string{"Notes/bad/a.md"}}, false, []string{"Notes/bad/a.md", "permission denied"}},
		{folder{files: readable.files, sealed: []string{"Notes/bad"}}, true, []string{"Notes/bad", "permission denied"}},
		{folder{files: readable.files, sealed: []string{"Notes/bad/a.md", "Notes/ok.md"}}, true, []string{"Notes/bad/a.md", "permission denied"}},
	} {
		root := tt.write(t)
		for _, command := range everyCommand {
			_, err := run(t.Context(), t, command, root, "nothing", nil)
			switch {
			case command == "check" && !tt.refused:
				if err != nil {
					t.Errorf("check refuses over sealed %q: %v", tt.sealed, err)
				}
			case err == nil:
				t.Errorf("%s answers over sealed %q", command, tt.sealed)
			case tt.says == nil && err.Error() != errWithheldUnreadable.Error():
				t.Errorf("%s = %v, want the sentence that names nothing", command, err)
			}
			for _, part := range tt.says {
				if err != nil && !strings.Contains(err.Error(), part) {
					t.Errorf("%s = %v, want it to say %q", command, err, part)
				}
			}
		}
	}
}

// TestAScanFailureNamesOnlyAPathTheRulesCanAnswerFor holds a path the scan
// failed on, whatever shape it comes in, to being named only when the rules can
// be asked about it.
func TestAScanFailureNamesOnlyAPathTheRulesCanAnswerFor(t *testing.T) {
	t.Parallel()

	root := folder{withheld: []string{"Hushed"}, files: map[string]string{"Notes/a.md": ""}}.write(t)
	reader, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := reader.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	authority, err := loadScanAuthority(t.Context(), reader)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]error{
		".": errVaultScan, "": errVaultScan, "/etc/passwd": errVaultScan, "../elsewhere": errVaultScan, `Hushed\a.md`: errVaultScan,
		"Hushed/a.md": errWithheldUnreadable,
	} {
		cause := fmt.Errorf("list: %w", &fs.PathError{Op: "openat", Path: path, Err: fs.ErrPermission})
		if got := scanStopped(cause, authority); !errors.Is(got, want) {
			t.Errorf("scanStopped(%q) = %v, want %v", path, got, want)
		}
	}
}

// TestARunReadsOneFolder holds a run to the folder it opened: files that arrive
// or are swapped while it reads are not taken for the ones it saw, and a run
// stopped halfway is no report of the half.
func TestARunReadsOneFolder(t *testing.T) {
	t.Parallel()

	files := map[string]string{"Notes/One.md": "[late](Late.md)\n", "Notes/Two.md": "", "Keep/Three.md": ""}
	rename := func(from, to string) {
		if err := os.Rename(from, to); err != nil {
			t.Error(err)
		}
	}
	for _, command := range everyCommand {
		t.Run(command, func(t *testing.T) {
			t.Parallel()

			for what, swap := range map[string]func(root string){
				"a file": func(root string) {
					rename(filepath.Join(root, "Notes", "Two.md"), filepath.Join(root, "Notes", "Two.old"))
					write(t, root, "Notes/Two.md", "")
				},
				"a folder": func(root string) {
					rename(filepath.Join(root, "Notes"), filepath.Join(root, "Old"))
					write(t, root, "Notes/One.md", "")
				},
			} {
				root := folder{files: files}.write(t)
				_, err := run(t.Context(), t, command, root, "One", at(scanned, func() { swap(root) }))
				if err == nil || !strings.Contains(err.Error(), "no longer names the observed file") {
					t.Errorf("%s swapped under the run: %v, want a refusal", what, err)
				}
			}

			root := folder{files: files}.write(t)
			moved := filepath.Join(t.TempDir(), "moved")
			out, err := run(t.Context(), t, command, root, "Late", at(scanned, func() {
				write(t, root, "Notes/Late.md", "")
				rename(root, moved)
				write(t, root, "Notes/Other.md", "[[Nowhere]]\n")
			}))
			if err != nil || strings.Contains(out, "Other") || command == "check" && !strings.Contains(out, "Late.md") || strings.Contains(out, "Notes/Late.md\",") {
				t.Errorf("the vault moved away and another took its place: %q, %v, want the answer about the first as it was scanned", out, err)
			}

			ctx, cancel := context.WithCancel(t.Context())
			_, err = run(ctx, t, command, folder{files: files}.write(t), "One", at(scanned, cancel))
			if !errors.Is(err, context.Canceled) || errors.Is(err, egress.ErrUnavailable) {
				t.Errorf("stopped after the scan: %v, want the stop", err)
			}
			if _, err = run(ctx, t, command, folder{files: files}.write(t), "One", nil); !errors.Is(err, context.Canceled) || errors.Is(err, egress.ErrUnavailable) {
				t.Errorf("stopped before it began: %v, want the stop", err)
			}
		})
	}
}
