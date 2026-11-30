package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/groovy-sky/reviewer/internal/sitecontent"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("build-site-content", flag.ContinueOnError)
	flags.SetOutput(stderr)
	siteRoot := flags.String("site-root", "site", "Hugo site root")
	var sources sourceFlags
	flags.Var(&sources, "source", "RSS source in branch=directory form; repeat for every feed")
	flags.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: build-site-content [flags]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 || len(sources) == 0 {
		_, _ = fmt.Fprintln(stderr, "error: at least one --source is required")
		flags.Usage()
		return 2
	}

	report, err := sitecontent.Assemble(*siteRoot, sources)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error: assemble site content: %v\n", err)
		return 1
	}
	for _, warning := range report.Warnings {
		_, _ = fmt.Fprintf(
			stderr,
			"warning: %s %s differs in %s; using %q from %s instead of %q from %s\n",
			warning.Filename,
			warning.IgnoredBranch,
			warning.Field,
			warning.SelectedValue,
			warning.SelectedBranch,
			warning.IgnoredValue,
			warning.IgnoredBranch,
		)
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		_, _ = fmt.Fprintf(stderr, "error: write report: %v\n", err)
		return 1
	}
	return 0
}

type sourceFlags []sitecontent.Source

func (sources *sourceFlags) String() string {
	values := make([]string, 0, len(*sources))
	for _, source := range *sources {
		values = append(values, source.Branch+"="+source.Directory)
	}
	return strings.Join(values, ",")
}

func (sources *sourceFlags) Set(value string) error {
	branch, directory, found := strings.Cut(value, "=")
	branch = strings.TrimSpace(branch)
	directory = strings.TrimSpace(directory)
	if !found || branch == "" || directory == "" {
		return errors.New("--source must use branch=directory")
	}
	*sources = append(*sources, sitecontent.Source{
		Branch:    branch,
		Directory: directory,
	})
	return nil
}
