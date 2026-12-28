package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/drive"
	"github.com/redscaresu/swarm-dev/internal/stepup"
)

// stepUpNoteSwarm is a bin/swarm.sh tell that records each argument, the note file's text and
// SWARM_PROJECT in record, writes one line to stdout, sleeps $STUB_SLEEP seconds (0 by default), and
// exits $STUB_EXIT (0 by default).
const stepUpNoteSwarm = `#!/usr/bin/env bash
{
  for a in "$@"; do printf 'arg [%s]\n' "$a"; done
  printf 'text [%s]\n' "$(cat "$4")"
  printf 'project [%s]\n' "${SWARM_PROJECT-unset}"
} > "$(dirname "$0")/record"
echo "the tell's stdout"
sleep "${STUB_SLEEP:-0}"
exit "${STUB_EXIT:-0}"
`

// stepUpNoteHerdr is a herdr that logs each call to $HERDR_LOG, sleeps $HERDR_SLEEP seconds (0 by
// default) and prints $HERDR_LIST.
const stepUpNoteHerdr = `#!/usr/bin/env bash
echo "$*" >> "$HERDR_LOG"
sleep "${HERDR_SLEEP:-0}"
printf '%s\n' "$HERDR_LIST"
`

// stepUpNoteRig is a project with story s1 of epic (none for ""), a tab record that owns pane w:7, a
// herdr on PATH that lists list, and a plugin root whose swarm.sh is stepUpNoteSwarm.
type stepUpNoteRig struct {
	proj, home, herdrLog string
	stdout, stderr       *bytes.Buffer
	c                    *call
}

func stepUpNoteNew(t *testing.T, epic, list string) *stepUpNoteRig {
	t.Helper()
	root := t.TempDir()
	r := &stepUpNoteRig{proj: filepath.Join(root, "proj"), home: bridgeStub(t, stepUpNoteSwarm),
		herdrLog: filepath.Join(root, "herdr.log"), stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	story := "---\nkind: code\n"
	if epic != "" {
		story += "epic: " + epic + "\n"
	}
	stepUpNoteWrite(t, r.proj+"/docs/stories/s1.md", story+"---\n")
	stepUpNoteWrite(t, r.proj+"/.swarm/state/tab-1", "w:7 a1\n")
	stepUpNoteWrite(t, root+"/bin/herdr", stepUpNoteHerdr)
	if err := os.Chmod(root+"/bin/herdr", 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root+"/bin:"+os.Getenv("PATH"))
	t.Setenv("HERDR_LOG", r.herdrLog)
	t.Setenv("HERDR_LIST", list)
	t.Setenv("TMPDIR", root)
	r.c = &call{stdin: strings.NewReader(""), stdout: r.stdout, stderr: r.stderr, store: store.Files{},
		frame: frame{home: r.home, project: r.proj, board: r.proj + "/docs",
			env: map[string]string{frameEnvStateDir: r.proj + "/.swarm/state"}}}
	return r
}

// stepUpNoteWrite writes text to path, making its folder.
func stepUpNoteWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// deps is newStepUpNote's deps for the rig's call.
func (r *stepUpNoteRig) deps(t *testing.T) stepup.NoteDeps {
	t.Helper()
	d, err := newStepUpNote(r.c)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// record is what the stub swarm.sh recorded, "" when it never ran.
func (r *stepUpNoteRig) record() string {
	data, _ := os.ReadFile(filepath.Join(r.home, "bin", "record"))
	return string(data)
}

// stepUpNoteList is herdr's list with name in pane w:7, the rig's own.
func stepUpNoteList(name string) string {
	return `{"result":{"agents":[{"name":"` + name + `","pane_id":"w:7"}]}}`
}

// stepUpNoteText is the note step_up_note sends for s1, failed for "start failed".
const stepUpNoteText = "swarm.sh sent this note itself, on a failed step-up; the lead may not know of it yet.\n\n" +
	"s1's step-up failed after its builder was closed (start failed). wait --lead tells the lead, whose exit is swarm.sh step-up --resume s1 once the cause is fixed. Leave s1 alone: do not close, retry, tell or list it."

// If the note tells another name, a kind other than note, no file or one with other text, runs the tell
// in another project, or leaves the tell's stdout on stdout, where a caller reads the step-up's, this
// goes red; so it does when a story with no epic does not note the backlog's conductor.
func TestStepUpNoteTellsAListedConductor(t *testing.T) {
	for name, epic := range map[string]string{"an epic's": "e", "the backlog's": ""} {
		r := stepUpNoteNew(t, epic, "")
		want := "conduct-e"
		if epic == "" {
			want = drive.BacklogConductor(r.proj)
		}
		t.Setenv("HERDR_LIST", stepUpNoteList(want))
		stepup.Note(r.deps(t), "s1", "start failed")
		rec := r.record()
		lines := strings.Split(rec, "\n")
		if len(lines) < 4 || lines[0] != "arg [tell]" || lines[1] != "arg ["+want+"]" || lines[2] != "arg [note]" ||
			!strings.HasPrefix(lines[3], "arg ["+filepath.Dir(r.herdrLog)+"/swarm-note.") {
			t.Errorf("%s: the tell was given %q; want tell %s note <TMPDIR>/swarm-note.*", name, rec, want)
		}
		if !strings.Contains(rec, "text ["+stepUpNoteText+"]\n") || !strings.Contains(rec, "project ["+r.proj+"]\n") {
			t.Errorf("%s: the tell read %q; want the note's text, in project %s", name, rec, r.proj)
		}
		if r.stdout.Len() != 0 || r.stderr.String() != "the tell's stdout\n" {
			t.Errorf("%s: stdout %q, stderr %q; want nothing, and the tell's stdout on stderr", name, r.stdout, r.stderr)
		}
	}
}

// If the note tells a conductor herdr does not list in one of this project's panes, this goes red.
func TestStepUpNoteNoneListed(t *testing.T) {
	for name, list := range map[string]string{
		"no such agent":    stepUpNoteList("conduct-other"),
		"another's pane":   `{"result":{"agents":[{"name":"conduct-e","pane_id":"w:8"}]}}`,
		"no agents at all": `{"result":{"agents":[]}}`,
	} {
		r := stepUpNoteNew(t, "e", list)
		stepup.Note(r.deps(t), "s1", "start failed")
		if rec := r.record(); rec != "" || r.stdout.Len() != 0 || r.stderr.Len() != 0 {
			t.Errorf("%s: told %q, stdout %q, stderr %q; want no tell and nothing printed", name, rec, r.stdout, r.stderr)
		}
	}
}

// If the note reads herdr's list or tells the conductor once it has written its report, this goes red.
func TestStepUpNoteReportWritten(t *testing.T) {
	r := stepUpNoteNew(t, "e", stepUpNoteList("conduct-e"))
	stepUpNoteWrite(t, r.proj+"/.swarm/conduct-e.report.md", "done\n")
	stepup.Note(r.deps(t), "s1", "start failed")
	if _, err := os.Stat(r.herdrLog); err == nil {
		t.Error("herdr's list was read once the conductor's report was written")
	}
	if rec := r.record(); rec != "" || r.stdout.Len() != 0 || r.stderr.Len() != 0 {
		t.Errorf("told %q, stdout %q, stderr %q; want no tell and nothing printed", rec, r.stdout, r.stderr)
	}
}

// If the list read ignores the bound it is given, or reads another herdr command, a hung herdr holds it
// past the bound, and this goes red.
func TestStepUpNoteListCutAtTheWait(t *testing.T) {
	r := stepUpNoteNew(t, "e", stepUpNoteList("conduct-e"))
	t.Setenv("HERDR_SLEEP", "30")
	start := time.Now()
	// The bound is long enough for a new stub script to start and log its call (about 0.5 s here), and
	// well under the 5 s allowed and the 30 s the stub sleeps.
	out, err := r.deps(t).Agents(2 * time.Second)
	if took := time.Since(start); err == nil || took > 5*time.Second {
		t.Errorf("a hung herdr's list: %q, err %v after %v; want an error within 5s", out, err, took)
	}
	if log, _ := os.ReadFile(r.herdrLog); string(log) != "agent list\n" {
		t.Errorf("herdr was run as %q; want agent list", log)
	}
}

// If the tell is given the full wait in place of the time the list left it, a tell that runs past
// that time is not cut, and this goes red.
func TestStepUpNoteTellGivenTheTimeLeft(t *testing.T) {
	r := stepUpNoteNew(t, "e", stepUpNoteList("conduct-e"))
	t.Setenv("STUB_SLEEP", "10")
	d := r.deps(t)
	// The list takes all of the wait but 0.4 s, so the tell gets a second, its floor.
	start, calls := time.Now(), 0
	d.Now = func() time.Time {
		calls++
		if calls == 1 {
			return start
		}
		return start.Add(stepup.NoteWait - 400*time.Millisecond)
	}
	began := time.Now()
	stepup.Note(d, "s1", "start failed")
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("the tell ran %v; want it cut at the second it had left", took)
	}
	want := "warning: conduct-e was not noted that s1's step-up failed (it took over 120s); wait --lead still tells the lead\n"
	if !strings.HasSuffix(r.stderr.String(), want) {
		t.Errorf("stderr %q; want it to end %q", r.stderr, want)
	}
}
