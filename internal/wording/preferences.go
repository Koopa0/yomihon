package wording

// The page a reader sets the reading on: one heading per choice, one sentence
// under each saying what it does and — where a reader would reasonably guess
// wider — what it leaves alone. The sentences are the point of the page. A
// list of switches with no words is a list a reader has to try one by one.

// PreferencesTitle names the page. PreferencesLink is the same word on the
// control that leads to it, kept separate because a heading and a link are
// free to part company later without either being renamed by accident.
var (
	PreferencesTitle = both("設定", "Settings")
	PreferencesLink  = both("設定", "Settings")
)

// PreferencesLede is the whole promise of the page in one line: nothing chosen
// here is written into a note, and nothing here travels.
var PreferencesLede = both(
	"這些選擇只存在這台瀏覽器裡，不進筆記、也不出這台機器。",
	"These choices live in this browser alone — never in a note, never off this machine.",
)

// The interface language, and the boundary a reader would otherwise have to
// discover: the words yomihon writes change, the words an author wrote do not.
var (
	PrefLanguage     = both("介面語言", "Language")
	PrefLanguageNote = both(
		"只換介面的字；筆記保留作者寫的語言。",
		"Switches the interface only; a note keeps the language it was written in.",
	)
)

// The two languages name themselves in themselves. A reader looking for the
// way into a language they can read needs to recognise its name, not read a
// translation of it in the language they are leaving.
var (
	PrefLanguageZh = both("繁體中文", "繁體中文")
	PrefLanguageEn = both("English", "English")
)

// The light and dark grounds, and what choosing neither means.
var (
	PrefAppearance     = both("主題", "Theme")
	PrefAppearanceNote = both(
		"跟隨系統時，深淺由作業系統決定。",
		"Following the system leaves light and dark to the operating system.",
	)
	PrefAppearanceSystem = both("跟隨系統", "Follow the system")
	PrefAppearanceLight  = both("淺色", "Light")
	PrefAppearanceDark   = both("夜燈", "Dark")
)

// The paper the light theme is set on. The dark theme is one paper of its
// own, which the note says so a reader in dark who picks one and sees nothing
// change knows why.
var (
	PrefPaper      = both("紙色", "Paper")
	PrefPaperNote  = both("淺色主題使用。", "Used by the light theme.")
	PrefPaperStone = both("石紙", "Stone")
	PrefPaperWashi = both("和紙", "Washi")
	PrefPaperWhite = both("白", "White")
)

// The reading column's measure. The note draws the line the control does not:
// the article grows, the header and rails around it hold still.
var (
	PrefTextSize           = both("字級", "Text size")
	PrefTextSizeMedium     = both("中", "Medium")
	PrefTextSizeLarge      = both("大", "Large")
	PrefTextSizeExtraLarge = both("特大", "Extra large")
	PrefTextSizeNote       = both(
		"只放大內文，介面不變。",
		"Enlarges the reading column only; the header and rails around it keep their size.",
	)
)

// The left navigation column above the drawer width. Below it the column is a
// drawer and this choice has nothing to fold, which the note says so a reader
// on a narrow window who sets it and sees nothing knows why.
var (
	PrefRail     = both("側欄", "Sidebar")
	PrefRailNote = both(
		"只影響寬視窗；窄視窗的側欄一向是抽屜。",
		"Applies to wide windows only; on a narrow window the sidebar is always a drawer.",
	)
	PrefRailOpen      = both("展開", "Shown")
	PrefRailCollapsed = both("收合", "Collapsed")
)

// The buttons beside each section of a note: drawn all the time, quietly, or
// only while the reader is at that section's heading. The row has no sentence
// of its own; its two options say what each does.
// Whether the reader's own marks are drawn in the text, which is one choice of
// two, shown or hidden.
var (
	PrefMarks     = both("文中的標記", "Marks in the text")
	PrefMarksShow = both("顯示", "Show")
	PrefMarksHide = both("隱藏", "Hide")
)

var (
	PrefSectionButtons       = both("小節旁的按鈕", "Buttons beside sections")
	PrefSectionButtonsAlways = both("一直顯示", "Always show")
	PrefSectionButtonsHover  = both("滑鼠停留時顯示", "Show on hover")
)

// Whether a note opens where the reader last stopped in it. The row's one
// sentence says where that place is kept, because a reader who turns it on is
// being told a note remembers something about them: in this browser, for this
// address, and nowhere else.
var (
	PrefPosition     = both("自動記閱讀位置", "Reading position")
	PrefPositionNote = both(
		"每篇重新打開時，回到上次讀到的地方；不影響書籤。只存在這個瀏覽器、這個位址上；關閉時一併清除。",
		"Each note reopens where you last stopped reading; bookmarks are not affected. Kept only in this browser, for this address; turning it off clears it.",
	)
)

// The face the reading is set in, and the three it may be set in. Each side
// names them as its own readers know them: the Chinese page by the characters,
// the English page by the names those faces carry in English.
var (
	PrefTypeface     = both("字體", "Typeface")
	PrefTypefaceNote = both(
		"只換內文與句型練習的字體；標題、介面、程式碼不變。",
		"Changes the reading column and the drills only; headings, the interface, and code keep theirs.",
	)
	PrefTypefaceSerif = both("明體", "Serif")
	PrefTypefaceSans  = both("黑體", "Sans serif")
	PrefTypefaceKai   = both("楷體", "Kaiti")
)

// The reading aids over Japanese text. The note says the switch is inert
// everywhere else, so a reader who turns it on and sees nothing knows why.
var (
	PrefFurigana     = both("顯示讀音", "Readings")
	PrefFuriganaNote = both(
		"只影響日文上方標了讀音的頁面。",
		"Applies to the pages that carry readings above the Japanese text.",
	)
)

// Whether a key pressed on its own does anything. Naming the ones that keep
// working is the whole value of the sentence: "off" reads as "no keyboard"
// without it. The same words head those keys in the list of shortcuts.
var (
	PrefShortcuts     = both("單鍵快捷鍵", "Single-key shortcuts")
	PrefShortcutsNote = both(
		"關掉所有單獨按下的鍵；組合鍵與 Esc 不受影響。",
		"Turns off every key pressed on its own; key combinations and Esc keep working.",
	)
)

// PrefKeyboardShortcutsTitle heads the list of every key this interface
// answers to — the same list the help panel the ? key opens carries under
// KeyboardHelp. It is kept as a variable of its own rather than reused,
// because a page heading and a popover title are free to part company later
// without either being renamed by accident; today they happen to read the
// same.
var PrefKeyboardShortcutsTitle = both("鍵盤快捷鍵", "Keyboard shortcuts")

// The two states every switch on this page is in. They are the words a reader
// picks, so they are verbs' worth of plain rather than glyphs.
var (
	PrefOn  = both("開啟", "On")
	PrefOff = both("關閉", "Off")
)

// The one control that is not a choice between values. Its sentence has to
// name the whole of what it clears, including the consequence a reader would
// not predict: the interface comes back speaking the language the browser asks
// for.
var (
	PrefReset     = both("回到預設", "Back to the defaults")
	PrefResetNote = both(
		"清掉這一頁的每一項設定（含介面語言，所以套用後介面語言跟著瀏覽器）；本次分頁的側欄狀態與篩選字不受影響。",
		"Clears every setting on this page — including the interface language, so the page comes back in the browser's language; this tab's sidebar state and filter text are untouched.",
	)
)

// PrefApply is on the control that saves the page where nothing is running to
// save it as the reader picks. It is drawn on every page and hidden where the
// enhancement is live, so a browser without scripting sees the control it
// needs and a browser with it never sees a control it does not.
var PrefApply = both("套用", "Apply")

// PrefReturn leads back to whatever the reader was holding when they came
// here. It stands in for the apply control where choices are already stored as
// they are picked: without it the page would be the one place that saves
// everything and offers no way out of itself.
var PrefReturn = both("回到剛才在讀的", "Back to what you were reading")

// The sample the choices are drawn on, beside them: a section's heading and one
// paragraph, set the way a note sets them. The words are not new. They are the
// opening of the example vault's first lesson, in each language as that lesson
// writes them (把 yomihon 指向你的資料夾, L01 Point yomihon at a folder), so
// the sample says nothing the product does not already say. The paragraph is
// cut where its two pieces of code stand, which both languages keep in the
// same order, so the code can be set in the code face as it is in the lesson.
// The address and the key are the lesson's literals and read the same in both.
var (
	PrefSampleHeading = both("把 yomihon 指向你的資料夾", "Point yomihon at a folder")
	PrefSampleOpen    = both("開啟 ", "Open ")
	PrefSampleAddress = both("http://127.0.0.1:9610", "http://127.0.0.1:9610")
	PrefSampleMiddle  = both(
		"，即可閱讀、瀏覽資料夾與搜尋。啟動不會改動筆記；閱讀期間讓指令持續執行，結束時在終端機按 ",
		" to read, browse folders and search. Starting the server leaves the notes unchanged. Keep the command running while you read; press ",
	)
	PrefSampleKey   = both("Ctrl+C", "Ctrl+C")
	PrefSampleClose = both("。", " in the terminal to stop it.")
)

// PrefSaveRefused is what a choice says for itself when the browser would not
// keep it. The choice is put back to what it was, because a radio left sitting
// on a value nothing stored is the page telling the reader something untrue —
// and the likeliest cause is named, since it is one a reader can act on.
var PrefSaveRefused = both(
	"這個選擇沒有存下來，已經放回原本的值。這個瀏覽器可能不讓這個位址存 cookie。",
	"That choice was not stored, and has been put back. This browser may be refusing cookies for this address.",
)

// What this browser is holding, said plainly and completely. A page that
// stores things on a reader's machine should be the page that lists them.
var (
	PrefStorageTitle = both("這個瀏覽器記著什麼", "What this browser remembers")
	PrefStorageNote  = both(
		"設定存成這個位址上的 cookie，每篇的閱讀位置與最近的搜尋留在這個瀏覽器，側欄各區的展開狀態與篩選字只活到分頁關閉；沒有任何一項離開這台機器。",
		"Settings are cookies on this address; where you stopped in each note and recent searches stay in this browser; sidebar section disclosure and filter text die with the tab; none of it leaves this machine.",
	)
	PrefStorageCookies = both(
		"cookie 記著：介面語言、主題、紙色、字級、字體、顯示讀音、單鍵快捷鍵、側欄、小節旁的按鈕、自動記閱讀位置、文中的標記",
		"Cookies: language, theme, paper, text size, typeface, readings, single-key shortcuts, sidebar, buttons beside sections, reading position, marks in the text",
	)
	PrefStorageLocal = both(
		"留在這個瀏覽器的：每篇的閱讀位置、最近的搜尋",
		"Kept in this browser: where you stopped in each note, recent searches",
	)
	PrefStorageSession = both(
		"分頁內的值：側欄各區的展開狀態、側欄篩選字",
		"Per-tab values: sidebar section disclosure, sidebar filter text",
	)
)

// What the page says to a request the rendered forms could not have sent. The
// forms offer one field carrying one of the values named above, so neither
// sentence appears in ordinary use.
var (
	PrefUnknownValue = both(
		"這不是這個設定認得的值，沒有任何東西被改動。",
		"That is not a value this setting knows; nothing was changed.",
	)
	PrefFormUnreadable = both("表單讀不出來。", "The form could not be read.")
)

// The two groups the settings are gathered under, below the language, and the
// caption over the sheet of reading set beside them in whatever they say.
var (
	PrefGroupPaper   = both("紙面與字體", "Paper and type")
	PrefGroupReading = both("閱讀行為", "While reading")
	PrefPreview      = both("即時預覽", "Preview")
)
