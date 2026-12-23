package triggers

import (
	"fmt"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
)

// TriggersCmd groups all Triggers subcommands.
type TriggersCmd struct {
	Events   TriggersEventsCmd   `cmd:"" help:"List supported event types"`
	Schema   TriggersSchemaCmd   `cmd:"" help:"Get schema for an event type"`
	Validate TriggersValidateCmd `cmd:"" help:"Validate a trigger request"`
	Create   TriggersCreateCmd   `cmd:"" help:"Create a trigger definition"`
	List     TriggersListCmd     `cmd:"" help:"List trigger definitions"`
	Get      TriggersGetCmd      `cmd:"" help:"Get a trigger definition"`
	Update   TriggersUpdateCmd   `cmd:"" help:"Update a trigger definition"`
	Delete   TriggersDeleteCmd   `cmd:"" help:"Delete a trigger definition"`
	Evaluate TriggersEvaluateCmd `cmd:"" help:"Evaluate event against triggers"`
}

var triggersService = config.MustService("triggers")

// --- list_event_types ---

// TriggersEventsCmd lists supported event types.
type TriggersEventsCmd struct{}

func (c *TriggersEventsCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(triggersService, "list_event_types", "list event types", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- get_event_type_schema ---

// TriggersSchemaCmd gets the schema for an event type.
type TriggersSchemaCmd struct {
	EventType string `arg:"" help:"Event type to get schema for"`
}

func (c *TriggersSchemaCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(triggersService, "get_event_type_schema", "get event type schema", map[string]any{
		"eventType": c.EventType,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- validate_trigger ---

// TriggersValidateCmd validates a trigger request.
type TriggersValidateCmd struct {
	UserRequest string `arg:"" help:"User request to validate"`
}

func (c *TriggersValidateCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(triggersService, "validate_trigger", "validate trigger", map[string]any{
		"userRequest": c.UserRequest,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- create_trigger_definition ---

// TriggersCreateCmd creates a trigger definition.
type TriggersCreateCmd struct {
	ValidationToken string `arg:"" help:"Validation token from validate step"`
	Name            string `arg:"" help:"Trigger name"`
	EventType       string `arg:"" help:"Event type"`
	Logic           string `arg:"" help:"Trigger logic"`
	Conditions      string `arg:"" help:"Trigger conditions (JSON)"`
	Instructions    string `arg:"" help:"Trigger instructions"`
}

func (c *TriggersCreateCmd) Run(ctx *commands.Context) error {
	return ctx.Execute(commands.Operation{
		Service: triggersService,
		Tool:    "create_trigger_definition",
		Args: map[string]any{
			"validationToken": c.ValidationToken,
			"name":            c.Name,
			"eventType":       c.EventType,
			"logic":           c.Logic,
			"conditions":      c.Conditions,
			"instructions":    c.Instructions,
		},
		Action:  "triggers.create",
		Summary: fmt.Sprintf("create trigger %q", c.Name),
		Preview: map[string]any{"name": c.Name, "eventType": c.EventType},
		Done:    "Trigger created",
	})
}

// --- list_trigger_definitions ---

// TriggersListCmd lists trigger definitions.
type TriggersListCmd struct{}

func (c *TriggersListCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(triggersService, "list_trigger_definitions", "list triggers", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- get_trigger_definition ---

// TriggersGetCmd gets a trigger definition by ID.
type TriggersGetCmd struct {
	ID string `arg:"" help:"Trigger definition ID"`
}

func (c *TriggersGetCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(triggersService, "get_trigger_definition", "get trigger", map[string]any{
		"id": c.ID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- update_trigger_definition ---

// TriggersUpdateCmd updates a trigger definition.
type TriggersUpdateCmd struct {
	ValidationToken string `arg:"" help:"Validation token"`
	ID              string `arg:"" help:"Trigger definition ID"`
}

func (c *TriggersUpdateCmd) Run(ctx *commands.Context) error {
	return ctx.Execute(commands.Operation{
		Service: triggersService,
		Tool:    "update_trigger_definition",
		Args:    map[string]any{"validationToken": c.ValidationToken, "id": c.ID},
		Action:  "triggers.update",
		Summary: fmt.Sprintf("update trigger %s", c.ID),
		Preview: map[string]any{"id": c.ID},
		Done:    "Trigger updated",
	})
}

// --- delete_trigger_definition ---

// TriggersDeleteCmd deletes a trigger definition.
type TriggersDeleteCmd struct {
	ID string `arg:"" help:"Trigger definition ID"`
}

func (c *TriggersDeleteCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"id": c.ID}

	return ctx.Execute(commands.Operation{
		Service: triggersService,
		Tool:    "delete_trigger_definition",
		Args:    args,
		Action:  "triggers.delete",
		Summary: fmt.Sprintf("delete trigger %s", c.ID),
		Preview: map[string]any{
			"id": c.ID,
		},
		Done: "Trigger deleted",
	})
}

// --- evaluate_event_triggers ---

// TriggersEvaluateCmd evaluates an event against triggers.
type TriggersEvaluateCmd struct {
	EventType     string `arg:"" help:"Event type"`
	EventDataJSON string `arg:"" help:"Event data as JSON string"`
}

func (c *TriggersEvaluateCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(triggersService, "evaluate_event_triggers", "evaluate triggers", map[string]any{
		"eventType":     c.EventType,
		"eventDataJson": c.EventDataJSON,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}
