package commands

import (
	"fmt"
	"io"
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
	write := map[string]func(io.Writer, []completion, []candidate){"bash": writeBash, "zsh": writeZsh, "fish": writeFish}
	write[c.Shell](ctx.Output.Writer, completions(cli.Model.Node, ""), flags)
	return nil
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
		if !child.Hidden {
			here.candidates = append(here.candidates, candidate{child.Name, child.Help})
			below = append(below, completions(child, strings.TrimSpace(command+" "+child.Name))...)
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

func writeBash(w io.Writer, commands []completion, flags []candidate) {
	words := func(candidates []candidate) string {
		var words []string
		for _, c := range candidates {
			words = append(words, c.word)
		}
		return quote(strings.Join(words, " "))
	}
	fmt.Fprintf(w, `# a365 bash completion
_a365_complete() {
    local word command="" candidates="" flags=%s
    for word in "${COMP_WORDS[@]:1:COMP_CWORD-1}"; do
        [[ $word == -* ]] || command+="${command:+ }$word"
    done
    case "$command" in
`, words(flags))
	for _, c := range commands {
		fmt.Fprintf(w, "        %s) candidates=%s ;;\n", quote(c.command), words(c.candidates))
	}
	fmt.Fprint(w, `    esac
    COMPREPLY=($(compgen -W "$candidates $flags" -- "${COMP_WORDS[COMP_CWORD]}"))
}
complete -F _a365_complete a365
`)
}

func writeZsh(w io.Writer, commands []completion, flags []candidate) {
	described := func(candidates []candidate) string {
		var words []string
		for _, c := range candidates {
			words = append(words, quote(c.word+":"+c.help))
		}
		return strings.Join(words, " ")
	}
	fmt.Fprintf(w, `#compdef a365
_a365() {
    local -a candidates flags=(%s)
    case "${(j: :)${(@)words[2,CURRENT-1]:#-*}}" in
`, described(flags))
	for _, c := range commands {
		fmt.Fprintf(w, "        %s) candidates=(%s) ;;\n", quote(c.command), described(c.candidates))
	}
	fmt.Fprint(w, `    esac
    _describe 'command' candidates
    _describe 'option' flags
}
_a365 "$@"
`)
}

func writeFish(w io.Writer, commands []completion, flags []candidate) {
	fmt.Fprint(w, `# a365 fish completion
function __a365_after
    set -l words (commandline -opc | string match -v -- '-*')
    test "$words[2..]" = "$argv"
end
`)
	for _, c := range commands {
		for _, next := range c.candidates {
			fmt.Fprintf(w, "complete -c a365 -n %s -a %s -d %s\n", quote("__a365_after "+c.command), next.word, quote(next.help))
		}
	}
	for _, flag := range flags {
		fmt.Fprintf(w, "complete -c a365 -l %s -d %s\n", strings.TrimPrefix(flag.word, "--"), quote(flag.help))
	}
}
