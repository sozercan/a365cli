package teams

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/testutil"
)

func writeTempFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Text and attachment modes of chats send, channels post, and dm each pick the
// right tool and validate against its published schema, without echoing file
// or message content in the dry-run preview.
func TestSendCommandsSelectToolAndMatchServerSchemas(t *testing.T) {
	file := writeTempFile(t, "notes.txt", "secret-file-body")
	const url = "https://contoso.sharepoint.com/sites/eng/Shared Documents/spec.docx"
	tests := []struct {
		name string
		tool string
		cmd  interface{ Run(*commands.Context) error }
	}{
		{"chat text", "SendMessageToChat", &ChatsSendCmd{ChatID: "19:a@thread.v2", Message: "secret-message"}},
		{"chat upload with caption", "SendFileToChat", &ChatsSendCmd{ChatID: "19:a@thread.v2", Message: "secret-message", Attachment: Attachment{File: file, Name: "renamed.txt"}}},
		{"chat url", "SendFileToChat", &ChatsSendCmd{ChatID: "19:a@thread.v2", Attachment: Attachment{URL: url}}},
		{"channel text", "SendMessageToChannel", &ChannelsPostCmd{TeamID: "team-1", ChannelID: "19:c@thread.tacv2", Message: "secret-message"}},
		{"channel url with caption", "SendFileToChannel", &ChannelsPostCmd{TeamID: "team-1", ChannelID: "19:c@thread.tacv2", Message: "secret-message", Attachment: Attachment{URL: url}}},
		{"channel upload", "SendFileToChannel", &ChannelsPostCmd{TeamID: "team-1", ChannelID: "19:c@thread.tacv2", Attachment: Attachment{File: file}}},
		{"dm text", "SendMessageToUser", &TeamsDMCmd{User: "alice@contoso.com", Message: "secret-message", HTML: true, Importance: "high"}},
		{"dm upload", "SendFileToUser", &TeamsDMCmd{User: "alice@contoso.com", Message: "secret-message", Importance: "normal", Attachment: Attachment{File: file}}},
		{"dm url", "SendFileToUser", &TeamsDMCmd{User: "alice@contoso.com", Importance: "normal", Attachment: Attachment{URL: url}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Advertise only the expected tool: picking the other one fails validation.
			ctx, buf := testutil.SetupTestServerWithSchemas(t, nil, testutil.SnapshotSchemas(t, "teams", tt.tool))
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
			for _, secret := range []string{"secret-file-body", "c2VjcmV0", "secret-message"} {
				if strings.Contains(buf.String(), secret) {
					t.Errorf("dry-run output leaked %q: %s", secret, buf.String())
				}
			}
		})
	}
}

func TestSendCommandsRejectInvalidCombinations(t *testing.T) {
	file := writeTempFile(t, "a.txt", "x")
	const url = "https://contoso.sharepoint.com/a"
	ctx, _ := testutil.SetupTestServer(t, nil)
	for name, cmd := range map[string]interface{ Run(*commands.Context) error }{
		"chat: nothing to send":      &ChatsSendCmd{ChatID: "c"},
		"chat: file and url":         &ChatsSendCmd{ChatID: "c", Attachment: Attachment{File: file, URL: url}},
		"chat: name without file":    &ChatsSendCmd{ChatID: "c", Message: "hi", Attachment: Attachment{Name: "n.txt"}},
		"chat: name with url":        &ChatsSendCmd{ChatID: "c", Attachment: Attachment{URL: url, Name: "n.txt"}},
		"channel: nothing to send":   &ChannelsPostCmd{TeamID: "t", ChannelID: "c"},
		"channel: file and url":      &ChannelsPostCmd{TeamID: "t", ChannelID: "c", Attachment: Attachment{File: file, URL: url}},
		"dm: nothing to send":        &TeamsDMCmd{User: "a@contoso.com", Importance: "normal"},
		"dm: html with attachment":   &TeamsDMCmd{User: "a@contoso.com", HTML: true, Importance: "normal", Attachment: Attachment{URL: url}},
		"dm: importance with file":   &TeamsDMCmd{User: "a@contoso.com", Importance: "urgent", Attachment: Attachment{URL: url}},
		"dm: name without file":      &TeamsDMCmd{User: "a@contoso.com", Message: "hi", Importance: "normal", Attachment: Attachment{Name: "n.txt"}},
		"chat: file over 4 MB limit": &ChatsSendCmd{ChatID: "c", Attachment: Attachment{File: oversizedFile(t)}},
	} {
		if err := cmd.Run(ctx); err == nil {
			t.Errorf("%s: expected an argument error", name)
		}
	}
}

func oversizedFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "big.bin")
	if err := os.WriteFile(path, make([]byte, maxTeamsUploadBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMessageOperationUpload(t *testing.T) {
	op, err := messageOperation(chatMessages, "caption", Attachment{File: writeTempFile(t, "a.txt", "x")})
	if err != nil {
		t.Fatal(err)
	}
	if op.Args["fileName"] != "a.txt" || op.Args["fileContentBase64"] != "eA==" || op.Args["message"] != "caption" {
		t.Errorf("upload args = %v", op.Args)
	}
}
