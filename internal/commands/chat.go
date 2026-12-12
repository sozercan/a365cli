package commands

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// ChatTurn sends one question, continuing conversationID when it is set, and
// returns the response and the conversation ID to continue with.
type ChatTurn func(question, conversationID string) (map[string]any, string, error)

// RunChatLoop runs an interactive chat: it prompts on promptWriter, reads
// questions from input until EOF or an exit command, and prints each
// response, carrying the conversation ID from turn to turn. A failed turn is
// reported and the loop continues, except on the last line of input.
func RunChatLoop(input io.Reader, promptWriter io.Writer, conversationID string, ask ChatTurn, print func(map[string]any) error) error {
	reader := bufio.NewReader(input)
	for {
		fmt.Fprint(promptWriter, "> ")

		line, err := reader.ReadString('\n')
		eof := errors.Is(err, io.EOF)
		if err != nil && !eof {
			return fmt.Errorf("read question: %w", err)
		}
		if eof && line == "" {
			return nil
		}

		question := strings.TrimSpace(line)
		if question == "" {
			if eof {
				return nil
			}
			continue
		}
		if isExitCommand(question) {
			return nil
		}

		data, nextConversationID, askErr := ask(question, conversationID)
		if askErr != nil {
			fmt.Fprintf(promptWriter, "Error: %v\n", askErr)
			if eof {
				return askErr
			}
			continue
		}
		if err := print(data); err != nil {
			return err
		}
		if nextConversationID != "" {
			conversationID = nextConversationID
		}
		if eof {
			return nil
		}
	}
}

func isExitCommand(question string) bool {
	switch strings.ToLower(strings.TrimSpace(question)) {
	case "exit", "quit", ":q", "/exit", "/quit":
		return true
	default:
		return false
	}
}

// PrintChatAnswer prints a chat answer: prefixed with the speaker's name when
// the session may be interactive, bare under --no-input so it can be piped.
func (c *Context) PrintChatAnswer(speaker, answer string) {
	if c.NoInput {
		fmt.Fprintln(c.Output.Writer, answer)
	} else {
		fmt.Fprintln(c.Output.Writer, speaker+":", answer)
	}
}

// StartSpinner shows a "Thinking..." spinner on a terminal stderr until the
// returned stop function is called. It is a no-op in verbose mode or when
// stderr is not a terminal.
func StartSpinner(ctx *Context) func() {
	if ctx.Verbose || !stderrIsTerminal() {
		return func() {}
	}

	const (
		label      = "Thinking..."
		startDelay = 200 * time.Millisecond
		frameDelay = 120 * time.Millisecond
	)

	stop := make(chan struct{})
	done := make(chan struct{})
	var once sync.Once

	go func() {
		defer close(done)

		timer := time.NewTimer(startDelay)
		defer timer.Stop()

		select {
		case <-stop:
			return
		case <-timer.C:
		}

		frames := []string{"|", "/", "-", "\\"}
		ticker := time.NewTicker(frameDelay)
		defer ticker.Stop()

		render := func(frame string) {
			fmt.Fprintf(os.Stderr, "\r%s %s", frame, label)
		}

		frameIndex := 0
		render(frames[frameIndex])

		for {
			select {
			case <-stop:
				fmt.Fprintf(os.Stderr, "\r%s\r", strings.Repeat(" ", len(label)+2))
				return
			case <-ticker.C:
				frameIndex = (frameIndex + 1) % len(frames)
				render(frames[frameIndex])
			}
		}
	}()

	return func() {
		once.Do(func() {
			close(stop)
			<-done
		})
	}
}

func stderrIsTerminal() bool {
	fi, err := os.Stderr.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
