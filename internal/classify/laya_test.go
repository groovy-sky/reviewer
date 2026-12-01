package classify

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLayaClassifyUsesFixedStatesAndStableInput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test executable is a shell script")
	}
	dir := t.TempDir()
	arguments := filepath.Join(dir, "arguments")
	executable := filepath.Join(dir, "laya")
	script := `#!/bin/sh
printf '%s\n' "$@" >> "$LAYA_TEST_ARGUMENTS"
if [ "$1" = "--raw" ]; then
  printf 'Networking\n'
else
  printf '{"choice":"Preview","probabilities":{"Preview":0.73}}\n'
fi
`
	if err := os.WriteFile(executable, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LAYA_TEST_ARGUMENTS", arguments)

	classifier, err := NewLaya(executable)
	if err != nil {
		t.Fatal(err)
	}
	entry := Entry{
		Title:   "Private Preview: Example",
		Summary: "  A newly   available private preview. ",
	}
	result, err := classifier.Classify(context.Background(), entry)
	if err != nil {
		t.Fatal(err)
	}
	if result.State != StatePreview || result.StateConfidence != 0.73 ||
		result.Area != AreaNetworking ||
		result.InputSHA256 != InputHash(Input(entry)) {
		t.Fatalf("result = %+v", result)
	}
	args, err := os.ReadFile(arguments)
	if err != nil {
		t.Fatal(err)
	}
	wantArgs := choicesJSON + "\n" + Input(entry) + "\n" +
		"--raw\n" + areaChoicesJSON + "\n" + Input(entry) + "\n"
	if string(args) != wantArgs {
		t.Fatalf("arguments = %q", args)
	}
	for _, definition := range StateDefinitions() {
		if !strings.Contains(choicesJSON, definition.Name) {
			t.Fatalf("choices do not contain %q: %s", definition.Name, choicesJSON)
		}
	}
	var areas map[string]string
	if err := json.Unmarshal([]byte(areaChoicesJSON), &areas); err != nil {
		t.Fatal(err)
	}
	definitions := AreaDefinitions()
	if len(areas) != len(definitions) {
		t.Fatalf("area choices count = %d, want %d: %s", len(areas), len(definitions), areaChoicesJSON)
	}
	for _, definition := range definitions {
		if areas[definition.Name] != definition.Description {
			t.Fatalf("area choices do not contain definition %+v: %s", definition, areaChoicesJSON)
		}
	}
}

func TestLayaClassifyRejectsUnexpectedOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test executable is a shell script")
	}

	executable := filepath.Join(t.TempDir(), "laya")
	if err := os.WriteFile(
		executable,
		[]byte("#!/bin/sh\nprintf '{\"choice\":\"Launched\",\"probabilities\":{\"Launched\":0.9}}\\n'\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	classifier, err := NewLaya(executable)
	if err != nil {
		t.Fatal(err)
	}
	_, err = classifier.Classify(context.Background(), Entry{Title: "An update"})
	if err == nil || !strings.Contains(err.Error(), "invalid state") {
		t.Fatalf("error = %v", err)
	}
}

func TestLayaClassifyRejectsInvalidStateConfidence(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test executable is a shell script")
	}
	for name, output := range map[string]string{
		"missing": `{"choice":"Preview","probabilities":{}}`,
		"zero":    `{"choice":"Preview","probabilities":{"Preview":0}}`,
		"invalid": `{"choice":"Preview","probabilities":{"Preview":1.1}}`,
	} {
		t.Run(name, func(t *testing.T) {
			executable := filepath.Join(t.TempDir(), "laya")
			if err := os.WriteFile(
				executable,
				[]byte("#!/bin/sh\nprintf '%s\\n' '"+output+"'\n"),
				0o755,
			); err != nil {
				t.Fatal(err)
			}
			classifier, err := NewLaya(executable)
			if err != nil {
				t.Fatal(err)
			}
			_, err = classifier.Classify(context.Background(), Entry{Title: "An update"})
			if err == nil || !strings.Contains(err.Error(), "invalid confidence") {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestLayaClassifyRejectsUnexpectedArea(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test executable is a shell script")
	}
	executable := filepath.Join(t.TempDir(), "laya")
	script := `#!/bin/sh
if [ "$1" = "--raw" ]; then
  printf 'Unknown Area\n'
else
  printf '{"choice":"Preview","probabilities":{"Preview":0.73}}\n'
fi
`
	if err := os.WriteFile(executable, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	classifier, err := NewLaya(executable)
	if err != nil {
		t.Fatal(err)
	}
	_, err = classifier.Classify(context.Background(), Entry{Title: "An update"})
	if err == nil || !strings.Contains(err.Error(), "invalid area") {
		t.Fatalf("error = %v", err)
	}
}
