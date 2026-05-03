// Package registry holds the canonical list of "official" Ailloy
// extensions and where to fetch them. Hardcoded in the SDK so adding a
// new official extension is a straightforward PR (no network lookups,
// no third-party hosting required for the registry itself).
//
// Users can still install arbitrary extensions by passing a full
// `github.com/owner/repo` reference to `ailloy ext install`; the
// registry is just the friendly-name shortcut.
package registry

import (
	"sort"
	"strings"
)

// Entry describes a single official extension.
type Entry struct {
	// Name is the user-facing identifier, e.g. "docs".
	Name string
	// Source is the GitHub repo that hosts the extension's binary
	// releases. Format: "github.com/owner/repo".
	Source string
	// Description is a short one-liner used by `ailloy ext list --available`.
	Description string
	// BinaryName is the executable name produced by the release. The
	// release artifact is expected to be named
	// `<binary>_<os>_<arch>[.tar.gz]`.
	BinaryName string
	// MirrorsAilloyDocs is true when the extension's release versioning
	// is decoupled from ailloy's, but each release records the ailloy
	// docs version it was built from. The host uses this to choose the
	// right release for the user's ailloy version.
	MirrorsAilloyDocs bool
}

// official is the curated list. Add new entries here.
var official = []Entry{
	{
		Name:              "docs",
		Source:            "github.com/nimble-giant/ailloy-embedded-docs",
		Description:       "In-CLI documentation TUI with pre-rendered glamour output",
		BinaryName:        "ailloy-docs",
		MirrorsAilloyDocs: true,
	},
}

// All returns a copy of the registry sorted by name.
func All() []Entry {
	out := append([]Entry(nil), official...)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Lookup resolves a friendly name to its registry entry. Returns the
// zero value and false if the name isn't registered.
func Lookup(name string) (Entry, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, e := range official {
		if e.Name == name {
			return e, true
		}
	}
	return Entry{}, false
}

// IsKnown reports whether name is in the official registry.
func IsKnown(name string) bool {
	_, ok := Lookup(name)
	return ok
}
