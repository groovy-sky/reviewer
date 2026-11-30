package sitecontent

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/groovy-sky/reviewer/internal/classify"
	"github.com/groovy-sky/reviewer/internal/weeklyrss"
	"gopkg.in/yaml.v3"
)

type Source struct {
	Branch    string `json:"branch"`
	Directory string `json:"directory"`
}

type ConflictWarning struct {
	Filename       string `json:"filename"`
	Field          string `json:"field"`
	SelectedBranch string `json:"selected_branch"`
	SelectedValue  string `json:"selected_value"`
	IgnoredBranch  string `json:"ignored_branch"`
	IgnoredValue   string `json:"ignored_value"`
}

type Report struct {
	Sources        int               `json:"sources"`
	InputUpdates   int               `json:"input_updates"`
	UniqueUpdates  int               `json:"unique_updates"`
	Warnings       []ConflictWarning `json:"warnings"`
	ContentDir     string            `json:"content_directory"`
	TaxonomyPath   string            `json:"taxonomy_path"`
	UpdatedFeedIDs []string          `json:"updated_feed_ids"`
}

type Taxonomy struct {
	States []classify.StateDefinition `json:"states"`
	Areas  []classify.AreaDefinition  `json:"areas"`
}

type siteUpdateDocument struct {
	weeklyrss.UpdateDocument `yaml:",inline"`
	Build                    struct {
		Render string `yaml:"render"`
		List   string `yaml:"list"`
	} `yaml:"build"`
}

type mergedUpdate struct {
	document       weeklyrss.UpdateDocument
	selectedBranch string
	branches       map[string]struct{}
}

func Assemble(siteRoot string, sources []Source) (Report, error) {
	siteRoot = filepath.Clean(strings.TrimSpace(siteRoot))
	if siteRoot == "" || siteRoot == "." {
		return Report{}, errors.New("site root is required")
	}
	if len(sources) == 0 {
		return Report{}, errors.New("at least one update source is required")
	}
	normalized, err := normalizeSources(sources)
	if err != nil {
		return Report{}, err
	}

	merged := make(map[string]*mergedUpdate)
	usedFeedIDs := make(map[string]struct{})
	inputUpdates := 0
	warnings := make([]ConflictWarning, 0)
	for _, source := range normalized {
		contentDirectory := filepath.Join(source.Directory, "content")
		documents, err := weeklyrss.LoadAllUpdateDocuments(contentDirectory, source.Branch)
		if err != nil {
			return Report{}, fmt.Errorf("load %s: %w", source.Branch, err)
		}
		feedID := strings.TrimPrefix(source.Branch, "rss/")
		for _, document := range documents {
			filename, err := weeklyrss.UpdateFilename(document.SourceURL)
			if err != nil {
				return Report{}, fmt.Errorf("identify %s update %s: %w", source.Branch, document.Title, err)
			}
			inputUpdates++
			existing, found := merged[filename]
			if !found {
				merged[filename] = &mergedUpdate{
					document:       document,
					selectedBranch: source.Branch,
					branches:       map[string]struct{}{feedID: {}},
				}
				usedFeedIDs[feedID] = struct{}{}
				continue
			}
			existing.branches[feedID] = struct{}{}
			usedFeedIDs[feedID] = struct{}{}
			warnings = append(warnings, compareDocuments(
				filename,
				existing.selectedBranch,
				existing.document,
				source.Branch,
				document,
			)...)
		}
	}

	updateContent := make(map[string][]byte, len(merged))
	for filename, update := range merged {
		document := update.document
		tags := make([]string, 0, 1+len(update.branches))
		tags = append(tags, document.Tags[0])
		feedIDs := make([]string, 0, len(update.branches))
		for feedID := range update.branches {
			feedIDs = append(feedIDs, feedID)
		}
		sort.Strings(feedIDs)
		tags = append(tags, feedIDs...)
		document.Tags = tags
		siteDocument := siteUpdateDocument{UpdateDocument: document}
		siteDocument.Build.Render = "never"
		siteDocument.Build.List = "always"
		data, err := encodeFrontMatter(siteDocument)
		if err != nil {
			return Report{}, fmt.Errorf("encode %s: %w", filename, err)
		}
		updateContent[filename] = data
	}

	feedIDs := make([]string, 0, len(usedFeedIDs))
	for feedID := range usedFeedIDs {
		feedIDs = append(feedIDs, feedID)
	}
	sort.Strings(feedIDs)
	taxonomyData, err := json.MarshalIndent(Taxonomy{
		States: classify.StateDefinitions(),
		Areas:  classify.AreaDefinitions(),
	}, "", "  ")
	if err != nil {
		return Report{}, fmt.Errorf("encode taxonomy: %w", err)
	}
	taxonomyData = append(taxonomyData, '\n')

	generatedContent := make(map[string][]byte, len(updateContent)+1)
	for filename, data := range updateContent {
		generatedContent[filename] = data
	}
	generatedContent["_index.md"] = []byte(`---
title: Updates
build:
  render: never
  list: always
---
`)

	contentDirectory := filepath.Join(siteRoot, "content", "updates")
	dataDirectory := filepath.Join(siteRoot, "data")
	taxonomyPath := filepath.Join(dataDirectory, "taxonomy.json")
	if err := replaceGeneratedDirectory(contentDirectory, generatedContent); err != nil {
		return Report{}, err
	}
	if err := replaceGeneratedFile(taxonomyPath, taxonomyData); err != nil {
		return Report{}, err
	}

	sort.Slice(warnings, func(left, right int) bool {
		switch {
		case warnings[left].Filename != warnings[right].Filename:
			return warnings[left].Filename < warnings[right].Filename
		case warnings[left].Field != warnings[right].Field:
			return warnings[left].Field < warnings[right].Field
		default:
			return warnings[left].IgnoredBranch < warnings[right].IgnoredBranch
		}
	})
	return Report{
		Sources:        len(normalized),
		InputUpdates:   inputUpdates,
		UniqueUpdates:  len(updateContent),
		Warnings:       warnings,
		ContentDir:     contentDirectory,
		TaxonomyPath:   taxonomyPath,
		UpdatedFeedIDs: feedIDs,
	}, nil
}

func normalizeSources(sources []Source) ([]Source, error) {
	normalized := append([]Source(nil), sources...)
	seen := make(map[string]struct{}, len(normalized))
	for index := range normalized {
		source := &normalized[index]
		rawDirectory := strings.TrimSpace(source.Directory)
		source.Branch = strings.TrimSpace(source.Branch)
		source.Directory = filepath.Clean(rawDirectory)
		if !strings.HasPrefix(source.Branch, "rss/") ||
			strings.TrimSpace(strings.TrimPrefix(source.Branch, "rss/")) == "" {
			return nil, fmt.Errorf("source branch %q must use rss/<feed-id>", source.Branch)
		}
		if strings.ContainsAny(source.Branch, " \t\r\n") {
			return nil, fmt.Errorf("source branch %q contains whitespace", source.Branch)
		}
		if rawDirectory == "" {
			return nil, fmt.Errorf("source directory is required for %s", source.Branch)
		}
		info, err := os.Lstat(source.Directory)
		if err != nil {
			return nil, fmt.Errorf("inspect source directory for %s: %w", source.Branch, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return nil, fmt.Errorf("source directory %s for %s must be a directory", source.Directory, source.Branch)
		}
		if _, duplicate := seen[source.Branch]; duplicate {
			return nil, fmt.Errorf("source branch %s was provided more than once", source.Branch)
		}
		seen[source.Branch] = struct{}{}
	}
	sort.Slice(normalized, func(left, right int) bool {
		return normalized[left].Branch < normalized[right].Branch
	})
	return normalized, nil
}

func compareDocuments(
	filename, selectedBranch string,
	selected weeklyrss.UpdateDocument,
	ignoredBranch string,
	ignored weeklyrss.UpdateDocument,
) []ConflictWarning {
	fields := []struct {
		name     string
		selected string
		ignored  string
	}{
		{"title", selected.Title, ignored.Title},
		{"date", selected.Date, ignored.Date},
		{"status", selected.Status, ignored.Status},
		{"area", selected.Tags[0], ignored.Tags[0]},
		{"summary", selected.Summary, ignored.Summary},
		{"source_url", selected.SourceURL, ignored.SourceURL},
	}
	warnings := make([]ConflictWarning, 0)
	for _, field := range fields {
		if field.selected == field.ignored {
			continue
		}
		warnings = append(warnings, ConflictWarning{
			Filename:       filename,
			Field:          field.name,
			SelectedBranch: selectedBranch,
			SelectedValue:  field.selected,
			IgnoredBranch:  ignoredBranch,
			IgnoredValue:   field.ignored,
		})
	}
	return warnings
}

func encodeFrontMatter(document any) ([]byte, error) {
	var frontMatter bytes.Buffer
	encoder := yaml.NewEncoder(&frontMatter)
	encoder.SetIndent(2)
	if err := encoder.Encode(document); err != nil {
		return nil, err
	}
	if err := encoder.Close(); err != nil {
		return nil, err
	}
	return append(
		append([]byte("---\n"), frontMatter.Bytes()...),
		[]byte("---\n")...,
	), nil
}

func replaceGeneratedDirectory(directory string, files map[string][]byte) error {
	parent := filepath.Dir(directory)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("create generated parent %s: %w", parent, err)
	}
	if info, err := os.Lstat(directory); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("generated update path %s must be a directory", directory)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect generated update path %s: %w", directory, err)
	}
	temporary, err := os.MkdirTemp(parent, ".updates-*")
	if err != nil {
		return fmt.Errorf("create temporary update directory: %w", err)
	}
	removeTemporary := true
	defer func() {
		if removeTemporary {
			_ = os.RemoveAll(temporary)
		}
	}()
	for filename, data := range files {
		path := filepath.Join(temporary, filename)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return fmt.Errorf("write generated update %s: %w", filename, err)
		}
	}
	if err := os.RemoveAll(directory); err != nil {
		return fmt.Errorf("remove previous generated updates: %w", err)
	}
	if err := os.Rename(temporary, directory); err != nil {
		return fmt.Errorf("replace generated updates: %w", err)
	}
	removeTemporary = false
	return nil
}

func replaceGeneratedFile(path string, data []byte) error {
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("create generated parent %s: %w", parent, err)
	}
	temporary, err := os.CreateTemp(parent, "."+filepath.Base(path)+"-*")
	if err != nil {
		return fmt.Errorf("create temporary %s: %w", path, err)
	}
	temporaryName := temporary.Name()
	removeTemporary := true
	defer func() {
		_ = temporary.Close()
		if removeTemporary {
			_ = os.Remove(temporaryName)
		}
	}()
	if err := temporary.Chmod(0o644); err != nil {
		return fmt.Errorf("set generated file permissions %s: %w", path, err)
	}
	if _, err := temporary.Write(data); err != nil {
		return fmt.Errorf("write generated file %s: %w", path, err)
	}
	if err := temporary.Sync(); err != nil {
		return fmt.Errorf("sync generated file %s: %w", path, err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close generated file %s: %w", path, err)
	}
	if err := os.Rename(temporaryName, path); err != nil {
		return fmt.Errorf("replace generated file %s: %w", path, err)
	}
	removeTemporary = false
	return nil
}
