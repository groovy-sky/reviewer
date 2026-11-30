package classify

import (
	"encoding/json"
	"strings"
)

type SummaryPrompt string

const (
	SummaryPromptDefault    SummaryPrompt = "default"
	SummaryPromptPreview    SummaryPrompt = "preview"
	SummaryPromptRetirement SummaryPrompt = "retirement"
)

type StateDefinition struct {
	Name          string        `json:"name"`
	Slug          string        `json:"slug"`
	Heading       string        `json:"heading"`
	Description   string        `json:"description"`
	SummaryPrompt SummaryPrompt `json:"summary_prompt"`
	// Color and DarkColor are the website fill colors for the light and dark
	// themes, written as #rrggbb.
	Color     string `json:"color"`
	DarkColor string `json:"dark_color"`
}

type AreaDefinition struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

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

var stateDefinitions = []StateDefinition{
	{
		Name:          StateGenerallyAvailable,
		Slug:          "ga",
		Heading:       "Generally Available",
		Description:   "The update says a service or feature is generally available, launched, or ready for production use.",
		SummaryPrompt: SummaryPromptDefault,
		Color:         "#c9efd2",
		DarkColor:     "#1f4a2d",
	},
	{
		Name:          StatePreview,
		Slug:          "preview",
		Heading:       "Preview",
		Description:   "The update says a service or feature is in public, private, limited, or beta preview.",
		SummaryPrompt: SummaryPromptPreview,
		Color:         "#ffe9a8",
		DarkColor:     "#5a4510",
	},
	{
		Name:          StateRetirement,
		Slug:          "retirement",
		Heading:       "Retirement",
		Description:   "The update announces retirement, end of support, deprecation, removal, or shutdown.",
		SummaryPrompt: SummaryPromptRetirement,
		Color:         "#ffc9c4",
		DarkColor:     "#5c2420",
	},
	{
		Name:          StateTutorial,
		Slug:          "tutorial",
		Heading:       "Tutorial",
		Description:   "The update is a how-to guide, walkthrough, tutorial, or instructional article.",
		SummaryPrompt: SummaryPromptDefault,
		Color:         "#c8e1ff",
		DarkColor:     "#1e3f66",
	},
	{
		Name:          StateOther,
		Slug:          "other",
		Heading:       "Other",
		Description:   "The update is an announcement, editorial article, or other item that is not a lifecycle status.",
		SummaryPrompt: SummaryPromptDefault,
		Color:         "#e3e5e8",
		DarkColor:     "#3a4049",
	},
}

var areaDefinitions = []AreaDefinition{
	{Name: AreaAI, Description: "AI services, machine learning, models, copilots, or autonomous agents."},
	{Name: AreaDataAnalytics, Description: "Analytics, business intelligence, data processing, or analytical platforms."},
	{Name: AreaDatabases, Description: "Relational, document, graph, time-series, or other database platforms."},
	{Name: AreaCompute, Description: "Virtual machines, processors, accelerators, virtualization, containers, or compute infrastructure."},
	{Name: AreaNetworking, Description: "Networking, connectivity, routing, DNS, load balancing, or traffic delivery."},
	{Name: AreaStorage, Description: "Object, file, block, or archival storage, backup, and recovery."},
	{Name: AreaSecurity, Description: "Cybersecurity, threat protection, encryption, vulnerability management, or security operations."},
	{Name: AreaIdentity, Description: "Identity, access, authentication, authorization, directories, or credentials."},
	{Name: AreaDevOps, Description: "Software delivery, CI/CD, source control, infrastructure as code, or developer tooling."},
	{Name: AreaApplicationPlatforms, Description: "Application, web, serverless, container, Kubernetes, or runtime hosting platforms."},
	{Name: AreaIntegration, Description: "Application integration, APIs, API management, messaging, eventing, or workflows."},
	{Name: AreaBusinessApplications, Description: "Business applications, ERP, CRM, finance, sales, or other enterprise workloads."},
	{Name: AreaCollaboration, Description: "Team communication, meetings, messaging, shared work, or collaboration services."},
	{Name: AreaDigitalWorkspaces, Description: "Virtual desktops, endpoint experiences, employee workspaces, or managed devices."},
	{Name: AreaOperations, Description: "Cloud operations, monitoring, observability, availability, incident response, or management."},
	{Name: AreaGovernance, Description: "Policy, resource governance, cost management, architecture, or cloud strategy."},
	{Name: AreaCompliance, Description: "Regulatory compliance, privacy, audit, data residency, or sovereignty controls."},
	{Name: AreaMigration, Description: "Cloud migration, workload discovery, transfer, modernization, or replacement planning."},
	{Name: AreaHybridCloud, Description: "Hybrid cloud, multicloud, edge, or cross-environment services and management."},
	{Name: AreaIoT, Description: "Connected devices, IoT platforms, edge telemetry, or device management."},
	{Name: AreaOther, Description: "The item does not fit another listed technical or business area."},
}

var (
	statesByName, statesBySlug = indexStates()
	areasByName                = indexAreas()
	choicesJSON                = mustChoicesJSON(stateDefinitions)
	areaChoicesJSON            = mustAreaChoicesJSON(areaDefinitions)
)

func StateDefinitions() []StateDefinition {
	return append([]StateDefinition(nil), stateDefinitions...)
}

func AreaDefinitions() []AreaDefinition {
	return append([]AreaDefinition(nil), areaDefinitions...)
}

func StateDefinitionFor(name string) (StateDefinition, bool) {
	definition, ok := statesByName[name]
	return definition, ok
}

func StateDefinitionForSlug(slug string) (StateDefinition, bool) {
	definition, ok := statesBySlug[slug]
	return definition, ok
}

func AreaDefinitionFor(name string) (AreaDefinition, bool) {
	definition, ok := areasByName[name]
	return definition, ok
}

func ValidState(state string) bool {
	_, ok := statesByName[state]
	return ok
}

func ValidArea(area string) bool {
	_, ok := areasByName[area]
	return ok
}

func indexStates() (map[string]StateDefinition, map[string]StateDefinition) {
	if len(stateDefinitions) == 0 {
		panic("state definitions are empty")
	}
	byName := make(map[string]StateDefinition, len(stateDefinitions))
	bySlug := make(map[string]StateDefinition, len(stateDefinitions))
	for _, definition := range stateDefinitions {
		validateStateDefinition(definition)
		if _, duplicate := byName[definition.Name]; duplicate {
			panic("duplicate state name " + definition.Name)
		}
		if _, duplicate := bySlug[definition.Slug]; duplicate {
			panic("duplicate state slug " + definition.Slug)
		}
		byName[definition.Name] = definition
		bySlug[definition.Slug] = definition
	}
	return byName, bySlug
}

func indexAreas() map[string]AreaDefinition {
	if len(areaDefinitions) == 0 {
		panic("area definitions are empty")
	}
	byName := make(map[string]AreaDefinition, len(areaDefinitions))
	for _, definition := range areaDefinitions {
		if strings.TrimSpace(definition.Name) == "" ||
			strings.TrimSpace(definition.Description) == "" {
			panic("area definitions require a name and description")
		}
		if _, duplicate := byName[definition.Name]; duplicate {
			panic("duplicate area name " + definition.Name)
		}
		byName[definition.Name] = definition
	}
	return byName
}

func validateStateDefinition(definition StateDefinition) {
	switch definition.SummaryPrompt {
	case SummaryPromptDefault, SummaryPromptPreview, SummaryPromptRetirement:
	default:
		panic("state " + definition.Name + " has an unsupported summary prompt")
	}
	if strings.TrimSpace(definition.Name) == "" ||
		strings.TrimSpace(definition.Slug) == "" ||
		strings.TrimSpace(definition.Heading) == "" ||
		strings.TrimSpace(definition.Description) == "" {
		panic("state definitions require a name, slug, heading, and description")
	}
	for _, value := range definition.Slug {
		if (value < 'a' || value > 'z') &&
			(value < '0' || value > '9') &&
			value != '-' {
			panic("state " + definition.Name + " has an invalid slug " + definition.Slug)
		}
	}
	if strings.HasPrefix(definition.Slug, "-") ||
		strings.HasSuffix(definition.Slug, "-") {
		panic("state " + definition.Name + " has an invalid slug " + definition.Slug)
	}
	if !validHexColor(definition.Color) || !validHexColor(definition.DarkColor) {
		panic("state " + definition.Name + " requires #rrggbb colors")
	}
}

func validHexColor(value string) bool {
	if len(value) != 7 || value[0] != '#' {
		return false
	}
	for _, digit := range value[1:] {
		if (digit < '0' || digit > '9') && (digit < 'a' || digit > 'f') {
			return false
		}
	}
	return true
}

func mustChoicesJSON(definitions []StateDefinition) string {
	choices := make(map[string]string, len(definitions))
	for _, definition := range definitions {
		choices[definition.Name] = definition.Description
	}
	return mustMarshal(choices)
}

func mustAreaChoicesJSON(definitions []AreaDefinition) string {
	choices := make(map[string]string, len(definitions))
	for _, definition := range definitions {
		choices[definition.Name] = definition.Description
	}
	return mustMarshal(choices)
}

func mustMarshal(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic("taxonomy choices must marshal: " + err.Error())
	}
	return string(data)
}
