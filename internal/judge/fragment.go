package judge

import (
	"slices"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/vault"
)

// The fragment rules judge the half of a link after its "#": a name that
// resolves to a real note can still address a section or a block the note does
// not have. The question is put to the reading page's own renderer, so the page
// and the check cannot answer it differently. A transclusion's fragment is
// judged under its own two rules, because the page reads it more strictly than a
// link's: the excerpt is cut from the embedded note's own body, so no heading
// arrives through a further transclusion.

// fragmentPaths is what the fragment rules read a destination with. notes holds
// only notes that were read and that the rules file lets out, so no answer can
// come from a withheld one.
type fragmentPaths struct {
	idx    *graph.Index
	notes  fragmentNotes
	reader *render.Pipeline
}

func newFragmentPaths(notes []note, idx *graph.Index, authority scanAuthority) *fragmentPaths {
	byPath := make(fragmentNotes, len(notes))
	for i := range notes {
		if authority.gate.Allows(notes[i].path) {
			byPath[notes[i].path] = &notes[i]
		}
	}
	return &fragmentPaths{idx: idx, notes: byPath, reader: render.New(idx, byPath, byPath, byPath)}
}

// fragmentFindings judges the fragment half of every link and transclusion
// whose name resolved to exactly one markdown note. A name that resolved to
// nothing or to several files already carries its own finding, and a non-note
// has no sections or blocks to address. A bare same-file fragment never
// reaches here.
func (p *fragmentPaths) fragmentFindings(notes []note) []Finding {
	var out []Finding
	for i := range notes {
		n := &notes[i]
		if p.notes[n.path] == nil {
			continue
		}
		for l := range n.wikilinks {
			if f, reported := p.fragmentFinding(n, &n.wikilinks[l]); reported {
				out = append(out, f)
			}
		}
	}
	return out
}

// fragmentFinding judges one occurrence, reporting false when its fragment
// places or when the occurrence is out of these rules' scope. A block address
// is judged ahead of a section name when the author wrote both, which is the
// order the destination page resolves that conflict in.
func (p *fragmentPaths) fragmentFinding(n *note, link *wikiLink) (Finding, bool) {
	if link.heading == "" && link.block == "" {
		return Finding{}, false
	}
	res := p.idx.Resolve(link.target)
	target := p.notes[res.RelPath]
	if res.Kind != graph.KindUnique || target == nil {
		return Finding{}, false
	}
	if link.embed {
		fragment := link.heading
		if link.block != "" {
			fragment = "^" + link.block
		}
		if _, found := render.Excerpt(target.body, fragment); found {
			return Finding{}, false
		}
	} else if p.gap(res.RelPath, graph.Wikilink{Heading: link.heading, Block: link.block}) == nil {
		return Finding{}, false
	}
	if link.block != "" {
		return blockMissing(n, link, res.RelPath), true
	}
	return sectionMissing(n, link, res.RelPath), true
}

// gap is what an address fails to find in the note at rel, or nil when it lands
// or cannot be judged. The page draws an embedded note into the note that embeds
// it, one level deep, so a section the note's own body lacks may be in one this
// run may not write about or could not read: nothing is said of it, whatever
// that note holds.
func (p *fragmentPaths) gap(rel string, address graph.Wikilink) *render.Diagnostic {
	address.Target = rel
	gap := p.reader.LinkGap(rel, address)
	if gap != nil && gap.Kind == render.DiagLinkSectionMissing && p.embedsUnseen(rel) {
		return nil
	}
	return gap
}

// embedsUnseen reports whether the note at rel embeds one notes does not hold.
func (p *fragmentPaths) embedsUnseen(rel string) bool {
	return slices.ContainsFunc(p.notes[rel].wikilinks, func(link wikiLink) bool {
		res := p.idx.Resolve(link.target)
		return link.embed && res.Kind == graph.KindUnique && vault.IsMarkdown(res.RelPath) && p.notes[res.RelPath] == nil
	})
}

// sectionMissing is a link or a transclusion whose note is real and whose
// section is not. The reading page keeps a link's address as written, so the
// reader lands at the top of the note; for a transclusion it has no excerpt
// to cut and says so where the words would have been. Each is its own rule,
// so a baseline that has accepted one cannot swallow the other, and the
// fingerprint keys on the rule with the address for the same reason.
func sectionMissing(n *note, link *wikiLink, resolved string) Finding {
	rule, written := RuleLinkSectionMissing, "[["
	evidence := "the note exists and none of its headings answers the section name"
	action := "fix the section name after #, or add the heading to the target note"
	if link.embed {
		rule, written = RuleEmbedSectionMissing, "![["
		evidence = "the note exists and none of its headings answers the section name, so there is no excerpt to cut"
		action = "fix the section name after #, or add the heading to the embedded note"
	}
	return Finding{
		RuleID:          rule,
		Severity:        SeverityWarn,
		Path:            n.path,
		Line:            new(link.line),
		Message:         written + link.address + "]] resolves, but no heading matches \"" + link.heading + "\"",
		Evidence:        evidence,
		SuggestedAction: action,
		SourceRule:      sourceYomihon,
		Target:          new(link.address),
		ResolvedTo:      new(resolved),
		Fingerprint:     fingerprint(rule, n.path, link.address),
	}
}

// blockMissing is a link or a transclusion whose note is real and whose block
// address names no line. The reading page withdraws a link's address, so the
// link leads to the whole note; for a transclusion it has no excerpt to cut
// and says so where the words would have been. The two rules are kept apart
// the way the section rules are.
func blockMissing(n *note, link *wikiLink, resolved string) Finding {
	rule, written := RuleLinkBlockMissing, "[["
	evidence := "the note exists and no line in it ends with the block address"
	action := "fix the block name after ^, or write the address at the end of the intended line"
	if link.embed {
		rule, written = RuleEmbedBlockMissing, "![["
		evidence = "the note exists and no line in it ends with the block address, so there is no excerpt to cut"
		action = "fix the block name after ^, or write the address at the end of the line the excerpt should show"
	}
	return Finding{
		RuleID:          rule,
		Severity:        SeverityWarn,
		Path:            n.path,
		Line:            new(link.line),
		Message:         written + link.address + "]] resolves, but no line carries the address ^" + link.block,
		Evidence:        evidence,
		SuggestedAction: action,
		SourceRule:      sourceYomihon,
		Target:          new(link.address),
		ResolvedTo:      new(resolved),
		Fingerprint:     fingerprint(rule, n.path, link.address),
	}
}

// markdownFragmentFindings judges the fragment of every Markdown link whose
// path names a note this run holds, and of every link written as only a
// fragment, which names a place in its own note.
func (p *fragmentPaths) markdownFragmentFindings(notes []note, scan vault.Scan, authority scanAuthority) []Finding {
	var out []Finding
	for i := range notes {
		n := &notes[i]
		if p.notes[n.path] == nil {
			continue
		}
		for _, ref := range n.pathRefs {
			rel, ok := markdownFragmentTarget(n.path, &ref, scan, authority)
			if !ok || p.notes[rel] == nil {
				continue
			}
			address, named := render.MarkdownAddress(ref.fragment)
			if !named {
				continue
			}
			if gap := p.gap(rel, address); gap != nil {
				out = append(out, markdownFragmentMissing(n, &ref, rel, gap))
			}
		}
	}
	return out
}

// markdownFragmentTarget is the note a Markdown link's fragment is read in: the
// one its path resolves to, or the source itself for a link written as only a
// fragment. ok is false for a reference with no fragment, one written in code,
// and a path that reaches no single readable note.
func markdownFragmentTarget(source string, ref *pathRef, scan vault.Scan, authority scanAuthority) (rel string, ok bool) {
	if ref.code || ref.fragment == "" {
		return "", false
	}
	if ref.target == "" {
		return source, true
	}
	result := graph.ResolveMarkdown(source, ref.target, authority.readable, scan.Contains)
	if !result.Checkable || result.Withheld || result.Outside || result.Kind != graph.KindUnique {
		return "", false
	}
	return result.RelPath, true
}

// markdownFragmentMissing is a Markdown link whose note is real and whose
// section or block is not, under the same rules a wikilink's fragment is
// judged by. The target is the link as written, fragment included, which is
// what tells two links to different places in one note apart.
func markdownFragmentMissing(n *note, ref *pathRef, resolved string, gap *render.Diagnostic) Finding {
	address := ref.target + "#" + ref.fragment
	rule := RuleLinkSectionMissing
	message := "link to " + address + " resolves, but no heading matches \"" + gap.Section + "\""
	evidence := "the note exists and none of its headings answers the fragment"
	action := "fix the fragment after #, or add the heading to the target note"
	if gap.Kind == render.DiagLinkFragmentMissing {
		rule = RuleLinkBlockMissing
		message = "link to " + address + " resolves, but no line carries the address ^" + gap.Block
		evidence = "the note exists and no line in it ends with the block address"
		action = "fix the block name after #^, or write the address at the end of the intended line"
	}
	return Finding{
		RuleID:          rule,
		Severity:        SeverityWarn,
		Path:            n.path,
		Line:            new(ref.line),
		Message:         message,
		Evidence:        evidence,
		SuggestedAction: action,
		SourceRule:      sourceYomihon,
		Target:          new(address),
		ResolvedTo:      new(resolved),
		Fingerprint:     fingerprint(rule, n.path, address),
	}
}

// fragmentNotes supplies only captured bodies to the outline render. Asset
// diagnostics and title-only repairs do not participate in heading identity;
// the render's diagnostics are not imported into the judge's finding stream.
type fragmentNotes map[string]*note

func (n fragmentNotes) Transclusion(path string) (string, bool) {
	if body := n[path]; body != nil {
		return body.body, true
	}
	return "", false
}

func (fragmentNotes) TitledBy(string) []string { return nil }

func (fragmentNotes) MissingFile(string) bool { return false }

func (fragmentNotes) OutsideScan(string) bool { return false }

func (fragmentNotes) IsDirectory(string) bool { return false }
