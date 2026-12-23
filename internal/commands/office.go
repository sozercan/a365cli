package commands

// WordCmd groups all Word subcommands.
type WordCmd struct {
	Create Tool[struct {
		FileName      string `arg:"" help:"Desired file name for the new document" json:"fileName" preview:"fileName"`
		ContentInHTML string `help:"HTML or plain text content for the document body" json:"contentInHtml" name:"content" default:"" preview:"contentLength,len"`
	}] `cmd:"" help:"Create a new Word document" tool:"CreateDocument" summary:"create Word document {fileName:q}" done:"Document created"`
	Get Tool[struct {
		URL string `arg:"" help:"SharePoint sharing URL for the document" json:"url"`
	}] `cmd:"" help:"Get Word document content" tool:"GetDocumentContent" summary:"get document content"`
	Comment Tool[struct {
		documentRef
		Text string `arg:"" help:"Comment text" json:"newComment" preview:"commentLength,len"`
	}] `cmd:"" help:"Add a comment to a document" tool:"AddComment" summary:"add comment to document {documentId}" done:"Comment added"`
	Reply Tool[struct {
		CommentID string `arg:"" help:"Comment ID to reply to" json:"commentId" preview:"commentId"`
		documentRef
		Text string `arg:"" help:"Reply text" json:"newComment" preview:"commentLength,len"`
	}] `cmd:"" help:"Reply to a document comment" tool:"ReplyToComment" summary:"reply to comment {commentId} on document {documentId}" done:"Reply added"`
}

type documentRef struct {
	DriveID    string `arg:"" help:"Drive ID" json:"driveId" preview:"driveId"`
	DocumentID string `arg:"" help:"Document ID" json:"documentId" preview:"documentId"`
}

// ExcelCmd groups all Excel subcommands.
type ExcelCmd struct {
	Create Tool[struct {
		FileName   string `arg:"" help:"Desired file name for the new workbook" json:"fileName" preview:"fileName"`
		CSVContent string `help:"CSV content to populate the workbook" json:"csvContent" name:"csv-content" default:"" preview:"csvBytes,len" lines:"lineCount"`
	}] `cmd:"" help:"Create a new Excel workbook" tool:"CreateWorkbook" summary:"create Excel workbook {fileName:q}" done:"Workbook created"`
	Get Tool[struct {
		URL string `arg:"" help:"SharePoint sharing URL for the workbook" json:"url"`
	}] `cmd:"" help:"Get Excel workbook content" tool:"GetDocumentContent" summary:"get workbook content"`
	Comment Tool[struct {
		documentRef
		CellAddress string `arg:"" help:"Cell address (e.g. A1, B2)" json:"cellAddress" preview:"cellAddress"`
		Text        string `arg:"" help:"Comment text" json:"content" preview:"contentBytes,len" lines:"lineCount"`
	}] `cmd:"" help:"Add a comment to a workbook" tool:"CreateComment" summary:"add comment to workbook {documentId} at cell {cellAddress}" done:"Comment added"`
	Reply Tool[struct {
		CommentID string `arg:"" help:"Comment ID to reply to" json:"commentId" preview:"commentId"`
		documentRef
		Text string `arg:"" help:"Reply text" json:"newComment" preview:"contentBytes,len" lines:"lineCount"`
	}] `cmd:"" help:"Reply to a workbook comment" tool:"ReplyToComment" summary:"reply to comment {commentId} on workbook {documentId}" done:"Reply added"`
}
