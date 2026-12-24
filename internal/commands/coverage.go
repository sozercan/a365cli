package commands

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"

	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

// APICoverageCmd diffs live tool schemas against the checked-in snapshot so
// server-side drift is caught before it breaks commands.
type APICoverageCmd struct {
	Services []string `arg:"" optional:"" help:"Services to check (default: every service in the snapshot; with --write, every configured service)"`
	Snapshot string   `help:"Snapshot file" default:"testdata/mcp-tools.json" type:"path"`
	Write    bool     `help:"Update the snapshot with the live schemas of reachable services"`
}

func (c *APICoverageCmd) Run(ctx *Context) error {
	snap, err := mcp.LoadSnapshot(c.Snapshot)
	switch {
	case errors.Is(err, fs.ErrNotExist) && c.Write:
		snap = mcp.Snapshot{}
	case err != nil:
		return fmt.Errorf("load snapshot: %w (run from the repo root, or pass --snapshot)", err)
	}
	services, err := c.services(snap)
	if err != nil {
		return err
	}
	results, err := listServiceTools(ctx, services)
	if err != nil {
		return err
	}
	changes, updated := compareSnapshot(snap, services, results, c.Write)
	if len(changes) == 0 && ctx.Output.Format == output.FormatHuman {
		err = ctx.Output.PrintMessage("Live tool schemas match the snapshot.", nil)
	} else {
		err = ctx.Output.PrintList(output.SchemaChanges, changes)
	}
	if err != nil {
		return err
	}
	if c.Write {
		maps.Copy(snap, updated)
		if err := mcp.WriteSnapshot(c.Snapshot, snap); err != nil {
			return fmt.Errorf("write snapshot: %w", err)
		}
		fmt.Fprintf(os.Stderr, "Updated %d service(s) in %s\n", len(updated), c.Snapshot)
		return nil
	}
	if len(changes) > 0 {
		return fmt.Errorf("%d difference(s) from %s; rerun with --write to update it", len(changes), c.Snapshot)
	}
	return nil
}

// compareSnapshot returns what changed since a snapshot, and the entries that
// would bring it up to date. track adds services that it lacks.
func compareSnapshot(snap mcp.Snapshot, services []config.Service, results []serviceTools, track bool) ([]object, mcp.Snapshot) {
	var changes []object
	updated := mcp.Snapshot{}
	for i, service := range services {
		old, known := snap[service.Name]
		current := mcp.NewSnapshotServer(service.Server, results[i].tools)
		if err := results[i].err; err != nil {
			changes = append(changes, change(service, "", "unreachable", err.Error()))
			if len(old.Tools) == 0 { // else keep what was known
				current.Unavailable = failureKind(err)
				updated[service.Name] = current
			}
			continue
		}
		if len(current.Tools) == 0 {
			current.Unavailable = noTools
		}
		updated[service.Name] = current
		if known || track {
			changes = append(changes, diffTools(service, old.Tools, current.Tools)...)
		} else {
			changes = append(changes, change(service, "", "untracked", "not in the snapshot; add it with --write"))
		}
	}
	return changes, updated
}

// services returns the services to check, each once however it was named.
func (c *APICoverageCmd) services(snap mcp.Snapshot) ([]config.Service, error) {
	names := c.Services
	if len(names) == 0 {
		if c.Write {
			return config.Services, nil
		}
		// A service recorded as unavailable has nothing to compare.
		names = filter(slices.Sorted(maps.Keys(snap)), func(name string) bool { return snap[name].Unavailable == "" })
	}
	var services []config.Service
	for _, name := range names {
		service, err := lookupService(name)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(services, service) {
			services = append(services, service)
		}
	}
	return services, nil
}

// failureKind says why a server could not be read. Only the kind of failure is
// kept: error text may name the tenant or the account.
func failureKind(err error) string {
	if httpErr, ok := errors.AsType[*mcp.HTTPStatusError](err); ok {
		return fmt.Sprintf("returned HTTP %d", httpErr.StatusCode)
	}
	return "could not be reached"
}

func change(service config.Service, tool, change, detail string) object {
	return object{"service": service.Name, "tool": tool, "change": change, "detail": detail}
}

// diffTools reports tools added, removed, or whose input schema changed.
func diffTools(service config.Service, old, current []mcp.ToolInfo) []object {
	previous := map[string]any{}
	for _, t := range old {
		previous[t.Name] = t.InputSchema
	}
	var changes []object
	for _, t := range current {
		before, known := previous[t.Name]
		delete(previous, t.Name)
		if !known {
			detail := ""
			if _, required := schemaParts(t.InputSchema); len(required) > 0 {
				detail = "required: " + strings.Join(required, ", ")
			}
			changes = append(changes, change(service, t.Name, "added", detail))
		} else if !reflect.DeepEqual(before, t.InputSchema) {
			changes = append(changes, change(service, t.Name, "changed", schemaChange(before, t.InputSchema)))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(previous)) {
		changes = append(changes, change(service, name, "removed", ""))
	}
	return changes
}

func schemaParts(schema any) (properties, required []string) {
	s, _ := schema.(object)
	declared, _ := s["properties"].(object)
	names, _ := s["required"].([]any)
	for _, name := range names {
		required = append(required, fmt.Sprint(name))
	}
	return slices.Sorted(maps.Keys(declared)), required
}

// schemaChange summarises property and required-field changes.
func schemaChange(before, after any) string {
	oldProperties, oldRequired := schemaParts(before)
	properties, required := schemaParts(after)
	var parts []string
	for _, diff := range []struct {
		label   string
		in, out []string
	}{
		{"+param", properties, oldProperties},
		{"-param", oldProperties, properties},
		{"+required", required, oldRequired},
		{"-required", oldRequired, required},
	} {
		if only := filter(diff.in, func(s string) bool { return !slices.Contains(diff.out, s) }); len(only) > 0 {
			slices.Sort(only)
			parts = append(parts, diff.label+" "+strings.Join(only, ","))
		}
	}
	if len(parts) == 0 {
		return "descriptions or types changed"
	}
	return strings.Join(parts, "; ")
}
