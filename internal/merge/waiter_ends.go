package merge

// The waiter's rules: when a swarm.sh merge stops waiting on its PR. A merge claims its PR as it
// starts, so a second merge of the same PR ends at once, naming the first. While it waits (for
// merge's lock, or in the merge queue) it reads the PR now and then, and ends once the PR has merged
// or closed, or once the whole wait has gone past WaitLimit. The binary's _merge-waiter entry
// (cmd/swarm/merge_waiter.go) runs them for bin/lib/merge.sh.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// WaitLimit is the longest a swarm.sh merge waits on its PR, from its start to the PR's merge: the
// lock waits, the base rounds and the merge queue together. It leaves room for the 3 hours queued lets
// a PR wait its turn in the queue (turns) and then an hour for its merge group, the
// check_response_timeout_minutes of this repo's queue, at which GitHub drops the PR itself. A wait past
// it is stuck, and ends saying to run the merge again.
const WaitLimit = 4 * time.Hour

// waiterRead bounds the one gh read of the PR that WaiterCheck makes.
const waiterRead = 30 * time.Second

// waiterStaleAfter is how long past its limit a claim whose pid still runs still counts: by then the
// merge that made it has ended its wait, so a pid that runs is most likely a reused one.
const waiterStaleAfter = time.Hour

// waiterUnwritten is the age at which a claim file that names no pid counts as left by a merge that
// died between its create and its write, which a live one makes a moment apart.
const waiterUnwritten = 10 * time.Second

// The verdicts WaiterClaim and WaiterCheck give, as the first word of the entry's line.
const (
	WaiterClaimed = "claimed" // this run holds the claim; the line goes on with its start, in epoch seconds
	WaiterHeld    = "held"    // another live merge of the PR holds it
	WaiterOn      = "on"      // the PR is open and the limit not passed; the line goes on with the seconds left
	WaiterMerged  = "merged"  // the PR has merged
	WaiterClosed  = "closed"  // the PR has closed unmerged
	WaiterLimit   = "limit"   // the whole wait has passed its limit
)

// Waiter is what the waiter's rules work through: the store and code host, the clock and a sleep, the
// folder of claims (<project>/.swarm/merge-waiters) and the limit, WaitLimit but in tests.
type Waiter struct {
	Store iface.Store
	Host  iface.CodeHost
	Now   func() time.Time
	Pause func(time.Duration)
	Dir   string
	Limit time.Duration
}

// WaiterPR is the PR one merge waits on, and the swarm.sh process that runs that merge (bash's $$).
type WaiterPR struct {
	Repo string // owner/repo
	N    int
	Pid  int
}

// url is the PR's URL, as merge names it.
func (p WaiterPR) url() string { return "https://github.com/" + p.Repo + "/pull/" + strconv.Itoa(p.N) }

// claimPath is the PR's claim file, <dir>/<owner>/<repo>/<n>, the repo in lower case: GitHub's names
// are not case-sensitive, so two merges that spell one repo two ways still meet. A repo that is not two
// names, or has a . or .. part, which would put the claim outside dir, is an error.
func (w Waiter) claimPath(p WaiterPR) (string, error) {
	parts := strings.Split(strings.ToLower(p.Repo), "/")
	if len(parts) != 2 || slices.ContainsFunc(parts, func(s string) bool { return s == "" || s == "." || s == ".." }) {
		return "", fmt.Errorf("%q is not an <owner>/<repo>", p.Repo)
	}
	return path.Join(w.Dir, parts[0], parts[1], strconv.Itoa(p.N)), nil
}

// waiterClaim is what a claim file holds: "<pid> <start, epoch seconds> <command>".
type waiterClaim struct {
	raw     []byte
	pid     int
	since   int64
	command string
}

// readClaim reads the claim at file: gone is true when there is none; a file that names no pid, or
// no start, gives pid 0.
func (w Waiter) readClaim(file string) (c waiterClaim, gone bool, err error) {
	data, err := w.Store.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return c, true, nil
	}
	if err != nil {
		return c, false, err
	}
	c.raw = data
	f := strings.Fields(string(data))
	if len(f) < 2 {
		return c, false, nil
	}
	pid, perr := strconv.Atoi(f[0])
	since, serr := strconv.ParseInt(f[1], 10, 64)
	if perr != nil || serr != nil || pid <= 0 {
		return c, false, nil
	}
	c.pid, c.since, c.command = pid, since, strings.Join(f[2:], " ")
	return c, false, nil
}

// live reports whether claim c still holds the PR for a merge other than p's own: its pid runs, and
// it is not past the limit and waiterStaleAfter. A claim that names no pid holds while it is younger
// than waiterUnwritten.
func (w Waiter) live(file string, c waiterClaim, p WaiterPR) bool {
	if c.pid == 0 {
		info, err := w.Store.Stat(file)
		return err == nil && w.Now().Sub(info.ModTime()) < waiterUnwritten
	}
	if c.pid == p.Pid || !w.Store.Alive(c.pid) {
		return false
	}
	return w.Now().Sub(time.Unix(c.since, 0)) < w.Limit+waiterStaleAfter
}

// Waiting reports whether a swarm.sh merge waits on p's PR: its claim file is there and live, as a
// second merge of the PR reads it. p.Pid is not read, since the caller is no merge. wait --lead asks
// it before it says the merge queue dropped the PR.
func (w Waiter) Waiting(p WaiterPR) (bool, error) {
	file, err := w.claimPath(p)
	if err != nil {
		return false, err
	}
	c, gone, err := w.readClaim(file)
	if err != nil || gone {
		return false, err
	}
	p.Pid = 0
	return w.live(file, c, p), nil
}

// WaiterClaim claims p's PR for p.Pid, its claim file naming command too (merge's own command line),
// and gives the line for bash: `claimed <epoch>` with the start it wrote, or `held <why>` naming the
// live merge that holds the PR. A claim left by a merge that no longer runs is taken over (takeOver).
// It tries waiterTries times, waiterPause apart, while another merge is taking a left claim over, and
// then fails.
func (w Waiter) WaiterClaim(p WaiterPR, command string) (string, error) {
	file, err := w.claimPath(p)
	if err != nil {
		return "", err
	}
	if err := w.Store.MkdirAll(path.Dir(file)); err != nil {
		return "", err
	}
	now := w.Now().Unix()
	line := []byte(fmt.Sprintf("%d %d %s\n", p.Pid, now, strings.Join(strings.Fields(command), " ")))
	for try := 0; try < waiterTries; try++ {
		if try > 0 {
			w.Pause(waiterPause)
		}
		err := w.Store.CreateExclusive(file, line)
		if err == nil {
			return WaiterClaimed + " " + strconv.FormatInt(now, 10), nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
		c, gone, err := w.readClaim(file)
		if err != nil {
			return "", err
		}
		if gone {
			continue
		}
		if w.live(file, c, p) {
			return WaiterHeld + " " + w.heldBy(c, p), nil
		}
		w.takeOver(file, c, p)
	}
	return "", fmt.Errorf("%s was being taken over by another merge through each of %d tries to claim it", file, waiterTries)
}

// The tries WaiterClaim makes, and its pause between them.
const (
	waiterTries = 20
	waiterPause = 100 * time.Millisecond
)

// waiterClear ends the folder beside a claim that the one merge taking a left claim over makes first,
// as merge_lock_clear's <lock>.clear (bin/lib/merge.sh).
const waiterClear = ".clear"

// takeOver removes the claim at file, which read as left (c), under its .clear folder: two merges can
// find one left claim at once, and the first may have claimed afresh before the second removes it. So
// the removal reads the claim again under the folder, and goes only while it still holds what was read
// and is still not live. While another's .clear is there it removes nothing; one older than
// waiterUnwritten was left by a merge that died inside this, and is removed for the next try.
func (w Waiter) takeOver(file string, c waiterClaim, p WaiterPR) {
	clear := file + waiterClear
	if err := w.Store.MakeDir(clear); err != nil {
		if info, serr := w.Store.Stat(clear); serr == nil && w.Now().Sub(info.ModTime()) >= waiterUnwritten {
			_ = w.Store.RemoveDir(clear)
		}
		return
	}
	// The next try reads the claim afresh, so a removal that failed, or one left to the next
	// try, only costs that try.
	defer func() { _ = w.Store.RemoveDir(clear) }()
	again, gone, err := w.readClaim(file)
	if err != nil || gone || string(again.raw) != string(c.raw) || w.live(file, again, p) {
		return
	}
	_ = w.Store.Remove(file)
}

// heldBy is the held line's text: the merge that holds the PR, by its pid, command and start.
func (w Waiter) heldBy(c waiterClaim, p WaiterPR) string {
	who := "a merge that has not yet written its pid"
	if c.pid > 0 {
		who = "pid " + strconv.Itoa(c.pid)
		if c.command != "" {
			who += ", swarm.sh " + c.command
		}
		who += ", since " + time.Unix(c.since, 0).UTC().Format(time.RFC3339)
	}
	return fmt.Sprintf("another swarm.sh merge already waits on %s (%s): this run did nothing, and that one says how the merge ends", p.url(), who)
}

// WaiterCheck gives the line for bash: with read, it reads p's PR once, and gives `merged <why>` or
// `closed <why>` once the PR has merged or closed; else `limit <why>` once the wait that started at
// since (epoch seconds) has gone past the limit; else `on <seconds left>`. A read that fails reads as
// open, so only the limit can end the wait then; without read only the clock is looked at. since below
// 0 is a start not known (no claim), with no limit to pass: the line is `on -`.
func (w Waiter) WaiterCheck(ctx context.Context, p WaiterPR, since int64, read bool) string {
	state := ""
	if read {
		state = w.state(ctx, p)
	}
	switch state {
	case "MERGED":
		return WaiterMerged + " already merged: " + p.url() + " merged while this run waited, by another swarm.sh merge or by hand; this run merged nothing"
	case "CLOSED":
		return WaiterClosed + " " + p.url() + " is CLOSED, not open: it closed while this run waited; nothing was merged"
	}
	if since < 0 {
		return WaiterOn + " -"
	}
	waited := w.Now().Sub(time.Unix(since, 0))
	if waited >= w.Limit {
		return fmt.Sprintf("%s timed out: this run has waited on %s for %s, past merge's limit of %s on the whole wait; nothing was merged: run this swarm.sh merge again",
			WaiterLimit, p.url(), waited.Truncate(time.Second), w.Limit)
	}
	return WaiterOn + " " + strconv.FormatInt(int64((w.Limit-waited+time.Second-1)/time.Second), 10)
}

// state is the PR's state as gh reads it (OPEN, MERGED or CLOSED), or "" when the read fails.
func (w Waiter) state(ctx context.Context, p WaiterPR) string {
	ctx, cancel := context.WithTimeout(ctx, waiterRead)
	defer cancel()
	r := w.Host.Run(ctx, "pr", "view", strconv.Itoa(p.N), "--repo", p.Repo, "--json", "state")
	if r.Exit != 0 || r.NoStart != nil || r.CutShort || r.Signal != 0 {
		return ""
	}
	var v struct {
		State string `json:"state"`
	}
	if json.Unmarshal(r.Stdout, &v) != nil {
		return ""
	}
	return v.State
}

// WaiterRelease removes p's claim while it names p.Pid, so a merge that ends leaves no claim behind,
// and never removes another's. It reads and removes under the claim's .clear folder, as takeOver does,
// so a takeover cannot put a new claim in place between the two; while another holds that folder it
// removes nothing, and the claim it leaves is taken over once p.Pid has gone.
func (w Waiter) WaiterRelease(p WaiterPR) error {
	file, err := w.claimPath(p)
	if err != nil {
		return err
	}
	clear := file + waiterClear
	if err := w.Store.MakeDir(clear); err != nil {
		if errors.Is(err, fs.ErrExist) || errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	defer func() { _ = w.Store.RemoveDir(clear) }()
	c, gone, err := w.readClaim(file)
	if err != nil || gone || c.pid != p.Pid {
		return err
	}
	if err := w.Store.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
