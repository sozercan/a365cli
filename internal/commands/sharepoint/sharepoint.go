package sharepoint

import (
	"fmt"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
)

// spEndpoint returns the agent365 endpoint for the SharePoint MCP server.
var spService = config.MustService("sharepoint")

// SharePointCmd groups all SharePoint subcommands. Files and folders are
// addressed by document library (drive) ID and item (DriveItem) ID; use
// find, libs, ls, and search to discover them.
type SharePointCmd struct {
	Find   SPFindSiteCmd `cmd:"" help:"Find SharePoint sites"`
	Libs   SPListLibsCmd `cmd:"" help:"List document libraries in a site"`
	Ls     SPListCmd     `cmd:"" help:"List folder contents"`
	Get    SPGetCmd      `cmd:"" help:"Get file/folder metadata"`
	Cat    SPCatCmd      `cmd:"" help:"Read a small file"`
	Search SPSearchCmd   `cmd:"" help:"Search for files or folders"`
	Mkdir  SPMkdirCmd    `cmd:"" help:"Create a folder"`
	Write  SPWriteCmd    `cmd:"" help:"Create a small text or binary file"`
	Upload SPUploadCmd   `cmd:"" help:"Copy a file from a SharePoint or OneDrive URL into a library (server-side, async)"`
	Rm     SPDeleteCmd   `cmd:"" help:"Delete a file or folder"`
	Mv     SPMoveCmd     `cmd:"" help:"Move a file or folder"`
	Cp     SPCopyCmd     `cmd:"" help:"Copy a file or folder"`
	Rename SPRenameCmd   `cmd:"" help:"Rename a file or folder"`
	Share  SPShareCmd    `cmd:"" help:"Share a file or folder with people"`
	Labels SPLabelsCmd   `cmd:"" help:"List available sensitivity labels"`
	Label  SPLabelCmd    `cmd:"" help:"Set or remove the sensitivity label on a file"`
	Status SPStatusCmd   `cmd:"" help:"Check async operation status"`
}

// --- findSite ---

// SPFindSiteCmd finds SharePoint sites.
type SPFindSiteCmd struct {
	Query  commands.NonEmpty `help:"Full or partial site name" optional:""`
	Cursor commands.NonEmpty `help:"Page cursor (nextPageCursor from a previous response)" optional:""`
}

func (c *SPFindSiteCmd) Run(ctx *commands.Context) error {
	args := map[string]any{}
	commands.SetNonEmpty(args, "searchQuery", c.Query)
	commands.SetNonEmpty(args, "pageCursor", c.Cursor)

	data, err := ctx.Read(spService, "findSite", "find site", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- listDocumentLibrariesInSite / getDefaultDocumentLibraryInSite ---

// SPListLibsCmd lists document libraries in a site, or gets the default library.
type SPListLibsCmd struct {
	SiteID  commands.NonEmpty `help:"Site ID (from find)" optional:""`
	Default bool              `help:"Get the default document library only" optional:""`
	Cursor  commands.NonEmpty `help:"Page cursor (nextPageCursor from a previous response)" optional:""`
}

func (c *SPListLibsCmd) Run(ctx *commands.Context) error {
	if c.Default && c.Cursor != "" {
		return fmt.Errorf("--cursor cannot be used with --default")
	}
	args := map[string]any{}
	commands.SetNonEmpty(args, "siteId", c.SiteID)

	toolName := "listDocumentLibrariesInSite"
	if c.Default {
		toolName = "getDefaultDocumentLibraryInSite"
	} else if c.Cursor != "" {
		args["pageCursor"] = string(c.Cursor)
	}

	data, err := ctx.Read(spService, toolName, "list libraries", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- getFolderChildren ---

// SPListCmd lists folder contents.
type SPListCmd struct {
	LibraryID string            `arg:"" help:"Document library (drive) ID"`
	FolderID  commands.NonEmpty `help:"Folder ID (default: library root)" optional:""`
	Cursor    commands.NonEmpty `help:"Page cursor (nextPageCursor from a previous response)" optional:""`
}

func (c *SPListCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"documentLibraryId": c.LibraryID,
	}
	commands.SetNonEmpty(args, "parentFolderId", c.FolderID)
	commands.SetNonEmpty(args, "pageCursor", c.Cursor)

	data, err := ctx.Read(spService, "getFolderChildren", "list folder", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- getFileOrFolderMetadata / getFileOrFolderMetadataByUrl ---

// SPGetCmd gets file or folder metadata by IDs or by URL.
type SPGetCmd struct {
	LibraryID commands.NonEmpty `arg:"" optional:"" help:"Document library (drive) ID"`
	ItemID    commands.NonEmpty `arg:"" optional:"" help:"File or folder (DriveItem) ID"`
	URL       commands.NonEmpty `help:"File or folder URL (instead of IDs)" optional:""`
}

func (c *SPGetCmd) Run(ctx *commands.Context) error {
	if c.URL != "" {
		if c.LibraryID != "" || c.ItemID != "" {
			return fmt.Errorf("pass either --url or <library-id> <item-id>, not both")
		}
		data, err := ctx.Read(spService, "getFileOrFolderMetadataByUrl", "get metadata", map[string]any{
			"fileOrFolderUrl": string(c.URL),
		})
		if err != nil {
			return err
		}
		return ctx.Output.PrintItem(data)
	}

	if c.LibraryID == "" || c.ItemID == "" {
		return fmt.Errorf("pass <library-id> <item-id>, or --url")
	}
	data, err := ctx.Read(spService, "getFileOrFolderMetadata", "get metadata", map[string]any{
		"documentLibraryId": string(c.LibraryID),
		"fileOrFolderId":    string(c.ItemID),
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- readSmallTextFile / readSmallBinaryFile ---

// SPCatCmd reads a small file from SharePoint.
type SPCatCmd struct {
	LibraryID string `arg:"" help:"Document library (drive) ID"`
	FileID    string `arg:"" help:"File (DriveItem) ID"`
	Binary    bool   `help:"Read as binary (base64 output)" optional:""`
}

func (c *SPCatCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"documentLibraryId": c.LibraryID,
		"fileId":            c.FileID,
	}

	toolName := "readSmallTextFile"
	if c.Binary {
		toolName = "readSmallBinaryFile"
	}

	data, err := ctx.Read(spService, toolName, "read file", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- findFileOrFolder ---

// SPSearchCmd searches for files or folders by name.
type SPSearchCmd struct {
	Query     string            `arg:"" help:"Full or partial file or folder name"`
	LibraryID commands.NonEmpty `help:"Limit search to a document library (drive) ID" optional:""`
	Cursor    commands.NonEmpty `help:"Page cursor (nextPageCursor from a previous response)" optional:""`
}

func (c *SPSearchCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"searchQuery": c.Query,
	}
	commands.SetNonEmpty(args, "documentLibraryId", c.LibraryID)
	commands.SetNonEmpty(args, "pageCursor", c.Cursor)

	data, err := ctx.Read(spService, "findFileOrFolder", "search", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- createFolder ---

// SPMkdirCmd creates a folder in SharePoint.
type SPMkdirCmd struct {
	LibraryID  string            `arg:"" help:"Document library (drive) ID"`
	FolderName string            `arg:"" help:"Name for the new folder"`
	ParentID   commands.NonEmpty `help:"Parent folder ID (default: library root)" optional:""`
}

func (c *SPMkdirCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"documentLibraryId": c.LibraryID,
		"folderName":        c.FolderName,
	}
	commands.SetNonEmpty(args, "parentFolderId", c.ParentID)

	return ctx.Execute(commands.Operation{
		Service: spService,
		Tool:    "createFolder",
		Args:    args,
		Action:  "sharepoint.mkdir",
		Summary: fmt.Sprintf("create folder %q in library %s", c.FolderName, c.LibraryID),
		Preview: map[string]any{
			"libraryId":  c.LibraryID,
			"parentId":   c.ParentID,
			"folderName": c.FolderName,
		},
		Done: "Folder created",
	})
}

// --- createSmallTextFile / createSmallBinaryFile ---

// SPWriteCmd creates a text or binary file in SharePoint.
type SPWriteCmd struct {
	LibraryID     string            `arg:"" help:"Document library (drive) ID"`
	FileName      string            `arg:"" help:"File name to create, including extension"`
	ParentID      commands.NonEmpty `help:"Parent folder ID (default: library root)" optional:""`
	Content       *string           `help:"Text content for the file" optional:""`
	File          string            `help:"Local file to upload as binary content (under 5 MB)" optional:"" type:"path"`
	ContentBase64 *string           `name:"content-base64" help:"Base64-encoded content (for binary files)" optional:""`
}

// maxSPBinaryBytes is the server's "less than 5 MB" limit for
// createSmallBinaryFile.
const maxSPBinaryBytes = 5<<20 - 1

func (c *SPWriteCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"documentLibraryId": c.LibraryID,
		"filename":          c.FileName,
	}
	commands.SetNonEmpty(args, "parentfolderId", c.ParentID)

	// The flag that was given decides the kind of file, not its content, so an
	// empty local file is still created as a binary one.
	toolName, contentKind, content := "createSmallTextFile", "text", ""
	switch {
	case c.File != "" && c.Content == nil && c.ContentBase64 == nil:
		encoded, err := commands.ReadFileBase64(c.File, maxSPBinaryBytes)
		if err != nil {
			return err
		}
		toolName, contentKind, content = "createSmallBinaryFile", "binary", encoded
	case c.ContentBase64 != nil && c.Content == nil && c.File == "":
		toolName, contentKind, content = "createSmallBinaryFile", "binary", *c.ContentBase64
	case c.Content != nil && c.ContentBase64 == nil && c.File == "":
		content = *c.Content
	case c.Content != nil || c.ContentBase64 != nil || c.File != "":
		return fmt.Errorf("--content, --file, and --content-base64 are mutually exclusive")
	}
	if contentKind == "binary" {
		args["base64Content"] = content
	} else {
		args["contentText"] = content
	}

	return ctx.Execute(commands.Operation{
		Service: spService,
		Tool:    toolName,
		Args:    args,
		Action:  "sharepoint.write",
		Summary: fmt.Sprintf("create file %q in library %s", c.FileName, c.LibraryID),
		Preview: map[string]any{
			"libraryId":     c.LibraryID,
			"parentId":      c.ParentID,
			"fileName":      c.FileName,
			"contentKind":   contentKind,
			"contentLength": len(content),
		},
		Done: "File created",
	})
}

// --- uploadFileFromUrl ---

// SPUploadCmd copies a file from a SharePoint or OneDrive URL into a library.
type SPUploadCmd struct {
	SourceURL string            `arg:"" help:"SharePoint or OneDrive URL of the source file"`
	LibraryID string            `arg:"" help:"Destination document library (drive) ID"`
	FolderID  commands.NonEmpty `help:"Destination folder ID (default: library root)" optional:""`
	FileName  commands.NonEmpty `help:"New file name (default: the source file name)" optional:""`
}

func (c *SPUploadCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"sourceUrl":                    c.SourceURL,
		"destinationDocumentLibraryId": c.LibraryID,
	}
	commands.SetNonEmpty(args, "destinationFolderId", c.FolderID)
	commands.SetNonEmpty(args, "filename", c.FileName)

	return ctx.Execute(commands.Operation{
		Service: spService,
		Tool:    "uploadFileFromUrl",
		Args:    args,
		Action:  "sharepoint.upload",
		Summary: fmt.Sprintf("upload file to library %s", c.LibraryID),
		Preview: map[string]any{
			"sourceUrlLength": len(c.SourceURL),
			"libraryId":       c.LibraryID,
			"folderId":        c.FolderID,
			"fileName":        c.FileName,
		},
		Done:       "Upload started",
		ShowResult: true,
	})
}

// --- deleteFileOrFolder ---

// SPDeleteCmd deletes a file or folder from SharePoint.
type SPDeleteCmd struct {
	LibraryID string            `arg:"" help:"Document library (drive) ID"`
	ItemID    string            `arg:"" help:"File or folder (DriveItem) ID"`
	ETag      commands.NonEmpty `name:"etag" help:"Only delete if the item still has this ETag (from get)" optional:""`
}

func (c *SPDeleteCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"documentLibraryId": c.LibraryID,
		"fileOrFolderId":    c.ItemID,
	}
	commands.SetNonEmpty(args, "etag", c.ETag)
	action := fmt.Sprintf("delete item %s from library %s%s", c.ItemID, c.LibraryID, commands.IfUnchanged(c.ETag))

	return ctx.Execute(commands.Operation{
		Service: spService,
		Tool:    "deleteFileOrFolder",
		Args:    args,
		Action:  "sharepoint.rm",
		Summary: action,
		Preview: map[string]any{
			"libraryId": c.LibraryID,
			"itemId":    c.ItemID,
			"etag":      string(c.ETag),
		},
		Done: "Deleted",
	})
}

// --- moveFileOrFolder / copyFileOrFolder ---

// SPTransferArgs are shared by mv and cp.
type SPTransferArgs struct {
	SourceLibraryID string            `arg:"" help:"Source document library (drive) ID"`
	ItemID          string            `arg:"" help:"File or folder (DriveItem) ID"`
	DestLibraryID   string            `arg:"" help:"Destination document library (drive) ID"`
	DestFolderID    string            `arg:"" help:"Destination folder ID"`
	NewName         commands.NonEmpty `help:"New name for the item (default: keep the name)" optional:""`
}

func transferArgs(a SPTransferArgs) map[string]any {
	args := map[string]any{
		"sourcedoclibid": a.SourceLibraryID,
		"sourcefileid":   a.ItemID,
		"destdoclibid":   a.DestLibraryID,
		"destfolderid":   a.DestFolderID,
	}
	commands.SetNonEmpty(args, "newfilename", a.NewName)
	return args
}

func transferPreview(a SPTransferArgs) map[string]any {
	return map[string]any{
		"sourceLibraryId": a.SourceLibraryID,
		"itemId":          a.ItemID,
		"destLibraryId":   a.DestLibraryID,
		"destFolderId":    a.DestFolderID,
		"newName":         a.NewName,
	}
}

// SPMoveCmd moves a file or folder within SharePoint.
type SPMoveCmd struct {
	SPTransferArgs `embed:""`
}

func (c *SPMoveCmd) Run(ctx *commands.Context) error {
	return ctx.Execute(commands.Operation{
		Service: spService,
		Tool:    "moveFileOrFolder",
		Args:    transferArgs(c.SPTransferArgs),
		Action:  "sharepoint.mv",
		Summary: fmt.Sprintf("move item %s to folder %s", c.ItemID, c.DestFolderID),
		Preview: transferPreview(c.SPTransferArgs),
		Done:    "Moved",
	})
}

// SPCopyCmd copies a file or folder within SharePoint. The copy runs
// asynchronously; pass the returned operation token to status.
type SPCopyCmd struct {
	SPTransferArgs `embed:""`
}

func (c *SPCopyCmd) Run(ctx *commands.Context) error {
	return ctx.Execute(commands.Operation{
		Service:    spService,
		Tool:       "copyFileOrFolder",
		Args:       transferArgs(c.SPTransferArgs),
		Action:     "sharepoint.cp",
		Summary:    fmt.Sprintf("copy item %s to folder %s", c.ItemID, c.DestFolderID),
		Preview:    transferPreview(c.SPTransferArgs),
		Done:       "Copy started",
		ShowResult: true,
	})
}

// --- renameFileOrFolder ---

// SPRenameCmd renames a file or folder.
type SPRenameCmd struct {
	LibraryID string            `arg:"" help:"Document library (drive) ID"`
	ItemID    string            `arg:"" help:"File or folder (DriveItem) ID"`
	NewName   string            `arg:"" help:"New name for the item"`
	ETag      commands.NonEmpty `name:"etag" help:"Only rename if the item still has this ETag (from get)" optional:""`
}

func (c *SPRenameCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"documentLibraryId":   c.LibraryID,
		"fileOrFolderId":      c.ItemID,
		"newFileOrFolderName": c.NewName,
	}
	commands.SetNonEmpty(args, "etag", c.ETag)

	return ctx.Execute(commands.Operation{
		Service: spService,
		Tool:    "renameFileOrFolder",
		Args:    args,
		Action:  "sharepoint.rename",
		Summary: fmt.Sprintf("rename item %s to %q%s", c.ItemID, c.NewName, commands.IfUnchanged(c.ETag)),
		Preview: map[string]any{
			"libraryId": c.LibraryID,
			"itemId":    c.ItemID,
			"newName":   c.NewName,
			"etag":      string(c.ETag),
		},
		Done: "Renamed",
	})
}

// --- shareFileOrFolder ---

// SPShareCmd invites people to a file or folder.
type SPShareCmd struct {
	LibraryID string            `arg:"" help:"Document library (drive) ID"`
	ItemID    string            `arg:"" help:"File or folder (DriveItem) ID"`
	To        []string          `help:"Recipient email (repeatable)" required:""`
	Role      string            `help:"Access to grant: read or write" enum:"read,write" default:"read"`
	Message   commands.NonEmpty `help:"Message to include in the invitation" optional:""`
	NoNotify  bool              `help:"Grant access without sending an invitation email" optional:""`
}

func (c *SPShareCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"documentLibraryId": c.LibraryID,
		"fileOrFolderId":    c.ItemID,
		"recipientEmails":   c.To,
		"roles":             []string{c.Role},
	}
	commands.SetNonEmpty(args, "message", c.Message)
	if c.NoNotify {
		args["sendInvitation"] = false
	}

	return ctx.Execute(commands.Operation{
		Service: spService,
		Tool:    "shareFileOrFolder",
		Args:    args,
		Action:  "sharepoint.share",
		Summary: fmt.Sprintf("grant %s access on item %s to %d recipient(s)", c.Role, c.ItemID, len(c.To)),
		Preview: map[string]any{
			"libraryId":  c.LibraryID,
			"itemId":     c.ItemID,
			"recipients": len(c.To),
			"role":       c.Role,
			"notify":     !c.NoNotify,
		},
		Done: "Shared",
	})
}

// --- getSensitivityLabels ---

// SPLabelsCmd lists the sensitivity labels available to the user.
type SPLabelsCmd struct{}

func (c *SPLabelsCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(spService, "getSensitivityLabels", "get sensitivity labels", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- setSensitivityLabelOnFile ---

// SPLabelCmd sets or removes the sensitivity label of a file.
type SPLabelCmd struct {
	LibraryID            string `arg:"" help:"Document library (drive) ID"`
	FileID               string `arg:"" help:"File (DriveItem) ID"`
	commands.LabelChange `embed:""`
}

func (c *SPLabelCmd) Run(ctx *commands.Context) error {
	op, err := c.Operation(c.FileID)
	if err != nil {
		return err
	}
	op.Service, op.Tool, op.Action = spService, "setSensitivityLabelOnFile", "sharepoint.label"
	op.Args["documentLibraryId"], op.Preview["libraryId"] = c.LibraryID, c.LibraryID
	op.Preview["labelId"] = string(c.LabelID)
	return ctx.Execute(op)
}

// --- checkOperationStatus ---

// SPStatusCmd checks the status of an async operation.
type SPStatusCmd struct {
	OperationToken string `arg:"" help:"Operation token returned by an async operation such as cp"`
}

func (c *SPStatusCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(spService, "checkOperationStatus", "check status", map[string]any{
		"operationToken": c.OperationToken,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}
