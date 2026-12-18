package tellcheck

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/tells"
)

// checkPid is the check's pid, the one checkStore reads as running.
const checkPid = 4242

type checkStore struct{ store.Files }

func (checkStore) Alive(pid int) bool { return pid == checkPid }

// checkRig is a check over a temp .swarm/tells for agent b1 in pane w:1, on a stopped clock each sleep
// moves on, with tellhandoff's funcs faked over the same files and each call they get recorded.
type checkRig struct {
	t        *testing.T
	dir      tells.Dir
	d        Deps
	now      time.Time
	list     []byte // nil: herdr gives no list
	pane     string
	state    string
	clear    int
	child    func(sending string) Child
	tells    []string // SWARM_TELL_QUEUED of each delivery
	drops    []string
	handoffs []string
	undeliv  []string
	tokens   int
}

const (
	checkName = "b1"
	checkTok  = "100.1"
	checkList = `{"agents":[]}`
)

func newCheckRig(t *testing.T) *checkRig {
	root := t.TempDir()
	path := filepath.Join(root, ".swarm", "tells")
	checkNoErr(t, os.MkdirAll(path, 0o755))
	checkNoErr(t, os.MkdirAll(filepath.Join(root, "home", "bin"), 0o755))
	checkNoErr(t, os.WriteFile(filepath.Join(root, "home", "bin", "swarm.sh"), nil, 0o644))
	r := &checkRig{t: t, now: time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC), list: []byte(checkList), pane: "w:1", state: "idle"}
	r.dir = tells.Dir{Store: checkStore{}, Path: path, Now: func() time.Time { return r.now },
		Sleep: func(d time.Duration) { r.now = r.now.Add(d) }}
	r.d = Deps{
		Store: checkStore{}, Path: path, Home: filepath.Join(root, "home"), Pid: checkPid, Wake: time.Minute,
		Now: r.dir.Now, Sleep: r.dir.Sleep,
		Token: func() string { r.tokens++; return "tok" + string(rune('0'+r.tokens)) },
		Lock:  r.dir.Lock, Unlock: r.dir.Unlock, Queued: r.dir.Queued, Count: r.dir.Count,
		State:     func(string, string, []byte) string { return r.state },
		PaneClear: func(string) (int, string) { return r.clear, "" },
		Agents: func() ([]byte, error) {
			if r.list == nil {
				return nil, errors.New("herdr failed")
			}
			return r.list, nil
		},
		Pane:    func([]byte, string) string { return r.pane },
		Take:    r.take,
		Requeue: r.requeue,
		Unsend:  func(_, sending string) bool { return os.Remove(sending) == nil },
		Drop:    func(_, entry, pane, why string) { _ = os.Remove(entry); r.drops = append(r.drops, pane+": "+why) },
		Handoff: r.handoff,
		Undelivered: func(_, slug, kind string, body []byte, why string, log bool) {
			r.undeliv = append(r.undeliv, checkLine(slug, kind, body, why, log))
		},
		Tell: func(_, _ string, _ []byte, queued string) (Child, error) {
			r.tells = append(r.tells, queued)
			return r.child(r.dir.Entry(checkName, "findings") + ".sending." + strings.Fields(queued)[2]), nil
		},
	}
	return r
}

func checkLine(slug, kind string, body []byte, why string, log bool) string {
	return slug + " " + kind + " " + string(body) + " | " + why + map[bool]string{true: " [log]"}[log]
}

// queue puts a findings tell for pane in b1's queue, from the review agent rev.
func (r *checkRig) queue(pane string) string {
	f := r.dir.Entry(checkName, "findings")
	checkNoErr(r.t, os.WriteFile(f, []byte("s1 "+pane+" rev 1\nfix it"), 0o644))
	return f
}

// take is tell_take with a token: the entry for pane goes on its way.
func (r *checkRig) take(_, entry, pane, token string) (string, []byte, bool) {
	data, err := os.ReadFile(entry)
	if err != nil {
		return "", nil, false
	}
	top, body, _ := strings.Cut(string(data), "\n")
	if strings.Fields(top)[1] != pane || os.Rename(entry, entry+".sending."+token) != nil {
		return "", nil, false
	}
	return top, []byte(body), true
}

// requeue is tell_requeue: sending back as entry unless one is there.
func (r *checkRig) requeue(_, entry, sending string) {
	if _, err := os.Stat(entry); err != nil {
		_ = os.Rename(sending, entry)
	}
	_ = os.Remove(sending)
}

func (r *checkRig) handoff(_, why string, _ bool) {
	for _, f := range r.dir.Queued(checkName) {
		_ = os.Remove(f)
		r.handoffs = append(r.handoffs, filepath.Base(f)+": "+why)
	}
}

// exited is a child that claims its tell when claim is set, prints out and exits rc at once.
func exited(claim bool, rc int, out string) func(string) Child {
	return func(sending string) Child {
		if claim {
			_ = os.Rename(sending, strings.Replace(sending, ".sending.", ".claimed.", 1))
		}
		return Child{Running: func() bool { return false }, Wait: func() (int, string) { return rc, out }}
	}
}

func (r *checkRig) exists(name string) bool {
	_, err := os.Stat(filepath.Join(r.d.Path, name))
	return err == nil
}

// A delivery that finds b1 busy again (it never claims the tell, exit 0) puts it back with no try
// counted, so QueueTries of them in a row still leave it for the next look, which sends it; the check
// then ends with the queue empty and its .later gone.
func TestBusyAgainGoesOnNextLook(t *testing.T) {
	r := newCheckRig(t)
	r.queue("w:1")
	checkNoErr(t, os.WriteFile(r.d.later(checkName), []byte("0 "+checkTok+" 1\n"), 0o644))
	n := 0
	r.child = func(sending string) Child {
		n++
		return exited(n > tells.QueueTries, 0, "")(sending)
	}
	r.d.Check(checkName, checkTok)
	checkEqual(t, []string{"w:1 rev tok1", "w:1 rev tok2", "w:1 rev tok3", "w:1 rev tok4"}, r.tells)
	checkEqual(t, false, r.exists("b1.findings"), "the tell is sent, not left queued")
	checkEqual(t, false, r.exists("b1.findings.tries"), "a busy-again delivery counts no try")
	checkEqual(t, false, r.exists("b1.later"), "the check ends and removes its .later")
	checkEqual(t, 0, len(r.undeliv))
}

// Three deliveries that fail before claiming the tell hand it on, with the child's last `swarm: ` line;
// the first two put it back.
func TestThreeFailedDeliveriesHandOn(t *testing.T) {
	r := newCheckRig(t)
	r.queue("w:1")
	r.child = exited(false, 1, "swarm: first\nnoise\nswarm: b1 reads busy (herdr: working)\n")
	for i := range 4 {
		r.d.Pass(checkName, checkTok)
		if i < 2 {
			if !r.exists("b1.findings") {
				t.Fatalf("delivery %d did not put it back", i+1)
			}
		}
	}
	checkEqual(t, tells.QueueTries, len(r.tells))
	checkEqual(t, []string{"s1 findings fix it | b1 reads busy (herdr: working); its delivery failed before sending it 3 times [log]"}, r.undeliv)
	checkEqual(t, false, r.exists("b1.findings"))
	checkEqual(t, false, r.exists("b1.findings.tries"))
}

// A tell whose child never starts counts each start as a failed delivery, and the third hands it on.
func TestUnstartedDeliveriesHandOn(t *testing.T) {
	r := newCheckRig(t)
	r.queue("w:1")
	tell := r.d.Tell
	r.d.Tell = func(slug, kind string, body []byte, queued string) (Child, error) {
		_, _ = tell(slug, kind, body, queued)
		return Child{}, errors.New("fork failed")
	}
	r.child = exited(false, 0, "")
	for range 4 {
		r.d.Pass(checkName, checkTok)
	}
	checkEqual(t, tells.QueueTries, len(r.tells))
	checkEqual(t, []string{"s1 findings fix it | its tell exited 127; its delivery failed before sending it 3 times [log]"}, r.undeliv)
}

// ListTries looks in a row with no agent list hand every tell on; a list in between starts the count
// again.
func TestNoListHandsOn(t *testing.T) {
	r := newCheckRig(t)
	r.queue("w:1")
	r.state = "busy"
	r.list = nil
	for range tells.ListTries - 1 {
		r.d.Pass(checkName, checkTok)
	}
	r.list = []byte(checkList)
	r.d.Pass(checkName, checkTok)
	r.list = nil
	for range tells.ListTries - 1 {
		r.d.Pass(checkName, checkTok)
	}
	if len(r.handoffs) != 0 {
		t.Fatalf("a list in between starts the count again, yet handed on: %q", r.handoffs)
	}
	r.d.Pass(checkName, checkTok)
	checkEqual(t, []string{"b1.findings: herdr gave its check no agent list for 5 looks in a row, so it was never sent"}, r.handoffs)
	checkEqual(t, false, r.exists("b1.listfail"))
	checkEqual(t, 0, len(r.tells))
}

// A tell queued for a pane that no longer holds b1 is dropped with its why, never sent; one for b1's
// pane once its session is gone is dropped too.
func TestMovedPaneDropped(t *testing.T) {
	r := newCheckRig(t)
	r.queue("w:1")
	r.pane = "w:2"
	r.child = exited(true, 0, "")
	r.d.Pass(checkName, checkTok)
	checkEqual(t, []string{"w:1: b1 is no longer in pane w:1"}, r.drops)
	checkEqual(t, 0, len(r.tells))

	r.queue("w:2")
	r.state = "gone"
	r.d.Pass(checkName, checkTok)
	checkEqual(t, "w:2: b1's Claude session in pane w:2 has ended (gone)", r.drops[1])
	checkEqual(t, 0, len(r.tells))
}

// Waiting over a clear pane sends; waiting over a pane that shows something does not.
func TestWaitingSendsOnlyOverClearPane(t *testing.T) {
	r := newCheckRig(t)
	r.queue("w:1")
	r.state = "waiting"
	r.clear = tells.PaneNotClear
	r.child = exited(true, 0, "")
	r.d.Pass(checkName, checkTok)
	checkEqual(t, 0, len(r.tells))
	r.clear = 0
	r.d.Pass(checkName, checkTok)
	checkEqual(t, 1, len(r.tells))
}

// The check stamps its .later every Wake while a delivery runs, so it reads live through one longer
// than CheckDeadSecs.
func TestStampKeepsCheckLive(t *testing.T) {
	r := newCheckRig(t)
	r.queue("w:1")
	checkNoErr(t, os.WriteFile(r.d.later(checkName), []byte("0 "+checkTok+" 1\n"), 0o644))
	start, runs, dead := r.now, 0, 0
	r.child = func(sending string) Child {
		return Child{
			Running: func() bool {
				if !r.dir.CheckLive(checkName) {
					dead++
				}
				runs++
				return r.now.Sub(start) < 2*tells.CheckDeadSecs*time.Second
			},
			Wait: exited(true, 0, "")(sending).Wait,
		}
	}
	r.d.Check(checkName, checkTok)
	if runs <= tells.CheckDeadSecs/60 {
		t.Errorf("the delivery ran %d wakes, not past CheckDeadSecs", runs)
	}
	checkEqual(t, 0, dead, "the check read stopped while its delivery ran")
}

// A claimed delivery that a step-up, top-rung hold or partway step-up took ends the tell with nothing
// handed on; one a running step-up refused goes back; any other failure is handed on unlogged.
func TestClaimedTexts(t *testing.T) {
	cases := map[string]struct {
		out     string
		back    bool
		undeliv []string
	}{
		"stepped up":      {out: "swarm: b1 had findings, so it was stepped up, with them in its handover brief"},
		"held":            {out: "swarm: b1 is held for the lead (held_for: top-rung, since 1)"},
		"partway":         {out: "swarm: b1: its step-up failed partway, after its builder was closed"},
		"step-up running": {out: "swarm: b1 was not told: another step-up or a restart of it is running", back: true},
		"hold running":    {out: "swarm: b1 was not told: a step-up, restart or hold of it is running", back: true},
		"other":           {out: "swarm: herdr refused the prompt", undeliv: []string{"s1 findings fix it | herdr refused the prompt"}},
		"silent":          {out: "", undeliv: []string{"s1 findings fix it | its tell failed (exit 1)"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r := newCheckRig(t)
			r.queue("w:1")
			checkNoErr(t, os.WriteFile(r.dir.Tries(checkName, "findings"), []byte("2\n"), 0o644))
			r.child = exited(true, 1, c.out)
			r.d.Pass(checkName, checkTok)
			checkEqual(t, c.undeliv, r.undeliv)
			checkEqual(t, c.back, r.exists("b1.findings"))
			checkEqual(t, c.back, r.exists("b1.findings.tries"), ".tries is cleared unless the tell went back")
			checkEqual(t, false, r.exists("b1.findings.claimed.tok1"))
			checkEqual(t, false, r.exists("b1.findings.sending.tok1"))
		})
	}
}

// A tell a dead check left on its way is put back before the look, and sent.
func TestLeftSendingPutBack(t *testing.T) {
	r := newCheckRig(t)
	f := r.queue("w:1")
	checkNoErr(t, os.Rename(f, f+".sending.dead.1"))
	r.child = exited(true, 0, "")
	r.d.Pass(checkName, checkTok)
	checkEqual(t, []string{"w:1 rev tok1"}, r.tells)
	checkEqual(t, false, r.exists("b1.findings.sending.dead.1"))
}

// Look ends the check when the plugin's swarm.sh is gone, or when .later holds another token.
func TestLookStops(t *testing.T) {
	r := newCheckRig(t)
	r.queue("w:1")
	checkNoErr(t, os.WriteFile(r.d.later(checkName), []byte("0 other 1\n"), 0o644))
	checkEqual(t, false, r.d.Look(checkName, checkTok))
	checkNoErr(t, os.WriteFile(r.d.later(checkName), []byte("0 "+checkTok+" 1\n"), 0o644))
	checkEqual(t, true, r.d.Look(checkName, checkTok))
	got, err := os.ReadFile(r.d.later(checkName))
	checkNoErr(t, err)
	checkEqual(t, "1797584400 "+checkTok+" 4242\n", string(got))
	checkNoErr(t, os.Remove(filepath.Join(r.d.Home, "bin", "swarm.sh")))
	checkEqual(t, false, r.d.Look(checkName, checkTok))
}

// checkEqual fails t when got is not want, naming why.
func checkEqual(t *testing.T, want, got any, why ...string) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%s: got %#v, want %#v", strings.Join(why, ""), got, want)
	}
}

// checkNoErr stops t on err.
func checkNoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
