package weeklyrss

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/groovy-sky/reviewer/internal/classify"
)

var monthName = regexp.MustCompile(`^(\d{4})-(\d{2})$`)

func ParseMonth(value string) (int, time.Month, error) {
	value = strings.TrimSpace(value)
	matches := monthName.FindStringSubmatch(value)
	if len(matches) != 3 {
		return 0, 0, &InputError{Message: fmt.Sprintf("month must use YYYY-MM format: %q", value)}
	}
	year, err := strconv.Atoi(matches[1])
	if err != nil || year < 1 || year > 9999 {
		return 0, 0, &InputError{Message: fmt.Sprintf("month has invalid year: %q", value)}
	}
	monthNumber, err := strconv.Atoi(matches[2])
	if err != nil || monthNumber < 1 || monthNumber > 12 {
		return 0, 0, &InputError{Message: fmt.Sprintf("month number must be between 01 and 12: %q", value)}
	}
	return year, time.Month(monthNumber), nil
}

func CollectAnnouncementsForMonth(sourceDirectory, month string) (string, []Announcement, error) {
	targetYear, targetMonth, err := ParseMonth(month)
	if err != nil {
		return "", nil, err
	}
	return collectAnnouncements(sourceDirectory, func(published time.Time) bool {
		publishedUTC := published.UTC()
		return publishedUTC.Year() == targetYear && publishedUTC.Month() == targetMonth
	})
}

func ResolveStateFilter(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || strings.EqualFold(trimmed, "all") {
		return "", nil
	}
	for _, definition := range classify.StateDefinitions() {
		if strings.EqualFold(trimmed, definition.Slug) || strings.EqualFold(trimmed, definition.Name) {
			return definition.Slug, nil
		}
	}
	slugs := make([]string, 0, len(classify.StateDefinitions()))
	for _, definition := range classify.StateDefinitions() {
		slugs = append(slugs, definition.Slug)
	}
	return "", &InputError{
		Message: fmt.Sprintf(
			"unsupported state %q (expected all or one of: %s)",
			value,
			strings.Join(slugs, ", "),
		),
	}
}

func FilterAnnouncementsByState(announcements []Announcement, stateFilter string) ([]Announcement, error) {
	resolvedState, err := ResolveStateFilter(stateFilter)
	if err != nil {
		return nil, err
	}
	filtered := make([]Announcement, 0, len(announcements))
	for _, announcement := range announcements {
		status, err := statusForState(announcement.State)
		if err != nil {
			return nil, fmt.Errorf("announcement %s: %w", announcement.URL, err)
		}
		if resolvedState != "" && status != resolvedState {
			continue
		}
		filtered = append(filtered, announcement)
	}
	return filtered, nil
}

func RenderMonthlyReportFromAnnouncements(
	feedID, month, branch, stateFilter string,
	announcements []Announcement,
	summarize func(Announcement) (string, error),
	progress io.Writer,
) (string, error) {
	if _, _, err := ParseMonth(month); err != nil {
		return "", err
	}
	resolvedState, err := ResolveStateFilter(stateFilter)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(branch) == "" {
		branch = "rss/" + feedID
	}
	filtered, err := FilterAnnouncementsByState(announcements, resolvedState)
	if err != nil {
		return "", err
	}
	if len(filtered) == 0 {
		return emptyMonthlyReport(branch, month, resolvedState), nil
	}
	if progress == nil {
		progress = io.Discard
	}
	if summarize == nil {
		return "", errors.New("announcement summarizer is required")
	}
	documents := make([]UpdateDocument, 0, len(filtered))
	for index, announcement := range filtered {
		if !validAnnouncementState(announcement.State) {
			return "", fmt.Errorf("announcement %s has unsupported state %q", announcement.URL, announcement.State)
		}
		if !validAnnouncementArea(announcement.Area) {
			return "", fmt.Errorf("announcement %s has unsupported area %q", announcement.URL, announcement.Area)
		}
		_, _ = fmt.Fprintf(
			progress,
			"summarizing %d/%d: %s\n",
			index+1,
			len(filtered),
			announcement.Title,
		)
		summary, err := summarize(announcement)
		if err != nil {
			return "", err
		}
		summary = strings.Join(strings.Fields(summary), " ")
		if summary == "" {
			return "", fmt.Errorf("model returned an empty summary for %s", announcement.URL)
		}
		status, err := statusForState(announcement.State)
		if err != nil {
			return "", err
		}
		title := strings.Join(strings.Fields(cleanAnnouncementTitle(announcement.Title)), " ")
		if title == "" {
			return "", fmt.Errorf("announcement %s has no display title", announcement.URL)
		}
		documents = append(documents, UpdateDocument{
			Title:     title,
			Status:    status,
			Summary:   summary,
			SourceURL: announcement.URL,
		})
	}
	return renderMonthlyStateGroups(documents)
}

func LoadUpdateDocumentsForMonth(contentDirectory, month, branch, stateFilter string) ([]UpdateDocument, error) {
	targetYear, targetMonth, err := ParseMonth(month)
	if err != nil {
		return nil, err
	}
	resolvedState, err := ResolveStateFilter(stateFilter)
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
		publishedUTC := published.UTC()
		if publishedUTC.Year() != targetYear || publishedUTC.Month() != targetMonth {
			continue
		}
		if resolvedState != "" && document.Status != resolvedState {
			continue
		}
		selected = append(selected, document)
	}
	return selected, nil
}

func RenderMonthlyReport(contentDirectory, month, branch, stateFilter string) (string, error) {
	resolvedState, err := ResolveStateFilter(stateFilter)
	if err != nil {
		return "", err
	}
	updates, err := LoadUpdateDocumentsForMonth(contentDirectory, month, branch, resolvedState)
	if err != nil {
		return "", err
	}
	if len(updates) == 0 {
		return emptyMonthlyReport(branch, month, resolvedState), nil
	}
	return renderMonthlyStateGroups(updates)
}

func emptyMonthlyReport(branch, month, resolvedState string) string {
	if resolvedState != "" {
		definition, _ := classify.StateDefinitionForSlug(resolvedState)
		return fmt.Sprintf("No %s updates found for %s in %s.\n", definition.Heading, branch, month)
	}
	return fmt.Sprintf("No updates found for %s in %s.\n", branch, month)
}

func renderMonthlyStateGroups(updates []UpdateDocument) (string, error) {
	stateDefinitions := classify.StateDefinitions()
	grouped := make(map[string][]UpdateDocument, len(stateDefinitions))
	for _, update := range updates {
		if _, ok := classify.StateDefinitionForSlug(update.Status); !ok {
			return "", fmt.Errorf("update %s has unsupported status %q", update.SourceURL, update.Status)
		}
		grouped[update.Status] = append(grouped[update.Status], update)
	}
	lines := make([]string, 0, len(updates)+len(stateDefinitions)*3)
	for _, definition := range stateDefinitions {
		group := grouped[definition.Slug]
		if len(group) == 0 {
			continue
		}
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, definition.Heading+":", "")
		for _, update := range group {
			announcementURL, err := markdownURL(update.SourceURL)
			if err != nil {
				return "", err
			}
			lines = append(lines, fmt.Sprintf(
				"* [%s](%s). %s",
				markdownText(update.Title),
				announcementURL,
				markdownText(update.Summary),
			))
		}
	}
	return strings.Join(lines, "\n") + "\n", nil
}
