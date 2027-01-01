package status

// testdata/report.json holds bin/lib/merge.sh's status_report, run with each read stubbed: each
// case's inputs, then what the bash printed on stdout and stderr and the reads it made, in order,
// with their arguments. Each read moves a fake clock by the case's cost for it, so a section can fall
// past the deadline and the time lines have known values, and may name a cut read in the skip file.

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

// reportCase is one recorded run of status_report.
type reportCase struct {
	Name        string            `json:"name"`
	Herdr       bool              `json:"herdr"`
	All         string            `json:"all"`
	Times       bool              `json:"times"`
	Seconds     int               `json:"seconds"`
	Agents      string            `json:"agents"`
	AgentsFail  bool              `json:"agents_fail"`
	NoAgent     string            `json:"no_agent"`
	NoAgentFail bool              `json:"no_agent_fail"`
	Panes       string            `json:"panes"`
	PanesFail   bool              `json:"panes_fail"`
	Rows        string            `json:"rows"`
	Upgrade     string            `json:"upgrade"`
	Stacked     string            `json:"stacked"`
	Waiting     string            `json:"waiting"`
	Questions   string            `json:"questions"`
	Next        string            `json:"next"`
	Idle        string            `json:"idle"`
	IdleFail    bool              `json:"idle_fail"`
	Bottleneck  string            `json:"bottleneck"`
	Costs       map[string]int64  `json:"costs"`
	Cuts        map[string]string `json:"cuts"`
	WantOut     string            `json:"want_out"`
	WantErr     string            `json:"want_err"`
	WantCalls   [][]string        `json:"want_calls"`
}

// reportStartMs is the fake clock's start, as the bash stubs' clock starts.
const reportStartMs = 1700000000000

// reportFake is one case's Deps over a fake clock, with the reads it made.
type reportFake struct {
	c     reportCase
	now   time.Time
	w     reportwindow.Window
	calls [][]string
	ends  int
}

// read logs a read with its arguments, moves the clock by its cost and names its cut, as the bash
// stubs' call does.
func (f *reportFake) read(t *testing.T, name string, args ...string) {
	f.calls = append(f.calls, append([]string{name}, args...))
	f.now = f.now.Add(time.Duration(f.c.Costs[name]) * time.Millisecond)
	if cut := f.c.Cuts[name]; cut != "" {
		if err := f.w.Cut(store.Files{}, cut); err != nil {
			t.Fatal(err)
		}
	}
}

// reportFail is an error when fail is set.
func reportFail(fail bool) error {
	if fail {
		return errors.New("failed")
	}
	return nil
}

// deps is the case's Deps, writing to out and errOut.
func (f *reportFake) deps(t *testing.T, out, errOut *bytes.Buffer) Deps {
	c := f.c
	seconds := c.Seconds
	if seconds == 0 {
		seconds = reportwindow.DefaultSeconds
	}
	return Deps{
		HerdrEnv: c.Herdr, All: c.All, Times: c.Times,
		Start: func() (reportwindow.Window, error) {
			f.w = reportwindow.Start(reportwindow.Env{Seconds: strconv.Itoa(seconds), TmpDir: t.TempDir(), PID: 1}, f.now)
			return f.w, nil
		},
		End:   func() { f.ends++ },
		Store: store.Files{},
		Now:   func() time.Time { return f.now },
		AgentList: func() (string, error) {
			f.read(t, "agentlist")
			return c.Agents, reportFail(c.AgentsFail)
		},
		NoAgent: func(agents string) (string, error) {
			f.read(t, "noagent", agents)
			return c.NoAgent, reportFail(c.NoAgentFail)
		},
		PaneList: func() (string, error) {
			f.read(t, "panelist")
			return c.Panes, reportFail(c.PanesFail)
		},
		Rows:    func(agents, panes string) string { f.read(t, "rows", agents, panes); return c.Rows },
		Upgrade: func(agents string) string { f.read(t, "upgrade", agents); return c.Upgrade },
		Stacked: func() string { f.read(t, "stacked"); return c.Stacked },
		// status_report prints Waiting on you's heading before its reads, and Next's after next_lines.
		Waiting: func(agents string) string {
			if !strings.HasSuffix(out.String(), reportWaiting+"\n") {
				t.Errorf("Waiting read before its heading was printed; stdout so far:\n%s", out.String())
			}
			f.read(t, "waiting")
			f.read(t, "questions", agents)
			return reportJoin(reportTrim(c.Questions), reportTrim(c.Waiting)) // the bash joined them here
		},
		Next: func(noAgent string) string {
			if strings.HasSuffix(out.String(), reportNext+"\n") {
				t.Errorf("Next's heading printed before next's lines were read")
			}
			f.read(t, "next", noAgent)
			return c.Next
		},
		Idle: func(step string) (string, error) { f.read(t, "idle", step); return c.Idle, reportFail(c.IdleFail) },
		Bottleneck: func(step, idle, agents string) string {
			f.read(t, "bottleneck", step, idle, agents)
			return c.Bottleneck
		},
		Out: out, Err: errOut,
	}
}

// If Report dropped or reordered a section, printed Waiting on you's heading after its reads, showed
// the blocked rows without --all, ran a section past the deadline, misnamed a cut read, lost the
// no-agent lines next's step is handed, or put a time line out of order or off by a millisecond, a
// case here would differ from what the bash printed or read.
func TestReportAsBashPrinted(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []reportCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			f := &reportFake{c: c, now: time.UnixMilli(reportStartMs)}
			var out, errOut bytes.Buffer
			if err := Report(f.deps(t, &out, &errOut)); err != nil {
				t.Fatalf("Report: %v", err)
			}
			if out.String() != c.WantOut {
				t.Errorf("stdout:\n%s\nwant (as the bash printed it):\n%s", out.String(), c.WantOut)
			}
			if errOut.String() != c.WantErr {
				t.Errorf("stderr:\n%s\nwant:\n%s", errOut.String(), c.WantErr)
			}
			if !slices.EqualFunc(f.calls, c.WantCalls, slices.Equal[[]string]) {
				t.Errorf("reads:\n%q\nwant:\n%q", f.calls, c.WantCalls)
			}
			if f.ends != 1 {
				t.Errorf("End ran %d times, want once", f.ends)
			}
			if _, err := os.Stat(f.w.SkipFile); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the skip file %s is left behind (%v)", f.w.SkipFile, err)
			}
		})
	}
}

// If Report went on past a window that failed to start, it would read or print, or run End over a
// window it never had.
func TestReportStartFails(t *testing.T) {
	var out, errOut bytes.Buffer
	read := false
	d := Deps{
		HerdrEnv: true,
		Start:    func() (reportwindow.Window, error) { return reportwindow.Window{}, errors.New("no perl") },
		End:      func() { t.Error("End ran after a failed start") },
		AgentList: func() (string, error) {
			read = true
			return "", nil
		},
		Out: &out, Err: &errOut,
	}
	if err := Report(d); !errors.Is(err, ErrStart) {
		t.Errorf("Report = %v, want %v", err, ErrStart)
	}
	if read || out.Len() != 0 || errOut.Len() != 0 {
		t.Errorf("after a failed start: read %v, stdout %q, stderr %q; want nothing", read, out.String(), errOut.String())
	}
}
