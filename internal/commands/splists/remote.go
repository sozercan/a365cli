package splists

import (
	"fmt"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
)

// spRemoteEndpoint serves list operations the SharePoint Lists server lacks:
// reading one item, deleting a list, and sharing a list.
func spRemoteEndpoint() string {
	return config.Endpoint("sp-remote")
}

// SPLGetItemCmd gets a single list item.
type SPLGetItemCmd struct {
	SiteID string `arg:"" help:"Site ID"`
	ListID string `arg:"" help:"List ID"`
	ItemID string `arg:"" help:"Item ID"`
}

func (c *SPLGetItemCmd) Run(ctx *commands.Context) error {
	data, err := ctx.CallToolData(spRemoteEndpoint(), "getListItem", "get item", map[string]any{
		"siteId": c.SiteID,
		"listId": c.ListID,
		"itemId": c.ItemID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// SPLDeleteListCmd deletes a list.
type SPLDeleteListCmd struct {
	SiteID string `arg:"" help:"Site ID"`
	ListID string `arg:"" help:"List ID"`
	ETag   string `name:"etag" help:"Only delete if the list still has this ETag" optional:""`
}

func (c *SPLDeleteListCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"siteId": c.SiteID,
		"listId": c.ListID,
	}
	if c.ETag != "" {
		args["etag"] = c.ETag
	}
	action := fmt.Sprintf("delete list %s (site %s)", c.ListID, c.SiteID)

	if ctx.DryRun {
		return ctx.ValidateDryRun(spRemoteEndpoint(), "deleteList", action,
			map[string]any{
				"action": "sp-lists.delete-list",
				"siteId": c.SiteID,
				"listId": c.ListID,
			},
			args,
		)
	}
	if err := ctx.Confirm(action); err != nil {
		return err
	}

	data, err := ctx.CallToolData(spRemoteEndpoint(), "deleteList", "delete list", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("List deleted", data)
}

// SPLShareListCmd invites people to a list.
type SPLShareListCmd struct {
	ListID   string   `arg:"" help:"List ID"`
	To       []string `help:"Recipient email (repeatable)" required:""`
	Role     string   `help:"read (view), contribute (edit items), or edit (edit lists and items)" enum:"read,contribute,edit" default:"read"`
	SiteURL  string   `name:"site-url" help:"URL of the site containing the list (default: root site)" optional:""`
	NoNotify bool     `help:"Grant access without sending an email" optional:""`
}

func (c *SPLShareListCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"listId":          c.ListID,
		"recipientEmails": c.To,
		"role":            c.Role,
	}
	if c.SiteURL != "" {
		args["siteUrl"] = c.SiteURL
	}
	if c.NoNotify {
		args["sendEmail"] = false
	}

	if ctx.DryRun {
		return ctx.ValidateDryRun(spRemoteEndpoint(), "sendInviteForList",
			fmt.Sprintf("grant %s access on list %s to %d recipient(s)", c.Role, c.ListID, len(c.To)),
			map[string]any{
				"action":     "sp-lists.share-list",
				"listId":     c.ListID,
				"recipients": len(c.To),
				"role":       c.Role,
				"notify":     !c.NoNotify,
			},
			args,
		)
	}

	data, err := ctx.CallToolData(spRemoteEndpoint(), "sendInviteForList", "share list", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("List shared", data)
}
