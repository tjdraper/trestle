package cli

import (
	"regexp"
	"strings"
)

var flagPattern = regexp.MustCompile(`--[a-z]+`)

// completionWords are a command's flags and the words its first argument can be.
func completionWords(cmd command) []string {
	return append(flagPattern.FindAllString(cmd.usage, -1), cmd.choices...)
}

func runCompletion(inv *invocation, args []string) error {
	pos, err := inv.parse(inv.flags(false), args, 1, 1)
	if err != nil {
		return err
	}
	switch pos[0] {
	case "bash":
		inv.printf("%s", bashCompletion())
	case "zsh":
		// zsh runs bash's completion through bashcompinit.
		inv.printf("autoload -U +X bashcompinit && bashcompinit\n%s", bashCompletion())
	case "fish":
		inv.printf("%s", fishCompletion())
	default:
		return usageError("the shell is bash, zsh, or fish")
	}
	return nil
}

func bashCompletion() string {
	var b strings.Builder
	names := []string{"runner"}
	b.WriteString("_trestle() {\n\tlocal cur=${COMP_WORDS[COMP_CWORD]}\n")
	b.WriteString("\tif [ \"$COMP_CWORD\" -eq 1 ]; then\n")
	for _, cmd := range commandList() {
		names = append(names, cmd.name)
	}
	b.WriteString("\t\tCOMPREPLY=($(compgen -W \"" + strings.Join(names, " ") + "\" -- \"$cur\"))\n\t\treturn\n\tfi\n")
	b.WriteString("\tcase ${COMP_WORDS[1]} in\n")
	b.WriteString("\t\trunner) COMPREPLY=($(compgen -W \"install uninstall --associated-bundle-id\" -- \"$cur\")) ;;\n")
	for _, cmd := range commandList() {
		if words := completionWords(cmd); len(words) > 0 {
			b.WriteString("\t\t" + cmd.name + ") COMPREPLY=($(compgen -W \"" + strings.Join(words, " ") + "\" -- \"$cur\")) ;;\n")
		}
	}
	b.WriteString("\tesac\n}\ncomplete -o default -F _trestle trestle\n")
	return b.String()
}

func fishCompletion() string {
	var b strings.Builder
	b.WriteString("complete -c trestle -f\n")
	b.WriteString("complete -c trestle -n __fish_use_subcommand -a runner -d 'Run the runner'\n")
	b.WriteString("complete -c trestle -n '__fish_seen_subcommand_from runner' -a 'install uninstall'\n")
	for _, cmd := range commandList() {
		b.WriteString("complete -c trestle -n __fish_use_subcommand -a " + cmd.name + " -d '" + strings.ReplaceAll(cmd.summary, "'", `\'`) + "'\n")
		when := "-n '__fish_seen_subcommand_from " + cmd.name + "'"
		for _, f := range flagPattern.FindAllString(cmd.usage, -1) {
			flag := "complete -c trestle " + when + " -l " + strings.TrimPrefix(f, "--")
			if f == "--cwd" {
				flag += " -r -a '(__fish_complete_directories)'"
			}
			b.WriteString(flag + "\n")
		}
		if len(cmd.choices) > 0 {
			b.WriteString("complete -c trestle " + when + " -a '" + strings.Join(cmd.choices, " ") + "'\n")
		}
	}
	return b.String()
}
