package commands

import (
	"errors"
	"maps"
	"path/filepath"

	"github.com/sozercan/a365cli/internal/output"
)

// TeamsCmd groups all Teams subcommands.
type TeamsCmd struct {
	List     Tool[teamsListArgs] `cmd:"" help:"List joined teams" tool:"ListTeams" summary:"list teams" table:"teams"`
	Get      Tool[teamArgs]      `cmd:"" help:"Get a team by ID" tool:"GetTeam" summary:"get team"`
	Channels ChannelsCmd         `cmd:"" help:"Team channels"`
	Chats    ChatsCmd            `cmd:"" help:"Team chats"`
	Search   Tool[messageSearch] `cmd:"" help:"Search Teams messages (KQL)" tool:"SearchTeamMessagesQueryParameters" summary:"search" table:"message-hits"`
	SearchNL Tool[struct {
		Query          string   `arg:"" help:"Natural language query (e.g. 'my chats with John about budget')" json:"message"`
		ConversationID NonEmpty `help:"Existing conversation ID for follow-up queries" json:"conversationId,omitempty"`
	}] `cmd:"" name:"search-nl" help:"Search Teams messages (natural language)" tool:"SearchTeamsMessages" summary:"search"`
	Members Tool[struct {
		TeamID string `arg:"" help:"Team ID (GUID)" json:"teamId"`
		Max    int    `help:"Maximum number of members to show" json:"-" default:"100"`
	}] `cmd:"" help:"List members of a team" tool:"ListTeamMembers" summary:"list team members" table:"members"`
	Presence Tool[struct {
		User NonEmpty `arg:"" optional:"" help:"User UPN or ID (default: you)" json:"user,omitempty"`
	}] `cmd:"" help:"Get a user's Teams presence" tool:"GetUserPresence" summary:"get presence"`
	DM      Tool[directMessage] `cmd:"" name:"dm" help:"Send a message or file directly to a user" tool:"SendMessageToUser" summary:"send a direct message" done:"Message sent"`
	Formats Tool[struct{}]      `cmd:"" name:"message-formats" help:"Show supported rich message formatting" tool:"GetRichMessageFormats" summary:"get message formats"`
}

type teamsListArgs struct {
	// UserID is kept (hidden) only to reject it with a clear message: the
	// ListTeams tool takes no arguments and always lists the signed-in user's
	// teams, so the server fails on any userId argument.
	UserID string `help:"Unsupported: teams can only be listed for the signed-in user." json:"-" hidden:""`
	Max    int    `help:"Maximum number of results" json:"-" default:"100"`
}

func (a *teamsListArgs) prepare(*Operation) error {
	if a.UserID != "" {
		return errors.New("--user-id is no longer supported: 'teams list' only lists teams for the signed-in user")
	}
	return nil
}

type teamArgs struct {
	ID string `arg:"" help:"Team ID" json:"teamId"`
}

// ChannelsCmd groups channel subcommands.
type ChannelsCmd struct {
	List Tool[struct {
		TeamID string `arg:"" help:"Team ID" json:"teamId"`
		Max    int    `help:"Maximum number of results" json:"-" default:"100"`
	}] `cmd:"" help:"List channels in a team" tool:"ListChannels" summary:"list channels" table:"channels"`
	Get           Tool[channelRef]     `cmd:"" help:"Get a channel by ID" tool:"GetChannel" summary:"get channel"`
	Create        Tool[newChannel]     `cmd:"" help:"Create a standard channel" tool:"CreateChannel" summary:"create channel {displayName:q} in team {teamId}" done:"Channel created"`
	CreatePrivate Tool[privateChannel] `cmd:"" name:"create-private" help:"Create a private channel" tool:"CreateChannel" summary:"create private channel {displayName:q} in team {teamId}" done:"Private channel created"`
	Update        Tool[struct {
		channelRef
		DisplayName NonEmpty `help:"New channel name" json:"displayName,omitempty" preview:"displayName"`
		Description *string  `help:"New channel description (empty to clear it)" json:"description,omitempty" preview:"descriptionLength,len"`
	}] `cmd:"" help:"Update a channel" tool:"UpdateChannel" summary:"update channel {channelId} in team {teamId}" update:"" done:"Channel updated"`
	Messages Tool[channelMessages] `cmd:"" help:"List messages in a channel" tool:"ListChannelMessages" summary:"list channel messages" table:"chat-messages"`
	Post     Tool[channelPost]     `cmd:"" help:"Post a message or file to a channel" tool:"SendMessageToChannel" summary:"post message to channel {channelId} in team {teamId}" done:"Message posted to channel"`
	Reply    Tool[struct {
		channelRef
		MessageID string `arg:"" help:"Message ID to reply to" json:"messageId" preview:"messageId"`
		Message   string `arg:"" help:"Reply text" json:"content" preview:"contentLength,len"`
	}] `cmd:"" help:"Reply to a channel message" tool:"ReplyToChannelMessage" summary:"reply to message {messageId} in channel {channelId}" done:"Reply posted"`
	Members   Tool[channelMembers] `cmd:"" help:"List members of a channel" tool:"ListChannelMembers" summary:"list channel members" table:"members"`
	AddMember Tool[struct {
		channelRef
		UserID string `arg:"" help:"User UPN or ID to add" json:"userId" preview:"memberIdentifierLength,len"`
		// Role is always sent: without one the server adds an owner.
		Role string `help:"Role to give: member or owner" json:"role" enum:"member,owner" default:"member" preview:"role"`
	}] `cmd:"" name:"add-member" help:"Add a member to a channel" tool:"AddChannelMember" summary:"add {role} to channel {channelId}" done:"Added to channel as {role}"`
	UpdateMember Tool[struct {
		channelRef
		MembershipID string `arg:"" help:"Membership ID (from members list)" json:"membershipId" preview:"membershipId"`
		Role         string `arg:"" help:"New role: owner or member" json:"role" enum:"owner,member" preview:"role"`
	}] `cmd:"" name:"update-member" help:"Update a channel member's role" tool:"UpdateChannelMember" summary:"update member {membershipId} role to {role} in channel {channelId}" done:"Channel member role updated"`
	Replies Tool[channelReplies] `cmd:"" help:"List replies to a channel message" tool:"ListChannelMessageReplies" summary:"list message replies"`
	Files   Tool[channelFiles]   `cmd:"" help:"List files shared in a channel" tool:"ListChannelFiles" summary:"list channel files"`
}

type channelRef struct {
	TeamID    string `arg:"" help:"Team ID" json:"teamId" preview:"teamId"`
	ChannelID string `arg:"" help:"Channel ID" json:"channelId" preview:"channelId"`
}

type newChannel struct {
	TeamID      string `arg:"" help:"Team ID" json:"teamId" preview:"teamId"`
	DisplayName string `arg:"" help:"Channel name" json:"displayName" preview:"displayName"`
	Description string `help:"Channel description" json:"description,omitempty" preview:"descriptionLength,len"`
}

type privateChannel struct{ newChannel }

func (*privateChannel) prepare(op *Operation) error {
	op.Args["membershipType"], op.Preview["membershipType"] = "private", "private"
	return nil
}

// messagePaging is how the server pages chat and channel messages.
var messagePaging = Paging{SizeArg: "top", MaxSize: 50, CursorArg: "nextLink"}

type channelMessages struct {
	channelRef
	Max int `help:"Maximum number of messages" json:"-" default:"20"`
}

func (*channelMessages) prepare(op *Operation) error {
	op.Paging = messagePaging
	return nil
}

type channelMembers struct {
	channelRef
	Max int `help:"Maximum number of members" json:"-" default:"100"`
}

func (*channelMembers) prepare(op *Operation) error {
	op.Paging = Paging{SizeArg: "top", MaxSize: 100}
	return nil
}

type channelReplies struct {
	channelRef
	MessageID string   `arg:"" help:"Parent message ID" json:"messageId"`
	Max       Limit    `help:"Replies per page (1-50)" json:"maxReplies,omitzero" default:"50"`
	Include   NonEmpty `help:"Extra fields: attachments, reactions (comma-separated)" json:"include,omitempty"`
	nextLink
}

type channelFiles struct {
	channelRef
	Max Limit `help:"Files per page (1-50)" json:"top,omitzero" default:"50"`
	nextLink
}

// nextLink continues a list. It says itself how many entries a page has.
type nextLink struct {
	NextLink NonEmpty `name:"next-link" help:"nextLink from a previous page" json:"nextLink,omitempty"`
}

func (l *nextLink) prepare(op *Operation) error {
	if l.NextLink != "" {
		delete(op.Args, "top")
		delete(op.Args, "maxReplies")
	}
	return nil
}

// ChatsCmd groups chat subcommands.
type ChatsCmd struct {
	List Tool[struct {
		Topic NonEmpty `help:"Filter chats by topic (case-insensitive, partial match)" json:"topic,omitempty"`
		UPNs  []string `name:"upn" help:"Filter to chats with any of these members (UPN emails)" json:"memberUpns,omitempty"`
		All   bool     `help:"Scan every chat instead of stopping after about 200" json:"fetchAllPages,omitempty"`
		Max   int      `help:"Maximum number of results" json:"-" default:"50"`
	}] `cmd:"" help:"List recent chats" tool:"ListChats" summary:"list chats" table:"chats"`
	Get    Tool[chatRef] `cmd:"" help:"Get a chat by ID" tool:"GetChat" summary:"get chat"`
	Create Tool[struct {
		Type    string   `arg:"" help:"Chat type: oneOnOne or group" json:"chatType" enum:"oneOnOne,group" preview:"chatType"`
		Members []string `arg:"" help:"Member UPN emails (you are auto-added)" json:"members_upns" preview:"memberCount,len"`
		Topic   string   `help:"Chat topic (group chats only)" json:"topic,omitempty" preview:"topicLength,len"`
	}] `cmd:"" help:"Create or get a chat" tool:"CreateChat" summary:"create {chatType} chat with {members_upns:len} members" done:"Chat created"`
	Delete Tool[chatRef] `cmd:"" help:"Delete a chat" tool:"DeleteChat" summary:"delete chat {chatId}" done:"Chat deleted"`
	Update Tool[struct {
		chatRef
		Topic string `arg:"" help:"New topic/display name" json:"topic" preview:"topicLength,len"`
	}] `cmd:"" help:"Update a group chat topic" tool:"UpdateChat" summary:"update chat {chatId} topic" done:"Chat updated"`
	Messages Tool[chatMessages] `cmd:"" help:"List messages in a chat" tool:"ListChatMessages" summary:"list chat messages" table:"chat-messages"`
	Send     Tool[chatSend]     `cmd:"" help:"Send a message or file to a chat" tool:"SendMessageToChat" summary:"send message to chat {chatId}" done:"Message sent"`
	SendSelf Tool[struct {
		Message string `arg:"" help:"Message text" json:"content" preview:"contentLength,len"`
	}] `cmd:"" name:"send-self" help:"Send a message/note to yourself" tool:"SendMessageToSelf" summary:"send message to self" done:"Message sent to self"`
	GetMessage    Tool[chatMessageRef] `cmd:"" name:"get-message" help:"Get a specific message from a chat" tool:"GetChatMessage" summary:"get message"`
	UpdateMessage Tool[struct {
		chatMessageRef
		Content string `arg:"" help:"New message content" json:"content" preview:"contentLength,len"`
	}] `cmd:"" name:"update-message" help:"Update a chat message" tool:"UpdateChatMessage" summary:"update message {messageId} in chat {chatId}" done:"Message updated"`
	DeleteMessage Tool[chatMessageRef] `cmd:"" name:"delete-message" help:"Delete a chat message" tool:"DeleteChatMessage" summary:"delete message {messageId} in chat {chatId}" done:"Message deleted"`
	Members       Tool[chatRef]        `cmd:"" help:"List members of a chat" tool:"ListChatMembers" summary:"list chat members" table:"members"`
	AddMember     Tool[struct {
		chatRef
		UPN   string `arg:"" help:"User UPN (email) or ID to add" json:"userId" preview:"memberIdentifierLength,len"`
		Guest bool   `help:"The user is an in-tenant guest" json:"isGuest,omitempty" preview:"guest"`
	}] `cmd:"" name:"add-member" help:"Add a member to a chat" tool:"AddChatMember" summary:"add member to chat {chatId}" done:"Member {userId} added to chat"`
}

type chatRef struct {
	ChatID string `arg:"" help:"Chat ID" json:"chatId" preview:"chatId"`
}

type chatMessageRef struct {
	chatRef
	MessageID string `arg:"" help:"Message ID" json:"messageId" preview:"messageId"`
}

type chatMessages struct {
	chatRef
	Max int `help:"Maximum number of messages" json:"-" default:"20"`
}

func (*chatMessages) prepare(op *Operation) error {
	op.Paging = messagePaging
	return nil
}

// --- Messages with files ---

type chatSend struct {
	chatRef
	message
}

func (m *chatSend) prepare(op *Operation) error { return m.deliver(op, "SendFileToChat") }

type channelPost struct {
	channelRef
	message
}

func (m *channelPost) prepare(op *Operation) error { return m.deliver(op, "SendFileToChannel") }

// directMessage messages a user, in a 1:1 chat that is created if needed.
type directMessage struct {
	User       string `arg:"" help:"Recipient UPN or ID" json:"userIdOrUpn" preview:"recipientLength,len"`
	Message    string `arg:"" optional:"" help:"Message text (optional with --file or --url)" json:"-"`
	HTML       bool   `name:"html" help:"Send the message as HTML" json:"-"`
	Importance string `help:"Message importance: normal, high, or urgent" json:"-" enum:"normal,high,urgent" default:"normal"`
	attachment
}

func (m *directMessage) prepare(op *Operation) error {
	switch hasFile := m.File != "" || m.URL != ""; {
	case hasFile && (m.HTML || m.Importance != "normal"):
		return errors.New("--html and --importance apply only to text messages")
	case !hasFile:
		op.Args["importance"], op.Preview["importance"] = m.Importance, m.Importance
		if m.HTML {
			op.Args["contentType"] = "html"
		}
	}
	return (&message{m.Message, m.attachment}).deliver(op, "SendFileToUser")
}

type message struct {
	Message string `arg:"" optional:"" help:"Message text (optional with --file or --url)" json:"-"`
	attachment
}

// attachment selects an optional file: a local one to upload, or an existing
// SharePoint/OneDrive file by URL.
type attachment struct {
	File string   `help:"Attach a local file (max 4 MB); the message becomes its caption" json:"-" type:"path"`
	URL  NonEmpty `name:"url" help:"Attach an existing SharePoint or OneDrive file by URL; the message becomes its caption" json:"-"`
	Name NonEmpty `help:"File name for an uploaded --file (default: the local file name)" json:"-"`
}

// content is what a message delivers: textContent, fileUpload, or fileLink. A
// file takes the message's text as its caption.
//
//sumtype:decl
type content interface{ isContent() }

type (
	textContent string
	fileUpload  struct{ name, base64 string }
	fileLink    string
)

func (textContent) isContent() {}
func (fileUpload) isContent()  {}
func (fileLink) isContent()    {}

// maxTeamsUploadBytes is the server's limit for fileContentBase64 uploads.
const maxTeamsUploadBytes = 4 << 20

func (m *message) content() (content, error) {
	switch {
	case m.File != "" && m.URL != "":
		return nil, errors.New("pass only one of --file or --url")
	case m.Name != "" && m.File == "":
		return nil, errors.New("--name applies only to --file uploads")
	case m.URL != "":
		return fileLink(m.URL), nil
	case m.File != "":
		data, err := readFileBase64(m.File, maxTeamsUploadBytes)
		return fileUpload{fileName(m.Name, m.File), data}, err
	case m.Message == "":
		return nil, errors.New("pass a message, or --file/--url to send a file")
	default:
		return textContent(m.Message), nil
	}
}

// fileName returns what to call an uploaded file.
func fileName(given NonEmpty, path string) string {
	if given != "" {
		return string(given)
	}
	return filepath.Base(path)
}

// deliver puts the message in an operation that says where it goes. Teams has a
// separate tool for files. The preview never includes the text or the file's
// content.
func (m *message) deliver(op *Operation, fileTool string) error {
	content, err := m.content()
	if err != nil {
		return err
	}
	switch content := content.(type) {
	case textContent:
		op.Args["content"], op.Preview["contentLength"] = m.Message, len(m.Message)
		return nil
	case fileLink:
		op.Args["fileUrl"], op.Preview["source"] = string(content), "url"
	case fileUpload:
		op.Args["fileContentBase64"], op.Preview["encodedLength"] = content.base64, len(content.base64)
		op.Args["fileName"], op.Preview["fileName"] = content.name, content.name
		op.Preview["source"] = "upload"
	}
	op.Tool, op.Preview["messageLength"] = fileTool, len(m.Message)
	if m.Message != "" {
		op.Args["message"] = m.Message
	}
	return nil
}

// --- Search ---

type messageSearch struct {
	Query string `arg:"" help:"Search query (KQL syntax: keywords, from:user, sent>=date)" json:"queryString"`
	Max   int    `help:"Maximum number of results" json:"-" default:"25"`
}

func (s *messageSearch) prepare(op *Operation) error {
	op.Paging, op.Parse = Paging{SizeArg: "size", MaxSize: 25, OffsetArg: "from"}, searchHits
	if s.Max <= 0 {
		op.Limit = op.Paging.MaxSize
	}
	return nil
}

// searchHits returns the messages in a search response, which is either flat
// ({hits: [...]}) or a Graph Search response ({results: [{hitsContainers:
// [{hits: [...], moreResultsAvailable}]}]}). A search that matched nothing has
// no messages; a response of another kind is not a list.
func searchHits(data object) output.Page {
	containers := []object{data}
	if output.ToRows(data, "hits") == nil {
		results := output.ToRows(data, "results")
		if results == nil {
			return output.NotAList(data)
		}
		containers = nil
		for _, result := range results {
			if _, isGraph := result["hitsContainers"]; !isGraph {
				return output.NotAList(data)
			}
			containers = append(containers, output.ToRows(result, "hitsContainers")...)
		}
	}
	page := output.Page{Rows: []object{}}
	for _, container := range containers {
		page.Truncated = page.Truncated || container["moreResultsAvailable"] == true
		for _, hit := range output.ToRows(container, "hits") {
			page.Rows = append(page.Rows, hitMessage(hit))
		}
	}
	return page
}

// hitMessage returns the message in a search hit, which wraps it in "resource"
// and adds a summary of the match.
func hitMessage(hit object) object {
	resource, wrapped := hit["resource"].(object)
	if !wrapped {
		return hit
	}
	message := maps.Clone(resource)
	if summary, ok := hit["summary"]; ok {
		message["summary"] = summary
	}
	return message
}
