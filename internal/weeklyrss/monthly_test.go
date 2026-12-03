package weeklyrss

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseMonth(t *testing.T) {
	year, month, err := ParseMonth("2026-11")
	if err != nil {
		t.Fatalf("ParseMonth returned unexpected error: %v", err)
	}
	if year != 2026 || month != time.November {
		t.Fatalf("got (%d, %v), want (2026, November)", year, month)
	}

	for _, invalid := range []string{"", "2026-00", "2026-13", "2026-1", "26-11", "2026/11"} {
		if _, _, err := ParseMonth(invalid); err == nil {
			t.Errorf("ParseMonth(%q) succeeded, want error", invalid)
		}
	}
}

func TestResolveStateFilter(t *testing.T) {
	cases := map[string]string{
		"":                    "",
		"all":                 "",
		"ALL":                 "",
		"ga":                  "ga",
		"Generally Available": "ga",
		"preview":             "preview",
		"Retirement":          "retirement",
		"tutorial":            "tutorial",
		"other":               "other",
	}
	for input, want := range cases {
		got, err := ResolveStateFilter(input)
		if err != nil {
			t.Fatalf("ResolveStateFilter(%q) error = %v", input, err)
		}
		if got != want {
			t.Errorf("ResolveStateFilter(%q) = %q, want %q", input, got, want)
		}
	}
	if _, err := ResolveStateFilter("unknown"); err == nil {
		t.Fatal("ResolveStateFilter(\"unknown\") succeeded, want error")
	}
}

func TestRenderMonthlyReportFiltersByMonthAndState(t *testing.T) {
	contentDir := t.TempDir()
	branch := "rss/microsoft-azure-updates"
	writeTestMonthlyUpdate(t, contentDir, branch, UpdateDocument{
		Title:     "Azure SQL feature GA",
		Date:      "2026-11-18T10:00:00Z",
		Status:    "ga",
		Tags:      []string{"Databases", branch},
		Summary:   "The Azure SQL feature is now generally available.",
		SourceURL: "https://azure.microsoft.com/updates?id=100",
	})
	writeTestMonthlyUpdate(t, contentDir, branch, UpdateDocument{
		Title:     "AKS preview capability",
		Date:      "2026-11-05T08:30:00Z",
		Status:    "preview",
		Tags:      []string{"Application Platforms", branch},
		Summary:   "AKS introduces a new preview capability.",
		SourceURL: "https://azure.microsoft.com/updates?id=101",
	})
	writeTestMonthlyUpdate(t, contentDir, branch, UpdateDocument{
		Title:     "October announcement",
		Date:      "2026-10-29T12:00:00Z",
		Status:    "ga",
		Tags:      []string{"Compute", branch},
		Summary:   "Published in October, should be excluded.",
		SourceURL: "https://azure.microsoft.com/updates?id=102",
	})

	fullReport, err := RenderMonthlyReport(contentDir, "2026-11", branch, "all")
	if err != nil {
		t.Fatalf("RenderMonthlyReport(all) error = %v", err)
	}
	wantFull := strings.Join([]string{
		"Generally Available:",
		"",
		"* [Azure SQL feature GA](https://azure.microsoft.com/updates?id=100). The Azure SQL feature is now generally available.",
		"",
		"Preview:",
		"",
		"* [AKS preview capability](https://azure.microsoft.com/updates?id=101). AKS introduces a new preview capability.",
		"",
	}, "\n")
	if fullReport != wantFull {
		t.Fatalf("RenderMonthlyReport(all) mismatch:\ngot:\n%s\nwant:\n%s", fullReport, wantFull)
	}

	previewReport, err := RenderMonthlyReport(contentDir, "2026-11", branch, "preview")
	if err != nil {
		t.Fatalf("RenderMonthlyReport(preview) error = %v", err)
	}
	wantPreview := strings.Join([]string{
		"Preview:",
		"",
		"* [AKS preview capability](https://azure.microsoft.com/updates?id=101). AKS introduces a new preview capability.",
		"",
	}, "\n")
	if previewReport != wantPreview {
		t.Fatalf("RenderMonthlyReport(preview) mismatch:\ngot:\n%s\nwant:\n%s", previewReport, wantPreview)
	}

	emptyReport, err := RenderMonthlyReport(contentDir, "2026-11", branch, "retirement")
	if err != nil {
		t.Fatalf("RenderMonthlyReport(retirement) error = %v", err)
	}
	wantEmpty := "No Retirement updates found for rss/microsoft-azure-updates in 2026-11.\n"
	if emptyReport != wantEmpty {
		t.Fatalf("RenderMonthlyReport(retirement) = %q, want %q", emptyReport, wantEmpty)
	}
}

func writeTestMonthlyUpdate(t *testing.T, contentDir, branch string, doc UpdateDocument) {
	t.Helper()
	filename, err := UpdateFilename(doc.SourceURL)
	if err != nil {
		t.Fatalf("UpdateFilename(%q): %v", doc.SourceURL, err)
	}
	doc.filename = filename
	data, err := encodeUpdateDocument(doc)
	if err != nil {
		t.Fatalf("encodeUpdateDocument: %v", err)
	}
	dir := filepath.Join(contentDir, updateDirectoryName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, filename), data, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}
