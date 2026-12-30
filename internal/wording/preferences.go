package wording

// The page a reader sets the reading on: a name for each choice, and a sentence
// under the ones whose name and options leave something to guess.

// PreferencesTitle names the page. PreferencesLink is the same word on the
// control that leads to it, kept separate because a heading and a link are
// free to part company later without either being renamed by accident.
var (
	PreferencesTitle = both("設定", "Settings")
	PreferencesLink  = both("設定", "Settings")
)

// PreferencesLede says what is kept, and how far a choice made here reaches:
// another browser has its own.
var PreferencesLede = both("設定、閱讀位置與最近的搜尋，都只存在這個瀏覽器裡。", "Settings, reading positions and recent searches are kept in this browser only.")

// The interface language, and the boundary a reader would otherwise have to
// discover: the words yomihon writes change, the words an author wrote do not.
var (
	PrefLanguage     = both("介面語言", "Language")
	PrefLanguageNote = both(
		"筆記保留作者寫的語言。",
		"Notes keep the language they were written in.",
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
	PrefAppearance       = both("主題", "Theme")
	PrefAppearanceSystem = both("跟隨系統", "Follow the system")
	PrefAppearanceLight  = both("淺色", "Light")
	PrefAppearanceDark   = both("夜燈", "Dark")
)

// The paper the light theme is set on. The dark theme is one paper of its own,
// and the row is not drawn in it.
var (
	PrefPaper      = both("紙色", "Paper")
	PrefPaperStone = both("石紙", "Stone")
	PrefPaperWashi = both("和紙", "Washi")
	PrefPaperWhite = both("白", "White")
)

// The size the reading is set at. The interface around it keeps its own.
var (
	PrefTextSize           = both("字級", "Text size")
	PrefTextSizeMedium     = both("中", "Medium")
	PrefTextSizeLarge      = both("大", "Large")
	PrefTextSizeExtraLarge = both("特大", "Extra large")
)

// Whether the reader's own marks are drawn in the text, which is one choice of
// two, shown or hidden.
var (
	PrefMarks     = both("文中的標記", "Marks in the text")
	PrefMarksShow = both("顯示", "Show")
	PrefMarksHide = both("隱藏", "Hide")
)

// Whether a note opens where the reader last stopped in it.
var (
	PrefPosition     = both("自動記閱讀位置", "Reading position")
	PrefPositionNote = both(
		"筆記會從上次讀到的地方打開。關閉時，已記下的位置會清除。",
		"A note opens where you last stopped. Turning this off clears the positions kept.",
	)
)

// The face the reading is set in, and the three it may be set in. Each side
// names them as its own readers know them: the Chinese page by the characters,
// the English page by the names those faces carry in English.
var (
	PrefTypeface      = both("字體", "Typeface")
	PrefTypefaceSerif = both("明體", "Serif")
	PrefTypefaceSans  = both("黑體", "Sans serif")
	PrefTypefaceKai   = both("楷體", "Kaiti")
)

// The reading aids over Japanese text.
var (
	PrefFurigana     = both("顯示讀音", "Readings")
	PrefFuriganaNote = both(
		"日文上方的小字讀音。",
		"The small readings above Japanese text.",
	)
)

// Whether a key pressed on its own does anything. Naming the ones that keep
// working is the whole value of the sentence: "off" reads as "no keyboard"
// without it. The same words head those keys in the list of shortcuts.
var (
	PrefShortcuts     = both("單鍵快捷鍵", "Single-key shortcuts")
	PrefShortcutsNote = both(
		"關閉後，組合鍵與 Esc 仍然有效。",
		"Key combinations and Esc work either way.",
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

// The one control that is not a choice between values. Its sentence names the
// consequence a reader would not predict.
var (
	PrefReset     = both("回到預設", "Back to the defaults")
	PrefResetNote = both(
		"回到預設會清除這一頁的設定，介面語言改回瀏覽器的語言。",
		"Back to the defaults clears every setting on this page, and the interface goes back to the browser's language.",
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
