package notify

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/next"
)

// retryWait is how long an item Check held back, and any post after one that failed, waits for its next try.
const retryWait = 5 * time.Minute

// postTitle is the notification's title.
const postTitle = "swarm-dev: waiting on you"

// Deps is what Send takes from its caller, beside the record.
type Deps struct {
	File
	// Hidden is why this machine can show no notification, "" when it can.
	Hidden string
	// Interval is the least time between two notifications with a grouped item in them.
	Interval time.Duration
	// Quiet says whether now is in quiet hours, and when the last ones ended, zero for never. Nil is none set.
	Quiet func(now time.Time) (inside bool, ended time.Time)
	// Check gets the items about to be sent and gives back those to send, each as it was but for
	// Unchecked. One it leaves out is held back. It runs before the lock. Nil sends them all.
	Check func(items []Item) []Item
	// Post shows one notification.
	Post func(title, text string) error
}

// Read is what the caller could read of the list, and when. An item missing from the list loses its
// record only when its kind is in Kinds and the record is older than At, the time just before the first read.
type Read struct {
	Kinds []next.WaitKind
	At    time.Time
}

// Send makes at most one post, for the items that have no record: the urgent ones, and the others too
// once Interval has passed since the last group or quiet hours have ended since it. It records what it
// sent and drops the record of each item that left the list. In quiet hours, and where nothing can be
// shown, it does nothing.
//
// Two senders can run at once. So once Check is done it takes the lock, reads the clock and the file
// again and decides afresh. It writes the file before the post too, so a file that cannot be written
// stops the post. A sender killed between the post and the record posts those items once more.
//
// The error says why nothing was posted or recorded. It wraps dirlock.ErrHeld when another sender holds
// the lock, which needs no word to the user: the next run tries again.
func Send(d Deps, items []Item, read Read) error {
	now, ended, quiet := d.clock()
	if d.Hidden != "" || quiet {
		return nil
	}
	rs, err := d.read()
	if err != nil {
		return err
	}
	picked := rs.pick(items, now, ended, d.Interval)
	if len(picked) == 0 && len(rs.prune(items, read)) == len(rs) {
		return nil
	}
	passed, held := d.check(picked)
	return d.update(0, func(rs rows) error {
		now, ended, quiet := d.clock()
		if quiet {
			return nil
		}
		rs = rs.prune(items, read).hold(held, now)
		picked := rs.pick(passed, now, ended, d.Interval)
		if err := d.write(rs); err != nil || len(picked) == 0 {
			return err
		}
		if err := d.Post(postTitle, text(filepath.Base(d.Project), picked)); err != nil {
			return errors.Join(fmt.Errorf("the notification was not shown: %w", err), d.write(rs.set(rowFailed, "", d.Now())))
		}
		return d.write(rs.sent(picked, d.Now()))
	})
}

// clock reads the clock and the quiet hours at that time.
func (d Deps) clock() (now, ended time.Time, quiet bool) {
	now = d.Now()
	if d.Quiet != nil {
		quiet, ended = d.Quiet(now)
	}
	return now, ended, quiet
}

// check runs Check over picked and parts them into those it passed, as it gave them, and those it held back.
func (d Deps) check(picked []Item) (passed, held []Item) {
	if d.Check == nil || len(picked) == 0 {
		return picked, nil
	}
	given := map[string]Item{}
	for _, it := range d.Check(slices.Clone(picked)) {
		given[it.key()] = it
	}
	for _, it := range picked {
		if got, ok := given[it.key()]; ok {
			passed = append(passed, got)
		} else {
			held = append(held, it)
		}
	}
	return passed, held
}

// pick gives the items to send at now, each key once: none soon after a failed post, and the grouped
// ones only when a group is due. ended is when quiet hours last ended.
func (rs rows) pick(items []Item, now, ended time.Time, interval time.Duration) []Item {
	if within(now, rs.at(rowFailed, ""), retryWait) {
		return nil
	}
	group := rs.at(rowGroup, "")
	due := !within(now, group, interval) || ended.After(group)
	var out []Item
	seen := map[string]bool{}
	for _, it := range items {
		k, c := it.key(), it.class()
		if c == never || (c == grouped && !due) || seen[k] {
			continue
		}
		if !rs.at(rowSent, k).IsZero() || within(now, rs.at(rowHeld, k), retryWait) {
			continue
		}
		seen[k] = true
		out = append(out, it)
	}
	return out
}

// within reports whether now is less than d after at. A time still ahead, from a clock since set back,
// is not within, so it never holds a notification back.
func within(now, at time.Time, d time.Duration) bool {
	age := now.Sub(at)
	return age >= 0 && age < d
}

// hold is rs with a held row for each of held, but one another sender sent meanwhile.
func (rs rows) hold(held []Item, now time.Time) rows {
	for _, it := range held {
		if rs.at(rowSent, it.key()).IsZero() {
			rs = rs.set(rowHeld, it.key(), now)
		}
	}
	return rs
}

// sent is rs after a post of items: a row for each, and the group's when one of them is grouped.
func (rs rows) sent(items []Item, now time.Time) rows {
	for _, it := range items {
		rs = rs.set(rowSent, it.key(), now)
		if it.class() == grouped {
			rs = rs.set(rowGroup, "", now)
		}
	}
	return rs
}

// text is the notification's text, with the project's folder first. One item gives its kind, slug and
// link. Several give how many there are of each kind, each question's agent and pane, as the list hides
// a question at first, and the command that lists them.
func text(folder string, items []Item) string {
	if len(items) == 1 {
		it := items[0]
		s := fmt.Sprintf("%s: %s %s %s", folder, it.Kind, it.Slug, it.Link)
		if it.Unchecked {
			s += " (not checked)"
		}
		return clean(s)
	}
	n := map[next.WaitKind]int{}
	var kinds []next.WaitKind
	var questions, counts []string
	unchecked := 0
	for _, it := range items {
		if n[it.Kind] == 0 {
			kinds = append(kinds, it.Kind)
		}
		n[it.Kind]++
		if it.Kind == Question {
			questions = append(questions, it.Slug+" in pane "+it.Link)
		}
		if it.Unchecked {
			unchecked++
		}
	}
	for _, k := range kinds {
		counts = append(counts, fmt.Sprintf("%d %s", n[k], k))
	}
	s := fmt.Sprintf("%s: %d new: %s.", folder, len(items), strings.Join(counts, ", "))
	if len(questions) > 0 {
		s += " Questions: " + strings.Join(questions, ", ") + "."
	}
	if unchecked > 0 {
		s += fmt.Sprintf(" PRs not checked: %d.", unchecked)
	}
	return clean(s + " See swarm.sh waits")
}
