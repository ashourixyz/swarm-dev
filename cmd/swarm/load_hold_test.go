package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
)

// loadStubs puts uptime and getconf stubs first on PATH: uptime prints a 1-minute load of load and
// getconf prints cores. Each logs its name to the file it returns, so a test sees which ran.
func loadStubs(t *testing.T, load, cores string) string {
	t.Helper()
	dir := t.TempDir()
	ran := filepath.Join(dir, "ran")
	for name, out := range map[string]string{
		"uptime":  "10:00  up 1 day, 2 users, load averages: " + load + " 0.00 0.00",
		"getconf": cores,
	} {
		script := "#!/bin/sh\necho " + name + " >> '" + ran + "'\necho '" + out + "'\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return ran
}

// loadFrame is handoff's frame with events.tsv at log.
func loadFrame(die, log string) []string {
	var env []string
	for _, kv := range handoff(die, "") {
		if !strings.HasPrefix(kv, frameEnvEventsLog+"=") {
			env = append(env, kv)
		}
	}
	return append(env, frameEnvEventsLog+"="+log)
}

// startLine is a story start's events.tsv line logged ago before now.
func startLine(ago time.Duration, slug string) string {
	return clock.Real().Add(-ago).UTC().Format("2006-01-02T15:04:05Z") + "\tstory\t" + slug + "\tw1:p1\tok ~~ version=0.45.0\n"
}

func writeLog(t *testing.T, text string) string {
	t.Helper()
	log := filepath.Join(t.TempDir(), "events.tsv")
	if err := os.WriteFile(log, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return log
}

// If the entry stops counting the project's recent starts from events.tsv, a start one recent build
// takes over max_load goes ahead and this goes red; if it counts an old start, the second case goes
// red. The refusal is the die line, as bash's die wrote it.
func TestLoadHoldCountsRecentStarts(t *testing.T) {
	loadStubs(t, "4.00", "4")
	die := filepath.Join(t.TempDir(), "die")
	got := runFixture(t, loadFrame(die, writeLog(t, startLine(10*time.Second, "a"))), "", "_load-hold", "la", "1.5")
	line := "la: the machine's 1-minute load is 4.00 on 4 cores, plus 5 for the 1 build of this project started in the last 60 seconds: 2.25 a core, over max_load 1.5: hold it and start it once the load drops; builds already running go on"
	data, _ := os.ReadFile(die)
	if got.code != loadHoldExit || got.stderr != "swarm: "+line+"\n" || string(data) != line+"\n" {
		t.Errorf("a recent start: code %d, stderr %q, die file %q; want %d and %q", got.code, got.stderr, data, loadHoldExit, line)
	}
	got = runFixture(t, loadFrame("", writeLog(t, startLine(2*time.Minute, "a"))), "", "_load-hold", "la", "1.5")
	if got.code != 0 || got.stderr != "" || got.stdout != "" {
		t.Errorf("a start 2 minutes ago: code %d, stdout %q, stderr %q; want 0 and nothing", got.code, got.stdout, got.stderr)
	}
	got = runFixture(t, loadFrame("", filepath.Join(t.TempDir(), "none.tsv")), "", "_load-hold", "la", "1.5")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("no events.tsv: code %d, stderr %q; want 0 and nothing", got.code, got.stderr)
	}
}

// If the entry trusts a tail of events.tsv whose every line is inside the minute, the starts before
// that tail are lost: here two starts the tail cuts off take the load over max_load, so a reader of
// the tail alone lets the start through and this goes red.
func TestLoadHoldReadsPastAFullTail(t *testing.T) {
	loadStubs(t, "0.00", "4")
	var b strings.Builder
	b.WriteString(startLine(5*time.Second, "a") + startLine(5*time.Second, "b"))
	filler := clock.Real().UTC().Format("2006-01-02T15:04:05Z") + "\twatch\tconduct-e\tw1:p1\tok ~~ version=0.45.0\n"
	for b.Len() <= loadTailBytes+len(filler) {
		b.WriteString(filler)
	}
	got := runFixture(t, loadFrame("", writeLog(t, b.String())), "", "_load-hold", "la", "2")
	if got.code != loadHoldExit || !strings.Contains(got.stderr, "plus 10 for the 2 builds of this project started in the last 60 seconds: 2.50 a core") {
		t.Errorf("two starts before a full tail: code %d, stderr %q; want %d, naming the 2 builds", got.code, got.stderr, loadHoldExit)
	}
}

// If max_load off starts uptime or getconf, or holds anything, this goes red; so does a wrong number
// of arguments that does not stop in one line with exitUsage.
func TestLoadHoldOffAndUsage(t *testing.T) {
	ran := loadStubs(t, "100000.00", "1")
	got := runFixture(t, loadFrame("", writeLog(t, startLine(time.Second, "a"))), "", "_load-hold", "la", "off")
	if _, err := os.Stat(ran); got.code != 0 || got.stderr != "" || err == nil {
		t.Errorf("max_load off: code %d, stderr %q, a program ran: %v; want 0, nothing, none", got.code, got.stderr, err == nil)
	}
	for _, args := range [][]string{{}, {"la"}, {"la", "1.5", "x"}} {
		got := runFixture(t, handoff("", ""), "", append([]string{"_load-hold"}, args...)...)
		want := "swarm: _load-hold takes <slug> <max_load>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if got.code != exitUsage || got.stderr != want {
			t.Errorf("_load-hold %q: code %d, stderr %q; want %d, %q", args, got.code, got.stderr, exitUsage, want)
		}
	}
}
