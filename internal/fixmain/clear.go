package fixmain

// clear.go is bin/lib/merge.sh's clear_red_main and green_mains and bin/lib/lifecycle.sh's
// main_red_run, rule for rule: a red main cleared once CI shows it fixed, and wait --lead's _fix-main
// run, which hands a red base's head to fix_main. cmd/swarm/fix_main.go runs it.
//
// ci_gate runs in this process, through internal/merge, where bash runs the binary's _ci-gate. The two
// readers of events.tsv, RedMains and Retire, give an error beside what bash went on with, as reds.go
// says; ClearRed and GreenMains pass it on, where bash dropped it.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/prqueue"
)

const (
	clearSwarm      = "/.swarm"            // the project's folder the lock is in
	clearLockSuffix = ".lock"              // ends the lock's name
	clearAbsent     = "(required, absent)" // ends ci_gate fixed's word for a required check with no run
	clearFields     = 4                    // a red main's fields: its sha, repo, base and checks
	clearNoStory    = "; no fix-main story written"

	// The ci_gate modes it runs, and base's exits for a green, a red and a pending head.
	clearFixed, clearBase, clearRequired = "fixed", "base", "required"
	clearGreen, clearRed, clearPending   = 0, 1, 2
)

var (
	// clearRefBad is LEAD_REF_BAD: what git refuses in a branch name.
	clearRefBad = regexp.MustCompile(`[[:space:][:cntrl:]~^:?*\[\\]`)
	// clearUnsafe is each character fix_lock writes as - in the lock's name.
	clearUnsafe = regexp.MustCompile(`[^A-Za-z0-9._-]`)
	// clearEnd is a red check's conclusion and what follows it, which its name does not have.
	clearEnd = regexp.MustCompile(` \((` + logsConclusions + `)\)( .*)?$`)
	// clearRunning ends a check that has not concluded, and clearConcluded is in one that has.
	clearRunning   = regexp.MustCompile(` \((queued|in_progress|waiting|requested|pending)\)$`)
	clearConcluded = regexp.MustCompile(` \((` + logsConclusions + `)\)`)
)

// Clear clears a red main that CI shows fixed, and runs _fix-main.
type Clear struct {
	Host iface.CodeHost
	// Gate is what ci_gate works through. Its Host, Context, Stdout and Stderr are set for each run.
	Gate  merge.Deps
	Store iface.Store
	// Project is the project's folder, PROJECT_DIR, and BoardPaths is board_paths' lines.
	Project, BoardPaths string
	HeadWait            time.Duration // BASE_HEAD_WAIT: how long the read of a base's head may take
	CIWait              time.Duration // BASE_CI_WAIT: how long one ci_gate run may take, all its reads
	LockWait            time.Duration // how long state_lock waits for a lock another holds
	// Lock is state_lock, the board lock's protocol (internal/boardlock), which fix_main takes too.
	Lock frontmatter.Lock
	// RedMains is Reds' RedMains, and Retire its RetireFixes with a why.
	RedMains func() ([]string, error)
	Retire   func(key, why string) ([]string, error)
	// Nwo is lead_nwo: the owner/repo of the board's name for a repo, with prqueue's Nwo codes.
	Nwo func(repo string) (nwo string, code int)
	// Write is fix_main, given a red with no merge named (Target empty).
	Write func(WriteRed) error
	// Record is record_event.
	Record func(command, target, outcome string)
	// Stdout is where ClearRed prints what it retired, and Run its last line.
	Stdout io.Writer
}

// ClearRed is clear_red_main: CI is green at sha for key (MainKey). When RedMains holds a red of key,
// matched as text, and ci_gate fixed shows sha fixes it, it logs main-green, naming the red, and
// retires key's unstarted fixes for why, printing each. Both run under fix_main's lock and only while
// that red is still key's newest: one logged while CI was read is newer than this green. A CI read that
// fails, or runs past CIWait, clears nothing and is no error.
func (c Clear) ClearRed(key, sha, why string) error {
	red, checks, err := c.clearNewest(key)
	if red == "" {
		return err
	}
	repo, base, _ := strings.Cut(key, " ")
	if code, _ := c.clearGate(c.clearFixedArgs(repo, sha, base, red, clearNames(checks))...); code != 0 {
		return nil
	}
	unlock, err := c.clearLock(key)
	if err != nil {
		return err
	}
	defer func() { _ = unlock() }()
	if now, _, err := c.clearNewest(key); now != red {
		return err
	}
	c.Record(redsGreen, sha, key+" "+red)
	retired, err := c.Retire(key, why)
	for _, line := range retired {
		c.clearSay("%s", line)
	}
	return err
}

// clearNewest is the red of key that RedMains holds, its newest, as its sha and its checks; "" for none.
func (c Clear) clearNewest(key string) (sha, checks string, err error) {
	lines, err := c.RedMains()
	for _, line := range lines {
		if redsKey(redsWords(line)[1:]) == key {
			f := append(strings.SplitN(line, " ", clearFields), "", "", "")
			return f[0], f[clearFields-1], err
		}
	}
	return "", "", err
}

// clearNames is the names of red checks, `<name> (<conclusion>)[ <url>]` joined by "; ".
func clearNames(checks string) []string {
	var names []string
	for check := range strings.SplitSeq(checks, "; ") {
		if name := clearEnd.ReplaceAllString(check, ""); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// clearFixedArgs is ci_gate fixed's command line: whether sha shows red, whose checks were names, fixed.
func (c Clear) clearFixedArgs(repo, sha, base, red string, names []string) []string {
	return append([]string{clearFixed, repo, sha, base, red, strings.TrimRight(c.BoardPaths, "\n")}, names...)
}

// clearGate is one ci_gate run within CIWait: its exit, merge.NetCut when the time ran out, and what it
// printed, as $( ) gives it.
func (c Clear) clearGate(args ...string) (code int, out string) {
	ctx, cancel := context.WithTimeout(context.Background(), c.CIWait)
	defer cancel()
	var b bytes.Buffer
	d := c.Gate
	d.Host, d.Context, d.Stdout, d.Stderr = c.Host, ctx, &b, io.Discard
	code = merge.CIGate(d, args)
	if ctx.Err() != nil { // within would have killed it before it answered
		return merge.NetCut, ""
	}
	return code, clearText(b.Bytes())
}

// clearText is b as $( ) gives it.
func clearText(b []byte) string {
	return strings.TrimRight(strings.ReplaceAll(string(b), "\x00", ""), "\n")
}

// clearLockPath is fix_lock's path: the lock fix_main and ClearRed take for key.
func clearLockPath(project, key string) string {
	return project + clearSwarm + "/" + redsFixMain + "." + clearUnsafe.ReplaceAllString(key, "-") + clearLockSuffix
}

// clearLock is fix_lock and state_lock: it takes key's lock, its folder made first. The error has
// state_lock's text.
func (c Clear) clearLock(key string) (unlock func() error, err error) {
	if err := c.Store.MkdirAll(c.Project + clearSwarm); err != nil {
		return nil, err
	}
	lock := clearLockPath(c.Project, key)
	unlock, err = c.Lock(lock, c.LockWait)
	switch {
	case errors.Is(err, frontmatter.ErrLockHeld):
		return nil, fmt.Errorf("board state: %s is locked (%s is still there after %gs); if no swarm.sh is writing it, remove %s and run this again",
			strings.TrimSuffix(lock, clearLockSuffix), lock, c.LockWait.Seconds(), lock)
	case err != nil:
		return nil, fmt.Errorf("board state: cannot take %s", lock)
	}
	return unlock, nil
}

// GreenMains is green_mains, reconcile's read of each red base's CI: it clears each red main whose
// base's head shows it fixed (ClearRed), however it got there: a revert, a re-run, or a merge swarm.sh
// did not make. A head that cannot be read within HeadWait clears nothing. A clear that fails stops it,
// as bash's set -e does.
func (c Clear) GreenMains() error {
	lines, err := c.RedMains()
	for _, line := range lines {
		w := redsWords(line)
		repo, base := w[1], w[2]
		head := c.clearHead(repo, base)
		if head == "" {
			continue
		}
		if cerr := c.ClearRed(repo+" "+base, head, "CI on "+base+" is green at "+redsShort(head)); cerr != nil {
			return errors.Join(err, cerr)
		}
	}
	return err
}

// clearHead is the sha at base's head on GitHub, "" when gh gives none within HeadWait.
func (c Clear) clearHead(repo, base string) string {
	ctx, cancel := context.WithTimeout(context.Background(), c.HeadWait)
	defer cancel()
	got := c.Host.Run(ctx, "api", "--jq", ".sha", "repos/"+repo+"/commits/"+base)
	head := clearText(got.Stdout)
	if got.NoStart != nil || got.CutShort || got.Signal != 0 || got.Exit != 0 || !redsSHA.MatchString(head) {
		return ""
	}
	return head
}

// Run is main_red_run, swarm.sh _fix-main <repo> <base> <sha>: CI on base of repo (the board's name for
// it, `.` for the project's own) was red at sha. It reads base's head and sha's CI again and gives the
// red checks to Write, which writes the fix-main story. It writes none, and its one line says why, when
//   - `stale:` base has moved off sha, CI there is green or pending now, or a check base requires is
//     still running and no required one is red;
//   - `not required:` ci_gate fixed reads sha as its own red's fix, as ClearRed would on the next pass;
//   - `absent:` a check base requires has no run yet, and no required one is red;
//   - `rerun:` every red check was cancelled or timed out in an Actions run on its first attempt, and
//     GitHub took a rerun of each such run's failed jobs (rerunOnce).
//
// A red that a rerun could not clear, or that GitHub refused one for, is written with a note that says so.
//
// The error is what bash dies with: an argument that is no sha or branch name, a repo it cannot
// resolve, or a head or CI it cannot read. Else it is Write's.
func (c Clear) Run(repo, base, sha string) error {
	if !redsSHA.MatchString(sha) {
		return fmt.Errorf("_fix-main: '%s' is not a whole commit sha", sha)
	}
	if base == "" || clearRefBad.MatchString(base) {
		return fmt.Errorf("_fix-main: '%s' is not a branch name", base)
	}
	nwo, code := c.Nwo(repo)
	if code != prqueue.NwoFound {
		why := "gh failed"
		if code == prqueue.NwoNoClone {
			why = "no clone or no origin"
		}
		return fmt.Errorf("_fix-main: cannot read the owner/repo of repo %s (%s)", repo, why)
	}
	head := c.clearHead(nwo, base)
	if head == "" {
		return fmt.Errorf("_fix-main: cannot read the head of %s%s", base, clearNoStory)
	}
	if head != sha {
		c.clearSay("stale: %s is at %s now, not %s%s", base, redsShort(head), redsShort(sha), clearNoStory)
		return nil
	}
	at := base + " at " + redsShort(sha)
	code, out := c.clearGate(clearBase, nwo, sha, base)
	checks, _, _ := strings.Cut(out, "\n")
	switch code {
	case clearRed:
	case clearGreen:
		c.clearSay("stale: CI on %s reads green now%s", at, clearNoStory)
		return nil
	case clearPending:
		c.clearSay("stale: CI on %s reads pending now%s", at, clearNoStory)
		return nil
	default:
		return fmt.Errorf("_fix-main: CI on %s could not be read (exit %d)%s", at, code, clearNoStory)
	}
	if why := c.clearNoFix(nwo, sha, base, clearNames(checks)); why != "" {
		c.clearSay("%s%s", why, clearNoStory)
		return nil
	}
	urls, note := c.rerunOnce(nwo, checks)
	if len(urls) > 0 {
		c.clearSay("rerun: %s%s", strings.Join(urls, " "), clearNoStory)
		return nil
	}
	return c.Write(WriteRed{Repo: nwo, SHA: sha, Base: base, Checks: checks, Note: note, FixRepo: repo})
}

// clearNoFix is why sha, red on the checks names, gets no fix-main story, or "" when it gets one. A red
// check base requires always does, whatever ci_gate fixed waits on: with a required check absent, fixed
// counts every check, so its own red entries cannot tell. A list of required checks that cannot be read
// names none.
func (c Clear) clearNoFix(nwo, sha, base string, names []string) string {
	at := base + " at " + redsShort(sha)
	code, out := c.clearGate(c.clearFixedArgs(nwo, sha, base, sha, names)...)
	if code == clearGreen {
		return "not required: CI on " + at + " is red only on checks " + base + " does not require"
	}
	if hard := c.clearHard(nwo, base, names); hard || code != clearRed {
		return ""
	}
	why, _, _ := strings.Cut(out, "\n")
	waits := strings.Split(why, ";")
	if strings.Contains(why, clearAbsent) {
		return "absent: CI on " + at + " has no run yet of " + clearAbsentNames(waits) + ", which " + base +
			" requires, and no check it requires has failed"
	}
	if slices.ContainsFunc(waits, clearRunning.MatchString) && !slices.ContainsFunc(waits, clearConcluded.MatchString) {
		return "stale: CI on " + at + " has a check " + base + " requires still running"
	}
	return ""
}

// clearHard is whether base requires one of names.
func (c Clear) clearHard(nwo, base string, names []string) bool {
	code, out := c.clearGate(clearRequired, nwo, base)
	required := strings.Split(out, "\n")
	return code == 0 && slices.ContainsFunc(names, func(n string) bool { return slices.Contains(required, n) })
}

// clearAbsentNames is the required checks with no run among fixed's waits, joined by commas.
func clearAbsentNames(waits []string) string {
	var names []string
	for _, w := range waits {
		if name, ok := strings.CutSuffix(strings.TrimPrefix(w, " "), " "+clearAbsent); ok {
			names = append(names, name)
		}
	}
	return strings.Join(names, ",")
}

// clearSay prints one line.
func (c Clear) clearSay(format string, args ...any) {
	_, _ = fmt.Fprintf(c.Stdout, format+"\n", args...)
}
