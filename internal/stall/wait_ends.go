package stall

// The two rules that keep `swarm.sh wait --stall` from outliving what it watches. WaitEnds says when a
// wait ends because its agent is done, closed or retired, or its story left the board. WaitEndsClaim
// lets only one wait --stall on an agent run from one pane at a time: a second one ends at once.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// WaitEndsPrefix starts every line WaitEnds gives for an agent that is gone or a story that left the
// board. bash's wait_agent exits WAIT_ENDED on it.
const WaitEndsPrefix = "ended: "

// WaitEndsHeldPrefix starts the line a second wait --stall prints when WaitEndsClaim finds another
// holding the agent. bash exits WAIT_HELD on it.
const WaitEndsHeldPrefix = "already waiting: "

// waitEndsStopped are herdr's statuses for an agent whose turn may be over: WaitEnds asks the caller's
// stopped only for these, and prints the status as the wait's state, as a conductor's wait --idle does.
var waitEndsStopped = map[string]bool{"done": true, "idle": true}

// waitEndsRetired is a name retire_agent gives: the old name, cut, then -done and any digits.
var waitEndsRetired = regexp.MustCompile(`-done[0-9]*$`)

// waitEndsKeyChar is a character a claim's file name may hold as it is; any other becomes _.
var waitEndsKeyChar = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// WaitEndsWatch is what one wait --stall watches, fixed as it began.
type WaitEndsWatch struct {
	Name   string // the agent's name
	Target string // the pane herdr listed under that name as the wait began
	Story  string // the slug of the story the agent builds, "" for none
}

// waitEndsList is the part of herdr agent list's JSON WaitEnds reads.
type waitEndsList struct {
	Result *struct {
		Agents *[]struct {
			Name        string `json:"name"`
			PaneID      string `json:"pane_id"`
			AgentStatus string `json:"agent_status"`
		} `json:"agents"`
	} `json:"result"`
}

// WaitEnds gives the line a wait --stall ends on after one poll, or "" when it waits on. list is the
// text of `herdr agent list`, nil when it could not be read; storyThere says whether the story file
// is on the board; stopped says, for herdr's status of the agent, whether its turn is over with
// nothing live. It asks stopped only once the other checks pass, and only for a status in
// waitEndsStopped.
//
// In order, the wait ends when:
//   - herdr lists no agent in the pane it watched: `ended: <name> was closed (...)`;
//   - herdr lists the pane under a retired name: `ended: <name> was retired as <new name>`;
//   - herdr lists the pane under another name: `ended: <name> was closed; its pane ... now holds ...`;
//   - the story it builds is gone from the board: `ended: its story <slug> has left the board`;
//   - its turn is over with nothing live (stopped): herdr's status, done or idle.
//
// A list that cannot be read or parsed says nothing, so the wait goes on: a failed read is no sign
// the agent is gone.
func WaitEnds(w WaitEndsWatch, list []byte, storyThere bool, stopped func(status string) bool) string {
	if list == nil {
		return ""
	}
	var l waitEndsList
	if json.Unmarshal(list, &l) != nil || l.Result == nil || l.Result.Agents == nil {
		return ""
	}
	name, status, found := "", "", false
	for _, a := range *l.Result.Agents {
		if a.PaneID == w.Target {
			name, status, found = a.Name, a.AgentStatus, true
			break
		}
	}
	switch {
	case !found:
		return WaitEndsPrefix + w.Name + " was closed (herdr lists no agent in its pane " + w.Target + ")"
	case name != w.Name && waitEndsRetired.MatchString(name):
		return WaitEndsPrefix + w.Name + " was retired as " + name
	case name != w.Name:
		return WaitEndsPrefix + w.Name + " was closed; its pane " + w.Target + " now holds " + strconv.Quote(name)
	case w.Story != "" && !storyThere:
		return WaitEndsPrefix + "its story " + w.Story + " has left the board"
	case waitEndsStopped[status] && stopped(status):
		return status
	}
	return ""
}

// WaitEndsKey is the file name of the claim on agent name by a wait run from pane caller ("" or - for
// none): the two joined by @, with any character but a letter, digit, _ or - made _. An agent name
// holds only those, and a herdr pane id is letters and digits around one colon, so two keys are the
// same only for the same agent and pane.
func WaitEndsKey(name, caller string) string {
	if caller == "" {
		caller = "-"
	}
	return waitEndsKeyChar.ReplaceAllString(name, "_") + "@" + waitEndsKeyChar.ReplaceAllString(caller, "_")
}

// waitEndsTries is how many times WaitEndsClaimer.Claim tries to create the claim: once, once more
// after it removed a break a killed wait left, and once more after it removed the stale claim.
const waitEndsTries = 3

// WaitEndsGrace is how long a claim file with no pid in it yet, or a break folder, counts as another
// wait's work under way: CreateExclusive makes the file before it writes the pid, and a break lasts
// one read and one remove. Past it, the wait that left either was killed partway.
const WaitEndsGrace = 10 * time.Second

// WaitEndsStarting is the holder Claim gives for a claim another wait has made but not yet written
// its pid into, or is taking over from a stale one: that wait holds it.
const WaitEndsStarting = -1

// waitEndsBreak ends the folder that serialises the removal of a stale claim.
const waitEndsBreak = ".break"

// WaitEndsClaimer makes and drops one wait's claims: the files <Dir>/<WaitEndsKey> that each hold
// the pid of the one wait --stall on an agent from pane Caller. Now is the time the wait claims at,
// which the claim and break ages are measured against.
type WaitEndsClaimer struct {
	Store  iface.Store
	Dir    string
	Caller string
	Pid    int
	Now    time.Time
}

// Claim makes this wait the one wait --stall on agent name from its pane, through a file created
// only where none is. It gives 0 when this wait holds the claim; the pid of another wait that holds
// it and still runs; or WaitEndsStarting when another wait made the claim and has not written its
// pid yet (under WaitEndsGrace old), or is removing a stale one. A claim whose pid no longer runs,
// or that holds no pid past WaitEndsGrace, is stale: it is removed only by the wait that makes its
// break folder (<claim>.break), and only when a read under the break still finds the same pid, so two
// waits that find one stale claim never remove the other's new one. A break past WaitEndsGrace old
// was left by a killed wait, and is removed. The error is a folder or file it could not make or read;
// the caller then waits unclaimed.
func (c WaitEndsClaimer) Claim(name string) (int, error) {
	if err := c.Store.MkdirAll(c.Dir); err != nil {
		return 0, fmt.Errorf("make %s: %w", c.Dir, err)
	}
	path := c.Dir + "/" + WaitEndsKey(name, c.Caller)
	for try := 0; try < waitEndsTries; try++ {
		err := c.Store.CreateExclusive(path, []byte(strconv.Itoa(c.Pid)+"\n"))
		if err == nil {
			return 0, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return 0, fmt.Errorf("create %s: %w", path, err)
		}
		held, fresh := c.holder(path)
		switch {
		case held == c.Pid:
			return 0, nil
		case held > 0 && c.Store.Alive(held):
			return held, nil
		case held == 0 && fresh:
			return WaitEndsStarting, nil
		}
		if busy, err := c.breakStale(path, held); err != nil || busy {
			return WaitEndsStarting, err
		}
	}
	return 0, fmt.Errorf("create %s: another wait took it as this one removed a stale claim", path)
}

// breakStale removes the stale claim at path, which held pid seen (0 for none), under its break
// folder. busy is another wait's break under way, which then takes the claim over.
func (c WaitEndsClaimer) breakStale(path string, seen int) (busy bool, err error) {
	brk := path + waitEndsBreak
	if err := c.Store.MakeDir(brk); err != nil {
		if !errors.Is(err, fs.ErrExist) {
			return false, fmt.Errorf("make %s: %w", brk, err)
		}
		if info, serr := c.Store.Stat(brk); serr == nil && c.Now.Sub(info.ModTime()) < WaitEndsGrace {
			return true, nil
		}
		// A break a killed wait left: removed, and this wait tries again.
		if err := c.Store.RemoveDir(brk); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, fmt.Errorf("remove the stale %s: %w", brk, err)
		}
		return false, nil
	}
	defer func() { _ = c.Store.RemoveDir(brk) }()
	// Only a break holder removes a claim, and a creator makes one only where none is: a claim that
	// still holds what was read is the stale one. An empty one made under WaitEndsGrace ago is another
	// wait's new claim, its pid not yet written, made after a break before this one removed the old.
	if held, fresh := c.holder(path); held != seen || held == 0 && fresh {
		return false, nil
	}
	if err := c.Store.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("remove the stale %s: %w", path, err)
	}
	return false, nil
}

// Release removes the claim on agent name if this wait's pid holds it, and leaves one another holds.
func (c WaitEndsClaimer) Release(name string) error {
	path := c.Dir + "/" + WaitEndsKey(name, c.Caller)
	if held, _ := c.holder(path); held != c.Pid {
		return nil
	}
	if err := c.Store.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// holder is the pid a claim file holds, 0 when it holds none or cannot be read, and whether it was
// changed under WaitEndsGrace before Now.
func (c WaitEndsClaimer) holder(path string) (pid int, fresh bool) {
	if info, err := c.Store.Stat(path); err == nil {
		fresh = c.Now.Sub(info.ModTime()) < WaitEndsGrace
	}
	data, err := c.Store.ReadFile(path)
	if err != nil {
		return 0, fresh
	}
	pid, err = strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0, fresh
	}
	return pid, fresh
}

// WaitEndsHeldLine is the line a second wait --stall prints when pid holds the claim on agent name,
// or WaitEndsStarting when another wait is still taking it.
func WaitEndsHeldLine(name string, pid int) string {
	who := "as pid " + strconv.Itoa(pid)
	if pid == WaitEndsStarting {
		who = "(it is starting)"
	}
	return WaitEndsHeldPrefix + "a wait --stall on " + name + " from this pane already runs " + who +
		"; act on its line when it ends"
}
