package commands

import "strings"

// AgentName is what an agent can be called on the command line. Copilot and
// Work IQ each have their own catalog of agents, but look them up alike.
type AgentName struct {
	// ID is what the server takes to address the agent.
	ID string
	// Name is its display name, which need not be unique.
	Name string
	// TitleID is the app package the agent came in, if known. A package can
	// hold several agents.
	TitleID string
}

// MatchAgents returns the positions of the agents a query refers to: those
// with exactly that ID, else that name, that name in another case, or that
// package; failing those, the ones with a name, ID, or package starting with
// it. It is empty when there are none. The caller decides what several mean.
func MatchAgents(agents []AgentName, query string) []int {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}
	hasPrefix := func(s string) bool {
		return len(s) >= len(query) && strings.EqualFold(s[:len(query)], query)
	}
	for _, matches := range []func(AgentName) bool{
		func(a AgentName) bool { return a.ID == query },
		func(a AgentName) bool { return a.Name == query },
		func(a AgentName) bool { return strings.EqualFold(a.Name, query) },
		func(a AgentName) bool { return a.TitleID == query },
		func(a AgentName) bool { return hasPrefix(a.Name) || hasPrefix(a.ID) || hasPrefix(a.TitleID) },
	} {
		var found []int
		for i, agent := range agents {
			if matches(agent) {
				found = append(found, i)
			}
		}
		if len(found) > 0 {
			return found
		}
	}
	return nil
}
