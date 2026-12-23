package teams

import (
	"fmt"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/output"
)

// ChannelsCmd groups channel subcommands.
type ChannelsCmd struct {
	List          ChannelsListCmd          `cmd:"" help:"List channels in a team"`
	Get           ChannelsGetCmd           `cmd:"" help:"Get a channel by ID"`
	Create        ChannelsCreateCmd        `cmd:"" help:"Create a standard channel"`
	CreatePrivate ChannelsCreatePrivateCmd `cmd:"" name:"create-private" help:"Create a private channel"`
	Update        ChannelsUpdateCmd        `cmd:"" help:"Update a channel"`
	Messages      ChannelsMessagesCmd      `cmd:"" help:"List messages in a channel"`
	Post          ChannelsPostCmd          `cmd:"" help:"Post a message or file to a channel"`
	Reply         ChannelsReplyCmd         `cmd:"" help:"Reply to a channel message"`
	Members       ChannelsListMembersCmd   `cmd:"" help:"List members of a channel"`
	AddMember     ChannelsAddMemberCmd     `cmd:"" name:"add-member" help:"Add a member to a channel"`
	UpdateMember  ChannelsUpdateMemberCmd  `cmd:"" name:"update-member" help:"Update a channel member's role"`
	Replies       ChannelsRepliesCmd       `cmd:"" help:"List replies to a channel message"`
	Files         ChannelsFilesCmd         `cmd:"" help:"List files shared in a channel"`
}

// ChannelsListCmd lists channels in a team.
type ChannelsListCmd struct {
	TeamID string `arg:"" help:"Team ID"`
	Max    int    `help:"Maximum number of results" default:"100"`
}

func (c *ChannelsListCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(teamsService, "ListChannels", "list channels", map[string]any{
		"teamId": c.TeamID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintListFromData("channels", output.ChannelsColumns, data, c.Max)
}

// ChannelsGetCmd gets a specific channel.
type ChannelsGetCmd struct {
	TeamID    string `arg:"" help:"Team ID"`
	ChannelID string `arg:"" help:"Channel ID"`
}

func (c *ChannelsGetCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(teamsService, "GetChannel", "get channel", map[string]any{
		"teamId":    c.TeamID,
		"channelId": c.ChannelID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// messagePaging is how the server pages chat and channel messages.
var messagePaging = commands.Paging{SizeArg: "top", MaxSize: 50, CursorArg: "nextLink"}

// ChannelsMessagesCmd lists messages in a channel.
type ChannelsMessagesCmd struct {
	TeamID    string `arg:"" help:"Team ID"`
	ChannelID string `arg:"" help:"Channel ID"`
	Max       int    `help:"Maximum number of messages" default:"20"`
}

func (c *ChannelsMessagesCmd) Run(ctx *commands.Context) error {
	page, err := ctx.ReadList(teamsService, "ListChannelMessages", "list channel messages", map[string]any{
		"teamId":    c.TeamID,
		"channelId": c.ChannelID,
	}, "messages", messagePaging, c.Max)
	if err != nil {
		return err
	}
	return ctx.Output.PrintPage("messages", output.MessagesColumns, page)
}

// ChannelsPostCmd posts a message to a channel.
type ChannelsPostCmd struct {
	TeamID     string `arg:"" help:"Team ID"`
	ChannelID  string `arg:"" help:"Channel ID"`
	Message    string `arg:"" optional:"" help:"Message text (optional with --file or --url)"`
	Attachment `embed:""`
}

func (c *ChannelsPostCmd) Run(ctx *commands.Context) error {
	op, err := messageOperation(channelMessages, c.Message, c.Attachment)
	if err != nil {
		return err
	}
	op.Args["teamId"], op.Preview["teamId"] = c.TeamID, c.TeamID
	op.Args["channelId"], op.Preview["channelId"] = c.ChannelID, c.ChannelID
	op.Action = "channels.post"
	op.Summary = fmt.Sprintf("post message to channel %s in team %s", c.ChannelID, c.TeamID)
	op.Done = "Message posted to channel"
	return ctx.Execute(op)
}

// ChannelsReplyCmd replies to a channel message.
type ChannelsReplyCmd struct {
	TeamID    string `arg:"" help:"Team ID"`
	ChannelID string `arg:"" help:"Channel ID"`
	MessageID string `arg:"" help:"Message ID to reply to"`
	Message   string `arg:"" help:"Reply text"`
}

func (c *ChannelsReplyCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"teamId":    c.TeamID,
		"channelId": c.ChannelID,
		"messageId": c.MessageID,
		"content":   c.Message,
	}

	return ctx.Execute(commands.Operation{
		Service: teamsService,
		Tool:    "ReplyToChannelMessage",
		Args:    args,
		Action:  "channels.reply",
		Summary: fmt.Sprintf("reply to message %s in channel %s", c.MessageID, c.ChannelID),
		Preview: map[string]any{
			"teamId":        c.TeamID,
			"channelId":     c.ChannelID,
			"messageId":     c.MessageID,
			"contentLength": len(c.Message),
		},
		Done: "Reply posted",
	})
}

// --- Channel management commands ---

// ChannelsCreateCmd creates a standard channel.
type ChannelsCreateCmd struct {
	TeamID      string `arg:"" help:"Team ID"`
	DisplayName string `arg:"" help:"Channel name"`
	Description string `help:"Channel description" optional:""`
}

func (c *ChannelsCreateCmd) Run(ctx *commands.Context) error {
	return createChannel(ctx, *c, false)
}

func createChannel(ctx *commands.Context, c ChannelsCreateCmd, private bool) error {
	args := map[string]any{
		"teamId":      c.TeamID,
		"displayName": c.DisplayName,
	}
	if c.Description != "" {
		args["description"] = c.Description
	}
	op := commands.Operation{
		Service: teamsService,
		Tool:    "CreateChannel",
		Args:    args,
		Action:  "channels.create",
		Summary: fmt.Sprintf("create channel %q in team %s", c.DisplayName, c.TeamID),
		Preview: map[string]any{
			"teamId":            c.TeamID,
			"displayName":       c.DisplayName,
			"descriptionLength": len(c.Description),
		},
		Done: "Channel created",
	}
	if private {
		args["membershipType"], op.Preview["membershipType"] = "private", "private"
		op.Action = "channels.create-private"
		op.Summary = fmt.Sprintf("create private channel %q in team %s", c.DisplayName, c.TeamID)
		op.Done = "Private channel created"
	}
	return ctx.Execute(op)
}

// ChannelsCreatePrivateCmd creates a private channel.
type ChannelsCreatePrivateCmd struct {
	ChannelsCreateCmd `embed:""`
}

func (c *ChannelsCreatePrivateCmd) Run(ctx *commands.Context) error {
	return createChannel(ctx, c.ChannelsCreateCmd, true)
}

// ChannelsUpdateCmd updates a channel's name or description.
type ChannelsUpdateCmd struct {
	TeamID      string            `arg:"" help:"Team ID"`
	ChannelID   string            `arg:"" help:"Channel ID"`
	DisplayName commands.NonEmpty `help:"New channel name" optional:""`
	Description *string           `help:"New channel description (empty to clear it)" optional:""`
}

func (c *ChannelsUpdateCmd) Run(ctx *commands.Context) error {
	args, err := commands.Changes(map[string]any{"teamId": c.TeamID, "channelId": c.ChannelID}, func(args map[string]any) {
		commands.SetNonEmpty(args, "displayName", c.DisplayName)
		commands.SetGiven(args, "description", c.Description)
	}, "--display-name or --description")
	if err != nil {
		return err
	}

	return ctx.Execute(commands.Operation{
		Service: teamsService,
		Tool:    "UpdateChannel",
		Args:    args,
		Action:  "channels.update",
		Summary: fmt.Sprintf("update channel %s in team %s", c.ChannelID, c.TeamID),
		Preview: map[string]any{
			"teamId":            c.TeamID,
			"channelId":         c.ChannelID,
			"displayName":       string(c.DisplayName),
			"descriptionLength": commands.Length(c.Description),
		},
		Done: "Channel updated",
	})
}

// --- Channel member commands ---

// ChannelsListMembersCmd lists members of a channel.
type ChannelsListMembersCmd struct {
	TeamID    string `arg:"" help:"Team ID"`
	ChannelID string `arg:"" help:"Channel ID"`
	Max       int    `help:"Maximum number of members" default:"100"`
}

func (c *ChannelsListMembersCmd) Run(ctx *commands.Context) error {
	page, err := ctx.ReadList(teamsService, "ListChannelMembers", "list channel members", map[string]any{
		"teamId":    c.TeamID,
		"channelId": c.ChannelID,
	}, "members", commands.Paging{SizeArg: "top", MaxSize: 100}, c.Max)
	if err != nil {
		return err
	}
	return ctx.Output.PrintPage("members", output.MembersColumns, page)
}

// ChannelsAddMemberCmd adds a member to a channel.
type ChannelsAddMemberCmd struct {
	TeamID    string `arg:"" help:"Team ID"`
	ChannelID string `arg:"" help:"Channel ID"`
	UserID    string `arg:"" help:"User UPN or ID to add"`
	Role      string `help:"Role to give: member or owner" enum:"member,owner" default:"member"`
}

func (c *ChannelsAddMemberCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"teamId":    c.TeamID,
		"channelId": c.ChannelID,
		"userId":    c.UserID,
		// Always sent: without a role the server adds an owner.
		"role": c.Role,
	}

	return ctx.Execute(commands.Operation{
		Service: teamsService,
		Tool:    "AddChannelMember",
		Args:    args,
		Action:  "channels.add-member",
		Summary: fmt.Sprintf("add %s to channel %s", c.Role, c.ChannelID),
		Preview: map[string]any{
			"teamId":                 c.TeamID,
			"channelId":              c.ChannelID,
			"memberIdentifierLength": len(c.UserID),
			"role":                   c.Role,
		},
		Done: fmt.Sprintf("Added to channel as %s", c.Role),
	})
}

// ChannelsUpdateMemberCmd updates a channel member's role.
type ChannelsUpdateMemberCmd struct {
	TeamID       string `arg:"" help:"Team ID"`
	ChannelID    string `arg:"" help:"Channel ID"`
	MembershipID string `arg:"" help:"Membership ID (from members list)"`
	Role         string `arg:"" help:"New role: owner or member" enum:"owner,member"`
}

func (c *ChannelsUpdateMemberCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"teamId":       c.TeamID,
		"channelId":    c.ChannelID,
		"membershipId": c.MembershipID,
		"role":         c.Role,
	}

	return ctx.Execute(commands.Operation{
		Service: teamsService,
		Tool:    "UpdateChannelMember",
		Args:    args,
		Action:  "channels.update-member",
		Summary: fmt.Sprintf("update member %s role to %s in channel %s", c.MembershipID, c.Role, c.ChannelID),
		Preview: map[string]any{
			"teamId":       c.TeamID,
			"channelId":    c.ChannelID,
			"membershipId": c.MembershipID,
			"role":         c.Role,
		},
		Done: "Channel member role updated",
	})
}
