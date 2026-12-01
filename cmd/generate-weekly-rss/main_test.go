package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/groovy-sky/reviewer/internal/classify"
	"github.com/groovy-sky/reviewer/internal/weeklyrss"
)

func TestRunPersistsUpdateFilesBeforeRenderingReport(t *testing.T) {
	const branch = "rss/microsoft-azure-updates"
	const week = "2026-W47"
	root := t.TempDir()
	cachePath := filepath.Join(root, "classifications.json")
	announcement := weeklyrss.Announcement{
		EntryKey:        "entry",
		Title:           "Tutorial: Configure a resilient service",
		State:           classify.StateTutorial,
		StateConfidence: 0.82,
		Area:            classify.AreaApplicationPlatforms,
		URL:             "https://example.com/tutorial?id=42",
		PublishedAt: time.Date(
			2026,
			time.November,
			18,
			12,
			0,
			0,
			0,
			time.UTC,
		).Unix(),
		SourceSummary: "Tutorial summary.",
		SourceText:    "Full tutorial source.",
	}
	if err := weeklyrss.SaveClassificationCache(
		cachePath,
		"microsoft-azure-updates",
		week,
		[]weeklyrss.Announcement{announcement},
	); err != nil {
		t.Fatal(err)
	}

	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests++
		content := "A focused tutorial summary."
		if requests == 2 {
			content = "This week includes a practical deployment tutorial."
		}
		_, _ = fmt.Fprintf(
			writer,
			`{"choices":[{"message":{"content":%q}}]}`,
			content,
		)
	}))
	defer server.Close()

	contentDirectory := filepath.Join(root, "content")
	output := filepath.Join(root, "weekly", week+".md")
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--week", week,
		"--classification-input", cachePath,
		"--content-directory", contentDirectory,
		"--branch", branch,
		"--output", output,
		"--llm-url", server.URL,
		"--model", "test-model",
		"--timeout", "5",
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("code = %d\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if requests != 2 {
		t.Fatalf("model requests = %d, want 2", requests)
	}
	documents, err := weeklyrss.LoadUpdateDocuments(contentDirectory, week, branch)
	if err != nil {
		t.Fatal(err)
	}
	if len(documents) != 1 ||
		documents[0].Status != "tutorial" ||
		documents[0].Summary != "A focused tutorial summary." {
		t.Fatalf("documents = %+v", documents)
	}
	report, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(report), "Tutorial:") ||
		!strings.Contains(string(report), documents[0].Title) {
		t.Fatalf("report does not use persisted update:\n%s", report)
	}
}

func TestRunRequiresContentDirectoryForRendering(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--week", "2026-W47",
		"--classification-input", "cache.json",
		"--output", "report.md",
	}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("code = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "--content-directory") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunReviewsLowConfidenceStateBeforeSummary(t *testing.T) {
	const branch = "rss/microsoft-azure-updates"
	const week = "2026-W47"
	root := t.TempDir()
	cachePath := filepath.Join(root, "classifications.json")
	announcement := weeklyrss.Announcement{
		EntryKey:        "entry",
		Title:           "A product guide",
		State:           classify.StatePreview,
		StateConfidence: 0.32,
		Area:            classify.AreaAI,
		URL:             "https://example.com/guide",
		PublishedAt: time.Date(
			2026,
			time.November,
			18,
			12,
			0,
			0,
			0,
			time.UTC,
		).Unix(),
		SourceSummary: "A short source summary.",
		SourceText:    "Full tutorial source.",
	}
	if err := weeklyrss.SaveClassificationCache(
		cachePath,
		"microsoft-azure-updates",
		week,
		[]weeklyrss.Announcement{announcement},
	); err != nil {
		t.Fatal(err)
	}

	requests := 0
	var summaryPrompt string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests++
		var payload struct {
			Messages []weeklyrss.Message `json:"messages"`
		}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		content := "A concise summary."
		switch requests {
		case 1:
			content = `{"state":"Other"}`
		case 2:
			summaryPrompt = payload.Messages[0].Content
		default:
			content = "A weekly introduction."
		}
		_, _ = fmt.Fprintf(
			writer,
			`{"choices":[{"message":{"content":%q}}]}`,
			content,
		)
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--week", week,
		"--classification-input", cachePath,
		"--content-directory", filepath.Join(root, "content"),
		"--branch", branch,
		"--output", filepath.Join(root, "weekly", week+".md"),
		"--llm-url", server.URL,
		"--model", "test-model",
		"--timeout", "5",
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("code = %d\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if requests != 3 {
		t.Fatalf("model requests = %d, want 3", requests)
	}
	if summaryPrompt != weeklyrss.DefaultSummaryPrompt {
		t.Fatalf("summary prompt = %q", summaryPrompt)
	}
	documents, err := weeklyrss.LoadUpdateDocuments(
		filepath.Join(root, "content"),
		week,
		branch,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(documents) != 1 || documents[0].Status != "other" {
		t.Fatalf("documents = %+v", documents)
	}
	if !strings.Contains(stderr.String(), "Laya Preview (0.32) -> Other") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunRejectsInvalidStateReviewThreshold(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--week", "2026-W47",
		"--classification-input", "cache.json",
		"--content-directory", "content",
		"--output", "report.md",
		"--state-review-threshold", "1.1",
	}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "between 0 and 1") {
		t.Fatalf("code = %d, stderr = %q", code, stderr.String())
	}
}

func TestRunCountsAnnouncementsWithoutLoadingModels(t *testing.T) {
	root := t.TempDir()
	createRSSArchive(t, root, "test-feed", []testArchiveEntry{
		{
			key:       "selected",
			revision:  strings.Repeat("a", 64),
			published: time.Date(2026, time.November, 18, 12, 0, 0, 0, time.UTC),
		},
		{
			key:       "previous",
			revision:  strings.Repeat("b", 64),
			published: time.Date(2026, time.November, 10, 12, 0, 0, 0, time.UTC),
		},
	})

	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--count",
		"--source-directory", root,
		"--week", "2026-W47",
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("code = %d, stderr = %s", code, stderr.String())
	}
	if stdout.String() != "1\n" {
		t.Fatalf("stdout = %q, want 1", stdout.String())
	}
}

func TestRunClassifiesEmptyFeedWithoutLaya(t *testing.T) {
	root := t.TempDir()
	createRSSArchive(t, root, "empty-feed", nil)
	output := filepath.Join(t.TempDir(), "classifications.json")

	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--source-directory", root,
		"--week", "2026-W47",
		"--classification-output", output,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("code = %d, stderr = %s", code, stderr.String())
	}
	cache, err := weeklyrss.LoadClassificationCache(output, "2026-W47")
	if err != nil {
		t.Fatal(err)
	}
	if cache.FeedID != "empty-feed" || len(cache.Announcements) != 0 {
		t.Fatalf("cache = %+v", cache)
	}
}

type testArchiveEntry struct {
	key       string
	revision  string
	published time.Time
}

func createRSSArchive(
	t *testing.T,
	root, feedID string,
	entries []testArchiveEntry,
) {
	t.Helper()
	feed := filepath.Join(root, "feeds", feedID)
	if err := os.MkdirAll(filepath.Join(feed, "weeks"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestJSON(t, filepath.Join(feed, "feed.json"), map[string]any{
		"id":  feedID,
		"url": "https://example.com/feed",
	})
	for _, entry := range entries {
		year, week := entry.published.ISOWeek()
		base := filepath.Join(
			feed,
			"weeks",
			fmt.Sprintf("%d-W%02d", year, week),
			entry.key,
		)
		revisions := filepath.Join(base, "revisions")
		if err := os.MkdirAll(revisions, 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestJSON(t, filepath.Join(base, "index.json"), map[string]any{
			"entry_key":        entry.key,
			"current_revision": entry.revision,
		})
		writeTestJSON(t, filepath.Join(revisions, entry.revision+".json"), map[string]any{
			"title":        "Update " + entry.key,
			"url":          "https://example.com/updates/" + entry.key,
			"published_at": entry.published.Unix(),
			"summary":      "Summary for " + entry.key,
		})
	}
}

func writeTestJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
