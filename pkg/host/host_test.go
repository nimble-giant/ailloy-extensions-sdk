package host

import (
	"path/filepath"
	"testing"
)

func TestNew_DefaultsConfigDirToHome(t *testing.T) {
	h, err := New("v0.43.0", "")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if h.ConfigDir == "" {
		t.Error("ConfigDir should default to ~/.ailloy")
	}
}

func TestNew_RespectsExplicitConfigDir(t *testing.T) {
	dir := t.TempDir()
	h, err := New("v0.43.0", dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if got, want := h.ConfigDir, dir; got != want {
		t.Errorf("ConfigDir = %q, want %q", got, want)
	}
	if got, want := h.ManifestPath(), filepath.Join(dir, "extensions", "manifest.yaml"); got != want {
		t.Errorf("ManifestPath = %q, want %q", got, want)
	}
}

func TestResolve_RegistryName(t *testing.T) {
	src, err := Resolve("docs")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if src.Source != "github.com/nimble-giant/ailloy-embedded-docs" {
		t.Errorf("Source = %q", src.Source)
	}
	if !src.FromRegistry {
		t.Errorf("FromRegistry should be true for registry name")
	}
}

func TestResolve_FullURL(t *testing.T) {
	src, err := Resolve("github.com/foo/bar")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if src.Name != "bar" {
		t.Errorf("Name = %q, want %q", src.Name, "bar")
	}
	if src.FromRegistry {
		t.Errorf("FromRegistry should be false for ad-hoc URL")
	}
}

func TestResolve_RejectsBadInput(t *testing.T) {
	if _, err := Resolve(""); err == nil {
		t.Error("expected error for empty ref")
	}
	if _, err := Resolve("not-a-name-not-a-url"); err == nil {
		t.Error("expected error for bare unknown name")
	}
}

func TestResolve_BinaryNameSegment(t *testing.T) {
	src, err := Resolve("github.com/foo/bar/ailloy-bar")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if src.BinaryName != "ailloy-bar" {
		t.Errorf("BinaryName = %q", src.BinaryName)
	}
}

func TestParseAilloyDocsVersion_FromBody(t *testing.T) {
	body := "Some text here.\nBuilt from ailloy docs v0.43.0 with goreleaser.\nThe end."
	if got := parseAilloyDocsVersion(body); got != "0.43.0" {
		t.Errorf("got %q, want 0.43.0", got)
	}
}

func TestParseAilloyDocsVersion_Missing(t *testing.T) {
	if got := parseAilloyDocsVersion("nothing relevant here"); got != "" {
		t.Errorf("expected empty, got %q", got)
	}
}

func TestCompareDocsVersion(t *testing.T) {
	cases := []struct {
		host string
		ext  string
		want docsCmp
	}{
		{"v0.43.0", "v0.43.0", docsMatch},
		{"v0.43.0", "v0.42.0", docsBehind},
		{"v0.43.0", "v0.44.0", docsAhead},
		{"v0.43.0", "", docsMatch},
		{"", "v0.43.0", docsMatch},
		{"garbage", "v0.43.0", docsMatch},
	}
	for _, c := range cases {
		if got := compareDocsVersion(c.host, c.ext); got != c.want {
			t.Errorf("compareDocsVersion(%q, %q) = %v, want %v", c.host, c.ext, got, c.want)
		}
	}
}

func TestRemove_NoEntry(t *testing.T) {
	dir := t.TempDir()
	h, err := New("v0.43.0", dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Remove("nope"); err == nil {
		t.Error("expected error removing absent extension")
	}
}

func TestReset_FullWipe(t *testing.T) {
	dir := t.TempDir()
	h, err := New("v0.43.0", dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Reset(false); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	m, err := h.LoadManifest()
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	if len(m.Extensions) != 0 {
		t.Errorf("Reset should leave 0 extensions; got %d", len(m.Extensions))
	}
}
