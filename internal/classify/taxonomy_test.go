package classify

import (
	"encoding/json"
	"testing"
)

func TestStateDefinitionsAreCanonicalAndComplete(t *testing.T) {
	definitions := StateDefinitions()
	names := make(map[string]struct{}, len(definitions))
	slugs := make(map[string]struct{}, len(definitions))
	var choices map[string]string
	if err := json.Unmarshal([]byte(choicesJSON), &choices); err != nil {
		t.Fatal(err)
	}
	if len(choices) != len(definitions) {
		t.Fatalf("classifier choices = %d, state definitions = %d", len(choices), len(definitions))
	}
	for _, definition := range definitions {
		if definition.Name == "" ||
			definition.Slug == "" ||
			definition.Heading == "" ||
			definition.Description == "" {
			t.Fatalf("incomplete state definition: %+v", definition)
		}
		switch definition.SummaryPrompt {
		case SummaryPromptDefault, SummaryPromptPreview, SummaryPromptRetirement:
		default:
			t.Fatalf("unsupported summary prompt in %+v", definition)
		}
		if _, duplicate := names[definition.Name]; duplicate {
			t.Fatalf("duplicate state name %q", definition.Name)
		}
		names[definition.Name] = struct{}{}
		if _, duplicate := slugs[definition.Slug]; duplicate {
			t.Fatalf("duplicate state slug %q", definition.Slug)
		}
		slugs[definition.Slug] = struct{}{}
		byName, ok := StateDefinitionFor(definition.Name)
		if !ok || byName != definition {
			t.Fatalf("name lookup for %q = %+v, %v", definition.Name, byName, ok)
		}
		bySlug, ok := StateDefinitionForSlug(definition.Slug)
		if !ok || bySlug != definition {
			t.Fatalf("slug lookup for %q = %+v, %v", definition.Slug, bySlug, ok)
		}
		if choices[definition.Name] != definition.Description {
			t.Fatalf("choice description for %q does not match registry", definition.Name)
		}
	}
	if _, ok := StateDefinitionFor(""); ok {
		t.Fatal("empty state unexpectedly resolved")
	}
	if _, ok := StateDefinitionForSlug(""); ok {
		t.Fatal("empty slug unexpectedly resolved")
	}
}

func TestAreaDefinitionsAreCanonicalAndComplete(t *testing.T) {
	definitions := AreaDefinitions()
	names := make(map[string]struct{}, len(definitions))
	var choices map[string]string
	if err := json.Unmarshal([]byte(areaChoicesJSON), &choices); err != nil {
		t.Fatal(err)
	}
	if len(choices) != len(definitions) {
		t.Fatalf("classifier choices = %d, area definitions = %d", len(choices), len(definitions))
	}
	for _, definition := range definitions {
		if definition.Name == "" || definition.Description == "" {
			t.Fatalf("incomplete area definition: %+v", definition)
		}
		if _, duplicate := names[definition.Name]; duplicate {
			t.Fatalf("duplicate area name %q", definition.Name)
		}
		names[definition.Name] = struct{}{}
		byName, ok := AreaDefinitionFor(definition.Name)
		if !ok || byName != definition {
			t.Fatalf("name lookup for %q = %+v, %v", definition.Name, byName, ok)
		}
		if choices[definition.Name] != definition.Description {
			t.Fatalf("choice description for %q does not match registry", definition.Name)
		}
	}
	if _, ok := AreaDefinitionFor(""); ok {
		t.Fatal("empty area unexpectedly resolved")
	}
}

func TestDefinitionListsAreReturnedAsCopies(t *testing.T) {
	states := StateDefinitions()
	areas := AreaDefinitions()
	originalState := StateDefinitions()[0]
	originalArea := AreaDefinitions()[0]
	states[0].Name = "changed"
	areas[0].Name = "changed"
	if StateDefinitions()[0] != originalState {
		t.Fatal("state definitions were mutated through returned slice")
	}
	if AreaDefinitions()[0] != originalArea {
		t.Fatal("area definitions were mutated through returned slice")
	}
}

func TestValidHexColor(t *testing.T) {
	for value, want := range map[string]bool{
		"#c9efd2":  true,
		"#000000":  true,
		"#C9EFD2":  false,
		"#c9e":     false,
		"c9efd2a":  false,
		"#c9efd2a": false,
		"#c9efdg":  false,
		"":         false,
	} {
		if got := validHexColor(value); got != want {
			t.Errorf("validHexColor(%q) = %v, want %v", value, got, want)
		}
	}
}
