package judge

import "github.com/koopa0/yomihon/internal/vault"

// checkSkipped reports the paths the scan saw and did not index. A vault that
// organises by symbolic link loses notes here without being told: the file
// opens in a file manager, the link resolves, and yet no reading face, no
// listing and no other rule in this command has ever seen it. The severity is
// a warning rather than an error because the folder is not malformed — it
// holds something a note cannot be read out of, and only the author can say
// whether that was meant.
func checkSkipped(scan vault.Scan) []Finding {
	skipped := scan.Skipped()
	out := make([]Finding, 0, len(skipped))
	for _, entry := range skipped {
		spelled, kept := entry.SameName()
		out = append(out, skippedFinding(entry.Path(), entry.Kind(), spelled, kept))
	}
	return out
}

// skippedFinding names one unindexed path. The kind is carried in the sentence
// and the advice rather than in the rule name, so a vault gains no new rule id
// the day it grows a socket: what a reader does about it is the part that
// differs. The kind's own spelling comes from the scan, which owns that closed
// set, so the bytes a consumer parses have one source. spelled and kept are the
// two names of a [vault.SkipSameName], which share the path the finding is at.
func skippedFinding(path string, kind vault.SkipKind, spelled, kept string) Finding {
	what := "is not a regular file"
	action := "replace it with a regular file, or remove it if nothing needs it"
	evidence := "the scan observed the path and left it out, because a note is read only out of a regular file: " + kind.String()
	target := kind.String()
	switch kind {
	case vault.SkipSymlink:
		what = "is a symbolic link"
		action = "move the file itself into the vault, and cite it from a note with a wikilink rather than linking to it on disk"
	case vault.SkipNotUTF8:
		what = "has a name that is not UTF-8"
		action = "rename it; the path above writes the bytes that are not text as percent escapes"
		evidence = "the scan observed the path and left it out: " + kind.String()
	case vault.SkipSameName:
		what = "has two entries whose names differ only in Unicode normalization, and this is about the one passed over"
		action = "delete or rename one of the two"
		evidence = "the scan read " + vault.Spelled(kept) + " and left out " + vault.Spelled(spelled) + ": " + kind.String()
		target += " " + spelled
	case vault.SkipNotRegular:
	}
	return Finding{
		RuleID:          RuleScanSkipped,
		Severity:        SeverityWarn,
		Path:            path,
		Message:         "this path " + what + ", so nothing was read from it: it holds no note, answers no link, and appears in no listing",
		Evidence:        evidence,
		SuggestedAction: action,
		SourceRule:      sourceYomihon,
		Fingerprint:     fingerprint(RuleScanSkipped, path, target),
	}
}
