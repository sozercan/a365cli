package commands

import (
	"regexp"
	"strings"
)

// MailCmd groups all Mail subcommands.
type MailCmd struct {
	Search   Tool[mailSearch] `cmd:"" help:"Search emails (OData query)" tool:"SearchMessagesQueryParameters" summary:"search" table:"mail"`
	SearchNL Tool[struct {
		Query string `arg:"" help:"Natural language query (e.g. 'emails from John about budget')" json:"message"`
	}] `cmd:"" name:"search-nl" help:"Search emails (natural language)" tool:"SearchMessages" summary:"search"`
	Get  Tool[mailRef] `cmd:"" help:"Get an email by ID" tool:"GetMessage" summary:"get message"`
	Send Tool[struct {
		To      []string `arg:"" help:"Recipient email addresses" json:"to" preview:"to_count,len"`
		Subject string   `help:"Email subject" json:"subject" required:"" preview:"subject_len,len"`
		Body    string   `help:"Email body" json:"body" required:"" preview:"body_len,len"`
		CC      []string `help:"CC recipients" json:"cc,omitempty" preview:"cc_count,len"`
		BCC     []string `help:"BCC recipients" json:"bcc,omitempty" preview:"bcc_count,len"`
	}] `cmd:"" help:"Send an email" tool:"SendEmailWithAttachments" summary:"send email to {to:len} recipient(s)" done:"Email sent"`
	Reply Tool[struct {
		ID      string `arg:"" help:"Message ID to reply to" json:"id" preview:"id"`
		Comment string `arg:"" help:"Reply text" json:"comment,omitempty" preview:"comment_len,len"`
		replyNow
	}] `cmd:"" help:"Reply to an email" tool:"ReplyToMessage" summary:"reply to message {id}" done:"Reply"`
	ReplyAll Tool[struct {
		ID      string `arg:"" help:"Message ID to reply-all to" json:"id" preview:"id"`
		Comment string `arg:"" help:"Reply text" json:"comment,omitempty" preview:"comment_len,len"`
		replyNow
	}] `cmd:"" name:"reply-all" help:"Reply all to an email" tool:"ReplyAllToMessage" summary:"reply-all to message {id}" done:"Reply-all"`
	Forward Tool[struct {
		ID      string   `arg:"" help:"Message ID to forward" json:"messageId" preview:"id"`
		To      []string `arg:"" help:"Forward recipients" json:"additionalTo" preview:"recipient_count,len"`
		Comment string   `help:"Introductory comment" json:"introComment,omitempty" preview:"intro_comment_len,len"`
	}] `cmd:"" help:"Forward an email" tool:"ForwardMessage" summary:"forward message {messageId} to {additionalTo:len} recipient(s)" done:"Email forwarded"`
	Delete Tool[mailRef] `cmd:"" help:"Delete an email" tool:"DeleteMessage" summary:"delete message {id}" done:"Email deleted"`
	Flag   Tool[struct {
		ID     string `arg:"" help:"Message ID" json:"messageId" preview:"messageId"`
		Status string `arg:"" help:"Flag status: Flagged, Complete, or NotFlagged" json:"flagStatus" enum:"Flagged,Complete,NotFlagged" preview:"flagStatus"`
	}] `cmd:"" help:"Flag/unflag an email" tool:"FlagEmail" summary:"flag email {messageId} as {flagStatus}" done:"Email flagged as {flagStatus}"`
	Draft Tool[struct {
		Subject string   `help:"Email subject" json:"subject,omitempty" preview:"subject_len,len"`
		Body    string   `help:"Email body" json:"body,omitempty" preview:"body_len,len"`
		To      []string `help:"To recipients" json:"to,omitempty" preview:"to_count,len"`
		CC      []string `help:"CC recipients" json:"cc,omitempty" preview:"cc_count,len"`
	}] `cmd:"" help:"Create a draft email" tool:"CreateDraftMessage" summary:"create draft email" done:"Draft created"`
	SendDraft Tool[struct {
		ID string `arg:"" help:"Draft message ID" json:"id" preview:"id"`
	}] `cmd:"" name:"send-draft" help:"Send a draft email" tool:"SendDraftMessage" summary:"send draft {id}" done:"Draft sent"`
	Attachments Tool[struct {
		ID string `arg:"" help:"Message ID" json:"messageId"`
	}] `cmd:"" help:"List attachments on an email" tool:"GetAttachments" summary:"get attachments"`
	Update Tool[struct {
		mailRef
		Subject    *string  `help:"New subject (empty to clear it)" json:"subject,omitempty" preview:"subject_len,len"`
		Body       *string  `help:"New body (empty to clear it)" json:"body,omitempty" preview:"body_len,len"`
		Importance NonEmpty `help:"Importance: Low, Normal, or High" json:"importance,omitempty" preview:"importance"`
		Categories []string `help:"Categories to set (empty to remove them all)" json:"categories,omitzero" clearable:"" preview:"categories_count,len"`
	}] `cmd:"" help:"Update an email" tool:"UpdateMessage" summary:"update message {id}" update:"" done:"Email updated"`
	Download Tool[mailAttachmentRef] `cmd:"" help:"Download an attachment" tool:"DownloadAttachment" summary:"download attachment"`
	Upload   Tool[struct {
		MessageID     string `arg:"" help:"Message ID" json:"messageId" preview:"messageId"`
		FileName      string `arg:"" help:"File name for the attachment" json:"fileName" preview:"file_name_len,len"`
		ContentBase64 string `arg:"" help:"Base64-encoded file content" json:"contentBase64" preview:"content_base64_len,len"`
		Large         bool   `help:"Use large attachment upload (for files >3MB)" json:"-" default:"false" preview:"large" tool:"UploadLargeAttachment"`
	}] `cmd:"" name:"upload-attachment" help:"Upload an attachment to a message" tool:"UploadAttachment" summary:"upload attachment to message {messageId}" done:"Attachment uploaded"`
	DeleteAttach Tool[mailAttachmentRef] `cmd:"" name:"delete-attachment" help:"Delete an attachment" tool:"DeleteAttachment" summary:"delete attachment {attachmentId} from message {messageId}" done:"Attachment deleted"`
	UpdateDraft  Tool[struct {
		MessageID string   `arg:"" help:"Draft message ID" json:"messageId" preview:"messageId"`
		To        []string `help:"To recipients (empty to remove them all)" json:"to,omitzero" clearable:"" preview:"to_count,len"`
		CC        []string `help:"CC recipients (empty to remove them all)" json:"cc,omitzero" clearable:"" preview:"cc_count,len"`
		BCC       []string `help:"BCC recipients (empty to remove them all)" json:"bcc,omitzero" clearable:"" preview:"bcc_count,len"`
		Subject   *string  `help:"New subject (empty to clear it)" json:"subject,omitempty" preview:"subject_len,len"`
		Body      *string  `help:"New body (empty to clear it)" json:"body,omitempty" preview:"body_len,len"`
	}] `cmd:"" name:"update-draft" help:"Update a draft email" tool:"UpdateDraft" summary:"update draft {messageId}" update:"" done:"Draft updated"`
	DraftAttach Tool[struct {
		MessageID      string   `arg:"" help:"Draft message ID" json:"messageId" preview:"messageId"`
		AttachmentUris []string `arg:"" help:"URIs of attachments to add" json:"attachmentUris" preview:"attachment_count,len"`
	}] `cmd:"" name:"draft-attachments" help:"Add attachments to a draft" tool:"AddDraftAttachments" summary:"add attachments to draft {messageId}" done:"Attachments added to draft"`
	ReplyThread Tool[struct {
		MessageID string `arg:"" help:"Message ID to reply to" json:"messageId" preview:"messageId"`
		Comment   string `arg:"" optional:"" help:"Reply text placed above the thread" json:"introComment,omitempty" preview:"comment_len,len"`
		replyLater
	}] `cmd:"" name:"reply-thread" help:"Reply with full conversation thread" tool:"ReplyWithFullThread" summary:"reply with full thread to message {messageId}" done:"Reply with full thread"`
	ReplyAllThread Tool[struct {
		MessageID string `arg:"" help:"Message ID to reply-all to" json:"messageId" preview:"messageId"`
		Comment   string `arg:"" optional:"" help:"Reply text placed above the thread" json:"introComment,omitempty" preview:"comment_len,len"`
		replyLater
	}] `cmd:"" name:"reply-all-thread" help:"Reply-all with full conversation thread" tool:"ReplyAllWithFullThread" summary:"reply-all with full thread to message {messageId}" done:"Reply-all with full thread"`
	ForwardThread Tool[struct {
		ID      string   `arg:"" help:"Message ID to forward" json:"messageId" preview:"messageId"`
		To      []string `arg:"" help:"Forward recipients" json:"additionalTo" preview:"recipient_count,len"`
		Comment string   `help:"Introductory comment" json:"introComment,omitempty" preview:"intro_comment_len,len"`
	}] `cmd:"" name:"forward-thread" help:"Forward with full conversation thread" tool:"ForwardMessageWithFullThread" summary:"forward with full thread message {messageId} to {additionalTo:len} recipient(s)" done:"Email forwarded with full thread"`
}

type mailRef struct {
	ID string `arg:"" help:"Message ID" json:"id" preview:"id"`
}

type mailAttachmentRef struct {
	MessageID    string `arg:"" help:"Message ID" json:"messageId" preview:"messageId"`
	AttachmentID string `arg:"" help:"Attachment ID" json:"attachmentId" preview:"attachmentId"`
}

type mailSearch struct {
	Query string `arg:"" help:"Search phrase (e.g. budget, or from:alice), or OData query parameters starting with ? (e.g. '?$filter=isRead eq false')" json:"-"`
	Max   int    `help:"Maximum number of results" json:"-" default:"20"`
}

func (s *mailSearch) prepare(op *Operation) error {
	query := searchParameters(s.Query)
	op.Args["queryParameters"] = query
	if !topParameter.MatchString(query) { // else the query itself says how many to get
		op.Paging = Paging{CursorArg: "nextLink"}
	}
	return nil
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
	case odataParameter.MatchString(query):
		return "?" + strings.TrimPrefix(query, "?")
	default:
		return `?$search="` + phraseEscaper.Replace(query) + `"`
	}
}

// replyNow and replyLater decide what becomes of a reply. The server only drafts
// one unless told to send it, so whether it was sent is always stated, to the
// server and the user.
type replyNow struct {
	Send bool `help:"Send immediately (--no-send creates a draft)" json:"sendImmediately" default:"true" negatable:"" preview:"send_immediately"`
}

// replyLater drafts by default, because a reply that quotes the thread may be
// run with no text of its own.
type replyLater struct {
	Send bool `help:"Send immediately (otherwise creates a draft)" json:"sendImmediately" preview:"send_immediately"`
}

func (r *replyNow) prepare(op *Operation) error { return replyLater{r.Send}.prepare(op) }

func (r replyLater) prepare(op *Operation) error {
	if r.Send {
		op.Done += " sent"
		return nil
	}
	op.Summary = "draft a " + op.Summary
	op.Done += " draft created; send it with 'a365 mail send-draft'"
	op.ShowResult = true // the draft's ID is needed to send it
	return nil
}
