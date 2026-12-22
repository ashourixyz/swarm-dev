package main

// merge_after_steps.go is the steps merge starts once a PR has merged (merge_pr's tail and merge_landed in
// bin/lib/merge.sh), each over its own package's Go: in this process where bash runs the binary, and
// through the bridge where bash runs a swarm.sh of its own (close_when_idle's starter, which stays bash,
// and the tell to a builder). Nothing runs it yet: it has no entry and no marker, and merge-switch fills
// merge's Steps from it, a method value or one closure each. Each method's signature holds only strings,
// []string, ints and error, so internal/merge takes them with no type of this file. fixmain.MainKey and
// fixmain.CIData have that shape already (CIData is ci_data as $( ) gives it), so merge-switch takes them
// as they are. Bash hands merge's call line (stateCallLineVar) to reconcile, the ready tell, the clear and
// fix-main; here they read it from this process's environment.

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/drive"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/release"
)

const (
	// mergeAfterStepsDieTemp is reconcile's own die file, <TMPDIR>/swarm-die.<random>, as main makes merge's.
	mergeAfterStepsDieTemp = "/swarm-die"
	// mergeAfterStepsTellTemp is the message the nudge hands tell, as pull_forward's mktemp named it.
	mergeAfterStepsTellTemp = "/swarm-pull"
	// mergeAfterStepsNudge is the tell's kind for a builder told to pull.
	mergeAfterStepsNudge = "nudge"
	// mergeAfterStepsNoMarket stands for the marketplace in the upgrade's warning when the plugin runs from a
	// checkout, as release_upgrade names it.
	mergeAfterStepsNoMarket = "<marketplace>"
)

// mergeAfterSteps is the steps over one merge's call: its frame, store and streams.
type mergeAfterSteps struct{ c *call }

// background is the call as bash's `( ... ) &` runs a step: args its own, stdin /dev/null, and no die
// file or event fields, which binary_run hands only a run at the level of merge's own die file.
func (s mergeAfterSteps) background(args ...string) *call {
	b := s.sub(args...)
	b.stdin = nil
	return b
}

// sub is the call as bash's `( ... )` with no & runs a step: merge's stdin kept, the rest as background.
func (s mergeAfterSteps) sub(args ...string) *call {
	b := *s.c
	b.args, b.frame.dieFile, b.frame.fieldsFile = args, "", ""
	return &b
}

// Reconcile is `reconcile --pid <pid>` with a die file of its own, <pid> the command a retired review
// agent's pane waits on. It gives reconcile's exit code and its die file's first line, "" when it wrote
// none, so merge logs reconcile's own line and never takes it for its outcome. With no temp file to be had
// it runs with none, as bash read /dev/null for a die file main could not make. Its closes get the
// backlog conductor's name, which binary_run hands reconcile (BINARY_BACKLOG_ENTRIES) and may not hand merge.
func (s mergeAfterSteps) Reconcile(pid int) (code int, die string) {
	args := []string{reconcilePidFlag, strconv.Itoa(pid)}
	r := *s.c
	if !r.frame.backlogSet {
		r.frame.backlog, r.frame.backlogSet = drive.BacklogConductor(r.frame.project), true
	}
	st, ok := r.store.(iface.StampStore)
	if !ok {
		return readyTellReconcile(&r, args, ""), ""
	}
	file, err := st.CreateTemp(nextTmpDir()+mergeAfterStepsDieTemp, nil)
	if err != nil {
		return readyTellReconcile(&r, args, ""), ""
	}
	defer func() { _ = st.Remove(file) }()
	code = readyTellReconcile(&r, args, file)
	text, _ := st.ReadFile(file)
	die, _, _ = strings.Cut(string(text), "\n")
	return code, die
}

// StoryNote is `_story-note <url> <slug> <epic> <why>` run in the background: story <slug>'s conductor
// hears its PR merged, with merge's caveat <why>. It gives the entry's exit code.
func (s mergeAfterSteps) StoryNote(url, slug, epic, why string) int {
	return storyNoteCmd(s.background(url, slug, epic, why))
}

// ReadyTell is `_ready-tell --pid <pid> <url> <oid> <files> <before> <prev>` run in the background: the
// conductors hear what board PR <url> made ready. It gives the entry's exit code. A signal that stopped
// its reconcile ends the tell at once, as it ended bash's subshell, and gives reconcile's code, 128 plus
// the signal's number, without ending merge (mergeAfterStepsStopped).
func (s mergeAfterSteps) ReadyTell(pid int, url, oid, files, before, prev string) int {
	b := s.background(reconcilePidFlag, strconv.Itoa(pid), url, oid, files, before, prev)
	return mergeAfterStepsStopped(func(exit func(int)) int { return readyTellCmd(b, exit) })
}

// mergeAfterStepsExit is the code an entry handed the exit mergeAfterStepsStopped gave it.
type mergeAfterStepsExit struct{ code int }

// mergeAfterStepsStopped runs run with an exit that ends it at once, as os.Exit ended the entry's own
// process, its defers run on the way, and gives the code that exit was handed; else run's own code.
func mergeAfterStepsStopped(run func(exit func(int)) int) (code int) {
	defer func() {
		p := recover()
		if p == nil {
			return
		}
		e, ok := p.(mergeAfterStepsExit)
		if !ok {
			panic(p)
		}
		code = e.code
	}()
	return run(func(n int) { panic(mergeAfterStepsExit{code: n}) })
}

// ClearRed is clear_red_main <key> <sha> <why> run in the background: `_clear-red-main`, CI on the base
// green at <sha> clearing that key's red. It gives the entry's exit code.
func (s mergeAfterSteps) ClearRed(key, sha, why string) int {
	return fixMainClear(s.background(key, sha, why))
}

// FixMain is `_fix-main-story --target <target> <owner/repo> <sha> <base> <checks> <note>` in a subshell:
// the fix-main story for CI on the base red at <sha>, <note> the red's note: line, "" for none. It gives
// the entry's exit code.
func (s mergeAfterSteps) FixMain(target, repo, sha, base, checks, note string) int {
	return fixMainStory(s.sub(fixMainTargetFlag, target, repo, sha, base, checks, note))
}

// MainNotes is `_main-notes <owner/repo> <target> <ok>` as merge runs it, with merge's own die file and
// event fields: a die there is merge's outcome, as bash's set -e stopped merge on it. It gives the
// entry's exit code.
func (s mergeAfterSteps) MainNotes(repo, target, ok string) int {
	c := *s.c
	c.args = []string{repo, target, ok}
	return entries["_main-notes"].run(&c)
}

// Conductor is conductor_name <epic>: the name of epic's conductor, as a Finish PR's branch names it.
func (s mergeAfterSteps) Conductor(epic string) string {
	return conductor.Name(s.c.frame.project, epic)
}

// AgentPane is agent_field <name> pane_id: the pane of this project's that holds name now, "" for none or
// for a herdr list that cannot be read within redScanBound.
func (s mergeAfterSteps) AgentPane(name string) string {
	state, err := s.c.frame.stateDir()
	if err != nil {
		return ""
	}
	list, _ := herdr.Runner{Ctx: s.c.ctx, Group: true}.Agents(redScanBound)
	pane, _ := agentnames.Field(list, agentnames.OwnPanes(s.c.store, state), agentnames.Query{Name: name, Field: agentnames.FieldPane})
	return pane
}

// CloseIdleStart is close_when_idle <name> <pane> <pid> through the `_close-idle-start` arm: the waiter
// that closes a Finish PR's conductor once <pid>, this merge, has exited. Its line goes to merge's stdout.
// It gives the arm's exit code.
func (s mergeAfterSteps) CloseIdleStart(name, pane string, pid int) int {
	return reconcileArmsCloseIdleStart(s.c, name, pane, pid)
}

// ReleaseParent is release_parent's read: "" when <merge commit>'s first parent is <checked>, the base
// the release check read, else why not, which merge logs as unchecked and prints as a warning.
func (s mergeAfterSteps) ReleaseParent(repo, mergeSHA, base, checked string) string {
	d := release.Deps{Repo: git.Repo{}, Host: gh.Host{}, ProjectDir: s.c.frame.project}
	return d.Parent(release.ParentIn{Repo: repo, Merge: mergeSHA, Base: base, Checked: checked,
		Fetch: readerReleaseReadsFetch(s.c, s.c.frame.project)})
}

// ReleaseUpgrade is release_upgrade: `_release-upgrade` with args, its eighteen words as bash gives them
// (releaseUpgradeUsage), in a subshell with merge's stdin, stdout and stderr. When it ends with anything
// but 0 (a signal stopped it, or the words were wrong) it prints release_upgrade's warning, word for word,
// and nothing changes merge's result.
func (s mergeAfterSteps) ReleaseUpgrade(args []string) {
	code := releaseUpgrade(s.sub(args...))
	if code == 0 {
		return
	}
	// Each word as bash's $3, $PLUGIN and so on gave it: "" past the words given.
	at := func(i int) string {
		if i < len(args) {
			return args[i]
		}
		return ""
	}
	version, id, market := at(2), at(11), mergeAfterStepsNoMarket
	if at(13) != "" {
		market = at(12)
	}
	_, _ = fmt.Fprintf(s.c.stdout, "warning: the plugin update after the merge stopped (the swarm binary exited %d), so it may be part done: "+
		"run swarm.sh update, then %s/plugins/cache/%s/%s/%s/bin/swarm.sh upgrade in each project with agents\n",
		code, updateConfigDir(), market, releaseUpgradeName(id), version)
}

// Nudge is pull_forward's tell to story <slug>'s builder: answer is `_pull-forward`'s whole print, its
// `tell: <why>` line and then the message, which goes to `swarm.sh tell <slug> nudge` (a swarm.sh of its
// own, as bash ran it: main logs its tell:nudge line) within wait seconds (at least 1, as within floors
// them), stdin /dev/null and its stderr with its stdout. It gives tell's exit code (bridgeCutExit when wait cut it, as within's) and the last
// line it printed. err is set, and nothing is sent, for an answer with no tell: line and for a message
// file mktemp could not make, err's text then being bash's "mktemp failed".
func (s mergeAfterSteps) Nudge(slug, answer string, wait int) (code int, last string, err error) {
	answer = strings.TrimRight(answer, "\n")
	if !strings.HasPrefix(answer, pullForwardTell) {
		return 0, "", errors.New("_pull-forward gave no " + strings.TrimSpace(pullForwardTell) + " line, so there is no message to send")
	}
	msg := answer
	if _, rest, ok := strings.Cut(answer, "\n"); ok {
		msg = rest
	}
	st, ok := s.c.store.(iface.StampStore)
	if !ok {
		return 0, "", errors.New("mktemp failed")
	}
	file, err := st.CreateTemp(nextTmpDir()+mergeAfterStepsTellTemp, []byte(msg+"\n"))
	if err != nil {
		return 0, "", errors.New("mktemp failed")
	}
	defer func() { _ = st.Remove(file) }()
	var out bytes.Buffer
	t := s.background()
	t.stderr = &out
	code = t.bridgeFor(time.Duration(max(wait, 1))*time.Second, &out, "tell", slug, mergeAfterStepsNudge, file)
	text := strings.TrimRight(out.String(), "\n")
	return code, text[strings.LastIndex(text, "\n")+1:], nil
}
