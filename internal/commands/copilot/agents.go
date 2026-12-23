package copilot

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/output"
)

const copilotAvailableAgentsTool = "M365_Copilot_Get_Available_Agents"

// CopilotAgentsCmd lists available Copilot agents and their chat selectors.
type CopilotAgentsCmd struct{}

type agentInfo struct {
	Name             string
	Selector         string
	TitleID          string
	TitleName        string
	Type             string
	DeveloperName    string
	Description      string
	Version          string
	AcquisitionState string
	// SelectorUses counts the agents with this selector, including this one.
	SelectorUses int
}

// agentStatus says whether chat can address an agent. It takes a selector that
// no other agent has.
type agentStatus string

const (
	agentTargetable agentStatus = "ok"
	agentShared     agentStatus = "shared"
	agentNoSelector agentStatus = "missing"
)

func (a agentInfo) status() agentStatus {
	switch {
	case a.Selector == "":
		return agentNoSelector
	case a.SelectorUses > 1:
		return agentShared
	default:
		return agentTargetable
	}
}

func (c *CopilotAgentsCmd) Run(ctx *commands.Context) error {
	agents, err := fetchAvailableAgents(ctx)
	if err != nil {
		return err
	}
	return ctx.Output.PrintList("agents", output.CopilotAgentColumns, agentRows(agents))
}

// agentsService lists the agents that Copilot chat can target. The Copilot
// server itself has no such tool.
var agentsService = config.MustService("dasearch")

func fetchAvailableAgents(ctx *commands.Context) ([]agentInfo, error) {
	data, err := ctx.Read(agentsService, copilotAvailableAgentsTool, "list Copilot agents", map[string]any{})
	if err != nil {
		return nil, err
	}

	return normalizeAvailableAgents(data), nil
}

func normalizeAvailableAgents(data map[string]any) []agentInfo {
	rows := output.ToRows(data, "availableAgents")
	if rows == nil {
		rows = output.ToRows(data, "agents")
	}

	agents := make([]agentInfo, 0, len(rows))
	seen := map[agentIdentity]struct{}{}
	for _, row := range rows {
		agent := normalizeAgentRow(row)
		if agent.Name == "" {
			continue // the row has nothing to identify an agent by
		}
		key := agent.identity()
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		agents = append(agents, agent)
	}

	uses := map[string]int{}
	for _, agent := range agents {
		uses[agent.Selector]++
	}
	for i := range agents {
		if agents[i].Selector != "" {
			agents[i].SelectorUses = uses[agents[i].Selector]
		}
	}

	sort.Slice(agents, func(i, j int) bool {
		left, right := strings.ToLower(agents[i].Name), strings.ToLower(agents[j].Name)
		if left != right {
			return left < right
		}
		return agents[i].TitleID < agents[j].TitleID
	})

	return agents
}

// normalizeAgentRow reads a catalog row. The agent's name is empty only if the
// row holds no name, selector, or title at all.
func normalizeAgentRow(row map[string]any) agentInfo {
	selector := strings.TrimSpace(stringValue(row, "selector"))
	if selector == "" {
		selector = strings.TrimSpace(stringValue(row, "agentId"))
	}

	name := strings.TrimSpace(stringValue(row, "name"))
	titleName := strings.TrimSpace(stringValue(row, "titleName"))
	if name == "" {
		name = titleName
	}
	if name == "" {
		name = selector
	}
	if name == "" {
		name = strings.TrimSpace(stringValue(row, "titleId"))
	}

	return agentInfo{
		Name:             name,
		Selector:         selector,
		TitleID:          strings.TrimSpace(stringValue(row, "titleId")),
		TitleName:        titleName,
		Type:             strings.TrimSpace(stringValue(row, "type")),
		DeveloperName:    strings.TrimSpace(stringValue(row, "developerName")),
		Description:      strings.TrimSpace(stringValue(row, "description")),
		Version:          strings.TrimSpace(stringValue(row, "version")),
		AcquisitionState: strings.TrimSpace(stringValue(row, "acquisitionState")),
	}
}

// agentIdentity tells catalog rows apart. A title is a package that can hold
// several agents, so it does not identify one: the selector does, within it.
// Agents without a selector are told apart by name.
type agentIdentity struct{ titleID, selector, name string }

func (a agentInfo) identity() agentIdentity {
	id := agentIdentity{titleID: a.TitleID, selector: a.Selector}
	if a.TitleID == "" || a.Selector == "" {
		id.name = a.Name
	}
	return id
}

func stringValue(row map[string]any, key string) string {
	value, ok := row[key]
	if !ok || value == nil {
		return ""
	}
	s, ok := value.(string)
	if ok {
		return s
	}
	return fmt.Sprintf("%v", value)
}

func agentRows(agents []agentInfo) []map[string]any {
	rows := make([]map[string]any, 0, len(agents))
	for _, agent := range agents {
		status := agent.status()
		rows = append(rows, map[string]any{
			"name":                agent.Name,
			"selector":            agent.Selector,
			"agentId":             agent.Selector,
			"titleId":             agent.TitleID,
			"titleName":           agent.TitleName,
			"type":                agent.Type,
			"developerName":       agent.DeveloperName,
			"description":         agent.Description,
			"version":             agent.Version,
			"acquisitionState":    agent.AcquisitionState,
			"sharedSelector":      status == agentShared,
			"sharedSelectorCount": agent.SelectorUses,
			"targetable":          status == agentTargetable,
			"status":              string(status),
		})
	}
	return rows
}

func resolveAgentForChat(ctx *commands.Context, value commands.NonEmpty) (string, error) {
	query := strings.TrimSpace(string(value))
	if query == "" {
		return "", nil
	}

	agents, err := fetchAvailableAgents(ctx)
	if err != nil {
		return "", fmt.Errorf("resolve Copilot agent %q: %w", query, err)
	}

	agent, err := resolveAgent(agents, query)
	if err != nil {
		return "", err
	}
	return agent.Selector, nil
}

func resolveAgent(agents []agentInfo, query string) (agentInfo, error) {
	names := make([]commands.AgentName, len(agents))
	for i, agent := range agents {
		names[i] = commands.AgentName{ID: agent.Selector, Name: agent.Name, TitleID: agent.TitleID}
	}
	var matches []agentInfo
	sameSelector := true
	for _, i := range commands.MatchAgents(names, query) {
		matches = append(matches, agents[i])
		sameSelector = sameSelector && agents[i].Selector == matches[0].Selector
	}
	switch {
	case len(matches) == 0:
		return agentInfo{}, unknownAgentError(query, agents)
	case len(matches) > 1 && (!sameSelector || matches[0].Selector == ""):
		return agentInfo{}, ambiguousAgentError(query, matches)
	}

	agent := matches[0]
	switch agent.status() {
	case agentNoSelector:
		return agentInfo{}, fmt.Errorf("copilot agent %q does not expose a usable chat selector. Run 'a365 copilot agents' to inspect available selectors", query)
	case agentShared:
		shared := sharedSelectorAgents(agents, agent.Selector)
		return agentInfo{}, fmt.Errorf(
			"copilot agent %q resolves to shared selector %q, which is used by %d agents (%s). Individual targeting is not available for this selector; run 'a365 copilot agents' to inspect available selectors",
			query,
			agent.Selector,
			len(shared),
			joinAgentNames(shared, 6),
		)
	}
	return agent, nil
}

func ambiguousAgentError(query string, matches []agentInfo) error {
	return fmt.Errorf(
		"copilot agent %q is ambiguous; matches: %s. Use an exact name or selector, or run 'a365 copilot agents' to list available selectors",
		query,
		joinAgentChoices(matches, 6),
	)
}

func unknownAgentError(query string, agents []agentInfo) error {
	suggestions := suggestAgents(query, agents, 5)
	if len(suggestions) == 0 {
		return fmt.Errorf("unknown Copilot agent %q. Run 'a365 copilot agents' to list available selectors", query)
	}
	return fmt.Errorf(
		"unknown Copilot agent %q. Suggestions: %s. Run 'a365 copilot agents' to list available selectors",
		query,
		strings.Join(suggestions, ", "),
	)
}

func sharedSelectorAgents(catalog []agentInfo, selector string) []agentInfo {
	var shared []agentInfo
	for _, agent := range catalog {
		if agent.Selector == selector {
			shared = append(shared, agent)
		}
	}
	return shared
}

func joinAgentChoices(agents []agentInfo, limit int) string {
	return joinDistinct(agents, formatAgentChoice, limit)
}

func joinAgentNames(agents []agentInfo, limit int) string {
	return joinDistinct(agents, func(a agentInfo) string { return a.Name }, limit)
}

func joinDistinct(agents []agentInfo, label func(agentInfo) string, limit int) string {
	labels := make([]string, 0, len(agents))
	for _, agent := range agents {
		if l := label(agent); !slices.Contains(labels, l) {
			labels = append(labels, l)
		}
	}
	sort.Slice(labels, func(i, j int) bool {
		return strings.ToLower(labels[i]) < strings.ToLower(labels[j])
	})
	return joinLimited(labels, limit)
}

func joinLimited(values []string, limit int) string {
	if len(values) == 0 {
		return ""
	}
	if limit <= 0 || len(values) <= limit {
		return strings.Join(values, ", ")
	}
	return strings.Join(values[:limit], ", ") + fmt.Sprintf(", +%d more", len(values)-limit)
}

func formatAgentChoice(agent agentInfo) string {
	switch {
	case agent.Selector == "" || agent.Selector == agent.Name:
		return agent.Name
	case agent.status() == agentShared:
		return fmt.Sprintf("%s [%s, shared]", agent.Name, agent.Selector)
	default:
		return fmt.Sprintf("%s [%s]", agent.Name, agent.Selector)
	}
}

func suggestAgents(query string, agents []agentInfo, limit int) []string {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return nil
	}

	type suggestion struct {
		label string
		score int
	}

	best := map[string]int{}
	for _, agent := range agents {
		label := formatAgentChoice(agent)
		score := suggestionScore(query, agent)
		if score == 0 {
			continue
		}
		if prev, ok := best[label]; !ok || score > prev {
			best[label] = score
		}
	}

	suggestions := make([]suggestion, 0, len(best))
	for label, score := range best {
		suggestions = append(suggestions, suggestion{label: label, score: score})
	}
	if len(suggestions) == 0 {
		return nil
	}

	sort.Slice(suggestions, func(i, j int) bool {
		if suggestions[i].score != suggestions[j].score {
			return suggestions[i].score > suggestions[j].score
		}
		return strings.ToLower(suggestions[i].label) < strings.ToLower(suggestions[j].label)
	})

	if limit > 0 && len(suggestions) > limit {
		suggestions = suggestions[:limit]
	}

	labels := make([]string, 0, len(suggestions))
	for _, suggestion := range suggestions {
		labels = append(labels, suggestion.label)
	}
	return labels
}

func suggestionScore(query string, agent agentInfo) int {
	best := 0
	for _, candidate := range []string{agent.Name, agent.Selector, agent.TitleID} {
		candidate = strings.ToLower(candidate)
		if candidate == "" {
			continue
		}
		switch {
		case candidate == query:
			if best < 100 {
				best = 100
			}
		case strings.HasPrefix(candidate, query):
			if best < 80 {
				best = 80
			}
		case strings.Contains(candidate, query):
			if best < 60 {
				best = 60
			}
		}
	}
	if best == 0 {
		return 0
	}
	if agent.status() == agentShared {
		best -= 1
	} else {
		best += 1
	}
	return best
}
