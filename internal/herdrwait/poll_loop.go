package herdrwait

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/screen"
	"github.com/redscaresu/swarm-dev/internal/sessiontail"
	"github.com/redscaresu/swarm-dev/internal/stall"
)

// PollLoop is the wake-up of a wait on a Claude agent (bash's settle, bin/lib/agents.sh), run in one
// process: the rules of the binary's _poll-loop entry. Each slice is Wait on herdr's event stream.
// When herdr gave no word in it, the slice is quiet, and the next one starts, only while every read
// says a bash pass could find nothing to end the wait on: PollWatch's files (on a wait --idle or
// --stall, the session log too), the pane's screen and the agent's name in its pane. Every read goes through the
// socket or the store, so a quiet slice starts no process. A pass that may find something hands back to bash, which reads the session and
// runs its checks as it does after any wake, with the time the loop last saw the screen change.
type PollLoop struct {
	Runner   iface.AgentRunner
	Store    iface.Store
	Socket   string
	Pane     string
	Slice    time.Duration // STALL_POLL_MS: the length of every slice after the first
	Deadline time.Time     // the wait's deadline: no slice runs past it
	Watch    PollWatch
}

// PollWatch is what a quiet slice is judged on. Each read stands for one of settle's checks on a
// busy session, and is the cheaper side of it: when the read says nothing could fire, the check
// would fire on nothing either.
type PollWatch struct {
	Session      string // the agent's Claude session id, as agents.tsv records it
	Sessions     string // Claude Code's folder of session files, one <pid>.json per live session
	PaneFile     string // the agent's file in PANE_DIR, which pane_check keeps
	StallMinutes int
	Since        string // when a wait --stall began (epoch seconds); "" on any other wait
	Slug         string // the story a wait --stall's agent builds (WAIT_STORY); "" for none
	StoryFile    string // that story's file on the board
	Events       string // events.tsv
	Name         string
	// Log finds the agent's session log on a wait --idle or --stall, as bash's turn_over finds it, read
	// afresh on each slice so a log made after the wait began counts; "" for none. Nil on any other wait.
	// A log that ends the turn hands back to bash, which then ends the wait idle.
	Log func() string
	// Question is set on a wait --stall with no --idle: only a turn that ended on a question
	// (sessiontail.Asked) hands back, as only that ends such a wait.
	Question bool
	// Newest is the epoch second of the agent's newest own work in its session logs (session_mtime).
	Newest func() (int64, bool)
}

// pollBusy is each status a session file gives where `claude agents --json` reads the session busy:
// busy, and shell while a Bash tool call runs. A file is read only to keep a slice quiet, so a status
// not listed here hands back to bash, which reads the listing.
var pollBusy = []string{"busy", "shell"}

// pollSessionGlob matches the session files in PollWatch.Sessions. A session's key file has another
// suffix and is never read.
const pollSessionGlob = "*.json"

// pollPaneAt is the field of PANE_DIR's file that holds when the pane last changed (epoch seconds).
const pollPaneAt = 1

// pollScreenSource is the read pane_text makes (herdr agent read --source recent-unwrapped), as the
// socket names it.
const pollScreenSource = "recent_unwrapped"

// The ids of the requests a quiet slice makes, so herdr's replies can be told apart in its own logs.
const (
	pollReadID = "swarm-read"
	pollNameID = "swarm-name"
)

// PollEnd is what Run gives. Seen is when the pane last changed by the loop's reads of its screen,
// and Sum that screen's checksum as pane_check takes it (POSIX cksum of the text, its trailing
// newlines cut, as $(...) cuts them): pane_check takes Seen as the pane's last change when the screen
// it reads has that checksum, and its own clock when not. Both are zero when the loop read no screen.
// Left is the milliseconds left of the slice when the stream failed.
type PollEnd struct {
	Seen time.Time
	Sum  string
	Left int64
}

// pollPane is the loop's clock for the pane, kept as pane_check keeps it: the checksum of the screen
// last read, and when the screen last changed. The first read starts from pane_check's file: the
// file's time when its checksum is the screen's, else the read's own time.
type pollPane struct {
	read bool
	text string
	sum  string
	at   time.Time
}

// Run runs slices until a bash pass is due, the first for first and each after for Slice, none past
// the deadline. It gives no error when the pass is due: herdr gave a word, the deadline came, a read
// failed, or a read says a check may fire. When the stream fails it gives the error and the
// milliseconds left of the slice, which the caller waits out on herdr agent wait, as herdr_step does.
// Either way it gives the pane's clock as the loop last read it.
func (p PollLoop) Run(first time.Duration) (PollEnd, error) {
	end := sooner(clock.Real().Add(first), p.Deadline)
	var pane pollPane
	for {
		word, err := Wait(p.Runner, p.Socket, p.Pane, end)
		if err != nil {
			e := pane.end()
			e.Left = MillisLeft(end)
			return e, err
		}
		now := clock.Real()
		// The screen is read on every slice, the last too, so the clock Run gives bash is as fresh as it can be.
		if !pane.look(p, now) || word != "" || !now.Before(p.Deadline) || !p.quiet(&pane, now) {
			return pane.end(), nil
		}
		end = sooner(now.Add(p.Slice), p.Deadline)
	}
}

// look reads the pane's screen and moves the clock on when it changed. It is false when herdr gave
// no screen, or, on the first read, pane_check's file gave no time: a pass is then due, which starts
// the file as it does on a wait's first read.
func (pane *pollPane) look(p PollLoop, now time.Time) bool {
	text, err := pollScreen(p.waiter())
	if err != nil {
		return false
	}
	sum := PollCksum(strings.TrimRight(text, "\n"))
	switch {
	case !pane.read:
		fileSum, fileAt, ok := p.Watch.paneRecord(p.Store)
		if !ok {
			return false
		}
		pane.read, pane.at = true, now
		if fileSum == sum {
			pane.at = fileAt
		}
	case sum != pane.sum:
		pane.at = now
	}
	pane.text, pane.sum = text, sum
	return true
}

// end is the PollEnd for the clock as the loop last read it.
func (pane *pollPane) end() PollEnd {
	if !pane.read {
		return PollEnd{}
	}
	return PollEnd{Seen: pane.at, Sum: pane.sum}
}

// PollCksum is POSIX cksum's line for text: its CRC and its length in bytes, as
// `printf '%s' "$text" | cksum` prints them.
func PollCksum(text string) string {
	var crc uint32
	add := func(c byte) {
		crc ^= uint32(c) << 24
		for range 8 {
			if crc&pollCRCTop != 0 {
				crc = crc<<1 ^ pollCRCPoly
			} else {
				crc <<= 1
			}
		}
	}
	for i := range len(text) {
		add(text[i])
	}
	for n := len(text); n > 0; n >>= 8 {
		add(byte(n))
	}
	return strconv.FormatUint(uint64(^crc), 10) + " " + strconv.Itoa(len(text))
}

// pollCRCPoly is POSIX cksum's CRC-32 polynomial, and pollCRCTop the CRC's top bit.
const (
	pollCRCPoly = 0x04C11DB7
	pollCRCTop  = 1 << 31
)

// waiter is a waiter for the loop's requests on the socket, each bound by ReplyBound and the deadline.
func (p PollLoop) waiter() waiter {
	return waiter{runner: p.Runner, socket: p.Socket, pane: p.Pane, deadline: p.Deadline}
}

// quiet reports whether a bash pass now would find nothing to end the wait on, the store's reads
// first. herdr gave no word through the slice, so no turn ended: there is no stop for pane_check and
// no turn over for wait_ends or turn_stopped, and the pane did not close. pane_quiet cannot fire
// while the loop's clock for the pane is under StallMinutes old. On a wait --idle, the session log
// must not end the turn either, nor on a wait --stall end it on a question: herdr can give no word
// while background shells keep the agent busy.
func (p PollLoop) quiet(pane *pollPane, now time.Time) bool {
	w := p.Watch
	return w.sessionBusy(p.Store) && !w.turnOver(p.Store) && (now.Unix()-pane.at.Unix())/60 < int64(w.StallMinutes) &&
		w.notStalled(p.Store, now) && usageClear(pane.text) && p.named()
}

// turnOver reports whether a wait --idle's session log ends on a reply that ended the turn
// (sessiontail.Ended, as bash's turn_over reads it): settle then ends the wait idle, as tell reads the
// agent, however long its background shells keep the session busy. With Question, the reply must also
// ask a question (sessiontail.Asked). False with no Log, or no log.
func (w PollWatch) turnOver(store iface.Store) bool {
	if w.Log == nil {
		return false
	}
	path := w.Log()
	if path == "" {
		return false
	}
	if w.Question {
		return sessiontail.Asked(store, path)
	}
	return sessiontail.Ended(store, path)
}

// sessionBusy reports whether Claude Code's file for the session says busy: settle's session_state
// read. Every file of the session whose process still runs must say so, and at least one must.
func (w PollWatch) sessionBusy(store iface.Store) bool {
	if w.Session == "" {
		return false
	}
	paths, err := store.Glob(w.Sessions, pollSessionGlob)
	if err != nil {
		return false
	}
	found := false
	for _, path := range paths {
		b, err := store.ReadFile(path)
		if err != nil {
			continue
		}
		var f struct {
			SessionID string `json:"sessionId"`
			Status    string `json:"status"`
			Pid       int    `json:"pid"`
		}
		if json.Unmarshal(b, &f) != nil || f.SessionID != w.Session || !store.Alive(f.Pid) {
			continue
		}
		if !slices.Contains(pollBusy, f.Status) {
			return false
		}
		found = true
	}
	return found
}

// paneRecord is pane_check's file for the pane: the checksum it last read and when the pane last
// changed. ok is false with no file, or one with no time.
func (w PollWatch) paneRecord(store iface.Store) (sum string, at time.Time, ok bool) {
	b, err := store.ReadFile(w.PaneFile)
	if err != nil {
		return "", time.Time{}, false
	}
	fields := strings.Split(strings.TrimRight(string(b), "\n"), "\t")
	if len(fields) <= pollPaneAt {
		return "", time.Time{}, false
	}
	secs, err := strconv.ParseInt(fields[pollPaneAt], 10, 64)
	if err != nil {
		return "", time.Time{}, false
	}
	return fields[0], time.Unix(secs, 0), true
}

// notStalled reports whether neither wait_ends' story check nor agent_stalled can fire on a wait
// --stall: the story is still on the board, and its builder's age is under StallMinutes. The age
// counts the wait's start, events.tsv's signs and the session logs' newest own work, as agent_stalled
// does, but not the worktree's last commit or edit, which needs git. A sign left out can only make the
// age longer, so an age under StallMinutes here is under it in agent_stalled too.
func (w PollWatch) notStalled(store iface.Store, now time.Time) bool {
	if w.Since == "" || w.Slug == "" {
		return true
	}
	if !store.IsFile(w.StoryFile) {
		return false
	}
	signs := []string{w.Since}
	if t, ok := w.Newest(); ok {
		signs = append(signs, strconv.FormatInt(t, 10))
	}
	age, ok, err := stall.Age(stall.LastSeen(store, w.Events), w.Slug, w.Name, signs, now)
	if err != nil || !ok {
		return false
	}
	n, err := strconv.Atoi(age)
	return err == nil && n < w.StallMinutes
}

// usageClear reports whether the pane's screen shows no usage limit (usage_state): neither the
// limit's dialog nor its waiting line.
func usageClear(text string) bool {
	kind, _ := screen.UsageLimit(text)
	return kind == ""
}

// named reports whether the pane still holds the agent the wait is on, by herdr's agent.get: a pane
// whose agent was renamed (retired, or by hand) ends a wait --stall in wait_ends, with no word from
// the stream.
func (p PollLoop) named() bool {
	req := pyjson.Object{
		{Key: "id", Value: pollNameID}, {Key: "method", Value: "agent.get"},
		{Key: "params", Value: pyjson.Object{{Key: "target", Value: p.Pane}}},
	}
	v, err := pollReply(p.waiter(), req, "result", "agent", "name")
	name, ok := v.(string)
	return err == nil && ok && name == p.Watch.Name
}

// pollScreen is the pane's text from herdr's agent.read, within ReplyBound.
func pollScreen(w waiter) (string, error) {
	req := pyjson.Object{
		{Key: "id", Value: pollReadID}, {Key: "method", Value: "agent.read"},
		{Key: "params", Value: pyjson.Object{{Key: "target", Value: w.pane}, {Key: "source", Value: pollScreenSource}}},
	}
	v, err := pollReply(w, req, "result", "read", "text")
	if err != nil {
		return "", err
	}
	text, ok := v.(string)
	if !ok {
		return "", errors.New("herdr's agent.read gave no text")
	}
	return text, nil
}

// pollReply sends req on its own connection and gives the value at keys in herdr's reply.
func pollReply(w waiter, req pyjson.Object, keys ...string) (any, error) {
	s, reply, err := w.request(req)
	if err != nil {
		return nil, err
	}
	_ = s.Close() // the reply is read; a failed close loses nothing
	v := reply
	for _, key := range keys {
		if v, err = field(v, key); err != nil {
			return nil, err
		}
	}
	return v, nil
}
