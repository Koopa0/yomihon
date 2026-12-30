package asset

import (
	"encoding/json"
	"fmt"
	"strings"
)

// URL identifies the registered bytes in the address itself. A cache that
// overrides revalidation still has to fetch a new address when a build changes
// those bytes. Unknown names are a template's programmer error, not a request.
func URL(name string) string {
	e, known := registry[name]
	if !known {
		panic("asset: unknown URL name: " + urlName(name).String())
	}
	return versionedURL(name, e)
}

type urlName string

func (n urlName) String() string { return string(n) }

func versionedURL(name string, e entry) string {
	return "/static/" + name + "?v=" + versionToken(e)
}

// versionToken is shared by URL projection, stylesheet rewriting and cache
// authority; each entry's validator was computed from its final served bytes.
func versionToken(e entry) string { return e.etag[1:13] }

var clientImportMap = buildClientImportMap(registry)

// ImportMap projects every native client module and the vendored Mermaid
// facade. Relative imports resolve to absolute path keys, so the modules
// reached through the entry receive the same byte identities too.
// Mermaid's chunks retain their authored content-hash filenames.
func ImportMap() string { return clientImportMap }

func buildClientImportMap(reg map[string]entry) string {
	imports := make(map[string]string)
	for name, e := range reg {
		if e.contentType == jsContentType && !strings.Contains(name, "/") && (strings.HasSuffix(name, ".js") || name == "mermaid.esm.min.mjs") {
			imports["/static/"+name] = versionedURL(name, e)
		}
	}
	data, err := json.Marshal(struct {
		Imports map[string]string `json:"imports"`
	}{Imports: imports})
	if err != nil {
		panic(fmt.Sprintf("asset: encoding client import map: %v", err))
	}
	return string(data)
}
