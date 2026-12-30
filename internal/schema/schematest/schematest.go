// Package schematest loads a rules file for the tests of the packages that are
// handed one.
package schematest

import (
	"testing"

	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/vault"
)

// Load reads the rules file of the folder at root, which stays open until the
// test ends.
func Load(tb testing.TB, root string) *schema.Contract {
	tb.Helper()
	reader, err := vault.Open(root)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() {
		if closeErr := reader.Close(); closeErr != nil {
			tb.Error(closeErr)
		}
	})
	contract, err := schema.LoadReader(tb.Context(), reader)
	if err != nil {
		tb.Fatal(err)
	}
	return contract
}
