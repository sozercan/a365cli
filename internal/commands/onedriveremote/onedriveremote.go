package onedriveremote

import (
	"fmt"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
)

// odrEndpoint returns the agent365 endpoint for the OneDrive Remote MCP server.
var odrService = config.MustService("onedrive-remote")

// OneDriveRemoteCmd groups all personal OneDrive subcommands.
type OneDriveRemoteCmd struct {
	Info   ODRInfoCmd   `cmd:"" help:"Get OneDrive info"`
	Ls     ODRLsCmd     `cmd:"" help:"List files and folders"`
	Search ODRSearchCmd `cmd:"" help:"Search for files"`
	Get    ODRGetCmd    `cmd:"" help:"Get file/folder metadata"`
	Cat    ODRCatCmd    `cmd:"" help:"Read a small text or binary file"`
	Mkdir  ODRMkdirCmd  `cmd:"" help:"Create a folder"`
	Write  ODRWriteCmd  `cmd:"" help:"Create a text file"`
	Rename ODRRenameCmd `cmd:"" help:"Rename a file or folder"`
	Mv     ODRMvCmd     `cmd:"" aliases:"move" help:"Move a file or folder, optionally renaming it"`
	Rm     ODRRmCmd     `cmd:"" help:"Delete a file or folder"`
	Share  ODRShareCmd  `cmd:"" help:"Share a file or folder"`
	Label  ODRLabelCmd  `cmd:"" help:"Set or remove the sensitivity label on a file"`
	Labels ODRLabelsCmd `cmd:"" help:"List available sensitivity labels"`
	Upload ODRUploadCmd `cmd:"" help:"Upload a small local file"`
	Cp     ODRCpCmd     `cmd:"" help:"Copy a file or folder (async)"`
	Status ODRStatusCmd `cmd:"" help:"Check async operation status"`
}

// --- getOnedrive ---

// ODRInfoCmd gets OneDrive drive info.
type ODRInfoCmd struct{}

func (c *ODRInfoCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(odrService, "getOnedrive", "get OneDrive info", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- getFolderChildrenInMyOnedrive ---

// ODRLsCmd lists files and folders in the root of OneDrive.
type ODRLsCmd struct{}

func (c *ODRLsCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(odrService, "getFolderChildrenInMyOnedrive", "list folder", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- findFileOrFolderInMyDrive ---

// ODRSearchCmd searches for files or folders in OneDrive.
type ODRSearchCmd struct {
	Query string `arg:"" help:"Search query"`
}

func (c *ODRSearchCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(odrService, "findFileOrFolderInMyDrive", "search", map[string]any{
		"searchQuery": c.Query,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- getFileOrFolderMetadataInMyOnedrive ---

// ODRGetCmd gets file or folder metadata by ID or URL.
type ODRGetCmd struct {
	FileOrFolderID commands.NonEmpty `help:"File or folder ID" optional:""`
	URL            commands.NonEmpty `help:"File or folder URL (instead of an ID)" optional:""`
}

func (c *ODRGetCmd) Run(ctx *commands.Context) error {
	var toolName string
	args := map[string]any{}
	switch {
	case c.URL != "" && c.FileOrFolderID == "":
		toolName = "getFileOrFolderMetadataByUrl"
		args["fileOrFolderUrl"] = string(c.URL)
	case c.FileOrFolderID != "" && c.URL == "":
		toolName = "getFileOrFolderMetadataInMyOnedrive"
		args["fileOrFolderId"] = string(c.FileOrFolderID)
	default:
		return fmt.Errorf("pass either --file-or-folder-id or --url")
	}

	data, err := ctx.Read(odrService, toolName, "get metadata", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- readSmallTextFileFromMyOnedrive ---

// ODRCatCmd reads a small text or binary file from OneDrive.
type ODRCatCmd struct {
	FileID string `arg:"" help:"File ID"`
	Binary bool   `help:"Read as binary (base64 output)" optional:""`
}

func (c *ODRCatCmd) Run(ctx *commands.Context) error {
	toolName := "readSmallTextFileFromMyOnedrive"
	if c.Binary {
		toolName = "readSmallBinaryFileFromMyOnedrive"
	}
	data, err := ctx.Read(odrService, toolName, "read file", map[string]any{
		"fileId": c.FileID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- createFolderInMyOnedrive ---

// ODRMkdirCmd creates a folder in OneDrive.
type ODRMkdirCmd struct {
	FolderName string `arg:"" help:"Name for the new folder"`
}

func (c *ODRMkdirCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"folderName": c.FolderName,
	}

	return ctx.Execute(commands.Operation{
		Service: odrService,
		Tool:    "createFolderInMyOnedrive",
		Args:    args,
		Action:  "onedrive-remote.mkdir",
		Summary: fmt.Sprintf("create folder %q", c.FolderName),
		Preview: map[string]any{
			"folderName": c.FolderName,
		},
		Done: "Folder created",
	})
}

// --- createSmallTextFileInMyOnedrive ---

// ODRWriteCmd creates a text file in OneDrive.
type ODRWriteCmd struct {
	Filename    string `arg:"" help:"File name to create"`
	ContentText string `arg:"" help:"Text content for the file"`
}

func (c *ODRWriteCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"filename":    c.Filename,
		"contentText": c.ContentText,
	}

	return ctx.Execute(commands.Operation{
		Service: odrService,
		Tool:    "createSmallTextFileInMyOnedrive",
		Args:    args,
		Action:  "onedrive-remote.write",
		Summary: fmt.Sprintf("create file %q", c.Filename),
		Preview: map[string]any{
			"filename":      c.Filename,
			"contentType":   "text/plain",
			"contentLength": len(c.ContentText),
		},
		Done: "File created",
	})
}

// --- renameFileOrFolderInMyOnedrive ---

// ODRRenameCmd renames a file or folder in OneDrive.
type ODRRenameCmd struct {
	FileOrFolderID      string            `arg:"" help:"File or folder ID"`
	NewFileOrFolderName string            `arg:"" help:"New name"`
	Etag                commands.NonEmpty `arg:"" help:"ETag for concurrency control"`
}

func (c *ODRRenameCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"fileOrFolderId":      c.FileOrFolderID,
		"newFileOrFolderName": c.NewFileOrFolderName,
		"etag":                string(c.Etag),
	}

	return ctx.Execute(commands.Operation{
		Service: odrService,
		Tool:    "renameFileOrFolderInMyOnedrive",
		Args:    args,
		Action:  "onedrive-remote.rename",
		Summary: fmt.Sprintf("rename %s to %q%s", c.FileOrFolderID, c.NewFileOrFolderName, commands.IfUnchanged(c.Etag)),
		Preview: map[string]any{
			"fileOrFolderId":      c.FileOrFolderID,
			"newFileOrFolderName": c.NewFileOrFolderName,
			"etag":                string(c.Etag),
		},
		Done: "Renamed",
	})
}

// --- deleteFileOrFolderInMyOnedrive ---

// ODRRmCmd deletes a file or folder from OneDrive.
type ODRRmCmd struct {
	FileOrFolderID string            `arg:"" help:"File or folder ID"`
	Etag           commands.NonEmpty `arg:"" help:"ETag for concurrency control"`
}

func (c *ODRRmCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"fileOrFolderId": c.FileOrFolderID,
		"etag":           string(c.Etag),
	}

	return ctx.Execute(commands.Operation{
		Service: odrService,
		Tool:    "deleteFileOrFolderInMyOnedrive",
		Args:    args,
		Action:  "onedrive-remote.rm",
		Summary: fmt.Sprintf("delete %s%s", c.FileOrFolderID, commands.IfUnchanged(c.Etag)),
		Preview: map[string]any{
			"fileOrFolderId": c.FileOrFolderID,
			"etag":           string(c.Etag),
		},
		Done: "Deleted",
	})
}

// --- shareFileOrFolderInMyOnedrive ---

// ODRShareCmd shares a file or folder in OneDrive.
type ODRShareCmd struct {
	FileOrFolderID  string   `arg:"" help:"File or folder ID"`
	RecipientEmails []string `arg:"" help:"Recipient email addresses"`
	Roles           string   `help:"Access to grant: read or write" enum:"read,write" required:""`
}

func (c *ODRShareCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"fileOrFolderId":  c.FileOrFolderID,
		"recipientEmails": c.RecipientEmails,
		"roles":           []string{c.Roles},
	}

	return ctx.Execute(commands.Operation{
		Service: odrService,
		Tool:    "shareFileOrFolderInMyOnedrive",
		Args:    args,
		Action:  "onedrive-remote.share",
		Summary: fmt.Sprintf("share %s with %d recipient(s)", c.FileOrFolderID, len(c.RecipientEmails)),
		Preview: map[string]any{
			"fileOrFolderId": c.FileOrFolderID,
			"recipientCount": len(c.RecipientEmails),
			"roles":          c.Roles,
		},
		Done: "Shared",
	})
}

// --- setSensitivityLabelOnFileInMyOnedrive ---

// ODRLabelCmd sets or removes the sensitivity label of a file.
type ODRLabelCmd struct {
	FileID               string `arg:"" help:"File ID"`
	commands.LabelChange `embed:""`
}

func (c *ODRLabelCmd) Run(ctx *commands.Context) error {
	op, err := c.Operation(c.FileID)
	if err != nil {
		return err
	}
	op.Service, op.Tool, op.Action = odrService, "setSensitivityLabelOnFileInMyOnedrive", "onedrive-remote.label"
	op.Preview["sensitivityLabelId"] = string(c.LabelID)
	return ctx.Execute(op)
}
