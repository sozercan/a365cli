package commands

// NLWebCmd groups NLWeb search subcommands.
type NLWebCmd struct {
	Ask Tool[struct {
		Query string `arg:"" help:"Natural language question" json:"query"`
	}] `cmd:"" help:"Ask a natural language question" tool:"ask" summary:"ask"`
	Who Tool[struct {
		Query string `arg:"" help:"People search query" json:"query"`
	}] `cmd:"" help:"Find people related to a query" tool:"who" summary:"who"`
	Sites Tool[struct{}] `cmd:"" help:"List available NLWeb sites" tool:"list_sites" summary:"list sites"`
}

// WebSearchCmd groups Web Search subcommands.
type WebSearchCmd struct {
	Search Tool[struct {
		Query string   `arg:"" help:"Search query" json:"query"`
		URLs  []string `arg:"" help:"URLs to search" json:"urls" name:"urls"`
	}] `cmd:"" help:"Search the web" tool:"SearchWeb" summary:"search web"`
}

// DASearchCmd groups Declarative Agent Search subcommands.
type DASearchCmd struct {
	Agents Tool[struct{}] `cmd:"" help:"List available M365 Copilot agents (raw DASearch output)" tool:"M365_Copilot_Get_Available_Agents" summary:"list agents"`
}
