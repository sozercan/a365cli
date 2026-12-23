package onedriveremote

import (
	"fmt"
	"path/filepath"

	"github.com/sozercan/a365cli/internal/commands"
)

// maxBinaryUploadBytes is the server's "less than 5 MB" limit for
// createSmallBinaryFileInMyOnedrive.
const maxBinaryUploadBytes = 5<<20 - 1

// ODRUploadCmd uploads a small local file to OneDrive.
type ODRUploadCmd struct {
	Path     string            `arg:"" help:"Local file to upload (under 5 MB)" type:"path"`
	Name     commands.NonEmpty `help:"File name in OneDrive (default: the local file name)" optional:""`
	ParentID commands.NonEmpty `help:"Parent folder ID (default: OneDrive root)" optional:""`
}

func (c *ODRUploadCmd) Run(ctx *commands.Context) error {
	content, err := commands.ReadFileBase64(c.Path, maxBinaryUploadBytes)
	if err != nil {
		return err
	}
	name := string(c.Name)
	if name == "" {
		name = filepath.Base(c.Path)
	}
	args := map[string]any{
		"filename":      name,
		"base64Content": content,
	}
	commands.SetNonEmpty(args, "parentFolderId", c.ParentID)

	return ctx.Execute(commands.Operation{
		Service: odrService,
		Tool:    "createSmallBinaryFileInMyOnedrive",
		Args:    args,
		Action:  "onedrive-remote.upload",
		Summary: fmt.Sprintf("upload %q", name),
		Preview: map[string]any{
			"filename":      name,
			"parentId":      c.ParentID,
			"encodedLength": len(content),
		},
		Done: "File uploaded",
	})
}

// ODRCpCmd copies a file or folder. The copy runs asynchronously; pass the
// returned operation token to status.
type ODRCpCmd struct {
	ItemID       string            `arg:"" help:"File or folder ID"`
	DestFolderID string            `arg:"" help:"Destination folder ID"`
	NewName      commands.NonEmpty `help:"New name for the item (default: keep the name)" optional:""`
}

func (c *ODRCpCmd) Run(ctx *commands.Context) error {
	op := transferOperation(c.ItemID, c.DestFolderID, c.NewName)
	op.Tool, op.Action = "copyFileOrFolderInMyOnedrive", "onedrive-remote.cp"
	op.Summary = fmt.Sprintf("copy %s to folder %s", c.ItemID, c.DestFolderID)
	op.Done = "Copy started"
	return ctx.Execute(op)
}

func transferOperation(itemID, destFolderID string, newName commands.NonEmpty) commands.Operation {
	args := map[string]any{
		"sourcefileid": itemID,
		"destfolderid": destFolderID,
	}
	commands.SetNonEmpty(args, "newfilename", newName)
	return commands.Operation{
		Service: odrService,
		Args:    args,
		Preview: map[string]any{
			"itemId":       itemID,
			"destFolderId": destFolderID,
			"newName":      string(newName),
		},
		ShowResult: true, // holds the operation token that status takes
	}
}

// ODRMvCmd moves a file or folder. The server has two tools for it: one moves
// anything, may rename it, and runs asynchronously; the other moves one file
// at once, guarded by its ETag.
type ODRMvCmd struct {
	ItemID       string            `arg:"" help:"File or folder ID"`
	DestFolderID string            `arg:"" help:"Destination folder ID"`
	ETag         commands.NonEmpty `arg:"" name:"etag" optional:"" help:"Only move the item if it still has this ETag (files only)"`
	NewName      commands.NonEmpty `help:"New name for the item (default: keep the name)" optional:""`
}

func (c *ODRMvCmd) Run(ctx *commands.Context) error {
	if c.ETag == "" {
		op := transferOperation(c.ItemID, c.DestFolderID, c.NewName)
		op.Tool, op.Action = "moveFileOrFolderInMyOnedrive", "onedrive-remote.move"
		op.Summary = fmt.Sprintf("move %s to folder %s", c.ItemID, c.DestFolderID)
		op.Done = "Move started"
		return ctx.Execute(op)
	}
	if c.NewName != "" {
		return fmt.Errorf("--new-name cannot be used with an ETag; move the file, then rename it")
	}
	return ctx.Execute(commands.Operation{
		Service: odrService,
		Tool:    "moveSmallFileInMyOnedrive",
		Args: map[string]any{
			"fileId":            c.ItemID,
			"newParentFolderId": c.DestFolderID,
			"etag":              string(c.ETag),
		},
		Action:  "onedrive-remote.mv",
		Summary: fmt.Sprintf("move file %s to folder %s%s", c.ItemID, c.DestFolderID, commands.IfUnchanged(c.ETag)),
		Preview: map[string]any{
			"fileId":            c.ItemID,
			"newParentFolderId": c.DestFolderID,
			"etag":              string(c.ETag),
		},
		Done: "File moved",
	})
}

// ODRStatusCmd checks the status of an async operation.
type ODRStatusCmd struct {
	OperationToken string `arg:"" help:"Operation token returned by cp or mv"`
}

func (c *ODRStatusCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(odrService, "checkOperationStatusInMyOnedrive", "check status", map[string]any{
		"operationToken": c.OperationToken,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// ODRLabelsCmd lists the sensitivity labels available to the user.
type ODRLabelsCmd struct{}

func (c *ODRLabelsCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(odrService, "getSensitivityLabels", "get sensitivity labels", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}
