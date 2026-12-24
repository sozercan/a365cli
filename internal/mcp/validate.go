package mcp

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// ValidationResult holds the outcome of validating tool arguments against a schema.
type ValidationResult struct {
	Valid  bool     `json:"valid"`
	Errors []string `json:"errors"`
}

// ValidateArgs checks a call against the catalog a server published. A tool the
// server does not list is invalid; a listed tool without an input schema takes
// anything. It fails if the tool's schema cannot be used.
func ValidateArgs(tools []ToolInfo, name string, args map[string]any) (*ValidationResult, error) {
	i := slices.IndexFunc(tools, func(t ToolInfo) bool { return t.Name == name })
	if i < 0 {
		return &ValidationResult{Errors: []string{fmt.Sprintf("tool %q is not listed by the server", name)}}, nil
	}
	if tools[i].InputSchema == nil {
		return &ValidationResult{Valid: true}, nil
	}
	schema, err := normalize(tools[i].InputSchema)
	if err != nil {
		return nil, err
	}
	compiler, url := jsonschema.NewCompiler(), "schema://tools/"+name+".json"
	if err := compiler.AddResource(url, schema); err != nil {
		return nil, err
	}
	compiled, err := compiler.Compile(url)
	if err != nil {
		return nil, err
	}
	instance, err := normalize(args)
	if err != nil {
		return nil, err
	}

	errs := leafErrors(compiled.Validate(instance))
	if declared, closed := closedArguments(schema); closed {
		for _, arg := range slices.Sorted(maps.Keys(args)) {
			if _, ok := declared[arg]; !ok {
				errs = append(errs, fmt.Sprintf("/%s: tool %q does not take this argument", arg, name))
			}
		}
	}
	return &ValidationResult{Valid: len(errs) == 0, Errors: errs}, nil
}

// normalize converts v to the types that the validator expects of JSON.
func normalize(v any) (any, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return jsonschema.UnmarshalJSON(bytes.NewReader(data))
}

// closedArguments returns the arguments a tool's input schema declares, when
// those are all it accepts. JSON Schema leaves an object open unless told
// otherwise, but MCP servers reject an argument their tool does not take
// ("Unknown argument: 'x' for tool 'Y'"), so only a schema that explicitly
// allows more, or that composes others and may declare arguments there, is open.
func closedArguments(schema any) (declared map[string]any, closed bool) {
	object, ok := schema.(map[string]any)
	for _, key := range []string{"additionalProperties", "patternProperties", "unevaluatedProperties", "allOf", "anyOf", "oneOf", "if", "$ref", "$dynamicRef"} {
		if _, open := object[key]; open {
			return nil, false
		}
	}
	declared, _ = object["properties"].(map[string]any)
	return declared, ok
}

// leafErrors describes the actual failures in a tree of validation errors:
// those without a further cause.
func leafErrors(err error) []string {
	if err == nil {
		return nil
	}
	invalid, ok := errors.AsType[*jsonschema.ValidationError](err)
	if !ok {
		return []string{err.Error()}
	}
	if len(invalid.Causes) == 0 {
		path := cmp.Or(strings.Join(append([]string{""}, invalid.InstanceLocation...), "/"), "(root)")
		return []string{path + ": " + invalid.ErrorKind.LocalizedString(message.NewPrinter(language.English))}
	}
	var errs []string
	for _, cause := range invalid.Causes {
		errs = append(errs, leafErrors(cause)...)
	}
	return errs
}
