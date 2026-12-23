package admin

import (
	"fmt"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
)

// AdminCmd groups M365 admin subcommands.
type AdminCmd struct {
	SearchUsers  AdminSearchUsersCmd  `cmd:"" name:"search-users" help:"Search for users in the tenant"`
	ListLicenses AdminListLicensesCmd `cmd:"" name:"list-licenses" help:"List available licenses"`
	SetLicense   AdminSetLicenseCmd   `cmd:"" name:"set-license" help:"Add or remove licenses for a user"`
}

var adminService = config.MustService("admin")

// AdminSearchUsersCmd searches for users in the tenant.
type AdminSearchUsersCmd struct {
	Query string `arg:"" help:"Search term (name, email, etc.)"`
}

func (c *AdminSearchUsersCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(adminService, "mcp_Admin365_SearchUserTools", "search users", map[string]any{
		"searchTerm":       c.Query,
		"ConsistencyLevel": "eventual", // the only value; the server requires it anyway
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// AdminListLicensesCmd lists available licenses.
type AdminListLicensesCmd struct{}

func (c *AdminListLicensesCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(adminService, "mcp_Admin365_ListLicenseTools", "list licenses", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// AdminSetLicenseCmd adds or removes licenses for a user.
type AdminSetLicenseCmd struct {
	UserID         string   `arg:"" help:"User UPN (email)"`
	AddLicenses    []string `help:"License SKU IDs to add" name:"add" optional:""`
	RemoveLicenses []string `help:"License SKU IDs to remove" name:"remove" optional:""`
}

func (c *AdminSetLicenseCmd) Run(ctx *commands.Context) error {
	if len(c.AddLicenses) == 0 && len(c.RemoveLicenses) == 0 {
		return fmt.Errorf("nothing to update; pass --add or --remove")
	}
	addList := make([]map[string]any, 0, len(c.AddLicenses))
	for _, sku := range c.AddLicenses {
		addList = append(addList, map[string]any{"skuId": sku})
	}

	removeList := append([]string(nil), c.RemoveLicenses...)
	if removeList == nil {
		removeList = []string{}
	}

	args := map[string]any{
		"userId":         c.UserID,
		"addLicenses":    addList,
		"removeLicenses": removeList,
	}

	return ctx.Execute(commands.Operation{
		Service: adminService,
		Tool:    "mcp_Admin365_LicenseMgmtTools",
		Args:    args,
		Action:  "admin.set-license",
		Summary: fmt.Sprintf("add %d and remove %d license(s) for user %s", len(c.AddLicenses), len(c.RemoveLicenses), c.UserID),
		Preview: map[string]any{
			"userId":             c.UserID,
			"addLicenseCount":    len(c.AddLicenses),
			"removeLicenseCount": len(c.RemoveLicenses),
		},
		Done: "Licenses updated",
	})
}
