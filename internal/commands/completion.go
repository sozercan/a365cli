package commands

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/alecthomas/kong"
)

// CompletionCmd generates shell completion scripts.
type CompletionCmd struct {
	Shell string `arg:"" enum:"bash,zsh,fish" help:"Shell type (bash, zsh, fish)"`
}

func (c *CompletionCmd) Run(ctx *Context, cli *kong.Context) error {
	var flags []candidate
	for _, flag := range cli.Model.Flags {
		flags = append(flags, candidate{"--" + flag.Name, flag.Help})
	}
	shell := shells[c.Shell]
	var cases strings.Builder
	for _, after := range completions(cli.Model.Node, "") {
		fmt.Fprintf(&cases, shell.after, quote(after.command), shell.list(after.candidates))
	}
	_, err := fmt.Fprintf(ctx.Output.Writer, shell.script, cases.String(), shell.list(flags))
	return err
}

// shell is how completion is written for a shell. Its script holds a table of
// what can follow each command, and then the global flags. To find the command,
// it takes only the words that can follow what came before: others are options,
// their values, or arguments.
type shell struct {
	script string
	after  string // an entry of the table: a command, and what follows it
	list   func([]candidate) string
}

var shells = map[string]shell{
	"bash": {after: "        %s) candidates=%s ;;\n", list: words, script: `# a365 bash completion
_a365_candidates() {
    candidates=""
    case "$1" in
%s    esac
}
_a365_complete() {
    local word command="" candidates flags=%s
    _a365_candidates ""
    for word in "${COMP_WORDS[@]:1:COMP_CWORD-1}"; do
        [[ -n $word && " $candidates " == *" $word "* ]] || continue
        command+="${command:+ }$word"
        _a365_candidates "$command"
    done
    COMPREPLY=($(compgen -W "$candidates $flags" -- "${COMP_WORDS[COMP_CWORD]}"))
}
complete -F _a365_complete a365
`},
	"zsh": {after: "        %s) candidates=(%s) ;;\n", list: described(":"), script: `#compdef a365
_a365_candidates() {
    candidates=()
    case "$1" in
%s    esac
}
_a365() {
    local word command=""
    local -a candidates names flags=(%s)
    _a365_candidates ""
    for word in "${(@)words[2,CURRENT-1]}"; do
        names=("${(@)candidates%%%%:*}")
        (( ${names[(Ie)$word]} )) || continue
        command+="${command:+ }$word"
        _a365_candidates "$command"
    done
    _describe 'command' candidates
    _describe 'option' flags
}
_a365 "$@"
`},
	"fish": {after: "        case %s\n            printf '%%s\\n' %s\n", list: described("\t"), script: `# a365 fish completion
function __a365_candidates
    switch "$argv"
%s    end
end
function __a365_complete
    set -l command
    for word in (commandline -opc)[2..]
        if contains -- $word (__a365_candidates $command | string split -f1 \t)
            set -a command $word
        end
    end
    __a365_candidates $command
    string match -q -- '-*' (commandline -ct); and printf '%%s\n' %s
end
complete -c a365 -a '(__a365_complete)'
`},
}

// words lists candidates by name.
func words(candidates []candidate) string {
	names := make([]string, len(candidates))
	for i, c := range candidates {
		names[i] = c.word
	}
	return quote(strings.Join(names, " "))
}

// described lists candidates with what they do, after a separator.
func described(separator string) func([]candidate) string {
	return func(candidates []candidate) string {
		items := make([]string, len(candidates))
		for i, c := range candidates {
			items[i] = quote(c.word + separator + c.help)
		}
		return strings.Join(items, " ")
	}
}

// candidate is a word that can be typed next.
type candidate struct{ word, help string }

// completion lists what can follow a command.
type completion struct {
	command    string // e.g. "teams chats"
	candidates []candidate
}

// completions describes a command and those below it: what follows is the name
// of a subcommand, or one of the values an argument takes.
func completions(node *kong.Node, command string) []completion {
	here := completion{command: command}
	var below []completion
	for _, child := range node.Children {
		if child.Hidden {
			continue
		}
		for _, name := range append([]string{child.Name}, child.Aliases...) {
			here.candidates = append(here.candidates, candidate{name, child.Help})
			below = append(below, completions(child, strings.TrimSpace(command+" "+name))...)
		}
	}
	if len(node.Positional) > 0 && node.Positional[0].Enum != "" {
		for _, value := range slices.Sorted(maps.Keys(node.Positional[0].EnumMap())) {
			here.candidates = append(here.candidates, candidate{word: value})
		}
	}
	if len(here.candidates) == 0 {
		return below
	}
	return append([]completion{here}, below...)
}

// quote makes s one word in any of the shells.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
