package teams

import (
	"fmt"
	"maps"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/output"
)

// SearchCmd searches Teams messages.
type SearchCmd struct {
	Query string `arg:"" help:"Search query (KQL syntax: keywords, from:user, sent>=date)"`
	Size  int    `help:"Maximum number of results" default:"25" name:"max"`
}

// maxSearchPage is the most results the server returns per request.
const maxSearchPage = 25

func (c *SearchCmd) Run(ctx *commands.Context) error {
	limit := c.Size
	if limit <= 0 {
		limit = maxSearchPage
	}
	rows := []map[string]any{}
	for len(rows) < limit {
		size := min(limit-len(rows), maxSearchPage)
		args := map[string]any{"queryString": c.Query, "size": size}
		if len(rows) > 0 {
			args["from"] = len(rows)
		}
		data, err := ctx.Read(teamsService, "SearchTeamMessagesQueryParameters", "search", args)
		if err != nil {
			return err
		}
		hits, ok := searchHits(data)
		if !ok {
			if len(rows) > 0 {
				return fmt.Errorf("search: unexpected response after %d results", len(rows))
			}
			return ctx.Output.PrintItem(data)
		}
		rows = append(rows, hits...)
		if len(hits) < size {
			break
		}
	}
	return ctx.Output.PrintList("results", output.SearchColumns, rows[:min(len(rows), limit)])
}

// searchHits returns the messages in a search response, which is either flat
// ({hits: [...]}) or a Graph Search response ({results: [{hitsContainers:
// [{hits: [...]}]}]}). ok is false when it is neither; a search that matched
// nothing is ok, with no messages.
func searchHits(data map[string]any) (messages []map[string]any, ok bool) {
	if hits := output.ToRows(data, "hits"); hits != nil {
		return flattenHits(hits), true
	}
	results := output.ToRows(data, "results")
	if results == nil {
		return nil, false
	}
	for _, result := range results {
		containers, isGraph := result["hitsContainers"]
		if !isGraph {
			return nil, false
		}
		if containers == nil {
			continue
		}
		for _, container := range output.ToRows(result, "hitsContainers") {
			messages = append(messages, flattenHits(output.ToRows(container, "hits"))...)
		}
	}
	return messages, true
}

// flattenHits turns search hits into messages: each hit wraps its message in
// "resource" and adds a summary of the match.
func flattenHits(hits []map[string]any) []map[string]any {
	messages := make([]map[string]any, 0, len(hits))
	for _, hit := range hits {
		resource, wrapped := hit["resource"].(map[string]any)
		if !wrapped {
			messages = append(messages, hit)
			continue
		}
		message := maps.Clone(resource)
		if summary, ok := hit["summary"]; ok {
			message["summary"] = summary
		}
		messages = append(messages, message)
	}
	return messages
}

// SearchNLCmd searches Teams messages using natural language.
type SearchNLCmd struct {
	Query          string            `arg:"" help:"Natural language query (e.g. 'my chats with John about budget')"`
	ConversationID commands.NonEmpty `help:"Existing conversation ID for follow-up queries" optional:""`
}

func (c *SearchNLCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"message": c.Query,
	}
	commands.SetNonEmpty(args, "conversationId", c.ConversationID)

	data, err := ctx.Read(teamsService, "SearchTeamsMessages", "search", args)
	if err != nil {
		return err
	}

	// Natural language search returns a Copilot reply + chatIds
	return ctx.Output.PrintItem(data)
}
