package weeklyrss

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/groovy-sky/reviewer/internal/classify"
	"gopkg.in/yaml.v3"
)

const updateDirectoryName = "updates"

var updateFilenamePattern = regexp.MustCompile(`^[0-9a-f]{64}\.md$`)

type UpdateDocument struct {
	Title     string   `yaml:"title"`
	Date      string   `yaml:"date"`
	Status    string   `yaml:"status"`
	Tags      []string `yaml:"tags"`
	Summary   string   `yaml:"summary"`
	SourceURL string   `yaml:"source_url"`

	filename string
}

func NormalizeSourceURL(value string) (string, error) {
	value = strings.TrimSpace(value)
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" {
		return "", &InputError{Message: fmt.Sprintf("announcement URL must use HTTP or HTTPS: %s", value)}
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", &InputError{Message: fmt.Sprintf("announcement URL must use HTTP or HTTPS: %s", value)}
	}
	if parsed.User != nil {
		return "", &InputError{Message: fmt.Sprintf("announcement URL must not contain credentials: %s", value)}
	}
	parsed.Host = strings.ToLower(parsed.Host)
	parsed.Fragment = ""
	parsed.RawFragment = ""
	return parsed.String(), nil
}

func UpdateFilename(sourceURL string) (string, error) {
	normalized, err := NormalizeSourceURL(sourceURL)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:]) + ".md", nil
}

func DeduplicateAnnouncements(announcements []Announcement) ([]Announcement, error) {
	selected := make(map[string]Announcement, len(announcements))
	for _, announcement := range announcements {
		normalized, err := NormalizeSourceURL(announcement.URL)
		if err != nil {
			return nil, err
		}
		announcement.URL = normalized
		if current, ok := selected[normalized]; ok {
			if announcement.PublishedAt > current.PublishedAt ||
				(announcement.PublishedAt == current.PublishedAt &&
					announcement.EntryKey < current.EntryKey) {
				selected[normalized] = announcement
			}
			continue
		}
		selected[normalized] = announcement
	}
	result := make([]Announcement, 0, len(selected))
	for _, announcement := range selected {
		result = append(result, announcement)
	}
	sortAnnouncements(result)
	return result, nil
}

func PersistUpdateDocuments(
	contentDirectory, week, branch string,
	announcements []Announcement,
	summarize func(Announcement) (string, error),
	progress io.Writer,
) error {
	targetYear, targetWeek, err := ParseWeek(week)
	if err != nil {
		return err
	}
	contentDirectory, err = validateContentDirectory(contentDirectory)
	if err != nil {
		return err
	}
	branch, err = validateBranchTag(branch)
	if err != nil {
		return err
	}
	unique, err := DeduplicateAnnouncements(announcements)
	if err != nil {
		return err
	}
	if len(unique) > 0 && summarize == nil {
		return errors.New("announcement summarizer is required")
	}
	if progress == nil {
		progress = io.Discard
	}

	documents := make([]UpdateDocument, 0, len(unique))
	for index, announcement := range unique {
		published := time.Unix(announcement.PublishedAt, 0).UTC()
		year, number := published.ISOWeek()
		if published.Year() < 1 || published.Year() > 9999 ||
			year != targetYear || number != targetWeek {
			return fmt.Errorf(
				"announcement %s was not published in ISO week %s",
				announcement.URL,
				week,
			)
		}
		if !validAnnouncementState(announcement.State) {
			return fmt.Errorf("announcement %s has unsupported state %q", announcement.URL, announcement.State)
		}
		if !validAnnouncementArea(announcement.Area) {
			return fmt.Errorf("announcement %s has unsupported area %q", announcement.URL, announcement.Area)
		}
		_, _ = fmt.Fprintf(
			progress,
			"summarizing %d/%d: %s\n",
			index+1,
			len(unique),
			announcement.Title,
		)
		summary, err := summarize(announcement)
		if err != nil {
			return err
		}
		document, err := newUpdateDocument(announcement, summary, branch)
		if err != nil {
			return err
		}
		documents = append(documents, document)
	}
	return syncUpdateDocuments(contentDirectory, week, branch, documents)
}

func LoadUpdateDocuments(contentDirectory, week, branch string) ([]UpdateDocument, error) {
	targetYear, targetWeek, err := ParseWeek(week)
	if err != nil {
		return nil, err
	}
	documents, err := LoadAllUpdateDocuments(contentDirectory, branch)
	if err != nil {
		return nil, err
	}
	selected := make([]UpdateDocument, 0, len(documents))
	for _, document := range documents {
		published, err := document.publishedAt()
		if err != nil {
			return nil, fmt.Errorf("update %s: %w", document.filename, err)
		}
		year, number := published.ISOWeek()
		if year == targetYear && number == targetWeek {
			selected = append(selected, document)
		}
	}
	return selected, nil
}

func LoadAllUpdateDocuments(contentDirectory, branch string) ([]UpdateDocument, error) {
	contentDirectory, err := validateContentDirectory(contentDirectory)
	if err != nil {
		return nil, err
	}
	branch, err = validateBranchTag(branch)
	if err != nil {
		return nil, err
	}
	documents, err := readUpdateDocuments(contentDirectory, branch)
	if err != nil {
		return nil, err
	}
	sort.Slice(documents, func(left, right int) bool {
		leftTime, _ := documents[left].publishedAt()
		rightTime, _ := documents[right].publishedAt()
		switch {
		case !leftTime.Equal(rightTime):
			return leftTime.Before(rightTime)
		case documents[left].Title != documents[right].Title:
			return documents[left].Title < documents[right].Title
		default:
			return documents[left].SourceURL < documents[right].SourceURL
		}
	})
	return documents, nil
}

func newUpdateDocument(announcement Announcement, summary, branch string) (UpdateDocument, error) {
	normalized, err := NormalizeSourceURL(announcement.URL)
	if err != nil {
		return UpdateDocument{}, err
	}
	published := time.Unix(announcement.PublishedAt, 0).UTC()
	if published.Year() < 1 || published.Year() > 9999 {
		return UpdateDocument{}, fmt.Errorf("announcement %s has an invalid published_at value", normalized)
	}
	status, err := statusForState(announcement.State)
	if err != nil {
		return UpdateDocument{}, err
	}
	title := strings.Join(strings.Fields(cleanAnnouncementTitle(announcement.Title)), " ")
	summary = strings.Join(strings.Fields(summary), " ")
	if title == "" {
		return UpdateDocument{}, fmt.Errorf("announcement %s has no display title", normalized)
	}
	if summary == "" {
		return UpdateDocument{}, fmt.Errorf("model returned an empty summary for %s", normalized)
	}
	filename, err := UpdateFilename(normalized)
	if err != nil {
		return UpdateDocument{}, err
	}
	document := UpdateDocument{
		Title:     title,
		Date:      published.Format(time.RFC3339),
		Status:    status,
		Tags:      []string{announcement.Area, branch},
		Summary:   summary,
		SourceURL: normalized,
		filename:  filename,
	}
	if err := validateUpdateDocument(document, branch, filename); err != nil {
		return UpdateDocument{}, err
	}
	return document, nil
}

func syncUpdateDocuments(
	contentDirectory, week, branch string,
	documents []UpdateDocument,
) error {
	targetYear, targetWeek, err := ParseWeek(week)
	if err != nil {
		return err
	}
	existing, err := readUpdateDocuments(contentDirectory, branch)
	if err != nil {
		return err
	}
	expected := make(map[string]struct{}, len(documents))
	for _, document := range documents {
		expected[document.filename] = struct{}{}
	}
	for _, document := range existing {
		published, err := document.publishedAt()
		if err != nil {
			return fmt.Errorf("update %s: %w", document.filename, err)
		}
		year, number := published.ISOWeek()
		if year == targetYear && number == targetWeek {
			if _, keep := expected[document.filename]; !keep {
				if err := os.Remove(filepath.Join(
					contentDirectory,
					updateDirectoryName,
					document.filename,
				)); err != nil {
					return fmt.Errorf("remove stale update %s: %w", document.filename, err)
				}
			}
		}
	}
	for _, document := range documents {
		if err := writeUpdateDocument(contentDirectory, document, branch); err != nil {
			return err
		}
	}
	return nil
}

func readUpdateDocuments(contentDirectory, branch string) ([]UpdateDocument, error) {
	root := filepath.Join(contentDirectory, updateDirectoryName)
	info, err := os.Lstat(root)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("inspect update directory %s: %w", root, err)
	case info.Mode()&os.ModeSymlink != 0 || !info.IsDir():
		return nil, &InputError{Message: fmt.Sprintf("%s must be a directory", root)}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("read update directory %s: %w", root, err)
	}
	documents := make([]UpdateDocument, 0, len(entries))
	for _, entry := range entries {
		if !updateFilenamePattern.MatchString(entry.Name()) {
			return nil, &InputError{
				Message: fmt.Sprintf(
					"update path %q is not a SHA-256 Markdown filename",
					filepath.Join(root, entry.Name()),
				),
			}
		}
		path := filepath.Join(root, entry.Name())
		info, err := os.Lstat(path)
		if err != nil {
			return nil, fmt.Errorf("inspect update %s: %w", path, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return nil, &InputError{Message: fmt.Sprintf("%s must be a regular file", path)}
		}
		document, err := readUpdateDocument(path)
		if err != nil {
			return nil, err
		}
		document.filename = entry.Name()
		if err := validateUpdateDocument(document, branch, entry.Name()); err != nil {
			return nil, fmt.Errorf("validate update %s: %w", path, err)
		}
		documents = append(documents, document)
	}
	return documents, nil
}

func writeUpdateDocument(contentDirectory string, document UpdateDocument, branch string) error {
	if err := validateUpdateDocument(document, branch, document.filename); err != nil {
		return err
	}
	root := filepath.Join(contentDirectory, updateDirectoryName)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return fmt.Errorf("create update directory %s: %w", root, err)
	}
	data, err := encodeUpdateDocument(document)
	if err != nil {
		return err
	}
	path := filepath.Join(root, document.filename)
	temporary, err := os.CreateTemp(root, ".update-*")
	if err != nil {
		return fmt.Errorf("create temporary update in %s: %w", root, err)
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
		return fmt.Errorf("set update permissions %s: %w", document.filename, err)
	}
	if _, err := temporary.Write(data); err != nil {
		return fmt.Errorf("write update %s: %w", document.filename, err)
	}
	if err := temporary.Sync(); err != nil {
		return fmt.Errorf("sync update %s: %w", document.filename, err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close update %s: %w", document.filename, err)
	}
	if err := os.Rename(temporaryName, path); err != nil {
		return fmt.Errorf("replace update %s: %w", document.filename, err)
	}
	removeTemporary = false
	return nil
}

func encodeUpdateDocument(document UpdateDocument) ([]byte, error) {
	var encoded bytes.Buffer
	encoder := yaml.NewEncoder(&encoded)
	encoder.SetIndent(2)
	if err := encoder.Encode(document); err != nil {
		return nil, fmt.Errorf("encode update %s: %w", document.filename, err)
	}
	if err := encoder.Close(); err != nil {
		return nil, fmt.Errorf("finish update %s: %w", document.filename, err)
	}
	return append(
		append([]byte("---\n"), encoded.Bytes()...),
		[]byte("---\n")...,
	), nil
}

func readUpdateDocument(path string) (UpdateDocument, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return UpdateDocument{}, fmt.Errorf("read update %s: %w", path, err)
	}
	const opening = "---\n"
	const closing = "\n---\n"
	if !bytes.HasPrefix(data, []byte(opening)) {
		return UpdateDocument{}, &InputError{Message: fmt.Sprintf("%s is missing YAML front matter", path)}
	}
	frontMatter := data[len(opening):]
	end := bytes.Index(frontMatter, []byte(closing))
	if end < 0 {
		return UpdateDocument{}, &InputError{Message: fmt.Sprintf("%s has unterminated YAML front matter", path)}
	}
	if strings.TrimSpace(string(frontMatter[end+len(closing):])) != "" {
		return UpdateDocument{}, &InputError{Message: fmt.Sprintf("%s must contain front matter only", path)}
	}
	decoder := yaml.NewDecoder(bytes.NewReader(frontMatter[:end]))
	decoder.KnownFields(true)
	var document UpdateDocument
	if err := decoder.Decode(&document); err != nil {
		return UpdateDocument{}, &InputError{
			Message: fmt.Sprintf("decode update front matter %s: %v", path, err),
			Err:     err,
		}
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("multiple YAML documents")
		}
		return UpdateDocument{}, &InputError{
			Message: fmt.Sprintf("decode update front matter %s: %v", path, err),
			Err:     err,
		}
	}
	return document, nil
}

func validateUpdateDocument(document UpdateDocument, branch, filename string) error {
	if document.Title == "" || strings.TrimSpace(document.Title) == "" {
		return errors.New("title is missing or empty")
	}
	if document.Summary == "" || strings.TrimSpace(document.Summary) == "" {
		return errors.New("summary is missing or empty")
	}
	if _, err := document.publishedAt(); err != nil {
		return err
	}
	if _, ok := classify.StateDefinitionForSlug(document.Status); !ok {
		return fmt.Errorf("status %q is unsupported", document.Status)
	}
	if len(document.Tags) != 2 {
		return fmt.Errorf("tags must contain exactly an area and branch")
	}
	if !validAnnouncementArea(document.Tags[0]) {
		return fmt.Errorf("area tag %q is unsupported", document.Tags[0])
	}
	if document.Tags[1] != branch {
		return fmt.Errorf("branch tag %q does not match %q", document.Tags[1], branch)
	}
	normalized, err := NormalizeSourceURL(document.SourceURL)
	if err != nil {
		return err
	}
	if normalized != document.SourceURL {
		return fmt.Errorf("source_url %q is not normalized as %q", document.SourceURL, normalized)
	}
	expected, err := UpdateFilename(document.SourceURL)
	if err != nil {
		return err
	}
	if filename != expected {
		return fmt.Errorf("filename %q does not match source URL hash %q", filename, expected)
	}
	return nil
}

func (document UpdateDocument) publishedAt() (time.Time, error) {
	published, err := time.Parse(time.RFC3339, document.Date)
	if err != nil {
		return time.Time{}, fmt.Errorf("date %q must use RFC3339: %w", document.Date, err)
	}
	if published.UTC().Format(time.RFC3339) != document.Date {
		return time.Time{}, fmt.Errorf("date %q must use UTC RFC3339", document.Date)
	}
	return published, nil
}

func validateBranchTag(branch string) (string, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return "", &InputError{Message: "branch is missing or empty"}
	}
	if strings.ContainsAny(branch, " \t\r\n") {
		return "", &InputError{Message: fmt.Sprintf("branch %q contains whitespace", branch)}
	}
	return branch, nil
}

func validateContentDirectory(contentDirectory string) (string, error) {
	contentDirectory = strings.TrimSpace(contentDirectory)
	if contentDirectory == "" {
		return "", &InputError{Message: "content directory is missing or empty"}
	}
	return filepath.Clean(contentDirectory), nil
}

func statusForState(state string) (string, error) {
	definition, ok := classify.StateDefinitionFor(state)
	if !ok {
		return "", fmt.Errorf("state %q has no Hugo status", state)
	}
	return definition.Slug, nil
}

func sortAnnouncements(announcements []Announcement) {
	sort.Slice(announcements, func(left, right int) bool {
		switch {
		case announcements[left].PublishedAt != announcements[right].PublishedAt:
			return announcements[left].PublishedAt < announcements[right].PublishedAt
		case announcements[left].Title != announcements[right].Title:
			return announcements[left].Title < announcements[right].Title
		default:
			return announcements[left].URL < announcements[right].URL
		}
	})
}
