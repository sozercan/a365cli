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
	Path     string `arg:"" help:"Local file to upload (under 5 MB)" type:"path"`
	Name     string `help:"File name in OneDrive (default: the local file name)" optional:""`
	ParentID string `help:"Parent folder ID (default: OneDrive root)" optional:""`
}

func (c *ODRUploadCmd) Run(ctx *commands.Context) error {
	content, err := commands.ReadFileBase64(c.Path, maxBinaryUploadBytes)
	if err != nil {
		return err
	}
	name := c.Name
	if name == "" {
		name = filepath.Base(c.Path)
	}
	args := map[string]any{
		"filename":      name,
		"base64Content": content,
	}
	if c.ParentID != "" {
		args["parentFolderId"] = c.ParentID
	}

	if ctx.DryRun {
		return ctx.ValidateDryRun(odrEndpoint(), "createSmallBinaryFileInMyOnedrive",
			fmt.Sprintf("upload %q", name),
			map[string]any{
				"action":        "onedrive-remote.upload",
				"filename":      name,
				"parentId":      c.ParentID,
				"encodedLength": len(content),
			},
			args,
		)
	}

	data, err := ctx.CallToolData(odrEndpoint(), "createSmallBinaryFileInMyOnedrive", "create file", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("File uploaded", data)
}

// ODRTransferArgs are shared by cp and move.
type ODRTransferArgs struct {
	ItemID       string `arg:"" help:"File or folder ID"`
	DestFolderID string `arg:"" help:"Destination folder ID"`
	NewName      string `help:"New name for the item (default: keep the name)" optional:""`
}

func odrTransferArgs(a ODRTransferArgs) map[string]any {
	args := map[string]any{
		"sourcefileid": a.ItemID,
		"destfolderid": a.DestFolderID,
	}
	if a.NewName != "" {
		args["newfilename"] = a.NewName
	}
	return args
}

func odrTransferDisplay(a ODRTransferArgs, action string) map[string]any {
	return map[string]any{
		"action":       action,
		"itemId":       a.ItemID,
		"destFolderId": a.DestFolderID,
		"newName":      a.NewName,
	}
}

// ODRCpCmd copies a file or folder. The copy runs asynchronously; pass the
// returned operation token to status.
type ODRCpCmd struct {
	ODRTransferArgs `embed:""`
}

func (c *ODRCpCmd) Run(ctx *commands.Context) error {
	args := odrTransferArgs(c.ODRTransferArgs)
	if ctx.DryRun {
		return ctx.ValidateDryRun(odrEndpoint(), "copyFileOrFolderInMyOnedrive",
			fmt.Sprintf("copy %s to folder %s", c.ItemID, c.DestFolderID),
			odrTransferDisplay(c.ODRTransferArgs, "onedrive-remote.cp"),
			args,
		)
	}

	data, err := ctx.CallToolData(odrEndpoint(), "copyFileOrFolderInMyOnedrive", "copy", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutationResult("Copy started", data)
}

// ODRMoveCmd moves a file or folder. Unlike mv it handles folders and
// renaming, and needs no ETag.
type ODRMoveCmd struct {
	ODRTransferArgs `embed:""`
}

func (c *ODRMoveCmd) Run(ctx *commands.Context) error {
	args := odrTransferArgs(c.ODRTransferArgs)
	if ctx.DryRun {
		return ctx.ValidateDryRun(odrEndpoint(), "moveFileOrFolderInMyOnedrive",
			fmt.Sprintf("move %s to folder %s", c.ItemID, c.DestFolderID),
			odrTransferDisplay(c.ODRTransferArgs, "onedrive-remote.move"),
			args,
		)
	}

	data, err := ctx.CallToolData(odrEndpoint(), "moveFileOrFolderInMyOnedrive", "move", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutationResult("Move started", data)
}

// ODRStatusCmd checks the status of an async operation.
type ODRStatusCmd struct {
	OperationToken string `arg:"" help:"Operation token returned by cp or move"`
}

func (c *ODRStatusCmd) Run(ctx *commands.Context) error {
	data, err := ctx.CallToolData(odrEndpoint(), "checkOperationStatusInMyOnedrive", "check status", map[string]any{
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
	data, err := ctx.CallToolData(odrEndpoint(), "getSensitivityLabels", "get sensitivity labels", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}
