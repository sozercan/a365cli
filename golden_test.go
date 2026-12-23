package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/kong"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/output"
)

var update = flag.Bool("update", false, "rewrite testdata/commands.golden")

// TestMain fixes the zone that dates are shown in, before anything reads it.
func TestMain(m *testing.M) {
	time.Local = time.UTC
	os.Exit(m.Run())
}

// listTools are answered with rows, so that a command's columns are recorded.
var listTools = regexp.MustCompile(`^(List|Query|SearchMessagesQ|GetMultiple|GetDirect)`)

const listReply = `{"value":[{"id":"1","displayName":"name","description":"about","title":"title","subject":"subject",` +
	`"email":"alice@contoso.com","mail":"alice@contoso.com","jobTitle":"job","roles":["owner"],"chatType":"group","membershipType":"standard",` +
	`"from":{"displayName":"Alice","emailAddress":{"name":"Alice"}},"organizer":{"emailAddress":{"name":"Bob"}},"body":{"content":"<p>hello</p>"},` +
	`"isRead":false,"isAllDay":true,"start":{"dateTime":"2020-01-15T00:00:00"},"percentComplete":50,"priority":1,` +
	`"createdDateTime":"2020-01-15T12:00:00Z","receivedDateTime":"2020-01-15T12:00:00Z","lastUpdatedDateTime":"2020-01-15T12:00:00Z"}]}`

// apiLines are command lines for the API explorer, which is hidden.
var apiLines = [][]string{
	{"api", "servers"},
	{"api", "tools", "w365", "mcp_W365ComputerUse_EndSession"},
	{"api", "call", "teams", "GetTeam", `{"teamId":"x"}`},
	{"api", "call", "teams", "DeleteChat", `{"chatId":"x"}`},
	{"api", "call", "teams", "Unheard"},
	{"api", "call", "nowhere", "Tool"},
}

// TestCommandsGolden records what every command sends and prints: the request,
// the result in each format, the dry run, and the confirmation it asks for. Run
// it with -update and review the diff when a command is meant to change.
func TestCommandsGolden(t *testing.T) {
	server := newContractServer(t)
	server.reply = func(tool string) string {
		if listTools.MatchString(tool) {
			return listReply
		}
		return ""
	}
	t.Setenv("TZ", "UTC") // which commands send
	var golden bytes.Buffer
	record := func(line []string) {
		record(t, server, &golden, line)
	}
	var walk func(node *kong.Node, path string)
	walk = func(node *kong.Node, path string) {
		for _, child := range node.Children {
			if !child.Hidden && !localCommands[child.Name] {
				walk(child, strings.TrimSpace(path+" "+child.Name))
			}
		}
		if len(node.Children) == 0 {
			for _, line := range commandLines(t, node, path) {
				record(line)
			}
		}
	}
	walk(parse(t).Model.Node, "")
	for _, line := range apiLines {
		record(line)
	}

	const path = "testdata/commands.golden"
	if *update {
		if err := os.WriteFile(path, golden.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got, recorded := strings.Split(golden.String(), "\n$ "), strings.Split(string(want), "\n$ ")
	for i := range max(len(got), len(recorded)) {
		if i >= len(got) || i >= len(recorded) || got[i] != recorded[i] {
			t.Fatalf("commands changed; review with -update.\ngot:\n%s\nwant:\n%s", at(got, i), at(recorded, i))
		}
	}
}

func at(blocks []string, i int) string {
	if i < len(blocks) {
		return blocks[i]
	}
	return "(nothing)"
}

func record(t *testing.T, server *contractServer, golden *bytes.Buffer, line []string) {
	t.Helper()
	normal := strings.NewReplacer(server.url, "{server}")
	for _, arg := range line {
		if strings.HasSuffix(arg, "/file.txt") {
			normal = strings.NewReplacer(server.url, "{server}", arg, sampleFile)
		}
	}
	show := func(mark, text string) {
		if text = strings.TrimSpace(normal.Replace(text)); text != "" {
			fmt.Fprintf(golden, "%s %s\n", mark, strings.ReplaceAll(text, "\n", "\n"+mark+" "))
		}
	}
	run := func(format output.Format, configure func(*commands.Context)) ([]toolCall, string) {
		calls, stdout, err := server.run(t, line, func(ctx *commands.Context) {
			ctx.Output.Format = format
			configure(ctx)
		})
		var compact bytes.Buffer
		if json.Compact(&compact, []byte(stdout)) == nil {
			stdout = compact.String()
		}
		if err != nil {
			stdout = strings.TrimSpace(stdout) + "\nerror: " + err.Error()
		}
		return calls, stdout
	}
	force := func(ctx *commands.Context) { ctx.Force = true }
	dry := func(ctx *commands.Context) { ctx.DryRun = true }

	show("$", fmt.Sprintf("%q", line))
	calls, result := run(output.FormatJSON, force)
	for _, call := range calls {
		args, err := json.Marshal(call.Args)
		if err != nil {
			t.Fatal(err)
		}
		show(">", fmt.Sprintf("%s/%s %s", call.Service.Name, call.Tool, args))
	}
	show("json:", result)
	if len(calls) == 0 {
		return
	}
	_, result = run(output.FormatHuman, force)
	show("table:", result)
	_, plain := run(output.FormatPlain, force)
	if plain != result {
		show("tsv:", plain)
	}
	if slices.ContainsFunc(calls, func(call toolCall) bool { return call.effect() != commands.EffectRead }) {
		_, preview := run(output.FormatJSON, dry)
		show("dry-run json:", preview)
		_, preview = run(output.FormatHuman, dry)
		show("dry-run:", strings.ReplaceAll(preview, "\n\n", "\n"))
		if _, unconfirmed := run(output.FormatHuman, func(*commands.Context) {}); unconfirmed != result {
			show("unconfirmed:", unconfirmed)
		}
	}
}
