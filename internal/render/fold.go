package render

import (
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark/ast"
)

// authoredFold is a tag of the one block-level HTML a note may write: a passage
// that folds, bare or starting open. A details left open holds the rest of the
// page inside it, so a tag becomes markup only when pairFolds finds its partner.
var authoredFold = regexp.MustCompile(`^(?:<(details)([ \t]+open)?[ \t]*>|<(summary)[ \t]*>|</(details|summary)[ \t]*>)$`)

// closedFold begins every details element of a page that starts closed, a
// callout's and an authored one alike, up to the end of its class.
const closedFold = `<details class="`

// foldTag is one authored tag of a fold and the markup the page writes for it.
// The page never writes the author's own bytes.
type foldTag struct {
	element string
	closes  bool
	markup  string
}

func readFoldTag(raw []byte) (tag foldTag, ok bool) {
	m := authoredFold.FindSubmatch(raw)
	switch {
	case m == nil:
		return foldTag{}, false
	case len(m[4]) > 0:
		element := string(m[4])
		return foldTag{element: element, closes: true, markup: "</" + element + ">"}, true
	case len(m[3]) > 0:
		return foldTag{element: "summary", markup: `<summary class="y-fold__name">`}, true
	case len(m[2]) > 0:
		return foldTag{element: "details", markup: closedFold + `y-fold" open>`}, true
	}
	return foldTag{element: "details", markup: closedFold + `y-fold">`}, true
}

// foldsAttribute holds, on an HTML block, whether each of its fold tags has a
// partner, in the order they are written. A block without it admits none.
const foldsAttribute = "yomihonFolds"

// openFold is a fold tag still waiting for its closer. A callout's shell is one
// with no element: it opens and closes between a note's own blocks without the
// parse knowing, and nothing may pair across it.
type openFold struct {
	element string
	kept    *bool
	// names holds the decisions of the summaries written directly inside a
	// details, which name nothing where that details is not one.
	names *[]*bool
}

// pairFolds finds the partner of every fold tag in doc. The two sides of a fold
// stand in different HTML blocks with the Markdown they fold between them, so
// they are paired over the blocks of one container, each closer with the
// nearest opener of its name. A summary is one only inside a details.
func pairFolds(doc ast.Node, source []byte, marks *markers) {
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) { //nolint:errcheck // the visitor never returns an error
		if n.Type() == ast.TypeInline {
			return ast.WalkSkipChildren, nil
		}
		if entering {
			pairFoldsIn(n, source, marks)
		}
		return ast.WalkContinue, nil
	})
}

func pairFoldsIn(container ast.Node, source []byte, marks *markers) {
	var open []openFold
	for child := container.FirstChild(); child != nil; child = child.NextSibling() {
		block, ok := child.(*ast.HTMLBlock)
		if !ok {
			continue
		}
		chunks := htmlBlockChunks(block, source)
		if opens, isShell := marks.shell(chunks); isShell {
			if opens {
				open = append(open, openFold{})
			} else {
				open = closeFold(open, "", nil)
			}
			continue
		}
		tags := foldTagsIn(chunks)
		if len(tags) == 0 {
			continue
		}
		kept := make([]bool, len(tags))
		for i, tag := range tags {
			var top openFold
			if len(open) > 0 {
				top = open[len(open)-1]
			}
			switch {
			case tag.closes:
				open = closeFold(open, tag.element, &kept[i])
			case tag.element == "details":
				open = append(open, openFold{element: tag.element, kept: &kept[i], names: new([]*bool)})
			case top.element == "details":
				open = append(open, openFold{element: tag.element, kept: &kept[i], names: top.names})
			}
		}
		block.SetAttributeString(foldsAttribute, kept)
	}
}

// closeFold pairs a closer, whose decision is kept, with the nearest opener of
// element, dropping the openers left inside it, and returns what is still open.
// It returns open unchanged where there is none, or where a callout's shell
// stands between.
func closeFold(open []openFold, element string, kept *bool) []openFold {
	for i, fold := range slices.Backward(open) {
		if fold.element != element {
			if fold.element == "" {
				break
			}
			continue
		}
		switch element {
		case "summary":
			*fold.names = append(*fold.names, fold.kept, kept)
		case "details":
			*fold.kept, *kept = true, true
			for _, name := range *fold.names {
				*name = true
			}
		}
		return open[:i]
	}
	return open
}

// foldTagsIn reads the fold tags of one HTML block with the walk that will
// write it, so the decisions line up with the tags that walk meets.
func foldTagsIn(chunks [][]byte) []foldTag {
	var tags []foldTag
	gate := &formattingGate{foldSeen: func(tag foldTag) { tags = append(tags, tag) }}
	nothing := func([]byte) error { return nil }
	for _, chunk := range chunks {
		_ = visitSafeMarkup(chunk, gate, nothing, nothing, nothing, func([]byte) {}) //nolint:errcheck // none of the callbacks returns an error
	}
	return tags
}

// admitsFold is the markup a fold tag becomes, or false where it has no partner
// or is not one.
func (g *formattingGate) admitsFold(raw []byte) (markup string, ok bool) {
	if g.foldSeen == nil && len(g.folds) == 0 {
		return "", false
	}
	tag, ok := readFoldTag(raw)
	if !ok {
		return "", false
	}
	if g.foldSeen != nil {
		g.foldSeen(tag)
		return "", false
	}
	kept := g.folds[0]
	g.folds = g.folds[1:]
	return tag.markup, kept
}

// shell reports whether an HTML block is the marker of a callout's opening or
// closing markup.
func (m *markers) shell(block [][]byte) (opens, ok bool) {
	if len(block) == 0 {
		return false, false
	}
	rest, isMarker := strings.CutPrefix(string(block[0]), blockMarkOpen)
	if !isMarker {
		return false, false
	}
	idx, _, matched := markerIndex(rest, blockMarkClose)
	if !matched {
		return false, false
	}
	opens, ok = m.shells[idx]
	return opens, ok
}
