package extension

import (
	"bytes"
	"testing"
)

func TestWriteInfo_NoDocsVersion(t *testing.T) {
	var buf bytes.Buffer
	writeInfo(&buf, Info{Name: "hello", Version: "v0.1.0"})
	out := buf.String()
	for _, want := range []string{"name: hello", "version: v0.1.0", "protocol:"} {
		if !contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if contains(out, "ailloy_docs_version") {
		t.Errorf("should not emit ailloy_docs_version when empty")
	}
}

func TestWriteInfo_WithDocsVersion(t *testing.T) {
	var buf bytes.Buffer
	writeInfo(&buf, Info{Name: "docs", Version: "v1.2.3", AilloyDocsVersion: "v0.43.0"})
	out := buf.String()
	if !contains(out, "ailloy_docs_version: v0.43.0") {
		t.Errorf("missing docs version line:\n%s", out)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
