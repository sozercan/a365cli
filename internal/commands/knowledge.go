package commands

import (
	"encoding/json"
	"errors"
)

// KnowledgeCmd groups federated knowledge subcommands.
type KnowledgeCmd struct {
	Query Tool[struct {
		consumerRef
		Query string `arg:"" help:"Search query" json:"query"`
	}] `cmd:"" help:"Query federated knowledge" tool:"query_federated_knowledge" summary:"query"`
	List      Tool[consumerRef]     `cmd:"" help:"List federated knowledge configurations" tool:"retrieve_federated_knowledge" summary:"list"`
	Configure Tool[knowledgeSource] `cmd:"" help:"Configure a federated knowledge source" tool:"configure_federated_knowledge" summary:"configure a {sourceType} knowledge source" done:"Knowledge source configured"`
	Ingest    Tool[knowledgeRef]    `cmd:"" help:"Trigger ingestion for a knowledge source" tool:"ingest_federated_knowledge" summary:"ingest knowledge config {searchConfigurationId}" done:"Ingestion triggered"`
	Delete    Tool[knowledgeRef]    `cmd:"" help:"Delete a federated knowledge configuration" tool:"delete_federated_knowledge" summary:"delete knowledge config {searchConfigurationId}" done:"Knowledge config deleted"`
}

type consumerRef struct {
	ConsumerID string `arg:"" help:"Consumer ID" json:"consumerId" preview:"consumerId"`
}

type knowledgeRef struct {
	consumerRef
	ConfigID string `arg:"" help:"Search configuration ID" json:"searchConfigurationId" preview:"searchConfigurationId"`
}

type knowledgeSource struct {
	consumerRef
	SourceType  string `arg:"" help:"Source type" json:"sourceType" preview:"sourceType"`
	DisplayName string `arg:"" help:"Display name" json:"displayName" preview:"display_name_len,len"`
	Description string `arg:"" help:"Description" json:"description" preview:"description_len,len"`
	Config      string `help:"Source-specific configuration, as a JSON object" json:"knowledgeConfig" default:"{}"`
}

func (s *knowledgeSource) prepare(op *Operation) error {
	var settings object
	if err := json.Unmarshal([]byte(s.Config), &settings); err != nil || settings == nil {
		return errors.New("--config must be a JSON object")
	}
	op.Preview["configKeys"] = sortedKeys(settings)
	if len(settings) == 0 {
		op.Summary += " with no --config settings"
	}
	return nil
}
