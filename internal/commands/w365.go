package commands

import "errors"

// W365Cmd groups Windows 365 for Agents computer-use session subcommands.
type W365Cmd struct {
	Start Tool[newSession] `cmd:"" help:"Start a Cloud PC session" tool:"mcp_W365ComputerUse_StartSession" summary:"start a W365 session" done:"Session started" result:""`
	Get   Tool[sessionRef] `cmd:"" help:"Get session details" tool:"mcp_W365ComputerUse_GetSessionDetails" summary:"get session"`
	End   Tool[sessionRef] `cmd:"" help:"End a session and release its Cloud PC" tool:"mcp_W365ComputerUse_EndSession" summary:"end W365 session {sessionId}" done:"Session ended"`
}

type sessionRef struct {
	SessionID string `arg:"" help:"Session ID from start" json:"sessionId" preview:"sessionId"`
}

// newSession describes a session. All but Kind are properties of it.
type newSession struct {
	Kind    string   `help:"Session kind: local, human, or agentic (default: the environment's default)" json:"-" enum:"local,human,agentic," default:"" preview:"kind"`
	Width   int      `help:"Display width in pixels" json:"displayWidth,omitempty"`
	Height  int      `help:"Display height in pixels" json:"displayHeight,omitempty"`
	Browser string   `help:"Browser mode: chromium or legacy" json:"browserMode,omitempty" enum:"chromium,legacy," default:""`
	Pool    NonEmpty `help:"Assigned pool ID (requires --kind)" json:"poolId,omitempty"`
}

func (s *newSession) prepare(op *Operation) error {
	if s.Pool != "" && s.Kind == "" {
		return errors.New("--pool requires --kind")
	}
	if s.Width < 0 || s.Height < 0 {
		return errors.New("--width and --height must be positive")
	}
	properties := op.Args
	op.Args, op.Preview["properties"] = object{}, properties
	if s.Kind != "" {
		op.Args["sessionKind"] = s.Kind
	}
	if len(properties) > 0 {
		op.Args["sessionProperties"] = properties
	}
	return nil
}
