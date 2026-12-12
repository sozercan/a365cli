package workiq

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/output"
	"github.com/sozercan/a365cli/internal/testutil"
)

// Write commands must validate against the schemas Work IQ publishes.
func TestWorkIQWriteCommandsDryRunMatchServerSchemas(t *testing.T) {
	tests := []struct {
		name string
		tool string
		cmd  interface{ Run(*commands.Context) error }
	}{
		{"create", "create_entity", &CreateCmd{ParentPath: "/me/messages", Body: `{"subject":"Draft"}`}},
		{"update", "update_entity", &UpdateCmd{Path: "/me/messages/1", Body: `{"isRead":true}`, ETag: `W/"1"`}},
		{"delete", "delete_entity", &DeleteCmd{Path: "/me/messages/1", ETag: `W/"1"`}},
		{"action without body", "do_action", &ActionCmd{Path: "/me/messages/1/move"}},
		{"action with body", "do_action", &ActionCmd{Path: "/me/sendMail", Body: `{"message":{"subject":"x"}}`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, buf := testutil.SetupTestServerWithSchemas(t, nil, testutil.SnapshotSchemas(t, "workiq", tt.tool))
			ctx.DryRun = true
			if err := tt.cmd.Run(ctx); err != nil {
				t.Fatalf("Run() error: %v\n%s", err, buf.String())
			}
			var result map[string]any
			if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
				t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
			}
			if val, ok := result["validation"].(map[string]any); !ok || val["valid"] != true {
				t.Errorf("validation = %v, want valid against %s", result["validation"], tt.tool)
			}
		})
	}
}

func TestWorkIQRejectsInvalidJSONBody(t *testing.T) {
	ctx, _ := testutil.SetupTestServer(t, nil)
	for _, cmd := range []interface{ Run(*commands.Context) error }{
		&CreateCmd{ParentPath: "/me/messages", Body: "{not json"},
		&UpdateCmd{Path: "/me/messages/1", Body: "nope"},
		&ActionCmd{Path: "/me/sendMail", Body: "{"},
		&CallCmd{Path: "/me/calendarView", Body: "["},
	} {
		if err := cmd.Run(ctx); err == nil || !strings.Contains(err.Error(), "not valid JSON") {
			t.Errorf("%T: err = %v, want invalid JSON error", cmd, err)
		}
	}
}

func TestWorkIQDeleteRequiresConfirmation(t *testing.T) {
	ctx, _ := testutil.SetupTestServer(t, nil)
	ctx.NoInput = true
	err := (&DeleteCmd{Path: "/me/messages/1"}).Run(ctx)
	if err == nil || !strings.Contains(err.Error(), "without --force") {
		t.Fatalf("err = %v, want a --force error", err)
	}
}

// retrieve's payload is nested under a media-type key; the command unwraps it.
func TestRetrieveUnwrapsPayload(t *testing.T) {
	ctx, buf := testutil.SetupTestServer(t, map[string]string{
		"retrieve": `{"application/vnd.ms-workiq.retrieval":{"resultCount":1,"results":[{"id":"r1"}]}}`,
	})
	if err := (&RetrieveCmd{Query: "launch risks"}).Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	if result["resultCount"] != float64(1) {
		t.Errorf("output = %v, want the unwrapped retrieval payload", result)
	}
}

func TestDownloadWritesDecodedFile(t *testing.T) {
	ctx, buf := testutil.SetupTestServer(t, map[string]string{
		"fetch_blob": `{"statusCode":200,"contentType":"text/plain","base64Content":"aGVsbG8="}`,
	})
	out := filepath.Join(t.TempDir(), "file.txt")
	if err := (&DownloadCmd{Path: "/me/drive/items/1/content", Out: out}).Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	got, err := os.ReadFile(out)
	if err != nil || string(got) != "hello" {
		t.Fatalf("file = %q, %v; want hello", got, err)
	}
	if strings.Contains(buf.String(), "aGVsbG8=") {
		t.Errorf("output still contains base64 content: %s", buf.String())
	}
}

// A response without content must leave an existing file untouched; an
// explicitly empty blob is still a valid (empty) file.
func TestDownloadPreservesFileOnMalformedResponse(t *testing.T) {
	out := filepath.Join(t.TempDir(), "keep.txt")
	if err := os.WriteFile(out, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, resp := range []string{`{"statusCode":200}`, `{"statusCode":200,"base64Content":42}`, `{"statusCode":200,"base64Content":"%%%"}`} {
		ctx, _ := testutil.SetupTestServer(t, map[string]string{"fetch_blob": resp})
		if err := (&DownloadCmd{Path: "/me/drive/items/1/content", Out: out}).Run(ctx); err == nil {
			t.Errorf("response %s: expected an error", resp)
		}
		if got, _ := os.ReadFile(out); string(got) != "original" {
			t.Fatalf("response %s overwrote the file with %q", resp, got)
		}
	}

	ctx, _ := testutil.SetupTestServer(t, map[string]string{"fetch_blob": `{"statusCode":200,"base64Content":""}`})
	if err := (&DownloadCmd{Path: "/me/drive/items/1/content", Out: out}).Run(ctx); err != nil {
		t.Fatalf("empty blob: %v", err)
	}
	if got, _ := os.ReadFile(out); len(got) != 0 {
		t.Errorf("empty blob wrote %q", got)
	}
}

func TestRetrieveArgsEnforceServerConstraints(t *testing.T) {
	args, err := retrieveArgs(RetrieveCmd{Query: "q", Sources: []string{"Email", "GraphConnectors"}})
	if err != nil {
		t.Fatalf("retrieveArgs: %v", err)
	}
	if args["strategy"] != "copilot" {
		t.Errorf("strategy = %v, want copilot chosen for GraphConnectors", args["strategy"])
	}
	if args, _ := retrieveArgs(RetrieveCmd{Query: "q", Sources: []string{"Email"}}); args["strategy"] != nil {
		t.Errorf("strategy = %v, want the server default for index-only sources", args["strategy"])
	}
	for name, c := range map[string]RetrieveCmd{
		"grounding with Dataverse":  {Query: "q", Strategy: "grounding", Sources: []string{"Dataverse"}},
		"sources with custom agent": {Query: "q", Agent: "T_custom", Sources: []string{"Email"}},
	} {
		if _, err := retrieveArgs(c); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if _, err := retrieveArgs(RetrieveCmd{Query: "q", Agent: defaultAgentID, Sources: []string{"Email"}}); err != nil {
		t.Errorf("default agent with sources: %v", err)
	}
}

func TestDiscoverRejectsOutOfRangeMax(t *testing.T) {
	ctx, _ := testutil.SetupTestServer(t, nil)
	for _, max := range []int{0, -1, 21} {
		if err := (&DiscoverCmd{Intent: "x", Max: max}).Run(ctx); err == nil || !strings.Contains(err.Error(), "between 1 and 20") {
			t.Errorf("--max %d: err = %v, want a range error", max, err)
		}
	}
}

// The human view of chat shows only the answer; JSON keeps the full payload,
// conversation ID included, for scripts that continue the conversation.
func TestChatPrintsAnswerOnly(t *testing.T) {
	resp := `{"answer":"See [1](https://example.com/doc#ab12)","conversationId":"conv-1",` +
		`"sensitivityLabel":{"displayName":"Confidential"},` +
		`"application/vnd.ms-workiq.reference":{"ab12":{"targetLink":"https://example.com/doc"}}}`

	ctx, buf := testutil.SetupTestServer(t, map[string]string{"ask": resp})
	ctx.Output.Format = output.FormatHuman
	if err := (&ChatCmd{Message: "what changed?"}).Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if got, want := buf.String(), "Copilot: See [1](https://example.com/doc#ab12)\n"; got != want {
		t.Errorf("human output = %q, want %q", got, want)
	}

	ctx, buf = testutil.SetupTestServer(t, map[string]string{"ask": resp})
	if err := (&ChatCmd{Message: "what changed?"}).Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	if result["conversationId"] != "conv-1" || result["sensitivityLabel"] == nil {
		t.Errorf("JSON output = %v, want the full payload", result)
	}
}

func TestChatRequiresMessageWithoutPrompt(t *testing.T) {
	ctx, _ := testutil.SetupTestServer(t, nil)
	ctx.NoInput = true
	if err := (&ChatCmd{}).Run(ctx); err == nil || !strings.Contains(err.Error(), "question required") {
		t.Fatalf("err = %v, want a question-required error", err)
	}
}

func TestMatchAgent(t *testing.T) {
	rows := []map[string]any{
		{"agentId": "bizchat-as-gpt-scenario", "name": "Microsoft Copilot"},
		{"agentId": "P_1.declarativeAgent", "name": "Writing Coach"},
		{"agentId": "P_2.declarativeAgent", "name": "Idea Coach"},
		{"agentId": "T_3.declarativeAgent", "name": "ExpenseGo "},
	}
	for query, want := range map[string]string{
		"P_2.declarativeAgent": "P_2.declarativeAgent",
		"writing coach":        "P_1.declarativeAgent",
		"expensego":            "T_3.declarativeAgent",
		"Idea":                 "P_2.declarativeAgent",
	} {
		if got, err := matchAgent(rows, query); err != nil || got != want {
			t.Errorf("matchAgent(%q) = %q, %v; want %q", query, got, err, want)
		}
	}
	if _, err := matchAgent(rows, "Researcher"); err == nil || !strings.Contains(err.Error(), "Writing Coach") {
		t.Errorf("unknown agent: err = %v, want the available names", err)
	}
	rows = append(rows, map[string]any{"agentId": "P_4.declarativeAgent", "name": "Writing Coach"})
	if _, err := matchAgent(rows, "Writing Coach"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("duplicate name: err = %v, want an ambiguity error", err)
	}
}

func TestLocalTimeZoneFromTZ(t *testing.T) {
	t.Setenv("TZ", "America/Los_Angeles")
	if got := localTimeZone(); got != "America/Los_Angeles" {
		t.Errorf("localTimeZone() = %q, want America/Los_Angeles", got)
	}
	t.Setenv("TZ", "PST8PDT,M3.2.0,M11.1.0")
	if got := localTimeZone(); got != "" {
		t.Errorf("localTimeZone() = %q for a POSIX rule, want empty (server defaults to UTC)", got)
	}
}

// A 5xx from Work IQ is retried once.
func TestChatRetriesServerError(t *testing.T) {
	ctx, buf := testutil.SetupTestServer(t, nil)
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
		}
		json.NewDecoder(r.Body).Decode(&req) //nolint:errcheck
		var result any = map[string]any{"protocolVersion": "2024-11-05", "serverInfo": map[string]any{"name": "test", "version": "1"}}
		if req.Method == "tools/call" {
			if calls++; calls == 1 {
				http.Error(w, `{"error":{"message":"Unable to read response from downstream server."}}`, http.StatusInternalServerError)
				return
			}
			result = map[string]any{"content": []map[string]any{{"type": "text", "text": `{"answer":"hi","conversationId":"c1"}`}}}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: message\ndata: %s\n\n", testutil.MustJSON(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}))
	}))
	t.Cleanup(server.Close)
	t.Setenv("A365_WORKIQ_ENDPOINT", server.URL+"/")
	chatRetryDelay = 0
	t.Cleanup(func() { chatRetryDelay = time.Second })

	if err := (&ChatCmd{Message: "hello"}).Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if calls != 2 || !strings.Contains(buf.String(), `"answer": "hi"`) {
		t.Errorf("calls = %d, output = %s; want one retry and the answer", calls, buf.String())
	}
}
