package mcp

import "testing"

func TestToolCallError(t *testing.T) {
	for _, tt := range []struct {
		texts   []string
		isError bool
		want    string // empty for no error
	}{
		{texts: []string{`{"teams":[]}`}},
		{texts: []string{"Message sent successfully."}},
		{
			texts: []string{"Error: Error executing tool: Unknown argument: 'userId' for tool 'ListTeams'.\r\nCorrelationId: x", "CorrelationId: x"},
			want:  "Error executing tool: Unknown argument: 'userId' for tool 'ListTeams'.\nCorrelationId: x",
		},
		{texts: []string{"Error executing tool: upstream unavailable."}, want: "Error executing tool: upstream unavailable."},
		{texts: []string{"Error:\nERROR EXECUTING TOOL: x"}, want: "ERROR EXECUTING TOOL: x"},
		{texts: []string{"Mailbox not found."}, isError: true, want: "Mailbox not found."},
		{texts: []string{"Error: first\nError: second"}, isError: true, want: "first\nError: second"},
		{isError: true, want: "tool ListTeams reported an error"},
	} {
		result := &Result{IsError: tt.isError}
		for _, text := range tt.texts {
			result.Content = append(result.Content, Content{Type: "text", Text: text})
		}
		got := ""
		if err := toolCallError("ListTeams", result); err != nil {
			got = err.Error()
		}
		if got != tt.want {
			t.Errorf("%q: %q, want %q", tt.texts, got, tt.want)
		}
	}
}
