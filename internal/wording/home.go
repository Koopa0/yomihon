package wording

// The desk a reader arrives at, and the blocks the folder index fills.

// HomeReadmeTitle names the note the vault may keep to explain itself, which
// home shows in place of anything yomihon would have had to invent.
var HomeReadmeTitle = both("這個書庫的說明", "About this vault")

// HomeTitle is the desk's own heading. The arrival surface carries no kicker:
// the H1 is the name, and a line above it would only repeat it.
var HomeTitle = both("閱讀桌", "Reading desk")

// ResumeHere describes a position stored by this browser, independent of the bookmark.
var ResumeHere = both("這個瀏覽器上次記下的閱讀位置", "Last reading position saved in this browser")

// Each of these blocks states what it is and what it is for. The second line
// is not a subtitle: it says what the reader is looking at, for a block whose
// contents alone would not say.
var (
	HomeFaultsTitle   = both("規則檔需要處理", "The rules file needs attention")
	HomeFaultsLede    = both("依規則列出的內容可能不完整。", "What the rules list may be incomplete.")
	HomeDegradedTitle = both("讀不進來的檔案", "Files that could not be read")
)

// NoStructureRead marks a study-path card whose zero is a fault rather than
// an answer: the note lists things the grammar could not read as a course.
// A path that genuinely plans nothing carries no mark, so the two zeroes
// stop looking alike.
var NoStructureRead = both("未讀到課程結構", "No course structure read")

// DegradedNotice says how much of the page may be missing or stale, and where
// the detail is. It carries the count, so it is a pair like the other tallies.
var (
	DegradedNoticeOne = both(
		"有 %d 個檔案讀不進來，頁面內容可能不完整，或停在較舊的版本。詳細狀況見整體狀況頁。",
		"%d file could not be read, so pages may be incomplete or stopped at an older version. The Health page has the detail.",
	)
	DegradedNoticeMany = both(
		"有 %d 個檔案讀不進來，頁面內容可能不完整，或停在較舊的版本。詳細狀況見整體狀況頁。",
		"%d files could not be read, so pages may be incomplete or stopped at an older version. The Health page has the detail.",
	)
)

// What the home page says when the contract's egress declaration cannot be
// used: refused, left out, or changed since. The loss is not on this page —
// nothing here consults egress authority — so the words say the tool-facing
// commands are closed and that reading stays up. The command names belong on the
// Health page and the CLI, not on a desk a reader opened to read.
var (
	HomePrivacyTitle = both("給工具用的指令目前不給結果", "Commands made for tools give no results right now")

	HomePrivacyLede = both(
		"yomihon 現在無法確定哪些資料夾的內容不能離開這台機器。閱讀不受影響。",
		"yomihon cannot tell right now which folders must not leave this machine. Reading is unaffected.")
)

// The plate the desk returns a reader to their bookmark from: the label it is
// headed by, the section the bookmark was added under, and how long ago that
// was. The age is counted in minutes within the hour and in hours within the
// same day; the day before is yesterday, and anything older is the day itself.
var (
	BookmarkLabel = both("書籤", "Bookmark")
	StoppedAtFmt  = both("停在 %s", "Stopped at %s")
	MinutesAgoFmt = both("%d 分鐘前", "%d min ago")
	HoursAgoFmt   = both("%d 小時前", "%d h ago")
	Yesterday     = both("昨天", "Yesterday")
)

// RecentlyChanged heads the desk's band of the notes that changed last on disk.
// A note's change is 變更, the word the order "by latest change" uses too.
var RecentlyChanged = both("最近變更", "Recently changed")
