package main

// swarm.sh waits --since (waits_since.go) over waits_test.go's fixture.

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// waitsSinceTestFx is waitsTestFx with lead story u, whose status no commit dates, and older lines put before
// the log's own. In it r waits for 3 hours, dr for 5 and l for 2 days.
func waitsSinceTestFx(t *testing.T, older string) statusTestFx {
	t.Helper()
	fx := waitsTestFx(t)
	nextArmsWrite(t, fx.proj+"/docs/stories/u.md", "---\nstatus: ready\nkind: lead\n---\n\n# u\n")
	log, err := os.ReadFile(fx.proj + "/.swarm/events.tsv")
	if err != nil {
		t.Fatal(err)
	}
	nextArmsWrite(t, fx.proj+"/.swarm/events.tsv", older+string(log))
	return fx
}

// waitsSinceTestLine is an events.tsv line logged ago.
func waitsSinceTestLine(ago time.Duration, command, target, outcome string) string {
	return clock.Real().Add(-ago).UTC().Format(time.RFC3339) + "\t" + command + "\t" + target + "\tw:p\t" + outcome + "\n"
}

// The whole form: a row newer than the time is listed, an older one is not, and one of unknown age is counted.
// If any were read otherwise, a PR were called ready, or gh were asked, this goes red.
func TestWaitsSince(t *testing.T) {
	fx := waitsSinceTestFx(t, waitsSinceTestLine(9*time.Hour, "merge", "old", "ok")+
		waitsSinceTestLine(200*time.Minute, "merge", "new", "ok")+waitsSinceTestLine(190*time.Minute, "hold", "h", "ok (load)"))
	at := " since " + clock.Real().Add(-4*time.Hour-30*time.Minute).Format(next.WaitSinceMinute)
	got := waitsTestRun(t, fx, "--since", "4h30m")
	if later := " since " + clock.Real().Add(-4*time.Hour-30*time.Minute).Format(next.WaitSinceMinute); strings.Contains(got, later) {
		at = later // the minute turned between the two
	}
	want := strings.Join([]string{
		"Merged" + at, "  new", "",
		"Held or escalated" + at, "  none" + at, "  holds by conductors to pace their builds: 1 (they lift no lead hold)", "",
		"Came to wait on you" + at,
		waitsTestQuestion,
		"  awaiting your merge: r " + waitsTestPR + ", waiting 3 h (ready: not checked)",
		waitsTestLogin,
		"  age not known, so they may be new: 1",
		waitsSinceEnd,
	}, "\n") + "\n"
	if got != want {
		t.Errorf("waits --since printed\n%s\nwant\n%s", got, want)
	}
	if calls, err := os.ReadFile(fx.root + "/calls.log"); err != nil || strings.Contains(string(calls), "gh ") {
		t.Errorf("waits --since called\n%s(%v)\nwant no gh", calls, err)
	}
}

// Nothing new is none, but never when the log starts after the time or is gone, nor outside herdr with no word
// on what was not checked: if a part said a bare none then, this goes red.
func TestWaitsSinceNone(t *testing.T) {
	fx := waitsSinceTestFx(t, waitsSinceTestLine(9*time.Hour, "merge", "old", "ok"))
	t.Setenv(nextEnvHerdr, "")
	got := waitsTestRun(t, fx, "--since", "5m")
	if n := strings.Count(got, "\n  none since "); n != 3 || !strings.Contains(got, "\n"+waitsOutside+"\n"+waitsSinceEnd+"\n") {
		t.Errorf("with nothing new waits --since printed\n%s\nwant none in each of the 3 parts, and what was not checked", got)
	}
	got = waitsTestRun(t, fx, "--since", "20h")
	if strings.Contains(got, "none since") || strings.Count(got, "the log starts at ") != 3 || !strings.Contains(got, "\n  old\n  there may be more: ") {
		t.Errorf("with a log that starts later waits --since printed\n%s\nwant that said in each part, and no none", got)
	}
	if err := os.Remove(fx.proj + "/.swarm/events.tsv"); err != nil {
		t.Fatal(err)
	}
	if got = waitsTestRun(t, fx, "--since", "5m"); strings.Contains(got, "none since") || strings.Count(got, "  not known: the log cannot be read: ") != 3 {
		t.Errorf("with no log waits --since printed\n%s\nwant that said in each part, and no none", got)
	}
}

// A time the form does not take exits 2 with the usage before any read: if it were read as another, this goes red.
func TestWaitsSinceUsage(t *testing.T) {
	fx := statusTestSetup(t, true, "120")
	tomorrow := clock.Real().AddDate(0, 0, 1).Format(time.DateOnly)
	for _, args := range [][]string{{}, {"yesterday"}, {""}, {tomorrow}, {"8h", "90m"}} {
		var out, errs bytes.Buffer
		c := fx.call(t, &out, &errs)
		c.args = append([]string{waitsSinceFlag}, args...)
		if code := waitsCmd(c); code != exitUsage || out.Len() > 0 || errs.String() != "swarm: "+waitsSinceUsage+"\n" {
			t.Errorf("waits --since %q exited %d, printed %q and said %q; want %d and the usage", args, code, out.String(), errs.String(), exitUsage)
		}
	}
	if calls, err := os.ReadFile(fx.root + "/calls.log"); err == nil {
		t.Errorf("a refused waits --since called\n%s", calls)
	}
}
