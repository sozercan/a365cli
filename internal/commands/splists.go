package commands

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// SPListsCmd groups all SharePoint Lists subcommands. The SharePoint Lists
// server cannot read one item, delete a list, or share one; the SharePoint
// Remote server can.
type SPListsCmd struct {
	Sites Tool[struct {
		Query string `help:"Full or partial site name or URL" json:"search" required:""`
	}] `cmd:"" help:"Search for SharePoint sites" tool:"searchSitesByName" summary:"search sites"`
	Site Tool[struct {
		Hostname           string `arg:"" help:"Site hostname (e.g. contoso.sharepoint.com)" json:"hostname"`
		ServerRelativePath string `arg:"" help:"Server-relative path (e.g. /sites/engineering)" json:"serverRelativePath"`
	}] `cmd:"" help:"Get a site by hostname and path" tool:"getSiteByPath" summary:"get site"`
	Subsites  Tool[siteRef]   `cmd:"" help:"List child sites" tool:"listSubsites" summary:"list subsites"`
	Lists     Tool[siteRef]   `cmd:"" help:"List SharePoint lists in a site" tool:"listLists" summary:"list lists"`
	Items     Tool[listRef]   `cmd:"" help:"List items in a list" tool:"listListItems" summary:"list items"`
	Columns   Tool[listRef]   `cmd:"" help:"List columns in a list" tool:"listListColumns" summary:"list columns"`
	Create    Tool[newList]   `cmd:"" help:"Create a new list" tool:"createList" action:"sp-lists.create-list" summary:"create list {displayName:q} in site {siteId}" done:"List created"`
	AddColumn Tool[newColumn] `cmd:"" name:"add-column" help:"Add a column to a list" tool:"createListColumn" summary:"add column {name:q} (type {columnType}) to list {listId} in site {siteId}" done:"Column added"`
	AddItem   Tool[newItem]   `cmd:"" name:"add-item" help:"Add an item to a list" tool:"createListItem" summary:"add item to list {listId} in site {siteId}" done:"Item added"`
	Update    Tool[itemEdit]  `cmd:"" name:"update-item" help:"Update a list item" tool:"updateListItem" summary:"update item {itemId} in list {listId} (site {siteId})" done:"Item updated"`
	EditCol   Tool[struct {
		listColumnRef
		Name NonEmpty `help:"New user-facing display name" json:"displayName,omitempty" preview:"newDisplayName"`
	}] `cmd:"" name:"edit-column" help:"Edit a list column" tool:"editListColumn" summary:"edit column {columnId} in list {listId} (site {siteId})" update:"" done:"Column updated"`
	DeleteItem Tool[struct {
		listItemRef
		IfMatch NonEmpty `help:"Optional ETag for concurrency control" json:"ifMatch,omitempty" preview:"ifMatch"`
	}] `cmd:"" name:"delete-item" help:"Delete a list item" tool:"deleteListItem" summary:"delete item {itemId} from list {listId} (site {siteId})" done:"Item deleted"`
	DeleteCol  Tool[listColumnRef] `cmd:"" name:"delete-column" help:"Delete a list column" tool:"deleteListColumn" summary:"delete column {columnId} from list {listId} (site {siteId})" done:"Column deleted"`
	GetItem    Tool[listItemRef]   `cmd:"" name:"get-item" help:"Get a single list item" service:"sp-remote" tool:"getListItem" summary:"get item"`
	DeleteList Tool[struct {
		listRef
		ETag NonEmpty `name:"etag" help:"Only delete if the list still has this ETag" json:"etag,omitempty" preview:"etag"`
	}] `cmd:"" name:"delete-list" help:"Delete a list" service:"sp-remote" tool:"deleteList" summary:"delete list {listId} (site {siteId})" done:"List deleted"`
	ShareList Tool[listShare] `cmd:"" name:"share-list" help:"Share a list with people" service:"sp-remote" tool:"sendInviteForList" summary:"grant {role} access on list {listId} in {siteUrl} to {recipientEmails:len} recipient(s)" done:"List shared"`
}

type siteRef struct {
	SiteID string `arg:"" help:"Site ID" json:"siteId" preview:"siteId"`
}

type listRef struct {
	siteRef
	ListID string `arg:"" help:"List ID" json:"listId" preview:"listId"`
}

type listItemRef struct {
	listRef
	ItemID string `arg:"" help:"Item ID" json:"itemId" preview:"itemId"`
}

type listColumnRef struct {
	listRef
	ColumnID string `arg:"" help:"Column ID" json:"columnId" preview:"columnId"`
}

type newList struct {
	siteRef
	DisplayName string `arg:"" help:"Display name for the new list" json:"displayName" preview:"displayName"`
	Template    string `help:"List template (for example genericList, documentLibrary, or issueTracking)" json:"-" default:"genericList"`
}

func (l *newList) prepare(op *Operation) error {
	template := cmp.Or(l.Template, "genericList")
	op.Args["list"], op.Preview["template"] = object{"template": template}, template
	return nil
}

type newColumn struct {
	listRef
	Name           string `arg:"" help:"API/static column name (no spaces)" json:"name" preview:"name"`
	ColumnType     string `arg:"" help:"Column type" json:"-" enum:"boolean,choice,dateTime,hyperlinkOrPicture,lookup,number,personOrGroup,text" preview:"columnType"`
	ColumnSettings string `help:"Column type settings as a JSON object (choice columns require a choices array)" json:"-"`
}

func (c *newColumn) prepare(op *Operation) error {
	settings := object{}
	if c.ColumnSettings != "" {
		if err := json.Unmarshal([]byte(c.ColumnSettings), &settings); err != nil {
			return fmt.Errorf("invalid column settings JSON: %w", err)
		}
		if settings == nil {
			return errors.New("column settings must be a JSON object")
		}
	}
	op.Args[c.ColumnType], op.Preview["settingsSet"] = settings, c.ColumnSettings != ""
	if c.ColumnType == "choice" {
		return checkChoices(settings["choices"])
	}
	return nil
}

func checkChoices(v any) error {
	choices, _ := v.([]any)
	if len(choices) == 0 {
		return errors.New("choice column settings must include a non-empty choices array")
	}
	seen := map[string]bool{}
	for _, v := range choices {
		choice, _ := v.(string)
		if strings.TrimSpace(choice) == "" {
			return errors.New("choice column settings must contain only non-empty strings")
		}
		if seen[choice] {
			return errors.New("choice column settings must contain unique choices")
		}
		seen[choice] = true
	}
	return nil
}

type newItem struct {
	listRef
	Fields jsonObject `arg:"" help:"Item fields as JSON object (e.g. '{\"Title\":\"My Item\"}')" json:"fields"`
}

func (i *newItem) prepare(op *Operation) error {
	op.Preview["fieldCount"] = len(i.Fields.properties)
	return nil
}

type itemEdit struct {
	listItemRef
	Fields  jsonObject `help:"Updated fields as a JSON object" json:"fields" required:"" placeholder:"STRING"`
	IfMatch NonEmpty   `help:"Optional ETag for concurrency control (use * to force the update)" json:"ifMatch,omitempty" preview:"ifMatch"`
}

func (e *itemEdit) prepare(op *Operation) error {
	op.Preview["fieldCount"] = len(e.Fields.properties)
	return nil
}

type listShare struct {
	ListID   string   `arg:"" help:"List ID" json:"listId" preview:"listId"`
	To       []string `help:"Recipient email (repeatable)" json:"recipientEmails" required:"" preview:"recipients,len"`
	Role     string   `help:"read (view), contribute (edit items), or edit (edit lists and items)" json:"role" enum:"read,contribute,edit" default:"read" preview:"role"`
	SiteURL  NonEmpty `name:"site-url" help:"URL of the site containing the list (default: root site)" json:"siteUrl,omitempty"`
	NoNotify bool     `help:"Grant access without sending an email" json:"-"`
}

func (s *listShare) prepare(op *Operation) error {
	op.Preview["notify"] = !s.NoNotify
	if s.NoNotify {
		op.Args["sendEmail"] = false
	}
	if s.SiteURL == "" {
		op.Summary = strings.Replace(op.Summary, "{siteUrl}", "the root site", 1)
	}
	return nil
}
