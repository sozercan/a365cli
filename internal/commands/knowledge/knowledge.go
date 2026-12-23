package knowledge

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
)

// KnowledgeCmd groups federated knowledge subcommands.
type KnowledgeCmd struct {
	Query     KnowledgeQueryCmd     `cmd:"" help:"Query federated knowledge"`
	List      KnowledgeListCmd      `cmd:"" help:"List federated knowledge configurations"`
	Configure KnowledgeConfigureCmd `cmd:"" help:"Configure a federated knowledge source"`
	Ingest    KnowledgeIngestCmd    `cmd:"" help:"Trigger ingestion for a knowledge source"`
	Delete    KnowledgeDeleteCmd    `cmd:"" help:"Delete a federated knowledge configuration"`
}

var knowledgeService = config.MustService("knowledge")

// KnowledgeQueryCmd queries federated knowledge.
type KnowledgeQueryCmd struct {
	ConsumerID string `arg:"" help:"Consumer ID"`
	Query      string `arg:"" help:"Search query"`
}

func (c *KnowledgeQueryCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(knowledgeService, "query_federated_knowledge", "query", map[string]any{
		"consumerId": c.ConsumerID,
		"query":      c.Query,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// KnowledgeListCmd lists federated knowledge configs.
type KnowledgeListCmd struct {
	ConsumerID string `arg:"" help:"Consumer ID"`
}

func (c *KnowledgeListCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(knowledgeService, "retrieve_federated_knowledge", "list", map[string]any{
		"consumerId": c.ConsumerID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// KnowledgeConfigureCmd configures a federated knowledge source.
type KnowledgeConfigureCmd struct {
	ConsumerID  string `arg:"" help:"Consumer ID"`
	SourceType  string `arg:"" help:"Source type"`
	DisplayName string `arg:"" help:"Display name"`
	Description string `arg:"" help:"Description"`
	Config      string `help:"Source-specific configuration, as a JSON object" default:"{}"`
}

func (c *KnowledgeConfigureCmd) Run(ctx *commands.Context) error {
	var settings map[string]any
	if err := json.Unmarshal([]byte(c.Config), &settings); err != nil || settings == nil {
		return fmt.Errorf("--config must be a JSON object")
	}
	args := map[string]any{
		"consumerId":      c.ConsumerID,
		"knowledgeConfig": c.Config,
		"sourceType":      c.SourceType,
		"displayName":     c.DisplayName,
		"description":     c.Description,
	}

	return ctx.Execute(commands.Operation{
		Service: knowledgeService,
		Tool:    "configure_federated_knowledge",
		Args:    args,
		Action:  "knowledge.configure",
		Summary: configureSummary(c.SourceType, len(settings)),
		Preview: map[string]any{
			"consumerId":       c.ConsumerID,
			"sourceType":       c.SourceType,
			"configKeys":       slices.Sorted(maps.Keys(settings)),
			"display_name_len": len(c.DisplayName),
			"description_len":  len(c.Description),
		},
		Done: "Knowledge source configured",
	})
}

func configureSummary(sourceType string, settings int) string {
	if settings == 0 {
		return fmt.Sprintf("configure a %s knowledge source with no --config settings", sourceType)
	}
	return fmt.Sprintf("configure a %s knowledge source", sourceType)
}

// KnowledgeIngestCmd triggers ingestion.
type KnowledgeIngestCmd struct {
	ConsumerID string `arg:"" help:"Consumer ID"`
	ConfigID   string `arg:"" help:"Search configuration ID"`
}

func (c *KnowledgeIngestCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"consumerId":            c.ConsumerID,
		"searchConfigurationId": c.ConfigID,
	}

	return ctx.Execute(commands.Operation{
		Service: knowledgeService,
		Tool:    "ingest_federated_knowledge",
		Args:    args,
		Action:  "knowledge.ingest",
		Summary: fmt.Sprintf("ingest knowledge config %s", c.ConfigID),
		Preview: map[string]any{
			"consumerId":            c.ConsumerID,
			"searchConfigurationId": c.ConfigID,
		},
		Done: "Ingestion triggered",
	})
}

// KnowledgeDeleteCmd deletes a knowledge config.
type KnowledgeDeleteCmd struct {
	ConsumerID string `arg:"" help:"Consumer ID"`
	ConfigID   string `arg:"" help:"Search configuration ID"`
}

func (c *KnowledgeDeleteCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"consumerId":            c.ConsumerID,
		"searchConfigurationId": c.ConfigID,
	}

	return ctx.Execute(commands.Operation{
		Service: knowledgeService,
		Tool:    "delete_federated_knowledge",
		Args:    args,
		Action:  "knowledge.delete",
		Summary: fmt.Sprintf("delete knowledge config %s", c.ConfigID),
		Preview: map[string]any{
			"consumerId":            c.ConsumerID,
			"searchConfigurationId": c.ConfigID,
		},
		Done: "Knowledge config deleted",
	})
}
