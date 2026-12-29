// This file holds note_wake's family (bin/lib/agents.sh): the prompt that wakes a conductor to read its
// inbox now, at most once each WakeSecs, and the one later check that wakes it once the minute is up.

package notes

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The words Now warns with when no prompt went.
const (
	wakeHeldWarn   = "warning: %s was not prompted to read its inbox (%s.lock is held); it reads it after its wait"
	wakeFailedWarn = "warning: %s was not prompted to read its inbox; it reads it after its wait"
)

// wakePrompt is the prompt's text, as $(cat) gives the file note_wake_now writes: the inbox, its
// .reading.md twice, and unblock's argument.
const wakePrompt = "From swarm: the lead left you a note in %s.md. Process your inbox now, as your brief says: if %s.reading.md is there, read it, act on it and delete it first; then mv the inbox to %s.reading.md, read that copy, act on it and delete it. Then run swarm.sh unblock --startable %s and start each story it prints as startable:, by the rule in your brief. Then end your turn, leaving any wait or watch you have running alone; start one only if none runs."

// wakeUpgradeFresh is how long a .upgrade mark holds a wake back: find -mmin -60.
const wakeUpgradeFresh = time.Hour

// wakeBacklog is conduct_epic's word for the backlog's conductor, whose unblock takes --backlog.
const wakeBacklog = "backlog"

// Wake is note_wake: after a note to the conductor name (inbox base.md, in pane), prompt it now (Now)
// and keep one later check pending (Later), unless Now found the lock held: the note that holds it keeps
// the check. It says whether the prompt went.
func Wake(d Deps, name, base, pane string) bool {
	woke, held := Now(d, name, base, pane)
	if !held {
		Later(d, name, base)
	}
	return woke
}

// Now is note_wake_now: prompt the conductor to process base.md, once, unconfirmed, when the inbox is
// there, it wrote no report (.swarm/conduct-<epic>.report.md, through ConductEpic), no base.upgrade is
// under an hour old, a wake is due (Due), and UpgradeState reads it idle, or busy with Between holding.
// A cut state reads as busy, which sends nothing. It stamps base.woke under the lock, after checking Due
// again there, so of two notes at once one prompts. A lock it cannot take is warned of and gives held. A
// prompt that fails is warned of, and its stamp is taken back while it is still this one's. woke says the
// prompt went.
func Now(d Deps, name, base, pane string) (woke, held bool) {
	if !d.Store.IsFile(base + ".md") {
		return false, false
	}
	epic := d.ConductEpic(name)
	if d.Store.IsFile(filepath.Join(d.Project, ".swarm", "conduct-"+epic+".report.md")) || wakeUpgrading(d, base) || !Due(d, base) {
		return false, false
	}
	if st, cut := d.UpgradeState(name, pane); cut || (st != notesIdle && (st != notesBusy || !d.Between(name))) {
		return false, false
	}
	if d.Lock(base) != nil {
		d.Say(fmt.Sprintf(wakeHeldWarn, name, base))
		return false, true
	}
	t := strconv.FormatInt(d.Now().Unix(), 10)
	stamped := Due(d, base) && d.Store.WriteLine(base+".woke", t) == nil
	_ = d.Unlock(base)
	if !stamped {
		return false, false
	}
	arg := epic
	if arg == wakeBacklog {
		arg = "--backlog"
	}
	if d.Deliver(name, pane, fmt.Sprintf(wakePrompt, base, base, base, arg)) == nil {
		return true, false
	}
	if d.Lock(base) == nil {
		if data, err := d.Store.ReadFile(base + ".woke"); err == nil && strings.TrimRight(string(data), "\n") == t {
			_ = d.Store.Remove(base + ".woke")
		}
		_ = d.Unlock(base)
	}
	d.Say(fmt.Sprintf(wakeFailedWarn, name))
	return false, false
}

// wakeUpgrading says whether base.upgrade, upgrade's handover mark, is there and under an hour old.
func wakeUpgrading(d Deps, base string) bool {
	info, err := d.Store.Stat(base + ".upgrade")
	return err == nil && d.Now().Sub(info.ModTime()) < wakeUpgradeFresh
}

// Due is note_wake_due: no wake went out in the last WakeSecs. base.woke holds the last one's epoch; a
// missing file, or one that holds anything but digits, reads as 0.
func Due(d Deps, base string) bool {
	return d.Now().Unix()-wakeLast(d, base) >= int64(d.WakeSecs)
}

// Left is note_wake_left: the time until WakeSecs have passed since the last wake (base.woke), or
// WakeSecs when that is not inside the next WakeSecs.
func Left(d Deps, base string) time.Duration {
	left := wakeLast(d, base) + int64(d.WakeSecs) - d.Now().Unix()
	if left <= 0 || left > int64(d.WakeSecs) {
		left = int64(d.WakeSecs)
	}
	return time.Duration(left) * time.Second
}

// wakeLast is base.woke's epoch, its trailing newlines cut, 0 when it is missing or not all digits.
func wakeLast(d Deps, base string) int64 {
	data, err := d.Store.ReadFile(base + ".woke")
	if err != nil {
		return 0
	}
	n, _ := wakeEpoch(strings.TrimRight(string(data), "\n"))
	return n
}

// wakeEpoch is s as a number, and true, when it is one or more ASCII digits, as bash's =~ ^[0-9]+$
// takes it.
func wakeEpoch(s string) (int64, bool) {
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}

// Later is note_wake_later: unless a check is pending already (base.later, which holds
// `<epoch>.<random>`; one older than 2 x WakeSecs + 60 s was killed and is removed), make base.later
// with O_EXCL under the lock and start Run with its token. A lock it cannot take starts none: the note
// that holds it keeps the check. The check must outlive what sent the note: its pane may close, and its
// folder may be removed, before the minute is up (StartLater). A start that fails removes the .later it made and warns.
func Later(d Deps, name, base string) {
	later := base + ".later"
	tok := fmt.Sprintf("%d.%d", d.Now().Unix(), d.Rand())
	if d.Lock(base) != nil {
		return
	}
	if data, err := d.Store.ReadFile(later); err == nil {
		first, _, _ := strings.Cut(strings.TrimRight(string(data), "\n"), ".")
		if was, ok := wakeEpoch(first); ok && d.Now().Unix()-was > int64(2*d.WakeSecs+60) {
			_ = d.Store.Remove(later)
		}
	}
	made := d.Store.CreateExclusive(later, []byte(tok+"\n")) == nil
	_ = d.Unlock(base)
	if !made {
		return
	}
	if err := d.StartLater(name, base, tok); err != nil {
		wakeDrop(d, later, tok)
		d.Say(fmt.Sprintf("warning: %s's later wake check did not start (%v); removed %s", name, err, later))
	}
}

// Run is the later check note_wake_later starts: sleep Left, once more if no wake is due then, find the
// pane that holds name now (Pane), so a conductor started meanwhile is the one woken, and run Now on it.
// It removes base.later only while that holds token: a new conduct may have cleared it.
func Run(d Deps, name, base, token string) {
	defer wakeDrop(d, base+".later", token)
	d.Sleep(Left(d, base))
	if !Due(d, base) {
		d.Sleep(Left(d, base))
	}
	if pane := d.Pane(name); pane != "" {
		Now(d, name, base, pane)
	}
}

// wakeDrop removes later while it holds token.
func wakeDrop(d Deps, later, token string) {
	if data, err := d.Store.ReadFile(later); err == nil && strings.TrimRight(string(data), "\n") == token {
		_ = d.Store.Remove(later)
	}
}
