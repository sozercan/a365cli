package commands

// TriggersCmd groups all Triggers subcommands.
type TriggersCmd struct {
	Events Tool[struct{}] `cmd:"" help:"List supported event types" tool:"list_event_types" summary:"list event types"`
	Schema Tool[struct {
		EventType string `arg:"" help:"Event type to get schema for" json:"eventType"`
	}] `cmd:"" help:"Get schema for an event type" tool:"get_event_type_schema" summary:"get event type schema"`
	Validate Tool[struct {
		UserRequest string `arg:"" help:"User request to validate" json:"userRequest"`
	}] `cmd:"" help:"Validate a trigger request" tool:"validate_trigger" summary:"validate trigger"`
	Create Tool[struct {
		ValidationToken string `arg:"" help:"Validation token from validate step" json:"validationToken"`
		Name            string `arg:"" help:"Trigger name" json:"name" preview:"name"`
		EventType       string `arg:"" help:"Event type" json:"eventType" preview:"eventType"`
		Logic           string `arg:"" help:"Trigger logic" json:"logic"`
		Conditions      string `arg:"" help:"Trigger conditions (JSON)" json:"conditions"`
		Instructions    string `arg:"" help:"Trigger instructions" json:"instructions"`
	}] `cmd:"" help:"Create a trigger definition" tool:"create_trigger_definition" summary:"create trigger {name:q}" done:"Trigger created"`
	List   Tool[struct{}]   `cmd:"" help:"List trigger definitions" tool:"list_trigger_definitions" summary:"list triggers"`
	Get    Tool[triggerRef] `cmd:"" help:"Get a trigger definition" tool:"get_trigger_definition" summary:"get trigger"`
	Update Tool[struct {
		ValidationToken string `arg:"" help:"Validation token" json:"validationToken"`
		triggerRef
	}] `cmd:"" help:"Update a trigger definition" tool:"update_trigger_definition" summary:"update trigger {id}" done:"Trigger updated"`
	Delete   Tool[triggerRef] `cmd:"" help:"Delete a trigger definition" tool:"delete_trigger_definition" summary:"delete trigger {id}" done:"Trigger deleted"`
	Evaluate Tool[struct {
		EventType     string `arg:"" help:"Event type" json:"eventType"`
		EventDataJSON string `arg:"" help:"Event data as JSON string" json:"eventDataJson"`
	}] `cmd:"" help:"Evaluate event against triggers" tool:"evaluate_event_triggers" summary:"evaluate triggers"`
}

type triggerRef struct {
	ID string `arg:"" help:"Trigger definition ID" json:"id" preview:"id"`
}
