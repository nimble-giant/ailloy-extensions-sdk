package manifest

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLoad_MissingFileReturnsEmpty(t *testing.T) {
	m, err := Load(filepath.Join(t.TempDir(), "nope.yaml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if m.SchemaVersion != CurrentSchemaVersion {
		t.Errorf("schema version = %d, want %d", m.SchemaVersion, CurrentSchemaVersion)
	}
	if m.Extensions == nil {
		t.Errorf("Extensions should be initialized to an empty map")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "manifest.yaml")
	m := &Manifest{
		SchemaVersion:   CurrentSchemaVersion,
		LastUpdateCheck: time.Now().UTC().Truncate(time.Second),
		Extensions: map[string]Extension{
			"docs": {
				Name:              "docs",
				Source:            "github.com/nimble-giant/ailloy-embedded-docs",
				InstalledVersion:  "v1.2.3",
				AilloyDocsVersion: "v0.43.0",
				BinaryPath:        "/some/path/ailloy-docs",
				SHA256:            "abc",
				InstalledAt:       time.Now().UTC().Truncate(time.Second),
				ConsentGranted:    true,
				AutoUpdate:        true,
			},
		},
	}
	if err := m.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got, want := loaded.Extensions["docs"].InstalledVersion, "v1.2.3"; got != want {
		t.Errorf("installed_version = %q, want %q", got, want)
	}
	if got, want := loaded.Extensions["docs"].AilloyDocsVersion, "v0.43.0"; got != want {
		t.Errorf("ailloy_docs_version = %q, want %q", got, want)
	}
}

func TestSetGetRemove(t *testing.T) {
	m := &Manifest{Extensions: map[string]Extension{}}
	m.Set(Extension{Name: "docs", Source: "github.com/x/y"})
	got, ok := m.Get("docs")
	if !ok {
		t.Fatal("Get should find docs")
	}
	if got.Source != "github.com/x/y" {
		t.Errorf("Source = %q", got.Source)
	}
	m.Remove("docs")
	if _, ok := m.Get("docs"); ok {
		t.Errorf("Get should not find removed extension")
	}
}

func TestNames_Sorted(t *testing.T) {
	m := &Manifest{Extensions: map[string]Extension{
		"docs":  {Name: "docs"},
		"alpha": {Name: "alpha"},
		"zeta":  {Name: "zeta"},
	}}
	got := m.Names()
	want := []string{"alpha", "docs", "zeta"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("Names()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
