package herdr

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// procsTestColumns are the columns internal/tidy reads its process tree from, and procsTestStart how many
// words lstart prints.
const (
	procsTestColumns = "pid=,ppid=,lstart=,command="
	procsTestStart   = 5
)

// procsTestLayouts are the two forms of lstart internal/tidy takes: the month first, or the day first.
var procsTestLayouts = []string{"Mon Jan 2 15:04:05 2006", "Mon 2 Jan 15:04:05 2006"}

// Both reads give a real child's pid, parent, start and whole command line, over the ps this machine has. If
// a read lost a column, the fields would not line up. If ProcessesWide lost -ww, Linux's ps would cut the
// line at COLUMNS; macOS's cuts no line it prints to a pipe, so there TestProcessesWideGivesPsOutput alone
// holds the flag.
func TestProcessesReadsTheRealPs(t *testing.T) {
	command := []string{"/bin/sh", "-c", "read _", "marker-" + strings.Repeat("x", 300)}
	child := exec.Command(command[0], command[1:]...)
	stdin, err := child.StdinPipe() // the child reads it, so it runs until the test closes it
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stdin.Close(); _ = child.Wait() })
	for _, c := range []struct {
		name, width string
		read        func(string, time.Duration) (string, error)
	}{
		{"Processes", "", Runner{}.Processes},
		{"ProcessesWide", "40", Runner{}.ProcessesWide},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("COLUMNS", c.width)
			out, err := c.read(procsTestColumns, runBound)
			if err != nil {
				t.Fatal(err)
			}
			got := procsTestLine(out, child.Process.Pid)
			if len(got) < 2+procsTestStart {
				t.Fatalf("the child, pid %d, has the line %q; want its pid, parent, start and command", child.Process.Pid, got)
			}
			if got[1] != strconv.Itoa(os.Getpid()) {
				t.Errorf("its parent is %s, want this test, %d", got[1], os.Getpid())
			}
			start := strings.Join(got[2:2+procsTestStart], " ")
			if at, ok := procsTestTime(start); !ok || at.Sub(started).Abs() > time.Minute {
				t.Errorf("its start is %q, want one near %s", start, started)
			}
			if line, want := strings.Join(got[2+procsTestStart:], " "), strings.Join(command, " "); line != want {
				t.Errorf("its command line is %q, want %q", line, want)
			}
		})
	}
}

// procsTestLine is the words of pid's line in ps's output, none when it has no line.
func procsTestLine(out string, pid int) []string {
	for line := range strings.SplitSeq(out, "\n") {
		if f := strings.Fields(line); len(f) > 0 && f[0] == strconv.Itoa(pid) {
			return f
		}
	}
	return nil
}

// procsTestTime is lstart's text as a time of this machine's zone, and whether it is in a form tidy takes.
func procsTestTime(s string) (time.Time, bool) {
	for _, layout := range procsTestLayouts {
		if at, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return at, true
		}
	}
	return time.Time{}, false
}
