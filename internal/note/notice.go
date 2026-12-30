package note

import (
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
