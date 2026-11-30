package weeklyrss

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/groovy-sky/reviewer/internal/classify"
)

func TestUpdateFilenameUsesNormalizedSourceURL(t *testing.T) {
	filename, err := UpdateFilename("HTTPS://Example.COM/news?id=42#section")
	if err != nil {
		t.Fatal(err)
	}
	normalized, err := NormalizeSourceURL("https://example.com/news?id=42")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(normalized))
	expected := hex.EncodeToString(sum[:]) + ".md"
	if filename != expected {
		t.Fatalf("filename = %q, want %q", filename, expected)
	}
	withoutFragment, err := UpdateFilename("https://example.com/news?id=42")
	if err != nil {
		t.Fatal(err)
	}
	if filename != withoutFragment {
		t.Fatalf("fragment changed filename: %q != %q", filename, withoutFragment)
	}
}

func TestPersistUpdateDocumentsWritesHugoFrontMatter(t *testing.T) {
	contentDirectory := filepath.Join(t.TempDir(), "content")
	announcement := Announcement{
		EntryKey: "entry",
		Title:    `Tutorial: Deploy "resilient" services`,
		State:    classify.StateTutorial,
		Area:     classify.AreaApplicationPlatforms,
		URL:      "HTTPS://Example.COM/tutorial?id=42#steps",
		PublishedAt: time.Date(
			2026,
			time.November,
			18,
			12,
			34,
			56,
			0,
			time.UTC,
		).Unix(),
		SourceText: "Source text.",
	}
	const summary = `Explain the key configuration: quoted values, "examples", and required validation.`
	if err := PersistUpdateDocuments(
		contentDirectory,
		"2026-W47",
		"rss/microsoft-azure-updates",
		[]Announcement{announcement},
		func(Announcement) (string, error) { return summary, nil },
		nil,
	); err != nil {
		t.Fatal(err)
	}

	filename, err := UpdateFilename("https://example.com/tutorial?id=42")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(contentDirectory, updateDirectoryName, filename)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, expected := range []string{
		"---\n",
		"title:",
		"date: \"2026-11-18T12:34:56Z\"",
		"status: tutorial",
		"- Application Platforms",
		"- rss/microsoft-azure-updates",
		"summary:",
		"source_url: https://example.com/tutorial?id=42",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("front matter does not contain %q:\n%s", expected, text)
		}
	}

	documents, err := LoadUpdateDocuments(
		contentDirectory,
		"2026-W47",
		"rss/microsoft-azure-updates",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(documents) != 1 {
		t.Fatalf("documents = %+v", documents)
	}
	document := documents[0]
	if document.Title != announcement.Title ||
		document.Date != "2026-11-18T12:34:56Z" ||
		document.Status != "tutorial" ||
		document.Summary != summary ||
		document.SourceURL != "https://example.com/tutorial?id=42" ||
		strings.Join(document.Tags, "|") !=
			"Application Platforms|rss/microsoft-azure-updates" {
		t.Fatalf("document = %+v", document)
	}
}

func TestPersistUpdateDocumentsDeduplicatesByNormalizedURL(t *testing.T) {
	contentDirectory := filepath.Join(t.TempDir(), "content")
	published := time.Date(2026, time.November, 18, 12, 0, 0, 0, time.UTC).Unix()
	announcements := []Announcement{
		{
			EntryKey: "z-older", Title: "Older", State: classify.StateOther, Area: classify.AreaAI,
			URL: "https://example.com/update#old", PublishedAt: published - 60,
		},
		{
			EntryKey: "a-newer", Title: "Newer", State: classify.StateTutorial, Area: classify.AreaSecurity,
			URL: "HTTPS://EXAMPLE.COM/update#new", PublishedAt: published,
		},
	}
	summarized := 0
	if err := PersistUpdateDocuments(
		contentDirectory,
		"2026-W47",
		"rss/feed",
		announcements,
		func(announcement Announcement) (string, error) {
			summarized++
			return announcement.Title + " summary.", nil
		},
		nil,
	); err != nil {
		t.Fatal(err)
	}
	if summarized != 1 {
		t.Fatalf("summarized %d announcements, want 1", summarized)
	}
	documents, err := LoadUpdateDocuments(contentDirectory, "2026-W47", "rss/feed")
	if err != nil {
		t.Fatal(err)
	}
	if len(documents) != 1 ||
		documents[0].Title != "Newer" ||
		documents[0].Status != "tutorial" ||
		documents[0].Tags[0] != classify.AreaSecurity {
		t.Fatalf("documents = %+v", documents)
	}
}

func TestStatusRoutingUsesStateRegistry(t *testing.T) {
	for _, definition := range classify.StateDefinitions() {
		status, err := statusForState(definition.Name)
		if err != nil {
			t.Fatal(err)
		}
		if status != definition.Slug {
			t.Fatalf("statusForState(%q) = %q, want %q", definition.Name, status, definition.Slug)
		}
		heading, ok := classify.StateDefinitionForSlug(status)
		if !ok || heading.Heading != definition.Heading {
			t.Fatalf("slug %q did not resolve to %+v", status, definition)
		}
	}
	if _, err := statusForState(""); err == nil {
		t.Fatal("empty state unexpectedly resolved")
	}
}

func TestPersistUpdateDocumentsSynchronizesOnlySelectedWeek(t *testing.T) {
	contentDirectory := filepath.Join(t.TempDir(), "content")
	branch := "rss/feed"
	publish := func(week string, announcements []Announcement) {
		t.Helper()
		if err := PersistUpdateDocuments(
			contentDirectory,
			week,
			branch,
			announcements,
			func(announcement Announcement) (string, error) {
				return announcement.EntryKey + " summary.", nil
			},
			nil,
		); err != nil {
			t.Fatal(err)
		}
	}
	first := updateAnnouncement(
		"first",
		"https://example.com/first",
		time.Date(2026, time.November, 16, 12, 0, 0, 0, time.UTC),
	)
	second := updateAnnouncement(
		"second",
		"https://example.com/second",
		time.Date(2026, time.November, 17, 12, 0, 0, 0, time.UTC),
	)
	previous := updateAnnouncement(
		"previous",
		"https://example.com/previous",
		time.Date(2026, time.November, 10, 12, 0, 0, 0, time.UTC),
	)

	publish("2026-W46", []Announcement{previous})
	publish("2026-W47", []Announcement{first, second})
	publish("2026-W47", []Announcement{second})

	current, err := LoadUpdateDocuments(contentDirectory, "2026-W47", branch)
	if err != nil {
		t.Fatal(err)
	}
	if len(current) != 1 || current[0].SourceURL != second.URL {
		t.Fatalf("current week documents = %+v", current)
	}
	older, err := LoadUpdateDocuments(contentDirectory, "2026-W46", branch)
	if err != nil {
		t.Fatal(err)
	}
	if len(older) != 1 || older[0].SourceURL != previous.URL {
		t.Fatalf("previous week documents = %+v", older)
	}

	publish("2026-W47", nil)
	current, err = LoadUpdateDocuments(contentDirectory, "2026-W47", branch)
	if err != nil {
		t.Fatal(err)
	}
	if len(current) != 0 {
		t.Fatalf("empty rerun retained documents: %+v", current)
	}
}

func TestPersistUpdateDocumentsRejectsWrongWeek(t *testing.T) {
	announcement := updateAnnouncement(
		"entry",
		"https://example.com/entry",
		time.Date(2026, time.November, 25, 12, 0, 0, 0, time.UTC),
	)
	err := PersistUpdateDocuments(
		filepath.Join(t.TempDir(), "content"),
		"2026-W47",
		"rss/feed",
		[]Announcement{announcement},
		func(Announcement) (string, error) {
			t.Fatal("announcement should be rejected before summarization")
			return "", nil
		},
		nil,
	)
	if err == nil || !strings.Contains(err.Error(), "was not published in ISO week") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoadUpdateDocumentsRejectsMalformedFrontMatter(t *testing.T) {
	contentDirectory := t.TempDir()
	branch := "rss/feed"
	sourceURL := "https://example.com/update"
	filename, err := UpdateFilename(sourceURL)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(contentDirectory, updateDirectoryName)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	data := `---
title: Update
date: "2026-11-18T12:00:00Z"
status: other
tags:
  - Other
  - rss/feed
summary: Summary.
source_url: https://example.com/update
unexpected: rejected
---
`
	if err := os.WriteFile(filepath.Join(root, filename), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = LoadUpdateDocuments(contentDirectory, "2026-W47", branch)
	if err == nil || !strings.Contains(err.Error(), "field unexpected") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoadUpdateDocumentsRejectsWrongURLHash(t *testing.T) {
	contentDirectory := t.TempDir()
	branch := "rss/feed"
	root := filepath.Join(contentDirectory, updateDirectoryName)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	data := `---
title: Update
date: "2026-11-18T12:00:00Z"
status: other
tags:
  - Other
  - rss/feed
summary: Summary.
source_url: https://example.com/update
---
`
	path := filepath.Join(root, strings.Repeat("a", 64)+".md")
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadUpdateDocuments(contentDirectory, "2026-W47", branch)
	if err == nil || !strings.Contains(err.Error(), "does not match source URL hash") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoadAllUpdateDocumentsRejectsUnsupportedPath(t *testing.T) {
	contentDirectory := t.TempDir()
	root := filepath.Join(contentDirectory, updateDirectoryName)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "_index.md"),
		[]byte("unexpected"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	_, err := LoadAllUpdateDocuments(contentDirectory, "rss/feed")
	if err == nil || !strings.Contains(err.Error(), "SHA-256 Markdown filename") {
		t.Fatalf("error = %v", err)
	}
}

func updateAnnouncement(entryKey, sourceURL string, published time.Time) Announcement {
	return Announcement{
		EntryKey:    entryKey,
		Title:       entryKey,
		State:       classify.StateOther,
		Area:        classify.AreaOther,
		URL:         sourceURL,
		PublishedAt: published.Unix(),
		SourceText:  entryKey + " source.",
	}
}
