package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/groovy-sky/reviewer/internal/classify"
	"github.com/groovy-sky/reviewer/internal/weeklyrss"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("generate-weekly-rss", flag.ContinueOnError)
	flags.SetOutput(stderr)
	sourceDirectory := ""
	week := ""
	output := ""
	contentDirectory := ""
	branch := ""
	classificationInput := ""
	classificationOutput := ""
	countOnly := false
	layaExecutable := env("REVIEWER_LAYA_EXECUTABLE", "")
	llmURL := env("REVIEWER_LLM_URL", "http://127.0.0.1:8080")
	model := env("REVIEWER_LLM_MODEL", "nemotron-3-nano-4b")
	apiKey := os.Getenv("REVIEWER_LLM_API_KEY")
	temperature := 0.15
	maxTokens := 320
	maxSourceChars := 16_000
	timeoutSeconds := 300.0
	stateReviewThreshold := 0.50
	flags.StringVar(&sourceDirectory, "source-directory", "", "checked-out rss/* archive branch")
	flags.StringVar(&week, "week", "", "ISO week in YYYY-Www format")
	flags.StringVar(&output, "output", "", "Markdown output file")
	flags.StringVar(&contentDirectory, "content-directory", "", "Hugo content root containing updates/")
	flags.StringVar(&branch, "branch", "", "source branch recorded in update tags")
	flags.StringVar(&classificationInput, "classification-input", "", "read precomputed state and area classifications")
	flags.StringVar(&classificationOutput, "classification-output", "", "write state and area classifications and exit")
	flags.BoolVar(&countOnly, "count", false, "print the number of announcements for the week without loading models")
	flags.StringVar(&layaExecutable, "laya", layaExecutable, "path to laya CLI for state and area classification")
	flags.StringVar(&llmURL, "llm-url", llmURL, "llama.cpp OpenAI-compatible base URL")
	flags.StringVar(&model, "model", model, "model alias exposed by llama.cpp")
	flags.StringVar(&apiKey, "llm-api-key", apiKey, "Bearer token for the LLM endpoint")
	flags.Float64Var(&temperature, "temperature", temperature, "generation temperature")
	flags.IntVar(&maxTokens, "max-tokens", maxTokens, "maximum tokens generated")
	flags.IntVar(&maxSourceChars, "max-source-chars", maxSourceChars, "maximum aggregate introduction source characters sent to the model")
	flags.Float64Var(&timeoutSeconds, "timeout", timeoutSeconds, "per-request timeout in seconds")
	flags.Float64Var(&stateReviewThreshold, "state-review-threshold", stateReviewThreshold, "review Laya state decisions below this probability with the LLM; 0 disables")
	flags.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: generate-weekly-rss [flags]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if countOnly {
		if flags.NArg() != 0 ||
			week == "" ||
			sourceDirectory == "" ||
			output != "" ||
			contentDirectory != "" ||
			classificationInput != "" ||
			classificationOutput != "" {
			_, _ = fmt.Fprintln(
				stderr,
				"error: --count requires --source-directory and --week and no output mode",
			)
			flags.Usage()
			return 2
		}
		_, announcements, err := weeklyrss.CollectAnnouncements(sourceDirectory, week)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		_, _ = fmt.Fprintln(stdout, len(announcements))
		return 0
	}
	if flags.NArg() != 0 ||
		week == "" ||
		(output == "" && classificationOutput == "") ||
		(classificationOutput == "" && contentDirectory == "") ||
		(classificationInput != "" && classificationOutput != "") ||
		(classificationInput == "" && sourceDirectory == "") ||
		(classificationOutput != "" && output != "") {
		_, _ = fmt.Fprintln(
			stderr,
			"error: render requires --week, --output, --content-directory plus either "+
				"--source-directory (and --laya for a non-empty feed) or "+
				"--classification-input; "+
				"--classification-output writes a classified cache instead",
		)
		flags.Usage()
		return 2
	}
	if temperature < 0 || temperature > 2 {
		_, _ = fmt.Fprintln(stderr, "error: --temperature must be between 0 and 2")
		return 2
	}
	if maxTokens <= 0 {
		_, _ = fmt.Fprintln(stderr, "error: --max-tokens must be greater than zero")
		return 2
	}
	if maxSourceChars <= 0 {
		_, _ = fmt.Fprintln(stderr, "error: --max-source-chars must be greater than zero")
		return 2
	}
	if timeoutSeconds <= 0 {
		_, _ = fmt.Fprintln(stderr, "error: --timeout must be greater than zero")
		return 2
	}
	if math.IsNaN(stateReviewThreshold) ||
		stateReviewThreshold < 0 ||
		stateReviewThreshold > 1 {
		_, _ = fmt.Fprintln(stderr, "error: --state-review-threshold must be between 0 and 1")
		return 2
	}

	var feedID string
	var announcements []weeklyrss.Announcement
	var err error
	if classificationInput != "" {
		cache, err := weeklyrss.LoadClassificationCache(classificationInput, week)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		feedID = cache.FeedID
		announcements = cache.Announcements
	} else {
		feedID, announcements, err = weeklyrss.CollectAnnouncements(sourceDirectory, week)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		if len(announcements) > 0 {
			if strings.TrimSpace(layaExecutable) == "" {
				_, _ = fmt.Fprintln(stderr, "error: --laya is required when announcements need classification")
				return 2
			}
			classifier, err := classify.NewLaya(layaExecutable)
			if err != nil {
				_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
				return 2
			}
			if err := weeklyrss.ClassifyAnnouncements(
				context.Background(),
				announcements,
				classifier,
				stderr,
			); err != nil {
				_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
				return 1
			}
		}
	}
	if classificationOutput != "" {
		if err := os.MkdirAll(filepath.Dir(classificationOutput), 0o755); err != nil {
			_, _ = fmt.Fprintf(stderr, "error: create classification directory: %v\n", err)
			return 1
		}
		if err := weeklyrss.SaveClassificationCache(
			classificationOutput,
			feedID,
			week,
			announcements,
		); err != nil {
			_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		_, _ = fmt.Fprintf(stdout, "wrote %s\n", classificationOutput)
		return 0
	}
	summarizer, err := weeklyrss.NewLLMSummarizer(weeklyrss.SummarizerOptions{
		BaseURL:        llmURL,
		Model:          model,
		APIKey:         apiKey,
		Temperature:    temperature,
		MaxTokens:      maxTokens,
		MaxSourceChars: maxSourceChars,
		Timeout:        time.Duration(timeoutSeconds * float64(time.Second)),
	})
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	if err := weeklyrss.ReviewStates(
		context.Background(),
		announcements,
		stateReviewThreshold,
		summarizer.DecideState,
		stderr,
	); err != nil {
		_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	if branch == "" {
		branch = "rss/" + feedID
	}
	if err := weeklyrss.PersistUpdateDocuments(
		contentDirectory,
		week,
		branch,
		announcements,
		summarizer.Summarize,
		stderr,
	); err != nil {
		_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	report, err := weeklyrss.RenderReportFromUpdates(
		feedID,
		week,
		contentDirectory,
		branch,
		summarizer.IntroduceUpdates,
		stderr,
	)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		_, _ = fmt.Fprintf(stderr, "error: create output directory: %v\n", err)
		return 1
	}
	if err := os.WriteFile(output, []byte(report), 0o644); err != nil {
		_, _ = fmt.Fprintf(stderr, "error: write %s: %v\n", output, err)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "wrote %s\n", output)
	return 0
}

func env(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
