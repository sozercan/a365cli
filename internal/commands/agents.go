package commands

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// agent is something a chat can address.
type agent struct {
	// ID is what the server takes to address the agent. It may be missing, or
	// shared with other agents, which then cannot be addressed.
	ID string
	// Name is its display name, which need not be unique.
	Name string
	// TitleID is the app package the agent came in, if known. A package can
	// hold several agents.
	TitleID string
}

// catalog holds the agents of one service. Copilot and Work IQ each have their
// own, but look agents up alike.
type catalog struct {
	list   string // the command that lists the agents
	agents []agent
}

// uses counts the agents with an ID.
func (c catalog) uses(id string) int {
	if id == "" {
		return 0
	}
	return len(filter(c.agents, func(a agent) bool { return a.ID == id }))
}

// find returns the ID of the one agent that a query refers to.
func (c catalog) find(query string) (string, error) {
	query = strings.TrimSpace(query)
	matches := c.match(query)
	if len(matches) == 0 {
		return "", c.unknown(query)
	}
	id := matches[0].ID
	ambiguous := slices.ContainsFunc(matches, func(a agent) bool { return a.ID != id }) || id == "" && len(matches) > 1
	switch uses := c.uses(id); {
	case ambiguous:
		return "", fmt.Errorf("agent %q is ambiguous; matches: %s. Use an exact name or ID, or run '%s'", query, c.labels(matches), c.list)
	case uses == 0:
		return "", fmt.Errorf("agent %q has no ID that chat could use; see '%s'", query, c.list)
	case uses > 1:
		sharing := filter(c.agents, func(a agent) bool { return a.ID == id })
		return "", fmt.Errorf("agent %q cannot be targeted: its ID is shared by %d agents (%s); see '%s'", query, uses, c.labels(sharing), c.list)
	}
	return id, nil
}

// match returns the agents a query refers to: those with exactly that ID, else
// that name, that name in another case, or that package; failing those, the
// ones with a name, ID, or package starting with it.
func (c catalog) match(query string) []agent {
	hasPrefix := func(s string) bool { return len(s) >= len(query) && strings.EqualFold(s[:len(query)], query) }
	for _, matches := range []func(agent) bool{
		func(a agent) bool { return a.ID == query },
		func(a agent) bool { return a.Name == query },
		func(a agent) bool { return strings.EqualFold(a.Name, query) },
		func(a agent) bool { return a.TitleID == query },
		func(a agent) bool { return hasPrefix(a.Name) || hasPrefix(a.ID) || hasPrefix(a.TitleID) },
	} {
		if found := filter(c.agents, matches); len(found) > 0 {
			return found
		}
	}
	return nil
}

// unknown suggests the agents that have the query somewhere in their name, or
// else says which there are.
func (c catalog) unknown(query string) error {
	similar := filter(c.agents, func(a agent) bool {
		return strings.Contains(strings.ToLower(a.Name+"\n"+a.ID+"\n"+a.TitleID), strings.ToLower(query))
	})
	if len(similar) > 0 {
		return fmt.Errorf("unknown agent %q. Suggestions: %s. Run '%s' to list all", query, c.labels(similar), c.list)
	}
	return fmt.Errorf("unknown agent %q; available: %s. See '%s'", query, c.labels(c.agents), c.list)
}

// labels names some agents, each with what else chat takes for it.
func (c catalog) labels(agents []agent) string {
	var labels []string
	for _, a := range agents {
		label := a.Name
		if a.ID != "" && a.ID != a.Name {
			label = fmt.Sprintf("%s [%s]", a.Name, a.ID)
		}
		labels = append(labels, label)
	}
	slices.SortFunc(labels, func(a, b string) int { return cmp.Compare(strings.ToLower(a), strings.ToLower(b)) })
	labels = slices.Compact(labels)
	const limit = 6
	if more := len(labels) - limit; more > 0 {
		labels = append(labels[:limit], fmt.Sprintf("+%d more", more))
	}
	return strings.Join(labels, ", ")
}

func filter[T any](items []T, keep func(T) bool) []T {
	var kept []T
	for _, item := range items {
		if keep(item) {
			kept = append(kept, item)
		}
	}
	return kept
}
