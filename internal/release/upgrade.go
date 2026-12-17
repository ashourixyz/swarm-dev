package release

// This file is what bash's release_upgrade and release_move (bin/lib/merge.sh) were, rule for rule:
// after merge --release of this plugin's own repo, the plugin update once the release is confirmed,
// and the move of the running agents onto the new version. cmd/swarm's _release-upgrade entry runs it,
// for bash's release_upgrade, which is now that one call.

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// upgradeUpdateWait is PLUGIN_UPDATE_WAIT: how long each claude plugin update may take.
	upgradeUpdateWait = 300 * time.Second
	// upgradeStartWait is UPGRADE_START_WAIT: the start wait, in seconds, when UpgradeIn.StartWait is
	// empty.
	upgradeStartWait = "120"
	// upgradeFloor is within's floor on a wait: under a second is a second.
	upgradeFloor = 1.0
	// upgradeEdge is within's floor on a deadline: under a millisecond before it, nothing starts.
	upgradeEdge = 0.001
	// upgradeCut is within's exit for a run its wait cut, upgradeNoStart for one that could not start,
	// and upgradeSignal what it adds to the number of a signal that killed the run.
	upgradeCut, upgradeNoStart, upgradeSignal = 142, 127, 128
	// upgradeBusy is what the new copy's upgrade prints when another upgrade runs in the project.
	upgradeBusy = "already runs here"
	// upgradeFrame starts each name of this old copy's frame (SWARMDEV_BIN among them), which the new
	// copy's upgrade runs without, so its binary_ensure finds the new version's binary.
	upgradeFrame = "SWARMDEV_"
	// upgradeCopy is the new copy's swarm.sh under its version's folder.
	upgradeCopy = "/bin/swarm.sh"
)

// upgradeNumber is the start of a string that perl reads as a number, as within reads its wait.
var upgradeNumber = regexp.MustCompile(`^[ \t\n\r\f\v]*[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]+)?`)

// upgradeSpecial are the characters bash's printf %q puts a backslash before, wherever they are.
const upgradeSpecial = " \t\n'\"\\|&;()<>!{}*[?]^$`,"

// upgradeEscapes are the bytes bash's $'...' quoting writes as a named escape.
var upgradeEscapes = map[byte]string{
	0x1b: `\E`, '\a': `\a`, '\v': `\v`, '\b': `\b`, '\f': `\f`, '\n': `\n`, '\r': `\r`, '\t': `\t`,
	'\\': `\\`, '\'': `\'`,
}

// UpgradeIn is what Upgrade reads beside Deps' Host, Store, Clock, Reads and ProjectDir.
type UpgradeIn struct {
	// Repo, Merge, Version and Base are the release: owner/repo, its merge commit, v<Version>, and the
	// branch it merged into.
	Repo, Merge, Version, Base string
	// Green is CI on the base green: ci_gate main's exit MAIN_CI_OK.
	Green bool
	// Checked is release_check's read: every commit the release ships was read.
	Checked bool
	// Upgrade is --upgrade: move the running agents without asking.
	Upgrade bool
	// Exact, Wait, Poll and Sleep are Confirmed's (ConfirmIn).
	Exact, Wait, Poll string
	Sleep             func(time.Duration)
	// StartWait is the raw upgrade start wait: seconds as within reads them, upgradeStartWait when
	// empty.
	StartWait string
	// Home is this copy's root, the plugin's home: its scripts/build.sh --list names the release's files.
	Home string
	// Plugin, Marketplace and Cached are PLUGIN, MARKETPLACE and PLUGIN_CACHED (plugin_id).
	Plugin, Marketplace string
	Cached              bool
	// InstalledID and InstalledWhy are plugin.Installed's answer, read only when Cached is not set: the
	// one install's ID, or why there is not one.
	InstalledID, InstalledWhy string
	// ConfigDir and UserHome are CLAUDE_CONFIG_DIR and HOME: the plugin cache is under ConfigDir, or
	// under UserHome's .claude when ConfigDir is empty.
	ConfigDir, UserHome string
	// Path is the PATH the new copy's upgrade runs with, given the new copy's bin folder:
	// plugin.ReleasePath over upgrade_path's answer.
	Path func(newBin string) string
	// Agents is AgentProjects' input; Upgrade sets its Stderr to Stderr.
	Agents AgentsIn
	// Run runs claude, build.sh --list and each project's upgrade.
	Run iface.Plugin
	// Terminal and ErrTerminal are [[ -t 0 ]] and [[ -t 2 ]]: stdin, and stderr, is a terminal.
	Terminal, ErrTerminal bool
	// Stdin is where Move reads the answer.
	Stdin io.Reader
	// Stdout takes every line; Stderr takes Move's question and AgentProjects' warning.
	Stdout, Stderr io.Writer
}

// upgradeRun is one Upgrade: its input, and the plugin it updates once plugin.Installed is read.
type upgradeRun struct {
	d  Deps
	in UpgradeIn
	// plugin and market are PLUGIN and MARKETPLACE once plugin_installed has run; unnamed is its why.
	plugin, market, unnamed string
	// copy is the new version's swarm.sh in the plugin cache, and hint what to run by hand.
	copy, hint string
}

// Upgrade is release_upgrade, after merge --release of in.Repo: once the release is confirmed, it
// updates the marketplace and the plugin with claude, then moves the running agents onto the new
// version when Move says yes, and asks for the lead sessions to restart. Each step it does not take
// prints why, in the order bash checks them: no own repo, or another repo; CI on the base not green;
// commits no release check read; the release not confirmed (one line for each unmet kind); no named
// install; an update that failed; no new copy. On no from Move it starts no upgrade and prints the
// commands to run, shell-quoted. Each project's upgrade that is cut, fails or finds another one
// running prints a warning, and the next project's runs. None of these is an error: the merge's
// result does not change.
//
// A stop, ctx cancelled with a cause (a TERM, HUP or INT), ends Upgrade at once, with the cause as its
// error, so the entry exits 128+N; a claude, build.sh or upgrade then running is stopped with it.
func (d Deps) Upgrade(ctx context.Context, in UpgradeIn) error {
	u := &upgradeRun{d: d, in: in}
	if !u.own() || !u.allowed() {
		return nil
	}
	if ok, err := u.confirmed(ctx); err != nil || !ok {
		return err
	}
	if u.unnamed != "" {
		u.say("warning: the plugin was not updated and no agent was moved: %s, then %s/plugins/cache/<marketplace>/%s/%s%s upgrade in each project with agents",
			u.unnamed, u.config(), upgradeName(u.plugin), in.Version, upgradeCopy)
		return nil
	}
	if ok, err := u.updated(ctx); err != nil || !ok {
		return err
	}
	if !d.Store.IsFile(u.copy) {
		u.say("warning: the plugin update left no %s, so no agent was moved: %s", u.copy, u.hint)
		return nil
	}
	return u.move(ctx)
}

// say prints one line on stdout.
func (u *upgradeRun) say(format string, a ...any) {
	_, _ = fmt.Fprintf(u.in.Stdout, format+"\n", a...)
}

// own is the own-repo check and plugin_installed: false, with the line, when plugin.json names no
// repo or in.Repo, lower-cased as tr does, is another. Then it sets the plugin to update, the new
// copy's path and the hint.
func (u *upgradeRun) own() bool {
	own, ok := u.d.Reads.PluginRepo()
	if !ok {
		u.say("the plugin's plugin.json names no GitHub repository, so it is not updated")
		return false
	}
	// tr reads a here-string, whose newline the command substitution takes off with the rest.
	if strings.TrimRight(nonfixRulesLower(u.in.Repo), "\n") != own {
		u.say("%s is not this plugin's repo (%s), so the plugin is not updated", u.in.Repo, own)
		return false
	}
	u.plugin, u.market = u.in.Plugin, u.in.Marketplace
	switch {
	case u.in.Cached:
	case u.in.InstalledWhy != "":
		u.unnamed = u.in.InstalledWhy
	default:
		u.plugin, u.market = u.in.InstalledID, upgradeAfterAt(u.in.InstalledID)
	}
	u.copy = u.config() + "/plugins/cache/" + u.market + "/" + upgradeName(u.plugin) + "/" + u.in.Version + upgradeCopy
	u.hint = "run swarm.sh update, then " + u.copy + " upgrade in each project with agents"
	return true
}

// allowed is false, with the line, when CI on the base is not green or the release ships commits no
// release check read.
func (u *upgradeRun) allowed() bool {
	if !u.in.Green {
		u.say("warning: CI on the base is not green, so the plugin was not updated: once v%s is published, %s", u.in.Version, u.hint)
		return false
	}
	if !u.in.Checked {
		u.say("refused: the release ships commits no release check read, so the plugin was not updated and no agent was moved: once they are checked, %s", u.hint)
		return false
	}
	return true
}

// config is ${CLAUDE_CONFIG_DIR:-${HOME}/.claude}.
func (u *upgradeRun) config() string {
	return cmp.Or(u.in.ConfigDir, u.in.UserHome+"/.claude")
}

// confirmed is release_confirmed's answer: true when the release is done. Else it prints the line for
// what is unmet. A wait or poll Confirmed cannot read is printed on stderr and counts as no tag, as
// the bash wrapper fails it closed.
func (u *upgradeRun) confirmed(ctx context.Context) (bool, error) {
	build := u.in.Home + "/scripts/build.sh"
	unmet, ok, err := u.d.Confirmed(ConfirmIn{
		Repo: u.in.Repo, Merge: u.in.Merge, Version: u.in.Version, Base: u.in.Base, Exact: u.in.Exact,
		Wait: u.in.Wait, Poll: u.in.Poll, Sleep: u.in.Sleep, Build: build, Stop: ctx,
		List: func() (string, bool) {
			r := u.in.Run.Script(ctx, iface.StartCall{Path: build, Args: []string{"--list"}, Output: iface.OutputStdout})
			return strings.ReplaceAll(string(r.Output), "\x00", ""), r.Exit == 0 // $( ) drops each NUL
		},
	})
	if ctx.Err() != nil {
		return false, context.Cause(ctx)
	}
	if err != nil {
		_, _ = fmt.Fprintln(u.in.Stderr, err)
		unmet, ok = Unmet{Kind: UnmetTag}, false
	}
	if !ok {
		u.unconfirmed(unmet)
	}
	return ok, nil
}

// unconfirmed prints the line for what Confirmed found unmet.
func (u *upgradeRun) unconfirmed(unmet Unmet) {
	v, hint := u.in.Version, u.hint
	switch unmet.Kind {
	case UnmetList:
		u.say("warning: scripts/build.sh --list cannot name the files v%s's release must hold (%s), so the plugin was not updated: once you have checked that each is uploaded, %s", v, unmet.Why, hint)
	case UnmetFiles:
		u.say("warning: v%s's GitHub release has no uploaded %s, so the plugin was not updated: once each is uploaded, %s", v, strings.Join(unmet.Files, ", "), hint)
	case UnmetBranch:
		u.say("warning: %s is at %s, not at v%s's tag commit %s, so the plugin was not updated: once release.yml has moved it there, %s", confirmBranch, unmet.Branch, v, unmet.Tag, hint)
	case UnmetOther:
		u.say("warning: v%s's tag is on %s, not on %s, the release's own merge commit through the merge queue, so the plugin was not updated and no agent was moved: v%s may hold another PR's code; check what it holds, then %s",
			v, upgradeShort(unmet.Tag), upgradeShort(u.in.Merge), v, hint)
	default:
		u.say("warning: no tag v%s on the base at or after %s with a published GitHub release, so the plugin was not updated: once there is, %s", v, upgradeShort(u.in.Merge), hint)
	}
}

// updated runs claude plugin marketplace update, then, once it succeeds, claude plugin update, each
// within upgradeUpdateWait and KILLed at once when cut, as within does. false, with the line, when
// either fails, is cut or cannot start.
func (u *upgradeRun) updated(ctx context.Context) (bool, error) {
	for _, args := range [][]string{{"plugin", "marketplace", "update", u.market}, {"plugin", "update", u.plugin}} {
		r := upgradeWithin(ctx, upgradeUpdateWait, func(ctx context.Context) iface.StartResult {
			return u.in.Run.Claude(ctx, iface.StartCall{Args: args})
		})
		if r.Stop != nil {
			return false, r.Stop
		}
		if r.Exit != 0 {
			u.say("warning: updating the plugin to %s failed, so no agent was moved: %s", u.in.Version, u.hint)
			return false, nil
		}
	}
	return true, nil
}

// move reads the projects herdr runs agents in (AgentProjects), runs the new copy's upgrade in each
// once Move says yes, else prints the commands, and last asks for the lead sessions to restart.
func (u *upgradeRun) move(ctx context.Context) error {
	path := u.in.Path(strings.TrimSuffix(u.copy, "/swarm.sh"))
	agents := u.in.Agents
	agents.Stderr = u.in.Stderr
	// The bash read agent_projects' lines through a command substitution, its trailing newlines off.
	dirs := strings.Split(strings.TrimRight(strings.Join(AgentProjects(u.d, agents), "\n"), "\n"), "\n")
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	restart, cmds := u.d.ProjectDir, ""
	for _, d := range dirs {
		if d != u.d.ProjectDir {
			restart += ", " + d
		}
		if cmds != "" {
			cmds += ", "
		}
		cmds += "SWARM_PROJECT=" + upgradeQuote(d) + " " + upgradeQuote(u.copy) + " upgrade" // ready to paste
	}
	yes, why, err := Move(ctx, u.in)
	if err != nil {
		return err
	}
	if !yes {
		u.say("upgrade not run: %s: pass --upgrade to swarm.sh merge --release next time, or run %s", why, cmds)
		dirs = nil
	}
	for _, d := range dirs {
		if d == "" {
			continue
		}
		if err := u.start(ctx, d, path); err != nil {
			return err
		}
	}
	u.say("Restart the lead session in %s (/exit, then claude --continue): Claude Code loads %s's hooks only at startup", restart, u.in.Version)
	return nil
}

// start runs `bash <copy> upgrade` in project d, with SWARM_PROJECT and PATH set and the frame's names
// unset, stdin closed, within the start wait, and prints its output, stdout and stderr merged. A cut,
// an exit that is not 0, or an upgrade already running there prints a warning.
func (u *upgradeRun) start(ctx context.Context, d, path string) error {
	raw := cmp.Or(u.in.StartWait, upgradeStartWait)
	call := iface.StartCall{
		Path: u.copy, Args: []string{"upgrade"}, Env: []string{"SWARM_PROJECT=" + d, "PATH=" + path},
		UnsetPrefix: upgradeFrame, Output: iface.OutputMerged,
	}
	r := iface.StartResult{Exit: -1, Cut: true} // a deadline already past starts nothing
	if wait, ok := u.wait(raw); ok {
		r = upgradeWithin(ctx, wait, func(ctx context.Context) iface.StartResult { return u.in.Run.Script(ctx, call) })
	}
	if r.Stop != nil {
		return r.Stop
	}
	out := strings.TrimRight(strings.ReplaceAll(string(r.Output), "\x00", ""), "\n")
	if out != "" {
		u.say("%s", out)
	}
	switch rc := upgradeExit(r); {
	case rc == upgradeCut:
		u.say("warning: swarm.sh upgrade in %s did not start within %ss: run SWARM_PROJECT=%s %s upgrade", d, raw, d, u.copy)
	case rc != 0:
		u.say("warning: swarm.sh upgrade in %s failed (exit %d): run SWARM_PROJECT=%s %s upgrade", d, rc, d, u.copy)
	case strings.Contains(out, upgradeBusy):
		u.say("warning: another swarm.sh upgrade runs in %s, so %s's started nothing: once it ends, run SWARM_PROJECT=%s %s upgrade", d, u.in.Version, d, u.copy)
	}
	return nil
}

// wait is raw as within reads its wait: perl's number at its start (upgradeNumber), at least
// upgradeFloor seconds; or, after an @, a deadline in epoch seconds, false when it is less than
// upgradeEdge away, so nothing starts.
// ponytail: perl's inf and nan read as 0 here; a wait past a Duration is held at the longest one.
func (u *upgradeRun) wait(raw string) (time.Duration, bool) {
	if at, ok := strings.CutPrefix(raw, "@"); ok {
		left := upgradePerl(at) - float64(u.d.Clock().UnixNano())/float64(time.Second)
		return upgradeSeconds(left), left >= upgradeEdge
	}
	return upgradeSeconds(max(upgradePerl(raw), upgradeFloor)), true
}

// Move is release_move: whether merge --release moves the running agents onto v<in.Version>. yes with
// in.Upgrade (--upgrade); else, with in.Terminal, only when the answer to the question it writes on
// in.Stderr is y or yes, in any case; else no. On no, why says why: no terminal to confirm it, or the
// answer. With stderr no terminal, a newline follows the answer there. err is ctx's cause when a stop
// ends the wait for the answer.
func Move(ctx context.Context, in UpgradeIn) (yes bool, why string, err error) {
	if in.Upgrade {
		return true, "", nil
	}
	if !in.Terminal {
		return false, "no terminal to confirm it", nil
	}
	_, _ = fmt.Fprintf(in.Stderr, "Move the running agents onto v%s now? [y/N] ", in.Version)
	ans, err := upgradeAnswer(ctx, in.Stdin)
	if err != nil {
		return false, "", err
	}
	if !in.ErrTerminal {
		_, _ = fmt.Fprintln(in.Stderr)
	}
	if a := nonfixRulesLower(ans); a == "y" || a == "yes" {
		return true, "", nil
	}
	return false, fmt.Sprintf("the answer was '%s', not y", cmp.Or(ans, "no answer")), nil
}

// upgradeAnswer is upgradeLine over r, or ctx's cause once a stop ends ctx first. The read then goes
// on in the background until r gives a byte or fails, and is dropped.
func upgradeAnswer(ctx context.Context, r io.Reader) (string, error) {
	got := make(chan string, 1)
	go func() { got <- upgradeLine(r) }()
	select {
	case ans := <-got:
		return ans, nil
	case <-ctx.Done():
		return "", context.Cause(ctx)
	}
}

// upgradeLine is `read -r ans || ans=""`: the bytes up to the first newline, a byte at a time so
// nothing past it is taken, with NULs dropped and spaces, tabs and newlines off either end, as the
// default IFS trims them; "" when r ends or fails before a newline.
func upgradeLine(r io.Reader) string {
	var line []byte
	b := make([]byte, 1)
	for {
		n, err := r.Read(b)
		if n == 1 && b[0] == '\n' {
			return strings.Trim(string(line), " \t\n")
		}
		if n == 1 && b[0] != 0 {
			line = append(line, b[0])
		}
		if err != nil {
			return ""
		}
	}
}

// upgradeWithin runs f under a ctx that wait cuts, as within bounds its command.
func upgradeWithin(ctx context.Context, wait time.Duration, f func(context.Context) iface.StartResult) iface.StartResult {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	return f(ctx)
}

// upgradeExit is the exit within gives for r: the child's own, upgradeCut for a cut, upgradeNoStart
// for a child that could not start, and upgradeSignal plus N for one signal N killed.
func upgradeExit(r iface.StartResult) int {
	switch {
	case r.Cut:
		return upgradeCut
	case r.NoStart != nil:
		return upgradeNoStart
	case r.Signal != 0:
		return upgradeSignal + r.Signal
	}
	return r.Exit
}

// upgradePerl is s as perl reads a string as a number: its leading number, 0 for none.
func upgradePerl(s string) float64 {
	// A syntax error, no number, gives 0; one too large for a float64 gives ±Inf.
	v, _ := strconv.ParseFloat(strings.TrimLeft(upgradeNumber.FindString(s), " \t\n\r\f\v"), 64)
	return v
}

// upgradeSeconds is s seconds as a Duration, held at the longest one.
func upgradeSeconds(s float64) time.Duration {
	if s*float64(time.Second) >= math.MaxInt64 {
		return math.MaxInt64
	}
	return time.Duration(s * float64(time.Second))
}

// upgradeName is ${PLUGIN%@*}: the plugin ID up to its last @, the whole ID when it has none.
func upgradeName(id string) string {
	if i := strings.LastIndex(id, "@"); i >= 0 {
		return id[:i]
	}
	return id
}

// upgradeAfterAt is ${ID#*@}: the plugin ID past its first @, the whole ID when it has none.
func upgradeAfterAt(id string) string {
	if _, after, ok := strings.Cut(id, "@"); ok {
		return after
	}
	return id
}

// upgradeShort is ${s:0:7}: a commit's first confirmShort characters.
func upgradeShort(s string) string {
	return s[:min(len(s), confirmShort)]
}

// upgradeQuote is bash's printf %q of s, as bash 5 writes it in a UTF-8 locale: a pair of single
// quotes for an empty s; the $'...' form (upgradeANSIC) when s is not UTF-8 or holds a character that
// is not printable; else s with a backslash before each upgradeSpecial character, a # at its start,
// and a ~ at its start or after a : or =. bash 3.2 puts none before a ~, and in its C locale writes
// each byte past ASCII in the $'...' form; either way the line pastes back as s.
func upgradeQuote(s string) string {
	if s == "" {
		return "''"
	}
	if !utf8.ValidString(s) || strings.IndexFunc(s, upgradeUnprintable) >= 0 {
		return upgradeANSIC(s)
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if strings.IndexByte(upgradeSpecial, c) >= 0 || c == '#' && i == 0 ||
			c == '~' && (i == 0 || s[i-1] == ':' || s[i-1] == '=') {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

// upgradeANSIC is bash's ansic_quote of s: $'...' with each upgradeEscapes byte named, each printable
// character as it is, and each other byte (not UTF-8, or part of a character that is not printable)
// as a backslash and three octal digits.
func upgradeANSIC(s string) string {
	var b strings.Builder
	b.WriteString("$'")
	for i := 0; i < len(s); {
		if e, ok := upgradeEscapes[s[i]]; ok {
			b.WriteString(e)
			i++
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n == 1 || upgradeUnprintable(r) {
			_, _ = fmt.Fprintf(&b, `\%03o`, s[i])
			i++
			continue
		}
		b.WriteString(s[i : i+n])
		i += n
	}
	b.WriteString("'")
	return b.String()
}

// upgradeUnprintable is not iswprint(r): no letter, mark, number, punctuation, symbol or space.
// ponytail: Go's Unicode tables, which can differ from the libc's for a few format characters.
func upgradeUnprintable(r rune) bool {
	return !unicode.IsGraphic(r)
}
