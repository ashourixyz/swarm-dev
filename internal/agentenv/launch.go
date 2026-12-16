package agentenv

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Launch is one launch wrapper: what LaunchText writes into the file clean_env's typed line runs.
type Launch struct {
	// File is the wrapper's own path, which it deletes before anything else.
	File string
	// Env is swarm.sh's environment, NAME=value strings as os.Environ gives them. A name that is not a
	// shell variable's ([A-Za-z_][A-Za-z0-9_]*) is skipped, as bash imports none such, and the first
	// of two entries for one name wins, as os.Getenv reads it.
	Env []string
	// Names are the story's and agent_env's variable names, space-separated, which story_env and
	// agent_env_names have checked.
	Names string
	// Project is swarm.sh's PROJECT_DIR: SwarmProject's value, absolute, when swarm.sh has one.
	Project string
	// Shell is AGENT_SHELL, which the wrapper execs as words; its first word is the agent's SHELL.
	Shell string
	// Zdotdir is the agent's own ZDOTDIR. Its last element, the agent's name, is SwarmGhCaller's value.
	Zdotdir string
	// Marker is the line the wrapper prints once the environment is set, which clean_env waits for.
	Marker string
}

// launchName is a shell variable's name, the only kind compgen -e lists.
var launchName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// LaunchText is the wrapper bash's launch_file wrote, for /bin/bash to run in the pane's clean shell:
// it deletes itself; exports AGENT_ENV's names, then each name of Env that starts with an
// AGENT_PREFIXES prefix in byte order (as compgen -e lists them), then x.Names, each only when Env
// has it, with Env's value, but SwarmProject with x.Project, so a relative one holds from any
// folder; sets SHELL (Shell's first word) and ZDOTDIR, so every shell the agent starts is that one and
// reads its startup files from the agent's own folder, never HOME's; sets SwarmGhCaller to the
// agent's name, so gh-shim logs its calls under it, and unsets SwarmGhVia and SwarmRunTimed, the
// starting command's, so the agent's own swarm.sh starts afresh; sets GPG_TTY to the pane's own
// terminal, so pinentry asks there, never in the lead's; unsets each HERDR_PANE_ENV variable the
// pane left empty, so a ${NAME-default} applies; prints Marker; and execs Shell. Each value is
// written through Quote, so bash reads it back as it was.
func (l Lists) LaunchText(x Launch) string {
	env := launchEnv(x.Env)
	var prefixed []string
	for n := range env {
		if slices.ContainsFunc(l.AgentPrefixes, func(p string) bool { return strings.HasPrefix(n, p) }) {
			prefixed = append(prefixed, n)
		}
	}
	slices.Sort(prefixed)
	var b strings.Builder
	fmt.Fprintf(&b, "/bin/rm -f -- %s\n", Quote(x.File))
	for _, n := range slices.Concat(l.AgentEnv, prefixed, strings.Fields(x.Names)) {
		v, ok := env[n]
		if !ok {
			continue
		}
		if n == SwarmProject {
			v = x.Project
		}
		fmt.Fprintf(&b, "export %s=%s\n", n, Quote(v))
	}
	shell, _, _ := strings.Cut(x.Shell, " ")
	fmt.Fprintf(&b, "export SHELL=%s ZDOTDIR=%s\n", Quote(shell), Quote(x.Zdotdir))
	fmt.Fprintf(&b, "export %s=%s\nunset %s %s\n", SwarmGhCaller, Quote(x.Zdotdir[strings.LastIndexByte(x.Zdotdir, '/')+1:]), SwarmGhVia, SwarmRunTimed)
	b.WriteString("t=\"$(tty 2>/dev/null)\" && export GPG_TTY=\"${t}\"\n")
	fmt.Fprintf(&b, "for n in %s; do [ -n \"${!n}\" ] || unset \"${n}\"; done\n", strings.Join(l.HerdrPaneEnv, " "))
	fmt.Fprintf(&b, "echo %s\nexec %s\n", Quote(x.Marker), x.Shell)
	return b.String()
}

// LaunchLine is the line clean_env types into the pane's shell to run the wrapper at file: env -i with
// HERDR_ENV=1 and each HERDR_PANE_ENV variable as that shell expands it, so no value is in the line,
// on herdr's argv or in the scrollback, then /bin/bash on the file.
func (l Lists) LaunchLine(file string) string {
	words := []string{"exec /usr/bin/env -i HERDR_ENV=1"}
	for _, n := range l.HerdrPaneEnv {
		words = append(words, n+"=\"$"+n+"\"")
	}
	return strings.Join(append(words, "/bin/bash", Quote(file)), " ")
}

// launchEnv is environ as a map, holding only shell variable names, the first entry for a name kept.
func launchEnv(environ []string) map[string]string {
	env := make(map[string]string, len(environ))
	for _, kv := range environ {
		k, v, ok := strings.Cut(kv, "=")
		if _, seen := env[k]; ok && !seen && launchName.MatchString(k) {
			env[k] = v
		}
	}
	return env
}

// quoteSpecial are the printable characters bash's printf %q puts a backslash before.
const quoteSpecial = " !\"$&'()*,;<>?[\\]^`{|}"

// Quote is s as one shell word that bash reads back as s, as bash's printf %q writes it for plain
// text: a pair of single quotes for an empty s, and a backslash before each character in quoteSpecial, before a # that
// starts s, and before a ~ that starts s or follows a : or =, where bash would expand it. s with a
// byte outside printable ASCII is written $'...' instead, with \n, \t and the like, \\ and \', and
// every other such byte as a three-digit octal escape: bash in any locale reads that back byte for
// byte, where printf %q's own output for it depends on the locale.
func Quote(s string) string {
	if s == "" {
		return "''"
	}
	if strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r > '~' }) {
		return quoteANSI(s)
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if strings.IndexByte(quoteSpecial, c) >= 0 || (c == '#' && i == 0) || (c == '~' && (i == 0 || s[i-1] == ':' || s[i-1] == '=')) {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

// quoteEscapes are the $'...' escapes Quote writes by name.
var quoteEscapes = map[byte]string{'\a': `\a`, '\b': `\b`, '\t': `\t`, '\n': `\n`, '\v': `\v`, '\f': `\f`, '\r': `\r`, '\\': `\\`, '\'': `\'`}

// quoteANSI is s as a $'...' word.
func quoteANSI(s string) string {
	var b strings.Builder
	b.WriteString("$'")
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch e, named := quoteEscapes[c]; {
		case named:
			b.WriteString(e)
		case c < ' ' || c > '~':
			fmt.Fprintf(&b, "\\%03o", c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('\'')
	return b.String()
}
