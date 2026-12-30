package judge

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/koopa0/yomihon/internal/egress"
	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/schema"
)

// The human and markdown reports pack the same findings into a scannable
// triage view: a per-domain debt scoreboard, a most-leveraged callout, the
// actionable findings grouped by domain and folded by identity, and the
// retained informational occurrences. Both renderers share one packing, so
// their counts agree, and both say of each finding its rule and its place.

// domainRoots are the folders under which a note's own folder names its
// knowledge domain. The contract declares them, under the same key the
// frontmatter rule reads, so the report groups a vault the way that vault says
// it is arranged rather than the way this repository's own vault happens to be.
// A vault that files its units flat has no domain in those paths, and they
// land under the no-domain heading — which is the truth about the path, not a
// gap in the report.
// Grouping applies to the findings supplied to the report; the frontmatter
// checker separately selects which notes require validation.
type domainRoots []string

// noDomain is what the reports call a path with no domain folder under a
// declared root.
const noDomain = "(none)"

// of infers a finding's knowledge domain from its vault path, and reports
// noDomain when the path carries no domain folder under a declared root.
func (r domainRoots) of(path string) string {
	if folder, ok := schema.DomainFolder(r, path); ok {
		return folder
	}
	return noDomain
}

// packedItem is one folded group of identical findings — same rule and target
// within a domain — carrying the running blast radius (fan-in) of the group.
type packedItem struct {
	// first is the group's first finding, whose message and place stand for it.
	first *Finding
	blast int
	// more is how many other findings the group folds.
	more int
}

// leverageEntry is one high-leverage target: creating it would resolve count
// references, across the listed domains. planned is true only when every
// reference to it is itself a tracked forward-reference.
type leverageEntry struct {
	target  string
	count   int
	planned bool
	domains []string
}

// scoreRow is one domain's error and warn tally on the debt scoreboard.
type scoreRow struct {
	domain string
	errors int
	warns  int
}

// domainSection is one domain's blast-sorted folded items.
type domainSection struct {
	domain string
	items  []packedItem
}

// packed is the report ready to render: the counts, the scoreboard, the
// leverage callout, the per-domain sections, and the hidden findings split by
// kind: tracked forward-references (planned), external paths, and every other
// informational finding.
type packed struct {
	errors     int
	warns      int
	scoreboard []scoreRow
	leverage   []leverageEntry
	sections   []domainSection
	planned    int
	external   int
	otherInfo  int
}

// hidden is the number of informational findings, which the report folds out
// of its sections.
func (p *packed) hidden() int {
	return p.planned + p.external + p.otherInfo
}

// pack computes the shared view once. Every informational finding lands in
// exactly one of the three hidden counts, so the count line can never
// under-report one.
func pack(findings []Finding, roots domainRoots) packed {
	p := packed{
		scoreboard: scoreboard(findings, roots),
		leverage:   leverage(findings, roots),
		sections:   domainSections(findings, roots),
	}
	for i := range findings {
		f := &findings[i]
		switch f.Severity {
		case SeverityError:
			p.errors++
		case SeverityWarn:
			p.warns++
		case SeverityInfo:
			switch f.RuleID {
			case RuleLinkBroken, RuleCourseDiskMismatch:
				p.planned++
			case RuleLinkBrokenPath:
				p.external++
			default:
				p.otherInfo++
			}
		}
	}
	return p
}

// scoreboard tallies error and warn counts per domain, dropping domains with
// neither, and orders them by total debt: most findings first, then most
// errors, then domain name.
func scoreboard(findings []Finding, roots domainRoots) []scoreRow {
	board := make(map[string][2]int)
	for i := range findings {
		d := roots.of(findings[i].Path)
		slot := board[d]
		switch findings[i].Severity {
		case SeverityError:
			slot[0]++
		case SeverityWarn:
			slot[1]++
		case SeverityInfo:
		}
		board[d] = slot
	}
	var rows []scoreRow
	for _, d := range slices.Sorted(maps.Keys(board)) {
		if board[d][0]+board[d][1] > 0 {
			rows = append(rows, scoreRow{domain: d, errors: board[d][0], warns: board[d][1]})
		}
	}
	slices.SortStableFunc(rows, func(a, b scoreRow) int {
		if c := cmp.Compare(b.errors+b.warns, a.errors+a.warns); c != 0 {
			return c
		}
		if c := cmp.Compare(b.errors, a.errors); c != 0 {
			return c
		}
		return strings.Compare(a.domain, b.domain)
	})
	return rows
}

// leverage aggregates every link finding by its normalized target, keeping only
// targets more than one reference names. A target is planned only when every
// reference to it is planned. The result is ordered by fan-in, then by target.
func leverage(findings []Finding, roots domainRoots) []leverageEntry {
	byTarget := make(map[string]*leverageEntry)
	for i := range findings {
		f := &findings[i]
		if f.RuleID != RuleLinkBroken && f.RuleID != RuleLinkTitleNotAlias {
			continue
		}
		if f.Target == nil {
			continue
		}
		key := graph.NormalizeKey(*f.Target)
		e := byTarget[key]
		if e == nil {
			e = &leverageEntry{target: *f.Target, planned: true}
			byTarget[key] = e
		}
		e.count++
		e.planned = e.planned && f.Severity == SeverityInfo
		if d := roots.of(f.Path); !slices.Contains(e.domains, d) {
			e.domains = append(e.domains, d)
		}
	}
	var out []leverageEntry
	for _, key := range slices.Sorted(maps.Keys(byTarget)) {
		e := byTarget[key]
		if e.count <= 1 {
			continue
		}
		slices.Sort(e.domains)
		out = append(out, *e)
	}
	slices.SortStableFunc(out, func(a, b leverageEntry) int {
		if c := cmp.Compare(b.count, a.count); c != 0 {
			return c
		}
		return strings.Compare(a.target, b.target)
	})
	return out
}

// domainSections groups the actionable findings — every severity but info — by
// domain, folding identical findings (same rule and target) and summing their
// blast radius. Domains are ordered by total blast; within a domain, items are
// ordered error-first, then by blast, then by message.
func domainSections(findings []Finding, roots domainRoots) []domainSection {
	type folded struct {
		domain string
		item   packedItem
	}
	groups := make(map[string]*folded)
	for i := range findings {
		f := &findings[i]
		if f.Severity == SeverityInfo {
			continue
		}
		d := roots.of(f.Path)
		// With no target, only the same words about the same file are the same
		// finding: one note can lack two fields.
		target := f.Path + "\x1f" + f.Message
		if f.Target != nil {
			target = *f.Target
		}
		key := d + "\x1f" + string(f.RuleID) + "\x1f" + target
		blast := max(len(f.CollisionMembers), 1)
		g := groups[key]
		if g == nil {
			g = &folded{domain: d, item: packedItem{first: f}}
			groups[key] = g
		} else {
			g.item.more++
		}
		g.item.blast += blast
	}
	byDomain := make(map[string][]packedItem)
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		g := groups[key]
		byDomain[g.domain] = append(byDomain[g.domain], g.item)
	}
	out := make([]domainSection, 0, len(byDomain))
	for _, d := range slices.Sorted(maps.Keys(byDomain)) {
		items := byDomain[d]
		slices.SortStableFunc(items, func(a, b packedItem) int {
			if c := cmp.Compare(int(b.first.Severity), int(a.first.Severity)); c != 0 {
				return c
			}
			if c := cmp.Compare(b.blast, a.blast); c != 0 {
				return c
			}
			return strings.Compare(a.first.Message, b.first.Message)
		})
		out = append(out, domainSection{domain: d, items: items})
	}
	slices.SortStableFunc(out, func(a, b domainSection) int {
		if c := cmp.Compare(sumBlast(b.items), sumBlast(a.items)); c != 0 {
			return c
		}
		return strings.Compare(a.domain, b.domain)
	})
	return out
}

// sumBlast totals the blast radius of a domain's items, the key domains order by.
func sumBlast(items []packedItem) int {
	total := 0
	for _, i := range items {
		total += i.blast
	}
	return total
}

// visible is findings with the vault's words in them as a terminal can show
// them, for the reports a person reads.
func visible(findings []Finding) []Finding {
	shown := slices.Clone(findings)
	for i := range shown {
		f := &shown[i]
		f.Path, f.Message = egress.Line(f.Path), egress.Line(f.Message)
		if f.Target != nil {
			target := egress.Line(*f.Target)
			f.Target = &target
		}
	}
	return shown
}

// humanReport renders the packed findings for a terminal reader.
func humanReport(findings []Finding, roots domainRoots) string {
	p := pack(findings, roots)
	var s strings.Builder
	fmt.Fprintf(&s, "%s: %d error, %d warn, %d hidden (%d planned forward-refs, %s, %d other)\n",
		numbered(len(findings), "finding"), p.errors, p.warns, p.hidden(), p.planned, numbered(p.external, "external path"), p.otherInfo)

	if len(p.scoreboard) > 0 {
		s.WriteString("\ndebt by domain:\n")
		for _, r := range p.scoreboard {
			fmt.Fprintf(&s, "  %-20s %d error · %d warn\n", r.domain, r.errors, r.warns)
		}
	}

	if len(p.leverage) > 0 {
		s.WriteString("\nmost leveraged (create one, resolve many):\n")
		for _, l := range p.leverage[:min(5, len(p.leverage))] {
			fmt.Fprintf(&s, "  ×%d [[%s]] (%s) — %s\n", l.count, l.target, leverageTag(l.planned), strings.Join(l.domains, ", "))
		}
	}

	for _, sec := range p.sections {
		fmt.Fprintf(&s, "\n▌ %s\n", sec.domain)
		for _, i := range sec.items {
			fmt.Fprintf(&s, "  [%s] %s  %s%s", i.first.Severity.String(), i.first.RuleID, blastPrefix(i.blast), i.first.Message)
			if where := i.where(); where != "" {
				s.WriteString("  (" + where + ")")
			}
			s.WriteByte('\n')
		}
	}
	hiddenHeading := false
	for i := range findings {
		f := &findings[i]
		if f.Severity != SeverityInfo {
			continue
		}
		if !hiddenHeading {
			s.WriteString("\nhidden (info):\n")
			hiddenHeading = true
		}
		fmt.Fprintf(&s, "  [%s] %s — %s\n", f.RuleID, f.Message, place(f))
	}
	return s.String()
}

// markdownReport renders the packed findings as a markdown body. There is no
// timestamp; the caller stamps and routes it.
func markdownReport(findings []Finding, roots domainRoots) string {
	p := pack(findings, roots)
	var s strings.Builder
	s.WriteString("# yomihon check\n\n")
	fmt.Fprintf(&s, "%s — **%d error**, **%d warn**, %d hidden.\n\n", numbered(len(findings), "finding"), p.errors, p.warns, p.hidden())

	if len(p.scoreboard) > 0 {
		s.WriteString("## Debt by domain\n\n| domain | error | warn |\n|---|--:|--:|\n")
		for _, r := range p.scoreboard {
			fmt.Fprintf(&s, "| %s | %d | %d |\n", escapeMd(r.domain), r.errors, r.warns)
		}
		s.WriteByte('\n')
	}

	if len(p.leverage) > 0 {
		s.WriteString("## Most leveraged (create one, resolve many)\n\n")
		for _, l := range p.leverage[:min(5, len(p.leverage))] {
			fmt.Fprintf(&s, "- **×%d** %s (%s) — %s\n", l.count, codeSpan("[["+l.target+"]]"), leverageTag(l.planned), escapeMd(strings.Join(l.domains, ", ")))
		}
		s.WriteByte('\n')
	}

	for _, sec := range p.sections {
		fmt.Fprintf(&s, "## %s\n\n", escapeMd(sec.domain))
		for _, i := range sec.items {
			fmt.Fprintf(&s, "- `%s` `%s` %s%s", i.first.Severity.String(), i.first.RuleID, blastPrefix(i.blast), escapeMd(i.first.Message))
			if where := i.where(); where != "" {
				s.WriteString(" — " + escapeMd(where))
			}
			s.WriteByte('\n')
		}
		s.WriteByte('\n')
	}

	if p.hidden() > 0 {
		fmt.Fprintf(&s, "<details><summary>%d tracked forward-references · %s · %d other (info)</summary>\n\n", p.planned, numbered(p.external, "external path"), p.otherInfo)
		for i := range findings {
			f := &findings[i]
			if f.Severity == SeverityInfo {
				fmt.Fprintf(&s, "- `%s` %s — %s\n", f.RuleID, escapeMd(f.Message), escapeMd(place(f)))
			}
		}
		s.WriteString("\n</details>\n")
	}
	return s.String()
}

// leverageTag labels a leverage target planned when every reference to it is a
// tracked forward-reference, and broken otherwise.
func leverageTag(planned bool) string {
	if planned {
		return "planned"
	}
	return "broken"
}

// where is the place a folded group's line ends with: its first finding's, and
// how many more there are. It is empty when the finding has no path to give. A
// finding is normally about a file, and the one that is not says a file under a
// withheld directory could not be read — naming which would describe the ground
// the rules file closed — and that line ends at its message rather than at an
// empty bracket.
func (i *packedItem) where() string {
	at := place(i.first)
	if at == "" || i.more == 0 {
		return at
	}
	return at + ", and " + numbered(i.more, "more place")
}

// place is the file a finding is about and the line in it, where it has one.
func place(f *Finding) string {
	if f.Path == "" || f.Line == nil {
		return f.Path
	}
	return fmt.Sprintf("%s:%d", f.Path, *f.Line)
}

// numbered is a count and what it counts, in the singular for one.
func numbered(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}

// blastPrefix is the "×N " marker a folded group of more than one carries, and
// empty for a single finding.
func blastPrefix(blast int) string {
	if blast > 1 {
		return fmt.Sprintf("×%d ", blast)
	}
	return ""
}

// codeSpan writes text as a Markdown code span that no run of backticks inside
// it closes: the fence is one longer than any the text holds. A span whose text
// begins or ends with a backtick would need padding; a bracketed target never
// does.
func codeSpan(text string) string {
	fence := "`"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	return fence + text + fence
}

// escapeMd neutralizes the characters that would break a markdown table (a
// pipe), an HTML details block (angle brackets), or turn the report's own text
// into a live wikilink that pollutes the graph (the bracket pairs).
func escapeMd(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "[[", `[\[`)
	s = strings.ReplaceAll(s, "]]", `]\]`)
	return s
}
