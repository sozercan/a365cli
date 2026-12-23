package splists

import (
	"fmt"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
)

// spRemoteEndpoint serves list operations the SharePoint Lists server lacks:
// reading one item, deleting a list, and sharing a list.
var spRemoteService = config.MustService("sp-remote")

// SPLGetItemCmd gets a single list item.
type SPLGetItemCmd struct {
	SiteID string `arg:"" help:"Site ID"`
	ListID string `arg:"" help:"List ID"`
	ItemID string `arg:"" help:"Item ID"`
}

func (c *SPLGetItemCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(spRemoteService, "getListItem", "get item", map[string]any{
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
	SiteID string            `arg:"" help:"Site ID"`
	ListID string            `arg:"" help:"List ID"`
	ETag   commands.NonEmpty `name:"etag" help:"Only delete if the list still has this ETag" optional:""`
}

func (c *SPLDeleteListCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"siteId": c.SiteID,
		"listId": c.ListID,
	}
	commands.SetNonEmpty(args, "etag", c.ETag)
	action := fmt.Sprintf("delete list %s (site %s)%s", c.ListID, c.SiteID, commands.IfUnchanged(c.ETag))

	return ctx.Execute(commands.Operation{
		Service: spRemoteService,
		Tool:    "deleteList",
		Args:    args,
		Action:  "sp-lists.delete-list",
		Summary: action,
		Preview: map[string]any{
			"siteId": c.SiteID,
			"listId": c.ListID,
			"etag":   string(c.ETag),
		},
		Done: "List deleted",
	})
}

// SPLShareListCmd invites people to a list.
type SPLShareListCmd struct {
	ListID   string            `arg:"" help:"List ID"`
	To       []string          `help:"Recipient email (repeatable)" required:""`
	Role     string            `help:"read (view), contribute (edit items), or edit (edit lists and items)" enum:"read,contribute,edit" default:"read"`
	SiteURL  commands.NonEmpty `name:"site-url" help:"URL of the site containing the list (default: root site)" optional:""`
	NoNotify bool              `help:"Grant access without sending an email" optional:""`
}

func (c *SPLShareListCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"listId":          c.ListID,
		"recipientEmails": c.To,
		"role":            c.Role,
	}
	commands.SetNonEmpty(args, "siteUrl", c.SiteURL)
	if c.NoNotify {
		args["sendEmail"] = false
	}

	site := string(c.SiteURL)
	if site == "" {
		site = "the root site"
	}
	return ctx.Execute(commands.Operation{
		Service: spRemoteService,
		Tool:    "sendInviteForList",
		Args:    args,
		Action:  "sp-lists.share-list",
		Summary: fmt.Sprintf("grant %s access on list %s in %s to %d recipient(s)", c.Role, c.ListID, site, len(c.To)),
		Preview: map[string]any{
			"listId":     c.ListID,
			"recipients": len(c.To),
			"role":       c.Role,
			"notify":     !c.NoNotify,
		},
		Done: "List shared",
	})
}
