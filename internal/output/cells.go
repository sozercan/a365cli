package output

import (
	"cmp"
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"
)

func getString(row map[string]any, key string) string {
	switch v := row[key].(type) {
	case nil:
		return ""
	case string:
		return v
	default:
		return fmt.Sprint(v)
	}
}

// nested returns a nested object, or nil if there is none.
func nested(row map[string]any, key string) map[string]any {
	inner, _ := row[key].(map[string]any)
	return inner
}

// text extracts the first of the named fields that is not empty.
func text(keys ...string) func(map[string]any) string {
	return func(row map[string]any) string {
		for _, key := range keys {
			if s := getString(row, key); s != "" {
				return s
			}
		}
		return ""
	}
}

// clip shortens what extract returns, in every format.
func clip(max int, extract func(map[string]any) string) func(map[string]any) string {
	return func(row map[string]any) string { return truncate(extract(row), max) }
}

func truncate(s string, max int) string {
	switch {
	case max <= 0 || len(s) <= max:
		return s
	case max <= 3:
		return s[:max]
	default:
		return s[:max-3] + "..."
	}
}

func date(key string) func(map[string]any) string {
	return func(row map[string]any) string { return formatTime(getString(row, key)) }
}

func formatTime(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	now := time.Now()
	switch {
	case err != nil:
		return s
	case t.Year() == now.Year() && t.YearDay() == now.YearDay():
		return t.Local().Format("15:04")
	case now.Sub(t) < 7*24*time.Hour:
		return t.Local().Format("Mon 15:04")
	default:
		return t.Local().Format("Jan 2")
	}
}

// sender names who sent a Teams message.
func sender(row map[string]any) string { return getString(nested(row, "from"), "displayName") }

func body(row map[string]any) string { return getString(nested(row, "body"), "content") }

// person extracts the name, or else the address, of a mail or calendar
// participant ({emailAddress: {name, address}}).
func person(key string) func(map[string]any) string {
	return func(row map[string]any) string {
		person := nested(row, key)
		if address := nested(person, "emailAddress"); address != nil {
			return text("name", "address")(address)
		}
		return getString(person, "name")
	}
}

// chatTopic returns a chat's topic. One-on-one chats have none, so they are
// named after their members.
func chatTopic(row map[string]any) string {
	if topic := getString(row, "topic"); topic != "" {
		return topic
	}
	if members, _ := row["members"].([]any); len(members) == 0 {
		return "(no topic)"
	}
	var names []string
	for _, member := range ToRows(row, "members") {
		if name := getString(member, "displayName"); name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}

// eventZones caches a page's locations, including nil for unknown names. Cache
// the location rather than an offset, since events can straddle a DST change.
type eventZones map[string]*time.Location

func (zones eventZones) location(name string) *time.Location {
	if name == "" {
		return nil
	}
	loc, ok := zones[name]
	if !ok {
		loc, _ = time.LoadLocation(name)
		zones[name] = loc
	}
	return loc
}

// eventStart returns when a calendar event starts. An all-day event is on its
// date wherever it is seen, so its midnight must not be converted between zones.
func (zones eventZones) eventStart(row map[string]any) string {
	start := cmp.Or(row["start"], row["startDateTime"])
	if row["isAllDay"] == true {
		wall, _ := wallClock(start)
		date, _, _ := strings.Cut(wall, "T")
		return date
	}
	return zones.formatEventTime(start)
}

// wallClock splits a time that Microsoft Graph gives as a wall-clock time beside
// the name of its zone. It also takes a time alone.
func wallClock(v any) (wall, zone string) {
	if event, ok := v.(map[string]any); ok {
		return getString(event, "dateTime"), getString(event, "timeZone")
	}
	wall, _ = v.(string)
	return wall, ""
}

// formatEventTime formats a calendar event's start or end in local time. Graph
// also names zones the Windows way ("Pacific Standard Time"), which cannot be
// converted here; the zone is then shown with the time, since the time means
// nothing without it.
func (zones eventZones) formatEventTime(v any) string {
	const layout, wallLayout = "2006-01-02 15:04", "2006-01-02T15:04:05" // the latter accepts fractions too
	wall, zone := wallClock(v)
	if t, err := time.Parse(time.RFC3339, wall); err == nil {
		return t.Local().Format(layout) // the time carries its own offset
	}
	t, err := time.Parse(wallLayout, wall)
	if _, isEvent := v.(map[string]any); err != nil || !isEvent {
		return wall
	}
	if loc := zones.location(zone); loc != nil {
		t, _ = time.ParseInLocation(wallLayout, wall, loc)
		return t.Local().Format(layout)
	}
	return strings.TrimSpace(t.Format(layout) + " " + zone)
}

// taskStatus names a task's progress. Planner stores it as a percentage, of
// which its apps use only 0, 50, and 100.
func taskStatus(row map[string]any) string {
	percent, ok := row["percentComplete"].(float64)
	switch {
	case !ok:
		return getString(row, "percentComplete")
	case percent >= 100:
		return "completed"
	case percent > 0:
		return "in progress"
	default:
		return "not started"
	}
}

// priorityNames are the names Planner gives priorities, which it stores as a
// number from 0 (highest) to 10.
var priorityNames = [...]string{"urgent", "urgent", "important", "important", "important", "medium", "medium", "medium", "low", "low", "low"}

func taskPriority(row map[string]any) string {
	priority, ok := row["priority"].(float64)
	if i := int(priority); ok && i >= 0 && i < len(priorityNames) {
		return priorityNames[i]
	}
	return getString(row, "priority")
}

// htmlRules turn HTML, with Teams' own markup, into text. They apply in order.
var htmlRules = []struct {
	required    string
	pattern     *regexp.Regexp
	replacement string
}{
	{"<emoji", regexp.MustCompile(`<emoji[^>]*\balt="([^"]*)"[^>]*>.*?</emoji>`), "$1"}, // the emoji itself
	{"<attachment", regexp.MustCompile(`<attachment[^>]*>.*?</attachment>`), "[attachment]"},
	{"<systemEventMessage", regexp.MustCompile(`<systemEventMessage[^>]*/>`), ""}, // join and leave events
	{"<img", regexp.MustCompile(`<img[^>]*\balt="([^"]*)"[^>]*>`), "[$1]"},
	{"<a", regexp.MustCompile(`<a[^>]*>(.*?)</a>`), "$1"},
	{"codeblock", regexp.MustCompile(`<codeblock[^>]*><code>|</code></codeblock>`), ""},
	{"<", regexp.MustCompile(`<[^>]*>`), " "}, // a space, to keep words apart
}

// htmlPreview returns a single line clipped to a positive byte limit.
func htmlPreview(s string, limit int) string {
	for _, rule := range htmlRules {
		// ReplaceAllString copies even when there is no match.
		if strings.Contains(s, rule.required) {
			s = rule.pattern.ReplaceAllString(s, rule.replacement)
		}
	}

	// Only after resolving markup and entities can we stop at the first
	// extra byte, which tells truncate to add the ellipsis.
	s = html.UnescapeString(s)
	var line strings.Builder
	line.Grow(min(len(s), limit+1))
	for word := range strings.FieldsSeq(s) {
		if line.Len() > 0 {
			line.WriteByte(' ')
		}
		line.WriteString(word[:min(len(word), limit+1-line.Len())])
		if line.Len() > limit {
			break
		}
	}
	return truncate(line.String(), limit)
}
