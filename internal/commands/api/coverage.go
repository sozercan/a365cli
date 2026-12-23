package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/sozercan/a365cli/internal/commands"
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

func (c *APICoverageCmd) Run(ctx *commands.Context) error {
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
	var rows []map[string]any
	updated := 0
	for i, service := range services {
		old, known := snap[service.Name]
		if err := results[i].err; err != nil {
			rows = append(rows, coverageRow(service.Name, "", "unreachable", err.Error()))
			if c.Write && len(old.Tools) == 0 {
				snap[service.Name] = unavailable(service, err)
				updated++
			}
			continue
		}
		current := mcp.NewSnapshotServer(service.Server, results[i].tools)
		if len(current.Tools) == 0 {
			current.Unavailable = noTools
		}
		if !known && !c.Write {
			rows = append(rows, coverageRow(service.Name, "", "untracked", "not in the snapshot; add it with --write"))
			continue
		}
		rows = append(rows, diffSnapshot(service.Name, old, current)...)
		if c.Write {
			snap[service.Name] = current
			updated++
		}
	}

	if err := c.print(ctx, rows); err != nil {
		return err
	}

	if c.Write {
		if err := mcp.WriteSnapshot(c.Snapshot, snap); err != nil {
			return fmt.Errorf("write snapshot: %w", err)
		}
		fmt.Fprintf(os.Stderr, "Updated %d service(s) in %s\n", updated, c.Snapshot)
		return nil
	}
	if len(rows) > 0 {
		return fmt.Errorf("%d difference(s) from %s; rerun with --write to update it", len(rows), c.Snapshot)
	}
	return nil
}

// services returns the services to check, each once however it was named.
func (c *APICoverageCmd) services(snap mcp.Snapshot) ([]config.Service, error) {
	names := c.Services
	switch {
	case len(names) > 0:
	case c.Write:
		return configuredServices(), nil
	default:
		// A service recorded as unavailable has nothing to compare.
		for _, name := range slices.Sorted(maps.Keys(snap)) {
			if snap[name].Unavailable == "" {
				names = append(names, name)
			}
		}
	}
	var services []config.Service
	for _, name := range names {
		service, err := lookupService(name)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(services, func(s config.Service) bool { return s.Name == service.Name }) {
			services = append(services, service)
		}
	}
	return services, nil
}

// unavailable records a server that could not be read. Only the kind of failure
// is kept: error text may name the tenant or the account.
func unavailable(service config.Service, err error) mcp.SnapshotServer {
	reason := "could not be reached"
	var httpErr *mcp.HTTPStatusError
	if errors.As(err, &httpErr) {
		reason = fmt.Sprintf("returned HTTP %d", httpErr.StatusCode)
	}
	return mcp.SnapshotServer{Server: service.Server, Unavailable: reason, Tools: []mcp.ToolInfo{}}
}

func (c *APICoverageCmd) print(ctx *commands.Context, rows []map[string]any) error {
	if len(rows) == 0 && ctx.Output.Format == output.FormatHuman {
		fmt.Fprintln(ctx.Output.Writer, "Live tool schemas match the snapshot.")
		return nil
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	return ctx.Output.PrintList("changes", output.APICoverageColumns, rows)
}

func coverageRow(service, tool, change, detail string) map[string]any {
	return map[string]any{"service": service, "tool": tool, "change": change, "detail": detail}
}

// diffSnapshot reports tools added, removed, or whose input schema changed.
func diffSnapshot(service string, old, current mcp.SnapshotServer) []map[string]any {
	oldTools := map[string]any{}
	for _, t := range old.Tools {
		oldTools[t.Name] = normalize(t.InputSchema)
	}
	var rows []map[string]any
	seen := map[string]bool{}
	for _, t := range current.Tools {
		seen[t.Name] = true
		prev, ok := oldTools[t.Name]
		if !ok {
			rows = append(rows, coverageRow(service, t.Name, "added", requiredList(t.InputSchema)))
			continue
		}
		if cur := normalize(t.InputSchema); !reflect.DeepEqual(prev, cur) {
			rows = append(rows, coverageRow(service, t.Name, "changed", schemaChange(prev, cur)))
		}
	}
	for _, t := range old.Tools {
		if !seen[t.Name] {
			rows = append(rows, coverageRow(service, t.Name, "removed", ""))
		}
	}
	return rows
}

// normalize round-trips through JSON so schemas decoded from a file and from
// the wire compare equal.
func normalize(v any) any {
	data, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		return v
	}
	return out
}

func schemaParts(schema any) (props map[string]any, required []string) {
	m, _ := schema.(map[string]any)
	props, _ = m["properties"].(map[string]any)
	reqs, _ := m["required"].([]any)
	for _, r := range reqs {
		if s, ok := r.(string); ok {
			required = append(required, s)
		}
	}
	return props, required
}

func requiredList(schema any) string {
	_, required := schemaParts(normalize(schema))
	if len(required) == 0 {
		return ""
	}
	return "required: " + strings.Join(required, ", ")
}

// schemaChange summarises property and required-field changes.
func schemaChange(prev, cur any) string {
	prevProps, prevReq := schemaParts(prev)
	curProps, curReq := schemaParts(cur)
	var parts []string
	diff := func(label string, a, b []string) {
		inB := map[string]bool{}
		for _, s := range b {
			inB[s] = true
		}
		var only []string
		for _, s := range a {
			if !inB[s] {
				only = append(only, s)
			}
		}
		if len(only) > 0 {
			sort.Strings(only)
			parts = append(parts, label+" "+strings.Join(only, ","))
		}
	}
	diff("+param", keys(curProps), keys(prevProps))
	diff("-param", keys(prevProps), keys(curProps))
	diff("+required", curReq, prevReq)
	diff("-required", prevReq, curReq)
	if len(parts) == 0 {
		return "descriptions or types changed"
	}
	return strings.Join(parts, "; ")
}

func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
