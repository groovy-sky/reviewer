package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/groovy-sky/reviewer/internal/sitecontent"
)

func TestRunBuildsEmptySiteContent(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	siteRoot := filepath.Join(root, "site")
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--site-root", siteRoot,
		"--source", "rss/empty=" + source,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("code = %d, stderr = %s", code, stderr.String())
	}
	var report sitecontent.Report
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.UniqueUpdates != 0 || report.TaxonomyPath == "" {
		t.Fatalf("report = %+v", report)
	}
	if _, err := os.Stat(filepath.Join(siteRoot, "data", "taxonomy.json")); err != nil {
		t.Fatal(err)
	}
}

func TestRunRequiresSource(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run(nil, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("code = %d, stderr = %s", code, stderr.String())
	}
}
