package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/groovy-sky/reviewer/internal/weeklyrss"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("generate-monthly-rss", flag.ContinueOnError)
	flags.SetOutput(stderr)
	contentDirectory := ""
	branch := ""
	month := ""
	state := "all"
	output := ""
	flags.StringVar(&contentDirectory, "content-directory", "", "Hugo content root containing updates/")
	flags.StringVar(&branch, "branch", "", "source branch recorded in update tags")
	flags.StringVar(&month, "month", "", "calendar month in YYYY-MM format")
	flags.StringVar(&state, "state", state, "optional state filter (all, ga, preview, retirement, tutorial, other)")
	flags.StringVar(&output, "output", "", "optional Markdown output file (defaults to stdout)")
	flags.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: generate-monthly-rss [flags]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || contentDirectory == "" || branch == "" || month == "" {
		_, _ = fmt.Fprintln(
			stderr,
			"error: --content-directory, --branch, and --month are required",
		)
		flags.Usage()
		return 2
	}
	report, err := weeklyrss.RenderMonthlyReport(contentDirectory, month, branch, state)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
		var inputErr *weeklyrss.InputError
		if errors.As(err, &inputErr) {
			return 2
		}
		return 1
	}
	if output == "" {
		_, _ = io.WriteString(stdout, report)
		return 0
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
