package mail

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/output"
)

// MailCmd groups all Mail subcommands.
type MailCmd struct {
	Search         MailSearchCmd         `cmd:"" help:"Search emails (OData query)"`
	SearchNL       MailSearchNLCmd       `cmd:"" name:"search-nl" help:"Search emails (natural language)"`
	Get            MailGetCmd            `cmd:"" help:"Get an email by ID"`
	Send           MailSendCmd           `cmd:"" help:"Send an email"`
	Reply          MailReplyCmd          `cmd:"" help:"Reply to an email"`
	ReplyAll       MailReplyAllCmd       `cmd:"" name:"reply-all" help:"Reply all to an email"`
	Forward        MailForwardCmd        `cmd:"" help:"Forward an email"`
	Delete         MailDeleteCmd         `cmd:"" help:"Delete an email"`
	Flag           MailFlagCmd           `cmd:"" help:"Flag/unflag an email"`
	Draft          MailDraftCmd          `cmd:"" help:"Create a draft email"`
	SendDraft      MailSendDraftCmd      `cmd:"" name:"send-draft" help:"Send a draft email"`
	Attachments    MailAttachmentsCmd    `cmd:"" help:"List attachments on an email"`
	Update         MailUpdateCmd         `cmd:"" help:"Update an email"`
	Download       MailDownloadCmd       `cmd:"" help:"Download an attachment"`
	Upload         MailUploadCmd         `cmd:"" name:"upload-attachment" help:"Upload an attachment to a message"`
	DeleteAttach   MailDeleteAttachCmd   `cmd:"" name:"delete-attachment" help:"Delete an attachment"`
	UpdateDraft    MailUpdateDraftCmd    `cmd:"" name:"update-draft" help:"Update a draft email"`
	DraftAttach    MailDraftAttachCmd    `cmd:"" name:"draft-attachments" help:"Add attachments to a draft"`
	ReplyThread    MailReplyThreadCmd    `cmd:"" name:"reply-thread" help:"Reply with full conversation thread"`
	ReplyAllThread MailReplyAllThreadCmd `cmd:"" name:"reply-all-thread" help:"Reply-all with full conversation thread"`
	ForwardThread  MailForwardThreadCmd  `cmd:"" name:"forward-thread" help:"Forward with full conversation thread"`
}

var mailService = config.MustService("mail")

// MailSearchCmd searches emails with OData query parameters.
type MailSearchCmd struct {
	Query string `arg:"" help:"Search phrase (e.g. budget, or from:alice), or OData query parameters starting with ? (e.g. '?$filter=isRead eq false')"`
	Max   int    `help:"Maximum number of results" default:"20"`
}

func (c *MailSearchCmd) Run(ctx *commands.Context) error {
	query := searchParameters(c.Query)
	paging := commands.Paging{CursorArg: "nextLink"}
	if topParameter.MatchString(query) {
		paging = commands.Paging{} // the query itself says how many to get
	}
	page, err := ctx.ReadList(mailService, "SearchMessagesQueryParameters", "search", map[string]any{
		"queryParameters": query,
	}, "messages", paging, c.Max)
	if err != nil {
		return err
	}
	return ctx.Output.PrintPage("messages", output.MailColumns, page)
}

// odataParameter matches the start of a raw OData query, with or without its
// leading "?". A bare "$" is not enough: "$500 invoice" is a phrase.
var odataParameter = regexp.MustCompile(`(?i)^(\?|\$(count|expand|filter|orderby|search|select|skip|skiptoken|top)=)`)

// topParameter matches $top given as a parameter, not as text in a phrase:
// there the "&" that would introduce it is escaped.
var topParameter = regexp.MustCompile(`(?i)(^\?|&)(\$|%24)top=`)

// phraseEscaper quotes a phrase inside $search="..." and keeps it from being
// read as further query parameters.
var phraseEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%25", "&", "%26", "#", "%23", "+", "%2B")

// searchParameters returns the OData query for a search. Raw parameters are
// passed through; anything else is a phrase for $search.
func searchParameters(query string) string {
	switch {
	case query == "":
		return "" // no search: the server lists recent messages
	case !odataParameter.MatchString(query):
		return `?$search="` + phraseEscaper.Replace(query) + `"`
	case strings.HasPrefix(query, "?"):
		return query
	default:
		return "?" + query
	}
}

// MailSearchNLCmd searches emails with natural language.
type MailSearchNLCmd struct {
	Query string `arg:"" help:"Natural language query (e.g. 'emails from John about budget')"`
}

func (c *MailSearchNLCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(mailService, "SearchMessages", "search", map[string]any{
		"message": c.Query,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// MailGetCmd gets an email by ID.
type MailGetCmd struct {
	ID string `arg:"" help:"Message ID"`
}

func (c *MailGetCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(mailService, "GetMessage", "get message", map[string]any{
		"id": c.ID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// MailSendCmd sends an email.
type MailSendCmd struct {
	To      []string `arg:"" help:"Recipient email addresses"`
	Subject string   `help:"Email subject" required:""`
	Body    string   `help:"Email body" required:""`
	CC      []string `help:"CC recipients" optional:""`
	BCC     []string `help:"BCC recipients" optional:""`
}

func (c *MailSendCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"to":      c.To,
		"subject": c.Subject,
		"body":    c.Body,
	}
	if len(c.CC) > 0 {
		args["cc"] = c.CC
	}
	if len(c.BCC) > 0 {
		args["bcc"] = c.BCC
	}

	return ctx.Execute(commands.Operation{
		Service: mailService,
		Tool:    "SendEmailWithAttachments",
		Args:    args,
		Action:  "mail.send",
		Summary: fmt.Sprintf("send email to %d recipient(s)", len(c.To)),
		Preview: map[string]any{
			"to_count":    len(c.To),
			"cc_count":    len(c.CC),
			"bcc_count":   len(c.BCC),
			"subject_len": len(c.Subject),
			"body_len":    len(c.Body),
		},
		Done: "Email sent",
	})
}

// replyKind is one of the server's reply tools. They differ in who is answered
// and how the conversation is quoted; what they do is the same.
type replyKind struct {
	tool, action, name string
	idArg, commentArg  string
}

var (
	plainReply     = replyKind{"ReplyToMessage", "mail.reply", "reply", "id", "comment"}
	plainReplyAll  = replyKind{"ReplyAllToMessage", "mail.reply-all", "reply-all", "id", "comment"}
	threadReply    = replyKind{"ReplyWithFullThread", "mail.reply-thread", "reply with full thread", "messageId", "introComment"}
	threadReplyAll = replyKind{"ReplyAllWithFullThread", "mail.reply-all-thread", "reply-all with full thread", "messageId", "introComment"}
)

// run answers a message. The server only drafts a reply unless told to send
// it, so whether it was sent is always stated, to the server and the user.
func (k replyKind) run(ctx *commands.Context, id, comment string, send bool) error {
	args := map[string]any{k.idArg: id, "sendImmediately": send}
	if comment != "" {
		args[k.commentArg] = comment
	}
	name := strings.ToUpper(k.name[:1]) + k.name[1:]
	summary, done := fmt.Sprintf("%s to message %s", k.name, id), name+" sent"
	if !send {
		summary, done = "draft a "+summary, name+" draft created; send it with 'a365 mail send-draft'"
	}
	return ctx.Execute(commands.Operation{
		Service: mailService,
		Tool:    k.tool,
		Args:    args,
		Action:  k.action,
		Summary: summary,
		Preview: map[string]any{
			k.idArg:            id,
			"comment_len":      len(comment),
			"send_immediately": send,
		},
		Done:       done,
		ShowResult: !send, // the draft's ID is needed to send it
	})
}

// MailReplyCmd replies to an email.
type MailReplyCmd struct {
	ID      string `arg:"" help:"Message ID to reply to"`
	Comment string `arg:"" help:"Reply text"`
	Send    bool   `help:"Send immediately (--no-send creates a draft)" default:"true" negatable:""`
}

func (c *MailReplyCmd) Run(ctx *commands.Context) error {
	return plainReply.run(ctx, c.ID, c.Comment, c.Send)
}

// MailReplyAllCmd replies all to an email.
type MailReplyAllCmd struct {
	ID      string `arg:"" help:"Message ID to reply-all to"`
	Comment string `arg:"" help:"Reply text"`
	Send    bool   `help:"Send immediately (--no-send creates a draft)" default:"true" negatable:""`
}

func (c *MailReplyAllCmd) Run(ctx *commands.Context) error {
	return plainReplyAll.run(ctx, c.ID, c.Comment, c.Send)
}

// MailReplyThreadCmd replies with the full conversation thread quoted. It
// drafts by default, because it may be run with no text of its own.
type MailReplyThreadCmd struct {
	MessageID string `arg:"" help:"Message ID to reply to"`
	Comment   string `arg:"" optional:"" help:"Reply text placed above the thread"`
	Send      bool   `help:"Send immediately (otherwise creates a draft)"`
}

func (c *MailReplyThreadCmd) Run(ctx *commands.Context) error {
	return threadReply.run(ctx, c.MessageID, c.Comment, c.Send)
}

// MailReplyAllThreadCmd replies-all with the full conversation thread quoted.
type MailReplyAllThreadCmd struct {
	MessageID string `arg:"" help:"Message ID to reply-all to"`
	Comment   string `arg:"" optional:"" help:"Reply text placed above the thread"`
	Send      bool   `help:"Send immediately (otherwise creates a draft)"`
}

func (c *MailReplyAllThreadCmd) Run(ctx *commands.Context) error {
	return threadReplyAll.run(ctx, c.MessageID, c.Comment, c.Send)
}

// MailForwardCmd forwards an email.
type MailForwardCmd struct {
	ID      string   `arg:"" help:"Message ID to forward"`
	To      []string `arg:"" help:"Forward recipients"`
	Comment string   `help:"Introductory comment" optional:""`
}

func (c *MailForwardCmd) Run(ctx *commands.Context) error {
	return c.forward(ctx, "ForwardMessage", "mail.forward", "id", "forward", "Email forwarded")
}

// MailForwardThreadCmd forwards a message with its full conversation thread.
type MailForwardThreadCmd struct {
	MailForwardCmd `embed:""`
}

func (c *MailForwardThreadCmd) Run(ctx *commands.Context) error {
	return c.forward(ctx, "ForwardMessageWithFullThread", "mail.forward-thread", "messageId", "forward with full thread", "Email forwarded with full thread")
}

func (c *MailForwardCmd) forward(ctx *commands.Context, tool, action, idKey, name, done string) error {
	args := map[string]any{
		"messageId":    c.ID,
		"additionalTo": c.To,
	}
	if c.Comment != "" {
		args["introComment"] = c.Comment
	}
	return ctx.Execute(commands.Operation{
		Service: mailService,
		Tool:    tool,
		Args:    args,
		Action:  action,
		Summary: fmt.Sprintf("%s message %s to %d recipient(s)", name, c.ID, len(c.To)),
		Preview: map[string]any{
			idKey:               c.ID,
			"recipient_count":   len(c.To),
			"intro_comment_len": len(c.Comment),
		},
		Done: done,
	})
}

// MailDeleteCmd deletes an email.
type MailDeleteCmd struct {
	ID string `arg:"" help:"Message ID"`
}

func (c *MailDeleteCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"id": c.ID}

	return ctx.Execute(commands.Operation{
		Service: mailService,
		Tool:    "DeleteMessage",
		Args:    args,
		Action:  "mail.delete",
		Summary: fmt.Sprintf("delete message %s", c.ID),
		Preview: map[string]any{"id": c.ID},
		Done:    "Email deleted",
	})
}

// MailFlagCmd flags or unflags an email.
type MailFlagCmd struct {
	ID     string `arg:"" help:"Message ID"`
	Status string `arg:"" help:"Flag status: Flagged, Complete, or NotFlagged" enum:"Flagged,Complete,NotFlagged"`
}

func (c *MailFlagCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"messageId":  c.ID,
		"flagStatus": c.Status,
	}

	return ctx.Execute(commands.Operation{
		Service: mailService,
		Tool:    "FlagEmail",
		Args:    args,
		Action:  "mail.flag",
		Summary: fmt.Sprintf("flag email %s as %s", c.ID, c.Status),
		Preview: map[string]any{"messageId": c.ID, "flagStatus": c.Status},
		Done:    fmt.Sprintf("Email flagged as %s", c.Status),
	})
}

// MailDraftCmd creates a draft email.
type MailDraftCmd struct {
	Subject string   `help:"Email subject" optional:""`
	Body    string   `help:"Email body" optional:""`
	To      []string `help:"To recipients" optional:""`
	CC      []string `help:"CC recipients" optional:""`
}

func (c *MailDraftCmd) Run(ctx *commands.Context) error {
	args := map[string]any{}
	if c.Subject != "" {
		args["subject"] = c.Subject
	}
	if c.Body != "" {
		args["body"] = c.Body
	}
	if len(c.To) > 0 {
		args["to"] = c.To
	}
	if len(c.CC) > 0 {
		args["cc"] = c.CC
	}

	return ctx.Execute(commands.Operation{
		Service: mailService,
		Tool:    "CreateDraftMessage",
		Args:    args,
		Action:  "mail.draft",
		Summary: "create draft email",
		Preview: map[string]any{
			"to_count":    len(c.To),
			"cc_count":    len(c.CC),
			"subject_len": len(c.Subject),
			"body_len":    len(c.Body),
		},
		Done: "Draft created",
	})
}

// MailSendDraftCmd sends a draft email.
type MailSendDraftCmd struct {
	ID string `arg:"" help:"Draft message ID"`
}

func (c *MailSendDraftCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"id": c.ID}

	return ctx.Execute(commands.Operation{
		Service: mailService,
		Tool:    "SendDraftMessage",
		Args:    args,
		Action:  "mail.send-draft",
		Summary: fmt.Sprintf("send draft %s", c.ID),
		Preview: map[string]any{"id": c.ID},
		Done:    "Draft sent",
	})
}

// MailAttachmentsCmd lists attachments on an email.
type MailAttachmentsCmd struct {
	ID string `arg:"" help:"Message ID"`
}

func (c *MailAttachmentsCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(mailService, "GetAttachments", "get attachments", map[string]any{
		"messageId": c.ID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// MailUpdateCmd updates an existing email.
type MailUpdateCmd struct {
	ID         string            `arg:"" help:"Message ID"`
	Subject    *string           `help:"New subject (empty to clear it)" optional:""`
	Body       *string           `help:"New body (empty to clear it)" optional:""`
	Importance commands.NonEmpty `help:"Importance: Low, Normal, or High" optional:""`
	Categories []string          `help:"Categories to set (empty to remove them all)" optional:"" clearable:""`
}

func (c *MailUpdateCmd) Run(ctx *commands.Context) error {
	args, err := commands.Changes(map[string]any{"id": c.ID}, func(args map[string]any) {
		commands.SetGiven(args, "subject", c.Subject)
		commands.SetGiven(args, "body", c.Body)
		commands.SetNonEmpty(args, "importance", c.Importance)
		commands.SetList(args, "categories", c.Categories)
	}, "--subject, --body, --importance, or --categories")
	if err != nil {
		return err
	}
	return ctx.Execute(commands.Operation{
		Service: mailService,
		Tool:    "UpdateMessage",
		Args:    args,
		Action:  "mail.update",
		Summary: fmt.Sprintf("update message %s", c.ID),
		Preview: map[string]any{
			"id":               c.ID,
			"subject_len":      commands.Length(c.Subject),
			"body_len":         commands.Length(c.Body),
			"importance":       string(c.Importance),
			"categories_count": len(c.Categories),
		},
		Done: "Email updated",
	})
}

// MailDownloadCmd downloads an attachment from a message.
type MailDownloadCmd struct {
	MessageID    string `arg:"" help:"Message ID"`
	AttachmentID string `arg:"" help:"Attachment ID"`
}

func (c *MailDownloadCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(mailService, "DownloadAttachment", "download attachment", map[string]any{
		"messageId":    c.MessageID,
		"attachmentId": c.AttachmentID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// MailUploadCmd uploads an attachment to a message.
type MailUploadCmd struct {
	MessageID     string `arg:"" help:"Message ID"`
	FileName      string `arg:"" help:"File name for the attachment"`
	ContentBase64 string `arg:"" help:"Base64-encoded file content"`
	Large         bool   `help:"Use large attachment upload (for files >3MB)" default:"false"`
}

func (c *MailUploadCmd) Run(ctx *commands.Context) error {
	toolName := "UploadAttachment"
	if c.Large {
		toolName = "UploadLargeAttachment"
	}
	args := map[string]any{
		"messageId":     c.MessageID,
		"fileName":      c.FileName,
		"contentBase64": c.ContentBase64,
	}

	return ctx.Execute(commands.Operation{
		Service: mailService,
		Tool:    toolName,
		Args:    args,
		Action:  "mail.upload-attachment",
		Summary: fmt.Sprintf("upload attachment to message %s", c.MessageID),
		Preview: map[string]any{
			"messageId":          c.MessageID,
			"file_name_len":      len(c.FileName),
			"content_base64_len": len(c.ContentBase64),
			"large":              c.Large,
		},
		Done: "Attachment uploaded",
	})
}

// MailDeleteAttachCmd deletes an attachment from a message.
type MailDeleteAttachCmd struct {
	MessageID    string `arg:"" help:"Message ID"`
	AttachmentID string `arg:"" help:"Attachment ID"`
}

func (c *MailDeleteAttachCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"messageId":    c.MessageID,
		"attachmentId": c.AttachmentID,
	}

	return ctx.Execute(commands.Operation{
		Service: mailService,
		Tool:    "DeleteAttachment",
		Args:    args,
		Action:  "mail.delete-attachment",
		Summary: fmt.Sprintf("delete attachment %s from message %s", c.AttachmentID, c.MessageID),
		Preview: map[string]any{"messageId": c.MessageID, "attachmentId": c.AttachmentID},
		Done:    "Attachment deleted",
	})
}

// MailUpdateDraftCmd updates a draft email.
type MailUpdateDraftCmd struct {
	MessageID string   `arg:"" help:"Draft message ID"`
	To        []string `help:"To recipients (empty to remove them all)" optional:"" clearable:""`
	CC        []string `help:"CC recipients (empty to remove them all)" optional:"" clearable:""`
	BCC       []string `help:"BCC recipients (empty to remove them all)" optional:"" clearable:""`
	Subject   *string  `help:"New subject (empty to clear it)" optional:""`
	Body      *string  `help:"New body (empty to clear it)" optional:""`
}

func (c *MailUpdateDraftCmd) Run(ctx *commands.Context) error {
	args, err := commands.Changes(map[string]any{"messageId": c.MessageID}, func(args map[string]any) {
		commands.SetList(args, "to", c.To)
		commands.SetList(args, "cc", c.CC)
		commands.SetList(args, "bcc", c.BCC)
		commands.SetGiven(args, "subject", c.Subject)
		commands.SetGiven(args, "body", c.Body)
	}, "--to, --cc, --bcc, --subject, or --body")
	if err != nil {
		return err
	}
	return ctx.Execute(commands.Operation{
		Service: mailService,
		Tool:    "UpdateDraft",
		Args:    args,
		Action:  "mail.update-draft",
		Summary: fmt.Sprintf("update draft %s", c.MessageID),
		Preview: map[string]any{
			"messageId":   c.MessageID,
			"to_count":    len(c.To),
			"cc_count":    len(c.CC),
			"bcc_count":   len(c.BCC),
			"subject_len": commands.Length(c.Subject),
			"body_len":    commands.Length(c.Body),
		},
		Done: "Draft updated",
	})
}

// MailDraftAttachCmd adds attachments to a draft.
type MailDraftAttachCmd struct {
	MessageID      string   `arg:"" help:"Draft message ID"`
	AttachmentUris []string `arg:"" help:"URIs of attachments to add"`
}

func (c *MailDraftAttachCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"messageId":      c.MessageID,
		"attachmentUris": c.AttachmentUris,
	}

	return ctx.Execute(commands.Operation{
		Service: mailService,
		Tool:    "AddDraftAttachments",
		Args:    args,
		Action:  "mail.draft-attachments",
		Summary: fmt.Sprintf("add attachments to draft %s", c.MessageID),
		Preview: map[string]any{
			"messageId":        c.MessageID,
			"attachment_count": len(c.AttachmentUris),
		},
		Done: "Attachments added to draft",
	})
}
