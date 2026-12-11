package calendar

import (
	"github.com/sozercan/a365cli/internal/commands"
)

// Meeting artifacts are looked up by the Teams join URL (onlineMeeting.joinUrl
// on an event from list or view).

// MeetingRef identifies a Teams meeting for transcript, recap, and attendance.
type MeetingRef struct {
	JoinURL   string `arg:"" help:"Teams meeting join URL (onlineMeeting.joinUrl from list or view)"`
	Organizer string `help:"Organizer's user ID (GUID), when you did not organize the meeting" optional:""`
}

func meetingArgs(ref MeetingRef) map[string]any {
	args := map[string]any{"joinWebUrl": ref.JoinURL}
	if ref.Organizer != "" {
		args["organizerUserId"] = ref.Organizer
	}
	return args
}

// CalTranscriptCmd gets a Teams meeting transcript.
type CalTranscriptCmd struct {
	MeetingRef `embed:""`
	ID         string `name:"id" help:"Transcript ID (default: the latest)" optional:""`
}

func (c *CalTranscriptCmd) Run(ctx *commands.Context) error {
	args := meetingArgs(c.MeetingRef)
	if c.ID != "" {
		args["transcriptId"] = c.ID
	}
	data, err := ctx.CallToolData(calEndpoint(), "GetOnlineMeetingTranscripts", "get transcript", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// CalRecapCmd gets the Copilot-generated recap (AI insights) of a meeting.
type CalRecapCmd struct {
	MeetingRef `embed:""`
	ID         string `name:"id" help:"AI insight ID (default: the latest)" optional:""`
}

func (c *CalRecapCmd) Run(ctx *commands.Context) error {
	args := meetingArgs(c.MeetingRef)
	if c.ID != "" {
		args["aiInsightId"] = c.ID
	}
	data, err := ctx.CallToolData(calEndpoint(), "GetOnlineMeetingAiInsights", "get meeting recap", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// CalAttendanceCmd gets a meeting attendance report.
type CalAttendanceCmd struct {
	MeetingRef `embed:""`
	ID         string `name:"id" help:"Attendance report ID (default: the latest session)" optional:""`
	Max        int    `help:"Maximum attendance records (1-100)" default:"50"`
}

func (c *CalAttendanceCmd) Run(ctx *commands.Context) error {
	args := meetingArgs(c.MeetingRef)
	if c.ID != "" {
		args["attendanceReportId"] = c.ID
	}
	if c.Max > 0 && c.Max != 50 {
		args["top"] = c.Max
	}
	data, err := ctx.CallToolData(calEndpoint(), "GetOnlineMeetingAttendanceReports", "get attendance", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}
