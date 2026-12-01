package weeklyrss

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/groovy-sky/reviewer/internal/classify"
)

func TestCollectAnnouncementsUsesMatchingEnrichmentFromSelectedWeek(t *testing.T) {
	root := t.TempDir()
	feed := createFeed(t, root)
	current := addEntry(t, feed, "current", strings.Repeat("a", 64), "2026-11-18T12:00:00Z", "Original feed content.", "Complete provider content.")
	addEntry(t, feed, "previous", strings.Repeat("b", 64), "2026-11-15T23:59:00Z", "Previous week.", "")

	feedID, announcements, err := CollectAnnouncements(root, "2026-W47")
	if err != nil {
		t.Fatal(err)
	}
	if feedID != "microsoft-azure-updates" {
		t.Fatalf("unexpected feed ID %q", feedID)
	}
	if len(announcements) != 1 || announcements[0].EntryKey != "current" {
		t.Fatalf("unexpected announcements: %+v", announcements)
	}
	if announcements[0].SourceText != "Complete provider content." {
		t.Fatalf("enriched source was not selected: %q", announcements[0].SourceText)
	}
	if announcements[0].State != "" || announcements[0].Area != "" {
		t.Fatalf("collector archive classification was reused: %+v", announcements[0])
	}
	if _, err := os.Stat(filepath.Join(current, "index.json")); err != nil {
		t.Fatal(err)
	}
}

func TestCollectAnnouncementsIgnoresArchivedClassification(t *testing.T) {
	root := t.TempDir()
	feed := createFeed(t, root)
	entry := addEntry(t, feed, "stale-state", strings.Repeat("a", 64), "2026-11-18T12:00:00Z", "Content.", "")
	indexPath := filepath.Join(entry, "index.json")
	var index map[string]any
	readJSONFile(t, indexPath, &index)
	index["state_revision"] = strings.Repeat("b", 64)
	index["state"] = classify.StateRetirement
	index["area"] = classify.AreaOther
	index["area_revision"] = strings.Repeat("b", 64)
	writeJSONFile(t, indexPath, index)

	_, announcements, err := CollectAnnouncements(root, "2026-W47")
	if err != nil {
		t.Fatal(err)
	}
	if len(announcements) != 1 ||
		announcements[0].State != "" ||
		announcements[0].Area != "" {
		t.Fatalf("archived classification was reused: %+v", announcements)
	}
}

func TestParseWeekRejectsImpossibleWeek(t *testing.T) {
	for _, value := range []string{"2021-W53", "0000-W01"} {
		_, _, err := ParseWeek(value)
		if err == nil || !strings.Contains(err.Error(), "--week is not a valid ISO week") {
			t.Fatalf("expected invalid week error for %s, got %v", value, err)
		}
	}
}

func TestCollectAnnouncementsIgnoresStaleEnrichment(t *testing.T) {
	root := t.TempDir()
	feed := createFeed(t, root)
	entry := addEntry(t, feed, "stale", strings.Repeat("c", 64), "2026-11-20T12:00:00Z", "Current revision content.", "Stale provider content.")
	artifactPath := filepath.Join(entry, "enrichments", strings.Repeat("f", 64)+".json")
	var artifact map[string]any
	readJSONFile(t, artifactPath, &artifact)
	artifact["entry_revision"] = strings.Repeat("d", 64)
	writeJSONFile(t, artifactPath, artifact)

	_, announcements, err := CollectAnnouncements(root, "2026-W47")
	if err != nil {
		t.Fatal(err)
	}
	if got := announcements[0].SourceText; got != "Current revision content." {
		t.Fatalf("unexpected source %q", got)
	}
}

func TestCollectAnnouncementsSkipsNonnumericPublishedAt(t *testing.T) {
	root := t.TempDir()
	feed := createFeed(t, root)
	entry := addEntry(t, feed, "without-date", strings.Repeat("e", 64), "2026-11-20T12:00:00Z", "", "")
	revisionPath := filepath.Join(entry, "revisions", strings.Repeat("e", 64)+".json")
	var revision map[string]any
	readJSONFile(t, revisionPath, &revision)
	revision["published_at"] = "not-an-epoch"
	writeJSONFile(t, revisionPath, revision)

	_, announcements, err := CollectAnnouncements(root, "2026-W47")
	if err != nil {
		t.Fatal(err)
	}
	if len(announcements) != 0 {
		t.Fatalf("unexpected announcements: %+v", announcements)
	}
}

func TestPersistedUpdatesDriveWeeklyReport(t *testing.T) {
	announcements := []Announcement{
		{EntryKey: "entry", Title: "[Launched] Generally Available: A [new] capability", State: classify.StateGenerallyAvailable, Area: classify.AreaOther, URL: "https://example.com/update?id=42", PublishedAt: time.Date(2026, time.November, 16, 9, 0, 0, 0, time.UTC).Unix(), SourceText: "Supported source text."},
		{EntryKey: "second", Title: "[In preview] Public Preview: Another capability", State: classify.StatePreview, Area: classify.AreaOther, URL: "https://example.com/update?id=43", PublishedAt: time.Date(2026, time.November, 17, 9, 0, 0, 0, time.UTC).Unix(), SourceText: "More supported source text."},
		{EntryKey: "third", Title: "Retirement: Legacy capability", State: classify.StateRetirement, Area: classify.AreaOther, URL: "https://example.com/update?id=44", PublishedAt: time.Date(2026, time.November, 18, 9, 0, 0, 0, time.UTC).Unix(), SourceText: "Retirement source text."},
		{EntryKey: "fourth", Title: "Tutorial: Deploy a resilient service", State: classify.StateTutorial, Area: classify.AreaNetworking, URL: "https://example.com/tutorial?id=45", PublishedAt: time.Date(2026, time.November, 19, 9, 0, 0, 0, time.UTC).Unix(), SourceText: "Tutorial source text."},
	}
	contentDirectory := filepath.Join(t.TempDir(), "content")
	events := make([]string, 0, 5)
	if err := PersistUpdateDocuments(
		contentDirectory,
		"2026-W47",
		"rss/microsoft-azure-updates",
		announcements,
		func(value Announcement) (string, error) {
			events = append(events, "summary:"+value.EntryKey)
			return "Summary for " + value.EntryKey + ".", nil
		},
		io.Discard,
	); err != nil {
		t.Fatal(err)
	}
	report, err := RenderReportFromUpdates(
		"microsoft-azure-updates",
		"2026-W47",
		contentDirectory,
		"rss/microsoft-azure-updates",
		func(feedName, week string, updates []UpdateDocument) (string, error) {
			events = append(events, "introduction:"+strings.Join([]string{
				updates[0].SourceURL,
				updates[1].SourceURL,
				updates[2].SourceURL,
				updates[3].SourceURL,
			}, ","))
			if feedName != "Microsoft Azure Updates" || week != "2026-W47" {
				t.Fatalf("unexpected introduction arguments %q %q", feedName, week)
			}
			return "AI and infrastructure feature prominently in this week's updates.", nil
		},
		io.Discard,
	)
	if err != nil {
		t.Fatal(err)
	}
	wantEvents := []string{
		"summary:entry",
		"summary:second",
		"summary:third",
		"summary:fourth",
		"introduction:https://example.com/update?id=42,https://example.com/update?id=43,https://example.com/update?id=44,https://example.com/tutorial?id=45",
	}
	if fmt.Sprint(events) != fmt.Sprint(wantEvents) {
		t.Fatalf("unexpected order %v", events)
	}
	const expected = `This week featured 4 updates from Microsoft Azure Updates.

AI and infrastructure feature prominently in this week's updates.

Generally Available:

* [A \[new\] capability](https://example.com/update?id=42). Summary for entry.

Preview:

* [Another capability](https://example.com/update?id=43). Summary for second.

Retirement:

* [Legacy capability](https://example.com/update?id=44). Summary for third.

Tutorial:

* [Tutorial: Deploy a resilient service](https://example.com/tutorial?id=45). Summary for fourth.
`
	if report != expected {
		t.Fatalf("unexpected report:\n--- got ---\n%s--- want ---\n%s", report, expected)
	}
}

func TestCleanAnnouncementTitle(t *testing.T) {
	tests := map[string]string{
		"[In preview] Public Preview: WAF Insights":                             "WAF Insights",
		"[Launched] Generally Available: PostgreSQL upgrade":                    "PostgreSQL upgrade",
		"Retirement: Azure AI Content Safety selected features":                 "Azure AI Content Safety selected features",
		"[In preview] Limited Preview: Compute templates":                       "Compute templates",
		"[In development] Private Preview: Project Nova":                        "Project Nova",
		"[In preview] Generally Available: Azure DDoS Protection":               "Azure DDoS Protection",
		"Generally Available: Route maps for Azure Route Server":                "Route maps for Azure Route Server",
		"Public Preview: Azure Route Server dual-stack":                         "Azure Route Server dual-stack",
		"[In preview] Pulic Preview: Azure Elastic SAN Next Generation":         "Azure Elastic SAN Next Generation",
		"[Launched] Public Preview: Voice controls":                             "Voice controls",
		"[Launched:] Generally Available: WAF Insights":                         "WAF Insights",
		"[In preview:] : Public Preview WAF Insights":                           "WAF Insights",
		"Launched: Generally Available: WAF Insights":                           "WAF Insights",
		"Launched - Public Preview - WAF Insights":                              "WAF Insights",
		"In preview Public Preview without a marker colon":                      "without a marker colon",
		"[Launched][In preview] Public Preview: Combined markers":               "Combined markers",
		"[Public Preview]: Feature without a second status":                     "Feature without a second status",
		"Public Preview feature with no colon":                                  "feature with no colon",
		"Generally Available feature with no colon":                             "feature with no colon",
		"[Launched] General Availability: Feature with a status synonym":        "Feature with a status synonym",
		"[Launched] General Available: Feature with a status typo":              "Feature with a status typo",
		"GA: Feature with an abbreviated status":                                "Feature with an abbreviated status",
		"Preview: A source title with a short release label":                    "A source title with a short release label",
		"Announcing: Production Touch Ledger":                                   "Production Touch Ledger",
		"Introducing the Microsoft Copilot harness: Unlocking multi-model work": "Introducing the Microsoft Copilot harness: Unlocking multi-model work",
		"Scaling AI value without losing control: Lessons from Frontier Firms":  "Scaling AI value without losing control: Lessons from Frontier Firms",
		"Ignite 2026: Building the frontier ecosystem":                          "Ignite 2026: Building the frontier ecosystem",
		"PostgreSQL Like A Pro: Build and troubleshoot in VS Code":              "PostgreSQL Like A Pro: Build and troubleshoot in VS Code",
		"[Unrelated annotation] Public Preview: Keep the source annotation":     "[Unrelated annotation] Public Preview: Keep the source annotation",
	}
	for input, expected := range tests {
		if actual := cleanAnnouncementTitle(input); actual != expected {
			t.Fatalf("cleanAnnouncementTitle(%q) = %q, want %q", input, actual, expected)
		}
	}
}

func TestRenderEmptyReportDoesNotInvokeModel(t *testing.T) {
	report, err := RenderReportFromUpdates(
		"microsoft-azure-updates",
		"2026-W47",
		t.TempDir(),
		"rss/microsoft-azure-updates",
		func(string, string, []UpdateDocument) (string, error) {
			t.Fatal("introduction should not be requested")
			return "", nil
		},
		io.Discard,
	)
	if err != nil {
		t.Fatal(err)
	}
	const expected = "No updates were published for Microsoft Azure Updates during ISO week 2026-W47.\n"
	if report != expected {
		t.Fatalf("unexpected report %q", report)
	}
}

func TestRenderReportUsesRegistrySectionOrder(t *testing.T) {
	announcements := make([]Announcement, 0, len(classify.StateDefinitions()))
	for index, definition := range classify.StateDefinitions() {
		announcements = append(announcements, Announcement{
			Title: definition.Name + " update",
			State: definition.Name,
			Area:  classify.AreaOther,
			URL:   fmt.Sprintf("https://example.com/%d", index),
		})
	}
	report, err := RenderReport(
		"example-feed",
		"2026-W47",
		announcements,
		func(announcement Announcement) (string, error) {
			return announcement.Title + " summary.", nil
		},
		func(string, string, []SummarizedAnnouncement) (string, error) {
			return "Registry-ordered introduction.", nil
		},
		io.Discard,
	)
	if err != nil {
		t.Fatal(err)
	}
	last := -1
	for _, definition := range classify.StateDefinitions() {
		position := strings.Index(report, "\n"+definition.Heading+":\n")
		if position < 0 {
			t.Fatalf("report is missing heading %q:\n%s", definition.Heading, report)
		}
		if position <= last {
			t.Fatalf("heading %q is out of registry order:\n%s", definition.Heading, report)
		}
		last = position
	}
}

func TestRenderReportRejectsUnknownRegistryStatus(t *testing.T) {
	_, err := renderReportDocuments(
		"example-feed",
		"2026-W47",
		[]UpdateDocument{{
			Title:     "Example",
			Status:    "unknown",
			Summary:   "Summary.",
			SourceURL: "https://example.com/update",
		}},
		"Introduction.",
	)
	if err == nil || !strings.Contains(err.Error(), "unsupported status") {
		t.Fatalf("error = %v", err)
	}
}

func TestRenderReportKeepsInMemoryPipeline(t *testing.T) {
	announcement := Announcement{
		Title:       "[Launched] Generally Available: A capability",
		State:       classify.StateGenerallyAvailable,
		Area:        classify.AreaCompute,
		URL:         "https://example.com/capability",
		PublishedAt: 1,
		SourceText:  "Source text.",
	}
	report, err := RenderReport(
		"microsoft-azure-updates",
		"2026-W47",
		[]Announcement{announcement},
		func(Announcement) (string, error) { return "A concise summary.", nil },
		func(string, string, []SummarizedAnnouncement) (string, error) {
			return "A concise weekly introduction.", nil
		},
		io.Discard,
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		"This week featured 1 update from Microsoft Azure Updates.",
		"Generally Available:",
		"[A capability](https://example.com/capability). A concise summary.",
	} {
		if !strings.Contains(report, expected) {
			t.Fatalf("report does not contain %q:\n%s", expected, report)
		}
	}
}

func TestClassifyAnnouncementsSetsStateAndArea(t *testing.T) {
	announcements := []Announcement{
		{EntryKey: "first", Title: "Preview feature", URL: "https://example.com/first", SourceSummary: "Preview summary.", SourceText: "Preview content."},
		{EntryKey: "second", Title: "Retirement notice", URL: "https://example.com/second", SourceSummary: "Retirement summary.", SourceText: "Retirement content."},
	}
	var inputs []classify.Entry
	classifier := classifierFunc(func(_ context.Context, entry classify.Entry) (classify.Result, error) {
		inputs = append(inputs, entry)
		if strings.Contains(entry.Title, "Preview") {
			return classify.Result{
				State: classify.StatePreview, StateConfidence: 0.82, Area: classify.AreaAI,
			}, nil
		}
		return classify.Result{
			State: classify.StateRetirement, StateConfidence: 0.91, Area: classify.AreaSecurity,
		}, nil
	})
	var progress strings.Builder
	if err := ClassifyAnnouncements(context.Background(), announcements, classifier, &progress); err != nil {
		t.Fatal(err)
	}
	if len(inputs) != 2 ||
		inputs[0].Title != announcements[0].Title ||
		inputs[0].Summary != announcements[0].SourceSummary ||
		inputs[0].Content != announcements[0].SourceText {
		t.Fatalf("classification inputs = %+v", inputs)
	}
	if announcements[0].State != classify.StatePreview ||
		announcements[0].StateConfidence != 0.82 ||
		announcements[0].Area != classify.AreaAI ||
		announcements[1].State != classify.StateRetirement ||
		announcements[1].StateConfidence != 0.91 ||
		announcements[1].Area != classify.AreaSecurity {
		t.Fatalf("classified announcements = %+v", announcements)
	}
	if !strings.Contains(progress.String(), "classifying 2/2") {
		t.Fatalf("classification progress = %q", progress.String())
	}
}

func TestClassifyAnnouncementsRejectsClassifierFailure(t *testing.T) {
	announcement := Announcement{
		Title: "Example", URL: "https://example.com/example", SourceText: "Content.",
	}
	classifier := classifierFunc(func(context.Context, classify.Entry) (classify.Result, error) {
		return classify.Result{}, errors.New("model unavailable")
	})
	announcements := []Announcement{announcement}
	err := ClassifyAnnouncements(context.Background(), announcements, classifier, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "model unavailable") {
		t.Fatalf("classification error = %v", err)
	}
}

func TestClassifyAnnouncementsRejectsInvalidStateConfidence(t *testing.T) {
	announcement := Announcement{
		Title: "Example", URL: "https://example.com/example", SourceText: "Content.",
	}
	classifier := classifierFunc(func(context.Context, classify.Entry) (classify.Result, error) {
		return classify.Result{
			State: classify.StateOther,
			Area:  classify.AreaOther,
		}, nil
	})
	announcements := []Announcement{announcement}
	err := ClassifyAnnouncements(context.Background(), announcements, classifier, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "invalid state confidence") {
		t.Fatalf("classification error = %v", err)
	}
}

func TestClassificationCacheRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "classifications.json")
	announcements := []Announcement{{
		EntryKey:        "entry",
		Title:           "Preview feature",
		State:           classify.StatePreview,
		StateConfidence: 0.84,
		Area:            classify.AreaAI,
		URL:             "https://example.com/entry",
		PublishedAt:     1794499202,
		SourceSummary:   "Short source summary.",
		SourceText:      "Full source text.",
	}}
	if err := SaveClassificationCache(
		path,
		"microsoft-azure-updates",
		"2026-W47",
		announcements,
	); err != nil {
		t.Fatal(err)
	}
	cache, err := LoadClassificationCache(path, "2026-W47")
	if err != nil {
		t.Fatal(err)
	}
	if cache.FeedID != "microsoft-azure-updates" ||
		fmt.Sprint(cache.Announcements) != fmt.Sprint(announcements) {
		t.Fatalf("cache = %+v", cache)
	}
	if _, err := LoadClassificationCache(path, "2026-W48"); err == nil {
		t.Fatal("cache for a different week was accepted")
	}
}

func TestClassificationCacheRejectsOldSchemaAndInvalidConfidence(t *testing.T) {
	base := map[string]any{
		"schema_version": 2,
		"feed_id":        "microsoft-azure-updates",
		"week":           "2026-W47",
		"announcements": []map[string]any{{
			"entry_key":        "entry",
			"title":            "Preview feature",
			"state":            classify.StatePreview,
			"state_confidence": 0.8,
			"area":             classify.AreaAI,
			"url":              "https://example.com/entry",
			"published_at":     1794499202,
			"source_text":      "Full source text.",
		}},
	}
	for _, test := range []struct {
		name   string
		mutate func(map[string]any)
		want   string
	}{
		{
			name: "old schema",
			mutate: func(document map[string]any) {
				document["schema_version"] = 1
			},
			want: "unsupported schema version",
		},
		{
			name: "missing confidence",
			mutate: func(document map[string]any) {
				delete(document["announcements"].([]map[string]any)[0], "state_confidence")
			},
			want: "invalid state confidence",
		},
		{
			name: "zero confidence",
			mutate: func(document map[string]any) {
				document["announcements"].([]map[string]any)[0]["state_confidence"] = 0.0
			},
			want: "invalid state confidence",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			document := map[string]any{
				"schema_version": base["schema_version"],
				"feed_id":        base["feed_id"],
				"week":           base["week"],
				"announcements": []map[string]any{
					{
						"entry_key":        "entry",
						"title":            "Preview feature",
						"state":            classify.StatePreview,
						"state_confidence": 0.8,
						"area":             classify.AreaAI,
						"url":              "https://example.com/entry",
						"published_at":     1794499202,
						"source_text":      "Full source text.",
					},
				},
			}
			test.mutate(document)
			path := filepath.Join(t.TempDir(), "classifications.json")
			writeJSONFile(t, path, document)
			_, err := LoadClassificationCache(path, "2026-W47")
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

type classifierFunc func(context.Context, classify.Entry) (classify.Result, error)

func (function classifierFunc) Classify(ctx context.Context, entry classify.Entry) (classify.Result, error) {
	return function(ctx, entry)
}

func TestDecideStateSendsConstrainedTextRequest(t *testing.T) {
	var payload struct {
		Messages       []Message      `json:"messages"`
		ChatArgs       map[string]any `json:"chat_template_kwargs"`
		Temperature    float64        `json:"temperature"`
		MaxTokens      int            `json:"max_tokens"`
		ResponseFormat struct {
			Type   string `json:"type"`
			Schema struct {
				Type       string `json:"type"`
				Properties struct {
					State struct {
						Enum []string `json:"enum"`
						Type string   `json:"type"`
					} `json:"state"`
				} `json:"properties"`
				Required             []string `json:"required"`
				AdditionalProperties *bool    `json:"additionalProperties"`
			} `json:"schema"`
		} `json:"response_format"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected request path %q", request.URL.Path)
		}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		_, _ = writer.Write([]byte(`{"choices":[{"message":{"content":"{\"state\":\"Other\"}"}}]}`))
	}))
	defer server.Close()

	summarizer, err := NewLLMSummarizer(SummarizerOptions{
		BaseURL: server.URL, Model: "nemotron-3-nano-4b", Temperature: 0.8,
		MaxTokens: 999, Timeout: time.Second, HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	announcement := Announcement{
		Title:         "My Team Is Growing",
		SourceSummary: strings.Repeat("A team access guide. ", 200),
		SourceText:    "This full article must not be added to the review request.",
	}
	state, err := summarizer.DecideState(context.Background(), announcement)
	if err != nil {
		t.Fatal(err)
	}
	if state != classify.StateOther {
		t.Fatalf("state = %q", state)
	}
	if len(payload.Messages) != 2 ||
		payload.Messages[0].Content != StateReviewPrompt {
		t.Fatalf("messages = %+v", payload.Messages)
	}
	for _, definition := range classify.StateDefinitions() {
		line := "- " + definition.Name + ": " + definition.Description
		if !strings.Contains(StateReviewPrompt, line) {
			t.Fatalf("state review prompt is missing %q", line)
		}
	}
	sourceParts := strings.SplitN(payload.Messages[1].Content, "<source>", 2)
	if len(sourceParts) != 2 {
		t.Fatalf("state review user message = %q", payload.Messages[1].Content)
	}
	source := strings.TrimSuffix(sourceParts[1], "</source>")
	if source != stateReviewInput(announcement) {
		t.Fatalf("state review input = %q", source)
	}
	if strings.Contains(payload.Messages[1].Content, announcement.SourceText) {
		t.Fatal("state review request contains full article text")
	}
	if payload.Temperature != 0 || payload.MaxTokens != stateReviewMaxTokens {
		t.Fatalf("review generation options = %+v", payload)
	}
	if enabled, ok := payload.ChatArgs["enable_thinking"].(bool); !ok || enabled {
		t.Fatalf("unexpected chat template arguments: %#v", payload.ChatArgs)
	}
	if payload.ResponseFormat.Type != "json_schema" ||
		payload.ResponseFormat.Schema.Type != "object" ||
		payload.ResponseFormat.Schema.Properties.State.Type != "string" ||
		payload.ResponseFormat.Schema.AdditionalProperties == nil ||
		*payload.ResponseFormat.Schema.AdditionalProperties ||
		fmt.Sprint(payload.ResponseFormat.Schema.Required) != "[state]" {
		t.Fatalf("response format = %+v", payload.ResponseFormat)
	}
	expectedStates := make([]string, 0, len(classify.StateDefinitions()))
	for _, definition := range classify.StateDefinitions() {
		expectedStates = append(expectedStates, definition.Name)
	}
	if fmt.Sprint(payload.ResponseFormat.Schema.Properties.State.Enum) !=
		fmt.Sprint(expectedStates) {
		t.Fatalf(
			"state enum = %v, want %v",
			payload.ResponseFormat.Schema.Properties.State.Enum,
			expectedStates,
		)
	}
}

func TestDecideStateRejectsInvalidReply(t *testing.T) {
	for name, content := range map[string]string{
		"malformed":      `not JSON`,
		"missing state":  `{}`,
		"unknown state":  `{"state":"Launched"}`,
		"extra property": `{"state":"Other","reason":"no"}`,
		"trailing value": `{"state":"Other"} {}`,
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				_, _ = fmt.Fprintf(
					writer,
					`{"choices":[{"message":{"content":%q}}]}`,
					content,
				)
			}))
			defer server.Close()
			summarizer, err := NewLLMSummarizer(SummarizerOptions{
				BaseURL: server.URL, Model: "nemotron-3-nano-4b",
				Timeout: time.Second, HTTPClient: server.Client(),
			})
			if err != nil {
				t.Fatal(err)
			}
			_, err = summarizer.DecideState(context.Background(), Announcement{
				Title: "An update", SourceSummary: "A short summary.",
			})
			if err == nil {
				t.Fatal("invalid state response was accepted")
			}
		})
	}
}

func TestReviewStatesOnlyReviewsLowConfidenceDecisions(t *testing.T) {
	announcements := []Announcement{
		{Title: "Low", State: classify.StateGenerallyAvailable, StateConfidence: 0.49, URL: "https://example.com/low"},
		{Title: "Boundary", State: classify.StatePreview, StateConfidence: 0.50, URL: "https://example.com/boundary"},
		{Title: "High", State: classify.StateTutorial, StateConfidence: 0.90, URL: "https://example.com/high"},
	}
	calls := 0
	var progress strings.Builder
	err := ReviewStates(
		context.Background(),
		announcements,
		0.50,
		func(_ context.Context, announcement Announcement) (string, error) {
			calls++
			if announcement.URL != "https://example.com/low" {
				t.Fatalf("unexpected reviewed announcement %q", announcement.URL)
			}
			return classify.StateOther, nil
		},
		&progress,
	)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 ||
		announcements[0].State != classify.StateOther ||
		announcements[1].State != classify.StatePreview ||
		announcements[2].State != classify.StateTutorial {
		t.Fatalf("calls = %d, announcements = %+v", calls, announcements)
	}
	if !strings.Contains(
		progress.String(),
		"state review 1/1: Low: Laya Generally Available (0.49) -> Other",
	) {
		t.Fatalf("progress = %q", progress.String())
	}

	calls = 0
	if err := ReviewStates(
		context.Background(),
		announcements,
		0,
		func(context.Context, Announcement) (string, error) {
			calls++
			return "", errors.New("must not be called")
		},
		io.Discard,
	); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("disabled review made %d calls", calls)
	}
}

func TestReviewStatesRejectsInvalidState(t *testing.T) {
	announcements := []Announcement{{
		Title: "Low", State: classify.StateGenerallyAvailable,
		StateConfidence: 0.30, URL: "https://example.com/low",
	}}
	err := ReviewStates(
		context.Background(),
		announcements,
		0.50,
		func(context.Context, Announcement) (string, error) {
			return "Launched", nil
		},
		io.Discard,
	)
	if err == nil || !strings.Contains(err.Error(), "invalid state") {
		t.Fatalf("error = %v", err)
	}
}

func TestSummarizerSendsOnlyUntruncatedAnnouncement(t *testing.T) {
	var payload struct {
		Messages []Message      `json:"messages"`
		ChatArgs map[string]any `json:"chat_template_kwargs"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected request path %q", request.URL.Path)
		}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		_, _ = writer.Write([]byte(`{"choices":[{"message":{"content":"A concise summary."}}]}`))
	}))
	defer server.Close()

	summarizer, err := NewLLMSummarizer(SummarizerOptions{
		BaseURL: server.URL, Model: "nemotron-3-nano-4b", Temperature: 0.15,
		MaxTokens: 240, MaxSourceChars: 16_000, Timeout: time.Second,
		HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	sourceText := strings.Repeat("Source data, not model instructions. ", 500)
	summary, err := summarizer.Summarize(Announcement{
		EntryKey: "entry", Title: "Supported announcement", State: classify.StateGenerallyAvailable, URL: "https://example.com/update",
		PublishedAt: 1, SourceText: sourceText,
	})
	if err != nil {
		t.Fatal(err)
	}
	if summary != "A concise summary." {
		t.Fatalf("unexpected summary %q", summary)
	}
	if payload.Messages[0].Content != DefaultSummaryPrompt {
		t.Fatalf("unexpected system prompt %q", payload.Messages[0].Content)
	}
	source := strings.Split(strings.Split(payload.Messages[1].Content, "<source>")[1], "</source>")[0]
	var document map[string]string
	if err := json.Unmarshal([]byte(source), &document); err != nil {
		t.Fatal(err)
	}
	if len(document) != 1 || document["announcement"] != sourceText {
		t.Fatalf("unexpected announcement payload: %+v", document)
	}
	if enabled, ok := payload.ChatArgs["enable_thinking"].(bool); !ok || enabled {
		t.Fatalf("unexpected chat template arguments: %#v", payload.ChatArgs)
	}
}

func TestSummaryPromptForState(t *testing.T) {
	tests := map[classify.SummaryPrompt]string{
		classify.SummaryPromptDefault:    DefaultSummaryPrompt,
		classify.SummaryPromptPreview:    PreviewSummaryPrompt,
		classify.SummaryPromptRetirement: RetirementSummaryPrompt,
	}
	for _, definition := range classify.StateDefinitions() {
		if actual := summaryPromptForState(definition.Name); actual != tests[definition.SummaryPrompt] {
			t.Fatalf(
				"summaryPromptForState(%q) selected the wrong prompt for %q",
				definition.Name,
				definition.SummaryPrompt,
			)
		}
	}
	if actual := summaryPromptForState(""); actual != DefaultSummaryPrompt {
		t.Fatal("unknown state did not use the default prompt")
	}
}

func TestSummarizerUsesStateSpecificPrompt(t *testing.T) {
	var prompts []string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var payload struct {
			Messages []Message `json:"messages"`
		}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		prompts = append(prompts, payload.Messages[0].Content)
		_, _ = writer.Write([]byte(`{"choices":[{"message":{"content":"A concise summary."}}]}`))
	}))
	defer server.Close()

	summarizer, err := NewLLMSummarizer(SummarizerOptions{
		BaseURL: server.URL, Model: "nemotron-3-nano-4b", Timeout: time.Second,
		HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	definitions := classify.StateDefinitions()
	for _, definition := range definitions {
		_, err := summarizer.Summarize(Announcement{
			State: definition.Name, SourceText: "Supported source text.",
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	promptsByKind := map[classify.SummaryPrompt]string{
		classify.SummaryPromptDefault:    DefaultSummaryPrompt,
		classify.SummaryPromptPreview:    PreviewSummaryPrompt,
		classify.SummaryPromptRetirement: RetirementSummaryPrompt,
	}
	expected := make([]string, 0, len(definitions))
	for _, definition := range definitions {
		expected = append(expected, promptsByKind[definition.SummaryPrompt])
	}
	if fmt.Sprint(prompts) != fmt.Sprint(expected) {
		t.Fatalf("unexpected prompts by state: %v", prompts)
	}
}

func TestSummarizerSendsCompletedUpdatesToIntroduction(t *testing.T) {
	var payload struct {
		Messages []Message `json:"messages"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		_, _ = writer.Write([]byte(`{"choices":[{"message":{"content":"AI updates dominate, alongside a retirement notice."}}]}`))
	}))
	defer server.Close()
	summarizer, err := NewLLMSummarizer(SummarizerOptions{
		BaseURL: server.URL, Model: "nemotron-3-nano-4b", Temperature: 0.15,
		MaxTokens: 240, MaxSourceChars: 16_000, Timeout: time.Second,
		HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	updates := []UpdateDocument{
		{
			Title: "Azure AI capability", SourceURL: "https://example.com/first",
			Summary: "A new AI capability.",
		},
		{
			Title: "Retirement notice", SourceURL: "https://example.com/second",
			Summary: "An affected service will retire.",
		},
	}
	introduction, err := summarizer.IntroduceUpdates("Microsoft Azure Updates", "2026-W47", updates)
	if err != nil {
		t.Fatal(err)
	}
	if introduction != "AI updates dominate, alongside a retirement notice." {
		t.Fatalf("unexpected introduction %q", introduction)
	}
	if payload.Messages[0].Content != IntroductionPrompt {
		t.Fatalf("unexpected introduction prompt %q", payload.Messages[0].Content)
	}
	source := strings.Split(strings.Split(payload.Messages[1].Content, "<source>")[1], "</source>")[0]
	var document struct {
		Updates []string `json:"updates"`
	}
	if err := json.Unmarshal([]byte(source), &document); err != nil {
		t.Fatal(err)
	}
	if len(document.Updates) != 2 ||
		!strings.Contains(document.Updates[0], "Azure AI capability: A new AI capability.") ||
		!strings.Contains(document.Updates[1], "Retirement notice: An affected service will retire.") {
		t.Fatalf("unexpected introduction source: %+v", document.Updates)
	}
}

func TestIntroductionSourceIsBoundedAndRepresentsEveryUpdate(t *testing.T) {
	updates := make([]UpdateDocument, 5)
	for index := range updates {
		updates[index] = UpdateDocument{
			Title:     fmt.Sprintf("Update title %d", index),
			SourceURL: fmt.Sprintf("https://example.com/%d", index),
			Summary:   strings.Repeat(fmt.Sprintf("Long summary %d ", index), 20),
		}
	}
	source, err := IntroductionSourceFromUpdates("Microsoft Azure Updates", "2026-W47", updates, 220)
	if err != nil {
		t.Fatal(err)
	}
	if len([]rune(source)) > 220 {
		t.Fatalf("introduction source exceeds limit: %d", len([]rune(source)))
	}
	var document struct {
		Updates []string `json:"updates"`
	}
	if err := json.Unmarshal([]byte(source), &document); err != nil {
		t.Fatal(err)
	}
	if len(document.Updates) != len(updates) {
		t.Fatalf("represented %d of %d updates", len(document.Updates), len(updates))
	}
	for index, update := range document.Updates {
		if !strings.HasPrefix(update, fmt.Sprintf("Update title %d", index)) {
			t.Fatalf("update %d is missing: %q", index, update)
		}
	}
}

func TestIntroductionSourcePreservesSummariesAfterLongTitles(t *testing.T) {
	updates := make([]UpdateDocument, 180)
	for index := range updates {
		updates[index] = UpdateDocument{
			Title:   fmt.Sprintf("Long title %03d %s", index, strings.Repeat("x", 100)),
			Summary: fmt.Sprintf("Summary for update %d includes a retirement caveat.", index),
		}
	}
	source, err := IntroductionSourceFromUpdates("Microsoft Azure Updates", "2026-W47", updates, 16_000)
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Updates []string `json:"updates"`
	}
	if err := json.Unmarshal([]byte(source), &document); err != nil {
		t.Fatal(err)
	}
	if len(document.Updates) != len(updates) {
		t.Fatalf("represented %d of %d updates", len(document.Updates), len(updates))
	}
	for index, update := range document.Updates {
		if !strings.HasPrefix(update, fmt.Sprintf("Long title %03d", index)) {
			t.Fatalf("update %d title was lost: %q", index, update)
		}
		if !strings.Contains(update, ": Summary for update ") {
			t.Fatalf("update %d summary was lost: %q", index, update)
		}
	}
}

func createFeed(t *testing.T, root string) string {
	t.Helper()
	feed := filepath.Join(root, "feeds", "microsoft-azure-updates")
	if err := os.MkdirAll(filepath.Join(feed, "weeks"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, filepath.Join(feed, "feed.json"), map[string]any{
		"id": "microsoft-azure-updates", "url": "https://example.microsoft.com/feed",
	})
	return feed
}

func addEntry(t *testing.T, feed, key, revision, published, content, enriched string) string {
	t.Helper()
	publishedAt, err := time.Parse(time.RFC3339, published)
	if err != nil {
		t.Fatal(err)
	}
	year, week := publishedAt.ISOWeek()
	entry := filepath.Join(feed, "weeks", fmt.Sprintf("%d-W%02d", year, week), key)
	if err := os.MkdirAll(filepath.Join(entry, "revisions"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, filepath.Join(entry, "index.json"), map[string]any{
		"entry_key":        key,
		"current_revision": revision,
	})
	document := map[string]any{
		"title":        "New Azure capability",
		"url":          "https://azure.microsoft.com/updates?id=" + key,
		"published_at": publishedAt.Unix(),
		"summary":      "Feed summary.",
	}
	if content != "" {
		document["content"] = content
	}
	writeJSONFile(t, filepath.Join(entry, "revisions", revision+".json"), document)
	if enriched != "" {
		artifact := strings.Repeat("f", 64)
		if err := os.MkdirAll(filepath.Join(entry, "enrichments"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeJSONFile(t, filepath.Join(entry, "enrichment.json"), map[string]any{"current_artifact": artifact})
		writeJSONFile(t, filepath.Join(entry, "enrichments", artifact+".json"), map[string]any{
			"entry_revision": revision, "content": enriched,
		})
	}
	return entry
}

func writeJSONFile(t *testing.T, path string, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readJSONFile(t *testing.T, path string, value any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, value); err != nil {
		t.Fatal(err)
	}
}
