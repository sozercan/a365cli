package output

import (
	"html"
	"strings"
	"testing"
	"time"
)

type object = map[string]any

func TestHTMLPreview(t *testing.T) {
	for input, want := range map[string]string{
		"":                                   "",
		"No tags here":                       "No tags here",
		"<p>Hello <b>World</b></p>":          "Hello World",
		"&amp; &lt; &gt;":                    "& < >",
		"<p>Line1</p>\r\n<p>Line2</p>":       "Line1 Line2",
		"<p>A&nbsp;&nbsp;B</p>":              "A B",
		`<systemEventMessage type="added"/>`: "",
		`Hi <emoji id="s" alt="😊"></emoji><emoji id="t" alt="👍" title="Up"></emoji>`: "Hi 😊👍",
		`<p>See</p><attachment id="abc123"></attachment>`:                            "See [attachment]",
		`<p>See: <img src="http://example.com/img.png" alt="diagram"></p>`:           "See: [diagram]",
		`<a href="https://example.com">link</a>`:                                     "link",
		`<p>Run:</p><codeblock class="Python"><code>print("hi")</code></codeblock>`:  `Run: print("hi")`,
	} {
		if got := htmlPreview(input, 80); got != want {
			t.Errorf("htmlPreview(%q, 80) = %q, want %q", input, got, want)
		}
	}
}

func TestHTMLPreviewMatchesFullText(t *testing.T) {
	for _, input := range []string{
		" \t\r\n\u2003&nbsp;",
		"&lt;b&gt; \t A&nbsp;B\u2003C &amp; &#128512;",
		`<a href="x"><emoji alt="😊"></emoji><img alt="diagram"></a><attachment>file</attachment>`,
		`<im<systemEventMessage/>g alt="joined">`,
		`before</code></codeblock>after <emoji alt="oops"`,
		`<attachment>` + strings.Repeat("hidden ", 100) + `</attachment> shown`,
		strings.Repeat("word &amp; ", 100),
		strings.Repeat("界", 100),
	} {
		// Compare with applying every rule and normalizing the entire body.
		full := input
		for _, rule := range htmlRules {
			full = rule.pattern.ReplaceAllString(full, rule.replacement)
		}
		full = strings.Join(strings.Fields(html.UnescapeString(full)), " ")
		for limit := 1; limit <= 80; limit++ {
			if got, want := htmlPreview(input, limit), truncate(full, limit); got != want {
				t.Fatalf("htmlPreview(%q, %d) = %q, want %q", input, limit, got, want)
			}
		}
	}
}

func TestTeamsPreviewTSV(t *testing.T) {
	text := strings.Repeat("a", 80)
	rows := []object{
		{"body": object{"content": "<p>" + text + "&nbsp;</p>"}},
		{"body": object{"content": text + " next"}, "summary": strings.Repeat("b", 61)},
	}
	var out strings.Builder
	f := Formatter{Format: FormatPlain, Writer: &out}
	for _, table := range []string{"chat-messages", "message-hits"} {
		if err := f.PrintList(Tables[table], rows); err != nil {
			t.Fatal(err)
		}
	}
	want := "DATE\tFROM\tCONTENT\tID\n\t\t" + text + "\t\n\t\t" + text[:77] + "...\t\n" +
		"DATE\tFROM\tPREVIEW\n\t\t" + text[:57] + "...\n\t\t" + strings.Repeat("b", 57) + "...\n"
	if out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
}

func TestTruncate(t *testing.T) {
	for _, tt := range []struct {
		input string
		max   int
		want  string
	}{{"Hello", 10, "Hello"}, {"Hello World", 8, "Hello..."}, {"Hi", 2, "Hi"}, {"Hello", 0, "Hello"}, {"Hello", 3, "Hel"}} {
		if got := truncate(tt.input, tt.max); got != tt.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", tt.input, tt.max, got, tt.want)
		}
	}
}

func TestFormatTime(t *testing.T) {
	now := time.Now()
	for input, want := range map[string]string{
		"":                       "",
		"not-a-date":             "not-a-date",
		now.Format(time.RFC3339): now.Format("15:04"),
		now.Add(-49 * time.Hour).Format(time.RFC3339):  now.Add(-49 * time.Hour).Format("Mon 15:04"),
		now.Add(-240 * time.Hour).Format(time.RFC3339): now.Add(-240 * time.Hour).Format("Jan 2"),
	} {
		if got := formatTime(input); got != want {
			t.Errorf("formatTime(%q) = %q, want %q", input, got, want)
		}
	}
}

// inZone runs the test in a time zone some hours from UTC.
func inZone(t *testing.T, hours int) {
	t.Helper()
	local := time.Local
	time.Local = time.FixedZone("test", hours*60*60)
	t.Cleanup(func() { time.Local = local })
}

func TestCells(t *testing.T) {
	inZone(t, -5)
	person := func(name, address string) object {
		return object{"emailAddress": object{"name": name, "address": address}}
	}
	at := func(dateTime, timeZone string) object {
		return object{"start": object{"dateTime": dateTime, "timeZone": timeZone}}
	}
	for name, tt := range map[string]struct {
		table  Table
		header string
		row    object
		want   string
	}{
		"text":                      {Tables["teams"], "DISPLAY NAME", object{"displayName": "Team"}, "Team"},
		"a number":                  {Tools, "TOOL", object{"name": 42.0}, "42"},
		"null":                      {Tables["teams"], "ID", object{"id": nil}, ""},
		"missing":                   {Tables["teams"], "ID", object{}, ""},
		"cut in every format":       {Tables["teams"], "DESCRIPTION", object{"description": strings.Repeat("x", 60)}, strings.Repeat("x", 47) + "..."},
		"chat topic":                {Tables["chats"], "TOPIC", object{"topic": "Project"}, "Project"},
		"chat members":              {Tables["chats"], "TOPIC", object{"topic": "", "members": []any{object{"displayName": "Alice"}, object{"displayName": "Bob"}}}, "Alice, Bob"},
		"chat without members":      {Tables["chats"], "TOPIC", object{"members": []any{}}, "(no topic)"},
		"chat with nothing":         {Tables["chats"], "TOPIC", object{}, "(no topic)"},
		"message sender":            {Tables["chat-messages"], "FROM", object{"from": object{"displayName": "Alice"}}, "Alice"},
		"system message":            {Tables["chat-messages"], "FROM", object{"from": nil}, ""},
		"message content":           {Tables["chat-messages"], "CONTENT", object{"body": object{"content": "<p>Hello <b>World</b></p>"}}, "Hello World"},
		"hit summary":               {Tables["message-hits"], "PREVIEW", object{"summary": "a <c0>match</c0>", "body": object{"content": "all"}}, "a match"},
		"hit content":               {Tables["message-hits"], "PREVIEW", object{"body": object{"content": "all"}}, "all"},
		"roles":                     {Tables["members"], "ROLES", object{"roles": []any{"owner", "member"}}, "owner,member"},
		"no roles":                  {Tables["members"], "ROLES", object{}, ""},
		"mail sender":               {Tables["mail"], "FROM", object{"from": person("Alice", "alice@example.com")}, "Alice"},
		"mail sender's address":     {Tables["mail"], "FROM", object{"from": person("", "alice@example.com")}, "alice@example.com"},
		"mail without sender":       {Tables["mail"], "FROM", object{}, ""},
		"organizer, by name alone":  {Tables["events"], "ORGANIZER", object{"organizer": object{"name": "Bob"}}, "Bob"},
		"read":                      {Tables["mail"], "READ", object{"isRead": true}, "yes"},
		"unread":                    {Tables["mail"], "READ", object{"isRead": false}, "no"},
		"read or not is unknown":    {Tables["mail"], "READ", object{}, ""},
		"UPN":                       {Tables["users"], "UPN", object{"userPrincipalName": "a@contoso.com", "mail": "b@contoso.com"}, "a@contoso.com"},
		"UPN, from the mail":        {Tables["users"], "UPN", object{"userPrincipalName": "", "mail": "b@contoso.com"}, "b@contoso.com"},
		"task completed":            {Tables["tasks"], "STATUS", object{"percentComplete": 100.0}, "completed"},
		"task in progress":          {Tables["tasks"], "STATUS", object{"percentComplete": 50.0}, "in progress"},
		"task not started":          {Tables["tasks"], "STATUS", object{"percentComplete": 0.0}, "not started"},
		"task of unknown progress":  {Tables["tasks"], "STATUS", object{}, ""},
		"priority outside of scale": {Tables["tasks"], "PRIORITY", object{"priority": 11.0}, "11"},
		"unknown priority":          {Tables["tasks"], "PRIORITY", object{}, ""},
		// Graph gives an event's time and its zone apart; the time alone is
		// ambiguous.
		"start in UTC":            {Tables["events"], "START", at("2026-01-15T14:00:00.0000000", "UTC"), "2026-01-15 09:00"},
		"start in an IANA zone":   {Tables["events"], "START", at("2026-01-15T09:00:00.0000000", "America/Los_Angeles"), "2026-01-15 12:00"},
		"start with an offset":    {Tables["events"], "START", at("2026-01-15T14:00:00Z", "UTC"), "2026-01-15 09:00"},
		"start in a Windows zone": {Tables["events"], "START", at("2026-01-15T09:00:00.0000000", "Pacific Standard Time"), "2026-01-15 09:00 Pacific Standard Time"},
		"start in no zone":        {Tables["events"], "START", at("2026-01-15T09:00:00", ""), "2026-01-15 09:00"},
		"unparseable start":       {Tables["events"], "START", at("soon", "UTC"), "soon"},
		"start alone":             {Tables["events"], "START", object{"startDateTime": "2026-01-15T14:00:00Z"}, "2026-01-15 09:00"},
		"start alone, no offset":  {Tables["events"], "START", object{"startDateTime": "2026-01-15T14:00:00"}, "2026-01-15T14:00:00"},
		// An all-day event is on its date in every time zone.
		"all day": {Tables["events"], "START", object{"isAllDay": true, "start": object{"dateTime": "2026-07-14T00:00:00.0000000", "timeZone": "UTC"}}, "2026-07-14"},
	} {
		got := "(no such column)"
		for _, column := range tt.table.Columns {
			if column.Header == tt.header {
				got = column.Extract(tt.row)
			}
		}
		if got != tt.want {
			t.Errorf("%s: %q, want %q", name, got, tt.want)
		}
	}
	for priority, want := range []string{"urgent", "urgent", "important", "important", "important", "medium", "medium", "medium", "low", "low", "low"} {
		if got := taskPriority(object{"priority": float64(priority)}); got != want {
			t.Errorf("priority %d = %q, want %q", priority, got, want)
		}
	}
}

// Widths are consistent across services: names 30-40, IDs 36 (GUIDs) or 0
// (unlimited, for longer opaque IDs), dates and types 10.
func TestColumnWidths(t *testing.T) {
	tables := []Table{CopilotAgents, Servers, ProbedServers, DiscoveredServers, Tools, SchemaChanges}
	for _, table := range Tables {
		tables = append(tables, table)
	}
	for _, table := range tables {
		for _, column := range table.Columns {
			ok := true
			switch header, width := column.Header, column.Width; {
			case header == "NAME" || strings.HasSuffix(header, " NAME"):
				ok = width >= 30 && width <= 40
			case header == "ID":
				ok = width == 36 || width == 0
			case header == "DATE" || header == "CREATED" || header == "UPDATED" || header == "TYPE":
				ok = width == 10
			}
			if !ok {
				t.Errorf("%s: %s has width %d", table.Entity, column.Header, column.Width)
			}
		}
	}
}
