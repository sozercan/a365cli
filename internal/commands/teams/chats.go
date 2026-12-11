package teams

import (
	"fmt"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/output"
)

// ChatsCmd groups chat subcommands.
type ChatsCmd struct {
	List          ChatsListCmd          `cmd:"" help:"List recent chats"`
	Get           ChatsGetCmd           `cmd:"" help:"Get a chat by ID"`
	Create        ChatsCreateCmd        `cmd:"" help:"Create or get a chat"`
	Delete        ChatsDeleteCmd        `cmd:"" help:"Delete a chat"`
	Update        ChatsUpdateCmd        `cmd:"" help:"Update a group chat topic"`
	Messages      ChatsMessagesCmd      `cmd:"" help:"List messages in a chat"`
	Send          ChatsSendCmd          `cmd:"" help:"Send a message or file to a chat"`
	SendSelf      ChatsSendSelfCmd      `cmd:"" name:"send-self" help:"Send a message/note to yourself"`
	GetMessage    ChatsGetMessageCmd    `cmd:"" name:"get-message" help:"Get a specific message from a chat"`
	UpdateMessage ChatsUpdateMessageCmd `cmd:"" name:"update-message" help:"Update a chat message"`
	DeleteMessage ChatsDeleteMessageCmd `cmd:"" name:"delete-message" help:"Delete a chat message"`
	Members       ChatsListMembersCmd   `cmd:"" help:"List members of a chat"`
	AddMember     ChatsAddMemberCmd     `cmd:"" name:"add-member" help:"Add a member to a chat"`
}

// ChatsListCmd lists recent chats.
type ChatsListCmd struct {
	Topic string   `help:"Filter chats by topic (case-insensitive, partial match)" optional:""`
	UPNs  []string `name:"upn" help:"Filter to chats with any of these members (UPN emails)" optional:""`
	All   bool     `help:"Scan every chat instead of stopping after about 200" optional:""`
	Max   int      `help:"Maximum number of results" default:"50"`
}

func (c *ChatsListCmd) Run(ctx *commands.Context) error {
	args := map[string]any{}
	if len(c.UPNs) > 0 {
		args["memberUpns"] = c.UPNs
	}
	if c.Topic != "" {
		args["topic"] = c.Topic
	}
	if c.All {
		args["fetchAllPages"] = true
	}

	data, err := ctx.CallToolData(teamsEndpoint(), "ListChats", "list chats", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintListFromData("chats", output.ChatsColumns, data, c.Max)
}

// ChatsGetCmd gets a specific chat.
type ChatsGetCmd struct {
	ChatID string `arg:"" help:"Chat ID"`
}

func (c *ChatsGetCmd) Run(ctx *commands.Context) error {
	data, err := ctx.CallToolData(teamsEndpoint(), "GetChat", "get chat", map[string]any{
		"chatId": c.ChatID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// ChatsMessagesCmd lists messages in a chat.
type ChatsMessagesCmd struct {
	ChatID string `arg:"" help:"Chat ID"`
	Max    int    `help:"Maximum number of messages" default:"20"`
}

func (c *ChatsMessagesCmd) Run(ctx *commands.Context) error {
	data, err := ctx.CallToolData(teamsEndpoint(), "ListChatMessages", "list chat messages", map[string]any{
		"chatId": c.ChatID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintListFromData("messages", output.MessagesColumns, data, c.Max)
}

// ChatsSendCmd sends a message to a chat.
type ChatsSendCmd struct {
	ChatID     string `arg:"" help:"Chat ID"`
	Message    string `arg:"" optional:"" help:"Message text (optional with --file or --url)"`
	Attachment `embed:""`
}

func (c *ChatsSendCmd) Run(ctx *commands.Context) error {
	toolName := "SendMessageToChat"
	args := map[string]any{"chatId": c.ChatID}
	display := map[string]any{"contentLength": len(c.Message)}
	if c.present() {
		toolName = "SendFileToChat"
		var err error
		if display, err = addFileArgs(args, c.Attachment, c.Message); err != nil {
			return err
		}
	} else {
		if c.Message == "" {
			return fmt.Errorf("pass a message, or --file/--url to send a file")
		}
		if err := c.validate(); err != nil {
			return err
		}
		args["content"] = c.Message
	}
	if ctx.DryRun {
		display["action"] = "chats.send"
		display["chatId"] = c.ChatID
		return ctx.ValidateDryRun(teamsEndpoint(), toolName,
			fmt.Sprintf("send message to chat %s", c.ChatID), display, args)
	}

	data, err := ctx.CallToolData(teamsEndpoint(), toolName, "send message", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Message sent", data)
}

// ChatsSendSelfCmd sends a message/note to yourself in Teams.
type ChatsSendSelfCmd struct {
	Message string `arg:"" help:"Message text"`
}

func (c *ChatsSendSelfCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"content": c.Message}
	if ctx.DryRun {
		return ctx.ValidateDryRun(teamsEndpoint(), "SendMessageToSelf", "send message to self", map[string]any{
			"action":        "chats.send-self",
			"contentLength": len(c.Message),
		}, args)
	}

	data, err := ctx.CallToolData(teamsEndpoint(), "SendMessageToSelf", "send to self", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Message sent to self", data)
}

// ChatsGetMessageCmd gets a specific message from a chat.
type ChatsGetMessageCmd struct {
	ChatID    string `arg:"" help:"Chat ID"`
	MessageID string `arg:"" help:"Message ID"`
}

func (c *ChatsGetMessageCmd) Run(ctx *commands.Context) error {
	data, err := ctx.CallToolData(teamsEndpoint(), "GetChatMessage", "get message", map[string]any{
		"chatId":    c.ChatID,
		"messageId": c.MessageID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- Chat management commands ---

// ChatsCreateCmd creates or retrieves a chat.
type ChatsCreateCmd struct {
	Type    string   `arg:"" help:"Chat type: oneOnOne or group" enum:"oneOnOne,group"`
	Members []string `arg:"" help:"Member UPN emails (you are auto-added)"`
	Topic   string   `help:"Chat topic (group chats only)" optional:""`
}

func (c *ChatsCreateCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"chatType":     c.Type,
		"members_upns": c.Members,
	}
	if c.Topic != "" {
		args["topic"] = c.Topic
	}
	if ctx.DryRun {
		return ctx.ValidateDryRun(teamsEndpoint(), "CreateChat",
			fmt.Sprintf("create %s chat with %d members", c.Type, len(c.Members)),
			map[string]any{
				"action":      "chats.create",
				"chatType":    c.Type,
				"memberCount": len(c.Members),
				"topicLength": len(c.Topic),
			},
			args,
		)
	}

	data, err := ctx.CallToolData(teamsEndpoint(), "CreateChat", "create chat", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Chat created", data)
}

// ChatsDeleteCmd deletes a chat.
type ChatsDeleteCmd struct {
	ChatID string `arg:"" help:"Chat ID"`
}

func (c *ChatsDeleteCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"chatId": c.ChatID}
	if ctx.DryRun {
		return ctx.ValidateDryRun(teamsEndpoint(), "DeleteChat",
			fmt.Sprintf("delete chat %s", c.ChatID),
			map[string]any{"action": "chats.delete", "chatId": c.ChatID},
			args,
		)
	}

	if err := ctx.Confirm(fmt.Sprintf("delete chat %s", c.ChatID)); err != nil {
		return err
	}

	data, err := ctx.CallToolData(teamsEndpoint(), "DeleteChat", "delete chat", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Chat deleted", data)
}

// ChatsUpdateCmd updates a group chat's topic.
type ChatsUpdateCmd struct {
	ChatID string `arg:"" help:"Chat ID"`
	Topic  string `arg:"" help:"New topic/display name"`
}

func (c *ChatsUpdateCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"chatId": c.ChatID,
		"topic":  c.Topic,
	}
	if ctx.DryRun {
		return ctx.ValidateDryRun(teamsEndpoint(), "UpdateChat",
			fmt.Sprintf("update chat %s topic", c.ChatID),
			map[string]any{"action": "chats.update", "chatId": c.ChatID, "topicLength": len(c.Topic)},
			args,
		)
	}

	data, err := ctx.CallToolData(teamsEndpoint(), "UpdateChat", "update chat", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Chat updated", data)
}

// --- Message mutation commands ---

// ChatsUpdateMessageCmd updates a chat message.
type ChatsUpdateMessageCmd struct {
	ChatID    string `arg:"" help:"Chat ID"`
	MessageID string `arg:"" help:"Message ID"`
	Content   string `arg:"" help:"New message content"`
}

func (c *ChatsUpdateMessageCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"chatId":    c.ChatID,
		"messageId": c.MessageID,
		"content":   c.Content,
	}
	if ctx.DryRun {
		return ctx.ValidateDryRun(teamsEndpoint(), "UpdateChatMessage",
			fmt.Sprintf("update message %s in chat %s", c.MessageID, c.ChatID),
			map[string]any{
				"action":        "chats.update-message",
				"chatId":        c.ChatID,
				"messageId":     c.MessageID,
				"contentLength": len(c.Content),
			},
			args,
		)
	}

	data, err := ctx.CallToolData(teamsEndpoint(), "UpdateChatMessage", "update message", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Message updated", data)
}

// ChatsDeleteMessageCmd deletes a chat message.
type ChatsDeleteMessageCmd struct {
	ChatID    string `arg:"" help:"Chat ID"`
	MessageID string `arg:"" help:"Message ID"`
}

func (c *ChatsDeleteMessageCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"chatId":    c.ChatID,
		"messageId": c.MessageID,
	}
	if ctx.DryRun {
		return ctx.ValidateDryRun(teamsEndpoint(), "DeleteChatMessage",
			fmt.Sprintf("delete message %s in chat %s", c.MessageID, c.ChatID),
			map[string]any{"action": "chats.delete-message", "chatId": c.ChatID, "messageId": c.MessageID},
			args,
		)
	}

	if err := ctx.Confirm(fmt.Sprintf("delete message %s in chat %s", c.MessageID, c.ChatID)); err != nil {
		return err
	}

	data, err := ctx.CallToolData(teamsEndpoint(), "DeleteChatMessage", "delete message", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Message deleted", data)
}

// --- Chat member commands ---

// ChatsListMembersCmd lists members of a chat.
type ChatsListMembersCmd struct {
	ChatID string `arg:"" help:"Chat ID"`
}

func (c *ChatsListMembersCmd) Run(ctx *commands.Context) error {
	data, err := ctx.CallToolData(teamsEndpoint(), "ListChatMembers", "list chat members", map[string]any{
		"chatId": c.ChatID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintListFromData("members", output.MembersColumns, data, 0, "members", "value")
}

// ChatsAddMemberCmd adds a member to a chat.
type ChatsAddMemberCmd struct {
	ChatID string `arg:"" help:"Chat ID"`
	UPN    string `arg:"" help:"User UPN (email) or ID to add"`
	Guest  bool   `help:"The user is an in-tenant guest" optional:""`
}

func (c *ChatsAddMemberCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"chatId": c.ChatID,
		"userId": c.UPN,
	}
	if c.Guest {
		args["isGuest"] = true
	}
	if ctx.DryRun {
		return ctx.ValidateDryRun(teamsEndpoint(), "AddChatMember",
			fmt.Sprintf("add member to chat %s", c.ChatID),
			map[string]any{
				"action":                 "chats.add-member",
				"chatId":                 c.ChatID,
				"memberIdentifierLength": len(c.UPN),
				"guest":                  c.Guest,
			},
			args,
		)
	}

	data, err := ctx.CallToolData(teamsEndpoint(), "AddChatMember", "add chat member", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation(fmt.Sprintf("Member %s added to chat", c.UPN), data)
}
