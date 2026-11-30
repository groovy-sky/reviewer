package main

import (
	"bytes"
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
		EntryKey: "entry",
		Title:    "Tutorial: Configure a resilient service",
		State:    weeklyrss.StateTutorial,
		Area:     classify.AreaApplicationPlatforms,
		URL:      "https://example.com/tutorial?id=42",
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
