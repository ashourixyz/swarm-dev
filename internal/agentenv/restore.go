package agentenv

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/merge"
)

// Restore is one restore wrapper: what RestoreText writes into a Claude session's <session>.py, the
// script its resume command starts with when herdr restores the agent's pane after a restart.
type Restore struct {
	// Names are the story's and agent_env's variable names, space-separated, which story_env and
	// agent_env_names have checked.
	Names string
	// Project is swarm.sh's PROJECT_DIR: SwarmProject's value.
	Project string
	// Resume is the session's resume command, <session>.argv: SwarmResume's value.
	Resume string
	// Shell is AGENT_SHELL; its first word is the agent's SHELL.
	Shell string
	// Zdotdir is the session's own ZDOTDIR, <session>.zdotdir, which the wrapper makes afresh.
	Zdotdir string
	// Name is the agent's name: SwarmGhCaller's value.
	Name string
	// GhLog is swarm.sh's SwarmGhLog, empty when it has none.
	GhLog string
	// GhShim is gh-shim's folder, which the wrapper puts first on PATH.
	GhShim string
}

// restoreHerdrEnv is herdr's mark that a shell runs in one of its panes, which LaunchLine sets too.
const restoreHerdrEnv = "HERDR_ENV"

// Keep is what a restore wrapper keeps of the restored pane's environment: the names (HERDR_ENV, each
// HERDR_PANE_ENV, AGENT_ENV and names name), sorted with each once, and the AGENT_PREFIXES prefixes.
func (l Lists) Keep(names string) (keep, prefixes []string) {
	keep = slices.Concat([]string{restoreHerdrEnv}, l.HerdrPaneEnv, l.AgentEnv, strings.Fields(names))
	slices.Sort(keep)
	return slices.Compact(keep), l.AgentPrefixes
}

// restoreTemplate is the wrapper, as bash's resume_file wrote it with Python's f-string, each @key@ a
// value RestoreText puts in. No @ is in the Python itself.
const restoreTemplate = `# swarm.sh's restore wrapper (resume_file): the session's ZDOTDIR made afresh, as clean_env makes an
# agent's, and its allowlisted environment, then its arguments.
import os, shutil, stat, sys
z = @zdotdir@
old = os.umask(0o077)
try:
    os.mkdir(z, 0o700)
except FileExistsError:
    pass
st = os.lstat(z)
if not stat.S_ISDIR(st.st_mode) or st.st_uid != os.getuid():
    sys.exit("swarm: " + z + " is not a folder of this user's, so the agent is not restored")
os.chmod(z, 0o700)
for e in os.listdir(z):
    p = os.path.join(z, e)
    if os.path.isdir(p) and not os.path.islink(p):
        shutil.rmtree(p, ignore_errors=True)
    else:
        try:
            os.unlink(p)
        except FileNotFoundError:
            pass
for f, text in ((".zshenv", @zshenv@), (".zprofile", @zprofile@)):
    with os.fdopen(os.open(os.path.join(z, f), os.O_WRONLY | os.O_CREAT | os.O_TRUNC | os.O_NOFOLLOW, 0o600), "w") as out:
        out.write(text + "\n")
if set(os.listdir(z)) - {".zprofile", ".zshenv"}:
    sys.exit("swarm: " + z + " holds more than its two files, so the agent is not restored")
os.umask(old)
keep = @keep@
env = {k: v for k, v in os.environ.items() if k in keep or k.startswith(@prefixes@)}
env.update(@SwarmProject@=@project@, @SwarmResume@=@resume@, SHELL=@shell@, ZDOTDIR=@zdotdir@,
           @SwarmGhLog@=@ghlog@, @SwarmGhCaller@=@name@, PATH=":".join(p for p in (@ghshim@, env.get("PATH", "")) if p))
env.pop("@SwarmGhVia@", None)
env.pop("@SwarmRunTimed@", None)
try:
    env["GPG_TTY"] = os.ttyname(0)
except OSError:
    pass
for n in @pane@:
    if not env.get(n):
        env.pop(n, None)
os.execvpe(sys.argv[1], sys.argv[1:], env)
`

// RestoreText is the restore wrapper bash's resume_file wrote, byte for byte, for python3 -I to run in
// a restored pane, whose shell holds the user's whole environment. It makes x.Zdotdir afresh at 0700
// with the lists' .zshenv and .zprofile at 0600, and stops before claude starts when that folder is
// not this user's or holds anything more once made. It keeps only Keep's variables, with the restored
// pane's values, so no value is written down; sets SwarmProject, SwarmResume, SHELL (x.Shell's first
// word), ZDOTDIR, SwarmGhLog and SwarmGhCaller, and puts x.GhShim first on PATH; drops SwarmGhVia and
// SwarmRunTimed, and each HERDR_PANE_ENV variable the pane left empty; sets GPG_TTY to the pane's
// terminal; and execs its own arguments. Each value is written as Python's repr writes it, so Python
// reads it back as it was.
//
// ponytail: merge.Repr reads a UTF-8-encoded surrogate (ED A0 80) as one code point, where Python's
// argv gave a \udcXX escape for each of its bytes; no filesystem name this could reach holds one.
func (l Lists) RestoreText(x Restore) string {
	keep, prefixes := l.Keep(x.Names)
	shell, _, _ := strings.Cut(x.Shell, " ")
	return strings.NewReplacer(
		"@zdotdir@", merge.Repr(x.Zdotdir),
		"@zshenv@", merge.Repr(l.ZdotEnv),
		"@zprofile@", merge.Repr(l.ZdotProfile),
		"@keep@", merge.Repr(keep),
		"@prefixes@", restoreTuple(prefixes),
		"@SwarmProject@", SwarmProject, "@project@", merge.Repr(x.Project),
		"@SwarmResume@", SwarmResume, "@resume@", merge.Repr(x.Resume),
		"@shell@", merge.Repr(shell),
		"@SwarmGhLog@", SwarmGhLog, "@ghlog@", merge.Repr(x.GhLog),
		"@SwarmGhCaller@", SwarmGhCaller, "@name@", merge.Repr(x.Name),
		"@ghshim@", merge.Repr(x.GhShim),
		"@SwarmGhVia@", SwarmGhVia,
		"@SwarmRunTimed@", SwarmRunTimed,
		"@pane@", merge.Repr(l.HerdrPaneEnv),
	).Replace(restoreTemplate)
}

// restoreTuple is items as Python's repr of a tuple of them writes it: (), ('a',) or ('a', 'b').
func restoreTuple(items []string) string {
	reprs := make([]string, len(items))
	for i, s := range items {
		reprs[i] = merge.Repr(s)
	}
	if len(reprs) == 1 {
		return "(" + reprs[0] + ",)"
	}
	return "(" + strings.Join(reprs, ", ") + ")"
}

// herdr's limits on a resume command: its arguments, and its bytes joined with a space between each.
const (
	ResumeArgsMax  = 64
	ResumeBytesMax = 8 << 10
)

// ResumeRefusal is why herdr would refuse args as a resume command, or "" when it would take it:
// more than ResumeArgsMax arguments, more than ResumeBytesMax bytes joined, or an argument with an
// apostrophe or a control character (Unicode's Cc: C0, DEL and C1), named by the last --option at or
// before it, else by the first argument. The first argument that breaks a rule is the one named.
func ResumeRefusal(args []string) string {
	if len(args) > ResumeArgsMax {
		return strconv.Itoa(len(args)) + " arguments, more than " + strconv.Itoa(ResumeArgsMax)
	}
	if n := len(strings.Join(args, " ")); n > ResumeBytesMax {
		return strconv.Itoa(n) + " bytes, more than 8 KiB"
	}
	opt := ""
	for _, a := range args {
		if strings.HasPrefix(a, "--") {
			opt = a
		}
		by := cmp.Or(opt, args[0])
		switch {
		case strings.Contains(a, "'"):
			return by + " " + a + " has an apostrophe"
		case strings.ContainsFunc(a, unicode.IsControl):
			return by + " has a control character"
		}
	}
	return ""
}
