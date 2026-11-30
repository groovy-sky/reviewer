package classify

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

const (
	StateGenerallyAvailable = "Generally Available"
	StatePreview            = "Preview"
	StateRetirement         = "Retirement"
	StateTutorial           = "Tutorial"
	StateOther              = "Other"
)

const (
	AreaAI                   = "AI"
	AreaDataAnalytics        = "Data Analytics"
	AreaDatabases            = "Databases"
	AreaCompute              = "Compute"
	AreaNetworking           = "Networking"
	AreaStorage              = "Storage"
	AreaSecurity             = "Security"
	AreaIdentity             = "Identity"
	AreaDevOps               = "DevOps"
	AreaApplicationPlatforms = "Application Platforms"
	AreaIntegration          = "Integration"
	AreaBusinessApplications = "Business Applications"
	AreaCollaboration        = "Collaboration"
	AreaDigitalWorkspaces    = "Digital Workspaces"
	AreaOperations           = "Operations"
	AreaGovernance           = "Governance"
	AreaCompliance           = "Compliance"
	AreaMigration            = "Migration"
	AreaHybridCloud          = "Hybrid Cloud"
	AreaIoT                  = "IoT"
	AreaOther                = "Other"
)

var choices = map[string]string{
	StateGenerallyAvailable: "The update says a service or feature is generally available, launched, or ready for production use.",
	StatePreview:            "The update says a service or feature is in public, private, limited, or beta preview.",
	StateRetirement:         "The update announces retirement, end of support, deprecation, removal, or shutdown.",
	StateTutorial:           "The update is a how-to guide, walkthrough, tutorial, or instructional article.",
	StateOther:              "The update is an announcement, editorial article, or other item that is not a lifecycle status.",
}

var choicesJSON = func() string {
	data, err := json.Marshal(choices)
	if err != nil {
		panic("classification choices must marshal: " + err.Error())
	}
	return string(data)
}()

var areaChoicesJSON = func() string {
	data, err := json.Marshal(map[string]string{
		AreaAI:                   "AI services, machine learning, models, copilots, or autonomous agents.",
		AreaDataAnalytics:        "Analytics, business intelligence, data processing, or analytical platforms.",
		AreaDatabases:            "Relational, document, graph, time-series, or other database platforms.",
		AreaCompute:              "Virtual machines, processors, accelerators, virtualization, containers, or compute infrastructure.",
		AreaNetworking:           "Networking, connectivity, routing, DNS, load balancing, or traffic delivery.",
		AreaStorage:              "Object, file, block, or archival storage, backup, and recovery.",
		AreaSecurity:             "Cybersecurity, threat protection, encryption, vulnerability management, or security operations.",
		AreaIdentity:             "Identity, access, authentication, authorization, directories, or credentials.",
		AreaDevOps:               "Software delivery, CI/CD, source control, infrastructure as code, or developer tooling.",
		AreaApplicationPlatforms: "Application, web, serverless, container, Kubernetes, or runtime hosting platforms.",
		AreaIntegration:          "Application integration, APIs, API management, messaging, eventing, or workflows.",
		AreaBusinessApplications: "Business applications, ERP, CRM, finance, sales, or other enterprise workloads.",
		AreaCollaboration:        "Team communication, meetings, messaging, shared work, or collaboration services.",
		AreaDigitalWorkspaces:    "Virtual desktops, endpoint experiences, employee workspaces, or managed devices.",
		AreaOperations:           "Cloud operations, monitoring, observability, availability, incident response, or management.",
		AreaGovernance:           "Policy, resource governance, cost management, architecture, or cloud strategy.",
		AreaCompliance:           "Regulatory compliance, privacy, audit, data residency, or sovereignty controls.",
		AreaMigration:            "Cloud migration, workload discovery, transfer, modernization, or replacement planning.",
		AreaHybridCloud:          "Hybrid cloud, multicloud, edge, or cross-environment services and management.",
		AreaIoT:                  "Connected devices, IoT platforms, edge telemetry, or device management.",
		AreaOther:                "The item does not fit another listed technical or business area.",
	})
	if err != nil {
		panic("area choices must marshal: " + err.Error())
	}
	return string(data)
}()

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

func ValidState(state string) bool {
	switch state {
	case StateGenerallyAvailable, StatePreview, StateRetirement, StateTutorial, StateOther:
		return true
	default:
		return false
	}
}

func ValidArea(area string) bool {
	switch area {
	case AreaAI, AreaDataAnalytics, AreaDatabases, AreaCompute, AreaNetworking,
		AreaStorage, AreaSecurity, AreaIdentity, AreaDevOps, AreaApplicationPlatforms,
		AreaIntegration, AreaBusinessApplications, AreaCollaboration,
		AreaDigitalWorkspaces, AreaOperations, AreaGovernance, AreaCompliance,
		AreaMigration, AreaHybridCloud, AreaIoT, AreaOther:
		return true
	default:
		return false
	}
}
