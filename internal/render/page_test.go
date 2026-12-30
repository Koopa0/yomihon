package render_test

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/figure"
	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/wording"
)

// shelf is the library every page here is rendered in: the notes a name can
// reach, by path, with the body each was captured with.
var shelf = map[string]string{
	"Notes/Page.md":   "Mine. ^own\n",
	"Notes/Other.md":  "Opening words. ^lead\n\n## Dose\n\nFirst dose.\n\n### Under\n\nDeeper. ^deep-1\n\n## Dose\n\nSecond dose.\n\n> ## Quoted\n\n![[Child]]\n",
	"Notes/Child.md":  "A child paragraph[^1]. ^child\n\n## Brought\n\n![](photo.png) and ![[Other]].\n\n[^1]: Its own note.\n",
	"Notes/日本.md":     "## 助詞 は\n\n本文。\n",
	"A/Twin.md":       "One.",
	"B/Twin.md":       "Two.",
	`Notes/x"><i>.md`: "Named.",
	"Notes/Open.md":   "Seen.\n\n%% never closed\n\nHidden.\n",
	"Notes/Loose.md":  "> Quoted setext\n> ===\n\n- ## Listed\n\n`![[Child]]` \\![[Child]] ![[photo.png]] ![[Ghost]] [[Child]] ![[Other#Gone]]\n\nwords\n\n---\n",
	"Notes/Wide.md":   "## A &amp; B {sequence=primary}\n\nPrimary. [[#A & B]] [up](Other.md)\n\n## What's new?\n\n![[Child#Brought]]\n",
}

// files are what else the folder holds. Private/ is withheld from the scan.
var files = []string{
	"Files/plan.pdf", "Files/sketch.canvas", "Files/drawing.svg", "Files/data.csv", "Files/a & b.png", "Notes/photo.png", "Notes/a&copy.png", `Files/x"><i>.pdf`, `Files/x"><i>.png`,
	"Files/still.html", "Files/runs.html", "Files/new.html", "Files/old.html", "Files/lost.html", "Files/frame.html",
}

type library struct{}

func (library) Transclusion(p string) (string, bool) { body, ok := shelf[p]; return body, ok }
func (library) TitledBy(name string) []string {
	return map[string][]string{"Only Title": {"Other"}, "Two Titles": {"Other", "Child"}}[name]
}
func (library) OutsideScan(p string) bool { return strings.HasPrefix(p, "Private/") }
func (library) IsDirectory(p string) bool { return p == "Notes" }
func (l library) MissingFile(p string) bool {
	_, note := shelf[p]
	return !note && !l.IsDirectory(p) && !slices.Contains(files, p)
}

func (library) Figure(p string) render.FigureState {
	scripted := figure.Inspect([]byte("<script>draw()</script>"))
	switch path.Base(p) {
	case "still.html":
		return render.FigureState{Read: true, Inspection: figure.Inspect([]byte("<p>still</p>"))}
	case "runs.html":
		return render.FigureState{Read: true, Inspection: scripted, Approval: render.Approved}
	case "new.html":
		return render.FigureState{Read: true, Inspection: scripted}
	case "old.html":
		return render.FigureState{Read: true, Inspection: scripted, Approval: render.Lapsed}
	case "lost.html":
		return render.FigureState{Read: true, Inspection: scripted, Approval: render.Approved, ApprovalsUnreadable: true}
	case "frame.html":
		return render.FigureState{Read: true, Inspection: figure.Inspect([]byte("<iframe src=x></iframe>"))}
	}
	return render.FigureState{}
}

func pipeline() *render.Pipeline {
	var notes []graph.NoteInput
	for p := range shelf {
		notes = append(notes, graph.NoteInput{RelPath: p})
	}
	return render.New(graph.BuildFromNotes(notes, files), library{}, library{}, library{}).WithFigures(library{})
}

func page(body string) render.Result {
	return pipeline().HTMLIn("", "Notes/Page.md", "Page", body, wording.En)
}

// written is everything one render answers: the HTML, then a line for each
// thing it says beside it.
func written(r *render.Result) string {
	var b strings.Builder
	b.WriteString(strings.TrimRight(r.HTML, "\n") + "\n")
	if r.TitleAnchor != "" {
		fmt.Fprintf(&b, "title: %s\n", r.TitleAnchor)
	}
	for _, e := range r.TOC {
		fmt.Fprintf(&b, "contents: h%d %q #%s", e.Level, e.Text, e.ID)
		if e.Folded {
			b.WriteString(" folded")
		}
		b.WriteByte('\n')
	}
	if len(r.Blocks) > 0 {
		fmt.Fprintf(&b, "blocks: %s\n", strings.Join(r.Blocks, " "))
	}
	for i := range r.Diagnostics {
		d := &r.Diagnostics[i]
		place := ""
		if d.Section != "" {
			place = " section " + d.Section
		} else if d.Block != "" {
			place = " block " + d.Block
		}
		fmt.Fprintf(&b, "fault: %s %q%s: %s\n", d.Kind, d.Target, place, d.Message)
	}
	return b.String()
}

// TestPages renders each case under testdata/pages and holds the whole answer.
// A case is its name after "=== ", its Markdown, and after "--->" what it
// becomes.
func TestPages(t *testing.T) {
	t.Parallel()
	eachCase(t, "testdata/pages", func(body string) string { r := page(body); return written(&r) })
}

func eachCase(t *testing.T, dir string, answer func(body string) string) {
	t.Helper()
	names, err := filepath.Glob(dir + "/*.txt")
	if err != nil || len(names) == 0 {
		t.Fatalf("no cases under %s: %v", dir, err)
	}
	for _, name := range names {
		data, err := os.ReadFile(name) // #nosec G304 -- the package's own cases
		if err != nil {
			t.Fatal(err)
		}
		for _, one := range strings.Split("\n"+string(data), "\n=== ")[1:] {
			title, rest, _ := strings.Cut(one, "\n")
			body, want, _ := strings.Cut(rest+"\n", "--->\n")
			t.Run(strings.TrimSuffix(path.Base(name), ".txt")+"/"+title, func(t *testing.T) {
				t.Parallel()
				if diff := cmp.Diff(strings.TrimRight(want, "\n"), strings.TrimRight(answer(body), "\n")); diff != "" {
					t.Errorf("mismatch (-want +got):\n%s", diff)
				}
			})
		}
	}
}
