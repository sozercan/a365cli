package commands

// CalendarCmd groups all Calendar subcommands.
type CalendarCmd struct {
	List Tool[struct {
		// The limit is sent as well: without one the server returns 150 events.
		Max Limit `help:"Maximum number of events" json:"top,omitzero" default:"20"`
	}] `cmd:"" help:"List upcoming events" tool:"ListEvents" summary:"list events" table:"events"`
	View Tool[struct {
		Max Limit `help:"Maximum number of events" json:"top,omitzero" default:"50"`
	}] `cmd:"" help:"List events in a date range" tool:"ListCalendarView" summary:"list calendar view" table:"events"`
	Create Tool[struct {
		Subject   string   `arg:"" help:"Event subject" json:"subject" preview:"subjectBytes,len"`
		Start     string   `help:"Start time (ISO 8601, e.g. 2025-01-15T10:00:00)" json:"startDateTime" required:"" preview:"start"`
		End       string   `help:"End time (ISO 8601)" json:"endDateTime" required:"" preview:"end"`
		Attendees []string `help:"Attendee email addresses" json:"attendeeEmails" name:"attendee" preview:"attendeeCount,len"`
		Body      string   `help:"Event body/description" json:"bodyContent,omitempty" preview:"bodyBytes,len"`
		IsOnline  *bool    `help:"Add a Teams meeting link, or --no-teams for none (default: the server's choice, which is to add one)" json:"isOnlineMeeting,omitempty" name:"teams" negatable:""`
	}] `cmd:"" help:"Create a calendar event" tool:"CreateEvent" summary:"create calendar event from {startDateTime} to {endDateTime}" done:"Event created"`
	Update Tool[struct {
		eventRef
		Subject *string  `help:"New subject (empty to clear it)" json:"subject,omitempty"`
		Start   NonEmpty `help:"New start time" json:"startDateTime,omitempty"`
		End     NonEmpty `help:"New end time" json:"endDateTime,omitempty"`
		Body    *string  `help:"New body (empty to clear it)" json:"body,omitempty"`
	}] `cmd:"" help:"Update a calendar event" tool:"UpdateEvent" summary:"update event {eventId}" update:"" done:"Event updated"`
	Delete    Tool[eventRef] `cmd:"" help:"Delete a calendar event" tool:"DeleteEventById" summary:"delete event {eventId}" done:"Event deleted"`
	Accept    Tool[eventRef] `cmd:"" help:"Accept a meeting invite" tool:"AcceptEvent" summary:"accept event {eventId}" done:"Event accepted"`
	Tentative Tool[eventRef] `cmd:"" help:"Tentatively accept a meeting invite" tool:"TentativelyAcceptEvent" summary:"tentatively accept event {eventId}" done:"Event tentatively accepted"`
	Decline   Tool[eventRef] `cmd:"" help:"Decline a meeting invite" tool:"DeclineEvent" summary:"decline event {eventId}" done:"Event declined"`
	Cancel    Tool[eventRef] `cmd:"" help:"Cancel a meeting you organized" tool:"CancelEvent" summary:"cancel event {eventId}" done:"Event cancelled"`
	Forward   Tool[struct {
		eventRef
		Recipients []string `arg:"" help:"Recipient email addresses" json:"recipientEmails" preview:"recipientCount,len"`
		Comment    string   `help:"Comment" json:"comment,omitempty" preview:"commentBytes,len"`
	}] `cmd:"" help:"Forward a meeting invite" tool:"ForwardEvent" summary:"forward event {eventId} to {recipientEmails:len} recipient(s)" done:"Event forwarded"`
	FreeBusy   Tool[struct{}] `cmd:"" name:"free-busy" help:"Find available meeting times" tool:"FindMeetingTimes" summary:"find meeting times"`
	TimeZone   Tool[struct{}] `cmd:"" name:"timezone" help:"Get user date/time zone settings" tool:"GetUserDateAndTimeZoneSettings" summary:"get timezone"`
	Rooms      Tool[struct{}] `cmd:"" help:"List available rooms" tool:"GetRooms" summary:"get rooms"`
	Transcript Tool[struct {
		meetingRef
		ID NonEmpty `name:"id" help:"Transcript ID (default: the latest)" json:"transcriptId,omitempty"`
	}] `cmd:"" help:"Get a Teams meeting transcript" tool:"GetOnlineMeetingTranscripts" summary:"get transcript"`
	Recap Tool[struct {
		meetingRef
		ID NonEmpty `name:"id" help:"AI insight ID (default: the latest)" json:"aiInsightId,omitempty"`
	}] `cmd:"" help:"Get the Copilot recap of a Teams meeting" tool:"GetOnlineMeetingAiInsights" summary:"get meeting recap"`
	Attendance Tool[struct {
		meetingRef
		ID  NonEmpty `name:"id" help:"Attendance report ID (default: the latest session)" json:"attendanceReportId,omitempty"`
		Max Limit    `help:"Maximum attendance records (1-100)" json:"top,omitzero" default:"50"`
	}] `cmd:"" help:"Get a Teams meeting attendance report" tool:"GetOnlineMeetingAttendanceReports" summary:"get attendance"`
}

type eventRef struct {
	ID string `arg:"" help:"Event ID" json:"eventId" preview:"eventId"`
}

// meetingRef identifies a Teams meeting for transcript, recap, and attendance:
// they are looked up by the join URL, which list and view show.
type meetingRef struct {
	JoinURL   string   `arg:"" help:"Teams meeting join URL (onlineMeeting.joinUrl from list or view)" json:"joinWebUrl"`
	Organizer NonEmpty `help:"Organizer's user ID (GUID), when you did not organize the meeting" json:"organizerUserId,omitempty"`
}
