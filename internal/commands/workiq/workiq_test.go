package workiq

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
