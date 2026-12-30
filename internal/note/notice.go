package note

import (
	"slices"
	"strings"

	"github.com/koopa0/yomihon/internal/egress"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/ui/pages"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

// folderNotices words what the pages owe their reader about the folder as a
// whole, in the reader's language.
func folderNotices(root *snapshot.RootNotice, lang wording.Lang) []pages.FolderNotice {
	if root == nil {
		return nil
	}
	title, summary := wording.NoticeRootChangedTitle, wording.NoticeRootChanged
	if root.Unconfirmed {
		title, summary = wording.NoticeRootUnconfirmedTitle, wording.NoticeRootUnconfirmed
	}
	detail := wording.RootDetail(lang, vault.Spelled(root.SelectedPath), vault.Spelled(root.OpenedName))
	return []pages.FolderNotice{{Title: title.In(lang), Summary: summary.In(lang), Detail: detail}}
}

// withheldMissing is the notice for the folders the rules file keeps private
// that the vault does not have, or none when every one is there. A folder the
// scan does not look in is not known to be missing.
func withheldMissing(contract *schema.Contract, snap *snapshot.Generation, lang wording.Lang) []pages.FolderNotice {
	missing := egress.Missing(contract.PrivacyPolicy(), func(dir string) bool {
		return snap.Contains(dir) || snap.OutsideScan(dir) || slices.ContainsFunc(snap.Files(), func(file vault.Entry) bool {
			parts := strings.Split(file.Path(), "/")
			depth := strings.Count(dir, "/") + 1
			return len(parts) > depth && strings.EqualFold(strings.Join(parts[:depth], "/"), dir)
		})
	})
	if len(missing) == 0 {
		return nil
	}
	return []pages.FolderNotice{{
		Title:   wording.NoticeWithheldMissingTitle.In(lang),
		Summary: wording.NoticeWithheldMissing.In(lang),
		Detail:  strings.Join(missing, "\n"),
	}}
}
