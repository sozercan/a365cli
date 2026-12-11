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
	File string `help:"Attach a local file (max 4 MB); the message becomes its caption" optional:"" type:"path"`
	URL  string `name:"url" help:"Attach an existing SharePoint or OneDrive file by URL; the message becomes its caption" optional:""`
	Name string `help:"File name for an uploaded --file (default: the local file name)" optional:""`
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

// addFileArgs adds the attachment and caption to args and returns a display
// summary that never includes file content.
func addFileArgs(args map[string]any, att Attachment, caption string) (map[string]any, error) {
	if err := att.validate(); err != nil {
		return nil, err
	}
	display := map[string]any{"messageLength": len(caption)}
	if caption != "" {
		args["message"] = caption
	}
	if att.URL != "" {
		args["fileUrl"] = att.URL
		display["source"] = "url"
		return display, nil
	}
	content, err := commands.ReadFileBase64(att.File, maxTeamsUploadBytes)
	if err != nil {
		return nil, err
	}
	name := att.Name
	if name == "" {
		name = filepath.Base(att.File)
	}
	args["fileContentBase64"] = content
	args["fileName"] = name
	display["source"] = "upload"
	display["fileName"] = name
	display["encodedLength"] = len(content)
	return display, nil
}

// ChannelsFilesCmd lists files shared in a channel.
type ChannelsFilesCmd struct {
	TeamID    string `arg:"" help:"Team ID"`
	ChannelID string `arg:"" help:"Channel ID"`
	Max       int    `help:"Files per page (1-50)" default:"50"`
	NextLink  string `name:"next-link" help:"nextLink from a previous page" optional:""`
}

func (c *ChannelsFilesCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"teamId": c.TeamID, "channelId": c.ChannelID}
	if c.NextLink != "" {
		args["nextLink"] = c.NextLink
	} else if c.Max > 0 && c.Max != 50 {
		args["top"] = c.Max
	}

	data, err := ctx.CallToolData(teamsEndpoint(), "ListChannelFiles", "list channel files", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}
