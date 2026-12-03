package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/groovy-sky/reviewer/internal/weeklyrss"
)

func TestRunOutputsMonthlyReportToStdoutAndFile(t *testing.T) {
	contentDir := t.TempDir()
	branch := "rss/microsoft-azure-updates"
	sourceURL := "https://azure.microsoft.com/updates?id=555"
	filename, err := weeklyrss.UpdateFilename(sourceURL)
	if err != nil {
		t.Fatalf("UpdateFilename: %v", err)
	}
	updatesDir := filepath.Join(contentDir, "updates")
	if err := os.MkdirAll(updatesDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	doc := strings.Join([]string{
		"---",
		"title: Retirement notice for legacy API",
		`date: "2026-11-12T09:00:00Z"`,
		"status: retirement",
		"tags:",
		"  - Integration",
		"  - " + branch,
		"summary: Legacy API retires on 2027-06-30.",
		"source_url: " + sourceURL,
		"---",
		"",
	}, "\n")
	if err := os.WriteFile(filepath.Join(updatesDir, filename), []byte(doc), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--content-directory", contentDir,
		"--branch", branch,
		"--month", "2026-11",
		"--state", "retirement",
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run() exit = %d, stderr = %s", code, stderr.String())
	}
	want := "Retirement:\n\n* [Retirement notice for legacy API](https://azure.microsoft.com/updates?id=555). Legacy API retires on 2027-06-30.\n"
	if stdout.String() != want {
		t.Fatalf("stdout = %q, want %q", stdout.String(), want)
	}

	outPath := filepath.Join(t.TempDir(), "reports", "2026-11.md")
	stdout.Reset()
	stderr.Reset()
	code = run([]string{
		"--content-directory", contentDir,
		"--branch", branch,
		"--month", "2026-11",
		"--output", outPath,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run(--output) exit = %d, stderr = %s", code, stderr.String())
	}
	written, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", outPath, err)
	}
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
		"--content-directory", t.TempDir(),
		"--branch", "rss/test",
		"--month", "2026-11",
		"--state", "bogus",
	}, &stdout, &stderr); code != 2 {
		t.Fatalf("invalid state exit = %d, want 2", code)
	}
}
