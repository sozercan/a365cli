package commands

import (
	"cmp"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/alecthomas/kong"

	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/output"
)

// Tool is a command that calls one tool. A holds what the command takes: its
// json tags name the tool's arguments. A field that was not given must be
// omitted, not sent empty:
//
//   - NonEmpty with omitempty, for an ID, URL, ETag, or anything else that empty
//     text cannot name;
//   - *string with omitempty and []string with omitzero, for a value that may be
//     set to empty: `--body ""` clears a body;
//   - "-" for a field that is not an argument.
//
// A list with neither is one that the server requires, even if it is empty.
//
// The tags of the command itself say the rest:
//
//	tool     the tool's name
//	summary  what the call does, e.g. "delete chat {chatId}"; see expand
//	table    for a list, how to show it
//	done     for a change, what to print once it is made
//	result   for a change, print what the server returned as well
//	update   for a change, at least one of the command's flags must be given
//	service  the service, if not the one the top-level command is named after
//	action   the change's name in JSON previews, if not the command's path
//
// A field with a tool tag selects that tool instead, if it was given.
//
// A field's preview tag shows it in the JSON preview of a change under that
// name, or only its length if ",len" follows; its lines tag shows how many lines
// it has. A preview must not hold message bodies or file contents.
type Tool[A any] struct {
	Args A `embed:""`
}

// preparer is implemented by arguments that need more than tags can say. It
// completes the operation, or refuses it.
type preparer interface{ prepare(op *Operation) error }

func (c *Tool[A]) Run(ctx *Context, cli *kong.Context) error {
	op, err := newOperation(cli.Selected(), &c.Args, ctx.ReadOnly)
	if err != nil {
		return err
	}
	return ctx.Run(op)
}

func newOperation(command *kong.Node, args any, readOnly bool) (Operation, error) {
	var path []string
	for node := command; node.Parent != nil; node = node.Parent {
		path = append([]string{node.Name}, path...)
	}
	tag := command.Tag
	service, _ := config.LookupService(cmp.Or(tag.Get("service"), path[0]))
	op := Operation{
		Service:    service,
		Tool:       tag.Get("tool"),
		Action:     cmp.Or(tag.Get("action"), strings.Join(path[len(path)-2:], ".")),
		Summary:    tag.Get("summary"),
		Done:       tag.Get("done"),
		ShowResult: tag.Has("result"),
		Table:      output.Tables[tag.Get("table")],
	}
	// Reject writes before preparation can read a local upload. Do checks
	// the actual tool again since flags and preparers can change it.
	if readOnly && EffectOf(service, op.Tool, nil) != EffectRead {
		return op, errReadOnly
	}
	op.apply(args)
	var flags []string
	for _, flag := range command.Flags {
		flags = append(flags, "--"+flag.Name)
		if flag.Name == "max" {
			op.Limit = int(flag.Target.Int())
		}
	}
	if tag.Has("update") && len(op.Args) <= len(command.Positional) {
		return op, fmt.Errorf("nothing to update; pass %s", orList(flags))
	}
	if args, ok := args.(preparer); ok {
		if err := args.prepare(&op); err != nil {
			return op, err
		}
	}
	op.Summary, op.Done = op.expand(op.Summary)+ifUnchanged(op.Args), op.expand(op.Done)
	return op, nil
}

// argsOf returns the arguments that the json tags of a command's fields name.
func argsOf(command any) object {
	data, err := json.Marshal(command)
	args := object{}
	if err == nil {
		err = json.Unmarshal(data, &args)
	}
	if err != nil {
		panic(fmt.Sprintf("%T cannot be sent as arguments: %v", command, err))
	}
	for name, value := range args {
		if value == nil {
			args[name] = []any{}
		}
	}
	return args
}

// apply reads the tags of the fields that a command takes, which are not about
// how to send them.
func (op *Operation) apply(args any) {
	op.Args, op.Preview = argsOf(args), object{}
	v := reflect.ValueOf(args).Elem()
	for _, field := range reflect.VisibleFields(v.Type()) {
		value := v.FieldByIndex(field.Index)
		if tool := field.Tag.Get("tool"); tool != "" && !value.IsZero() {
			op.Tool = tool
		}
		if name := field.Tag.Get("lines"); name != "" {
			op.Preview[name] = lineCount(value.String())
		}
		name, sizeOnly := strings.CutSuffix(field.Tag.Get("preview"), ",len")
		switch {
		case name == "":
		case !sizeOnly:
			op.Preview[name] = value.Interface()
		case value.Kind() == reflect.Pointer && value.IsNil():
			op.Preview[name] = 0
		default:
			op.Preview[name] = reflect.Indirect(value).Len()
		}
	}
}

var placeholder = regexp.MustCompile(`\{\w+(:q|:len)?\}`)

// expand replaces {arg} by an argument or a value in the preview, {arg:q} by it
// quoted, and {arg:len} by how many items it has.
func (op *Operation) expand(text string) string {
	return placeholder.ReplaceAllStringFunc(text, func(match string) string {
		name, format, _ := strings.Cut(strings.Trim(match, "{}"), ":")
		value, ok := op.Args[name]
		if !ok {
			value = op.Preview[name]
		}
		items, _ := value.([]any)
		switch format {
		case "q":
			return fmt.Sprintf("%q", value)
		case "len":
			return strconv.Itoa(len(items))
		default:
			return fmt.Sprint(value)
		}
	})
}

// ifUnchanged says that a change is guarded by an ETag, so a preview or a
// confirmation shows whether it is conditional. "*" matches any ETag, so it
// guards nothing.
func ifUnchanged(args object) string {
	headers, _ := args["headers"].(object)
	etag := cmp.Or(args["etag"], args["ifMatch"], headers["If-Match"])
	if etag == nil || etag == "*" {
		return ""
	}
	return fmt.Sprintf(", only if its ETag is still %v", etag)
}

// orList joins alternatives: "a", "a or b", "a, b, or c".
func orList(items []string) string {
	switch last := len(items) - 1; {
	case last < 2:
		return strings.Join(items, " or ")
	default:
		return strings.Join(slices.Concat(items[:last], []string{"or " + items[last]}), ", ")
	}
}
