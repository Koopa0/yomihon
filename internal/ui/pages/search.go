package pages

import "github.com/koopa0/yomihon/internal/wording"

// searchCount is what the answer says of its own extent: how many notes it
// holds in all, whatever part of them the list has read so far.
func searchCount(v *SearchView, lang wording.Lang) string {
	return noteCountFact(v.Total, lang)
}
