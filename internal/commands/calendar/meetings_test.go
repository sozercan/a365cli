package calendar

import (
	"testing"
)

func TestMeetingArgs(t *testing.T) {
	args := meetingArgs(MeetingRef{JoinURL: "https://teams.microsoft.com/l/meetup-join/x"})
	if len(args) != 1 || args["joinWebUrl"] != "https://teams.microsoft.com/l/meetup-join/x" {
		t.Errorf("args = %v", args)
	}
	args = meetingArgs(MeetingRef{JoinURL: "u", Organizer: "org-guid"})
	if args["organizerUserId"] != "org-guid" {
		t.Errorf("args = %v", args)
	}
}
