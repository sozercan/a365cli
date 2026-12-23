package commands

import (
	"bytes"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

// One transient failure is asked again; others, and a second one, are reported.
func TestChatRetries(t *testing.T) {
	timeout := func(id string) object {
		return text("Error: Error executing tool: Outgoing HTTP request timed-out.\r\nCorrelationId: "+id, "CorrelationId: "+id)
	}
	copilot := func() interface{ Run(*Context) error } { return &CopilotChatCmd{Message: "hi"} }
	workIQ := func() interface{ Run(*Context) error } { return &WorkIQChatCmd{Message: "hi"} }
	for name, tt := range map[string]struct {
		command   func() interface{ Run(*Context) error }
		replies   []any
		wantCalls int
		want      string // in the output, or in the error if it starts with "copilot chat:"
	}{
		"Copilot timeout":          {copilot, []any{timeout("1"), text(`{"message":"recovered"}`)}, 2, "recovered"},
		"Copilot timeout in JSON":  {copilot, []any{text(`{"message":"Error executing tool: timeout"}`), text(`{"message":"recovered"}`)}, 2, "recovered"},
		"Copilot timeout, twice":   {copilot, []any{timeout("1"), timeout("2")}, 2, "copilot chat: Error executing tool: Outgoing HTTP request timed-out.\nCorrelationId: 2"},
		"Copilot, another failure": {copilot, []any{text("Error executing tool: upstream unavailable.")}, 1, "copilot chat: Error executing tool: upstream unavailable."},
		"Work IQ server error":     {workIQ, []any{http.StatusInternalServerError, text(`{"answer":"recovered"}`)}, 2, "recovered"},
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			ctx, out := mockServer(t, func(request) any { calls++; return tt.replies[min(calls, len(tt.replies))-1] })
			err := tt.command().Run(ctx)
			got := out.String()
			if strings.HasPrefix(tt.want, "copilot chat:") {
				got = fmt.Sprint(err)
			} else if err != nil {
				t.Error(err)
			}
			if calls != tt.wantCalls || !strings.Contains(got, tt.want) {
				t.Errorf("%d calls, %q; want %d and %q", calls, got, tt.wantCalls, tt.want)
			}
		})
	}
}

func testAssistant() assistant {
	return assistant{
		ask:         Operation{Service: config.Copilot, Tool: "copilot_chat", Summary: "copilot chat", Args: object{"enableWebSearch": true}},
		questionArg: "message",
		isTransient: isToolTimeout,
		parse:       parseCopilotReply,
	}
}

func TestChatLoopContinuesTheConversation(t *testing.T) {
	var asked []object
	ctx, out := mockServer(t, func(r request) any {
		asked = append(asked, r.Params.Args)
		return text(fmt.Sprintf(`{"id":"conv-1","messages":[{"text":"question"},{"text":"answer %d"}],"turnCount":1}`, len(asked)))
	})
	ctx.Output.Format = output.FormatHuman
	var prompt bytes.Buffer
	if err := ctx.chatLoop(strings.NewReader("first\n\nsecond\nquit\nunasked\n"), &prompt, testAssistant(), ""); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 2 || asked[0]["conversationId"] != nil || asked[1]["conversationId"] != "conv-1" || asked[1]["message"] != "second" || asked[1]["enableWebSearch"] != true {
		t.Errorf("asked %v, want two questions of one conversation", asked)
	}
	if got, want := out.String(), "Copilot: answer 1\nCopilot: answer 2\n"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

// A failed turn is shown, and is the outcome if the input ends with it.
func TestChatLoopReportsFailures(t *testing.T) {
	for input, wantErr := range map[string]bool{"first": true, "first\n": false} {
		ctx, _ := mockServer(t, func(request) any { return &mcp.RPCError{Code: -32000, Message: "unavailable"} })
		var prompt bytes.Buffer
		err := ctx.chatLoop(strings.NewReader(input), &prompt, testAssistant(), "")
		if (err != nil) != wantErr || !strings.Contains(prompt.String(), "Error: MCP error -32000: unavailable") {
			t.Errorf("%q: err = %v, prompt = %q", input, err, prompt.String())
		}
	}
}

func TestPrintReply(t *testing.T) {
	data := object{"message": "Hi", "conversationId": "conv-1", "references": []any{"doc-1"}}
	for _, tt := range []struct {
		format  output.Format
		noInput bool
		want    string
	}{
		{output.FormatHuman, false, "Copilot: Hi\n\nreferences:  doc-1\n"},
		{output.FormatPlain, false, "Copilot: Hi\n\nreferences:  doc-1\n"},
		{output.FormatHuman, true, "Hi\n\nreferences:  doc-1\n"},
	} {
		var out bytes.Buffer
		ctx := &Context{NoInput: tt.noInput, Output: &output.Formatter{Format: tt.format, Writer: &out}}
		if err := ctx.printReply(data, parseCopilotReply(data)); err != nil || out.String() != tt.want {
			t.Errorf("%+v: %q, %v", tt, out.String(), err)
		}
	}
}

func TestParseCopilotReply(t *testing.T) {
	for name, tt := range map[string]struct {
		data         object
		text, convID string
		extra        []string
	}{
		"answer": {
			data: object{"message": "Hi", "conversationId": "conv-1", "references": []any{"doc"}},
			text: "Hi", convID: "conv-1", extra: []string{"references"},
		},
		"conversation": {
			data: object{"id": "conv-1", "messages": []any{object{"text": "hello"}, object{"text": "Hi"}}, "attributions": []any{}},
			text: "Hi", convID: "conv-1",
		},
		// An email in the references has a conversation of its own.
		"reference with a conversation ID": {
			data: object{"message": "Hi", "references": []any{object{"conversationId": "AAQkMail"}}},
			text: "Hi", extra: []string{"references"},
		},
	} {
		got := parseCopilotReply(tt.data)
		if got.text != tt.text || got.conversationID != tt.convID || !slices.Equal(slices.Sorted(maps.Keys(got.extra)), tt.extra) {
			t.Errorf("%s: %+v, want text %q, conversation %q, extra %v", name, got, tt.text, tt.convID, tt.extra)
		}
	}
}

func TestLocalTimeZone(t *testing.T) {
	for tz, want := range map[string]NonEmpty{"America/Los_Angeles": "America/Los_Angeles", ":UTC": "UTC", "PST8PDT,M3.2.0,M11.1.0": "", "/etc/localtime": "", "Local": ""} {
		t.Setenv("TZ", tz)
		if got := localTimeZone(); got != want {
			t.Errorf("TZ=%s: %q, want %q", tz, got, want)
		}
	}
}
