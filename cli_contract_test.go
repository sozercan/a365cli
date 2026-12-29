package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/alecthomas/kong"
	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

// These tests run every command, with each of its flags, through the real
// command line against a server that records what it is sent. They hold every
// command to the schemas the servers publish (testdata/mcp-tools.json) and to
// the safety rules, without knowing how a command is written.

// localCommands make no tool calls of their own.
var localCommands = map[string]bool{"batch": true, "auth": true, "config": true, "completion": true}

// sampleValues are for values that cannot be any text, by flag or argument name.
var sampleValues = map[string]string{
	"fields":          `{"Title":"x"}`,
	"column-settings": `{}`,
	"config":          `{"site":"x"}`,
	"body":            `{"x":1}`,
	"timezone":        "UTC",
	"width":           "800",
}

// sampleFile stands for the path of a file that exists.
const sampleFile = "{file}"

// baseArgs are flags a command needs beyond those it declares as required,
// because it takes one of several. Each entry is a way to run the command.
var baseArgs = map[string][][]string{
	"admin set-license":       {{"--add", "x"}, {"--remove", "x"}},
	"calendar update":         {{"--subject", ""}},
	"mail update":             {{"--subject", ""}},
	"mail update-draft":       {{"--subject", ""}},
	"planner plans update":    {{"--title", "x"}},
	"planner tasks update":    {{"--title", "x"}},
	"planner goals update":    {{"--title", "x"}},
	"teams channels update":   {{"--description", ""}},
	"sp-lists edit-column":    {{"--name", "x"}},
	"sharepoint label":        {{"x"}, {"--remove"}},
	"onedrive-remote label":   {{"x"}, {"--remove"}},
	"onedrive-remote get":     {{"--file-or-folder-id", "x"}, {"--url", "x"}},
	"sharepoint get":          {{"library", "item"}, {"--url", "x"}},
	"teams dm":                {{"x"}, {"--url", "x"}, {"--file", sampleFile}},
	"teams chats send":        {{"x"}, {"--url", "x"}, {"--file", sampleFile}},
	"teams channels post":     {{"x"}, {"--url", "x"}, {"--file", sampleFile}},
	"copilot chat":            {{"x"}},
	"workiq chat":             {{"x"}},
	"w365 start":              {{"--kind", "local"}},
	"calendar create":         {{"--no-teams"}, {}},
	"onedrive-remote mv":      {{}, {"x"}},
	"mail reply-thread":       {{}, {"x"}},
	"mail reply-all-thread":   {{}, {"x"}},
	"teams presence":          {{}, {"x"}},
	"me manager":              {{}, {"x"}},
	"me reports":              {{}, {"x"}},
	"workiq action":           {{}, {`{"x":1}`}},
	"workiq call":             {{}, {`{"x":1}`}},
	"teams channels messages": {{}, {"--max", "1000"}},
}

// extraLines are for values that need others to go with them.
var extraLines = map[string][][]string{
	"sp-lists add-column": {{"sp-lists", "add-column", "x", "x", "x", "choice", "--column-settings", `{"choices":["x"]}`}},
}

// toolReplies are for tools whose response the command reads further.
var toolReplies = map[string]string{
	"M365_Copilot_Get_Available_Agents": `{"availableAgents":[{"titleId":"title","name":"agent","selector":"agent-id"}]}`,
	"list_agents":                       `[{"agentId":"agent-id","name":"agent"}]`,
	"fetch_blob":                        `{"base64Content":"AAE="}`,
}

type toolCall struct {
	Service config.Service
	Tool    string
	Args    map[string]any
}

func (c toolCall) effect() commands.Effect { return commands.EffectOf(c.Service, c.Tool, c.Args) }

// contractServer stands in for every MCP server at once.
type contractServer struct {
	url   string
	snap  mcp.Snapshot
	calls []toolCall
	// reply overrides the response to a tool when it returns one.
	reply func(tool string) string
}

func newContractServer(t *testing.T) *contractServer {
	t.Helper()
	snap, err := mcp.LoadSnapshot("testdata/mcp-tools.json")
	if err != nil {
		t.Fatal(err)
	}
	c := &contractServer{snap: snap}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
			Params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			} `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		service, ok := config.LookupService(strings.Trim(r.URL.Path, "/"))
		if !ok {
			t.Errorf("request to unknown server %s", r.URL.Path)
		}
		result := map[string]any{}
		switch req.Method {
		case "tools/list":
			result["tools"] = c.snap[service.Name].Tools
		case "tools/call":
			if req.Params.Arguments == nil {
				req.Params.Arguments = map[string]any{}
			}
			c.calls = append(c.calls, toolCall{service, req.Params.Name, req.Params.Arguments})
			reply := toolReplies[req.Params.Name]
			if reply == "" && c.reply != nil {
				reply = c.reply(req.Params.Name)
			}
			reply = cmp.Or(reply, `{"message":"ok"}`)
			result["content"] = []map[string]any{{"type": "text", "text": reply}}
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	c.url = server.URL
	t.Setenv("HOME", t.TempDir())
	t.Setenv("A365_WORKIQ_ENDPOINT", server.URL+"/WorkIQ")
	return c
}

// run executes one command line and returns the tool calls it made.
func (c *contractServer) run(t *testing.T, args []string, configure func(*commands.Context)) (calls []toolCall, stdout string, err error) {
	t.Helper()
	parsed, err := parse(t).Parse(args)
	if err != nil {
		return nil, "", err
	}
	var out bytes.Buffer
	token := func(context.Context) (string, error) { return "token", nil }
	ctx := &commands.Context{
		Ctx:     context.Background(),
		Gateway: config.Gateway{ServersURL: c.url},
		Tokens:  map[config.SignIn]mcp.TokenProvider{config.GatewaySignIn: token, config.WorkIQSignIn: token},
		Output:  &output.Formatter{Format: output.FormatJSON, Writer: &out, Notes: &out},
		NoInput: true,
	}
	configure(ctx)
	c.calls = nil
	err = parsed.Run(ctx)
	return c.calls, out.String(), err
}

// commandLines returns ways to run a command that between them use each of its
// flags, and each value of the flags that take one of a few.
func commandLines(t *testing.T, node *kong.Node, path string) [][]string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	sample := func(value *kong.Value) []string {
		if value.Enum != "" {
			var values []string
			for v := range value.EnumMap() {
				if v != "" {
					values = append(values, v)
				}
			}
			sort.Strings(values)
			return values
		}
		if value.Tag.Type == "path" {
			return []string{file}
		}
		if v, ok := sampleValues[value.Name]; ok {
			return []string{v}
		}
		if value.Target.CanInt() {
			return []string{"7"}
		}
		return []string{value.Name} // tells arguments apart
	}

	required := strings.Fields(path)
	for _, arg := range node.Positional {
		if arg.Required {
			required = append(required, sample(arg)[0])
		}
	}
	for _, flag := range node.Flags {
		if flag.Required {
			required = append(required, "--"+flag.Name, sample(flag.Value)[0])
		}
	}

	bases, ok := baseArgs[path]
	if !ok {
		bases = [][]string{{}}
	}
	var lines [][]string
	for _, base := range bases {
		line := slices.Concat(required, base)
		for i := range line {
			line[i] = strings.ReplaceAll(line[i], sampleFile, file)
		}
		lines = append(lines, line)
		for _, flag := range node.Flags {
			if flag.Name == "help" || flag.Hidden {
				continue
			}
			if at := slices.Index(line, "--"+flag.Name); at >= 0 {
				if flag.Enum != "" {
					for _, value := range sample(flag.Value) {
						other := slices.Clone(line)
						other[at+1] = value
						lines = append(lines, other)
					}
				}
				continue
			}
			if flag.IsBool() {
				lines = append(lines, append(slices.Clone(line), "--"+flag.Name))
				continue
			}
			for _, value := range sample(flag.Value) {
				lines = append(lines, append(slices.Clone(line), "--"+flag.Name, value))
			}
		}
	}
	lines = append(lines, extraLines[path]...)
	// Positional choices, such as a column type, one at a time.
	for i, arg := range node.Positional {
		if arg.Enum == "" || !arg.Required {
			continue
		}
		at := len(strings.Fields(path)) + i
		for _, value := range sample(arg)[1:] {
			line := slices.Clone(lines[0])
			line[at] = value
			lines = append(lines, line)
		}
	}
	return lines
}

func TestCommandsMatchPublishedToolsAndSafetyRules(t *testing.T) {
	server := newContractServer(t)

	used := map[string]bool{}
	ran := 0
	var walk func(node *kong.Node, path string)
	walk = func(node *kong.Node, path string) {
		var children int
		for _, child := range node.Children {
			if child.Hidden || localCommands[child.Name] {
				continue
			}
			children++
			walk(child, strings.TrimSpace(path+" "+child.Name))
		}
		if children > 0 || path == "" {
			return
		}
		t.Run(path, func(t *testing.T) {
			// A flag that cannot be combined with the others is refused, so
			// not every line runs; the flags of a line that does are covered.
			covered, reached := map[string]bool{}, 0
			for _, line := range commandLines(t, node, path) {
				calls, _, err := server.run(t, line, func(ctx *commands.Context) { ctx.Force = true })
				if len(calls) == 0 {
					continue
				}
				if err != nil {
					t.Errorf("%q: %v", line, err)
				}
				reached++
				for i, arg := range line {
					covered[arg] = true
					if i > 0 {
						covered[line[i-1]+" "+arg] = true
					}
				}
				for _, call := range calls {
					used[call.Service.Name+"/"+call.Tool] = true
					checkCall(t, line, call, server.snap)
				}
				checkSafety(t, server, line, calls)
			}
			ran += reached
			if reached == 0 {
				t.Fatal("no command line reached the server; add a baseArgs entry")
			}
			for _, flag := range node.Flags {
				if flag.Hidden || flag.Name == "help" {
					continue
				}
				if !covered["--"+flag.Name] {
					t.Errorf("--%s was never exercised; give it a sample value or a baseArgs entry", flag.Name)
				}
				for value := range flag.EnumMap() {
					if value != "" && !covered["--"+flag.Name+" "+value] {
						t.Errorf("--%s %s was never exercised", flag.Name, value)
					}
				}
			}
			for _, arg := range node.Positional {
				for value := range arg.EnumMap() {
					if value != "" && !covered[value] {
						t.Errorf("<%s> %s was never exercised", arg.Name, value)
					}
				}
			}
		})
	}
	walk(parse(t).Model.Node, "")
	if ran < 350 {
		t.Errorf("only %d command lines reached the server", ran)
	}

	for _, name := range sortedNames(server.snap) {
		var unwired []string
		for _, tool := range server.snap[name].Tools {
			if !used[name+"/"+tool.Name] {
				unwired = append(unwired, tool.Name)
			}
		}
		if len(unwired) > 0 {
			t.Logf("%s: %d published tool(s) without a command: %s", name, len(unwired), strings.Join(unwired, ", "))
		}
	}
}

// removes matches the names of tools that delete or cancel.
var removes = regexp.MustCompile(`(?i)(^|_)(delete|remove|cancel)`)

// checkCall holds a call to the schema its server publishes.
func checkCall(t *testing.T, line []string, call toolCall, snap mcp.Snapshot) {
	t.Helper()
	if call.effect() == commands.EffectUnknown {
		t.Errorf("%q: %s/%s is not classified in toolEffects", line, call.Service.Name, call.Tool)
	}
	// Not taken from toolEffects, so that a mistake there is noticed.
	if removes.MatchString(call.Tool) && call.effect() != commands.EffectDestructive {
		t.Errorf("%q: %s/%s removes something but is not classified as destructive", line, call.Service.Name, call.Tool)
	}
	published, ok := snap[call.Service.Name]
	if !ok {
		t.Errorf("%q: service %s is not in the snapshot; add it with 'a365 api coverage --write'", line, call.Service.Name)
		return
	}
	if published.Unavailable != "" {
		return
	}
	if result, err := mcp.ValidateArgs(published.Tools, call.Tool, call.Args); err != nil {
		t.Error(err)
	} else if !result.Valid {
		t.Errorf("%q: %s/%s rejects %v:\n%s", line, call.Service.Name, call.Tool, call.Args, strings.Join(result.Errors, "\n"))
	}
}

// checkSafety runs a command line again under --dry-run and without --force:
// a dry run must preview exactly the change that was made and make none, and a
// destructive change must not happen unconfirmed.
func checkSafety(t *testing.T, server *contractServer, line []string, calls []toolCall) {
	t.Helper()
	isChange := func(call toolCall) bool { return call.effect() != commands.EffectRead }
	i := slices.IndexFunc(calls, isChange)
	if i < 0 {
		return
	}
	change := calls[i]

	preview, stdout, err := server.run(t, line, func(ctx *commands.Context) { ctx.DryRun = true })
	if slices.ContainsFunc(preview, isChange) {
		t.Errorf("%q: --dry-run called %v", line, preview)
	}
	var shown struct {
		DryRun     bool                  `json:"dry_run"`
		Action     string                `json:"action"`
		Tool       string                `json:"tool"`
		ArgKeys    []string              `json:"argKeys"`
		Validation *mcp.ValidationResult `json:"validation"`
	}
	if jsonErr := json.Unmarshal([]byte(stdout), &shown); jsonErr != nil {
		t.Errorf("%q: dry run printed %q (err %v)", line, stdout, err)
		return
	}
	argKeys := make([]string, 0, len(change.Args))
	for key := range change.Args {
		argKeys = append(argKeys, key)
	}
	sort.Strings(argKeys)
	if !shown.DryRun || shown.Action == "" || shown.Tool != change.Tool || !slices.Equal(shown.ArgKeys, argKeys) {
		t.Errorf("%q: dry run previewed %+v, but the command calls %s with %v", line, shown, change.Tool, argKeys)
	}

	if change.effect() != commands.EffectDestructive {
		return
	}
	unconfirmed, _, err := server.run(t, line, func(*commands.Context) {})
	if err == nil || !strings.Contains(err.Error(), "without --force") || slices.ContainsFunc(unconfirmed, isChange) {
		t.Errorf("%q: destructive command ran unconfirmed (err %v)", line, err)
	}
}

func sortedNames(snap mcp.Snapshot) []string {
	names := make([]string, 0, len(snap))
	for name := range snap {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Every published tool has a known effect, so 'api call' never has to guess.
func TestEveryPublishedToolIsClassified(t *testing.T) {
	snap, err := mcp.LoadSnapshot("testdata/mcp-tools.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range sortedNames(snap) {
		service, _ := config.LookupService(name)
		if service.Server != snap[name].Server {
			t.Errorf("%s: snapshot is of %s, but the service is %s", name, snap[name].Server, service.Server)
		}
		if (len(snap[name].Tools) == 0) != (snap[name].Unavailable != "") {
			t.Errorf("%s: a service without tools must say why it is unavailable, and only then", name)
		}
		for _, tool := range snap[name].Tools {
			effect := commands.EffectOf(service, tool.Name, map[string]any{})
			if effect == commands.EffectUnknown {
				t.Errorf("%s/%s is not classified in toolEffects", name, tool.Name)
			}
			if removes.MatchString(tool.Name) && effect != commands.EffectDestructive {
				t.Errorf("%s/%s removes something but is not classified as destructive", name, tool.Name)
			}
		}
	}
}

// Values that cannot be empty are refused by the command line, before any
// request: `--etag "$ETAG"` with ETAG unset must not drop the guard.
func TestEmptyValuesAreNotIgnored(t *testing.T) {
	server := newContractServer(t)
	for _, line := range [][]string{
		{"sharepoint", "rm", "lib", "item", "--etag", ""},
		{"sharepoint", "rename", "lib", "item", "name", "--etag", ""},
		{"sharepoint", "label", "lib", "file", ""},
		{"sharepoint", "mkdir", "lib", "name", "--parent-id", ""},
		{"sharepoint", "ls", "lib", "--folder-id", ""},
		{"onedrive-remote", "rm", "item", ""},
		{"onedrive-remote", "mv", "item", "folder", ""},
		{"onedrive-remote", "label", "file", " "},
		{"sp-lists", "delete-list", "site", "list", "--etag", ""},
		{"sp-lists", "delete-item", "site", "list", "item", "--if-match", ""},
		{"sp-lists", "share-list", "list", "--to", "alice@contoso.com", "--site-url", ""},
		{"workiq", "delete", "/me/messages/1", "--etag", ""},
		{"workiq", "chat", "hi", "--file-url", ""},
		{"mail", "send", "alice@contoso.com", "--subject", "s", "--body", "b", "--bcc", ""},
		{"teams", "chats", "list", "--upn", ""},
		{"teams", "chats", "send", "chat", "see attached", "--url", ""},
		{"teams", "channels", "post", "team", "channel", "see attached", "--url", ""},
	} {
		calls, _, err := server.run(t, line, func(ctx *commands.Context) { ctx.Force = true })
		if err == nil || !strings.Contains(err.Error(), "must not be empty") || len(calls) != 0 {
			t.Errorf("%q: err = %v, calls = %v; want it refused", line, err, calls)
		}
	}
}

// Values that can be empty are sent, and leaving them all out is an error.
func TestEmptyValuesClearFields(t *testing.T) {
	server := newContractServer(t)
	for _, tt := range []struct {
		line []string
		arg  string
		want any
	}{
		{[]string{"calendar", "update", "event", "--body", ""}, "body", ""},
		{[]string{"mail", "update", "message", "--subject", ""}, "subject", ""},
		{[]string{"mail", "update", "message", "--categories", ""}, "categories", []any{}},
		{[]string{"mail", "update-draft", "message", "--cc", ""}, "cc", []any{}},
		{[]string{"teams", "channels", "update", "team", "channel", "--description", ""}, "description", ""},
	} {
		calls, _, err := server.run(t, tt.line, func(*commands.Context) {})
		if err != nil || len(calls) != 1 || fmt.Sprintf("%#v", calls[0].Args[tt.arg]) != fmt.Sprintf("%#v", tt.want) {
			t.Errorf("%q: err = %v, calls = %v; want %s sent as %#v", tt.line, err, calls, tt.arg, tt.want)
		}
		bare := tt.line[:len(tt.line)-2]
		if calls, _, err := server.run(t, bare, func(*commands.Context) {}); err == nil || !strings.Contains(err.Error(), "nothing to update") || len(calls) != 0 {
			t.Errorf("%q: err = %v, calls = %v; want nothing to update", bare, err, calls)
		}
	}
}

// An option given twice takes the last value, not a mix of both.
func TestLastValueWins(t *testing.T) {
	line := []string{"sp-lists", "update-item", "site", "list", "item", "--fields", `{"a":1}`, "--fields", `{"b":2}`}
	calls, _, err := newContractServer(t).run(t, line, func(*commands.Context) {})
	if err != nil || len(calls) != 1 || fmt.Sprint(calls[0].Args["fields"]) != "map[b:2]" {
		t.Errorf("err = %v, calls = %v; want only the last --fields", err, calls)
	}
}

// Where the server's default is not what the command says it does, the
// command states its choice.
func TestServerDefaultsAreStated(t *testing.T) {
	server := newContractServer(t)
	for _, tt := range []struct {
		line []string
		arg  string
		want any // nil when not sent
	}{
		{[]string{"teams", "channels", "add-member", "team", "channel", "user"}, "role", "member"},
		{[]string{"teams", "channels", "add-member", "team", "channel", "user", "--role", "owner"}, "role", "owner"},
		{[]string{"calendar", "create", "x", "--start", "s", "--end", "e"}, "isOnlineMeeting", nil},
		{[]string{"calendar", "create", "x", "--start", "s", "--end", "e", "--teams"}, "isOnlineMeeting", true},
		{[]string{"calendar", "create", "x", "--start", "s", "--end", "e", "--teams=false"}, "isOnlineMeeting", false},
		{[]string{"calendar", "create", "x", "--start", "s", "--end", "e", "--no-teams"}, "isOnlineMeeting", false},
		{[]string{"mail", "reply", "m", "text"}, "sendImmediately", true},
		{[]string{"mail", "reply", "m", "text", "--send=false"}, "sendImmediately", false},
		{[]string{"mail", "reply-thread", "m"}, "sendImmediately", false},
		{[]string{"mail", "reply-thread", "m", "text", "--send"}, "sendImmediately", true},
		{[]string{"mail", "reply-all-thread", "m"}, "sendImmediately", false},
		{[]string{"teams", "chats", "messages", "chat", "--max", "50"}, "top", float64(50)},
	} {
		calls, _, err := server.run(t, tt.line, func(*commands.Context) {})
		if err != nil || len(calls) != 1 || calls[0].Args[tt.arg] != tt.want {
			t.Errorf("%q: err = %v, calls = %v; want %s = %v", tt.line, err, calls, tt.arg, tt.want)
		}
	}
}
