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
	list := output.Page{Rows: []map[string]any{}}
	for {
		size := min(limit-len(list.Rows), maxSearchPage)
		args := map[string]any{"queryString": c.Query, "size": size}
		if len(list.Rows) > 0 {
			args["from"] = len(list.Rows)
		}
		data, err := ctx.Read(teamsService, "SearchTeamMessagesQueryParameters", "search", args)
		if err != nil {
			return err
		}
		page, ok := searchHits(data)
		if !ok {
			if len(list.Rows) > 0 {
				return fmt.Errorf("search: unexpected response after %d results", len(list.Rows))
			}
			return ctx.Output.PrintItem(data)
		}
		list.Rows, list.Truncated = append(list.Rows, page.Rows...), page.Truncated
		if len(list.Rows) >= limit || len(page.Rows) == 0 || (len(page.Rows) < size && !page.Truncated) {
			return ctx.Output.PrintPage("results", output.SearchColumns, list.Limit(limit))
		}
	}
}

// searchHits returns the messages in a search response, which is either flat
// ({hits: [...]}) or a Graph Search response ({results: [{hitsContainers:
// [{hits: [...], moreResultsAvailable}]}]}). ok is false when it is neither; a
// search that matched nothing is ok, with no messages.
func searchHits(data map[string]any) (page output.Page, ok bool) {
	add := func(holder map[string]any) {
		page.Rows = append(page.Rows, flattenHits(output.ToRows(holder, "hits"))...)
		if more, _ := holder["moreResultsAvailable"].(bool); more {
			page.Truncated = true
		}
	}
	if output.ToRows(data, "hits") != nil {
		add(data)
		return page, true
	}
	results := output.ToRows(data, "results")
	if results == nil {
		return page, false
	}
	for _, result := range results {
		if _, isGraph := result["hitsContainers"]; !isGraph {
			return output.Page{}, false
		}
		for _, container := range output.ToRows(result, "hitsContainers") {
			add(container)
		}
	}
	return page, true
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
