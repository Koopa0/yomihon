package nav

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/vault"
)

// folder is a vault as text, by path, and what the snapshot would add to it.
type folder struct {
	files    map[string]string
	domains  map[string]string
	modified map[string]time.Time
	contract *schema.Contract // the shared test contract when nil
	walkers  coreWalkers      // the real ones when zero
}

func (f folder) model(t *testing.T) *Model {
	t.Helper()
	if f.contract == nil {
		f.contract = testContract(t)
	}
	if f.walkers.path == nil {
		f.walkers = coreWalkers{path: buildPath, mapping: parseMap}
	}
	var captured []capturedFile
	var notes []*vault.Note
	for _, path := range slices.SortedFunc(maps.Keys(f.files), vault.ComparePaths) {
		file := capturedFile{path: path, modified: f.modified[path]}
		if vault.IsMarkdown(path) {
			file.note = vault.Parse(path, []byte(f.files[path]))
			file.note.Domain = f.domains[path]
			notes = append(notes, file.note)
		}
		captured = append(captured, file)
	}
	c := f.contract
	return newModel(captured, graph.New(notes, nil), c.NavigationRoles(), c.KnowledgeScope(), c.ArtifactPolicy(),
		c.JournalDir(), c.ArticleLanguage(), c.AuthoredDate(), f.walkers)
}

func testContract(tb testing.TB) *schema.Contract {
	tb.Helper()
	contract, err := schema.LoadFile(filepath.Join("..", "schema", "testdata", "contract.toml"))
	if err != nil {
		tb.Fatalf("schema.LoadFile: %v", err)
	}
	return contract
}

// editedContract is the test contract with one piece of its text replaced.
func editedContract(t *testing.T, from, to string) *schema.Contract {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("..", "schema", "testdata", "contract.toml"))
	if err != nil {
		t.Fatalf("read contract: %v", err)
	}
	if !strings.Contains(string(text), from) {
		t.Fatalf("the test contract does not hold %q", from)
	}
	path := filepath.Join(t.TempDir(), "contract.toml")
	if err = os.WriteFile(path, []byte(strings.Replace(string(text), from, to, 1)), 0o600); err != nil { // #nosec G703 -- a file in this test's own temporary folder
		t.Fatalf("write contract: %v", err)
	}
	contract, err := schema.LoadFile(path)
	if err != nil {
		t.Fatalf("schema.LoadFile: %v", err)
	}
	return contract
}

func relPaths[T any](rows []T, path func(T) string) []string {
	var out []string
	for i := range rows {
		out = append(out, path(rows[i]))
	}
	return out
}

func refPath(n NoteRef) string { return n.RelPath }

// TestNewReadsTheScanItIsGiven goes through the scanner once: a file nothing
// parsed is still in its folder, and a note's time is the one the scan took,
// not one read again later.
func TestNewReadsTheScanItIsGiven(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	taken := time.Date(2026, time.July, 9, 14, 30, 0, 0, time.UTC)
	for _, rel := range []string{"Concepts/10.md", "Concepts/9.md", "Concepts/unreadable.md", "Concepts/scan.png"} {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		if err := os.WriteFile(full, nil, 0o600); err != nil { // #nosec G703 -- a file in this test's own temporary folder
			t.Fatalf("WriteFile: %v", err)
		}
		if err := os.Chtimes(full, taken, taken); err != nil {
			t.Fatalf("Chtimes: %v", err)
		}
	}
	reader, err := vault.Open(root)
	if err != nil {
		t.Fatalf("vault.Open: %v", err)
	}
	scan, err := reader.ScanComplete(t.Context())
	if err != nil {
		t.Fatalf("ScanComplete: %v", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}

	notes := map[string]*vault.Note{
		"Concepts/9.md":  vault.Parse("Concepts/9.md", []byte("---\ntype: concept\ndraft: true\n---\n# Nine\n")),
		"Concepts/10.md": vault.Parse("Concepts/10.md", []byte("prose\n")),
	}
	c := testContract(t)
	entries := scan.Files()
	slices.Reverse(entries)
	m := New(entries, notes, graph.New(nil, nil), c.NavigationRoles(), c.KnowledgeScope(), c.ArtifactPolicy(),
		c.JournalDir(), c.ArticleLanguage(), c.AuthoredDate())

	wantNotes := []NoteSummary{
		{Title: "Nine", RelPath: "Concepts/9.md", Type: "concept", Draft: true, Modified: taken},
		{Title: "10", RelPath: "Concepts/10.md", Modified: taken},
	}
	if diff := cmp.Diff(wantNotes, m.KnowledgeNotes()); diff != "" {
		t.Errorf("KnowledgeNotes (-want +got):\n%s", diff)
	}
	_, siblings := m.Siblings("Concepts/9.md")
	want := []string{"Concepts/9.md", "Concepts/10.md", "Concepts/scan.png", "Concepts/unreadable.md"}
	if diff := cmp.Diff(want, relPaths(siblings, refPath)); diff != "" {
		t.Errorf("Siblings (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(ListedFile{Modified: taken, Draft: true}, m.Listed("Concepts/9.md")); diff != "" {
		t.Errorf("Listed (-want +got):\n%s", diff)
	}
}

// TestFolders holds the browse tree: the folders the lifecycle names first and
// the rest in reading order, each note called by its title and any other file
// by its name, down to whatever depth there is.
func TestFolders(t *testing.T) {
	t.Parallel()

	late := time.Date(2026, time.May, 5, 0, 0, 0, 0, time.UTC)
	m := folder{
		files: map[string]string{
			"9-archive/x.md":       "",
			"10-drafts/y.md":       "",
			"CLAUDE.md":            "---\ntitle: Rules\nlang: ja\n---\n",
			"Makefile":             "",
			"Writing/week 9/a.md":  "# **First** title\n",
			"Writing/week 9/b.png": "",
			"Writing/week 10/c.md": "",
			"cOnCePtS/z.md":        "",
			"Concepts/lone.md":     "",
			"Inbox/deep/er/d.md":   "",
		},
		modified: map[string]time.Time{"Writing/week 9/a.md": late.AddDate(0, 0, -1), "Writing/week 10/c.md": late},
	}.model(t)

	var tree []string
	var walk func(folders []Folder)
	walk = func(folders []Folder) {
		for i := range folders {
			tree = append(tree, folders[i].RelPath+"/")
			for _, note := range folders[i].Notes {
				tree = append(tree, note.RelPath+" = "+note.Name)
			}
			walk(folders[i].Subfolders)
		}
	}
	walk(m.Folders())
	want := []string{
		"Inbox/", "Inbox/deep/", "Inbox/deep/er/", "Inbox/deep/er/d.md = d",
		"Concepts/", "Concepts/lone.md = lone",
		"Writing/", "Writing/week 9/", "Writing/week 9/a.md = First title", "Writing/week 9/b.png = b.png",
		"Writing/week 10/", "Writing/week 10/c.md = c",
		"9-archive/", "9-archive/x.md = x", "10-drafts/", "10-drafts/y.md = y",
		"cOnCePtS/", "cOnCePtS/z.md = z",
	}
	if diff := cmp.Diff(want, tree); diff != "" {
		t.Errorf("Folders (-want +got):\n%s", diff)
	}
	wantRoot := []NoteRef{{Name: "Rules", RelPath: "CLAUDE.md", Language: "ja"}, {Name: "Makefile", RelPath: "Makefile"}}
	if diff := cmp.Diff(wantRoot, m.RootNotes()); diff != "" {
		t.Errorf("RootNotes (-want +got):\n%s", diff)
	}

	// The shelf keeps the declared layer, whatever case it is written in.
	folderPath := func(f Folder) string { return f.RelPath }
	if diff := cmp.Diff([]string{"Inbox", "Concepts", "Writing", "cOnCePtS"}, relPaths(m.ShelfFolders(), folderPath)); diff != "" {
		t.Errorf("ShelfFolders (-want +got):\n%s", diff)
	}

	notes, subfolders, ok := m.Directory("Writing")
	if !ok || len(notes) != 0 {
		t.Errorf("Directory(Writing) = %v, found %t, want no files of its own in a folder that is there", notes, ok)
	}
	if diff := cmp.Diff([]string{"Writing/week 9", "Writing/week 10"}, relPaths(subfolders, folderPath)); diff != "" {
		t.Errorf("Directory(Writing) subfolders (-want +got):\n%s", diff)
	}
	if notes, _, ok := m.Directory("Writing/week 9"); !ok || len(notes) != 2 {
		t.Errorf("Directory(Writing/week 9) = %v, found %t, want its two files", notes, ok)
	}
	if _, _, ok := m.Directory("Writing/week 11"); ok {
		t.Error("Directory found a folder the vault does not hold")
	}

	writing := m.Folders()[2]
	if got := writing.NoteCount(); got != 2 {
		t.Errorf("NoteCount = %d, want the two notes and not the image", got)
	}
	if got := m.Latest(&writing); !got.Equal(late) {
		t.Errorf("Latest = %v, want the newest change below, %v", got, late)
	}
}

// TestDirectoryOrdersItsSubfoldersAsItsNotes holds a folder first met late: the
// tree keeps folders in the order files name them, the page sorts them.
func TestDirectoryOrdersItsSubfoldersAsItsNotes(t *testing.T) {
	t.Parallel()

	folders, _ := buildFolderTree([]string{"Writing/第10週/b.md", "Writing/第9週/a.md"}, nil, nil)
	_, subfolders, _ := (&Model{folders: folders}).Directory("Writing")
	got := relPaths(subfolders, func(f Folder) string { return f.Name })
	if diff := cmp.Diff([]string{"第9週", "第10週"}, got); diff != "" {
		t.Errorf("subfolders (-want +got):\n%s", diff)
	}
}

// TestFolderStep holds the step through a folder: from a note to the next note,
// past what is not one; from any other file to whatever lies beside it.
func TestFolderStep(t *testing.T) {
	t.Parallel()

	m := folder{files: map[string]string{
		"Diary/1.md": "", "Diary/2.png": "", "Diary/3.md": "", "Diary/4.md": "", "Diary/5.png": "",
		"Elsewhere/0.md": "",
	}}.model(t)
	for at, want := range map[string][2]string{
		"Diary/1.md":     {"", "Diary/3.md"},
		"Diary/2.png":    {"Diary/1.md", "Diary/3.md"},
		"Diary/3.md":     {"Diary/1.md", "Diary/4.md"},
		"Diary/4.md":     {"Diary/3.md", ""},
		"Diary/5.png":    {"Diary/4.md", ""},
		"Elsewhere/0.md": {"", ""},
		"Diary/gone.md":  {"", ""},
	} {
		prev, next := m.FolderStep(at)
		if got := [2]string{prev.RelPath, next.RelPath}; got != want {
			t.Errorf("FolderStep(%s) = %q, want %q", at, got, want)
		}
	}
}

// TestKnowledgeNotes holds what the recent notes list is taken from: what the
// contract declares as knowledge, typed or not, and everything readable where
// no contract says.
func TestKnowledgeNotes(t *testing.T) {
	t.Parallel()

	f := folder{files: map[string]string{
		"Concepts/typed.md": "---\ntype: concept\n---\n", "Concepts/untyped.md": "",
		"System/templates/card.md": "", "System/reports/machine.md": "",
	}}
	summaryPath := func(n NoteSummary) string { return n.RelPath }

	m := f.model(t)
	if diff := cmp.Diff([]string{"Concepts/typed.md", "Concepts/untyped.md"}, relPaths(m.KnowledgeNotes(), summaryPath)); diff != "" {
		t.Errorf("declared layer (-want +got):\n%s", diff)
	}
	if !m.KnowledgeScoped() {
		t.Error("KnowledgeScoped = false under a declared layer")
	}

	f.contract = new(schema.Contract)
	m = f.model(t)
	if got := len(m.KnowledgeNotes()); got != 4 || m.KnowledgeScoped() {
		t.Errorf("no contract: %d notes, scoped = %t, want all 4 and no layer", got, m.KnowledgeScoped())
	}
	if m.DeclaredClosure().Closed() || m.JournalClosure().Closed() {
		t.Error("no contract closed a projection: nothing was declared, so nothing is withheld")
	}
}

// TestADeclarationThatCannotBeReadWithholdsOnlyWhatItDeclares holds each broken
// declaration to its own reason, with plain reading left as it was.
func TestADeclarationThatCannotBeReadWithholdsOnlyWhatItDeclares(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name, from, to       string
		navigation, artifact string
	}{
		{name: "an unknown role", from: `role = "course"`, to: `role = "missing-role"`, navigation: "missing-role"},
		{name: "one role held twice", from: "[types.inbox]", to: "[types.inbox]\nrole = \"thought\"", navigation: "both hold the thought role"},
		{name: "a templates path outside the vault", from: `["System/templates"]`, to: `["../templates"]`, artifact: "../templates"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m := folder{
				files:    map[string]string{"Concepts/A.md": "", "Maps/M.md": "---\ntype: moc\n---\n## Shelf\n- [[A]]\n"},
				contract: editedContract(t, tt.from, tt.to),
			}.model(t)
			for _, closure := range []struct {
				name, want string
				got        Closure
			}{
				{"navigation", tt.navigation, m.NavigationClosure()},
				{"artifact", tt.artifact, m.ArtifactClosure()},
				{"declared", tt.navigation + tt.artifact, m.DeclaredClosure()},
			} {
				diagnostic := closure.got.Claim().Diagnostic()
				if closure.got.Closed() != (closure.want != "") || !strings.Contains(diagnostic, closure.want) || (diagnostic != "") != (closure.want != "") {
					t.Errorf("%s closure: closed %t, says %q, want the reason to hold %q", closure.name, closure.got.Closed(), diagnostic, closure.want)
				}
			}
			if m.MapCount() != 0 || len(m.Placements("Concepts/A.md")) != 0 {
				t.Error("a map was built from a declaration that could not be read")
			}
			if len(m.KnowledgeNotes()) != 2 || len(m.Folders()) != 2 {
				t.Errorf("plain reading lost notes: %v, %v", m.KnowledgeNotes(), m.Folders())
			}
		})
	}
}

// TestWithoutInstanceProjections holds a page served while the contract cannot
// be trusted: courses, maps and the declared layer go, reading stays, and the
// model every other request reads is not touched.
func TestWithoutInstanceProjections(t *testing.T) {
	t.Parallel()

	m := folder{files: map[string]string{
		"Concepts/A.md": "", "System/x.md": "", "Diary/2026-01-01.md": "", "System/reports/r.md": "",
		"Maps/M.md": "---\ntype: moc\n---\n## Shelf\n- [[A]]\n",
		"Maps/C.md": "---\ntype: study-path\n---\n## Shelf {sequence=primary}\n- [[A]]\n",
	}}.model(t)
	withheld := Shell{Nav: m}.WithoutInstanceProjections(schema.Rejected("contract moved")).Nav

	type projection struct {
		Paths, Maps, Placements, Shelf    int
		Scoped, Closed                    bool
		Folders, Notes, Journals, Reports int
	}
	read := func(m *Model) projection {
		return projection{
			m.PathCount(), m.MapCount(), len(m.Placements("Concepts/A.md")), len(m.ShelfFolders()),
			m.KnowledgeScoped(), m.DeclaredClosure().Closed(),
			len(m.Folders()), len(m.KnowledgeNotes()), m.JournalCount(), len(m.Reports()),
		}
	}
	if diff := cmp.Diff(projection{0, 0, 0, 4, false, true, 4, 3, 1, 1}, read(withheld)); diff != "" {
		t.Errorf("withheld model (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(projection{1, 1, 2, 2, true, false, 4, 3, 1, 1}, read(m)); diff != "" {
		t.Errorf("source model (-want +got):\n%s", diff)
	}
	if got := withheld.DeclaredClosure().Claim().Diagnostic(); got != "contract moved" {
		t.Errorf("reason = %q, want the one given", got)
	}
}

// TestJournal holds the journal to the declared folder and to the day each
// entry is for, never to the time its file changed.
func TestJournal(t *testing.T) {
	t.Parallel()

	touched := time.Date(2030, time.January, 1, 0, 0, 0, 0, time.UTC)
	f := folder{
		files: map[string]string{
			"Diary/2025-08-04.md":            "# Fourth\n",
			"Diary/2025-08-05 night.md":      "",
			"Diary/2025-08-05 a.md":          "",
			"Diary/2025-08-06.md":            "",
			"Diary/2025-01-01 backfilled.md": "---\ncreated: 2025-08-31\n---\n",
			"Diary/loose thoughts.md":        "",
			"Diary/2025-08-07.png":           "",
			"Concepts/2025-08-08.md":         "",
		},
		modified: map[string]time.Time{"Diary/2025-08-04.md": touched},
	}
	m := f.model(t)
	want := []JournalEntry{
		{Title: "2025-01-01 backfilled", RelPath: "Diary/2025-01-01 backfilled.md", Date: "2025-08-31"},
		{Title: "2025-08-06", RelPath: "Diary/2025-08-06.md", Date: "2025-08-06"},
		{Title: "2025-08-05 night", RelPath: "Diary/2025-08-05 night.md", Date: "2025-08-05"},
		{Title: "2025-08-05 a", RelPath: "Diary/2025-08-05 a.md", Date: "2025-08-05"},
		{Title: "Fourth", RelPath: "Diary/2025-08-04.md", Date: "2025-08-04", Modified: touched},
		{Title: "loose thoughts", RelPath: "Diary/loose thoughts.md"},
	}
	if diff := cmp.Diff(want, m.Journal()); diff != "" {
		t.Errorf("Journal (-want +got):\n%s", diff)
	}
	if !m.InJournal("Diary/2025-08-06.md") || m.InJournal("Concepts/2025-08-08.md") {
		t.Error("InJournal does not answer for the declared folder")
	}

	f.contract = editedContract(t, `journal = "Diary"`, "")
	if m := f.model(t); m.JournalCount() != 0 || m.JournalClosure().Closed() || m.InJournal("Diary/2025-08-06.md") {
		t.Error("a vault that names no journal has one, or says one was withheld")
	}
}

// TestNoteDay walks the ways a file comes by a day: the declared field, then
// the front of its name, and neither where the field was written and cannot be
// read.
func TestNoteDay(t *testing.T) {
	t.Parallel()

	dated := testContract(t).AuthoredDate()
	for _, tt := range []struct{ path, frontmatter, want string }{
		{"weekly.md", "created: 2026-08-31", "2026-08-31"},
		{"2026-01-01 weekly.md", "created: 2026-08-31", "2026-08-31"},
		{"2026-01-01 weekly.md", "", "2026-01-01"},
		{"2026-01-01 weekly.md", "created:", "2026-01-01"},
		{"2026-01-01 weekly.md", "created: soon", ""},
		{"weekly.md", "", ""},
		{"2026-01.md", "", ""},
		{"2026_01_01.md", "", ""},
		{"2026-0a-01.md", "", ""},
		{"v2026-01-01.md", "", ""},
	} {
		note := vault.Parse(tt.path, []byte("---\n"+tt.frontmatter+"\n---\n"))
		if got := noteDay(capturedFile{path: "Diary/" + tt.path, note: note}, dated); got != tt.want {
			t.Errorf("noteDay(%q, %q) = %q, want %q", tt.path, tt.frontmatter, got, tt.want)
		}
	}
	// A contract that dates no note gives created: no meaning.
	note := vault.Parse("2026-01-01.md", []byte("---\ncreated: 2026-08-31\n---\n"))
	if got := noteDay(capturedFile{path: "2026-01-01.md", note: note}, schema.AuthoredDate{}); got != "2026-01-01" {
		t.Errorf("noteDay under no declared date = %q, want the name's day", got)
	}
}

// TestReports holds the shelf: Markdown directly in the folder, newest first,
// called by its own heading, with a word to tell apart two that share a title.
func TestReports(t *testing.T) {
	t.Parallel()

	const dir = "System/reports/"
	m := folder{files: map[string]string{
		dir + "2026-07-01.md":        "# Review\n\n\nFour notes.\n\nMore.\n",
		dir + "2026-07-02 pm.md":     "# Review\n",
		dir + "2026-07-02 am.md":     "Review\n===\n",
		dir + "2026-07-03.md":        "# review\n",
		dir + "2026-07-04.md":        "# Caf\u00e9\n",
		dir + "2026-07-05.md":        "# Cafe\u0301\n",
		dir + "check.md":             "Just prose.\n",
		dir + "titled.md":            "---\ntitle: Written title\n---\n# Heading\n",
		dir + "archive/2020.md":      "# Old\n",
		dir + "latest.html":          "",
		"System/reports-old/x.md":    "",
		"Concepts/System/reports.md": "",
	}}.model(t)

	type row struct{ Name, Title, Qualifier, Date, Opening string }
	var got []row
	for _, r := range m.Reports() {
		if r.RelPath != dir+r.Name || !InReports(r.RelPath) {
			t.Errorf("%s is at %s and is not a report by its path", r.Name, r.RelPath)
		}
		got = append(got, row{r.Name, r.Title, r.Qualifier, r.Date, r.Opening})
	}
	want := []row{
		{"2026-07-05.md", "Cafe\u0301", "2026-07-05", "2026-07-05", ""},
		{"2026-07-04.md", "Caf\u00e9", "2026-07-04", "2026-07-04", ""},
		{"2026-07-03.md", "review", "", "2026-07-03", ""},
		{"2026-07-02 am.md", "Review", "2026-07-02 am.md", "2026-07-02", "Review"},
		{"2026-07-02 pm.md", "Review", "2026-07-02 pm.md", "2026-07-02", ""},
		{"2026-07-01.md", "Review", "2026-07-01", "2026-07-01", "Four notes."},
		{"check.md", "check", "", "", "Just prose."},
		{"titled.md", "Heading", "", "", ""},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Reports (-want +got):\n%s", diff)
	}

	unread := buildReports([]capturedFile{{path: dir + "unreadable.md"}}, schema.AuthoredDate{})
	if len(unread) != 1 || unread[0].Title != "unreadable" {
		t.Errorf("a report that could not be read = %+v, want it called by its file", unread)
	}
}

// TestACallerCannotReachTheModel holds the snapshot every request reads at
// once: what a page was handed is its own to change.
func TestACallerCannotReachTheModel(t *testing.T) {
	t.Parallel()

	f := folder{files: map[string]string{
		"Concepts/deep/A.md": "", "A/Dup.md": "", "B/Dup.md": "",
		"Maps/M.md": "---\ntype: moc\n---\n## Shelf\n### Low\n- [[A]]\n",
		"Maps/C.md": "---\ntype: study-path\n---\n## Shelf {sequence=primary}\n- [[Dup]]\n\t- side {sequence=local}\n\t\t- [[A]]\n## Loose\n- [[A]]\n",
	}}
	m := f.model(t)

	m.Folders()[0].Subfolders[0].Notes[0].Name = "changed"
	_, subfolders, _ := m.Directory("Concepts")
	subfolders[0].Notes[0].Name = "changed"
	_, siblings := m.Siblings("Concepts/deep/A.md")
	siblings[0].Name = "changed"
	m.Placements("Concepts/deep/A.md")[0].Headings[0] = "changed"
	m.Maps()[0].Branches[0].Subbranches[0].Entries[0].Name = "changed"
	m.Map("Maps/M.md").Branches[0].Heading = "changed"
	for _, course := range []*Course{&m.Paths()[0], m.Path("Maps/C.md")} {
		course.Diagnostics[0].Rule = "changed"
		course.Groups[0].Items[0].Entry.Candidates[0] = "changed"
		course.Groups[0].Items[1].Group.Items[0].Entry.Name = "changed"
	}

	fresh := f.model(t)
	for _, pair := range [][2]any{
		{fresh.Folders(), m.Folders()},
		{fresh.dirNotes, m.dirNotes},
		{fresh.placementIndex, m.placementIndex},
		{fresh.Maps(), m.Maps()},
		{fresh.Paths(), m.Paths()},
	} {
		if diff := cmp.Diff(pair[0], pair[1], cmp.AllowUnexported(Course{}, componentInfo{}, branchExit{})); diff != "" {
			t.Errorf("a caller changed the model (-want +got):\n%s", diff)
		}
	}
}

// TestAPanicLosesOneCourseOrMapAndSaysWhich holds a tree that cannot be built
// to itself: it is named with the reason, and its neighbors stay.
func TestAPanicLosesOneCourseOrMapAndSaysWhich(t *testing.T) {
	t.Parallel()

	f := folder{files: map[string]string{"Concepts/T.md": ""}}
	for _, name := range []string{"A", "B", "C"} {
		f.files["Maps/"+name+"-map.md"] = "---\ntype: moc\nlang: ja\n---\n## Shelf\n- [[T]]\n"
		f.files["Maps/"+name+"-path.md"] = "---\ntype: study-path\nlang: ja\n---\n## Shelf {sequence=primary}\n- [[T]]\n"
	}
	f.walkers.path = func(n *vault.Note, idx *graph.Index, facts map[string]noteFacts, policy schema.ArtifactPolicy) Course {
		if n.RelPath == "Maps/B-path.md" {
			panic(nil) //nolint:govet // the value recover cannot tell from no panic at all.
		}
		return buildPath(n, idx, facts, policy)
	}
	f.walkers.mapping = func(n *vault.Note, idx *graph.Index, facts map[string]noteFacts, policy schema.ArtifactPolicy) Map {
		if n.RelPath == "Maps/B-map.md" {
			panic("walk failed")
		}
		return parseMap(n, idx, facts, policy)
	}
	m := f.model(t)

	faults := m.CoreFaults()
	if got := relPaths(faults, func(c CoreFault) string { return c.Note.RelPath }); !slices.Equal(got, []string{"Maps/B-map.md", "Maps/B-path.md"}) {
		t.Fatalf("faults = %v, want the map and the course that failed", faults)
	}
	want := CoreFault{Note: NoteRef{Name: "B-map", RelPath: "Maps/B-map.md", Language: "ja"}, Reason: "navigation build failed: walk failed"}
	if diff := cmp.Diff(want, faults[0]); diff != "" {
		t.Errorf("fault (-want +got):\n%s", diff)
	}
	placed := relPaths(m.Placements("Concepts/T.md"), func(p Placement) string { return p.MapRelPath })
	if diff := cmp.Diff([]string{"Maps/A-path.md", "Maps/C-path.md", "Maps/A-map.md", "Maps/C-map.md"}, placed); diff != "" {
		t.Errorf("what still places the note, courses first (-want +got):\n%s", diff)
	}
}
