package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/groovy-sky/reviewer/internal/weeklyrss"
)

func TestRunCountAndClassificationCacheFlow(t *testing.T) {
	sourceDir := t.TempDir()
	feedDir := filepath.Join(sourceDir, "feeds", "microsoft-azure-updates")
	writeFile(t, filepath.Join(feedDir, "feed.json"), `{"id":"microsoft-azure-updates"}`)

	rev := strings.Repeat("a", 64)
	entryDir := filepath.Join(feedDir, "weeks", "2026-W46", "entry-1")
	writeFile(t, filepath.Join(entryDir, "index.json"), `{"entry_key":"entry-1","current_revision":"`+rev+`"}`)
	writeFile(t, filepath.Join(entryDir, "revisions", rev+".json"), `{
		"title": "Retirement: Legacy API",
		"url": "https://azure.microsoft.com/updates?id=555",
		"published_at": 1794474000,
		"summary": "Legacy API retires on 2027-06-30."
	}`)

	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--count",
		"--source-directory", sourceDir,
		"--month", "2026-11",
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run(--count) exit = %d, stderr = %s", code, stderr.String())
	}
	if strings.TrimSpace(stdout.String()) != "1" {
		t.Fatalf("--count stdout = %q, want 1", stdout.String())
	}

	cachePath := filepath.Join(t.TempDir(), "classifications.json")
	if err := weeklyrss.SaveClassificationCache(
		cachePath,
		"microsoft-azure-updates",
		"2026-11",
		[]weeklyrss.Announcement{
			{
				EntryKey:        "entry-1",
				Title:           "Retirement: Legacy API",
				State:           "Retirement",
				StateConfidence: 0.92,
				Area:            "Integration",
				URL:             "https://azure.microsoft.com/updates?id=555",
				PublishedAt:     1794474000,
				SourceText:      "Legacy API retires on 2027-06-30.",
			},
		},
	); err != nil {
		t.Fatalf("SaveClassificationCache: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": "Legacy API retires on 2027-06-30."}},
			},
		})
	}))
	defer server.Close()

	outPath := filepath.Join(t.TempDir(), "reports", "2026-11.md")
	stdout.Reset()
	stderr.Reset()
	code = run([]string{
		"--month", "2026-11",
		"--branch", "rss/microsoft-azure-updates",
		"--state", "retirement",
		"--classification-input", cachePath,
		"--llm-url", server.URL,
		"--output", outPath,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run(--classification-input) exit = %d, stderr = %s", code, stderr.String())
	}
	written, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", outPath, err)
	}
	want := "Retirement:\n\n* [Legacy API](https://azure.microsoft.com/updates?id=555). Legacy API retires on 2027-06-30.\n"
	if string(written) != want {
		t.Fatalf("written = %q, want %q", string(written), want)
	}
}

func TestRunRejectsInvalidArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--branch", "rss/test"}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing flags exit = %d, want 2", code)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{
		"--source-directory", t.TempDir(),
		"--month", "2026-11",
		"--state", "bogus",
	}, &stdout, &stderr); code != 2 {
		t.Fatalf("invalid state exit = %d, want 2", code)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll(%s): %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", path, err)
	}
}
