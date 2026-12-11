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
	data, err := ctx.CallToolData(teamsEndpoint(), "ListTeamMembers", "list team members", map[string]any{
		"teamId": c.TeamID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintListFromData("members", output.MembersColumns, data, c.Max, "members", "value")
}

// TeamsPresenceCmd shows a user's Teams presence.
type TeamsPresenceCmd struct {
	User string `arg:"" optional:"" help:"User UPN or ID (default: you)"`
}

func (c *TeamsPresenceCmd) Run(ctx *commands.Context) error {
	args := map[string]any{}
	if c.User != "" {
		args["user"] = c.User
	}
	data, err := ctx.CallToolData(teamsEndpoint(), "GetUserPresence", "get presence", args)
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
	sendsFile := c.present()
	if sendsFile && (c.HTML || c.Importance != "normal") {
		return fmt.Errorf("--html and --importance apply only to text messages")
	}

	toolName := "SendMessageToUser"
	args := map[string]any{"userIdOrUpn": c.User}
	var display map[string]any
	if sendsFile {
		toolName = "SendFileToUser"
		var err error
		display, err = addFileArgs(args, c.Attachment, c.Message)
		if err != nil {
			return err
		}
	} else {
		if c.Message == "" {
			return fmt.Errorf("pass a message, or --file/--url to send a file")
		}
		if c.Name != "" {
			return fmt.Errorf("--name applies only to --file uploads")
		}
		args["content"] = c.Message
		if c.HTML {
			args["contentType"] = "html"
		}
		if c.Importance != "normal" {
			args["importance"] = c.Importance
		}
		display = map[string]any{"contentLength": len(c.Message), "importance": c.Importance}
	}

	if ctx.DryRun {
		display["action"] = "teams.dm"
		display["recipientLength"] = len(c.User)
		return ctx.ValidateDryRun(teamsEndpoint(), toolName, "send a direct message", display, args)
	}

	data, err := ctx.CallToolData(teamsEndpoint(), toolName, "send direct message", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Message sent", data)
}

// TeamsMessageFormatsCmd prints the server's guide to rich message syntax
// (supported HTML, @mentions, Adaptive Cards).
type TeamsMessageFormatsCmd struct{}

func (c *TeamsMessageFormatsCmd) Run(ctx *commands.Context) error {
	data, err := ctx.CallToolData(teamsEndpoint(), "GetRichMessageFormats", "get message formats", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// ChannelsRepliesCmd lists replies to a channel message.
type ChannelsRepliesCmd struct {
	TeamID    string `arg:"" help:"Team ID"`
	ChannelID string `arg:"" help:"Channel ID"`
	MessageID string `arg:"" help:"Parent message ID"`
	Max       int    `help:"Replies per page (1-50)" default:"50"`
	Include   string `help:"Extra fields: attachments, reactions (comma-separated)" optional:""`
	NextLink  string `name:"next-link" help:"nextLink from a previous page" optional:""`
}

func (c *ChannelsRepliesCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"teamId":    c.TeamID,
		"channelId": c.ChannelID,
		"messageId": c.MessageID,
	}
	if c.Include != "" {
		args["include"] = c.Include
	}
	if c.NextLink != "" {
		args["nextLink"] = c.NextLink
	} else if c.Max > 0 && c.Max != 50 {
		args["maxReplies"] = c.Max
	}

	data, err := ctx.CallToolData(teamsEndpoint(), "ListChannelMessageReplies", "list message replies", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}
