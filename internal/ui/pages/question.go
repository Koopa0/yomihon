package pages

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/koopa0/yomihon/internal/wording"
)

// AskedPlace is an open question of the reader's about a whole place: a section,
// a drill card, or a note itself where Anchor is empty.
type AskedPlace struct {
	Path   string    `json:"path"`
	Anchor string    `json:"anchor"`
	ID     string    `json:"id"`
	On     time.Time `json:"-"`
}

// questionAttrs gives the buttons that mark a whole place as a question where to
// send it, the words they answer with, and the questions there already whose
// marks the page does not draw. A page that can keep no mark offers no button.
func questionAttrs(v *NoteView, lang wording.Lang) templ.Attributes {
	if v.MarkRoutes == "" || v.RelPath == "" {
		return nil
	}
	asked := make([]AskedPlace, 0, len(v.Asked))
	for _, place := range v.Asked {
		if !v.MarksOn || place.Path != v.RelPath {
			asked = append(asked, place)
		}
	}
	places, err := json.Marshal(asked)
	if err != nil {
		// Three strings each cannot fail to encode.
		panic("pages: the questions of a page do not encode: " + err.Error())
	}
	return templ.Attributes{
		"data-question-endpoint": v.MarkRoutes,
		"data-question-path":     v.RelPath,
		"data-question-prefix":   v.IDPrefix,
		"data-question-asked":    string(places),
		"data-question-label":    wording.QuestionControl.In(lang),
		"data-question-saved":    wording.MarksAskedUndo.In(lang),
		"data-question-cleared":  wording.QuestionCleared.In(lang),
		"data-question-written":  wording.MarksAskedWithWords.In(lang),
		"data-question-failed":   wording.QuestionNotStored.In(lang),
		"data-question-lang":     lang.Tag(),
	}
}

// slotPatternPrefix opens the id of every drill card's heading.
const slotPatternPrefix = "slot-pattern-"

// SlotPatternID is the id of the slot-machine card at a zero-based position.
// It comes from position, not from the pattern's authored id, which nothing
// checks for being present or distinct.
func SlotPatternID(index int) string {
	return slotPatternPrefix + strconv.Itoa(index+1)
}

// isSlotPattern reports whether an anchor is a drill card's.
func isSlotPattern(anchor string) bool {
	number, found := strings.CutPrefix(anchor, slotPatternPrefix)
	if !found {
		return false
	}
	_, err := strconv.Atoi(number)
	return err == nil
}
