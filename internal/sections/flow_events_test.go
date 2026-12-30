package sections

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// flowEventsEnd is swarm.sh flow's until when no --until is given.
const flowEventsEnd = "9999-12-30"

// flowEventsRun is one run of a flow section: its window and epic, each as swarm.sh flow gives it when
// empty, and the text of each log it reads, none for a file that is not there.
type flowEventsRun struct {
	since, until, epic string
	files              map[string]string // name under /p/.swarm -> text
}

// flowEventsOut runs section over r in UTC and gives its stdout. A section that exits other than 0,
// prints to stderr or writes a file fails the test: eventsStore has no write method.
func flowEventsOut(t *testing.T, section func(Input) int, r flowEventsRun) string {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, text := range r.files {
		fsys["p/.swarm/"+name] = &fstest.MapFile{Data: []byte(text)}
	}
	return flowEventsStdout(t, section, r, Input{Store: eventsStore{fsys: fsys}, Getenv: func(string) string { return "" }}, "/p")
}

// flowEventsStdout runs section over in's store, environment and repo, with the logs under
// project's .swarm.
func flowEventsStdout(t *testing.T, section func(Input) int, r flowEventsRun, in Input, project string) string {
	t.Helper()
	saved := time.Local
	time.Local = time.UTC
	defer func() { time.Local = saved }()
	args := map[string]string{"since": "0000-00-00", "until": flowEventsEnd, "epic": r.epic}
	if r.since != "" {
		args["since"] = r.since
	}
	if r.until != "" {
		args["until"] = r.until
	}
	for _, log := range []string{"agents", "events", "findings"} {
		args[log] = project + "/.swarm/" + log + ".tsv"
	}
	in.Args = nil
	for _, k := range FlowKeys {
		in.Args = append(in.Args, args[k])
	}
	var out, errOut bytes.Buffer
	in.Stdout, in.Stderr = &out, &errOut
	if code := section(in); code != 0 || errOut.Len() != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s\nwant exit 0 and no stderr", code, errOut.String(), out.String())
	}
	return out.String()
}

// flowEventsCheck fails the test unless got is want's lines.
func flowEventsCheck(t *testing.T, got string, want ...string) {
	t.Helper()
	if w := strings.Join(want, "\n") + "\n"; got != w {
		t.Errorf("printed:\n%s\nwant:\n%s", got, w)
	}
}

// flowEventsLog is an events.tsv of lines, each `<time> <command> <target> <outcome>`, the first three
// split at spaces, from pane -.
func flowEventsLog(lines ...string) string {
	var b strings.Builder
	for _, l := range lines {
		f := strings.SplitN(l, " ", 4)
		b.WriteString(f[0] + "\t" + f[1] + "\t" + f[2] + "\t-\t" + f[3] + "\n")
	}
	return b.String()
}
