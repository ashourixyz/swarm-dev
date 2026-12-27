package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// The lead file's rows, written out as internal/leadfile's package doc gives them, not by its Line:
// sess-a claimed, then sess-b superseded it at 11:00.
const (
	nextLeadTestStartA = "Sun Dec 13 10:00:00 2026"
	nextLeadTestStartB = "Sun Dec 13 11:00:00 2026"
	nextLeadTestRows   = "claim\tsess-a\t4242\t" + nextLeadTestStartA + "\t2026-12-13T10:00:00Z\n" +
		"claim\tsess-b\t4343\t" + nextLeadTestStartB + "\t2026-12-13T11:00:00Z\n"
	nextLeadTestLine = "superseded: another lead took over at 2026-12-13T11:00:00Z, exit: end this session"
)

// nextLeadTestFx is a project with an empty board and a stale wait --lead seen file, so next prints
// no-wait:, and a stub bin whose herdr, ps and swarm.sh log each call to calls. ps prints the file
// ps-out. HERDR_ENV=1, so next would read herdr and could start a conductor.
type nextLeadTestFx struct {
	project, home, calls, psOut, leads string
}

func newNextLeadTestFx(t *testing.T) nextLeadTestFx {
	t.Helper()
	f := nextLeadTestFx{project: t.TempDir(), home: t.TempDir()}
	f.calls = filepath.Join(f.home, "calls")
	f.psOut = filepath.Join(f.home, "ps-out")
	f.leads = filepath.Join(f.project, ".swarm", "lead", "leads.tsv") // the file spelled out, not leadfile.Path
	nextTestWrite(t, filepath.Join(f.project, "docs", "stories", "README.md"), "# Stories\n")
	seen := filepath.Join(f.project, ".swarm", "lead", "seen")
	nextTestWrite(t, seen, "\n")
	old := time.Now().Add(-time.Duration(next.NoWaitMinutes)*time.Minute - time.Minute)
	if err := os.Chtimes(seen, old, old); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(f.home, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	logCall := "echo \"$(basename \"$0\") $*\" >> " + f.calls + "\n"
	writeExecutable(t, filepath.Join(bin, "swarm.sh"), "#!/bin/sh\n"+logCall+
		"case \"$1 $2\" in \"_next-reads red\"|\"_next-reads step\") printf 'no-agent-exit\\t2\\n' ;; esac\n")
	writeExecutable(t, filepath.Join(bin, "herdr"), "#!/bin/sh\n"+logCall+"echo '{\"result\":{\"agents\":[]}}'\n")
	writeExecutable(t, filepath.Join(bin, "ps"), "#!/bin/sh\n"+logCall+"cat "+f.psOut+" 2>/dev/null\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(nextEnvPane, "")
	t.Setenv(nextEnvHerdr, nextHerdrOn)
	return f
}

// run runs entry with the session id and CLAUDE_PID given ("" unsets them), and gives its stdout,
// its stderr and the calls the stubs logged, which it then clears.
func (f nextLeadTestFx) run(t *testing.T, entry func(*call) int, id, pid string) (string, string, string) {
	t.Helper()
	nextLeadTestEnv(t, "CLAUDE_CODE_SESSION_ID", id)
	nextLeadTestEnv(t, "CLAUDE_PID", pid)
	var out, errb bytes.Buffer
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errb, store: store.Files{},
		frame: frame{project: f.project, board: filepath.Join(f.project, "docs"), home: f.home}}
	if code := entry(c); code != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), errb.String())
	}
	calls, _ := os.ReadFile(f.calls)
	_ = os.Remove(f.calls)
	return out.String(), errb.String(), string(calls)
}

// nextLeadTestEnv sets name to value for the test, or unsets it for "".
func nextLeadTestEnv(t *testing.T, name, value string) {
	t.Helper()
	t.Setenv(name, value)
	if value == "" {
		_ = os.Unsetenv(name)
	}
}

// If next went on past the check, printed the superseded line for the lead or a side session, wrote
// the lead file, or read herdr, ps or a swarm.sh read for a session marked superseded: this goes red.
func TestNextLeadSuperseded(t *testing.T) {
	f := newNextLeadTestFx(t)
	bare, _, bareCalls := f.run(t, nextCmd, "", "")
	if !strings.Contains(bare, "no-wait:") || !strings.Contains(bareCalls, "swarm.sh _next-reads") ||
		!strings.Contains(bareCalls, "herdr agent list") {
		t.Fatalf("the fixture's next = %q, calls %q; want the no-wait: line, a swarm.sh read and herdr's list", bare, bareCalls)
	}
	nextTestWrite(t, f.leads, nextLeadTestRows)

	out, _, calls := f.run(t, nextCmd, "sess-a", "")
	if out != nextLeadTestLine+"\n" || calls != "" {
		t.Errorf("sess-a's next = %q, calls %q; want only %q and no call", out, calls, nextLeadTestLine)
	}
	for _, id := range []string{"sess-b", "sess-c", ""} {
		if out, _, _ := f.run(t, nextCmd, id, ""); out != bare {
			t.Errorf("next with id %q = %q; want it as with no lead file, %q", id, out, bare)
		}
	}
	if got, _ := os.ReadFile(f.leads); string(got) != nextLeadTestRows {
		t.Errorf("the lead file = %q after next; want it unchanged, %q", got, nextLeadTestRows)
	}
}

// If _step ran the check, its first line (the kept step, which has no session in its key) would
// differ between the superseded session and the lead: this goes red.
func TestNextLeadStepUnchanged(t *testing.T) {
	f := newNextLeadTestFx(t)
	nextTestWrite(t, f.leads, nextLeadTestRows)
	a, _, _ := f.run(t, nextStepWork, "sess-a", "")
	b, _, _ := f.run(t, nextStepWork, "sess-b", "")
	firstA, _, _ := strings.Cut(a, "\n")
	firstB, _, _ := strings.Cut(b, "\n")
	if firstA != firstB || firstA == "" || strings.HasPrefix(firstA, "superseded:") {
		t.Errorf("_step's first line = %q for sess-a, %q for sess-b; want the same step", firstA, firstB)
	}
}

// If a bad row stopped next, warned more than once or not at all, or warned in another command's name: this
// goes red.
func TestNextLeadBadFile(t *testing.T) {
	f := newNextLeadTestFx(t)
	bare, bareErr, _ := f.run(t, nextCmd, "sess-a", "")
	nextTestWrite(t, f.leads, "claim\tsess-a\tnot-a-pid\t-\t2026-12-13T10:00:00Z\n")
	out, errOut, _ := f.run(t, nextCmd, "sess-a", "")
	if out != bare {
		t.Errorf("next with a bad row = %q; want its usual lines, %q", out, bare)
	}
	var warned int
	var rest strings.Builder
	for _, l := range strings.SplitAfter(errOut, "\n") {
		if strings.HasPrefix(l, "warning: next does not check for a superseded session, as the lead file cannot be read: ") && strings.Contains(l, "line 1: pid") {
			warned++
			continue
		}
		rest.WriteString(l)
	}
	if warned != 1 || rest.String() != bareErr {
		t.Errorf("next's stderr with a bad row = %q; want one lead file warning: line beside %q", errOut, bareErr)
	}
}

// The pair: a session is its id or its CLAUDE_PID with that process's start. If the pid half were
// dropped, a lead rekeyed by /clear would read its old id as superseded; if it matched on the pid
// alone, or on the id alone, a stranger would pass: this goes red.
func TestNextLeadPair(t *testing.T) {
	f := newNextLeadTestFx(t)
	bare, _, _ := f.run(t, nextCmd, "", "")

	// (a) sess-a's own process rekeyed to sess-a2: the new id, and the old one from the same process,
	// are the lead.
	rekeyed := "claim\tsess-a\t4242\t" + nextLeadTestStartA + "\t2026-12-13T10:00:00Z\n" +
		"claim\tsess-a2\t4242\t" + nextLeadTestStartA + "\t2026-12-13T11:00:00Z\n"
	nextTestWrite(t, f.leads, rekeyed)
	nextTestWrite(t, f.psOut, "  1 Sun Dec 13 09:00:00 2026\n42420 Sun Dec 13 10:00:00 2026\n 4242 "+nextLeadTestStartA+"\n")
	if out, _, _ := f.run(t, nextCmd, "sess-a2", "4242"); out != bare {
		t.Errorf("(a) sess-a2's next = %q; want it as with no lead file", out)
	}
	if out, _, calls := f.run(t, nextCmd, "sess-a", "4242"); out != bare || strings.Count(calls, "ps ") != 1 {
		t.Errorf("(a) sess-a's next from the lead's own process = %q, calls %q; want it as with no lead file, one ps", out, calls)
	}

	// (b) the lead's id with another pid is the lead. sess-a's row has no recorded start, so the
	// took-over: line (next_took_over.go) rules it out before it asks whether pid 4242 is alive on this
	// machine: with the start kept, a real process 4242 there gave that line and a ps read.
	nextTestWrite(t, f.leads, "claim\tsess-a\t4242\t-\t2026-12-13T10:00:00Z\n"+
		"claim\tsess-b\t4343\t"+nextLeadTestStartB+"\t2026-12-13T11:00:00Z\n")
	if out, _, calls := f.run(t, nextCmd, "sess-b", "999"); out != bare || strings.Contains(calls, "ps ") {
		t.Errorf("(b) sess-b's next with another pid = %q, calls %q; want it as with no lead file, no ps", out, calls)
	}

	// (c) sess-a from another pid, from the lead's pid with another start, with a pid of 0 or none,
	// or with a ps that prints nothing, is superseded.
	nextTestWrite(t, f.leads, nextLeadTestRows)
	nextTestWrite(t, f.psOut, " 4343 Sun Dec 13 12:00:00 2026\n 4242 "+nextLeadTestStartA+"\n")
	for _, pid := range []string{"4242", "4343", "0", "", "x"} {
		if out, _, _ := f.run(t, nextCmd, "sess-a", pid); out != nextLeadTestLine+"\n" {
			t.Errorf("(c) sess-a's next with CLAUDE_PID %q = %q; want only %q", pid, out, nextLeadTestLine)
		}
	}
	nextTestWrite(t, f.psOut, "")
	if out, _, _ := f.run(t, nextCmd, "sess-a", "4343"); out != nextLeadTestLine+"\n" {
		t.Errorf("(c) sess-a's next with an empty ps = %q; want only %q", out, nextLeadTestLine)
	}
}

// The ps rule next, board-pr and merge share: only a ps that answers can show the lead row's pid was
// reused. If a ps that failed or was cut at its bound made a marked id on that pid superseded, if a ps that
// answered with another start or without the pid did not, or if another pid read ps at all, a row goes red.
func TestNextLeadPsFails(t *testing.T) {
	bin := t.TempDir()
	writeExecutable(t, filepath.Join(bin, "ps"), "#!/bin/sh\nexec sleep 30\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	_, cut := herdr.Runner{}.Processes(leadfile.PsColumns, 50*time.Millisecond) // the error nextLeadPs gives past its bound
	if cut == nil {
		t.Fatal("a ps cut at its bound gave no error")
	}
	noStart := "claim\tsess-a\t4242\t-\t2026-12-13T10:00:00Z\nclaim\tsess-b\t4343\t-\t2026-12-13T11:00:00Z\n"
	for _, tc := range []struct {
		name, rows, pid, out string
		err                  error
		want                 string
		reads                int
	}{
		{"the lead's pid, a ps that fails", nextLeadTestRows, "4343", "", errors.New("exit status 1"), "", 1},
		{"the lead's pid, a ps cut at its bound", nextLeadTestRows, "4343", "", cut, "", 1},
		{"the lead's pid with no recorded start, a ps that fails", noStart, "4343", "", errors.New("exit status 1"), "", 1},
		{"the lead's pid at its start", nextLeadTestRows, "4343", " 4343 " + nextLeadTestStartB + "\n", nil, "", 1},
		{"the lead's pid at another start", nextLeadTestRows, "4343", " 4343 " + nextLeadTestStartA + "\n", nil, nextLeadTestLine, 1},
		{"the lead's pid not listed", nextLeadTestRows, "4343", " 43430 " + nextLeadTestStartB + "\n", nil, nextLeadTestLine, 1},
		{"the lead's pid with no recorded start, at any start", noStart, "4343", " 4343 " + nextLeadTestStartB + "\n", nil, nextLeadTestLine, 1},
		{"another pid, a ps that fails", nextLeadTestRows, "4242", "", errors.New("exit status 1"), nextLeadTestLine, 0},
		{"no pid, a ps that fails", nextLeadTestRows, "", "", errors.New("exit status 1"), nextLeadTestLine, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			nextTestWrite(t, filepath.Join(project, ".swarm", "lead", "leads.tsv"), tc.rows)
			nextLeadTestEnv(t, "CLAUDE_CODE_SESSION_ID", "sess-a")
			nextLeadTestEnv(t, "CLAUDE_PID", tc.pid)
			var errb bytes.Buffer
			reads := 0
			got := nextLeadSuperseded(&call{stderr: &errb, store: store.Files{}, frame: frame{project: project}}, "merge",
				func() (string, error) { reads++; return tc.out, tc.err })
			if got != tc.want || reads != tc.reads || errb.Len() != 0 {
				t.Errorf("got %q, %d ps reads, stderr %q; want %q, %d and nothing", got, reads, errb.String(), tc.want, tc.reads)
			}
		})
	}
}
