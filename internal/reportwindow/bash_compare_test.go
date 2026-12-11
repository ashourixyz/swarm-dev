package reportwindow

// This file runs bin/lib/merge.sh's report window beside the Go over every case in
// testdata/window.json: the REPORT_SECONDS parse, report_start, within, and report_read's cut reads
// through report_cuts and report_skipped. Each answer is held to the recorded want and to the Go's.
// So the bash copy status still runs cannot drift from this package until port-status deletes it.
// Each case skips once a bash function it runs is gone, so the test outlives the bash. It reaches
// inside the bash, so docs/port/tests.tsv lists it.

import (
	"bytes"
	"context"
	"math"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
)

// mergeSh is the bash the report window lives in, from this package's folder.
const mergeSh = "../../bin/lib/merge.sh"

// compareTimeout bounds each bash run.
const compareTimeout = time.Minute

// startSlack is how far past REPORT_SECONDS bash's deadline may sit from the time read just before
// report_start: the time perl takes to start, on a loaded machine.
const startSlack = 10 * time.Second

// secondsParse names the REPORT_SECONDS parse among the bash a case needs: two lines at merge.sh's
// top level, from secondsFirst to the line after it, which must start with secondsCheck.
const (
	secondsParse = "REPORT_SECONDS"
	secondsFirst = `REPORT_SECONDS="${SWARM_REPORT_SECONDS:-30}"`
	secondsCheck = `[[ "${REPORT_SECONDS}" =~ `
)

// The bash functions the cases run.
const (
	fnStart   = "report_start"
	fnRead    = "report_read"
	fnCuts    = "report_cuts"
	fnSkipped = "report_skipped"
	fnWithin  = "within"
)

// compareHead starts every runner: swarm.sh's set -euo pipefail, the bash cut from merge.sh in $1,
// and board_snapshot as a stub, since report_start's snapshot is not the window's.
const compareHead = `set -euo pipefail
eval "$1"; shift
board_snapshot() { :; }
`

// secondsRunner prints REPORT_SECONDS.
const secondsRunner = compareHead + `printf '%s\n' "${REPORT_SECONDS}"`

// startRunner prints the time just before report_start, then REPORT_SECONDS, REPORT_END,
// REPORT_SKIP_FILE and the shell's pid, which names the skip file.
const startRunner = compareHead + `perl -MTime::HiRes=time -e 'printf "%.3f\n", time'
report_start
printf '%s\n' "${REPORT_SECONDS}" "${REPORT_END}" "${REPORT_SKIP_FILE}" "$$"`

// withinRunner runs within over its arguments and prints its exit status.
const withinRunner = compareHead + `rc=0; within "$@" || rc=$?; printf '%s\n' "${rc}"`

// cutsRunner starts a report, puts its deadline behind, so every report_read is cut at once and
// named, and runs one report_read of true for each argument. It prints report_cuts before and after
// each, report_skipped's line in brackets, then report_cuts and report_skipped once more.
const cutsRunner = compareHead + `report_start
REPORT_END=1.000
report_cuts
for n in "$@"; do report_read "${n}" true || true; report_cuts; done
printf '[%s]\n' "$(report_skipped)"
report_cuts
printf '[%s]\n' "$(report_skipped)"`

// cutBashFunction is name's text in src, from its "<name>() {" line to the next line that is "}",
// and whether src has it.
func cutBashFunction(src, name string) (string, bool) {
	var out []string
	for _, line := range strings.Split(src, "\n") {
		if out == nil && line != name+"() {" {
			continue
		}
		out = append(out, line)
		if line == "}" {
			return strings.Join(out, "\n") + "\n", true
		}
	}
	return "", false
}

// cutSecondsParse is the REPORT_SECONDS parse's two lines in src, and whether src has them.
func cutSecondsParse(src string) (string, bool) {
	lines := strings.Split(src, "\n")
	for i, line := range lines {
		if line == secondsFirst && i+1 < len(lines) && strings.HasPrefix(lines[i+1], secondsCheck) {
			return line + "\n" + lines[i+1] + "\n", true
		}
	}
	return "", false
}

// needBash is the bash for each of names cut from merge.sh, secondsParse for the parse. A case
// whose bash is gone is skipped: the port deleted it, and the Go test holds the recorded wants.
func needBash(t *testing.T, names ...string) string {
	t.Helper()
	src, err := os.ReadFile(mergeSh) // os.ReadFile, so go test's cache keys on merge.sh
	if err != nil {
		t.Fatal(err)
	}
	var defs strings.Builder
	for _, n := range names {
		text, ok := cutSecondsParse(string(src))
		if n != secondsParse {
			text, ok = cutBashFunction(string(src), n)
		}
		if !ok {
			t.Skipf("%s has no %s: its bash is gone, so there is nothing to compare", mergeSh, n)
		}
		defs.WriteString(text)
	}
	return defs.String()
}

// runBash runs runner over defs and args under bash, with PATH, TMPDIR at tmp and the extra env, and
// gives its output's lines.
func runBash(t *testing.T, tmp, runner, defs string, env []string, args ...string) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), compareTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", append([]string{"-c", runner, "_", defs}, args...)...)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "TMPDIR=" + tmp}, env...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("bash: %v\n%s", err, stderr.String())
	}
	return strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
}

// compareEpoch is bash's epoch text as a time, its millisecond kept.
func compareEpoch(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatalf("bash printed %q for an epoch: %v", s, err)
	}
	whole := math.Floor(v)
	return time.Unix(int64(whole), int64(math.Round((v-whole)*float64(time.Second))))
}

// TestBashCompare goes red when bash and the Go answer a recorded case differently, or bash no
// longer gives the recorded want: a rule changed on one side only.
func TestBashCompare(t *testing.T) {
	cases := readWindowCases(t)
	t.Run("seconds", func(t *testing.T) {
		defs := needBash(t, secondsParse)
		for _, c := range cases.Seconds {
			var env []string
			in := ""
			if c.In != nil {
				in = *c.In
				env = []string{"SWARM_REPORT_SECONDS=" + in}
			}
			got := runBash(t, t.TempDir(), secondsRunner, defs, env)
			if want := strconv.Itoa(c.Want); len(got) != 1 || got[0] != want || Seconds(in) != c.Want {
				t.Errorf("SWARM_REPORT_SECONDS %q (%s): bash gave %q; recorded %d; Seconds gave %d", in, c.Why, got, c.Want, Seconds(in))
			}
		}
	})
	t.Run("start", func(t *testing.T) {
		defs := needBash(t, secondsParse, fnStart)
		const seconds = 45
		tmp := t.TempDir()
		got := runBash(t, tmp, startRunner, defs, []string{"SWARM_REPORT_SECONDS=" + strconv.Itoa(seconds)})
		if len(got) != 5 {
			t.Fatalf("bash printed %q; want the time, REPORT_SECONDS, REPORT_END, REPORT_SKIP_FILE and the pid", got)
		}
		before, end := compareEpoch(t, got[0]), compareEpoch(t, got[2])
		if gap := end.Sub(before); gap < seconds*time.Second || gap > seconds*time.Second+startSlack {
			t.Errorf("bash's REPORT_END %s is %v after the time before report_start; want %d s", got[2], gap, seconds)
		}
		pid, err := strconv.Atoi(got[4])
		if err != nil {
			t.Fatalf("bash printed %q for its pid", got[4])
		}
		want := Window{Seconds: seconds, End: got[2], SkipFile: got[3]}
		if gotGo := Start(Env{Seconds: strconv.Itoa(seconds), TmpDir: tmp, PID: pid}, end.Add(-seconds*time.Second)); got[1] != "45" || gotGo != want {
			t.Errorf("bash's report_start left REPORT_SECONDS %s, %+v; Start at the same time gave %+v", got[1], want, gotGo)
		}
	})
	t.Run("within", func(t *testing.T) {
		defs := needBash(t, fnWithin)
		for _, c := range cases.Within {
			now := clock.Real()
			spec := windowSpec(c, now)
			goStatus := windowStatus(c, now)
			call := []string{spec, "true"}
			if c.Sleep > 0 {
				call = []string{spec, "sleep", strconv.FormatFloat(c.Sleep, 'g', -1, 64)}
			}
			got := runBash(t, t.TempDir(), withinRunner, defs, nil, call...)
			if want := strconv.Itoa(c.Want); len(got) != 1 || got[0] != want || goStatus != c.Want {
				t.Errorf("within %q (%s): bash exited %q; recorded %d; the Go's bound gives %d", call, c.Why, got, c.Want, goStatus)
			}
		}
	})
	t.Run("cuts", func(t *testing.T) {
		defs := needBash(t, secondsParse, fnWithin, fnStart, fnRead, fnCuts, fnSkipped)
		for _, c := range cases.Cuts {
			var env []string
			if c.Seconds != "" {
				env = []string{"SWARM_REPORT_SECONDS=" + c.Seconds}
			}
			got := runBash(t, t.TempDir(), cutsRunner, defs, env, c.Names...)
			goCuts, goLine := windowReport(t, c, Start(Env{Seconds: c.Seconds, TmpDir: "/t", PID: 7}, clock.Real()))
			var want []string
			for _, n := range c.Cuts {
				want = append(want, strconv.Itoa(n))
			}
			want = append(want, "["+c.Line+"]", "0", "[]")
			if strings.Join(got, "\n") != strings.Join(want, "\n") || !slices.Equal(goCuts, c.Cuts) || goLine != c.Line {
				t.Errorf("%s: bash printed %q; recorded %q; the Go gave cuts %v and %q", c.Why, got, want, goCuts, goLine)
			}
		}
	})
}
