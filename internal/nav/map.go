package nav

import (
	"slices"
	"strings"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/sequence"
	"github.com/koopa0/yomihon/internal/vault"
)

// Map is one parsed map-typed note and its heading tree in document order.
// Domain is the Maps group's primary ordering key.
type Map struct {
	Title    string
	RelPath  string
	Domain   string
	Branches []*Branch
	// Empty are the headings the tree leaves out because no note stands under
	// them, at any depth, in document order: they are waiting for a note, which
	// the whole-folder page says rather than the map's own tree.
	Empty []string
}

// Branch is one heading in a map, holding the notes the wikilinks directly
// beneath it reach (in a list item, in the heading, or in prose) and its nested
// subbranches. A Branch is present only where it or a descendant holds a note,
// so a heading of pure prose never appears.
type Branch struct {
	// Heading is the display label: the English column of a pipe-format
	// "slug | English | Chinese" heading, otherwise the whole heading text.
	Heading string
	// Notes are the governed notes named here, by path, in document order. A
	// link that reaches none is no row of a map; a course's PathEntry keeps its
	// warning rows, because their order is a curriculum.
	Notes       []string
	Subbranches []*Branch

	level int
}

// parseMap parses one map-typed note into a Map. It reads the
// already-frontmatter-stripped body, so a frontmatter list value cannot look
// like an entry bullet. Study paths read the declared-sequence grammar instead.
func parseMap(n *vault.Note, idx *graph.Index, policy schema.ArtifactPolicy) Map {
	m := Map{Title: graph.TitleOf(n), RelPath: n.RelPath, Domain: n.Domain}
	m.Branches = m.prune(buildBranchTree(n.Body, idx, policy))
	return m
}

// buildBranchTree reads every heading of a map and the notes under each, naming
// no file and no heading. A heading at level >= 2 opens a branch nested under
// the nearest shallower open heading; an H1 is the document title and is
// ignored, mirroring the reading page's leading-H1 removal. Every live wikilink
// under the open heading that reaches one governed note names it: the same scan
// a study path uses, so a link in a list item, a heading, prose, or a table
// counts, and one inside a fence, a code span, an authored HTML block, or an
// Obsidian comment does not. Headings read those same skip zones.
func buildBranchTree(body string, idx *graph.Index, policy schema.ArtifactPolicy) []*Branch {
	var roots, open []*Branch
	links, zones := sequence.LiveScan(body)
	attach := func(until int) {
		for len(links) > 0 && links[0].Span.Start < until {
			res := idx.Resolve(links[0].Target)
			links = links[1:]
			if len(open) > 0 && entryKindOf(res, policy) == EntryResolved {
				top := open[len(open)-1]
				top.Notes = append(top.Notes, res.RelPath)
			}
		}
	}
	for _, h := range graph.Headings(body, zones) {
		if h.Level < 2 {
			continue
		}
		attach(h.Start)
		branch := &Branch{Heading: headingLabel(strings.TrimSpace(h.Text)), level: h.Level}
		for len(open) > 0 && open[len(open)-1].level >= h.Level {
			open = open[:len(open)-1]
		}
		if len(open) == 0 {
			roots = append(roots, branch)
		} else {
			top := open[len(open)-1]
			top.Subbranches = append(top.Subbranches, branch)
		}
		open = append(open, branch)
	}
	attach(len(body))
	return roots
}

// prune drops every branch with no note at any depth and names it in Empty.
func (m *Map) prune(branches []*Branch) []*Branch {
	var kept []*Branch
	for _, b := range branches {
		at := len(m.Empty)
		b.Subbranches = m.prune(b.Subbranches)
		if len(b.Notes)+len(b.Subbranches) > 0 {
			kept = append(kept, b)
		} else {
			m.Empty = slices.Insert(m.Empty, at, b.Heading)
		}
	}
	return kept
}

// headingLabel is a heading's display label: the English column of a
// pipe-format "slug | English | Chinese" heading, or the whole trimmed text.
func headingLabel(text string) string {
	if strings.Contains(text, "|") {
		if parts := strings.Split(text, "|"); len(parts) >= 2 {
			if en := strings.TrimSpace(parts[1]); en != "" {
				return en
			}
		}
	}
	return text
}
