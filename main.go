package main

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"

	"github.com/alecthomas/kong"

	"github.com/sozercan/a365cli/internal/auth"
	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
	"github.com/sozercan/a365cli/internal/version"
)

// CLI is the top-level command structure.
type CLI struct {
	// Services
	Teams          commands.TeamsCmd          `cmd:"" help:"Microsoft Teams"`
	Mail           commands.MailCmd           `cmd:"" help:"Microsoft Mail" aliases:"email"`
	Calendar       commands.CalendarCmd       `cmd:"" help:"Microsoft Calendar" aliases:"cal"`
	Planner        commands.PlannerCmd        `cmd:"" help:"Microsoft Planner"`
	SharePoint     commands.SharePointCmd     `cmd:"" help:"SharePoint files and sites" name:"sharepoint" aliases:"sp"`
	SPLists        commands.SPListsCmd        `cmd:"" help:"SharePoint Lists" name:"sp-lists"`
	Me             commands.MeCmd             `cmd:"" help:"User profiles and org info"`
	Copilot        commands.CopilotCmd        `cmd:"" help:"Microsoft 365 Copilot"`
	Word           commands.WordCmd           `cmd:"" help:"Microsoft Word documents"`
	Excel          commands.ExcelCmd          `cmd:"" help:"Microsoft Excel workbooks"`
	Admin          commands.AdminCmd          `cmd:"" help:"M365 tenant administration"`
	Admin365       commands.Admin365Cmd       `cmd:"" help:"Admin365 agent and Copilot settings" name:"admin365"`
	Knowledge      commands.KnowledgeCmd      `cmd:"" help:"Federated knowledge sources"`
	NLWeb          commands.NLWebCmd          `cmd:"" help:"NLWeb natural language search" name:"nlweb"`
	OneDriveRemote commands.OneDriveRemoteCmd `cmd:"" help:"Personal OneDrive files" name:"onedrive-remote" aliases:"odr"`
	WebSearch      commands.WebSearchCmd      `cmd:"" help:"Web search" name:"websearch"`
	DASearch       commands.DASearchCmd       `cmd:"" help:"Declarative Agent search" name:"dasearch"`
	Triggers       commands.TriggersCmd       `cmd:"" help:"Event triggers and automation"`
	W365           commands.W365Cmd           `cmd:"" help:"Windows 365 for Agents sessions" name:"w365"`
	WorkIQ         commands.WorkIQCmd         `cmd:"" help:"Work IQ: Copilot answers and Microsoft Graph access" name:"workiq"`

	// Auth & utility
	Batch      batchCmd               `cmd:"" help:"Run read-only commands sequentially from JSON Lines on stdin"`
	Auth       commands.AuthCmd       `cmd:"" help:"Authentication"`
	Config     commands.ConfigCmd     `cmd:"" help:"Manage CLI configuration"`
	Completion commands.CompletionCmd `cmd:"" help:"Generate shell completion script"`

	// Dev tools (hidden from main help)
	API commands.APICmd `cmd:"" help:"API explorer for MCP servers (dev/debug)" hidden:""`

	// Output format
	Output string `help:"Output format: table, json, or tsv" enum:"table,json,tsv,," default:"" env:"A365_OUTPUT" short:"o"`
	JSON   bool   `help:"Shorthand for --output=json" hidden:"" xor:"output"`
	Plain  bool   `help:"Shorthand for --output=tsv" hidden:"" xor:"output"`

	// Safety flags
	Force   bool `help:"Skip confirmation prompts"`
	NoInput bool `help:"Never prompt; fail instead (CI mode)" name:"no-input"`
	DryRun  bool `help:"Preview write operations without executing" name:"dry-run"`

	// Connection
	Verbose  bool   `help:"Show MCP request/response for debugging" short:"v"`
	ClientID string `help:"Entra app client ID" env:"A365_CLIENT_ID"`
	TenantID string `help:"Entra tenant ID" env:"A365_TENANT_ID"`

	// Version flag
	Version kong.VersionFlag `help:"Show version" short:"V"`
}

// AfterApply refuses a list option that was given but is empty, as
// `--bcc "$BCC"` is when BCC is unset. Options tagged clearable take an empty
// list to mean "none".
func (c *CLI) AfterApply(parsed *kong.Context) error {
	for _, element := range parsed.Path {
		flag := element.Flag
		if flag != nil && flag.Target.Kind() == reflect.Slice && flag.Target.Len() == 0 && !flag.Tag.Has("clearable") {
			return fmt.Errorf("--%s: must not be empty; leave it out if it does not apply", flag.Name)
		}
	}
	return nil
}

// context applies the user's defaults to what the command line leaves open.
func (c *CLI) context(defaults *config.FileConfig) *commands.Context {
	tenant := cmp.Or(c.TenantID, defaults.TenantID)
	return &commands.Context{
		Ctx:      context.Background(),
		Gateway:  resolveGateway(os.Getenv("A365_ENDPOINT"), defaults.Endpoint, tenant),
		Tokens:   map[config.SignIn]mcp.TokenProvider{},
		Output:   &output.Formatter{Format: output.ParseFormat(c.format(defaults.Output)), Writer: os.Stdout},
		Verbose:  c.Verbose,
		ClientID: cmp.Or(c.ClientID, defaults.ClientID, config.DefaultClientID),
		TenantID: tenant,
		Force:    c.Force,
		NoInput:  c.NoInput,
		DryRun:   c.DryRun,
	}
}

func (c *CLI) format(fallback string) string {
	switch {
	case c.Output != "":
		return c.Output
	case c.JSON:
		return "json"
	case c.Plain:
		return "tsv"
	default:
		return fallback
	}
}

// commandScope tells Kong to skip unrelated command trees when the first
// argument unambiguously selects one. Never skip past flags (which may take
// values), and keep the full tree for completion and root diagnostics.
func commandScope(args []string) kong.Option {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return kong.IgnoreFields()
	}
	var ignore []string
	found := false
	for field := range reflect.TypeFor[CLI]().Fields() {
		if _, cmd := field.Tag.Lookup("cmd"); !cmd {
			continue
		}
		// Multi-word commands have an explicit name; TestCommandScope checks
		// every spelling against Kong's unfiltered model.
		name := cmp.Or(field.Tag.Get("name"), strings.ToLower(field.Name))
		aliases := strings.FieldsFunc(field.Tag.Get("aliases"), func(r rune) bool { return r == ',' || r == ' ' })
		if args[0] != name && !slices.Contains(aliases, args[0]) {
			ignore = append(ignore, field.Name)
			continue
		}
		if found || field.Type == reflect.TypeFor[commands.CompletionCmd]() {
			return kong.IgnoreFields()
		}
		found = true
	}
	if !found {
		return kong.IgnoreFields()
	}
	return kong.IgnoreFields(`^CLI\.(` + strings.Join(ignore, "|") + `)$`)
}

func main() {
	cli := CLI{}
	parsed := kong.Parse(&cli,
		commandScope(os.Args[1:]),
		kong.Name("a365"),
		kong.Description("CLI for Microsoft 365 via agent365 MCP servers"),
		kong.Vars{"version": version.Version + " (" + version.Commit + ")"},
		kong.ConfigureHelp(kong.HelpOptions{Compact: true}),
	)
	if err := parsed.Run(cli.context(config.LoadFileConfig())); err != nil {
		output.PrintError("%v", err)
		os.Exit(1)
	}
}

// resolveGateway decides where agent365 gateway requests go. override
// (A365_ENDPOINT) wins over the config file's endpoint. tenant is the sign-in
// tenant, from which the directory to route to follows.
func resolveGateway(override, configured, tenant string) config.Gateway {
	if err := config.ValidateEndpointURL(configured); err != nil {
		if override == "" {
			output.PrintError("ignoring invalid configured endpoint %q: %v", configured, err)
		}
		configured = ""
	}
	// An unreadable login is reported by the command that needs it.
	var loginTenant, loginDirectory string
	if login, err := auth.GatewayProfile("").Login(); err == nil {
		loginTenant, loginDirectory = login.RequestedTenant, login.TenantID
	}
	return config.Gateway{
		ServersURL:  cmp.Or(override, configured),
		DirectoryID: config.ResolveDirectoryID(tenant, loginTenant, loginDirectory),
	}
}
