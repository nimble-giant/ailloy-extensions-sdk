// Package manifest defines the on-disk format of
// ~/.ailloy/extensions/manifest.yaml — the single source of truth for
// which extensions a user has consented to and where their binaries
// live. It is intentionally tiny: no per-extension config goes here,
// only what the host needs to install/update/exec each extension.
package manifest

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/goccy/go-yaml"
)

// Manifest is the root document.
type Manifest struct {
	// SchemaVersion lets us evolve the file format. Currently 1.
	SchemaVersion int `yaml:"schema_version"`

	// LastUpdateCheck is the timestamp of the most recent upstream
	// release-check the host performed (across all extensions). Used to
	// throttle automatic update polling.
	LastUpdateCheck time.Time `yaml:"last_update_check,omitempty"`

	// Extensions is keyed by extension name (e.g. "docs").
	Extensions map[string]Extension `yaml:"extensions"`
}

// Extension records a single installed (or declined) extension.
type Extension struct {
	// Name is the short identifier (e.g. "docs"). Mirrors the map key.
	Name string `yaml:"name"`
	// Source is the GitHub repository the binary was downloaded from.
	Source string `yaml:"source"`
	// InstalledVersion is the extension's own semver tag (e.g. "v1.2.3").
	InstalledVersion string `yaml:"installed_version,omitempty"`
	// AilloyDocsVersion is the ailloy version whose docs/ the extension
	// was built against. Only meaningful for extensions that mirror
	// ailloy content; "" otherwise.
	AilloyDocsVersion string `yaml:"ailloy_docs_version,omitempty"`
	// BinaryPath is the absolute path the host execs.
	BinaryPath string `yaml:"binary_path,omitempty"`
	// SHA256 is the checksum of the installed binary. Verified at install
	// time and on every exec to detect tampering.
	SHA256 string `yaml:"sha256,omitempty"`
	// InstalledAt is when the binary was placed on disk.
	InstalledAt time.Time `yaml:"installed_at,omitempty"`
	// ConsentGranted records that the user has approved this extension's
	// download/auto-update at least once. The host re-prompts when false.
	ConsentGranted bool `yaml:"consent_granted"`
	// AutoUpdate, when false, suppresses background update checks.
	AutoUpdate bool `yaml:"auto_update"`
	// LastUpdateCheck is the per-extension throttle (independent of the
	// global one) used when the user manually invokes update.
	LastUpdateCheck time.Time `yaml:"last_update_check,omitempty"`
	// Declined tracks "user said no thanks" so the first-run prompt is
	// not shown again until the user resets.
	Declined bool `yaml:"declined,omitempty"`
}

// CurrentSchemaVersion is the version this build of the SDK writes.
const CurrentSchemaVersion = 1

// Load reads the manifest from path. A missing file returns an empty
// manifest (not an error) so the first run of any host is well-defined.
func Load(path string) (*Manifest, error) {
	data, err := os.ReadFile(path) //nolint:gosec // path comes from caller
	if errors.Is(err, os.ErrNotExist) {
		return &Manifest{
			SchemaVersion: CurrentSchemaVersion,
			Extensions:    map[string]Extension{},
		}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read manifest %s: %w", path, err)
	}
	var m Manifest
	if err := yaml.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse manifest %s: %w", path, err)
	}
	if m.Extensions == nil {
		m.Extensions = map[string]Extension{}
	}
	if m.SchemaVersion == 0 {
		m.SchemaVersion = CurrentSchemaVersion
	}
	return &m, nil
}

// Save writes m to path atomically (write-rename).
func (m *Manifest) Save(path string) error {
	if m.SchemaVersion == 0 {
		m.SchemaVersion = CurrentSchemaVersion
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create manifest dir: %w", err)
	}
	data, err := yaml.Marshal(m)
	if err != nil {
		return fmt.Errorf("marshal manifest: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write manifest tmp: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("rename manifest: %w", err)
	}
	return nil
}

// Get returns the named extension and whether it was found.
func (m *Manifest) Get(name string) (Extension, bool) {
	if m == nil {
		return Extension{}, false
	}
	e, ok := m.Extensions[name]
	return e, ok
}

// Set stores an extension entry, preserving the map keying invariant.
func (m *Manifest) Set(e Extension) {
	if m.Extensions == nil {
		m.Extensions = map[string]Extension{}
	}
	m.Extensions[e.Name] = e
}

// Remove deletes the named extension entry. No-op if absent.
func (m *Manifest) Remove(name string) {
	delete(m.Extensions, name)
}

// Names returns the installed extension names in stable (alphabetical)
// order. Convenience for `ailloy ext list`.
func (m *Manifest) Names() []string {
	names := make([]string, 0, len(m.Extensions))
	for n := range m.Extensions {
		names = append(names, n)
	}
	// Tiny manifest — bubble sort would do; use sort.Strings for clarity.
	sortStrings(names)
	return names
}

// WriteTo lets callers serialize the manifest to a writer (used by tests
// and `ext show`).
func (m *Manifest) WriteTo(w io.Writer) (int64, error) {
	data, err := yaml.Marshal(m)
	if err != nil {
		return 0, err
	}
	n, err := w.Write(data)
	return int64(n), err
}

// sortStrings is a small wrapper so we can avoid importing "sort" twice
// across files; the manifest stays standalone.
func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j-1] > s[j]; j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}
