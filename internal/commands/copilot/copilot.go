package copilot

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

const (
	copilotChatTool               = "copilot_chat"
	copilotServiceErrorMaxRetries = 1
	copilotServiceErrorRetryDelay = time.Second
)

// CopilotCmd groups all Copilot subcommands.
type CopilotCmd struct {
	Chat   CopilotChatCmd   `cmd:"" help:"Ask Copilot about your M365 content"`
	Agents CopilotAgentsCmd `cmd:"" help:"List available Copilot agents and selectors"`
}

func copilotEndpoint() string {
	return config.Endpoint("copilot")
}

type copilotServiceError struct {
	message   string
	retryable bool
}

func (e *copilotServiceError) Error() string {
	return e.message
}

// CopilotChatCmd searches internal M365 content using natural language.
type CopilotChatCmd struct {
	Message        string `arg:"" help:"Natural language question about your M365 content" optional:""`
	ConversationID string `help:"Conversation ID for follow-up queries" name:"conversation-id" optional:""`
	Agent          string `help:"Copilot agent name or ID (resolved before chat)" name:"agent" optional:""`
	NoWebSearch    bool   `help:"Disable web search for Copilot grounding" name:"no-web-search"`
}

func (c *CopilotChatCmd) Run(ctx *commands.Context) error {
	agentSelector, err := resolveAgentForChat(ctx, c.Agent)
	if err != nil {
		return err
	}
	return runChat(ctx, c.Message, c.ConversationID, agentSelector, !c.NoWebSearch)
}

func runChat(ctx *commands.Context, message, conversationID, agentSelector string, enableWebSearch bool) error {
	question := strings.TrimSpace(message)
	if question == "" {
		if !ctx.CanPrompt() {
			return fmt.Errorf("question required in non-interactive mode")
		}
		return runInteractiveLoop(ctx, os.Stdin, os.Stderr, conversationID, agentSelector, enableWebSearch)
	}

	data, _, err := callCopilot(ctx, question, conversationID, agentSelector, enableWebSearch)
	if err != nil {
		return err
	}

	return printCopilotResponse(ctx, data)
}

func runInteractiveLoop(ctx *commands.Context, input io.Reader, promptWriter io.Writer, conversationID, agentSelector string, enableWebSearch bool) error {
	ask := func(question, conversationID string) (map[string]any, string, error) {
		return callCopilot(ctx, question, conversationID, agentSelector, enableWebSearch)
	}
	return commands.RunChatLoop(input, promptWriter, conversationID, ask, func(data map[string]any) error {
		return printCopilotResponse(ctx, data)
	})
}

func callCopilot(ctx *commands.Context, message, conversationID, agentSelector string, enableWebSearch bool) (map[string]any, string, error) {
	stopSpinner := commands.StartSpinner(ctx)
	defer stopSpinner()

	args := map[string]any{
		"enableWebSearch": enableWebSearch,
		"message":         message,
	}
	if conversationID != "" {
		args["conversationId"] = conversationID
	}
	if agentSelector != "" {
		args["agentId"] = agentSelector
	}

	for attempt := 0; ; attempt++ {
		data, err := ctx.CallToolData(copilotEndpoint(), copilotChatTool, "copilot chat", args)
		svcErr := copilotServiceErrorFromToolError(err)
		if err != nil && svcErr == nil {
			return nil, "", err
		}
		if svcErr == nil {
			svcErr = copilotServiceErrorFromData(data)
		}

		if svcErr != nil {
			if svcErr.retryable && attempt < copilotServiceErrorMaxRetries {
				if ctx.Verbose {
					fmt.Fprintf(os.Stderr, "--- Copilot returned a retryable service error; retrying (attempt %d/%d) after %v\n%s\n", attempt+1, copilotServiceErrorMaxRetries, copilotServiceErrorRetryDelay, svcErr.Error())
				}

				select {
				case <-ctx.Ctx.Done():
					return nil, "", ctx.Ctx.Err()
				case <-time.After(copilotServiceErrorRetryDelay):
				}

				continue
			}

			return nil, "", fmt.Errorf("copilot chat: %w", svcErr)
		}

		nextConversationID := findConversationID(data)
		if ctx.Output.Format != output.FormatJSON {
			data = normalizeCopilotResponse(data, nextConversationID)
		}

		return data, nextConversationID, nil
	}
}

func printCopilotResponse(ctx *commands.Context, data map[string]any) error {
	if ctx.Output.Format == output.FormatJSON {
		return ctx.Output.PrintItem(data)
	}

	isConversation := isConversationPayload(data)
	messageKey, message := extractPrimaryText(data)
	if message == "" {
		return ctx.Output.PrintItem(data)
	}

	ctx.PrintChatAnswer("Copilot", message)

	meta := cloneMap(data)
	if messageKey != "" {
		delete(meta, messageKey)
	}
	delete(meta, "conversationId")
	delete(meta, "conversationID")
	delete(meta, "conversation_id")
	delete(meta, "@odata.context")
	delete(meta, "createdDateTime")
	delete(meta, "displayName")
	delete(meta, "messages")
	delete(meta, "state")
	delete(meta, "turnCount")
	if isConversation {
		delete(meta, "id")
	}
	if len(meta) == 0 {
		return nil
	}

	fmt.Fprintln(ctx.Output.Writer)
	output.RenderKeyValue(ctx.Output.Writer, meta)
	return nil
}

func extractPrimaryText(data map[string]any) (string, string) {
	for _, key := range []string{"message", "response", "answer", "content", "text"} {
		value, ok := data[key].(string)
		if ok && strings.TrimSpace(value) != "" {
			return key, value
		}
	}
	if text := extractConversationMessage(data); strings.TrimSpace(text) != "" {
		return "", text
	}
	return "", ""
}

func findConversationID(data map[string]any) string {
	if isConversationPayload(data) {
		if id, ok := data["id"].(string); ok && strings.TrimSpace(id) != "" {
			return id
		}
	}
	return findStringValue(data, "conversationId", "conversationID", "conversation_id")
}

func findStringValue(v any, keys ...string) string {
	switch value := v.(type) {
	case map[string]any:
		for _, key := range keys {
			if s, ok := value[key].(string); ok && strings.TrimSpace(s) != "" {
				return s
			}
		}
		for _, nested := range value {
			if s := findStringValue(nested, keys...); s != "" {
				return s
			}
		}
	case []any:
		for _, item := range value {
			if s := findStringValue(item, keys...); s != "" {
				return s
			}
		}
	}
	return ""
}

func cloneMap(data map[string]any) map[string]any {
	cloned := make(map[string]any, len(data))
	for k, v := range data {
		cloned[k] = v
	}
	return cloned
}

// copilotServiceErrorFromToolError converts a failed tool call reported by
// CallToolData into a copilotServiceError so timeouts can be retried.
func copilotServiceErrorFromToolError(err error) *copilotServiceError {
	var toolErr *mcp.ToolError
	if !errors.As(err, &toolErr) {
		return nil
	}
	return &copilotServiceError{
		message:   toolErr.Message,
		retryable: isRetryableCopilotServiceError(toolErr.Message),
	}
}

// copilotServiceErrorFromData detects tool failures embedded in a JSON
// payload field (e.g. {"message":"Error executing tool: ..."}).
func copilotServiceErrorFromData(data map[string]any) *copilotServiceError {
	_, message := extractPrimaryText(data)
	message = mcp.SanitizeToolErrorMessage(message)
	if message == "" || !mcp.IsToolErrorMessage(message) {
		return nil
	}

	return &copilotServiceError{
		message:   message,
		retryable: isRetryableCopilotServiceError(message),
	}
}

func isRetryableCopilotServiceError(message string) bool {
	lower := strings.ToLower(message)
	return strings.Contains(lower, "timed out") || strings.Contains(lower, "timed-out") || strings.Contains(lower, "timeout")
}

func normalizeCopilotResponse(data map[string]any, conversationID string) map[string]any {
	message := extractConversationMessage(data)
	if message == "" {
		return data
	}

	normalized := map[string]any{
		"message": message,
	}
	if conversationID != "" {
		normalized["conversationId"] = conversationID
	}
	return normalized
}

func extractConversationMessage(data map[string]any) string {
	rawMessages, ok := data["messages"].([]any)
	if !ok || len(rawMessages) == 0 {
		return ""
	}

	last, ok := rawMessages[len(rawMessages)-1].(map[string]any)
	if !ok {
		return ""
	}
	text, _ := last["text"].(string)
	return text
}

func isConversationPayload(data map[string]any) bool {
	_, hasMessages := data["messages"]
	_, hasID := data["id"]
	return hasMessages && hasID
}
