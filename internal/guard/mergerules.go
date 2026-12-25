package guard

import (
	"regexp"
	"slices"
	"strings"
)

// maxCheckDepth is how many checks may nest, through eval and a shell's -c, before the merge rule
// stops with ErrTooDeep. The Python's 1000 frames run out at 332 nested evals, so the Go stops below
// that, well past any real call. A call nested deeper that says merge is refused with the check-failed
// line, as the Python's RecursionError refuses it.
const maxCheckDepth = 100

// mergeRulesRaw is the hook's RAW: a merge in text that runs as code nothing here parses. Its \b, \W
// and \s are Python's, through pytext.go's classes.
var mergeRulesRaw = regexp.MustCompile(PyBoundaryBefore + `gh` + PyNotWordClass + `+pr` + PyNotWordClass + `+merge` +
	PyBoundaryAfter + `|pulls/[^/` + PySpaceSet + `]+/merge` + PyBoundaryAfter + `|mergePullRequest|enablePullRequestAutoMerge`)

// mergeRulesUnquote drops QUOTING's quotes and backslashes, as a shell would before running the text.
var mergeRulesUnquote = strings.NewReplacer(`"`, "", `'`, "", `\`, "")

// mergeRulesShells are the shells whose -c code the rule checks as shell code (SHELLS).
var mergeRulesShells = map[string]bool{"bash": true, "sh": true, "zsh": true, "dash": true, "ksh": true}

// mergeRulesMentions are the commands that only mention a merge (MENTIONS).
var mergeRulesMentions = map[string]bool{"echo": true, "printf": true, "grep": true, "egrep": true, "fgrep": true, "rg": true}

// mergeRulesInterpreter, mergeRulesShellCode and mergeRulesInterpreterCode are INTERPRETER,
// SHELL_CODE and INTERPRETER_CODE, each matched whole as fullmatch matches it.
var (
	mergeRulesInterpreter     = regexp.MustCompile(`^(?:python[0-9.]*|node|perl|ruby|php|deno|bun|osascript)$`)
	mergeRulesShellCode       = regexp.MustCompile(`^-[A-Za-z]*c[A-Za-z]*$`)
	mergeRulesInterpreterCode = regexp.MustCompile(`^(?:-[A-Za-z]*[ceEp]|--eval|--print)$`)
)

func init() {
	register(Rule{Name: RulesMerge, FailClosed: true, Check: mergeRulesCheck})
}

// mergeRulesCheck is the hook's check(code): a *Blocked naming the form when the call's code merges a
// PR other than by a lone swarm.sh merge, nil when it does not, and ErrTooDeep when it nests past
// maxShellDepth or maxCheckDepth.
func mergeRulesCheck(c Call) error {
	return (&mergeRulesRun{passed: map[mergeRulesKey]int{}}).check(c.Code, "")
}

// mergeRulesKey is one check's code and the via its refusal names.
type mergeRulesKey struct{ code, via string }

// mergeRulesRun is one call's check: the checks open, and each check that passed with the depth it
// passed at, so a word list of evals, each of which checks the rest again, costs no more than its
// square, where the Python's walk doubles with each eval. A check that passed at a depth passes at
// any depth above it, with more room left.
type mergeRulesRun struct {
	depth  int
	passed map[mergeRulesKey]int
}

// check is the hook's check(code, via).
func (r *mergeRulesRun) check(code, via string) error {
	key := mergeRulesKey{code, via}
	if d, ok := r.passed[key]; ok && r.depth <= d {
		return nil
	}
	if r.depth > maxCheckDepth {
		return ErrTooDeep
	}
	r.depth++
	err := r.commands(code, via)
	r.depth--
	if err == nil {
		r.passed[key] = r.depth
	}
	return err
}

// commands checks each command of code with words or bodies, fed the text of each such command before
// it in its pipeline and its own bodies. A swarm.sh merge counts as joined with more than one command,
// a via, a nested command or a trailing &.
func (r *mergeRulesRun) commands(code, via string) error {
	parsed, err := Parse(PyStrip(code))
	if err != nil {
		return err
	}
	var cmds []ShellCommand
	for _, c := range parsed {
		if len(c.Words) > 0 || len(c.Bodies) > 0 {
			cmds = append(cmds, c)
		}
	}
	earlier := map[int][]string{} // the text of each command so far, by pipeline
	for _, cmd := range cmds {
		fed := slices.Concat(earlier[cmd.Pipe], cmd.Bodies)
		earlier[cmd.Pipe] = append(earlier[cmd.Pipe], mergeRulesText(cmd))
		joined := len(cmds) > 1 || via != "" || cmd.Nested || cmd.End == "&"
		if err := r.command(cmd, fed, via, joined); err != nil {
			return err
		}
	}
	return nil
}

// command is the hook's check_cmd: one simple command, fed the text piped or heredoc'd into it. Every
// word is read as a command name, so env gh pr merge is gh's, unless the first is a mention.
func (r *mergeRulesRun) command(cmd ShellCommand, fed []string, via string, joined bool) error {
	args := cmd.Words
	for len(args) > 0 && suiteAssignment.MatchString(args[0]) {
		args = args[1:]
	}
	if cmd.File && mergeRulesRawIn(slices.Concat([]string{mergeRulesText(cmd)}, fed)) {
		return NewBlocked("a merge written to a file")
	}
	if len(args) == 0 || mergeRulesMentions[suiteBase(args[0])] {
		return nil
	}
	for i, w := range args {
		b, rest := suiteBase(w), args[i+1:]
		var err error
		switch {
		case b == "gh":
			err = mergeRulesGh(rest, fed, via)
		case b == "swarm.sh" && len(rest) > 0 && rest[0] == "merge" && joined:
			err = NewBlocked("swarm.sh merge joined to another command" + via)
		case b == "tee" && mergeRulesRawIn(fed):
			err = NewBlocked("a merge written to a file")
		case mergeRulesShells[b] || b == "eval" || mergeRulesInterpreter.MatchString(b):
			err = r.code(b, rest, fed)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// mergeRulesGh is the hook's check_gh: gh pr merge, or gh api with a merge in its words or in what is
// fed to it.
func mergeRulesGh(rest, fed []string, via string) error {
	args := GhWords(rest)
	if len(args) >= 2 && args[0] == "pr" && args[1] == "merge" {
		return NewBlocked("gh pr merge" + via)
	}
	if len(args) >= 1 && args[0] == "api" && mergeRulesRawIn(slices.Concat(rest, fed)) {
		return NewBlocked("gh api merge" + via)
	}
	return nil
}

// code is the hook's check_code for b, a shell, eval or an interpreter: its code is the word after its
// code flag (-c, -e), looked for only before the last word, and whatever reaches its stdin. A shell's
// code and eval's are checked as shell code under a via of their own, which replaces the one around them.
func (r *mergeRulesRun) code(b string, rest, fed []string) error {
	if b == "eval" {
		return r.check(strings.Join(rest, " "), " via eval")
	}
	flag := mergeRulesInterpreterCode
	if mergeRulesShells[b] {
		flag = mergeRulesShellCode
	}
	k := slices.IndexFunc(rest[:max(len(rest)-1, 0)], flag.MatchString)
	if k >= 0 && mergeRulesShells[b] {
		if err := r.check(rest[k+1], " via "+b+" "+rest[k]); err != nil {
			return err
		}
	} else if k >= 0 && mergeRulesRawIn([]string{rest[k+1]}) {
		return NewBlocked("a merge in " + b + " code")
	}
	if mergeRulesRawIn(fed) {
		return NewBlocked("a merge fed to " + b)
	}
	return nil
}

// mergeRulesRawIn is the hook's raw over parts joined by spaces: RAW in them seen through quotes and
// backslashes (mer"ge, mer\ge), as a shell would run them.
func mergeRulesRawIn(parts []string) bool {
	return mergeRulesRaw.MatchString(mergeRulesUnquote.Replace(strings.Join(parts, " ")))
}

// mergeRulesText is the hook's text: a command's words and then its bodies, joined by spaces.
func mergeRulesText(cmd ShellCommand) string {
	return strings.Join(slices.Concat(cmd.Words, cmd.Bodies), " ")
}
