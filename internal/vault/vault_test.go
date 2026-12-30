package vault

import (
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"go.yaml.in/yaml/v3"
)

const mark = "\xef\xbb\xbf"

// What is taken for frontmatter is taken out of the body, and the line the body
// starts on is a line of the file, which is what every finding points at.
func TestParseSplitsANote(t *testing.T) {
	t.Parallel()
	a := map[string]any{"a": 1}
	for content, want := range map[string]Note{
		"":                               {BodyLine: 1},
		"# hi\n":                         {Body: "# hi\n", BodyLine: 1},
		"---\na: 1\n---\nhi\n":           {HasFrontmatter: true, Frontmatter: a, Body: "hi\n", BodyLine: 4},
		"---\r\na: 1\r\n---\r\nhi\r\n":   {HasFrontmatter: true, Frontmatter: a, Body: "hi\r\n", BodyLine: 4},
		"---\na: 1\n...\nhi\n":           {HasFrontmatter: true, Frontmatter: a, Body: "hi\n", BodyLine: 4},
		"---\na: 1\n---":                 {HasFrontmatter: true, Frontmatter: a, BodyLine: 4},
		"---\n---\nhi\n":                 {HasFrontmatter: true, Body: "hi\n", BodyLine: 3},
		"---\na: 1\nhi\n":                {Body: "---\na: 1\nhi\n", BodyLine: 1},
		"---\ra: 1\r---\rhi":             {Body: "---\ra: 1\r---\rhi", BodyLine: 1},
		mark + "# hi\n":                  {Body: "# hi\n", BodyLine: 1},
		mark + mark + "# hi\n":           {Body: mark + "# hi\n", BodyLine: 1},
		"x" + mark + "\n":                {Body: "x" + mark + "\n", BodyLine: 1},
		mark + "---\na: 1\n---\nhi\n":    {HasFrontmatter: true, Frontmatter: a, Body: "hi\n", BodyLine: 4},
		mark + "---\na: 1\nhi\n":         {Body: "---\na: 1\nhi\n", BodyLine: 1},
		"---\n---\n" + mark + "hi\n":     {HasFrontmatter: true, Body: mark + "hi\n", BodyLine: 3},
		"+++\na = 1\n+++\n\nhi\n":        {TOMLFrontmatter: true, Body: "\nhi\n", BodyLine: 4},
		"+++\r\na = 1\r\n+++\r\nhi\r\n":  {TOMLFrontmatter: true, Body: "hi\r\n", BodyLine: 4},
		mark + "+++\na = 1\n+++":         {TOMLFrontmatter: true, BodyLine: 4},
		"+++\n# of\n\n[b]\na\n+++\nhi\n": {TOMLFrontmatter: true, Body: "hi\n", BodyLine: 7},
		"+++\n+++\nhi\n":                 {TOMLFrontmatter: true, Body: "hi\n", BodyLine: 3},
		"+++\na = 1\nhi\n":               {Body: "+++\na = 1\nhi\n", BodyLine: 1},
		"+++\nset apart\n+++\nhi\n":      {Body: "+++\nset apart\n+++\nhi\n", BodyLine: 1},
		"hi\n+++\na = 1\n+++\n":          {Body: "hi\n+++\na = 1\n+++\n", BodyLine: 1},
	} {
		want.RelPath = "note.md"
		if diff := cmp.Diff(&want, Parse("note.md", []byte(content))); diff != "" {
			t.Errorf("Parse(%q) (-want +got):\n%s", content, diff)
		}
	}
}

// The parser of YAML panics on some of the merge keys that are wrong. A note
// whose frontmatter cannot be read is still a note, with its words and with what
// is wrong, by the lines of the file.
func TestFrontmatterThatIsNotAMapSaysWhy(t *testing.T) {
	t.Parallel()
	const listKey = "invalid map key: []interface {}{1}"
	for block, want := range map[string]string{
		"a: [1":                     "did not find expected",
		"a: b\n c: d":               "line 3: mapping values are not allowed in this context",
		"a: 1\nb: 1\nb: 2":          `line 4: mapping key "b" already defined at line 3`,
		"- a\n- b":                  "cannot unmarshal !!seq",
		"hello":                     "cannot unmarshal !!str",
		"<<: 1\nb: 2":               "map merge requires map or sequence of maps",
		"<<: [1]\nb: 2":             "map merge requires map or sequence of maps",
		"<<: {a: 1}\n? [1]\n: 3":    "unhashable type",
		"? [1]\n: 3\n<<: {a: 1}":    "unhashable type",
		"? {x: 1}\n: 3\n<<: {a: 1}": "unhashable type",
		"b: &b {a: 1}\nm:\n  <<: *b\n  ? [1]\n  : 2":                  listKey,
		"m:\n  c: d\n  <<:\n    c: &c {self: *c}\n    t: {? [1] : 2}": listKey,
		"b: &b {x: 1}\nc: 1\nc: 2\nm:\n  <<: *b\n  ? [1]\n  : 2":      `line 4: mapping key "c" already defined at line 3`,
	} {
		n := Parse("note.md", []byte(mark+"---\r\n"+strings.ReplaceAll(block, "\n", "\r\n")+"\r\n---\r\nhi\n"))
		if !n.HasFrontmatter || n.Frontmatter != nil || n.Body != "hi\n" || !strings.Contains(n.FrontmatterDiagnostic, want) {
			t.Errorf("Parse of the frontmatter %q = %+v, want no fields, the body, and %q", block, n, want)
		}
	}
}

func TestMergedFrontmatter(t *testing.T) {
	t.Parallel()
	for block, want := range map[string]map[string]any{
		"b: &b {a: 1}\n<<: *b\nc: 2": {"b": map[string]any{"a": 1}, "a": 1, "c": 2},
		"<<: [{a: 1}, {b: 3}]\nc: 2": {"a": 1, "b": 3, "c": 2},
	} {
		if n := Parse("note.md", []byte("---\n"+block+"\n---\n")); n.FrontmatterDiagnostic != "" || !cmp.Equal(want, n.Frontmatter) {
			t.Errorf("Parse of the frontmatter %q = %v, %q, want %v", block, n.Frontmatter, n.FrontmatterDiagnostic, want)
		}
	}
}

// The tree keeps what the author typed, where the map has 7.
func TestParseWithTreeKeepsWhatTheAuthorTyped(t *testing.T) {
	t.Parallel()
	n, doc := ParseWithTree("note.md", []byte("---\ncode: 007\n---\n"))
	if doc == nil || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode || doc.Content[0].Content[1].Value != "007" || n.Frontmatter["code"] != 7 {
		t.Errorf("ParseWithTree = %v and the tree %+v, want 7 and 007", n.Frontmatter, doc)
	}
	for content, wantTree := range map[string]bool{"hi\n": false, "---\na: [1\n---\n": false, "---\n- a\n---\n": true, "---\n---\n": true} {
		if _, doc := ParseWithTree("note.md", []byte(content)); (doc != nil) != wantTree {
			t.Errorf("ParseWithTree(%q) has the tree %v, want one = %t", content, doc, wantTree)
		}
	}
}

// Only the kind that was asked for is an answer: a number is no text.
func TestANoteAnswersForItsFields(t *testing.T) {
	t.Parallel()
	for value, want := range map[string]struct {
		text       string
		isText     bool
		list, both []string
	}{
		"A note":         {text: "A note", isText: true, both: []string{"A note"}},
		`""`:             {isText: true, both: []string{""}},
		"7":              {},
		"2026-09-02":     {},
		"[a, 7, [c], b]": {list: []string{"a", "b"}, both: []string{"a", "b"}},
		"[]":             {list: []string{}, both: []string{}},
	} {
		n := Parse("note.md", []byte("---\nkey: "+value+"\n---\n"))
		text, isText := n.Text("key")
		if text != want.text || isText != want.isText {
			t.Errorf("Text of %s = %q, %t, want %q, %t", value, text, isText, want.text, want.isText)
		}
		if diff := cmp.Diff([][]string{want.list, want.both}, [][]string{n.Strings("key"), n.ListOrText("key")}); diff != "" {
			t.Errorf("Strings and ListOrText of %s (-want +got):\n%s", value, diff)
		}
	}
}

// A name is a name whatever YAML makes of it: 1984 is not the number.
func TestAliasesAreTheNamesAsWritten(t *testing.T) {
	t.Parallel()
	for value, want := range map[string][]string{
		"Solo Name":                      {"Solo Name"},
		"1_000":                          {"1_000"},
		"2026-09-02":                     {"2026-09-02"},
		"[First, 2026-09-03, true, 0b1]": {"First", "2026-09-03", "true", "0b1"},
		"[First, null]":                  {"First"},
		"{key: value}":                   nil,
	} {
		if diff := cmp.Diff(want, Parse("note.md", []byte("---\naliases: "+value+"\n---\n")).Aliases()); diff != "" {
			t.Errorf("Aliases of %s (-want +got):\n%s", value, diff)
		}
	}
}

// Anything that is no date is the zero time, and neither day stands in for the
// other.
func TestDatesTheAuthorDeclared(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, time.July, 12, 0, 0, 0, 0, time.UTC)
	for value, want := range map[string]time.Time{
		"2026-07-12":             day,
		`"2026-07-12"`:           day,
		"2026-07-12T10:30:00Z":   day.Add(10*time.Hour + 30*time.Minute),
		`"2026-07-12T10:30:00Z"`: day.Add(10*time.Hour + 30*time.Minute),
		"last week":              {},
		"20260712":               {},
		"[2026-07-12]":           {},
	} {
		created := Parse("note.md", []byte("---\nupdated: 2001-01-01\ncreated: "+value+"\n---\n"))
		verified := Parse("note.md", []byte("---\nupdated: 2001-01-01\nverified_on: "+value+"\n---\n"))
		if !created.Created().Equal(want) || !verified.VerifiedOn().Equal(want) {
			t.Errorf("Created and VerifiedOn of %s = %v and %v, want %v", value, created.Created(), verified.VerifiedOn(), want)
		}
		if !created.VerifiedOn().IsZero() || !verified.Created().IsZero() {
			t.Errorf("with %s, one day stands in for the other", value)
		}
	}
}

func TestStemDropsOnlyAMarkdownExtension(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]string{
		"a/slices.md": "a/slices", "note.ja.md": "note.ja", "Note.MD": "Note", "note.Markdown": "note", "note.md.markdown": "note.md",
		"notemd": "notemd", "note.mdx": "note.mdx", "note.md.bak": "note.md.bak", "": "",
	} {
		if got := Stem(path); got != want || IsMarkdown(path) != (want != path) {
			t.Errorf("Stem(%q) = %q and IsMarkdown = %t, want %q", path, got, IsMarkdown(path), want)
		}
	}
}

// A rule above a sentence is Markdown; above a field it is a block that somebody
// forgot to close, or closed with a dash too few.
func TestAnOpeningFenceNothingClosesIsRecognised(t *testing.T) {
	t.Parallel()
	for content, want := range map[string]bool{
		"---\ntitle: x\n--\n\n# hi\n":      true,
		"---\ntitle: x":                    true,
		"---\ntitle:\n":                    true,
		"---\nsource-kind_2:\tx\n":         true,
		"---\n標題: x\n":                     true,
		mark + "---\r\ntitle: x\r\n--\r\n": true,
		"---\ntitle: x\n---\nhi\n":         false,
		"---\ntitle: x\n...\nhi\n":         false,
		"---\n---\nhi\n":                   false,
		"---\n\nhi\n":                      false,
		"---\n# hi\ntitle: x\n":            false,
		"---\nA sentence: and more.\n":     false,
		"---\nhttps://example.com/path\n":  false,
		"---\n- title: x\n":                false,
		"---\n  title: x\n":                false,
		"---\n: x\n":                       false,
		"---\n2026: x\n":                   false,
		"--- \ntitle: x\n":                 false,
		"----\ntitle: x\n":                 false,
		"---\rtitle: x\r":                  false,
		"\n---\ntitle: x\n":                false,
		"---":                              false,
		"":                                 false,
	} {
		if got := OpensUnclosedFrontmatter([]byte(content)); got != want {
			t.Errorf("OpensUnclosedFrontmatter(%q) = %t, want %t", content, got, want)
		}
	}
}
