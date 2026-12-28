package resumestart

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// fakeHerdr answers each agent start from starts in turn (ok once they run out), each report with
// report, and each pane close with closeErr, and logs every call.
type fakeHerdr struct {
	iface.Panes
	starts   []iface.HerdrCall
	report   iface.HerdrCall
	closeErr error
	log      []string
}

func (h *fakeHerdr) AgentStart(a iface.AgentStartArgs) iface.HerdrCall {
	h.log = append(h.log, fmt.Sprintf("start %s %s %s %s %v", a.Name, a.Kind, a.Pane, a.Timeout, a.Args))
	if len(h.starts) == 0 {
		return iface.HerdrCall{}
	}
	c := h.starts[0]
	h.starts = h.starts[1:]
	return c
}

func (h *fakeHerdr) ReportAgent(pane string, r iface.AgentReport) iface.HerdrCall {
	h.log = append(h.log, fmt.Sprintf("report %s %s %s %s %d %s %v", pane, r.Source, r.Agent, r.State, r.Seq, r.Session, r.Argv))
	return h.report
}

func (h *fakeHerdr) PaneClose(pane string, _ time.Duration) (string, string, error) {
	h.log = append(h.log, "close "+pane)
	return "", "", h.closeErr
}

// refused is a herdr call that exited 1 with msg on stderr.
func refused(msg string) iface.HerdrCall {
	return iface.HerdrCall{Stderr: msg + "\n", Exit: 1, Err: errors.New("exit status 1")}
}

var argv = []string{"env", "/plug/swarm", "_restore", "/r/s.restore", "claude", "--resume", "old", "--model", "opus"}

const seq = 1765900000123456789

// run runs form with h and gives the naps, the warnings and its error.
func run(form func(Deps, Reopen) error, h *fakeHerdr) ([]float64, []string, error) {
	var naps []float64
	var warns []string
	d := Deps{Starts: h, Panes: h, Now: func() time.Time { return time.Unix(0, seq) },
		Nap: func(s float64) error { naps = append(naps, s); return nil }, Warn: func(l string) { warns = append(warns, l) }}
	err := form(d, Reopen{Name: "b1", Pane: "w:2", Session: "new", Timeout: time.Minute, Argv: argv})
	return naps, warns, err
}

const (
	startLine  = "start b1 claude w:2 1m0s [--resume new --model opus]"
	reportLine = "report w:2 swarm claude idle 1765900000123456789 new [env /plug/swarm _restore /r/s.restore claude --resume old --model opus]"
)

// If the flags were read at a fixed place, an older version's python3 form, a word shorter before claude,
// would lose one, and a command with none would gain a word.
func TestStartFlags(t *testing.T) {
	for _, c := range []struct{ argv, want string }{
		{"python3 -I /r/s.py claude --resume old --model opus", "[--resume new --model opus]"},
		{"env /plug/swarm _restore /r/s.restore claude --resume old", "[--resume new]"},
		{"claude --model opus", "[--resume new]"},
	} {
		h := &fakeHerdr{}
		start(Deps{Starts: h}, Reopen{Name: "b1", Pane: "w:2", Session: "new", Timeout: time.Minute, Argv: strings.Fields(c.argv)})
		if want := []string{"start b1 claude w:2 1m0s " + c.want}; !reflect.DeepEqual(h.log, want) {
			t.Errorf("start with %q: calls %q, want %q", c.argv, h.log, want)
		}
	}
}

// If restart dropped its second try or its nap, a start herdr fails once would end the restart.
func TestRestartRetriesOnce(t *testing.T) {
	h := &fakeHerdr{starts: []iface.HerdrCall{refused("not ready")}}
	naps, _, err := run(Restart, h)
	want := []string{startLine, startLine, reportLine}
	if err != nil || !reflect.DeepEqual(h.log, want) || !reflect.DeepEqual(naps, []float64{3}) {
		t.Errorf("Restart = %v, calls %q, naps %v; want nil, %q, [3]", err, h.log, naps, want)
	}
}

// If restart did not close the pane on a second failure, or lost herdr's words, the pane would stay
// open with no agent and the die line would not say why.
func TestRestartFailsTwiceClosesPane(t *testing.T) {
	h := &fakeHerdr{starts: []iface.HerdrCall{refused("not ready"), refused("still not ready")}, closeErr: errors.New("gone")}
	_, _, err := run(Restart, h)
	wantErr := "restart: herdr could not reopen b1's session new: still not ready (and pane w:2 could not be closed: close it by hand)"
	if err == nil || err.Error() != wantErr || h.log[len(h.log)-1] != "close w:2" || len(h.log) != 3 {
		t.Errorf("Restart = %v, calls %q; want %q after two starts and a close", err, h.log, wantErr)
	}
}

// If a refused report did not close restart's pane, a herdr restart would resume the session without
// its guards.
func TestRestartRefusedReportClosesPane(t *testing.T) {
	h := &fakeHerdr{report: refused("no such pane")}
	_, _, err := run(Restart, h)
	wantErr := "restart: herdr did not take b1's resume command, so a herdr restart would drop its guards; its pane is closed: no such pane"
	want := []string{startLine, reportLine, "close w:2"}
	if err == nil || err.Error() != wantErr || !reflect.DeepEqual(h.log, want) {
		t.Errorf("Restart = %v, calls %q; want %q and %q", err, h.log, wantErr, want)
	}
}

// If upgrade retried a start that failed for any reason but its own name, or reported after it, a pane
// that cannot start an agent would hold the round for every try.
func TestUpgradeStartFails(t *testing.T) {
	h := &fakeHerdr{starts: []iface.HerdrCall{refused("not ready")}}
	naps, _, err := run(Upgrade, h)
	if err == nil || err.Error() != "b1: herdr could not start it again (not ready)" || len(h.log) != 1 || len(naps) != 0 {
		t.Errorf("Upgrade = %v, calls %q, naps %v; want one start and its die line", err, h.log, naps)
	}
}

// upgradeTaken is herdr 0.9.5's refusal of b1's start while the agent in each of panes holds its name.
func upgradeTaken(panes ...string) iface.HerdrCall {
	msg := "agent name b1 is already used; candidates:"
	for _, p := range panes {
		msg += " terminal_id=term_663a48c0198894b9 pane_id=" + p + " workspace_id=w tab_id=w:t2 cwd=/w/b1 status=Idle"
	}
	return refused(`{"error":{"code":"agent_name_taken","message":"` + msg + `"},"id":"cli:agent:start"}`)
}

// If upgrade gave up on a name herdr still held for the agent's own pane, a loaded herdr would strand
// the agent with its claude gone.
func TestUpgradeRetriesOwnName(t *testing.T) {
	h := &fakeHerdr{starts: []iface.HerdrCall{upgradeTaken("w:2")}}
	naps, warns, err := run(Upgrade, h)
	want := []string{startLine, startLine, reportLine}
	wantWarn := "swarm: b1: herdr still held its name for its own pane; started on try 2"
	if err != nil || !reflect.DeepEqual(h.log, want) || !reflect.DeepEqual(naps, []float64{upgradeNap}) || !reflect.DeepEqual(warns, []string{wantWarn}) {
		t.Errorf("Upgrade = %v, calls %q, naps %v, warnings %q; want nil, %q, one nap and %q", err, h.log, naps, warns, want, wantWarn)
	}
}

// If upgrade retried a name another pane holds, or one herdr names no holder of, it would wait on an
// agent that is not going away.
func TestUpgradeOtherHolderTriedOnce(t *testing.T) {
	for name, call := range map[string]iface.HerdrCall{
		"another pane":      upgradeTaken("w:3"),
		"a longer pane id":  upgradeTaken("w:22"),
		"own and another":   upgradeTaken("w:2", "w:3"),
		"no holder":         upgradeTaken(),
		"another code":      refused(`{"error":{"code":"pane_busy","message":"pane_id=w:2 is busy"}}`),
		"not herdr's error": refused("agent_name_taken pane_id=w:2"),
	} {
		t.Run(name, func(t *testing.T) {
			h := &fakeHerdr{starts: []iface.HerdrCall{call}}
			naps, _, err := run(Upgrade, h)
			wantErr := "b1: herdr could not start it again (" + Out(call) + ")"
			if err == nil || err.Error() != wantErr || !reflect.DeepEqual(h.log, []string{startLine}) || len(naps) != 0 {
				t.Errorf("Upgrade = %v, calls %q, naps %v; want one start and %q", err, h.log, naps, wantErr)
			}
		})
	}
}

// If upgrade's tries had no bound, a name herdr never frees would hold the round until the run's end.
func TestUpgradeOwnNameNeverFreed(t *testing.T) {
	h := &fakeHerdr{}
	for range upgradeTries + 1 {
		h.starts = append(h.starts, upgradeTaken("w:2"))
	}
	naps, warns, err := run(Upgrade, h)
	wantErr := "b1: herdr could not start it again (" + Out(upgradeTaken("w:2")) + ")"
	if err == nil || err.Error() != wantErr || len(h.log) != upgradeTries || len(naps) != upgradeTries-1 || len(warns) != 0 {
		t.Errorf("Upgrade = %v, calls %q, naps %v, warnings %q; want %d starts and %q", err, h.log, naps, warns, upgradeTries, wantErr)
	}
}

// If upgrade went on past a nap the stop cut short, a stopped upgrade would start the agent again.
func TestUpgradeCutNapEndsTries(t *testing.T) {
	h := &fakeHerdr{starts: []iface.HerdrCall{upgradeTaken("w:2")}}
	d := Deps{Starts: h, Panes: h, Now: time.Now, Nap: func(float64) error { return context.Canceled }, Warn: func(string) {}}
	err := Upgrade(d, Reopen{Name: "b1", Pane: "w:2", Session: "new", Timeout: time.Minute, Argv: argv})
	if err == nil || !reflect.DeepEqual(h.log, []string{startLine}) {
		t.Errorf("Upgrade = %v, calls %q; want its die line after one start", err, h.log)
	}
}

// If upgrade's refused report closed the pane or failed, an agent its hooks would report again would
// be lost.
func TestUpgradeRefusedReportWarns(t *testing.T) {
	h := &fakeHerdr{report: refused("no such pane")}
	_, warns, err := run(Upgrade, h)
	wantWarn := "swarm: b1: herdr did not take its resume command; its next prompt's hook reports it"
	if err != nil || !reflect.DeepEqual(h.log, []string{startLine, reportLine}) || !reflect.DeepEqual(warns, []string{wantWarn}) {
		t.Errorf("Upgrade = %v, calls %q, warnings %q; want nil, a start and a report, and %q", err, h.log, warns, wantWarn)
	}
}

// If Out dropped stderr, or gave nothing for a herdr its bound cut, a die line would end on nothing.
func TestOut(t *testing.T) {
	cut := iface.HerdrCall{Exit: -1, Err: fmt.Errorf("herdr: %w", context.DeadlineExceeded)}
	for _, c := range []struct {
		call iface.HerdrCall
		want string
	}{
		{iface.HerdrCall{Stdout: "a\n", Stderr: "b\n\n", Exit: 1}, "a\nb"},
		{cut, "herdr: context deadline exceeded"},
		{iface.HerdrCall{Exit: 1, Err: errors.New("exit status 1")}, ""},
	} {
		if got := Out(c.call); got != c.want {
			t.Errorf("Out(%+v) = %q, want %q", c.call, got, c.want)
		}
	}
}
