package sitecontent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/groovy-sky/reviewer/internal/classify"
	"github.com/groovy-sky/reviewer/internal/weeklyrss"
	"gopkg.in/yaml.v3"
)

func TestAssembleMergesDuplicateURLsAndUsesDeterministicWinner(t *testing.T) {
	root := t.TempDir()
	siteRoot := filepath.Join(root, "site")
	shared := weeklyrss.UpdateDocument{
		Title:     "Regional deployment",
		Date:      "2026-11-18T12:00:00Z",
		Status:    "ga",
		Tags:      []string{classify.AreaNetworking, "rss/zeta-feed"},
		Summary:   "Summary from zeta.",
		SourceURL: "https://example.com/updates/regional",
	}
	alpha := shared
	alpha.Tags = []string{classify.AreaNetworking, "rss/alpha-feed"}
	alpha.Summary = "Summary from alpha."
	writeSourceUpdate(t, filepath.Join(root, "zeta"), shared)
	writeSourceUpdate(t, filepath.Join(root, "alpha"), alpha)

	report, err := Assemble(siteRoot, []Source{
		{Branch: "rss/zeta-feed", Directory: filepath.Join(root, "zeta")},
		{Branch: "rss/alpha-feed", Directory: filepath.Join(root, "alpha")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.Sources != 2 ||
		report.InputUpdates != 2 ||
		report.UniqueUpdates != 1 ||
		len(report.Warnings) != 1 {
		t.Fatalf("report = %+v", report)
	}
	warning := report.Warnings[0]
	if warning.Field != "summary" ||
		warning.SelectedBranch != "rss/alpha-feed" ||
		warning.IgnoredBranch != "rss/zeta-feed" {
		t.Fatalf("warning = %+v", warning)
	}

	document := readGeneratedUpdate(t, siteRoot, shared.SourceURL)
	if document.Summary != alpha.Summary {
		t.Fatalf("summary = %q, want %q", document.Summary, alpha.Summary)
	}
	wantTags := []string{classify.AreaNetworking, "alpha-feed", "zeta-feed"}
	if !reflect.DeepEqual(document.Tags, wantTags) {
		t.Fatalf("tags = %v, want %v", document.Tags, wantTags)
	}
	if !reflect.DeepEqual(
		report.UpdatedFeedIDs,
		[]string{"alpha-feed", "zeta-feed"},
	) {
		t.Fatalf("feed IDs = %v", report.UpdatedFeedIDs)
	}

	first := readTree(t, filepath.Join(siteRoot, "content", "updates"))
	taxonomy := readTaxonomy(t, siteRoot)
	if !reflect.DeepEqual(taxonomy.States, classify.StateDefinitions()) ||
		!reflect.DeepEqual(taxonomy.Areas, classify.AreaDefinitions()) {
		t.Fatalf("taxonomy = %+v", taxonomy)
	}
	if _, err := Assemble(siteRoot, []Source{
		{Branch: "rss/alpha-feed", Directory: filepath.Join(root, "alpha")},
		{Branch: "rss/zeta-feed", Directory: filepath.Join(root, "zeta")},
	}); err != nil {
		t.Fatal(err)
	}
	second := readTree(t, filepath.Join(siteRoot, "content", "updates"))
	if !reflect.DeepEqual(first, second) {
		t.Fatal("assembly output depends on source order")
	}
}

func TestAssembleReplacesGeneratedContentAndPreservesOtherSiteFiles(t *testing.T) {
	root := t.TempDir()
	siteRoot := filepath.Join(root, "site")
	kept := filepath.Join(siteRoot, "static", "keep.txt")
	if err := os.MkdirAll(filepath.Dir(kept), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kept, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	updates := filepath.Join(siteRoot, "content", "updates")
	if err := os.MkdirAll(updates, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(updates, strings.Repeat("f", 64)+".md"),
		[]byte("stale"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	emptySource := filepath.Join(root, "empty")
	if err := os.MkdirAll(emptySource, 0o755); err != nil {
		t.Fatal(err)
	}

	report, err := Assemble(siteRoot, []Source{{
		Branch: "rss/empty", Directory: emptySource,
	}})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(updates)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 ||
		entries[0].Name() != "_index.md" ||
		report.UniqueUpdates != 0 {
		t.Fatalf("updates were not cleared: report=%+v entries=%v", report, entries)
	}
	data, err := os.ReadFile(kept)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "keep" {
		t.Fatalf("unrelated site file changed: %q", data)
	}
}

func TestAssembleReportsEveryScalarConflict(t *testing.T) {
	root := t.TempDir()
	alpha := validSiteUpdate()
	alpha.Tags = []string{classify.AreaNetworking, "rss/alpha"}
	alpha.Summary = "Alpha summary."
	zeta := alpha
	zeta.Title = "Different title"
	zeta.Date = "2026-11-19T12:00:00Z"
	zeta.Status = "preview"
	zeta.Tags = []string{classify.AreaSecurity, "rss/zeta"}
	zeta.Summary = "Zeta summary."
	writeSourceUpdate(t, filepath.Join(root, "alpha"), alpha)
	writeSourceUpdate(t, filepath.Join(root, "zeta"), zeta)

	report, err := Assemble(filepath.Join(root, "site"), []Source{
		{Branch: "rss/zeta", Directory: filepath.Join(root, "zeta")},
		{Branch: "rss/alpha", Directory: filepath.Join(root, "alpha")},
	})
	if err != nil {
		t.Fatal(err)
	}
	fields := make([]string, 0, len(report.Warnings))
	for _, warning := range report.Warnings {
		fields = append(fields, warning.Field)
		if warning.SelectedBranch != "rss/alpha" ||
			warning.IgnoredBranch != "rss/zeta" {
			t.Fatalf("warning = %+v", warning)
		}
	}
	want := []string{"area", "date", "status", "summary", "title"}
	sort.Strings(fields)
	if !reflect.DeepEqual(fields, want) {
		t.Fatalf("conflict fields = %v, want %v", fields, want)
	}
}

func TestAssembleRejectsInvalidSourceData(t *testing.T) {
	t.Run("branch", func(t *testing.T) {
		root := t.TempDir()
		_, err := Assemble(filepath.Join(root, "site"), []Source{{
			Branch: "main", Directory: root,
		}})
		if err == nil || !strings.Contains(err.Error(), "rss/<feed-id>") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("duplicate branch", func(t *testing.T) {
		root := t.TempDir()
		_, err := Assemble(filepath.Join(root, "site"), []Source{
			{Branch: "rss/feed", Directory: root},
			{Branch: "rss/feed", Directory: root},
		})
		if err == nil || !strings.Contains(err.Error(), "provided more than once") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("wrong hash", func(t *testing.T) {
		root := t.TempDir()
		source := filepath.Join(root, "source")
		document := validSiteUpdate()
		writeUpdateFile(t, source, strings.Repeat("a", 64)+".md", document)
		_, err := Assemble(filepath.Join(root, "site"), []Source{{
			Branch: document.Tags[1], Directory: source,
		}})
		if err == nil || !strings.Contains(err.Error(), "does not match source URL hash") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("unknown status", func(t *testing.T) {
		root := t.TempDir()
		source := filepath.Join(root, "source")
		document := validSiteUpdate()
		document.Status = "unknown"
		filename, err := weeklyrss.UpdateFilename(document.SourceURL)
		if err != nil {
			t.Fatal(err)
		}
		writeUpdateFile(t, source, filename, document)
		_, err = Assemble(filepath.Join(root, "site"), []Source{{
			Branch: document.Tags[1], Directory: source,
		}})
		if err == nil || !strings.Contains(err.Error(), `status "unknown" is unsupported`) {
			t.Fatalf("error = %v", err)
		}
	})
}

func validSiteUpdate() weeklyrss.UpdateDocument {
	return weeklyrss.UpdateDocument{
		Title:     "Regional deployment",
		Date:      "2026-11-18T12:00:00Z",
		Status:    "ga",
		Tags:      []string{classify.AreaNetworking, "rss/feed"},
		Summary:   "Deploy closer to customers.",
		SourceURL: "https://example.com/updates/regional",
	}
}

func writeSourceUpdate(t *testing.T, source string, document weeklyrss.UpdateDocument) {
	t.Helper()
	filename, err := weeklyrss.UpdateFilename(document.SourceURL)
	if err != nil {
		t.Fatal(err)
	}
	writeUpdateFile(t, source, filename, document)
}

func writeUpdateFile(
	t *testing.T,
	source, filename string,
	document weeklyrss.UpdateDocument,
) {
	t.Helper()
	root := filepath.Join(source, "content", "updates")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := yaml.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	data = append(append([]byte("---\n"), data...), []byte("---\n")...)
	if err := os.WriteFile(filepath.Join(root, filename), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readGeneratedUpdate(
	t *testing.T,
	siteRoot, sourceURL string,
) weeklyrss.UpdateDocument {
	t.Helper()
	filename, err := weeklyrss.UpdateFilename(sourceURL)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(siteRoot, "content", "updates", filename))
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.SplitN(string(data), "---\n", 3)
	if len(parts) != 3 {
		t.Fatalf("invalid front matter: %q", data)
	}
	var document weeklyrss.UpdateDocument
	if err := yaml.Unmarshal([]byte(parts[1]), &document); err != nil {
		t.Fatal(err)
	}
	return document
}

func readTaxonomy(t *testing.T, siteRoot string) Taxonomy {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(siteRoot, "data", "taxonomy.json"))
	if err != nil {
		t.Fatal(err)
	}
	var taxonomy Taxonomy
	if err := json.Unmarshal(data, &taxonomy); err != nil {
		t.Fatal(err)
	}
	return taxonomy
}

func readTree(t *testing.T, root string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	result := make(map[string]string, len(names))
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		result[name] = string(data)
	}
	return result
}
