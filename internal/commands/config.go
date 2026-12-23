package commands

import (
	"cmp"
	"errors"
	"fmt"
	"strings"

	"github.com/sozercan/a365cli/internal/config"
)

// ConfigCmd groups config subcommands.
type ConfigCmd struct {
	Show ConfigShowCmd `cmd:"" help:"Show current configuration"`
	Set  ConfigSetCmd  `cmd:"" help:"Set a configuration value"`
	Path ConfigPathCmd `cmd:"" help:"Show config file path"`
}

type ConfigShowCmd struct{}

func (c *ConfigShowCmd) Run(ctx *Context) error {
	cfg, unset := config.LoadFileConfig(), "(not set)"
	return ctx.Output.PrintMessage(
		fmt.Sprintf("client-id: %s\ntenant-id: %s\noutput:    %s\nendpoint:  %s",
			cmp.Or(cfg.ClientID, unset), cmp.Or(cfg.TenantID, unset), cmp.Or(cfg.Output, unset), cmp.Or(cfg.Endpoint, unset)),
		object{"client-id": cfg.ClientID, "tenant-id": cfg.TenantID, "output": cfg.Output, "endpoint": cfg.Endpoint},
	)
}

type ConfigSetCmd struct {
	Key   string `arg:"" help:"Config key (client-id, tenant-id, output, endpoint)"`
	Value string `arg:"" help:"Config value (use empty string to clear)"`
}

// outputFormats are the output formats, by each name they can be given.
var outputFormats = map[string]string{"": "", "table": "table", "human": "table", "json": "json", "tsv": "tsv", "plain": "tsv"}

func (c *ConfigSetCmd) Run(ctx *Context) error {
	cfg := config.LoadFileConfig()
	switch c.Key {
	case "client-id":
		cfg.ClientID = c.Value
	case "tenant-id":
		cfg.TenantID = c.Value
	case "output":
		format, ok := outputFormats[c.Value]
		if !ok {
			return fmt.Errorf("invalid output format %q (use table, json, or tsv)", c.Value)
		}
		c.Value, cfg.Output = format, strings.TrimPrefix(format, "table") // the default needs no saving
	case "endpoint":
		if err := config.ValidateEndpointURL(c.Value); err != nil {
			return fmt.Errorf("invalid endpoint %q: %w", c.Value, err)
		}
		cfg.Endpoint = c.Value
	default:
		return fmt.Errorf("unknown config key %q (valid: client-id, tenant-id, output, endpoint)", c.Key)
	}
	if err := config.WriteFile(config.SettingsFile, cfg); err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	return ctx.Output.PrintMessage(fmt.Sprintf("Set %s = %s", c.Key, c.Value), object{"key": c.Key, "value": c.Value})
}

type ConfigPathCmd struct{}

func (c *ConfigPathCmd) Run(ctx *Context) error {
	path, err := config.Path(config.SettingsFile)
	if err != nil {
		return errors.New("could not determine config path")
	}
	return ctx.Output.PrintMessage(path, object{"path": path})
}
