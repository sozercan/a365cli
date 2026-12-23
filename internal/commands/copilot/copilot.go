package copilot

import (
	"errors"
	"fmt"
	"io"
	"maps"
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

var copilotService = config.MustService("copilot")

type copilotServiceError struct {
	message   string
	retryable bool
}

func (e *copilotServiceError) Error() string {
	return e.message
}

// CopilotChatCmd searches internal M365 content using natural language.
type CopilotChatCmd struct {
	Message        string            `arg:"" help:"Natural language question about your M365 content" optional:""`
	ConversationID commands.NonEmpty `help:"Conversation ID for follow-up queries" name:"conversation-id" optional:""`
	Agent          commands.NonEmpty `help:"Copilot agent name or ID (resolved before chat)" name:"agent" optional:""`
	NoWebSearch    bool              `help:"Disable web search for Copilot grounding" name:"no-web-search"`
}

func (c *CopilotChatCmd) Run(ctx *commands.Context) error {
	agentSelector, err := resolveAgentForChat(ctx, c.Agent)
	if err != nil {
		return err
	}
	return runChat(ctx, c.Message, string(c.ConversationID), agentSelector, !c.NoWebSearch)
}

func runChat(ctx *commands.Context, message, conversationID, agentSelector string, enableWebSearch bool) error {
	question := strings.TrimSpace(message)
	if question == "" {
		if !ctx.CanPrompt() {
			return fmt.Errorf("question required in non-interactive mode")
		}
		if err := ctx.EnsureAuth(); err != nil {
			return err // before prompting, not after the first question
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
		data, err := ctx.Read(copilotService, copilotChatTool, "copilot chat", args)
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

		return data, parseReply(data).conversationID, nil
	}
}

func printCopilotResponse(ctx *commands.Context, data map[string]any) error {
	if ctx.Output.Format == output.FormatJSON {
		return ctx.Output.PrintItem(data)
	}

	reply := parseReply(data)
	if reply.text == "" {
		return ctx.Output.PrintItem(data)
	}
	ctx.PrintChatAnswer("Copilot", reply.text)
	if len(reply.extra) > 0 {
		fmt.Fprintln(ctx.Output.Writer)
		output.RenderKeyValue(ctx.Output.Writer, reply.extra)
	}
	return nil
}

// copilotReply is what the chat tool answered. The tool returns either an
// answer or the whole conversation so far.
type copilotReply struct {
	text           string
	conversationID string
	// extra holds the fields of an answer that say more than its text.
	extra map[string]any
}

// replyBookkeeping are fields of an answer the human view leaves out.
var replyBookkeeping = []string{"@odata.context", "createdDateTime", "displayName", "messages", "state", "turnCount"}

// parseReply reads a chat response. The conversation to continue is named by
// the response itself: an ID further down belongs to something the answer
// refers to, such as an email, and must not be mistaken for it.
func parseReply(data map[string]any) copilotReply {
	reply := copilotReply{extra: maps.Clone(data)}
	messages, isConversation := data["messages"].([]any)

	idKeys := []string{"conversationId", "conversationID", "conversation_id"}
	if isConversation {
		idKeys = append([]string{"id"}, idKeys...)
	}
	for _, key := range idKeys {
		if id, ok := data[key].(string); ok && reply.conversationID == "" {
			reply.conversationID = strings.TrimSpace(id)
		}
		delete(reply.extra, key)
	}
	for _, key := range replyBookkeeping {
		delete(reply.extra, key)
	}

	for _, key := range []string{"message", "response", "answer", "content", "text"} {
		if text, ok := data[key].(string); ok && strings.TrimSpace(text) != "" {
			reply.text = text
			delete(reply.extra, key)
			return reply
		}
	}
	if len(messages) > 0 {
		last, _ := messages[len(messages)-1].(map[string]any)
		text, _ := last["text"].(string)
		reply.text, reply.extra = strings.TrimSpace(text), nil
	}
	return reply
}

// copilotServiceErrorFromToolError converts a failed tool call into a
// copilotServiceError so timeouts can be retried.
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
	message := mcp.SanitizeToolErrorMessage(parseReply(data).text)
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
