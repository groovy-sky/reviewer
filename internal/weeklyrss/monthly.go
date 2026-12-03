package weeklyrss

import (
	"fmt"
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
		if resolvedState != "" {
			definition, _ := classify.StateDefinitionForSlug(resolvedState)
			return fmt.Sprintf("No %s updates found for %s in %s.\n", definition.Heading, branch, month), nil
		}
		return fmt.Sprintf("No updates found for %s in %s.\n", branch, month), nil
	}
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
