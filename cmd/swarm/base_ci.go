package main

// base_ci.go is the _base-ci entry, which waits on the head a base merge made with wait-pr's own wiring
// in process and reads how it ended through internal/merge's BaseCI. merge's BasePRNow runs in-process.

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"sync"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/waitpr"
)

// baseCIArgs and baseCIPRNowArgs are how many arguments each entry takes.
const (
	baseCIArgs = 8
)

// baseCINoRun is _base-ci's exit when the wait ended on a pull_request workflow with no run, which bash's
// base_wait lets pass while the base has moved since.
const (
	baseCINoRun = 3
)

// baseCIGrace is the setting wait-pr reads its grace from, which _base-ci sets to merge's own.
const baseCIGrace = "SWARM_WAIT_PR_GRACE"

// baseCIWhole is MERGE_LEFT when it is known: whole seconds, as base_ci's ^[0-9]+$ took it.
var baseCIWhole = regexp.MustCompile(`^[0-9]+$`)

// baseCIPRNowHost is the gh merge's BasePRNow reads through: in a process group of its own, which the end of the
// wait kills whole, as within killed gh and all it ran.
var baseCIPRNowHost iface.CodeHost = gh.Host{Group: true}

func init() {
	register("_base-ci", entry{needsFrame: true, run: func(c *call) int {
		return baseCIEntry(c, os.Getenv, signalsReportCatch, os.Exit)
	}})
}

// baseCIEntry is the _base-ci entry, `<owner/repo> <n> <old> <new> <base> <grace> <left> <why-file>`:
// wait-pr --head <new> on the PR, in process, with --timeout <left> when <left> is whole seconds shorter
// than wait-pr's own limit (MERGE_LEFT, - when not known), and getenv with WAIT_PR_FRESH set and <grace>
// as its grace (MERGE_CI_GRACE). Its lines, stdout and stderr together, go to stdout as they come. It
// exits 0 on green, baseCINoRun for a workflow with no run, else 1, with BaseCI's refusal in <why-file>.
// An empty <why-file> (bash's mktemp failed) waits on nothing: the unread refusal goes to stdout, exit 1.
// A wrong number of arguments exits 1 with the line on stderr. A TERM, HUP or INT ends as wait-pr's
// catch ends it.
func baseCIEntry(c *call, getenv func(string) string, catch statusCatch, exit func(int)) int {
	if len(c.args) != baseCIArgs {
		return c.die(1, "_base-ci takes <owner/repo> <n> <old> <new> <base> <grace> <left> <why-file>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	a := c.args
	w := merge.BaseCIWait{Repo: a[0], N: a[1], Old: a[2], New: a[3],
		Base: a[4]} // outcome-scan: ok _base-ci's own <base> argument, read from no file
	if a[7] == "" {
		_, _ = fmt.Fprintln(c.stdout, merge.BaseCIUnkept(w))
		return 1
	}
	env := func(key string) string {
		switch key {
		case waitPrFresh:
			return "1"
		case baseCIGrace:
			return a[5]
		}
		return getenv(key)
	}
	out := &baseCIOut{to: c.stdout}
	wc := *c
	wc.args, wc.stdout, wc.stderr = baseCIWaitArgs(w, a[6], env), out, out
	w.Exit = waitPrRun(&wc, env, catch, exit)
	w.Out = out.kept.String()
	cause, refusal := merge.BaseCI(w)
	if cause == "" {
		return 0
	}
	if err := c.store.WriteFile(a[7], []byte(refusal+"\n")); err != nil {
		_, _ = fmt.Fprintf(c.stderr, "swarm: _base-ci: cannot write the refusal to %s: %v\n", a[7], err)
	}
	if cause == merge.BaseCINoRun {
		return baseCINoRun
	}
	return 1
}

// baseCIWaitArgs is wait-pr's arguments for w's wait: --head <new> on the PR, after --timeout <left> when
// left is whole seconds under the limit wait-pr takes from env, as base_ci's ci_cut was. A setting wait-pr
// refuses cuts nothing, and wait-pr then says why.
func baseCIWaitArgs(w merge.BaseCIWait, left string, env func(string) string) []string {
	args := []string{"--head", w.New, "https://github.com/" + w.Repo + "/pull/" + w.N}
	if !baseCIWhole.MatchString(left) {
		return args
	}
	limit, err := waitpr.ParseArgs(args, env)
	n, bad := strconv.Atoi(left)
	if err != nil || bad != nil || n >= limit.Limit {
		return args
	}
	return append([]string{"--timeout", left}, args...)
}

// baseCIOut is the wait's stdout and stderr in one, as base_ci's 2>&1 | tee had them: each write goes on
// to the entry's stdout as it comes and is kept for BaseCI. Writes from the wait's reads and its bridge's
// copy may come at once, so each takes the lock.
type baseCIOut struct {
	mu   sync.Mutex
	to   io.Writer
	kept bytes.Buffer
}

func (o *baseCIOut) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.kept.Write(p)
	return o.to.Write(p)
}
