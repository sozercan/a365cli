package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/output"
)

// These tests run command lines whose outcome is not simply a request and its
// result, which TestCommandsGolden records.

func tempFile(t *testing.T, size int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file.bin")
	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Command lines that make no sense are refused before any request.
func TestRefusedCommandLines(t *testing.T) {
	server := newContractServer(t)
	small, big := tempFile(t, 1), tempFile(t, 5<<20)
	addColumn := []string{"sp-lists", "add-column", "site", "list", "name", "choice"}
	for _, tt := range []struct {
		want string
		line []string
	}{
		{"--user-id is no longer supported", []string{"teams", "list", "--user-id", "u"}},
		{"pass a message", []string{"teams", "chats", "send", "c"}},
		{"pass a message", []string{"teams", "channels", "post", "t", "c"}},
		{"pass a message", []string{"teams", "dm", "u"}},
		{"only one of", []string{"teams", "chats", "send", "c", "--file", small, "--url", "u"}},
		{"applies only to --file", []string{"teams", "chats", "send", "c", "hi", "--name", "n"}},
		{"applies only to --file", []string{"teams", "chats", "send", "c", "--url", "u", "--name", "n"}},
		{"apply only to text", []string{"teams", "dm", "u", "--html", "--url", "u"}},
		{"apply only to text", []string{"teams", "dm", "u", "--importance", "urgent", "--file", small}},
		{"server limit", []string{"teams", "chats", "send", "c", "--file", big}},
		{"server limit", []string{"onedrive-remote", "upload", big}},
		{"server limit", []string{"sharepoint", "write", "lib", "name", "--file", big}},
		{"can't be used together", []string{"sharepoint", "write", "lib", "name", "--file", small, "--content", "x"}},
		{"can't be used together", []string{"sharepoint", "write", "lib", "name", "--file", small, "--content-base64", "eA=="}},
		{"can't be used together", []string{"sharepoint", "write", "lib", "name", "--content", "x", "--content-base64", "eA=="}},
		{"can't be used together", []string{"sharepoint", "libs", "--default", "--cursor", "c"}},
		{"pass <library-id> <item-id>", []string{"sharepoint", "get"}},
		{"pass <library-id> <item-id>", []string{"sharepoint", "get", "lib"}},
		{"not both", []string{"sharepoint", "get", "lib", "item", "--url", "u"}},
		{"pass a label ID", []string{"sharepoint", "label", "lib", "file"}},
		{"not both", []string{"sharepoint", "label", "lib", "file", "label", "--remove"}},
		{"pass either", []string{"onedrive-remote", "get"}},
		{"pass either", []string{"onedrive-remote", "get", "--url", "u", "--file-or-folder-id", "i"}},
		{"--new-name cannot be used", []string{"onedrive-remote", "mv", "item", "folder", "etag", "--new-name", "n"}},
		{"non-empty choices array", addColumn},
		{"non-empty choices array", append(addColumn[:6:6], "--column-settings", `{"choices":[]}`)},
		{"non-empty strings", append(addColumn[:6:6], "--column-settings", `{"choices":[""]}`)},
		{"unique choices", append(addColumn[:6:6], "--column-settings", `{"choices":["a","a"]}`)},
		{"must be a JSON object", append(addColumn[:6:6], "--column-settings", "null")},
		{"at least one property", []string{"sp-lists", "add-item", "site", "list", "{}"}},
		{"invalid JSON", []string{"sp-lists", "update-item", "site", "list", "item", "--fields", "nope"}},
		{"must be a JSON object", []string{"knowledge", "configure", "c", "type", "name", "about", "--config", "[]"}},
		{"nothing to update", []string{"admin", "set-license", "u"}},
		{"--pool requires --kind", []string{"w365", "start", "--pool", "p"}},
		{"must be positive", []string{"w365", "start", "--width=-1"}},
		{"not valid JSON", []string{"workiq", "create", "/me/messages", "{not json"}},
		{"not valid JSON", []string{"workiq", "update", "/me/messages/1", "nope"}},
		{"not valid JSON", []string{"workiq", "action", "/me/sendMail", "{"}},
		{"not valid JSON", []string{"workiq", "call", "/me/calendarView", "["}},
		{"between 1 and 20", []string{"workiq", "discover", "x", "--max", "0"}},
		{"between 1 and 20", []string{"workiq", "discover", "x", "--max", "21"}},
		{"needs --strategy copilot", []string{"workiq", "retrieve", "q", "--strategy", "grounding", "--source", "Dataverse"}},
		{"question required", []string{"workiq", "chat"}},
		{"question required", []string{"copilot", "chat"}},
	} {
		calls, _, err := server.run(t, tt.line, func(ctx *commands.Context) { ctx.Force = true })
		if err == nil || !strings.Contains(err.Error(), tt.want) || len(calls) != 0 {
			t.Errorf("%q: err = %v, calls = %v; want it refused: %s", tt.line, err, calls, tt.want)
		}
	}
}

// What a command makes of a response, beyond printing it.
func TestResponses(t *testing.T) {
	hits := func(more string) string {
		return `{"results":[{"hitsContainers":[{"hits":[{"resource":{"id":"m1"}}],"moreResultsAvailable":` + more + `}]}]}`
	}
	const answer = `{"answer":"See [1](https://example.com/doc)","conversationId":"conv-1","sensitivityLabel":{"displayName":"Confidential"}}`
	for name, tt := range map[string]struct {
		line    []string
		reply   string
		human   bool
		want    string // in the output
		without string // not in the output
		wantErr string
	}{
		"rows beyond --max":              {line: []string{"teams", "list", "--max", "1"}, reply: `{"teams":[{"id":"t1"},{"id":"t2"}]}`, want: `"more": true`, without: "t2"},
		"a failed tool":                  {line: []string{"teams", "list"}, reply: "Error: Error executing tool: upstream unavailable.\r\nCorrelationId: x\nCorrelationId: x", wantErr: "list teams: Error executing tool: upstream unavailable.\nCorrelationId: x"},
		"a search cut by --max":          {line: []string{"teams", "search", "x", "--max", "1"}, reply: hits("true"), want: `"more": true`},
		"a search that found everything": {line: []string{"teams", "search", "x", "--max", "1"}, reply: hits("false"), want: `"m1"`, without: `"more"`},
		"a search without matches":       {line: []string{"teams", "search", "x"}, reply: `{"results":[{"hitsContainers":[{"total":0}]}]}`, want: `"results": []`},
		"another kind of response":       {line: []string{"teams", "search", "x"}, reply: `{"message":"ok"}`, want: `"message": "ok"`},
		"a page that repeats":            {line: []string{"mail", "search", "budget", "--max", "3"}, reply: `{"value":[{"id":"m"}],"@odata.nextLink":"next"}`, wantErr: "does not end"},
		"a query with its own $top":      {line: []string{"mail", "search", "?$top=1", "--max", "3"}, reply: `{"value":[{"id":"m"}],"@odata.nextLink":"next"}`, want: `"nextLink": "next"`},
		"a sent reply":                   {line: []string{"mail", "reply", "m", "x"}, human: true, want: "Reply sent\n", without: "message:"},
		"a drafted reply":                {line: []string{"mail", "reply", "m", "x", "--no-send"}, reply: `{"id":"draft-1"}`, human: true, want: "draft-1"},
		"a copy's token":                 {line: []string{"onedrive-remote", "cp", "i", "f"}, reply: `{"operationToken":"op-1"}`, human: true, want: "op-1"},
		"a session's ID":                 {line: []string{"w365", "start"}, reply: `{"sessionId":"s-1"}`, human: true, want: "s-1"},
		"a nested payload":               {line: []string{"workiq", "retrieve", "q"}, reply: `{"application/vnd.ms-workiq.retrieval":{"resultCount":1}}`, want: `"resultCount": 1`, without: "vnd"},
		"an answer, for people":          {line: []string{"workiq", "chat", "q"}, reply: answer, human: true, want: "See [1](https://example.com/doc)\n", without: "conv-1"},
		"an answer, as JSON":             {line: []string{"workiq", "chat", "q"}, reply: answer, want: `"conversationId": "conv-1"`},
		"sources beyond the index":       {line: []string{"workiq", "retrieve", "q", "--source", "Email,GraphConnectors"}, want: "ok"},
	} {
		t.Run(name, func(t *testing.T) {
			server := newContractServer(t)
			server.reply = func(string) string { return tt.reply }
			_, out, err := server.run(t, tt.line, func(ctx *commands.Context) {
				if tt.human {
					ctx.Output.Format = output.FormatHuman
				}
			})
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) || out != "" {
					t.Fatalf("err = %v, output %q; want %q and no output", err, out, tt.wantErr)
				}
				return
			}
			if err != nil || !strings.Contains(out, tt.want) || tt.without != "" && strings.Contains(out, tt.without) {
				t.Errorf("err = %v, output:\n%s\nwant %q and not %q", err, out, tt.want, tt.without)
			}
		})
	}
}

// A response without content must leave an existing file untouched; an
// explicitly empty blob is still a valid (empty) file.
func TestDownloadOverwritesOnlyWithContent(t *testing.T) {
	server := newContractServer(t)
	saved := toolReplies["fetch_blob"]
	t.Cleanup(func() { toolReplies["fetch_blob"] = saved })
	for reply, want := range map[string]string{
		`{"statusCode":200}`:                       "original",
		`{"statusCode":200,"base64Content":42}`:    "original",
		`{"statusCode":200,"base64Content":"%%%"}`: "original",
		`{"base64Content":"aGVsbG8="}`:             "hello",
		`{"base64Content":""}`:                     "",
	} {
		path := filepath.Join(t.TempDir(), "out")
		if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
			t.Fatal(err)
		}
		toolReplies["fetch_blob"] = reply
		_, out, err := server.run(t, []string{"workiq", "download", "/content", "--out", path}, func(*commands.Context) {})
		if got, _ := os.ReadFile(path); string(got) != want || (err != nil) != (want == "original") {
			t.Errorf("%s: file = %q, err = %v; want %q", reply, got, err, want)
		}
		if strings.Contains(out, "aGVsbG8=") {
			t.Errorf("%s: printed the content as well: %s", reply, out)
		}
	}
}

// An agent is resolved before it is asked, and only if it can be.
func TestAgentsAreResolved(t *testing.T) {
	server := newContractServer(t)
	calls, _, err := server.run(t, []string{"copilot", "chat", "hi", "--agent", "agent", "--no-web-search"}, func(*commands.Context) {})
	if err != nil || len(calls) != 2 || calls[1].Args["agentId"] != "agent-id" || calls[1].Args["enableWebSearch"] != false {
		t.Errorf("err = %v, calls = %v; want agent-id asked", err, calls)
	}
	for _, service := range []string{"copilot", "workiq"} {
		calls, _, err := server.run(t, []string{service, "chat", "hi", "--agent", "nobody"}, func(*commands.Context) {})
		if err == nil || !strings.Contains(err.Error(), `unknown agent "nobody"`) || len(calls) != 1 {
			t.Errorf("%s: err = %v, calls = %v; want an unknown agent", service, err, calls)
		}
	}
}

// Completion offers every command, in each shell.
func TestCompletionCoversEveryCommand(t *testing.T) {
	server := newContractServer(t)
	for _, shell := range []string{"bash", "zsh", "fish"} {
		_, script, err := server.run(t, []string{"completion", shell}, func(*commands.Context) {})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"teams chats", "update-message", "onedrive-remote", "copilot-readiness", "dry-run", "fish"} {
			if !strings.Contains(script, want) {
				t.Errorf("%s completion lacks %q", shell, want)
			}
		}
		// An argument that can be any text has nothing to offer.
		if strings.Contains(script, "teams get'") || strings.Contains(script, "sharepoint mkdir'") {
			t.Errorf("%s completion offers values for free text", shell)
		}
	}
}

// Options, their values, and arguments are not taken for part of the command.
func TestBashCompletion(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	_, script, err := newContractServer(t).run(t, []string{"completion", "bash"}, func(*commands.Context) {})
	if err != nil {
		t.Fatal(err)
	}
	for typed, want := range map[string]string{
		"tea":                            "teams",
		"teams ch":                       "channels chats",
		"--output json teams ch":         "channels chats",
		"-o json --verbose teams ch":     "channels chats",
		"teams --tenant-id x chats del":  "delete delete-message",
		"cal acc":                        "accept",
		"odr mo":                         "move",
		"completion f":                   "fish",
		"teams chats get 19:abc --dry":   "--dry-run",
		"teams chats create group --dry": "--dry-run",
	} {
		complete := script + "\nCOMP_WORDS=(a365 " + typed + "); COMP_CWORD=$((${#COMP_WORDS[@]}-1)); _a365_complete; echo \"${COMPREPLY[*]}\""
		out, err := exec.CommandContext(t.Context(), bash, "--norc", "-c", complete).CombinedOutput()
		if got := strings.TrimSpace(string(out)); err != nil || got != want {
			t.Errorf("a365 %s<TAB>: %q, %v; want %q", typed, got, err, want)
		}
	}
}

// The API explorer's raw calls bypass the commands, but not their guards.
func TestAPICallGuards(t *testing.T) {
	server := newContractServer(t)
	call := func(args ...string) []string { return append([]string{"api", "call"}, args...) }
	for _, line := range [][]string{
		call("mail", "DeleteMessage"),
		call("calendar", "CancelEvent", `{"eventId":"1"}`),
		call("admin", "mcp_Admin365_LicenseMgmtTools", `{"userId":"u","addLicenses":[],"removeLicenses":["sku"]}`),
		call("sharepoint", "setSensitivityLabelOnFile", `{"documentLibraryId":"d","fileId":"f","sensitivityLabelId":""}`),
		call("mcp_JiraServer", "getIssue"), // a tool a365 has no command for may do anything
	} {
		calls, _, err := server.run(t, line, func(*commands.Context) {})
		if err == nil || !strings.Contains(err.Error(), "without --force") || len(calls) != 0 {
			t.Errorf("%q: err = %v, calls = %v; want a --force refusal", line, err, calls)
		}
	}
	for _, line := range [][]string{
		call("mail", "GetMessage", `{"id":"m"}`),
		call("admin", "mcp_Admin365_LicenseMgmtTools", `{"userId":"u","addLicenses":[{"skuId":"sku"}]}`),
	} {
		if calls, _, err := server.run(t, line, func(*commands.Context) {}); err != nil || len(calls) != 1 {
			t.Errorf("%q: err = %v, calls = %v; want one call", line, err, calls)
		}
	}
	// A dry run never calls the tool, not even one that only reads, and fails
	// if the server would not accept the call.
	for tool, wantValid := range map[string]bool{"DeleteMessage": true, "GetMessage": true, "NoSuchTool": false} {
		calls, out, err := server.run(t, call("mail", tool, `{"id":"m"}`), func(ctx *commands.Context) { ctx.DryRun = true })
		var preview struct {
			DryRun bool `json:"dry_run"`
		}
		if jsonErr := json.Unmarshal([]byte(out), &preview); jsonErr != nil || !preview.DryRun || len(calls) != 0 || (err == nil) != wantValid {
			t.Errorf("dry run of %s: err = %v, calls = %v, output %s", tool, err, calls, out)
		}
	}
}
