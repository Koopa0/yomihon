package layouts

import (
	"context"
	"fmt"
	"io"

	"github.com/a-h/templ"

	"github.com/koopa0/yomihon/internal/asset"
)

// Icon draws the pictogram called name — the file name under assets/icons
// without its .png, such as "bookmark" or "external-link". It is the only way a
// page gets a pictogram.
//
// An icon is decorative. It takes the ink of the place it sits in and the size
// that place names (--icon-size), and a control made only of an icon holds its
// own aria-label and title, so the icon cannot be dropped in as an unlabelled
// image.
//
// A name that is not one of the set is an error from the component, not a blank
// where the page meant a picture; the page tests render every page.
func Icon(name string) templ.Component {
	if !asset.HasPicture("icons", name) {
		return templ.ComponentFunc(func(context.Context, io.Writer) error {
			return fmt.Errorf("layouts: no icon is named %q", name)
		})
	}
	return icon(name)
}
