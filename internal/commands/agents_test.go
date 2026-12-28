package commands

import (
	"fmt"
	"slices"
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

func TestCopilotAgentsIdentityAndOrder(t *testing.T) {
	agents, rows := copilotAgents([]object{
		{"name": "Twin", "selector": "z", "titleId": "pkg"},
		{"name": "Rename", "agentId": " z ", "titleId": "pkg"},
		{"name": "twin", "selector": "a", "titleId": "PKG"},
		{"name": "Twin", "selector": "Z", "titleId": "pkg"},
		{"name": "Twin", "selector": "z"},
		{"name": "Twin", "agentId": "z"},
		{"name": "twin", "selector": "z"},
		{"name": "Alpha"}, {"titleName": " Alpha "},
		{"name": "Alpha", "titleId": "pkg"}, {"name": "Alpha", "titleId": "pkg"},
	})
	// Lookup stays in input order. A name distinguishes agents if either ID is missing.
	want := []agent{
		{Name: "Twin", ID: "z", TitleID: "pkg"},
		{Name: "twin", ID: "a", TitleID: "PKG"},
		{Name: "Twin", ID: "Z", TitleID: "pkg"},
		{Name: "Twin", ID: "z"}, {Name: "twin", ID: "z"},
		{Name: "Alpha"}, {Name: "Alpha", TitleID: "pkg"},
	}
	if !slices.Equal(agents.agents, want) {
		t.Fatalf("agents = %+v, want %+v", agents.agents, want)
	}
	// Listing sorts by lowercased name and title, retaining input order for ties.
	var got []string
	for _, row := range rows {
		got = append(got, fmt.Sprintf("%s/%s/%s", row["name"], row["titleId"], row["selector"]))
		if row["sharedSelector"] != (row["selector"] == "z") || row["sharedSelectorCount"] != agents.uses(row["selector"].(string)) {
			t.Errorf("wrong selector usage: %v", row)
		}
	}
	if !slices.Equal(got, []string{"Alpha//", "Alpha/pkg/", "Twin//z", "twin//z", "Twin/pkg/z", "twin/PKG/a", "Twin/pkg/Z"}) {
		t.Errorf("unexpected listing order: %v", got)
	}
}

func BenchmarkCopilotAgents(b *testing.B) {
	for _, n := range []int{20, 500, 2000, 10000} {
		b.Run(fmt.Sprintf("rows=%d", n), func(b *testing.B) {
			rows := make([]object, n)
			for i := range rows {
				rows[i] = object{
					"titleId":     fmt.Sprintf("package-%06d", i),
					"name":        fmt.Sprintf("Research Assistant %06d", (i*7919)%n),
					"selector":    fmt.Sprintf("agent-%06d", i),
					"description": strings.Repeat("Description ", 8),
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				agents, described := copilotAgents(rows)
				if len(agents.agents) != n || len(described) != n {
					b.Fatalf("got %d agents, %d descriptions; want %d each", len(agents.agents), len(described), n)
				}
			}
		})
	}
}
