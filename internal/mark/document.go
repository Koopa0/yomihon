package mark

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

const (
	// progressFile is one JSON document with its version first, so a reader that
	// does not recognise it stops at the first field, and the vault's absolute
	// path second, because the directory holding it is named after a digest and a
	// person who has to find the right one needs something to read.
	progressFile = "progress.json"
	// progressLock is the lock a change of progressFile is made under.
	progressLock = "progress.lock"

	// documentVersion is the shape progressFile is written in and the only one
	// read back. A file carrying any other number is kept as it is and reported
	// as unreadable; it is never read as empty and never replaced.
	documentVersion = 1

	// maxProgressFileBytes is the most a read takes in, which is also the most a
	// write installs: a file this program writes is always one it can read back.
	maxProgressFileBytes = 4 << 20
)

// progressDocument is progress.json. The bookmark and the finished notes are
// each left out while there is none.
type progressDocument struct {
	Version  int        `json:"version"`
	Vault    string     `json:"vault"`
	Bookmark *Bookmark  `json:"bookmark,omitempty"`
	Finished []Finished `json:"finished,omitempty"`
}

// progress is what progress.json holds, read whole and written whole, and the
// vault it records.
type progress struct {
	// bookmark is nil when the reader keeps none.
	bookmark *Bookmark
	finished []Finished
	vault    string
}

// decodeProgress reads a progress.json and holds the bookmark and every finished
// note in it to the shape a write would have produced.
func decodeProgress(data []byte) (progress, error) {
	var doc progressDocument
	if err := decodeStrict(data, &doc); err != nil {
		return progress{}, err
	}
	if doc.Version != documentVersion || doc.Vault == "" {
		return progress{}, fmt.Errorf("%w: not a version %d progress file", ErrUnreadable, documentVersion)
	}
	if doc.Bookmark != nil {
		if err := validateBookmark(doc.Bookmark); err != nil {
			return progress{}, fmt.Errorf("%w: %v", ErrUnreadable, err) //nolint:errorlint // ErrInvalid stays unwrapped: a damaged file is not a refused request
		}
	}
	if err := checkFinished(doc.Finished); err != nil {
		return progress{}, err
	}
	return progress{bookmark: doc.Bookmark, finished: doc.Finished, vault: doc.Vault}, nil
}

func checkFinished(held []Finished) error {
	if len(held) > maxFinished {
		return fmt.Errorf("%w: more than %d finished notes", ErrUnreadable, maxFinished)
	}
	seen := make(map[string]bool, len(held))
	for i := range held {
		if err := validateFinished(&held[i]); err != nil {
			return fmt.Errorf("%w: %v", ErrUnreadable, err) //nolint:errorlint // ErrInvalid stays unwrapped: a damaged file is not a refused request
		}
		if seen[held[i].RelPath] {
			return fmt.Errorf("%w: one note finished twice", ErrUnreadable)
		}
		seen[held[i].RelPath] = true
	}
	return nil
}

// decodeStrict decodes one JSON value into v, refusing an unknown field and
// anything after the value. Both are signs of a file this program did not
// write.
func decodeStrict(data []byte, v any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		return fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: more than one value", ErrUnreadable)
	}
	return nil
}

// encode writes a document the way a person opening the file expects to find
// it, refusing one the next read would refuse for its length.
func encode(doc *progressDocument) ([]byte, error) {
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", progressFile, err)
	}
	data = append(data, '\n')
	if len(data) > maxProgressFileBytes {
		return nil, fmt.Errorf("%w: more than this file holds", ErrInvalid)
	}
	return data, nil
}
