package commands

import (
	"fmt"
	"strings"
	"testing"
)

func TestFindAgent(t *testing.T) {
	agents := catalog{list: "a365 copilot agents", agents: []agent{
		{Name: "Budget Bot", ID: "budget", TitleID: "title-budget"},
		{Name: "Case Match", ID: "case-id", TitleID: "title-case"},
		{Name: "Project Pilot", ID: "project-pilot", TitleID: "title-project"},
		{Name: "Title Prefix", ID: "id-123", TitleID: "tp-001"},
		{Name: "Shared One", ID: "shared", TitleID: "title-shared-1"},
		{Name: "Shared Two", ID: "shared", TitleID: "title-shared-2"},
		{Name: "No ID", TitleID: "title-missing"},
		{Name: "Twin", ID: "twin-a"},
		{Name: "Twin", ID: "twin-b"},
	}}
	for query, want := range map[string]string{
		"Budget Bot": "budget", "case match": "case-id", " budget ": "budget", "tp-001": "id-123", "proj": "project-pilot", "tp-": "id-123",
	} {
		if got, err := agents.find(query); err != nil || got != want {
			t.Errorf("find(%q) = %q, %v; want %q", query, got, err, want)
		}
	}
	for query, want := range map[string]string{
		"Twin":    "ambiguous; matches: Twin [twin-a], Twin [twin-b]",
		"title-s": "shared by 2 agents (Shared One [shared], Shared Two [shared])",
		"shared":  "shared by 2 agents",
		"No ID":   "has no ID",
		"udget":   "Suggestions: Budget Bot [budget]",
		"nobody":  "available: Budget Bot [budget], Case Match [case-id], ",
	} {
		if got, err := agents.find(query); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("find(%q) = %q, %v; want an error with %q", query, got, err, want)
		}
	}
}

func TestCopilotAgents(t *testing.T) {
	agents, rows := copilotAgents([]object{
		{"titleId": "title-gamma", "name": "Gamma", "selector": "gamma", "developerName": "Contoso", "version": 2.0},
		{"titleId": "title-alpha", "name": "Alpha", "selector": "shared", "description": "first"},
		{"titleId": "title-alpha", "name": "Alpha again", "selector": "shared", "description": "repeated"},
		{"titleId": "title-beta", "titleName": "Beta", "agentId": "shared"},
		// A title is a package; the agents in it are different agents.
		{"titleId": "title-many", "name": "Many A"},
		{"titleId": "title-many", "name": "Many B"},
		{"description": "nothing to call it by"},
	})
	if len(agents.agents) != 5 {
		t.Errorf("agents = %+v, want five", agents.agents)
	}
	var got []string
	for _, row := range rows {
		got = append(got, fmt.Sprint(row["name"], " ", row["selector"], " ", row["status"], " ", row["sharedSelectorCount"], " ", row["targetable"]))
	}
	want := "Alpha shared shared 2 false|Beta shared shared 2 false|Gamma gamma ok 1 true|Many A  missing 0 false|Many B  missing 0 false"
	if strings.Join(got, "|") != want {
		t.Errorf("rows = %s\nwant   %s", strings.Join(got, "|"), want)
	}
	if rows[0]["description"] != "first" || rows[1]["titleName"] != "Beta" || rows[2]["developerName"] != "Contoso" || rows[2]["version"] != "2" {
		t.Errorf("rows = %v, want what the catalog says", rows)
	}
}
