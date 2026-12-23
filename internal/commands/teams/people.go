package teams

import (
	"fmt"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/output"
)

// TeamsMembersCmd lists the members of a team.
type TeamsMembersCmd struct {
	TeamID string `arg:"" help:"Team ID (GUID)"`
	Max    int    `help:"Maximum number of members to show" default:"100"`
}

func (c *TeamsMembersCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(teamsService, "ListTeamMembers", "list team members", map[string]any{
		"teamId": c.TeamID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintListFromData("members", output.MembersColumns, data, c.Max)
}

// TeamsPresenceCmd shows a user's Teams presence.
type TeamsPresenceCmd struct {
	User commands.NonEmpty `arg:"" optional:"" help:"User UPN or ID (default: you)"`
}

func (c *TeamsPresenceCmd) Run(ctx *commands.Context) error {
	args := map[string]any{}
	commands.SetNonEmpty(args, "user", c.User)
	data, err := ctx.Read(teamsService, "GetUserPresence", "get presence", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// TeamsDMCmd messages a user directly, creating the 1:1 chat if needed.
type TeamsDMCmd struct {
	User       string `arg:"" help:"Recipient UPN or ID"`
	Message    string `arg:"" optional:"" help:"Message text (optional with --file or --url)"`
	HTML       bool   `name:"html" help:"Send the message as HTML" optional:""`
	Importance string `help:"Message importance: normal, high, or urgent" enum:"normal,high,urgent" default:"normal"`
	Attachment `embed:""`
}

func (c *TeamsDMCmd) Run(ctx *commands.Context) error {
	if c.present() && (c.HTML || c.Importance != "normal") {
		return fmt.Errorf("--html and --importance apply only to text messages")
	}
	op, err := messageOperation(directMessages, c.Message, c.Attachment)
	if err != nil {
		return err
	}
	op.Args["userIdOrUpn"] = c.User
	op.Preview["recipientLength"] = len(c.User)
	if !c.present() {
		if c.HTML {
			op.Args["contentType"] = "html"
		}
		op.Args["importance"] = c.Importance
		op.Preview["importance"] = c.Importance
	}
	op.Action = "teams.dm"
	op.Summary = "send a direct message"
	op.Done = "Message sent"
	return ctx.Execute(op)
}

// TeamsMessageFormatsCmd prints the server's guide to rich message syntax
// (supported HTML, @mentions, Adaptive Cards).
type TeamsMessageFormatsCmd struct{}

func (c *TeamsMessageFormatsCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(teamsService, "GetRichMessageFormats", "get message formats", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// ChannelsRepliesCmd lists replies to a channel message.
type ChannelsRepliesCmd struct {
	TeamID    string            `arg:"" help:"Team ID"`
	ChannelID string            `arg:"" help:"Channel ID"`
	MessageID string            `arg:"" help:"Parent message ID"`
	Max       int               `help:"Replies per page (1-50)" default:"50"`
	Include   commands.NonEmpty `help:"Extra fields: attachments, reactions (comma-separated)" optional:""`
	NextLink  commands.NonEmpty `name:"next-link" help:"nextLink from a previous page" optional:""`
}

func (c *ChannelsRepliesCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"teamId":    c.TeamID,
		"channelId": c.ChannelID,
		"messageId": c.MessageID,
	}
	commands.SetNonEmpty(args, "include", c.Include)
	if c.NextLink != "" {
		args["nextLink"] = string(c.NextLink)
	} else if c.Max > 0 {
		args["maxReplies"] = c.Max
	}

	data, err := ctx.Read(teamsService, "ListChannelMessageReplies", "list message replies", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}
