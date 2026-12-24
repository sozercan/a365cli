package commands

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

// assistant is something to chat with.
type assistant struct {
	// ask is the call that asks a question, but for the question itself, which
	// goes in the argument that questionArg names.
	ask         Operation
	questionArg string
	// isTransient reports whether asking again may help.
	isTransient func(error) bool
	// parse reads an answer.
	parse func(data object) chatReply
}

// chatReply is what an assistant answered.
type chatReply struct {
	text string
	// conversationID continues the conversation. It is empty if not known.
	conversationID string
	// extra holds the fields of a response that say more than its text.
	extra object
}

// checkQuestion fails early if a chat that was given no question cannot prompt
// for one, or could not send it.
func (c *Context) checkQuestion(service config.Service, question string) error {
	if strings.TrimSpace(question) != "" {
		return nil
	}
	if !c.CanPrompt() {
		return errors.New("question required in non-interactive mode")
	}
	_, err := c.tokens(service.SignIn)
	return err
}

// Chat asks one question, or without one prompts for them.
func (c *Context) Chat(a assistant, question string, conversationID NonEmpty) error {
	if question = strings.TrimSpace(question); question == "" {
		return c.chatLoop(os.Stdin, os.Stderr, a, string(conversationID))
	}
	_, err := c.chatTurn(a, question, string(conversationID))
	return err
}

// chatLoop prompts for questions until the input ends or says so, carrying the
// conversation from turn to turn. A failed turn is reported and the loop
// continues, except on the last line of input.
func (c *Context) chatLoop(input io.Reader, prompt io.Writer, a assistant, conversationID string) error {
	reader := bufio.NewReader(input)
	for {
		fmt.Fprint(prompt, "> ")
		line, readErr := reader.ReadString('\n')
		if readErr != nil && readErr != io.EOF {
			return fmt.Errorf("read question: %w", readErr)
		}
		question := strings.TrimSpace(line)
		switch strings.ToLower(question) {
		case "exit", "quit", ":q", "/exit", "/quit":
			return nil
		}
		if question != "" {
			next, err := c.chatTurn(a, question, conversationID)
			if err != nil {
				fmt.Fprintf(prompt, "Error: %v\n", err)
			}
			if err != nil && readErr == io.EOF {
				return err
			}
			if next != "" {
				conversationID = next
			}
		}
		if readErr == io.EOF {
			return nil
		}
	}
}

// chatRetryDelay is how long to wait before asking again.
var chatRetryDelay = time.Second

// chatTurn asks a question, prints the answer, and returns the conversation to
// continue. A question that fails for a transient reason is asked once more:
// asking has no side effects.
func (c *Context) chatTurn(a assistant, question, conversationID string) (string, error) {
	a.ask.Args = maps.Clone(a.ask.Args)
	a.ask.Args[a.questionArg] = question
	if conversationID != "" {
		a.ask.Args["conversationId"] = conversationID
	}
	stop := c.startSpinner()
	data, reply, err := c.askOnce(a)
	if err != nil && a.isTransient(err) {
		c.log("--- Retrying after %v: %v", chatRetryDelay, err)
		select {
		case <-c.Ctx.Done():
			err = c.Ctx.Err()
		case <-time.After(chatRetryDelay):
			data, reply, err = c.askOnce(a)
		}
	}
	stop()
	if err != nil {
		return "", err
	}
	return reply.conversationID, c.printReply(data, reply)
}

func (c *Context) askOnce(a assistant) (object, chatReply, error) {
	data, err := c.Do(a.ask)
	if err != nil {
		return nil, chatReply{}, err
	}
	reply := a.parse(data)
	if err := mcp.ToolErrorIn(reply.text); err != nil { // a failure sent as the answer
		return nil, chatReply{}, fmt.Errorf("%s: %w", a.ask.Summary, err)
	}
	return data, reply, nil
}

// printReply prints an answer, prefixed with the speaker's name unless
// --no-input says that it will be piped, and what else there is to know.
func (c *Context) printReply(data object, reply chatReply) error {
	if c.Output.Format == output.FormatJSON || strings.TrimSpace(reply.text) == "" {
		return c.Output.PrintItem(data)
	}
	if !c.NoInput {
		fmt.Fprint(c.Output.Writer, "Copilot: ")
	}
	fmt.Fprintln(c.Output.Writer, reply.text)
	if len(reply.extra) > 0 {
		fmt.Fprintln(c.Output.Writer)
		output.RenderKeyValue(c.Output.Writer, reply.extra)
	}
	return nil
}

// startSpinner shows a "Thinking..." spinner on a terminal until the returned
// function is called. It does nothing in verbose mode, which prints there too.
func (c *Context) startSpinner() (stop func()) {
	if c.Verbose || !isTerminal(os.Stderr) {
		return func() {}
	}
	const label = " Thinking..."
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		wait := 200 * time.Millisecond // a quick answer needs no spinner
		for frame := 0; ; frame++ {
			select {
			case <-done:
				if frame > 0 {
					fmt.Fprintf(os.Stderr, "\r%*s\r", len(label)+1, "")
				}
				return
			case <-time.After(wait):
				fmt.Fprintf(os.Stderr, "\r%c%s", `|/-\`[frame%4], label)
				wait = 120 * time.Millisecond
			}
		}
	})
	return func() {
		close(done)
		wg.Wait()
	}
}
