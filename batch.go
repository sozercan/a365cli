package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/alecthomas/kong"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/output"
)

type batchCmd struct{}

func (*batchCmd) Run(ctx *commands.Context) error {
	return runBatch(ctx, os.Stdin)
}

type batchResult struct {
	Line   int             `json:"line"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

func runBatch(parent *commands.Context, input io.Reader) error {
	var buf bytes.Buffer
	ctx := &commands.Context{
		Ctx: parent.Ctx, Gateway: parent.Gateway, Tokens: parent.Tokens,
		ClientID: parent.ClientID, TenantID: parent.TenantID, Verbose: parent.Verbose,
		NoInput: true, ReadOnly: true,
		Output: &output.Formatter{Format: output.FormatJSON, Writer: &buf},
	}
	out := json.NewEncoder(parent.Output.Writer)
	in := bufio.NewScanner(input)
	const lineLimit = 1 << 20
	in.Buffer(nil, lineLimit+2) // Allow room for CRLF.
	in.Split(batchLine)
	line, failed := 0, 0
	for in.Scan() {
		line++
		if len(in.Bytes()) >= lineLimit {
			return fmt.Errorf("read batch line %d: input must be under 1 MiB", line)
		}
		buf.Reset()
		item := batchResult{Line: line}
		if err := runBatchLine(ctx, in.Bytes()); err != nil {
			item.Error = err.Error()
			failed++
		} else {
			item.Result = buf.Bytes()
		}
		if err := out.Encode(item); err != nil {
			return fmt.Errorf("write batch line %d: %w", line, err)
		}
	}
	if err := in.Err(); err != nil {
		return fmt.Errorf("read batch line %d: %w", line+1, err)
	}
	if failed > 0 {
		return fmt.Errorf("batch: %d of %d commands failed", failed, line)
	}
	return nil
}

// Unlike bufio.ScanLines, count a lone CR at EOF as part of the payload.
func batchLine(data []byte, atEOF bool) (int, []byte, error) {
	if atEOF && len(data) > 0 && bytes.IndexByte(data, '\n') < 0 {
		return len(data), data, nil
	}
	return bufio.ScanLines(data, atEOF)
}

func runBatchLine(ctx *commands.Context, line []byte) error {
	var request map[string][]any
	if err := json.Unmarshal(line, &request); err != nil {
		return err
	}
	if len(request) != 1 || len(request["args"]) == 0 {
		return errors.New("expected an object with just a non-empty args array")
	}
	args := make([]string, len(request["args"]))
	for i, arg := range request["args"] {
		s, ok := arg.(string)
		if !ok {
			return errors.New("args must contain only strings")
		}
		args[i] = s
	}

	// A fresh parser isolates flags and argument values. Only the outer
	// command owns the sign-in, output mode and process-level help/version.
	parser, err := kong.New(&CLI{}, commandScope(args), kong.NoDefaultHelp(),
		kong.IgnoreFields(`^CLI\.(Output|JSON|Plain|Force|NoInput|DryRun|Verbose|ClientID|TenantID|Version)$`))
	if err != nil {
		return err
	}
	parsed, err := parser.Parse(args)
	if err != nil {
		return err
	}
	// Tool commands pass through the read-only operation guard. Other
	// handlers can have local effects, so allow only specific readers.
	cmd := parsed.Selected()
	switch cmd.Target.Addr().Interface().(type) {
	case *commands.APIToolsCmd, *commands.APIDiscoverCmd, *commands.CopilotAgentsCmd:
	default:
		if !cmd.Tag.Has("tool") {
			return fmt.Errorf("%s is not supported in batch", cmd.Path())
		}
	}
	return parsed.Run(ctx)
}
