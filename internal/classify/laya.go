package classify

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"unicode/utf8"
)

const (
	ProviderLaya  = "laya-cli"
	maxInputBytes = 4096
)

type Entry struct {
	Title   string
	Summary string
	Content string
}

type Result struct {
	State       string
	Area        string
	InputSHA256 string
}

type Classifier interface {
	Classify(context.Context, Entry) (Result, error)
}

type Laya struct {
	executable string
}

func NewLaya(executable string) (*Laya, error) {
	executable = strings.TrimSpace(executable)
	if executable == "" {
		return nil, errors.New("laya executable is required")
	}
	resolved, err := exec.LookPath(executable)
	if err != nil {
		return nil, fmt.Errorf("find laya executable %q: %w", executable, err)
	}
	return &Laya{executable: resolved}, nil
}

func (l *Laya) Classify(ctx context.Context, entry Entry) (Result, error) {
	input := Input(entry)
	if input == "" {
		return Result{}, errors.New("classification input is empty")
	}

	state, err := l.selectChoice(ctx, choicesJSON, input, ValidState, "state")
	if err != nil {
		return Result{}, err
	}
	area, err := l.selectChoice(ctx, areaChoicesJSON, input, ValidArea, "area")
	if err != nil {
		return Result{}, err
	}
	return Result{State: state, Area: area, InputSHA256: InputHash(input)}, nil
}

func (l *Laya) selectChoice(
	ctx context.Context,
	choicesJSON, input string,
	valid func(string) bool,
	field string,
) (string, error) {
	command := exec.CommandContext(
		ctx,
		l.executable,
		"--raw",
		choicesJSON,
		input,
	)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			return "", fmt.Errorf("run laya-cli for %s: %w", field, err)
		}
		return "", fmt.Errorf("run laya-cli for %s: %w: %s", field, err, message)
	}

	choice := strings.TrimSpace(stdout.String())
	if !valid(choice) {
		return "", fmt.Errorf("laya-cli returned invalid %s %q", field, choice)
	}
	return choice, nil
}

func Input(entry Entry) string {
	parts := make([]string, 0, 3)
	appendField := func(name, value string) {
		value = strings.Join(strings.Fields(value), " ")
		if value != "" {
			parts = append(parts, name+": "+value)
		}
	}
	appendField("Title", entry.Title)
	appendField("Summary", entry.Summary)
	if entry.Content != "" && entry.Content != entry.Summary {
		appendField("Content", entry.Content)
	}
	input := strings.Join(parts, "\n")
	if len(input) > maxInputBytes {
		input = input[:maxInputBytes]
		for !utf8.ValidString(input) {
			input = input[:len(input)-1]
		}
	}
	return strings.TrimSpace(input)
}

func InputHash(input string) string {
	sum := sha256.Sum256([]byte(input))
	return hex.EncodeToString(sum[:])
}
