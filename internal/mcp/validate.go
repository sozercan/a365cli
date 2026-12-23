package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/message"
)

// ValidationResult holds the outcome of validating tool arguments against a schema.
type ValidationResult struct {
	Valid  bool     `json:"valid"`
	Errors []string `json:"errors"`
}

// SchemaRegistry compiles and caches JSON Schemas for MCP tools.
type SchemaRegistry struct {
	schemas map[string]*jsonschema.Schema
	known   map[string]bool
	// closed holds the arguments of each tool that accepts no others.
	closed map[string]map[string]bool
}

// NewSchemaRegistry builds a registry from the tools returned by ListTools.
// Each tool's InputSchema is compiled into a reusable *jsonschema.Schema.
func NewSchemaRegistry(tools []ToolInfo) (*SchemaRegistry, error) {
	reg := &SchemaRegistry{
		schemas: make(map[string]*jsonschema.Schema, len(tools)),
		known:   make(map[string]bool, len(tools)),
		closed:  make(map[string]map[string]bool, len(tools)),
	}
	for _, t := range tools {
		reg.known[t.Name] = true
		if t.InputSchema == nil {
			continue
		}

		schemaBytes, err := json.Marshal(t.InputSchema)
		if err != nil {
			return nil, fmt.Errorf("marshaling schema for tool %q: %w", t.Name, err)
		}

		inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaBytes))
		if err != nil {
			return nil, fmt.Errorf("unmarshaling schema for tool %q: %w", t.Name, err)
		}

		c := jsonschema.NewCompiler()
		resourceURL := "schema://tools/" + t.Name + ".json"
		if err := c.AddResource(resourceURL, inst); err != nil {
			return nil, fmt.Errorf("adding schema resource for tool %q: %w", t.Name, err)
		}

		sch, err := c.Compile(resourceURL)
		if err != nil {
			return nil, fmt.Errorf("compiling schema for tool %q: %w", t.Name, err)
		}

		reg.schemas[t.Name] = sch
		if declared, ok := closedArguments(inst); ok {
			reg.closed[t.Name] = declared
		}
	}
	return reg, nil
}

// Validate checks args against the compiled schema for the named tool.
// A tool the server does not list is invalid; a listed tool without an input
// schema is accepted (permissive).
// Args are normalized via JSON round-trip to convert Go types (e.g., []string)
// to JSON-compatible types (e.g., []any) before validation.
func (r *SchemaRegistry) Validate(toolName string, args map[string]any) ValidationResult {
	if !r.known[toolName] {
		return ValidationResult{Errors: []string{fmt.Sprintf("tool %q is not listed by the server", toolName)}}
	}
	sch, ok := r.schemas[toolName]
	if !ok {
		return ValidationResult{Valid: true}
	}

	// Normalize args via JSON round-trip so typed slices ([]string, []int)
	// become []any, matching what JSON Schema validation expects.
	normalized, err := normalizeArgs(args)
	if err != nil {
		return ValidationResult{Valid: false, Errors: []string{fmt.Sprintf("normalizing args: %v", err)}}
	}

	var errs []string
	if err := sch.Validate(normalized); err != nil {
		if ve, ok := err.(*jsonschema.ValidationError); ok {
			errs = flattenValidationErrors(ve)
		} else {
			errs = []string{err.Error()}
		}
	}
	errs = append(errs, r.undeclaredArguments(toolName, args)...)
	return ValidationResult{Valid: len(errs) == 0, Errors: errs}
}

// closedArguments returns the arguments a tool's input schema declares, when
// those are all it accepts. JSON Schema leaves an object open unless told
// otherwise, but MCP servers reject an argument their tool does not take
// ("Unknown argument: 'x' for tool 'Y'"), so only a schema that explicitly
// allows more, or that composes others and may declare arguments there, is open.
func closedArguments(schema any) (map[string]bool, bool) {
	object, ok := schema.(map[string]any)
	if !ok {
		return nil, false
	}
	for _, key := range []string{"additionalProperties", "patternProperties", "unevaluatedProperties", "allOf", "anyOf", "oneOf", "if", "$ref", "$dynamicRef"} {
		if _, ok := object[key]; ok {
			return nil, false // the schema itself says what else is allowed
		}
	}
	properties, _ := object["properties"].(map[string]any)
	declared := make(map[string]bool, len(properties))
	for name := range properties {
		declared[name] = true
	}
	return declared, true
}

func (r *SchemaRegistry) undeclaredArguments(toolName string, args map[string]any) []string {
	declared, ok := r.closed[toolName]
	if !ok {
		return nil
	}
	var errs []string
	for _, name := range slices.Sorted(maps.Keys(args)) {
		if !declared[name] {
			errs = append(errs, fmt.Sprintf("/%s: tool %q does not take this argument", name, toolName))
		}
	}
	return errs
}

// normalizeArgs converts Go-typed maps (with []string, []int, etc.) to
// JSON-compatible types via marshal/unmarshal round-trip.
func normalizeArgs(args map[string]any) (any, error) {
	data, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	return jsonschema.UnmarshalJSON(bytes.NewReader(data))
}

// flattenValidationErrors walks the tree of validation errors and returns
// human-readable strings.
func flattenValidationErrors(ve *jsonschema.ValidationError) []string {
	var errs []string
	printer := message.NewPrinter(message.MatchLanguage("en"))

	// Leaf errors have no causes — they are the actual failures.
	if len(ve.Causes) == 0 {
		path := "/" + strings.Join(ve.InstanceLocation, "/")
		if path == "/" {
			path = "(root)"
		}
		msg := ve.ErrorKind.LocalizedString(printer)
		errs = append(errs, fmt.Sprintf("%s: %s", path, msg))
		return errs
	}

	for _, cause := range ve.Causes {
		errs = append(errs, flattenValidationErrors(cause)...)
	}
	return errs
}
