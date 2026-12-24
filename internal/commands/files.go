package commands

import (
	"errors"

	"github.com/sozercan/a365cli/internal/config"
)

// This file holds the SharePoint and personal OneDrive file commands, which
// two servers offer under different names.

// SharePointCmd groups all SharePoint subcommands. Files and folders are
// addressed by document library (drive) ID and item (DriveItem) ID; use
// find, libs, ls, and search to discover them.
type SharePointCmd struct {
	Find Tool[struct {
		Query NonEmpty `help:"Full or partial site name" json:"searchQuery,omitempty"`
		pageCursor
	}] `cmd:"" help:"Find SharePoint sites" tool:"findSite" summary:"find site"`
	Libs Tool[struct {
		SiteID  NonEmpty `help:"Site ID (from find)" json:"siteId,omitempty"`
		Default bool     `help:"Get the default document library only" json:"-" xor:"page" tool:"getDefaultDocumentLibraryInSite"`
		Cursor  NonEmpty `help:"Page cursor (nextPageCursor from a previous response)" json:"pageCursor,omitempty" xor:"page"`
	}] `cmd:"" help:"List document libraries in a site" tool:"listDocumentLibrariesInSite" summary:"list libraries"`
	Ls Tool[struct {
		libraryRef
		FolderID NonEmpty `help:"Folder ID (default: library root)" json:"parentFolderId,omitempty"`
		pageCursor
	}] `cmd:"" help:"List folder contents" tool:"getFolderChildren" summary:"list folder"`
	Get Tool[spGet] `cmd:"" help:"Get file/folder metadata" tool:"getFileOrFolderMetadata" summary:"get metadata"`
	Cat Tool[struct {
		libraryRef
		FileID string `arg:"" help:"File (DriveItem) ID" json:"fileId"`
		Binary bool   `help:"Read as binary (base64 output)" json:"-" tool:"readSmallBinaryFile"`
	}] `cmd:"" help:"Read a small file" tool:"readSmallTextFile" summary:"read file"`
	Search Tool[struct {
		Query     string   `arg:"" help:"Full or partial file or folder name" json:"searchQuery"`
		LibraryID NonEmpty `help:"Limit search to a document library (drive) ID" json:"documentLibraryId,omitempty"`
		pageCursor
	}] `cmd:"" help:"Search for files or folders" tool:"findFileOrFolder" summary:"search"`
	Mkdir Tool[struct {
		libraryRef
		FolderName string   `arg:"" help:"Name for the new folder" json:"folderName" preview:"folderName"`
		ParentID   NonEmpty `help:"Parent folder ID (default: library root)" json:"parentFolderId,omitempty" preview:"parentId"`
	}] `cmd:"" help:"Create a folder" tool:"createFolder" summary:"create folder {folderName:q} in library {documentLibraryId}" done:"Folder created"`
	Write  Tool[spWrite] `cmd:"" help:"Create a small text or binary file" tool:"createSmallTextFile" summary:"create file {filename:q} in library {documentLibraryId}" done:"File created"`
	Upload Tool[struct {
		SourceURL string   `arg:"" help:"SharePoint or OneDrive URL of the source file" json:"sourceUrl" preview:"sourceUrlLength,len"`
		LibraryID string   `arg:"" help:"Destination document library (drive) ID" json:"destinationDocumentLibraryId" preview:"libraryId"`
		FolderID  NonEmpty `help:"Destination folder ID (default: library root)" json:"destinationFolderId,omitempty" preview:"folderId"`
		FileName  NonEmpty `help:"New file name (default: the source file name)" json:"filename,omitempty" preview:"fileName"`
	}] `cmd:"" help:"Copy a file from a SharePoint or OneDrive URL into a library (server-side, async)" tool:"uploadFileFromUrl" summary:"upload file to library {destinationDocumentLibraryId}" done:"Upload started" result:""`
	Rm Tool[struct {
		itemRef
		ETag NonEmpty `name:"etag" help:"Only delete if the item still has this ETag (from get)" json:"etag,omitempty" preview:"etag"`
	}] `cmd:"" help:"Delete a file or folder" tool:"deleteFileOrFolder" summary:"delete item {fileOrFolderId} from library {documentLibraryId}" done:"Deleted"`
	Mv     Tool[spTransfer] `cmd:"" help:"Move a file or folder" tool:"moveFileOrFolder" summary:"move item {sourcefileid} to folder {destfolderid}" done:"Moved"`
	Cp     Tool[spTransfer] `cmd:"" help:"Copy a file or folder" tool:"copyFileOrFolder" summary:"copy item {sourcefileid} to folder {destfolderid}" done:"Copy started" result:""`
	Rename Tool[struct {
		itemRef
		NewName string   `arg:"" help:"New name for the item" json:"newFileOrFolderName" preview:"newName"`
		ETag    NonEmpty `name:"etag" help:"Only rename if the item still has this ETag (from get)" json:"etag,omitempty" preview:"etag"`
	}] `cmd:"" help:"Rename a file or folder" tool:"renameFileOrFolder" summary:"rename item {fileOrFolderId} to {newFileOrFolderName:q}" done:"Renamed"`
	Share  Tool[spShare]  `cmd:"" help:"Share a file or folder with people" tool:"shareFileOrFolder" summary:"grant {role} access on item {fileOrFolderId} to {recipientEmails:len} recipient(s)" done:"Shared"`
	Labels Tool[struct{}] `cmd:"" help:"List available sensitivity labels" tool:"getSensitivityLabels" summary:"get sensitivity labels"`
	Label  Tool[struct {
		libraryRef
		FileID string `arg:"" help:"File (DriveItem) ID" json:"fileId" preview:"fileId"`
		labelChange
	}] `cmd:"" help:"Set or remove the sensitivity label on a file" tool:"setSensitivityLabelOnFile"`
	Status Tool[struct {
		OperationToken string `arg:"" help:"Operation token returned by an async operation such as cp" json:"operationToken"`
	}] `cmd:"" help:"Check async operation status" tool:"checkOperationStatus" summary:"check status"`
}

type libraryRef struct {
	LibraryID string `arg:"" help:"Document library (drive) ID" json:"documentLibraryId" preview:"libraryId"`
}

type itemRef struct {
	libraryRef
	ItemID string `arg:"" help:"File or folder (DriveItem) ID" json:"fileOrFolderId" preview:"itemId"`
}

type pageCursor struct {
	Cursor NonEmpty `help:"Page cursor (nextPageCursor from a previous response)" json:"pageCursor,omitempty"`
}

type spGet struct {
	LibraryID NonEmpty `arg:"" optional:"" help:"Document library (drive) ID" json:"documentLibraryId,omitempty"`
	ItemID    NonEmpty `arg:"" optional:"" help:"File or folder (DriveItem) ID" json:"fileOrFolderId,omitempty"`
	URL       NonEmpty `help:"File or folder URL (instead of IDs)" json:"fileOrFolderUrl,omitempty" tool:"getFileOrFolderMetadataByUrl"`
}

func (a *spGet) prepare(*Operation) error {
	if a.URL != "" && a.LibraryID != "" {
		return errors.New("pass either --url or <library-id> <item-id>, not both")
	}
	if a.URL == "" && a.ItemID == "" {
		return errors.New("pass <library-id> <item-id>, or --url")
	}
	return nil
}

// maxBinaryFileBytes is both servers' "less than 5 MB" limit for creating a
// binary file.
const maxBinaryFileBytes = 5<<20 - 1

type spWrite struct {
	libraryRef
	FileName      string   `arg:"" help:"File name to create, including extension" json:"filename" preview:"fileName"`
	ParentID      NonEmpty `help:"Parent folder ID (default: library root)" json:"parentfolderId,omitempty" preview:"parentId"`
	Content       string   `help:"Text content for the file" placeholder:"CONTENT" json:"-" xor:"content"`
	File          string   `help:"Local file to upload as binary content (under 5 MB)" json:"-" type:"path" xor:"content"`
	ContentBase64 *string  `name:"content-base64" help:"Base64-encoded content (for binary files)" json:"-" xor:"content"`
}

func (a *spWrite) prepare(op *Operation) (err error) {
	// The flag that was given decides the kind of file, not its content, so an
	// empty local file is still created as a binary one.
	arg, kind, content := "contentText", "text", a.Content
	if a.File != "" || a.ContentBase64 != nil {
		op.Tool, arg, kind = "createSmallBinaryFile", "base64Content", "binary"
		if a.File != "" {
			content, err = readFileBase64(a.File, maxBinaryFileBytes)
		} else {
			content = *a.ContentBase64
		}
	}
	op.Args[arg], op.Preview["contentKind"], op.Preview["contentLength"] = content, kind, len(content)
	return err
}

type spTransfer struct {
	SourceLibraryID string   `arg:"" help:"Source document library (drive) ID" json:"sourcedoclibid" preview:"sourceLibraryId"`
	ItemID          string   `arg:"" help:"File or folder (DriveItem) ID" json:"sourcefileid" preview:"itemId"`
	DestLibraryID   string   `arg:"" help:"Destination document library (drive) ID" json:"destdoclibid" preview:"destLibraryId"`
	DestFolderID    string   `arg:"" help:"Destination folder ID" json:"destfolderid" preview:"destFolderId"`
	NewName         NonEmpty `help:"New name for the item (default: keep the name)" json:"newfilename,omitempty" preview:"newName"`
}

type spShare struct {
	itemRef
	To       []string `help:"Recipient email (repeatable)" json:"recipientEmails" required:"" preview:"recipients,len"`
	Role     string   `help:"Access to grant: read or write" json:"-" enum:"read,write" default:"read" preview:"role"`
	Message  NonEmpty `help:"Message to include in the invitation" json:"message,omitempty"`
	NoNotify bool     `help:"Grant access without sending an invitation email" json:"-"`
}

func (a *spShare) prepare(op *Operation) error {
	op.Preview["notify"] = !a.NoNotify
	if a.NoNotify {
		op.Args["sendInvitation"] = false
	}
	op.Args["roles"] = []any{a.Role}
	return nil
}

// labelChange sets a file's sensitivity label, or removes it. The servers take
// an empty label ID to mean removal; here removal must be asked for by name.
type labelChange struct {
	LabelID       NonEmpty `arg:"" optional:"" help:"Sensitivity label ID (from labels)" json:"sensitivityLabelId"`
	Remove        bool     `help:"Remove the file's label instead of setting one" json:"-" preview:"remove"`
	Justification NonEmpty `help:"Justification, required when downgrading or removing a label" json:"justificationText,omitempty"`
}

func (l *labelChange) prepare(op *Operation) error {
	name := "labelId"
	if op.Service == config.OneDriveRemote {
		name = "sensitivityLabelId"
	}
	op.Preview[name] = l.LabelID
	switch {
	case l.Remove && l.LabelID != "":
		return errors.New("pass either a label ID or --remove, not both")
	case l.Remove:
		op.Summary, op.Done = "remove the sensitivity label from file {fileId}", "Sensitivity label removed"
	case l.LabelID != "":
		op.Summary, op.Done = "set sensitivity label {sensitivityLabelId} on file {fileId}", "Sensitivity label set"
	default:
		return errors.New("pass a label ID to set, or --remove to remove the label")
	}
	return nil
}

// OneDriveRemoteCmd groups all personal OneDrive subcommands.
type OneDriveRemoteCmd struct {
	Info   Tool[struct{}] `cmd:"" help:"Get OneDrive info" tool:"getOnedrive" summary:"get OneDrive info"`
	Ls     Tool[struct{}] `cmd:"" help:"List files and folders" tool:"getFolderChildrenInMyOnedrive" summary:"list folder"`
	Search Tool[struct {
		Query string `arg:"" help:"Search query" json:"searchQuery"`
	}] `cmd:"" help:"Search for files" tool:"findFileOrFolderInMyDrive" summary:"search"`
	Get Tool[odrGet] `cmd:"" help:"Get file/folder metadata" tool:"getFileOrFolderMetadataInMyOnedrive" summary:"get metadata"`
	Cat Tool[struct {
		FileID string `arg:"" help:"File ID" json:"fileId"`
		Binary bool   `help:"Read as binary (base64 output)" json:"-" tool:"readSmallBinaryFileFromMyOnedrive"`
	}] `cmd:"" help:"Read a small text or binary file" tool:"readSmallTextFileFromMyOnedrive" summary:"read file"`
	Mkdir Tool[struct {
		FolderName string `arg:"" help:"Name for the new folder" json:"folderName" preview:"folderName"`
	}] `cmd:"" help:"Create a folder" tool:"createFolderInMyOnedrive" summary:"create folder {folderName:q}" done:"Folder created"`
	Write  Tool[odrWrite] `cmd:"" help:"Create a text file" tool:"createSmallTextFileInMyOnedrive" summary:"create file {filename:q}" done:"File created"`
	Rename Tool[struct {
		FileOrFolderID      string   `arg:"" help:"File or folder ID" json:"fileOrFolderId" preview:"fileOrFolderId"`
		NewFileOrFolderName string   `arg:"" help:"New name" json:"newFileOrFolderName" preview:"newFileOrFolderName"`
		Etag                NonEmpty `arg:"" help:"ETag for concurrency control" json:"etag" preview:"etag"`
	}] `cmd:"" help:"Rename a file or folder" tool:"renameFileOrFolderInMyOnedrive" summary:"rename {fileOrFolderId} to {newFileOrFolderName:q}" done:"Renamed"`
	Mv Tool[odrMove] `cmd:"" aliases:"move" help:"Move a file or folder, optionally renaming it" tool:"moveSmallFileInMyOnedrive" summary:"move file {fileId} to folder {newParentFolderId}" done:"File moved"`
	Rm Tool[struct {
		FileOrFolderID string   `arg:"" help:"File or folder ID" json:"fileOrFolderId" preview:"fileOrFolderId"`
		Etag           NonEmpty `arg:"" help:"ETag for concurrency control" json:"etag" preview:"etag"`
	}] `cmd:"" help:"Delete a file or folder" tool:"deleteFileOrFolderInMyOnedrive" summary:"delete {fileOrFolderId}" done:"Deleted"`
	Share Tool[odrShare] `cmd:"" help:"Share a file or folder" tool:"shareFileOrFolderInMyOnedrive" summary:"share {fileOrFolderId} with {recipientEmails:len} recipient(s)" done:"Shared"`
	Label Tool[struct {
		FileID string `arg:"" help:"File ID" json:"fileId" preview:"fileId"`
		labelChange
	}] `cmd:"" help:"Set or remove the sensitivity label on a file" tool:"setSensitivityLabelOnFileInMyOnedrive"`
	Labels Tool[struct{}]    `cmd:"" help:"List available sensitivity labels" tool:"getSensitivityLabels" summary:"get sensitivity labels"`
	Upload Tool[odrUpload]   `cmd:"" help:"Upload a small local file" tool:"createSmallBinaryFileInMyOnedrive" summary:"upload {filename:q}" done:"File uploaded"`
	Cp     Tool[odrTransfer] `cmd:"" help:"Copy a file or folder (async)" tool:"copyFileOrFolderInMyOnedrive" summary:"copy {sourcefileid} to folder {destfolderid}" done:"Copy started" result:""`
	Status Tool[struct {
		OperationToken string `arg:"" help:"Operation token returned by cp or mv" json:"operationToken"`
	}] `cmd:"" help:"Check async operation status" tool:"checkOperationStatusInMyOnedrive" summary:"check status"`
}

type odrGet struct {
	FileOrFolderID NonEmpty `help:"File or folder ID" json:"fileOrFolderId,omitempty"`
	URL            NonEmpty `help:"File or folder URL (instead of an ID)" json:"fileOrFolderUrl,omitempty" tool:"getFileOrFolderMetadataByUrl"`
}

func (a *odrGet) prepare(*Operation) error {
	if (a.URL == "") == (a.FileOrFolderID == "") {
		return errors.New("pass either --file-or-folder-id or --url")
	}
	return nil
}

type odrWrite struct {
	Filename    string `arg:"" help:"File name to create" json:"filename" preview:"filename"`
	ContentText string `arg:"" help:"Text content for the file" json:"contentText" preview:"contentLength,len"`
}

func (*odrWrite) prepare(op *Operation) error {
	op.Preview["contentType"] = "text/plain"
	return nil
}

type odrShare struct {
	FileOrFolderID  string   `arg:"" help:"File or folder ID" json:"fileOrFolderId" preview:"fileOrFolderId"`
	RecipientEmails []string `arg:"" help:"Recipient email addresses" json:"recipientEmails" preview:"recipientCount,len"`
	Roles           string   `help:"Access to grant: read or write" json:"-" enum:"read,write" required:"" preview:"roles"`
}

func (a *odrShare) prepare(op *Operation) error {
	op.Args["roles"] = []any{a.Roles}
	return nil
}

type odrUpload struct {
	Path     string   `arg:"" help:"Local file to upload (under 5 MB)" json:"-" type:"path"`
	Name     NonEmpty `help:"File name in OneDrive (default: the local file name)" json:"-"`
	ParentID NonEmpty `help:"Parent folder ID (default: OneDrive root)" json:"parentFolderId,omitempty" preview:"parentId"`
}

func (a *odrUpload) prepare(op *Operation) error {
	content, err := readFileBase64(a.Path, maxBinaryFileBytes)
	name := fileName(a.Name, a.Path)
	op.Args["filename"], op.Preview["filename"] = name, name
	op.Args["base64Content"], op.Preview["encodedLength"] = content, len(content)
	return err
}

type odrTransfer struct {
	ItemID       string   `arg:"" help:"File or folder ID" json:"sourcefileid" preview:"itemId"`
	DestFolderID string   `arg:"" help:"Destination folder ID" json:"destfolderid" preview:"destFolderId"`
	NewName      NonEmpty `help:"New name for the item (default: keep the name)" json:"newfilename,omitempty" preview:"newName"`
}

// odrMove moves a file or folder. The server has two tools for it: one moves
// anything, may rename it, and runs asynchronously; the other moves one file
// at once, guarded by its ETag.
type odrMove struct {
	ItemID       string   `arg:"" help:"File or folder ID" json:"fileId" preview:"fileId"`
	DestFolderID string   `arg:"" help:"Destination folder ID" json:"newParentFolderId" preview:"newParentFolderId"`
	ETag         NonEmpty `arg:"" name:"etag" optional:"" help:"Only move the item if it still has this ETag (files only)" json:"etag" preview:"etag"`
	NewName      NonEmpty `help:"New name for the item (default: keep the name)" json:"-"`
}

func (a *odrMove) prepare(op *Operation) error {
	if a.ETag == "" {
		op.apply(&odrTransfer{a.ItemID, a.DestFolderID, a.NewName})
		op.Tool, op.Action = "moveFileOrFolderInMyOnedrive", "onedrive-remote.move"
		op.Summary, op.Done, op.ShowResult = "move {sourcefileid} to folder {destfolderid}", "Move started", true
		return nil
	}
	if a.NewName != "" {
		return errors.New("--new-name cannot be used with an ETag; move the file, then rename it")
	}
	return nil
}
