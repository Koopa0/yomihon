package wording

// HealthNavigationTitle names a navigation build failure independently of note readability.
var HealthNavigationTitle = both("沒能列進導覽的筆記", "Notes left out of navigation")

// HealthNavigationLede explains the scope of an omitted navigation tree.
var HealthNavigationLede = both(
	"這些筆記的結構讀不出來，所以沒有列進導覽。它們仍可閱讀與搜尋，其他筆記不受影響。",
	"The structure of these notes could not be read, so navigation leaves them out. They can still be read and searched, and other notes are unaffected.",
)
