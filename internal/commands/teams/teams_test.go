package teams

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
	"github.com/sozercan/a365cli/internal/testutil"
)

// setupTestServer creates a mock MCP server and returns a wired commands.Context,
// the output buffer, and a cleanup function. toolResponses maps MCP tool names
// to the JSON strings the mock should return in Content[0].Text.
func setupTestServer(t *testing.T, toolResponses map[string]string) (*commands.Context, *bytes.Buffer, func()) {
	return setupTestServerWithSchemas(t, toolResponses, nil)
}

type recordedToolCall struct {
	Name      string
	Arguments map[string]any
}

// setupTestServerWithSchemas creates a mock MCP server that also responds to
// tools/list requests with the provided tool schemas.
func setupTestServerWithSchemas(t *testing.T, toolResponses map[string]string, toolSchemas []mcp.ToolInfo) (*commands.Context, *bytes.Buffer, func()) {
	t.Helper()
	return setupTestServerWithRecorder(t, toolResponses, toolSchemas, nil)
}

func setupTestServerWithRecorder(t *testing.T, toolResponses map[string]string, toolSchemas []mcp.ToolInfo, calls chan<- recordedToolCall) (*commands.Context, *bytes.Buffer, func()) {
	t.Helper()
	return setupMockServer(t, mockServerConfig{toolResponses: toolResponses, toolSchemas: toolSchemas, calls: calls})
}

// setupStrictTestServer creates a mock MCP server that, like the real Teams
// server, rejects tools/call arguments a tool does not declare. toolParams
// maps tool names to their accepted argument names; an empty slice means the
// tool takes no arguments.
func setupStrictTestServer(t *testing.T, toolResponses map[string]string, toolParams map[string][]string) (*commands.Context, *bytes.Buffer, func()) {
	t.Helper()
	return setupMockServer(t, mockServerConfig{toolResponses: toolResponses, toolParams: toolParams})
}

type mockServerConfig struct {
	toolResponses map[string]string
	toolSchemas   []mcp.ToolInfo
	calls         chan<- recordedToolCall
	// toolParams, when set for a tool, lists the only argument names the
	// mock accepts for it. Unexpected arguments fail the test and get the
	// real server's "Error executing tool" response.
	toolParams map[string][]string
}

func setupMockServer(t *testing.T, cfg mockServerConfig) (*commands.Context, *bytes.Buffer, func()) {
	t.Helper()
	toolResponses, toolSchemas, calls := cfg.toolResponses, cfg.toolSchemas, cfg.calls

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}

		var req struct {
			ID     int             `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("Mcp-Session-Id", "test-session-id")

		switch req.Method {
		case "initialize":
			fmt.Fprintf(w, "event: message\ndata: %s\n\n",
				mustJSON(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result": map[string]any{
						"protocolVersion": "2024-11-05",
						"serverInfo":      map[string]any{"name": "test", "version": "1.0"},
					},
				}))
		case "tools/call":
			var params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			json.Unmarshal(req.Params, &params) //nolint:errcheck
			if calls != nil {
				calls <- recordedToolCall{Name: params.Name, Arguments: params.Arguments}
			}

			respText, ok := toolResponses[params.Name]
			if !ok {
				respText = `{"message":"ok"}`
			}
			if allowed, strict := cfg.toolParams[params.Name]; strict {
				for arg := range params.Arguments {
					if !slices.Contains(allowed, arg) {
						t.Errorf("unexpected argument %q for tool %q (accepted: %v)", arg, params.Name, allowed)
						respText = fmt.Sprintf("Error: Error executing tool: Unknown argument: '%s' for tool '%s'.\r\nCorrelationId: 00000000-0000-0000-0000-000000000000", arg, params.Name)
						break
					}
				}
			}
			fmt.Fprintf(w, "event: message\ndata: %s\n\n",
				mustJSON(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result": map[string]any{
						"content": []map[string]any{
							{"type": "text", "text": respText},
						},
					},
				}))
		case "tools/list":
			tools := toolSchemas
			if tools == nil {
				tools = []mcp.ToolInfo{}
			}
			fmt.Fprintf(w, "event: message\ndata: %s\n\n",
				mustJSON(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result": map[string]any{
						"tools": tools,
					},
				}))
		default:
			fmt.Fprintf(w, "event: message\ndata: %s\n\n",
				mustJSON(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"error":   map[string]any{"code": -32601, "message": "unknown method"},
				}))
		}
	}))

	var buf bytes.Buffer
	ctx := &commands.Context{
		Ctx:     context.Background(),
		Gateway: config.Gateway{ServersURL: server.URL},
		TokenProvider: func(ctx context.Context) (string, error) {
			return "test-token", nil
		},
		Output: &output.Formatter{Format: output.FormatJSON, Writer: &buf},
	}

	cleanup := func() {
		server.Close()
	}

	return ctx, &buf, cleanup
}

// mustJSON marshals v to a JSON string, panicking on error.
func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// --- Tests ---

// listTeamsParams mirrors the live ListTeams schema, which declares no
// arguments (verify with `a365 api tools teams`).
var listTeamsParams = map[string][]string{"ListTeams": {}}

func TestTeamsListCmd_Run(t *testing.T) {
	ctx, buf, cleanup := setupStrictTestServer(t, map[string]string{
		"ListTeams": `{"teams":[{"id":"t1","displayName":"Team A"},{"id":"t2","displayName":"Team B"}]}`,
	}, listTeamsParams)
	defer cleanup()

	cmd := &TeamsListCmd{Max: 100}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	teams, ok := result["teams"]
	if !ok {
		t.Fatalf("expected 'teams' key in output, got: %s", buf.String())
	}
	arr, ok := teams.([]any)
	if !ok {
		t.Fatalf("expected 'teams' to be an array, got: %T", teams)
	}
	if len(arr) != 2 {
		t.Fatalf("expected 2 teams, got %d", len(arr))
	}
}

func TestTeamsGetCmd_Run(t *testing.T) {
	ctx, buf, cleanup := setupTestServer(t, map[string]string{
		"GetTeam": `{"id":"t1","displayName":"Team A","description":"Test team"}`,
	})
	defer cleanup()

	cmd := &TeamsGetCmd{ID: "t1"}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	if result["id"] != "t1" {
		t.Errorf("expected id=t1, got %v", result["id"])
	}
	if result["displayName"] != "Team A" {
		t.Errorf("expected displayName=Team A, got %v", result["displayName"])
	}
}

func TestChatsSendCmd_Run(t *testing.T) {
	ctx, buf, cleanup := setupTestServer(t, map[string]string{
		"SendMessageToChat": `{"id":"msg1","chatId":"chat1","content":"hello"}`,
	})
	defer cleanup()

	payload := "confidential-chat-payload"
	cmd := &ChatsSendCmd{ChatID: "chat1", Message: payload}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	if result["id"] != "msg1" {
		t.Errorf("expected id=msg1, got %v", result["id"])
	}
}

func TestChatsSendCmd_DryRun(t *testing.T) {
	schemas := testutil.SnapshotSchemas(t, "teams", "SendMessageToChat")
	ctx, buf, cleanup := setupTestServerWithSchemas(t, nil, schemas)
	defer cleanup()
	ctx.DryRun = true

	payload := "confidential-chat-payload"
	cmd := &ChatsSendCmd{ChatID: "chat1", Message: payload}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	dryRun, ok := result["dry_run"]
	if !ok {
		t.Fatal("expected 'dry_run' key in output")
	}
	if dryRun != true {
		t.Errorf("expected dry_run=true, got %v", dryRun)
	}
	if result["action"] != "chats.send" {
		t.Errorf("expected action=chats.send, got %v", result["action"])
	}
	val, ok := result["validation"].(map[string]any)
	if !ok {
		t.Fatal("expected validation object in dry-run output")
	}
	if val["valid"] != true {
		t.Errorf("expected valid=true, got %v; errors: %v", val["valid"], val["errors"])
	}
	if result["contentLength"] != float64(len(payload)) {
		t.Errorf("expected contentLength=%d, got %v", len(payload), result["contentLength"])
	}
	if strings.Contains(buf.String(), payload) {
		t.Fatal("dry-run output exposed the full chat message")
	}
}

func TestChatsDeleteCmd_Force(t *testing.T) {
	ctx, buf, cleanup := setupTestServer(t, map[string]string{
		"DeleteChat": `{"message":"Chat deleted"}`,
	})
	defer cleanup()
	ctx.Force = true

	cmd := &ChatsDeleteCmd{ChatID: "chat1"}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	if result["message"] != "Chat deleted" {
		t.Errorf("expected message='Chat deleted', got %v", result["message"])
	}
}

func TestChatsDeleteCmd_NoInput(t *testing.T) {
	ctx, _, cleanup := setupTestServer(t, nil)
	defer cleanup()
	ctx.NoInput = true

	cmd := &ChatsDeleteCmd{ChatID: "chat1"}
	err := cmd.Run(ctx)
	if err == nil {
		t.Fatal("expected error when NoInput=true and Force=false")
	}
	if !strings.Contains(err.Error(), "without --force") {
		t.Errorf("expected error about --force, got: %v", err)
	}
}

func TestTeamsListCmd_Max(t *testing.T) {
	// Return 5 teams, but set Max=2 to verify truncation.
	teamsJSON := `{"teams":[` +
		`{"id":"t1","displayName":"Team 1"},` +
		`{"id":"t2","displayName":"Team 2"},` +
		`{"id":"t3","displayName":"Team 3"},` +
		`{"id":"t4","displayName":"Team 4"},` +
		`{"id":"t5","displayName":"Team 5"}` +
		`]}`

	ctx, buf, cleanup := setupStrictTestServer(t, map[string]string{
		"ListTeams": teamsJSON,
	}, listTeamsParams)
	defer cleanup()

	cmd := &TeamsListCmd{Max: 2}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	teams := result["teams"].([]any)
	if len(teams) != 2 {
		t.Fatalf("expected 2 teams after truncation, got %d", len(teams))
	}
	// Verify we kept the first 2
	first := teams[0].(map[string]any)
	if first["id"] != "t1" {
		t.Errorf("expected first team id=t1, got %v", first["id"])
	}
}

func TestTeamsListCmd_RejectsUserID(t *testing.T) {
	// The strict server fails the test if userId is ever sent.
	ctx, _, cleanup := setupStrictTestServer(t, nil, listTeamsParams)
	defer cleanup()

	cmd := &TeamsListCmd{UserID: "00000000-0000-0000-0000-000000000000", Max: 100}
	err := cmd.Run(ctx)
	if err == nil {
		t.Fatal("expected error for --user-id")
	}
	if !strings.Contains(err.Error(), "--user-id is no longer supported") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestTeamsListCmd_ToolErrorFailsCommand(t *testing.T) {
	ctx, buf, cleanup := setupTestServer(t, map[string]string{
		"ListTeams": "Error: Error executing tool: upstream unavailable.\r\nCorrelationId: 00000000-0000-0000-0000-000000000000\nCorrelationId: 00000000-0000-0000-0000-000000000000",
	})
	defer cleanup()

	err := (&TeamsListCmd{Max: 100}).Run(ctx)
	if err == nil {
		t.Fatalf("expected tool error to fail the command, got output %q", buf.String())
	}
	if !strings.Contains(err.Error(), "list teams: Error executing tool: upstream unavailable.") {
		t.Errorf("unexpected error: %v", err)
	}
	if buf.Len() != 0 {
		t.Errorf("expected no output on tool error, got %q", buf.String())
	}
}

func TestChannelsListCmd_Run(t *testing.T) {
	ctx, buf, cleanup := setupTestServer(t, map[string]string{
		"ListChannels": `{"channels":[{"id":"ch1","displayName":"General","membershipType":"standard"}]}`,
	})
	defer cleanup()

	cmd := &ChannelsListCmd{TeamID: "t1", Max: 100}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	channels, ok := result["channels"]
	if !ok {
		t.Fatalf("expected 'channels' key in output, got: %s", buf.String())
	}
	arr := channels.([]any)
	if len(arr) != 1 {
		t.Fatalf("expected 1 channel, got %d", len(arr))
	}
	ch := arr[0].(map[string]any)
	if ch["displayName"] != "General" {
		t.Errorf("expected displayName=General, got %v", ch["displayName"])
	}
}

func TestSearchCmd_Run(t *testing.T) {
	ctx, buf, cleanup := setupTestServer(t, map[string]string{
		"SearchTeamMessagesQueryParameters": `{"hits":[{"summary":"budget meeting","createdDateTime":"2024-01-15T10:00:00Z"}]}`,
	})
	defer cleanup()

	cmd := &SearchCmd{Query: "budget", Size: 25}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	hits, ok := result["results"]
	if !ok {
		t.Fatalf("expected 'results' key in output, got keys: %v", keys(result))
	}
	arr := hits.([]any)
	if len(arr) != 1 {
		t.Fatalf("expected 1 result, got %d", len(arr))
	}
}

// A search that matched nothing is an empty list, not an unknown response.
func TestSearchHits(t *testing.T) {
	hit := `{"summary":"match","resource":{"id":"m1"}}`
	for name, tt := range map[string]struct {
		response string
		want     int
		wantOK   bool
	}{
		"flat":              {`{"hits":[` + hit + `]}`, 1, true},
		"Graph":             {`{"results":[{"hitsContainers":[{"hits":[` + hit + `]},{"hits":[` + hit + `]}]}]}`, 2, true},
		"Graph, no hits":    {`{"results":[{"hitsContainers":[{"total":0,"moreResultsAvailable":false}]}]}`, 0, true},
		"Graph, no results": {`{"results":[]}`, 0, true},
		"flat, no hits":     {`{"hits":[]}`, 0, true},
		"something else":    {`{"message":"ok"}`, 0, false},
		"other results":     {`{"results":[{"title":"x"}]}`, 0, false},
	} {
		var data map[string]any
		if err := json.Unmarshal([]byte(tt.response), &data); err != nil {
			t.Fatal(err)
		}
		page, ok := searchHits(data)
		messages := page.Rows
		if len(messages) != tt.want || ok != tt.wantOK {
			t.Errorf("%s: %v, %v; want %d messages, %v", name, messages, ok, tt.want, tt.wantOK)
		}
		if len(messages) > 0 && (messages[0]["id"] != "m1" || messages[0]["summary"] != "match") {
			t.Errorf("%s: message = %v, want the resource with its summary", name, messages[0])
		}
	}
}

// A search cut by --max must not look like one that found everything.
func TestSearchCmd_SaysThereIsMore(t *testing.T) {
	for more, want := range map[string]bool{"true": true, "false": false} {
		ctx, buf, cleanup := setupTestServer(t, map[string]string{
			"SearchTeamMessagesQueryParameters": `{"results":[{"hitsContainers":[{"hits":[{"resource":{"id":"m1"}}],"moreResultsAvailable":` + more + `}]}]}`,
		})
		defer cleanup()
		if err := (&SearchCmd{Query: "x", Size: 1}).Run(ctx); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(buf.String(), `"more": true`); got != want {
			t.Errorf("moreResultsAvailable %s: output = %s, want more = %v", more, buf.String(), want)
		}
	}
}

func TestSearchCmd_NoResultsPrintsEmptyList(t *testing.T) {
	ctx, buf, cleanup := setupTestServer(t, map[string]string{
		"SearchTeamMessagesQueryParameters": `{"results":[{"hitsContainers":[{"total":0}]}]}`,
	})
	defer cleanup()
	if err := (&SearchCmd{Query: "nothing"}).Run(ctx); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(strings.Fields(buf.String()), ""); got != `{"results":[]}` {
		t.Errorf("output = %s, want an empty list", got)
	}
}

func TestChatsListCmd_Run(t *testing.T) {
	ctx, buf, cleanup := setupTestServer(t, map[string]string{
		"ListChats": `{"chats":[{"id":"c1","chatType":"oneOnOne","topic":""},{"id":"c2","chatType":"group","topic":"Project X"}]}`,
	})
	defer cleanup()

	cmd := &ChatsListCmd{Max: 50}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	chats, ok := result["chats"]
	if !ok {
		t.Fatalf("expected 'chats' key in output, got: %s", buf.String())
	}
	arr := chats.([]any)
	if len(arr) != 2 {
		t.Fatalf("expected 2 chats, got %d", len(arr))
	}
}

func TestChannelsPostCmd_DryRun(t *testing.T) {
	schemas := testutil.SnapshotSchemas(t, "teams", "SendMessageToChannel")
	ctx, buf, cleanup := setupTestServerWithSchemas(t, nil, schemas)
	defer cleanup()
	ctx.DryRun = true

	payload := "confidential-channel-payload"
	cmd := &ChannelsPostCmd{TeamID: "t1", ChannelID: "ch1", Message: payload}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	if result["dry_run"] != true {
		t.Errorf("expected dry_run=true, got %v", result["dry_run"])
	}
	if result["action"] != "channels.post" {
		t.Errorf("expected action=channels.post, got %v", result["action"])
	}
	val, ok := result["validation"].(map[string]any)
	if !ok {
		t.Fatal("expected validation object in dry-run output")
	}
	if val["valid"] != true {
		t.Errorf("expected valid=true, got %v; errors: %v", val["valid"], val["errors"])
	}
	if result["contentLength"] != float64(len(payload)) {
		t.Errorf("expected contentLength=%d, got %v", len(payload), result["contentLength"])
	}
	if strings.Contains(buf.String(), payload) {
		t.Fatal("dry-run output exposed the full channel message")
	}
}

func TestChatsDeleteCmd_DryRun(t *testing.T) {
	schemas := testutil.SnapshotSchemas(t, "teams", "DeleteChat")
	ctx, buf, cleanup := setupTestServerWithSchemas(t, nil, schemas)
	defer cleanup()
	ctx.DryRun = true

	cmd := &ChatsDeleteCmd{ChatID: "chat1"}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	if result["dry_run"] != true {
		t.Errorf("expected dry_run=true, got %v", result["dry_run"])
	}
	if result["action"] != "chats.delete" {
		t.Errorf("expected action=chats.delete, got %v", result["action"])
	}
	val, ok := result["validation"].(map[string]any)
	if !ok {
		t.Fatal("expected validation object in dry-run output")
	}
	if val["valid"] != true {
		t.Errorf("expected valid=true, got %v; errors: %v", val["valid"], val["errors"])
	}
}

func TestChatsCreateCmd_DryRunRedactsTopicAndMembers(t *testing.T) {
	schemas := testutil.SnapshotSchemas(t, "teams", "CreateChat")
	ctx, buf, cleanup := setupTestServerWithSchemas(t, nil, schemas)
	defer cleanup()
	ctx.DryRun = true

	topic := "confidential-chat-topic"
	members := []string{"alice@contoso.com", "bob@contoso.com"}
	cmd := &ChatsCreateCmd{Type: "group", Members: members, Topic: topic}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	val, ok := result["validation"].(map[string]any)
	if !ok || val["valid"] != true {
		t.Fatalf("expected valid dry-run validation, got %v", result["validation"])
	}
	if result["topicLength"] != float64(len(topic)) || result["memberCount"] != float64(len(members)) {
		t.Errorf("unexpected safe metadata: %#v", result)
	}
	for _, payload := range append([]string{topic}, members...) {
		if strings.Contains(buf.String(), payload) {
			t.Fatalf("dry-run output exposed chat payload %q", payload)
		}
	}
}

func TestChatsUpdateCmd_DryRunRedactsTopic(t *testing.T) {
	schemas := testutil.SnapshotSchemas(t, "teams", "UpdateChat")
	ctx, buf, cleanup := setupTestServerWithSchemas(t, nil, schemas)
	defer cleanup()
	ctx.DryRun = true

	topic := "confidential-updated-topic"
	cmd := &ChatsUpdateCmd{ChatID: "19:example@thread.v2", Topic: topic}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	if val, ok := result["validation"].(map[string]any); !ok || val["valid"] != true {
		t.Errorf("expected valid=true, got %v", result["validation"])
	}
	if result["topicLength"] != float64(len(topic)) {
		t.Errorf("expected topicLength=%d, got %v", len(topic), result["topicLength"])
	}
	if strings.Contains(buf.String(), topic) {
		t.Fatal("dry-run output exposed the full chat topic")
	}
}

func TestChannelsCreatePrivateCmd_UsesLiveSchemaToolAndArgs(t *testing.T) {
	calls := make(chan recordedToolCall, 1)
	ctx, _, cleanup := setupTestServerWithRecorder(t, map[string]string{
		"CreateChannel": `{"id":"channel-001"}`,
	}, nil, calls)
	defer cleanup()

	cmd := &ChannelsCreatePrivateCmd{ChannelsCreateCmd{
		TeamID:      "00000000-0000-0000-0000-000000000001",
		DisplayName: "Private Project",
		Description: "Restricted collaboration space",
	}}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	call := <-calls
	if call.Name != "CreateChannel" {
		t.Fatalf("expected CreateChannel, got %s", call.Name)
	}
	if call.Arguments["membershipType"] != "private" {
		t.Errorf("expected membershipType=private, got %v", call.Arguments["membershipType"])
	}
	if call.Arguments["teamId"] != cmd.TeamID || call.Arguments["displayName"] != cmd.DisplayName {
		t.Errorf("unexpected CreateChannel arguments: %#v", call.Arguments)
	}
}

func TestChatsAddMemberCmd_SendsUserID(t *testing.T) {
	calls := make(chan recordedToolCall, 1)
	ctx, _, cleanup := setupTestServerWithRecorder(t, map[string]string{
		"AddChatMember": `{"id":"membership-001"}`,
	}, nil, calls)
	defer cleanup()

	cmd := &ChatsAddMemberCmd{
		ChatID: "19:example@thread.v2",
		UPN:    "alice@contoso.com",
		Guest:  true,
	}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	call := <-calls
	if call.Name != "AddChatMember" {
		t.Fatalf("expected AddChatMember, got %s", call.Name)
	}
	want := map[string]any{"chatId": cmd.ChatID, "userId": "alice@contoso.com", "isGuest": true}
	if len(call.Arguments) != len(want) {
		t.Fatalf("arguments = %v, want %v", call.Arguments, want)
	}
	for k, v := range want {
		if call.Arguments[k] != v {
			t.Errorf("%s = %v, want %v", k, call.Arguments[k], v)
		}
	}
}

// keys returns the map keys as a sorted string slice for debugging.
func keys(m map[string]any) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	return ks
}
