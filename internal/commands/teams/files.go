package teams

import (
	"fmt"
	"path/filepath"

	"github.com/sozercan/a365cli/internal/commands"
)

// maxTeamsUploadBytes is the server's limit for fileContentBase64 uploads.
const maxTeamsUploadBytes = 4 << 20

// Attachment selects an optional file for chats send, channels post, and dm:
// a local file to upload, or an existing SharePoint/OneDrive file by URL.
type Attachment struct {
	File string            `help:"Attach a local file (max 4 MB); the message becomes its caption" optional:"" type:"path"`
	URL  commands.NonEmpty `name:"url" help:"Attach an existing SharePoint or OneDrive file by URL; the message becomes its caption" optional:""`
	Name commands.NonEmpty `help:"File name for an uploaded --file (default: the local file name)" optional:""`
}

// present reports whether a file or URL was given.
func (a Attachment) present() bool {
	return a.File != "" || a.URL != ""
}

func (a Attachment) validate() error {
	if a.File != "" && a.URL != "" {
		return fmt.Errorf("pass only one of --file or --url")
	}
	if a.Name != "" && a.File == "" {
		return fmt.Errorf("--name applies only to --file uploads")
	}
	return nil
}

// messageTarget is a kind of place a message goes: Teams has a separate tool
// for text and for files in each.
type messageTarget struct{ textTool, fileTool string }

var (
	channelMessages = messageTarget{"SendMessageToChannel", "SendFileToChannel"}
	chatMessages    = messageTarget{"SendMessageToChat", "SendFileToChat"}
	directMessages  = messageTarget{"SendMessageToUser", "SendFileToUser"}
)

// messageOperation starts an operation that sends text, or a file with the text
// as its caption. The caller adds the destination and descriptions. The
// preview never includes the text or the file's content.
func messageOperation(target messageTarget, text string, att Attachment) (commands.Operation, error) {
	op := commands.Operation{
		Service: teamsService,
		Tool:    target.textTool,
		Args:    map[string]any{},
		Preview: map[string]any{},
	}
	if err := att.validate(); err != nil {
		return op, err
	}
	if !att.present() {
		if text == "" {
			return op, fmt.Errorf("pass a message, or --file/--url to send a file")
		}
		op.Args["content"] = text
		op.Preview["contentLength"] = len(text)
		return op, nil
	}

	op.Tool = target.fileTool
	op.Preview["messageLength"] = len(text)
	if text != "" {
		op.Args["message"] = text
	}
	if att.URL != "" {
		op.Args["fileUrl"] = string(att.URL)
		op.Preview["source"] = "url"
		return op, nil
	}
	content, err := commands.ReadFileBase64(att.File, maxTeamsUploadBytes)
	if err != nil {
		return op, err
	}
	name := string(att.Name)
	if name == "" {
		name = filepath.Base(att.File)
	}
	op.Args["fileContentBase64"] = content
	op.Args["fileName"] = name
	op.Preview["source"] = "upload"
	op.Preview["fileName"] = name
	op.Preview["encodedLength"] = len(content)
	return op, nil
}

// ChannelsFilesCmd lists files shared in a channel.
type ChannelsFilesCmd struct {
	TeamID    string            `arg:"" help:"Team ID"`
	ChannelID string            `arg:"" help:"Channel ID"`
	Max       int               `help:"Files per page (1-50)" default:"50"`
	NextLink  commands.NonEmpty `name:"next-link" help:"nextLink from a previous page" optional:""`
}

func (c *ChannelsFilesCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"teamId": c.TeamID, "channelId": c.ChannelID}
	if c.NextLink != "" {
		args["nextLink"] = string(c.NextLink)
	} else if c.Max > 0 {
		args["top"] = c.Max
	}

	data, err := ctx.Read(teamsService, "ListChannelFiles", "list channel files", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}
