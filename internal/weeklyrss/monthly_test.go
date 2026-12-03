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

func TestCollectAnnouncementsForMonthAndRenderFromAnnouncements(t *testing.T) {
	sourceDir := t.TempDir()
	feedDir := filepath.Join(sourceDir, "feeds", "microsoft-azure-updates")
	writeMonthlyJSONFile(t, filepath.Join(feedDir, "feed.json"), `{"id":"microsoft-azure-updates"}`)

	revNov1 := strings.Repeat("a", 64)
	entry1Dir := filepath.Join(feedDir, "weeks", "2026-W45", "entry-1")
	writeMonthlyJSONFile(t, filepath.Join(entry1Dir, "index.json"), `{"entry_key":"entry-1","current_revision":"`+revNov1+`"}`)
	writeMonthlyJSONFile(t, filepath.Join(entry1Dir, "revisions", revNov1+".json"), `{
		"title": "Public Preview: Azure Disks v3",
		"url": "https://azure.microsoft.com/updates?id=201",
		"published_at": 1793880000,
		"summary": "Short summary"
	}`)

	revNov2 := strings.Repeat("b", 64)
	entry2Dir := filepath.Join(feedDir, "weeks", "2026-W47", "entry-2")
	writeMonthlyJSONFile(t, filepath.Join(entry2Dir, "index.json"), `{"entry_key":"entry-2","current_revision":"`+revNov2+`"}`)
	writeMonthlyJSONFile(t, filepath.Join(entry2Dir, "revisions", revNov2+".json"), `{
		"title": "Generally Available: Azure SQL update",
		"url": "https://azure.microsoft.com/updates?id=202",
		"published_at": 1794960000,
		"summary": "GA summary"
	}`)

	revOct := strings.Repeat("c", 64)
	entry3Dir := filepath.Join(feedDir, "weeks", "2026-W44", "entry-3")
	writeMonthlyJSONFile(t, filepath.Join(entry3Dir, "index.json"), `{"entry_key":"entry-3","current_revision":"`+revOct+`"}`)
	writeMonthlyJSONFile(t, filepath.Join(entry3Dir, "revisions", revOct+".json"), `{
		"title": "October item",
		"url": "https://azure.microsoft.com/updates?id=203",
		"published_at": 1793232000,
		"summary": "October summary"
	}`)

	feedID, announcements, err := CollectAnnouncementsForMonth(sourceDir, "2026-11")
	if err != nil {
		t.Fatalf("CollectAnnouncementsForMonth error = %v", err)
	}
	if feedID != "microsoft-azure-updates" {
		t.Fatalf("feedID = %q, want microsoft-azure-updates", feedID)
	}
	if len(announcements) != 2 {
		t.Fatalf("len(announcements) = %d, want 2", len(announcements))
	}

	announcements[0].State = "Preview"
	announcements[0].StateConfidence = 0.9
	announcements[0].Area = "Storage"
	announcements[1].State = "Generally Available"
	announcements[1].StateConfidence = 0.95
	announcements[1].Area = "Databases"

	called := 0
	report, err := RenderMonthlyReportFromAnnouncements(
		feedID,
		"2026-11",
		"rss/microsoft-azure-updates",
		"all",
		announcements,
		func(a Announcement) (string, error) {
			called++
			return "Summarized: " + a.Title, nil
		},
		nil,
	)
	if err != nil {
		t.Fatalf("RenderMonthlyReportFromAnnouncements(all) error = %v", err)
	}
	if called != 2 {
		t.Fatalf("summarize called %d times, want 2", called)
	}
	wantAll := strings.Join([]string{
		"Generally Available:",
		"",
		"* [Azure SQL update](https://azure.microsoft.com/updates?id=202). Summarized: Generally Available: Azure SQL update",
		"",
		"Preview:",
		"",
		"* [Azure Disks v3](https://azure.microsoft.com/updates?id=201). Summarized: Public Preview: Azure Disks v3",
		"",
	}, "\n")
	if report != wantAll {
		t.Fatalf("RenderMonthlyReportFromAnnouncements(all) mismatch:\ngot:\n%s\nwant:\n%s", report, wantAll)
	}

	called = 0
	gaOnly, err := RenderMonthlyReportFromAnnouncements(
		feedID,
		"2026-11",
		"rss/microsoft-azure-updates",
		"ga",
		announcements,
		func(a Announcement) (string, error) {
			called++
			return "GA only summary.", nil
		},
		nil,
	)
	if err != nil {
		t.Fatalf("RenderMonthlyReportFromAnnouncements(ga) error = %v", err)
	}
	if called != 1 {
		t.Fatalf("summarize called %d times for ga filter, want 1", called)
	}
	wantGA := "Generally Available:\n\n* [Azure SQL update](https://azure.microsoft.com/updates?id=202). GA only summary.\n"
	if gaOnly != wantGA {
		t.Fatalf("RenderMonthlyReportFromAnnouncements(ga) = %q, want %q", gaOnly, wantGA)
	}
}

func writeMonthlyJSONFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll(%s): %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", path, err)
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
