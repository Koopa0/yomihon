package wording

import "fmt"

// What the pages say when the folder is not being published as it stands. A
// notice has a title, which names the state, and a sentence, which says why and
// what to do about it. The files a notice is about are shown beside the
// sentence exactly as they were reported, so neither phrase carries a value.
var (
	NoticeRootChangedTitle = both("讀取的是啟動時的資料夾", "Reading the startup folder")
	NoticeRootChanged      = both(
		"選取的路徑已不再指向啟動時開啟的資料夾。yomihon 仍在讀取原本的資料夾；請重新啟動，開啟現在選取的資料夾。",
		"The selected path no longer points to the folder opened at startup. yomihon is still reading the original folder. Restart to open the folder now at the selected path.",
	)
	NoticeRootUnconfirmedTitle = both("無法確認選取的資料夾", "The selected folder cannot be confirmed")
	NoticeRootUnconfirmed      = both(
		"目前無法確認選取的路徑是否仍指向啟動時開啟的資料夾。yomihon 仍在讀取原本的資料夾；請恢復路徑的存取權，或重新啟動。",
		"It cannot be confirmed right now that the selected path still points to the folder opened at startup. yomihon is still reading the original folder. Restore access to the path, or restart.",
	)
)

// A folder the rules file keeps from commands made for tools, and that is not
// in the vault: most often one whose name is misspelt.
var (
	NoticeWithheldMissingTitle = both("規則檔要保密的資料夾不存在", "A folder the rules file keeps private is not here")
	NoticeWithheldMissing      = both(
		"如果名稱寫錯，真正的資料夾就沒有保密，給工具用的指令會列出其中的筆記。請核對規則檔的 never_egress_dirs，改好後重新啟動 yomihon。",
		"If the name is misspelt, the real folder is not private, and commands made for tools list its notes. Check never_egress_dirs in the rules file, then restart yomihon.",
	)
)

// RootDetail labels the selected path and startup name in the reader's language.
// Both values already carry their filesystem spelling, including any escapes.
func RootDetail(lang Lang, selected, opened string) string {
	return fmt.Sprintf(both(
		"選取路徑：%s；啟動時開啟的名稱：%s",
		"Selected path: %s; opened at startup as: %s",
	).In(lang), selected, opened)
}
