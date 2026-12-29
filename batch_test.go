package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

func TestBatch(t *testing.T) {
	server := newContractServer(t)
	var out bytes.Buffer
	requests := 0
	token := func(context.Context) (string, error) { requests++; return "test", nil }
	ctx := &commands.Context{
		Ctx: t.Context(), Gateway: config.Gateway{ServersURL: server.url},
		Tokens: map[config.SignIn]mcp.TokenProvider{config.GatewaySignIn: token},
		Output: &output.Formatter{Writer: &out}, Force: true,
	}
	server.reply = func(tool string) string {
		if tool == "ListEvents" {
			return `{"events":[{"subject":"one\ntwo"}]}`
		}
		return ""
	}
	input := `{"args":["cal","list","--max=1"]}
{"args":["mail","delete","id"]}
not JSON
{"args":["calendar","list"]}
{"args":["teams","list","--user-id=x"]}
{"args":["teams","list"]}`
	err := runBatch(ctx, strings.NewReader(input))
	if err == nil || !strings.Contains(err.Error(), "3 of 6") {
		t.Fatalf("got %v, output: %s", err, &out)
	}
	if len(server.calls) != 3 || requests != 5 {
		t.Fatalf("want three reads and two handshakes, got %v (%d requests)", server.calls, requests)
	}
	if server.calls[0].Args["top"] != float64(1) || server.calls[1].Args["top"] != float64(20) || server.calls[2].Tool != "ListTeams" {
		t.Fatalf("unexpected calls: %v", server.calls)
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 6 {
		t.Fatalf("got %q", lines)
	}
	for i, line := range lines {
		var item batchResult
		if err := json.Unmarshal([]byte(line), &item); err != nil || item.Line != i+1 {
			t.Fatalf("bad line %q: %v", line, err)
		}
		wantError := i == 1 || i == 2 || i == 4
		if (item.Error != "") != wantError || (item.Result == nil) != wantError {
			t.Fatalf("unexpected result: %s", line)
		}
		if (i == 0 || i == 3) && !strings.Contains(string(item.Result), `"subject":"one\ntwo"`) {
			t.Fatalf("missing event: %s", line)
		}
	}
}

func TestBatchRejectsUnsupportedCommandsBeforeSignIn(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ctx := &commands.Context{Ctx: t.Context(), Tokens: map[config.SignIn]mcp.TokenProvider{
		config.GatewaySignIn: func(context.Context) (string, error) { t.Fatal("unexpected request"); return "", nil },
	}, Force: true, DryRun: true}
	for _, input := range []string{
		`{}`, `{"args":[]}`, `{"args":["me","get",null]}`, `{"args":["me","whoami"],"tenant":[]}`,
		`{"args":["mail","send","x","--subject=x","--body=x"]}`, `{"args":["mail","delete","x"]}`,
		`{"args":["odr","upload","no-such-file"]}`, `{"args":["api","call","teams","ListTeams"]}`,
		`{"args":["auth","logout"]}`, `{"args":["config","set","output","json"]}`, `{"args":["batch"]}`,
		`{"args":["copilot","chat"]}`, `{"args":["api","coverage","--write"]}`, `{"args":["workiq","download","x","--out=bad"]}`,
		`{"args":["teams","list","--help"]}`, `{"args":["--version"]}`, `{"args":["teams","list","--tenant-id=x"]}`,
		`{"args":["teams","list","--force"]}`, `{"args":["teams","list","--output=tsv"]}`,
	} {
		var out bytes.Buffer
		ctx.Output = &output.Formatter{Writer: &out}
		err := runBatch(ctx, strings.NewReader(input))
		var item batchResult
		if err == nil || json.Unmarshal(out.Bytes(), &item) != nil || item.Error == "" || strings.Contains(item.Error, "authentication required") {
			t.Errorf("%s: %s (%v)", input, &out, err)
		}
		if strings.Contains(input, "upload") && !strings.Contains(item.Error, "read-only") {
			t.Errorf("upload not rejected before preparation: %s", &out)
		}
	}
}

func TestBatchToolListMatchesStandalone(t *testing.T) {
	server := newContractServer(t)
	args := []string{"api", "tools", "calendar"}
	_, want, err := server.run(t, args, func(*commands.Context) {})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	ctx := &commands.Context{Ctx: t.Context(), Gateway: config.Gateway{ServersURL: server.url}, Tokens: map[config.SignIn]mcp.TokenProvider{config.GatewaySignIn: func(context.Context) (string, error) { return "test", nil }}, Output: &output.Formatter{Writer: &out}}
	if err := runBatch(ctx, strings.NewReader(`{"args":["api","tools","calendar"]}`)); err != nil {
		t.Fatal(err)
	}
	var got batchResult
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(want)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Result, compact.Bytes()) {
		t.Fatal("batch tool listing differs from standalone JSON")
	}
}

func TestBatchLineLimit(t *testing.T) {
	server := newContractServer(t)
	ctx := &commands.Context{
		Ctx: t.Context(), Gateway: config.Gateway{ServersURL: server.url},
		Tokens: map[config.SignIn]mcp.TokenProvider{config.GatewaySignIn: func(context.Context) (string, error) { return "test", nil }},
		Output: &output.Formatter{Writer: io.Discard},
	}
	const request = `{"args":["teams","list"]}`
	payload := request + strings.Repeat(" ", (1<<20)-1-len(request))
	for _, ending := range []string{"\n", "\r\n", ""} {
		if err := runBatch(ctx, strings.NewReader(payload+ending)); err != nil {
			t.Errorf("under limit, ending %q: %v", ending, err)
		}
	}
	// A lone CR at EOF is payload, not a CRLF terminator.
	for _, ending := range []string{" \n", " \r\n", " ", "\r"} {
		before := len(server.calls)
		err := runBatch(ctx, strings.NewReader(payload+ending))
		if err == nil || !strings.Contains(err.Error(), "read batch line 1") || len(server.calls) != before {
			t.Errorf("at limit, ending %q: got %v and %d calls", ending, err, len(server.calls)-before)
		}
	}
}

func TestBatchStopsOnOutputFailure(t *testing.T) {
	r, w := io.Pipe()
	r.Close()
	ctx := &commands.Context{Output: &output.Formatter{Writer: w}}
	if err := runBatch(ctx, strings.NewReader("{}\n{}\n")); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("write error: %v", err)
	}
}
