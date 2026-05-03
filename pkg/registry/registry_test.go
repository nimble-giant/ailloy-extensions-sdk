package registry

import "testing"

func TestLookup_Docs(t *testing.T) {
	e, ok := Lookup("docs")
	if !ok {
		t.Fatal("docs should be in the registry")
	}
	if e.Source != "github.com/nimble-giant/ailloy-embedded-docs" {
		t.Errorf("Source = %q", e.Source)
	}
	if !e.MirrorsAilloyDocs {
		t.Errorf("docs extension must have MirrorsAilloyDocs=true")
	}
}

func TestLookup_CaseInsensitive(t *testing.T) {
	if _, ok := Lookup("DOCS"); !ok {
		t.Errorf("Lookup should be case-insensitive")
	}
	if _, ok := Lookup("  docs  "); !ok {
		t.Errorf("Lookup should trim whitespace")
	}
}

func TestLookup_Unknown(t *testing.T) {
	if _, ok := Lookup("definitely-not-a-real-extension"); ok {
		t.Errorf("Lookup should fail for unknown")
	}
}

func TestAll_SortedByName(t *testing.T) {
	all := All()
	for i := 1; i < len(all); i++ {
		if all[i-1].Name > all[i].Name {
			t.Errorf("All() not sorted: %q before %q", all[i-1].Name, all[i].Name)
		}
	}
}
