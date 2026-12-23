package splists

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
)

// SPListsCmd groups all SharePoint Lists subcommands.
type SPListsCmd struct {
	Sites      SPLSitesCmd      `cmd:"" help:"Search for SharePoint sites"`
	Site       SPLSiteCmd       `cmd:"" help:"Get a site by hostname and path"`
	Subsites   SPLSubsitesCmd   `cmd:"" help:"List child sites"`
	Lists      SPLListsCmd      `cmd:"" help:"List SharePoint lists in a site"`
	Items      SPLItemsCmd      `cmd:"" help:"List items in a list"`
	Columns    SPLColumnsCmd    `cmd:"" help:"List columns in a list"`
	Create     SPLCreateCmd     `cmd:"" help:"Create a new list"`
	AddColumn  SPLAddColumnCmd  `cmd:"" name:"add-column" help:"Add a column to a list"`
	AddItem    SPLAddItemCmd    `cmd:"" name:"add-item" help:"Add an item to a list"`
	Update     SPLUpdateItemCmd `cmd:"" name:"update-item" help:"Update a list item"`
	EditCol    SPLEditColCmd    `cmd:"" name:"edit-column" help:"Edit a list column"`
	DeleteItem SPLDeleteItemCmd `cmd:"" name:"delete-item" help:"Delete a list item"`
	DeleteCol  SPLDeleteColCmd  `cmd:"" name:"delete-column" help:"Delete a list column"`
	GetItem    SPLGetItemCmd    `cmd:"" name:"get-item" help:"Get a single list item"`
	DeleteList SPLDeleteListCmd `cmd:"" name:"delete-list" help:"Delete a list"`
	ShareList  SPLShareListCmd  `cmd:"" name:"share-list" help:"Share a list with people"`
}

var spListsService = config.MustService("sp-lists")

// --- Sites ---

// SPLSitesCmd searches for SharePoint sites by name.
type SPLSitesCmd struct {
	Query string `help:"Full or partial site name or URL" required:""`
}

func (c *SPLSitesCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"search": c.Query}
	data, err := ctx.Read(spListsService, "searchSitesByName", "search sites", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- Site ---

// SPLSiteCmd resolves a SharePoint site by hostname and server-relative path.
type SPLSiteCmd struct {
	Hostname           string `arg:"" help:"Site hostname (e.g. contoso.sharepoint.com)"`
	ServerRelativePath string `arg:"" help:"Server-relative path (e.g. /sites/engineering)"`
}

func (c *SPLSiteCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(spListsService, "getSiteByPath", "get site", map[string]any{
		"hostname":           c.Hostname,
		"serverRelativePath": c.ServerRelativePath,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- Subsites ---

// SPLSubsitesCmd lists child sites of a SharePoint site.
type SPLSubsitesCmd struct {
	SiteID string `arg:"" help:"Site ID"`
}

func (c *SPLSubsitesCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(spListsService, "listSubsites", "list subsites", map[string]any{
		"siteId": c.SiteID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- Lists ---

// SPLListsCmd lists SharePoint lists in a site.
type SPLListsCmd struct {
	SiteID string `arg:"" help:"Site ID"`
}

func (c *SPLListsCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(spListsService, "listLists", "list lists", map[string]any{
		"siteId": c.SiteID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- Items ---

// SPLItemsCmd lists items in a SharePoint list.
type SPLItemsCmd struct {
	SiteID string `arg:"" help:"Site ID"`
	ListID string `arg:"" help:"List ID"`
}

func (c *SPLItemsCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(spListsService, "listListItems", "list items", map[string]any{
		"siteId": c.SiteID,
		"listId": c.ListID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- Columns ---

// SPLColumnsCmd lists columns in a SharePoint list.
type SPLColumnsCmd struct {
	SiteID string `arg:"" help:"Site ID"`
	ListID string `arg:"" help:"List ID"`
}

func (c *SPLColumnsCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(spListsService, "listListColumns", "list columns", map[string]any{
		"siteId": c.SiteID,
		"listId": c.ListID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- Create ---

// SPLCreateCmd creates a new SharePoint list.
type SPLCreateCmd struct {
	SiteID      string `arg:"" help:"Site ID"`
	DisplayName string `arg:"" help:"Display name for the new list"`
	Template    string `help:"List template (for example genericList, documentLibrary, or issueTracking)" default:"genericList"`
}

func (c *SPLCreateCmd) Run(ctx *commands.Context) error {
	template := c.Template
	if template == "" {
		template = "genericList"
	}
	args := map[string]any{
		"siteId":      c.SiteID,
		"displayName": c.DisplayName,
		"list": map[string]any{
			"template": template,
		},
	}

	return ctx.Execute(commands.Operation{
		Service: spListsService,
		Tool:    "createList",
		Args:    args,
		Action:  "sp-lists.create-list",
		Summary: fmt.Sprintf("create list %q in site %s", c.DisplayName, c.SiteID),
		Preview: map[string]any{
			"siteId":      c.SiteID,
			"displayName": c.DisplayName,
			"template":    template,
		},
		Done: "List created",
	})
}

// --- AddColumn ---

// SPLAddColumnCmd adds a column to a SharePoint list.
type SPLAddColumnCmd struct {
	SiteID         string `arg:"" help:"Site ID"`
	ListID         string `arg:"" help:"List ID"`
	Name           string `arg:"" help:"API/static column name (no spaces)"`
	ColumnType     string `arg:"" help:"Column type" enum:"boolean,choice,dateTime,hyperlinkOrPicture,lookup,number,personOrGroup,text"`
	ColumnSettings string `help:"Column type settings as a JSON object (choice columns require a choices array)" optional:""`
}

func (c *SPLAddColumnCmd) Run(ctx *commands.Context) error {
	settings := map[string]any{}
	if c.ColumnSettings != "" {
		if err := json.Unmarshal([]byte(c.ColumnSettings), &settings); err != nil {
			return fmt.Errorf("invalid column settings JSON: %w", err)
		}
		if settings == nil {
			return fmt.Errorf("column settings must be a JSON object")
		}
	}
	if c.ColumnType == "choice" {
		choices, ok := settings["choices"].([]any)
		if !ok || len(choices) == 0 {
			return fmt.Errorf("choice column settings must include a non-empty choices array")
		}
		seen := make(map[string]struct{}, len(choices))
		for _, value := range choices {
			choice, ok := value.(string)
			if !ok || strings.TrimSpace(choice) == "" {
				return fmt.Errorf("choice column settings must contain only non-empty strings")
			}
			if _, duplicate := seen[choice]; duplicate {
				return fmt.Errorf("choice column settings must contain unique choices")
			}
			seen[choice] = struct{}{}
		}
	}

	args := map[string]any{
		"siteId":     c.SiteID,
		"listId":     c.ListID,
		"name":       c.Name,
		c.ColumnType: settings,
	}

	return ctx.Execute(commands.Operation{
		Service: spListsService,
		Tool:    "createListColumn",
		Args:    args,
		Action:  "sp-lists.add-column",
		Summary: fmt.Sprintf("add column %q (type %s) to list %s in site %s", c.Name, c.ColumnType, c.ListID, c.SiteID),
		Preview: map[string]any{
			"siteId":      c.SiteID,
			"listId":      c.ListID,
			"name":        c.Name,
			"columnType":  c.ColumnType,
			"settingsSet": c.ColumnSettings != "",
		},
		Done: "Column added",
	})
}

// --- AddItem ---

// SPLAddItemCmd adds an item to a SharePoint list.
type SPLAddItemCmd struct {
	SiteID string `arg:"" help:"Site ID"`
	ListID string `arg:"" help:"List ID"`
	Fields string `arg:"" help:"Item fields as JSON object (e.g. '{\"Title\":\"My Item\"}')"`
}

func (c *SPLAddItemCmd) Run(ctx *commands.Context) error {
	var fields map[string]any
	if err := json.Unmarshal([]byte(c.Fields), &fields); err != nil {
		return fmt.Errorf("invalid fields JSON: %w", err)
	}
	if len(fields) == 0 {
		return fmt.Errorf("fields must contain at least one property")
	}

	args := map[string]any{
		"siteId": c.SiteID,
		"listId": c.ListID,
		"fields": fields,
	}

	return ctx.Execute(commands.Operation{
		Service: spListsService,
		Tool:    "createListItem",
		Args:    args,
		Action:  "sp-lists.add-item",
		Summary: fmt.Sprintf("add item to list %s in site %s", c.ListID, c.SiteID),
		Preview: map[string]any{
			"siteId":     c.SiteID,
			"listId":     c.ListID,
			"fieldCount": len(fields),
		},
		Done: "Item added",
	})
}

// --- UpdateItem ---

// SPLUpdateItemCmd updates a list item's fields.
type SPLUpdateItemCmd struct {
	SiteID  string            `arg:"" help:"Site ID"`
	ListID  string            `arg:"" help:"List ID"`
	ItemID  string            `arg:"" help:"Item ID"`
	Fields  string            `help:"Updated fields as a JSON object" required:""`
	IfMatch commands.NonEmpty `help:"Optional ETag for concurrency control (use * to force the update)" optional:""`
}

func (c *SPLUpdateItemCmd) Run(ctx *commands.Context) error {
	if c.Fields == "" {
		return fmt.Errorf("--fields is required")
	}

	var fields map[string]any
	if err := json.Unmarshal([]byte(c.Fields), &fields); err != nil {
		return fmt.Errorf("invalid fields JSON: %w", err)
	}
	if len(fields) == 0 {
		return fmt.Errorf("fields must contain at least one property")
	}

	args := map[string]any{
		"siteId": c.SiteID,
		"listId": c.ListID,
		"itemId": c.ItemID,
		"fields": fields,
	}
	commands.SetNonEmpty(args, "ifMatch", c.IfMatch)

	return ctx.Execute(commands.Operation{
		Service: spListsService,
		Tool:    "updateListItem",
		Args:    args,
		Action:  "sp-lists.update-item",
		Summary: fmt.Sprintf("update item %s in list %s (site %s)%s", c.ItemID, c.ListID, c.SiteID, commands.IfUnchanged(c.IfMatch)),
		Preview: map[string]any{
			"siteId":     c.SiteID,
			"listId":     c.ListID,
			"itemId":     c.ItemID,
			"ifMatch":    string(c.IfMatch),
			"fieldCount": len(fields),
		},
		Done: "Item updated",
	})
}

// --- EditCol ---

// SPLEditColCmd edits (updates) a list column.
type SPLEditColCmd struct {
	SiteID   string            `arg:"" help:"Site ID"`
	ListID   string            `arg:"" help:"List ID"`
	ColumnID string            `arg:"" help:"Column ID"`
	Name     commands.NonEmpty `help:"New user-facing display name" optional:""`
}

func (c *SPLEditColCmd) Run(ctx *commands.Context) error {
	args, err := commands.Changes(map[string]any{
		"siteId":   c.SiteID,
		"listId":   c.ListID,
		"columnId": c.ColumnID,
	}, func(args map[string]any) {
		commands.SetNonEmpty(args, "displayName", c.Name)
	}, "--name")
	if err != nil {
		return err
	}

	return ctx.Execute(commands.Operation{
		Service: spListsService,
		Tool:    "editListColumn",
		Args:    args,
		Action:  "sp-lists.edit-column",
		Summary: fmt.Sprintf("edit column %s in list %s (site %s)", c.ColumnID, c.ListID, c.SiteID),
		Preview: map[string]any{
			"siteId":         c.SiteID,
			"listId":         c.ListID,
			"columnId":       c.ColumnID,
			"newDisplayName": string(c.Name),
		},
		Done: "Column updated",
	})
}

// --- DeleteItem ---

// SPLDeleteItemCmd deletes a list item. This is a destructive operation.
type SPLDeleteItemCmd struct {
	SiteID  string            `arg:"" help:"Site ID"`
	ListID  string            `arg:"" help:"List ID"`
	ItemID  string            `arg:"" help:"Item ID"`
	IfMatch commands.NonEmpty `help:"Optional ETag for concurrency control" optional:""`
}

func (c *SPLDeleteItemCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"siteId": c.SiteID,
		"listId": c.ListID,
		"itemId": c.ItemID,
	}
	commands.SetNonEmpty(args, "ifMatch", c.IfMatch)

	return ctx.Execute(commands.Operation{
		Service: spListsService,
		Tool:    "deleteListItem",
		Args:    args,
		Action:  "sp-lists.delete-item",
		Summary: fmt.Sprintf("delete item %s from list %s (site %s)%s", c.ItemID, c.ListID, c.SiteID, commands.IfUnchanged(c.IfMatch)),
		Preview: map[string]any{
			"siteId":  c.SiteID,
			"listId":  c.ListID,
			"itemId":  c.ItemID,
			"ifMatch": string(c.IfMatch),
		},
		Done: "Item deleted",
	})
}

// --- DeleteCol ---

// SPLDeleteColCmd deletes a list column. This is a destructive operation.
type SPLDeleteColCmd struct {
	SiteID   string `arg:"" help:"Site ID"`
	ListID   string `arg:"" help:"List ID"`
	ColumnID string `arg:"" help:"Column ID"`
}

func (c *SPLDeleteColCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"siteId":   c.SiteID,
		"listId":   c.ListID,
		"columnId": c.ColumnID,
	}

	return ctx.Execute(commands.Operation{
		Service: spListsService,
		Tool:    "deleteListColumn",
		Args:    args,
		Action:  "sp-lists.delete-column",
		Summary: fmt.Sprintf("delete column %s from list %s (site %s)", c.ColumnID, c.ListID, c.SiteID),
		Preview: map[string]any{
			"siteId":   c.SiteID,
			"listId":   c.ListID,
			"columnId": c.ColumnID,
		},
		Done: "Column deleted",
	})
}
