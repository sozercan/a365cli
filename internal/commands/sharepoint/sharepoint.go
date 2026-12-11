package sharepoint

import (
	"fmt"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
)

// spEndpoint returns the agent365 endpoint for the SharePoint MCP server.
func spEndpoint() string {
	return config.Endpoint("sharepoint")
}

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
	Label  SPLabelCmd    `cmd:"" help:"Set sensitivity label on a file"`
	Status SPStatusCmd   `cmd:"" help:"Check async operation status"`
}

// --- findSite ---

// SPFindSiteCmd finds SharePoint sites.
type SPFindSiteCmd struct {
	Query  string `help:"Full or partial site name" optional:""`
	Cursor string `help:"Page cursor (nextPageCursor from a previous response)" optional:""`
}

func (c *SPFindSiteCmd) Run(ctx *commands.Context) error {
	args := map[string]any{}
	if c.Query != "" {
		args["searchQuery"] = c.Query
	}
	if c.Cursor != "" {
		args["pageCursor"] = c.Cursor
	}

	data, err := ctx.CallToolData(spEndpoint(), "findSite", "find site", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- listDocumentLibrariesInSite / getDefaultDocumentLibraryInSite ---

// SPListLibsCmd lists document libraries in a site, or gets the default library.
type SPListLibsCmd struct {
	SiteID  string `help:"Site ID (from find)" optional:""`
	Default bool   `help:"Get the default document library only" optional:""`
	Cursor  string `help:"Page cursor (nextPageCursor from a previous response)" optional:""`
}

func (c *SPListLibsCmd) Run(ctx *commands.Context) error {
	if c.Default && c.Cursor != "" {
		return fmt.Errorf("--cursor cannot be used with --default")
	}
	args := map[string]any{}
	if c.SiteID != "" {
		args["siteId"] = c.SiteID
	}

	toolName := "listDocumentLibrariesInSite"
	if c.Default {
		toolName = "getDefaultDocumentLibraryInSite"
	} else if c.Cursor != "" {
		args["pageCursor"] = c.Cursor
	}

	data, err := ctx.CallToolData(spEndpoint(), toolName, "list libraries", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- getFolderChildren ---

// SPListCmd lists folder contents.
type SPListCmd struct {
	LibraryID string `arg:"" help:"Document library (drive) ID"`
	FolderID  string `help:"Folder ID (default: library root)" optional:""`
	Cursor    string `help:"Page cursor (nextPageCursor from a previous response)" optional:""`
}

func (c *SPListCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"documentLibraryId": c.LibraryID,
	}
	if c.FolderID != "" {
		args["parentFolderId"] = c.FolderID
	}
	if c.Cursor != "" {
		args["pageCursor"] = c.Cursor
	}

	data, err := ctx.CallToolData(spEndpoint(), "getFolderChildren", "list folder", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- getFileOrFolderMetadata / getFileOrFolderMetadataByUrl ---

// SPGetCmd gets file or folder metadata by IDs or by URL.
type SPGetCmd struct {
	LibraryID string `arg:"" optional:"" help:"Document library (drive) ID"`
	ItemID    string `arg:"" optional:"" help:"File or folder (DriveItem) ID"`
	URL       string `help:"File or folder URL (instead of IDs)" optional:""`
}

func (c *SPGetCmd) Run(ctx *commands.Context) error {
	if c.URL != "" {
		if c.LibraryID != "" || c.ItemID != "" {
			return fmt.Errorf("pass either --url or <library-id> <item-id>, not both")
		}
		data, err := ctx.CallToolData(spEndpoint(), "getFileOrFolderMetadataByUrl", "get metadata", map[string]any{
			"fileOrFolderUrl": c.URL,
		})
		if err != nil {
			return err
		}
		return ctx.Output.PrintItem(data)
	}

	if c.LibraryID == "" || c.ItemID == "" {
		return fmt.Errorf("pass <library-id> <item-id>, or --url")
	}
	data, err := ctx.CallToolData(spEndpoint(), "getFileOrFolderMetadata", "get metadata", map[string]any{
		"documentLibraryId": c.LibraryID,
		"fileOrFolderId":    c.ItemID,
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

	data, err := ctx.CallToolData(spEndpoint(), toolName, "read file", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- findFileOrFolder ---

// SPSearchCmd searches for files or folders by name.
type SPSearchCmd struct {
	Query     string `arg:"" help:"Full or partial file or folder name"`
	LibraryID string `help:"Limit search to a document library (drive) ID" optional:""`
	Cursor    string `help:"Page cursor (nextPageCursor from a previous response)" optional:""`
}

func (c *SPSearchCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"searchQuery": c.Query,
	}
	if c.LibraryID != "" {
		args["documentLibraryId"] = c.LibraryID
	}
	if c.Cursor != "" {
		args["pageCursor"] = c.Cursor
	}

	data, err := ctx.CallToolData(spEndpoint(), "findFileOrFolder", "search", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- createFolder ---

// SPMkdirCmd creates a folder in SharePoint.
type SPMkdirCmd struct {
	LibraryID  string `arg:"" help:"Document library (drive) ID"`
	FolderName string `arg:"" help:"Name for the new folder"`
	ParentID   string `help:"Parent folder ID (default: library root)" optional:""`
}

func (c *SPMkdirCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"documentLibraryId": c.LibraryID,
		"folderName":        c.FolderName,
	}
	if c.ParentID != "" {
		args["parentFolderId"] = c.ParentID
	}
	if ctx.DryRun {
		return ctx.ValidateDryRun(spEndpoint(), "createFolder",
			fmt.Sprintf("create folder %q in library %s", c.FolderName, c.LibraryID),
			map[string]any{
				"action":     "sharepoint.mkdir",
				"libraryId":  c.LibraryID,
				"parentId":   c.ParentID,
				"folderName": c.FolderName,
			},
			args,
		)
	}

	data, err := ctx.CallToolData(spEndpoint(), "createFolder", "create folder", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Folder created", data)
}

// --- createSmallTextFile / createSmallBinaryFile ---

// SPWriteCmd creates a text or binary file in SharePoint.
type SPWriteCmd struct {
	LibraryID     string `arg:"" help:"Document library (drive) ID"`
	FileName      string `arg:"" help:"File name to create, including extension"`
	ParentID      string `help:"Parent folder ID (default: library root)" optional:""`
	Content       string `help:"Text content for the file" optional:""`
	File          string `help:"Local file to upload as binary content (under 5 MB)" optional:"" type:"path"`
	ContentBase64 string `name:"content-base64" help:"Base64-encoded content (for binary files)" optional:""`
}

// maxSPBinaryBytes is the server's "less than 5 MB" limit for
// createSmallBinaryFile.
const maxSPBinaryBytes = 5<<20 - 1

func (c *SPWriteCmd) Run(ctx *commands.Context) error {
	sources := 0
	for _, set := range []bool{c.Content != "", c.File != "", c.ContentBase64 != ""} {
		if set {
			sources++
		}
	}
	if sources > 1 {
		return fmt.Errorf("--content, --file, and --content-base64 are mutually exclusive")
	}
	encoded := c.ContentBase64
	if c.File != "" {
		var err error
		if encoded, err = commands.ReadFileBase64(c.File, maxSPBinaryBytes); err != nil {
			return err
		}
	}

	toolName := "createSmallTextFile"
	contentKind := "text"
	args := map[string]any{
		"documentLibraryId": c.LibraryID,
		"filename":          c.FileName,
	}
	if c.ParentID != "" {
		args["parentfolderId"] = c.ParentID
	}
	// Binary mode follows the chosen flag, not the encoded length, so an
	// empty local file is still created as a binary upload.
	if c.File != "" || c.ContentBase64 != "" {
		toolName = "createSmallBinaryFile"
		contentKind = "binary"
		args["base64Content"] = encoded
	} else {
		args["contentText"] = c.Content
	}

	if ctx.DryRun {
		return ctx.ValidateDryRun(spEndpoint(), toolName,
			fmt.Sprintf("create file %q in library %s", c.FileName, c.LibraryID),
			map[string]any{
				"action":        "sharepoint.write",
				"libraryId":     c.LibraryID,
				"parentId":      c.ParentID,
				"fileName":      c.FileName,
				"contentKind":   contentKind,
				"contentLength": len(c.Content) + len(encoded),
			},
			args,
		)
	}

	data, err := ctx.CallToolData(spEndpoint(), toolName, "create file", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("File created", data)
}

// --- uploadFileFromUrl ---

// SPUploadCmd copies a file from a SharePoint or OneDrive URL into a library.
type SPUploadCmd struct {
	SourceURL string `arg:"" help:"SharePoint or OneDrive URL of the source file"`
	LibraryID string `arg:"" help:"Destination document library (drive) ID"`
	FolderID  string `help:"Destination folder ID (default: library root)" optional:""`
	FileName  string `help:"New file name (default: the source file name)" optional:""`
}

func (c *SPUploadCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"sourceUrl":                    c.SourceURL,
		"destinationDocumentLibraryId": c.LibraryID,
	}
	if c.FolderID != "" {
		args["destinationFolderId"] = c.FolderID
	}
	if c.FileName != "" {
		args["filename"] = c.FileName
	}
	if ctx.DryRun {
		return ctx.ValidateDryRun(spEndpoint(), "uploadFileFromUrl",
			fmt.Sprintf("upload file to library %s", c.LibraryID),
			map[string]any{
				"action":          "sharepoint.upload",
				"sourceUrlLength": len(c.SourceURL),
				"libraryId":       c.LibraryID,
				"folderId":        c.FolderID,
				"fileName":        c.FileName,
			},
			args,
		)
	}

	data, err := ctx.CallToolData(spEndpoint(), "uploadFileFromUrl", "upload file", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutationResult("Upload started", data)
}

// --- deleteFileOrFolder ---

// SPDeleteCmd deletes a file or folder from SharePoint.
type SPDeleteCmd struct {
	LibraryID string `arg:"" help:"Document library (drive) ID"`
	ItemID    string `arg:"" help:"File or folder (DriveItem) ID"`
	ETag      string `name:"etag" help:"Only delete if the item still has this ETag (from get)" optional:""`
}

func (c *SPDeleteCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"documentLibraryId": c.LibraryID,
		"fileOrFolderId":    c.ItemID,
	}
	if c.ETag != "" {
		args["etag"] = c.ETag
	}
	action := fmt.Sprintf("delete item %s from library %s", c.ItemID, c.LibraryID)

	if ctx.DryRun {
		return ctx.ValidateDryRun(spEndpoint(), "deleteFileOrFolder", action,
			map[string]any{
				"action":    "sharepoint.rm",
				"libraryId": c.LibraryID,
				"itemId":    c.ItemID,
			},
			args,
		)
	}

	if err := ctx.Confirm(action); err != nil {
		return err
	}

	data, err := ctx.CallToolData(spEndpoint(), "deleteFileOrFolder", "delete", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Deleted", data)
}

// --- moveFileOrFolder / copyFileOrFolder ---

// SPTransferArgs are shared by mv and cp.
type SPTransferArgs struct {
	SourceLibraryID string `arg:"" help:"Source document library (drive) ID"`
	ItemID          string `arg:"" help:"File or folder (DriveItem) ID"`
	DestLibraryID   string `arg:"" help:"Destination document library (drive) ID"`
	DestFolderID    string `arg:"" help:"Destination folder ID"`
	NewName         string `help:"New name for the item (default: keep the name)" optional:""`
}

func transferArgs(a SPTransferArgs) map[string]any {
	args := map[string]any{
		"sourcedoclibid": a.SourceLibraryID,
		"sourcefileid":   a.ItemID,
		"destdoclibid":   a.DestLibraryID,
		"destfolderid":   a.DestFolderID,
	}
	if a.NewName != "" {
		args["newfilename"] = a.NewName
	}
	return args
}

func transferDisplay(a SPTransferArgs, action string) map[string]any {
	return map[string]any{
		"action":          action,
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
	args := transferArgs(c.SPTransferArgs)
	if ctx.DryRun {
		return ctx.ValidateDryRun(spEndpoint(), "moveFileOrFolder",
			fmt.Sprintf("move item %s to folder %s", c.ItemID, c.DestFolderID),
			transferDisplay(c.SPTransferArgs, "sharepoint.mv"),
			args,
		)
	}

	data, err := ctx.CallToolData(spEndpoint(), "moveFileOrFolder", "move", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Moved", data)
}

// SPCopyCmd copies a file or folder within SharePoint. The copy runs
// asynchronously; pass the returned operation token to status.
type SPCopyCmd struct {
	SPTransferArgs `embed:""`
}

func (c *SPCopyCmd) Run(ctx *commands.Context) error {
	args := transferArgs(c.SPTransferArgs)
	if ctx.DryRun {
		return ctx.ValidateDryRun(spEndpoint(), "copyFileOrFolder",
			fmt.Sprintf("copy item %s to folder %s", c.ItemID, c.DestFolderID),
			transferDisplay(c.SPTransferArgs, "sharepoint.cp"),
			args,
		)
	}

	data, err := ctx.CallToolData(spEndpoint(), "copyFileOrFolder", "copy", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutationResult("Copy started", data)
}

// --- renameFileOrFolder ---

// SPRenameCmd renames a file or folder.
type SPRenameCmd struct {
	LibraryID string `arg:"" help:"Document library (drive) ID"`
	ItemID    string `arg:"" help:"File or folder (DriveItem) ID"`
	NewName   string `arg:"" help:"New name for the item"`
	ETag      string `name:"etag" help:"Only rename if the item still has this ETag (from get)" optional:""`
}

func (c *SPRenameCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"documentLibraryId":   c.LibraryID,
		"fileOrFolderId":      c.ItemID,
		"newFileOrFolderName": c.NewName,
	}
	if c.ETag != "" {
		args["etag"] = c.ETag
	}
	if ctx.DryRun {
		return ctx.ValidateDryRun(spEndpoint(), "renameFileOrFolder",
			fmt.Sprintf("rename item %s to %q", c.ItemID, c.NewName),
			map[string]any{
				"action":    "sharepoint.rename",
				"libraryId": c.LibraryID,
				"itemId":    c.ItemID,
				"newName":   c.NewName,
			},
			args,
		)
	}

	data, err := ctx.CallToolData(spEndpoint(), "renameFileOrFolder", "rename", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Renamed", data)
}

// --- shareFileOrFolder ---

// SPShareCmd invites people to a file or folder.
type SPShareCmd struct {
	LibraryID string   `arg:"" help:"Document library (drive) ID"`
	ItemID    string   `arg:"" help:"File or folder (DriveItem) ID"`
	To        []string `help:"Recipient email (repeatable)" required:""`
	Role      string   `help:"Access to grant: read or write" enum:"read,write" default:"read"`
	Message   string   `help:"Message to include in the invitation" optional:""`
	NoNotify  bool     `help:"Grant access without sending an invitation email" optional:""`
}

func (c *SPShareCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"documentLibraryId": c.LibraryID,
		"fileOrFolderId":    c.ItemID,
		"recipientEmails":   c.To,
		"roles":             []string{c.Role},
	}
	if c.Message != "" {
		args["message"] = c.Message
	}
	if c.NoNotify {
		args["sendInvitation"] = false
	}
	if ctx.DryRun {
		return ctx.ValidateDryRun(spEndpoint(), "shareFileOrFolder",
			fmt.Sprintf("grant %s access on item %s to %d recipient(s)", c.Role, c.ItemID, len(c.To)),
			map[string]any{
				"action":     "sharepoint.share",
				"libraryId":  c.LibraryID,
				"itemId":     c.ItemID,
				"recipients": len(c.To),
				"role":       c.Role,
				"notify":     !c.NoNotify,
			},
			args,
		)
	}

	data, err := ctx.CallToolData(spEndpoint(), "shareFileOrFolder", "share", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Shared", data)
}

// --- getSensitivityLabels ---

// SPLabelsCmd lists the sensitivity labels available to the user.
type SPLabelsCmd struct{}

func (c *SPLabelsCmd) Run(ctx *commands.Context) error {
	data, err := ctx.CallToolData(spEndpoint(), "getSensitivityLabels", "get sensitivity labels", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- setSensitivityLabelOnFile ---

// SPLabelCmd sets a sensitivity label on a file.
type SPLabelCmd struct {
	LibraryID     string `arg:"" help:"Document library (drive) ID"`
	FileID        string `arg:"" help:"File (DriveItem) ID"`
	LabelID       string `arg:"" help:"Sensitivity label ID (from labels)"`
	Justification string `help:"Justification, required when downgrading a label" optional:""`
}

func (c *SPLabelCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"documentLibraryId":  c.LibraryID,
		"fileId":             c.FileID,
		"sensitivityLabelId": c.LabelID,
	}
	if c.Justification != "" {
		args["justificationText"] = c.Justification
	}
	if ctx.DryRun {
		return ctx.ValidateDryRun(spEndpoint(), "setSensitivityLabelOnFile",
			fmt.Sprintf("set sensitivity label %s on file %s", c.LabelID, c.FileID),
			map[string]any{
				"action":    "sharepoint.label",
				"libraryId": c.LibraryID,
				"fileId":    c.FileID,
				"labelId":   c.LabelID,
			},
			args,
		)
	}

	data, err := ctx.CallToolData(spEndpoint(), "setSensitivityLabelOnFile", "set label", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Sensitivity label set", data)
}

// --- checkOperationStatus ---

// SPStatusCmd checks the status of an async operation.
type SPStatusCmd struct {
	OperationToken string `arg:"" help:"Operation token returned by an async operation such as cp"`
}

func (c *SPStatusCmd) Run(ctx *commands.Context) error {
	data, err := ctx.CallToolData(spEndpoint(), "checkOperationStatus", "check status", map[string]any{
		"operationToken": c.OperationToken,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}
