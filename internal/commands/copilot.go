package commands

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

// CopilotCmd groups all Copilot subcommands.
type CopilotCmd struct {
	Chat   CopilotChatCmd   `cmd:"" help:"Ask Copilot about your M365 content"`
	Agents CopilotAgentsCmd `cmd:"" help:"List available Copilot agents and selectors"`
}

// CopilotChatCmd searches internal M365 content using natural language.
type CopilotChatCmd struct {
	Message        string   `arg:"" help:"Natural language question about your M365 content" optional:""`
	ConversationID NonEmpty `help:"Conversation ID for follow-up queries" name:"conversation-id" optional:""`
	Agent          NonEmpty `help:"Copilot agent name or ID (resolved before chat)" name:"agent" optional:""`
	NoWebSearch    bool     `help:"Disable web search for Copilot grounding" name:"no-web-search"`
}

func (c *CopilotChatCmd) Run(ctx *Context) error {
	if err := ctx.checkQuestion(config.Copilot, c.Message); err != nil {
		return err
	}
	args := object{"enableWebSearch": !c.NoWebSearch}
	if c.Agent != "" {
		agents, _, err := fetchCopilotAgents(ctx)
		if err != nil {
			return fmt.Errorf("resolve agent %q: %w", c.Agent, err)
		}
		if args["agentId"], err = agents.find(string(c.Agent)); err != nil {
			return err
		}
	}
	return ctx.Chat(assistant{
		ask:         Operation{Service: config.Copilot, Tool: "copilot_chat", Summary: "copilot chat", Args: args},
		questionArg: "message",
		isTransient: isToolTimeout,
		parse:       parseCopilotReply,
	}, c.Message, c.ConversationID)
}

func isToolTimeout(err error) bool {
	toolErr, ok := errors.AsType[*mcp.ToolError](err)
	return ok && slices.ContainsFunc([]string{"timed out", "timed-out", "timeout"}, func(s string) bool {
		return strings.Contains(strings.ToLower(toolErr.Message), s)
	})
}

// parseCopilotReply reads a chat response, which is either an answer or the
// whole conversation so far. The conversation to continue is named by the
// response itself: an ID further down belongs to something the answer refers
// to, such as an email, and must not be mistaken for it.
func parseCopilotReply(data object) chatReply {
	reply := chatReply{extra: maps.Clone(data)}
	take := func(keys ...string) (first string) {
		for _, key := range keys {
			if s, _ := reply.extra[key].(string); first == "" {
				first = strings.TrimSpace(s)
			}
			delete(reply.extra, key)
		}
		return first
	}
	messages, isConversation := data["messages"].([]any)
	if isConversation {
		reply.conversationID = take("id")
	}
	reply.conversationID = cmp.Or(reply.conversationID, take("conversationId", "conversationID", "conversation_id"))
	// Bookkeeping says nothing more to people.
	take("@odata.context", "createdDateTime", "displayName", "messages", "state", "turnCount")

	for _, key := range []string{"message", "response", "answer", "content", "text"} {
		if text, _ := data[key].(string); strings.TrimSpace(text) != "" {
			reply.text = text
			delete(reply.extra, key)
			return reply
		}
	}
	if len(messages) > 0 {
		last, _ := messages[len(messages)-1].(object)
		text, _ := last["text"].(string)
		reply.text, reply.extra = strings.TrimSpace(text), nil
	}
	return reply
}

// CopilotAgentsCmd lists available Copilot agents and their chat selectors.
type CopilotAgentsCmd struct{}

func (c *CopilotAgentsCmd) Run(ctx *Context) error {
	_, rows, err := fetchCopilotAgents(ctx)
	if err != nil {
		return err
	}
	return ctx.Output.PrintList(output.CopilotAgents, rows)
}

// fetchCopilotAgents reads the catalog of agents that Copilot chat can target,
// and what is known of each. The Copilot server itself has none.
func fetchCopilotAgents(ctx *Context) (catalog, []object, error) {
	data, err := ctx.Do(Operation{Service: config.DASearch, Tool: "M365_Copilot_Get_Available_Agents", Summary: "list Copilot agents"})
	if err != nil {
		return catalog{}, nil, err
	}
	rows := output.ToRows(data, "availableAgents")
	if rows == nil {
		rows = output.ToRows(data, "agents")
	}
	agents, described := copilotAgents(rows)
	return agents, described, nil
}

func copilotAgents(rows []object) (catalog, []object) {
	agents := catalog{list: "a365 copilot agents"}
	var described []object
	for _, raw := range rows {
		row, field := object{}, map[string]string{}
		for _, key := range []string{"name", "selector", "agentId", "titleId", "titleName", "type", "developerName", "description", "version", "acquisitionState"} {
			field[key] = strings.TrimSpace(fmt.Sprint(cmp.Or(raw[key], any(""))))
			row[key] = field[key]
		}
		a := agent{ID: cmp.Or(field["selector"], field["agentId"]), TitleID: field["titleId"]}
		a.Name = cmp.Or(field["name"], field["titleName"], a.ID, a.TitleID)
		// A title can hold several agents, so it does not identify one: the
		// selector does, within it. Agents without one are told apart by name.
		isKnown := func(b agent) bool {
			return b.TitleID == a.TitleID && b.ID == a.ID && (b.Name == a.Name || a.TitleID != "" && a.ID != "")
		}
		if a.Name != "" && !slices.ContainsFunc(agents.agents, isKnown) {
			row["name"], row["selector"], row["agentId"] = a.Name, a.ID, a.ID
			agents.agents, described = append(agents.agents, a), append(described, row)
		}
	}
	for i, a := range agents.agents {
		uses := agents.uses(a.ID)
		maps.Copy(described[i], object{
			"sharedSelectorCount": uses, "sharedSelector": uses > 1, "targetable": uses == 1,
			"status": [...]string{"missing", "ok", "shared"}[min(uses, 2)],
		})
	}
	slices.SortStableFunc(described, func(a, b object) int {
		key := func(row object) string { return strings.ToLower(fmt.Sprint(row["name"], "\n", row["titleId"])) }
		return strings.Compare(key(a), key(b))
	})
	return agents, described
}
