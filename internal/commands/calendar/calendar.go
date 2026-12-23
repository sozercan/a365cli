package calendar

import (
	"fmt"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/output"
)

// CalendarCmd groups all Calendar subcommands.
type CalendarCmd struct {
	List       CalListCmd       `cmd:"" help:"List upcoming events"`
	View       CalViewCmd       `cmd:"" help:"List events in a date range"`
	Create     CalCreateCmd     `cmd:"" help:"Create a calendar event"`
	Update     CalUpdateCmd     `cmd:"" help:"Update a calendar event"`
	Delete     CalDeleteCmd     `cmd:"" help:"Delete a calendar event"`
	Accept     CalAcceptCmd     `cmd:"" help:"Accept a meeting invite"`
	Tentative  CalTentativeCmd  `cmd:"" help:"Tentatively accept a meeting invite"`
	Decline    CalDeclineCmd    `cmd:"" help:"Decline a meeting invite"`
	Cancel     CalCancelCmd     `cmd:"" help:"Cancel a meeting you organized"`
	Forward    CalForwardCmd    `cmd:"" help:"Forward a meeting invite"`
	FreeBusy   CalFreeBusyCmd   `cmd:"" name:"free-busy" help:"Find available meeting times"`
	TimeZone   CalTimeZoneCmd   `cmd:"" name:"timezone" help:"Get user date/time zone settings"`
	Rooms      CalRoomsCmd      `cmd:"" help:"List available rooms"`
	Transcript CalTranscriptCmd `cmd:"" help:"Get a Teams meeting transcript"`
	Recap      CalRecapCmd      `cmd:"" help:"Get the Copilot recap of a Teams meeting"`
	Attendance CalAttendanceCmd `cmd:"" help:"Get a Teams meeting attendance report"`
}

var calService = config.MustService("calendar")

// listArgs asks for up to max events. Without it the server returns 150.
func listArgs(max int) map[string]any {
	args := map[string]any{}
	if max > 0 {
		args["top"] = max
	}
	return args
}

// CalListCmd lists upcoming events.
type CalListCmd struct {
	Max int `help:"Maximum number of events" default:"20"`
}

func (c *CalListCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(calService, "ListEvents", "list events", listArgs(c.Max))
	if err != nil {
		return err
	}
	return ctx.Output.PrintListFromData("events", output.CalendarColumns, data, c.Max)
}

// CalViewCmd lists events in a date range.
type CalViewCmd struct {
	Max int `help:"Maximum number of events" default:"50"`
}

func (c *CalViewCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(calService, "ListCalendarView", "list calendar view", listArgs(c.Max))
	if err != nil {
		return err
	}
	return ctx.Output.PrintListFromData("events", output.CalendarColumns, data, c.Max)
}

// CalCreateCmd creates a calendar event.
type CalCreateCmd struct {
	Subject   string   `arg:"" help:"Event subject"`
	Start     string   `help:"Start time (ISO 8601, e.g. 2025-01-15T10:00:00)" required:""`
	End       string   `help:"End time (ISO 8601)" required:""`
	Attendees []string `help:"Attendee email addresses" name:"attendee" optional:""`
	Body      string   `help:"Event body/description" optional:""`
	IsOnline  *bool    `help:"Add a Teams meeting link, or --no-teams for none (default: the server's choice, which is to add one)" name:"teams" negatable:""`
}

func (c *CalCreateCmd) Run(ctx *commands.Context) error {
	attendeeEmails := append([]string{}, c.Attendees...)
	args := map[string]any{
		"subject":        c.Subject,
		"startDateTime":  c.Start,
		"endDateTime":    c.End,
		"attendeeEmails": attendeeEmails,
	}
	if c.Body != "" {
		args["bodyContent"] = c.Body
	}
	commands.SetGiven(args, "isOnlineMeeting", c.IsOnline)

	return ctx.Execute(commands.Operation{
		Service: calService,
		Tool:    "CreateEvent",
		Args:    args,
		Action:  "calendar.create",
		Summary: fmt.Sprintf("create calendar event from %s to %s", c.Start, c.End),
		Preview: map[string]any{
			"start":         c.Start,
			"end":           c.End,
			"subjectBytes":  len(c.Subject),
			"bodyBytes":     len(c.Body),
			"attendeeCount": len(c.Attendees),
		},
		Done: "Event created",
	})
}

// CalUpdateCmd updates a calendar event.
type CalUpdateCmd struct {
	ID      string            `arg:"" help:"Event ID"`
	Subject *string           `help:"New subject (empty to clear it)" optional:""`
	Start   commands.NonEmpty `help:"New start time" optional:""`
	End     commands.NonEmpty `help:"New end time" optional:""`
	Body    *string           `help:"New body (empty to clear it)" optional:""`
}

func (c *CalUpdateCmd) Run(ctx *commands.Context) error {
	args, err := commands.Changes(map[string]any{"eventId": c.ID}, func(args map[string]any) {
		commands.SetGiven(args, "subject", c.Subject)
		commands.SetNonEmpty(args, "startDateTime", c.Start)
		commands.SetNonEmpty(args, "endDateTime", c.End)
		commands.SetGiven(args, "body", c.Body)
	}, "--subject, --start, --end, or --body")
	if err != nil {
		return err
	}
	return ctx.Execute(commands.Operation{
		Service: calService,
		Tool:    "UpdateEvent",
		Args:    args,
		Action:  "calendar.update",
		Summary: fmt.Sprintf("update event %s", c.ID),
		Preview: map[string]any{"eventId": c.ID},
		Done:    "Event updated",
	})
}

// CalDeleteCmd deletes a calendar event.
type CalDeleteCmd struct {
	ID string `arg:"" help:"Event ID"`
}

func (c *CalDeleteCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"eventId": c.ID}

	return ctx.Execute(commands.Operation{
		Service: calService,
		Tool:    "DeleteEventById",
		Args:    args,
		Action:  "calendar.delete",
		Summary: fmt.Sprintf("delete event %s", c.ID),
		Preview: map[string]any{"eventId": c.ID},
		Done:    "Event deleted",
	})
}

// CalAcceptCmd accepts a meeting invite.
type CalAcceptCmd struct {
	ID string `arg:"" help:"Event ID"`
}

func (c *CalAcceptCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"eventId": c.ID}

	return ctx.Execute(commands.Operation{
		Service: calService,
		Tool:    "AcceptEvent",
		Args:    args,
		Action:  "calendar.accept",
		Summary: fmt.Sprintf("accept event %s", c.ID),
		Preview: map[string]any{"eventId": c.ID},
		Done:    "Event accepted",
	})
}

// CalTentativeCmd tentatively accepts a meeting.
type CalTentativeCmd struct {
	ID string `arg:"" help:"Event ID"`
}

func (c *CalTentativeCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"eventId": c.ID}

	return ctx.Execute(commands.Operation{
		Service: calService,
		Tool:    "TentativelyAcceptEvent",
		Args:    args,
		Action:  "calendar.tentative",
		Summary: fmt.Sprintf("tentatively accept event %s", c.ID),
		Preview: map[string]any{"eventId": c.ID},
		Done:    "Event tentatively accepted",
	})
}

// CalDeclineCmd declines a meeting.
type CalDeclineCmd struct {
	ID string `arg:"" help:"Event ID"`
}

func (c *CalDeclineCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"eventId": c.ID}

	return ctx.Execute(commands.Operation{
		Service: calService,
		Tool:    "DeclineEvent",
		Args:    args,
		Action:  "calendar.decline",
		Summary: fmt.Sprintf("decline event %s", c.ID),
		Preview: map[string]any{"eventId": c.ID},
		Done:    "Event declined",
	})
}

// CalCancelCmd cancels a meeting you organized.
type CalCancelCmd struct {
	ID string `arg:"" help:"Event ID"`
}

func (c *CalCancelCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"eventId": c.ID}

	return ctx.Execute(commands.Operation{
		Service: calService,
		Tool:    "CancelEvent",
		Args:    args,
		Action:  "calendar.cancel",
		Summary: fmt.Sprintf("cancel event %s", c.ID),
		Preview: map[string]any{"eventId": c.ID},
		Done:    "Event cancelled",
	})
}

// CalForwardCmd forwards a meeting invite.
type CalForwardCmd struct {
	ID         string   `arg:"" help:"Event ID"`
	Recipients []string `arg:"" help:"Recipient email addresses"`
	Comment    string   `help:"Comment" optional:""`
}

func (c *CalForwardCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"eventId": c.ID, "recipientEmails": c.Recipients}
	if c.Comment != "" {
		args["comment"] = c.Comment
	}

	return ctx.Execute(commands.Operation{
		Service: calService,
		Tool:    "ForwardEvent",
		Args:    args,
		Action:  "calendar.forward",
		Summary: fmt.Sprintf("forward event %s to %d recipient(s)", c.ID, len(c.Recipients)),
		Preview: map[string]any{
			"eventId":        c.ID,
			"recipientCount": len(c.Recipients),
			"commentBytes":   len(c.Comment),
		},
		Done: "Event forwarded",
	})
}

// CalFreeBusyCmd finds available meeting times.
type CalFreeBusyCmd struct{}

func (c *CalFreeBusyCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(calService, "FindMeetingTimes", "find meeting times", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// CalTimeZoneCmd gets user date/time settings.
type CalTimeZoneCmd struct{}

func (c *CalTimeZoneCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(calService, "GetUserDateAndTimeZoneSettings", "get timezone", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// CalRoomsCmd lists available rooms.
type CalRoomsCmd struct{}

func (c *CalRoomsCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(calService, "GetRooms", "get rooms", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}
