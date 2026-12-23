package me

import (
	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/output"
)

// MeCmd groups user/profile subcommands.
type MeCmd struct {
	Whoami  MeWhoamiCmd  `cmd:"" help:"Get your own profile details"`
	Get     MeGetCmd     `cmd:"" help:"Get a user's details by UPN or ID"`
	Search  MeSearchCmd  `cmd:"" help:"Search for multiple users"`
	Manager MeManagerCmd `cmd:"" help:"Get a user's manager"`
	Reports MeReportsCmd `cmd:"" help:"Get a user's direct reports"`
}

var meService = config.MustService("me")

// MeWhoamiCmd gets your own profile.
type MeWhoamiCmd struct{}

func (c *MeWhoamiCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(meService, "GetMyDetails", "get my details", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// MeGetCmd gets a user's details.
type MeGetCmd struct {
	User string `arg:"" help:"User UPN (email) or ID"`
}

func (c *MeGetCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(meService, "GetUserDetails", "get user", map[string]any{
		"userIdentifier": c.User,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// MeSearchCmd searches for multiple users.
type MeSearchCmd struct {
	Query []string `arg:"" help:"Search values (names, emails, or IDs)"`
}

func (c *MeSearchCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(meService, "GetMultipleUsersDetails", "search users", map[string]any{
		"searchValues": c.Query,
	})
	if err != nil {
		return err
	}

	return ctx.Output.PrintListFromData("users", output.UserColumns, data, 0)
}

// MeManagerCmd gets a user's manager.
type MeManagerCmd struct {
	User commands.NonEmpty `arg:"" optional:"" help:"User UPN (email) or ID (default: you)"`
}

func (c *MeManagerCmd) Run(ctx *commands.Context) error {
	args := map[string]any{}
	commands.SetNonEmpty(args, "userId", c.User)
	data, err := ctx.Read(meService, "GetManagerDetails", "get manager", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// MeReportsCmd gets a user's direct reports.
type MeReportsCmd struct {
	User commands.NonEmpty `arg:"" optional:"" help:"User UPN (email) or ID (default: you)"`
}

func (c *MeReportsCmd) Run(ctx *commands.Context) error {
	args := map[string]any{}
	commands.SetNonEmpty(args, "userId", c.User)
	data, err := ctx.Read(meService, "GetDirectReportsDetails", "get reports", args)
	if err != nil {
		return err
	}

	return ctx.Output.PrintListFromData("directReports", output.UserColumns, data, 0)
}
