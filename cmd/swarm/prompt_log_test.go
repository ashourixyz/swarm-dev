package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// promptLogMarker is in each value of promptLogInput that a person wrote, and in its last key's name.
const promptLogMarker = "zebra-4711"

// promptLogID is a prompt's id, in the form Claude Code's hooks reference gives it.
const promptLogID = "550e8400-e29b-41d4-a716-446655440000"

// The names of promptLogInput's keys for each event, sorted, as the line holds them: - for the last one,
// which is no plain name.
const (
	promptLogSubmitKeys    = "attachments,cwd,hook_event_name,prompt,prompt_id,session_id,session_title,-"
	promptLogExpansionKeys = "command_args,command_name,cwd,expansion_type,hook_event_name,prompt,prompt_id,session_id,session_title,-"
)

// promptLogInput is a hook's input for event in the session s1, its keys out of order, with id as prompt_id.
func promptLogInput(event, cwd, id string) string {
	rest := `"attachments": [{"type": "image", "file_path": "/tmp/` + promptLogMarker + `.png"}]`
	if event == promptLogExpansion {
		rest = `"expansion_type": "slash_command", "command_name": "x", "command_args": "` + promptLogMarker + `"`
	}
	return fmt.Sprintf(`{"you missed %[1]s": 1, "session_title": "%[1]s", "session_id": "s1", "prompt_id": "%[2]s", "cwd": "%[3]s", "hook_event_name": "%[4]s", "prompt": "/x %[1]s", %[5]s}`,
		promptLogMarker, id, cwd, event, rest)
}

// promptLogProject is a project that s1 leads, with the log's file there, and the environment of s1's hooks:
// started in the project, in a herdr pane, with a plugin at version 1.2.3.
func promptLogProject(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	proj := root + "/proj"
	leadStopWrite(t, proj+"/.claude/swarm/config", "")
	leadStopWrite(t, leadfile.Path(proj), hookLeadClaim("s1", 0, "-"))
	leadStopWrite(t, proj+promptLogFile, "")
	leadStopWrite(t, root+"/plugin/.claude-plugin/plugin.json", `{"version": "1.2.3"}`)
	for name, value := range map[string]string{
		"GIT_CEILING_DIRECTORIES": root, "CLAUDE_PROJECT_DIR": proj, "CLAUDE_CONFIG_DIR": root + "/config", "CLAUDE_PID": "",
		"CLAUDE_PLUGIN_ROOT": root + "/plugin", "HERDR_PANE_ID": "w1:p1", "SWARM_AGENT": "", "SWARM_GH_CALLER": "",
		"SWARM_PROJECT": "", "SWARM_FORBID_PROJECT": "",
	} {
		t.Setenv(name, value)
	}
	return proj
}

// promptLogRun runs the hook's entry on event, and fails when the prompt does not go through as it did before
// there was a log: exit 0, nothing on stderr, and the reminder on a UserPromptSubmit alone when reminds.
func promptLogRun(t *testing.T, proj, event, id string, reminds bool) {
	t.Helper()
	want := ""
	if reminds && event == promptLogSubmit {
		want = userCaughtReminder + "\n"
	}
	got := runFixture(t, nil, promptLogInput(event, proj, id), "_user-caught-reminder", proj)
	if got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Errorf("code %d, stdout %q, stderr %q; want 0, %q, nothing", got.code, got.stdout, got.stderr, want)
	}
}

// promptLogWant fails unless events.tsv holds one line, want after its time, or is not there for "", and
// unless the marker is in no file under .swarm/.
func promptLogWant(t *testing.T, proj, want string) {
	t.Helper()
	log := eventsCommandLog(t, proj)
	_, line, _ := strings.Cut(log, "\t")
	if want != "" {
		want += "\n"
	}
	if line != want {
		t.Errorf("events.tsv holds %q after the first time, want %q", line, want)
	}
	err := filepath.WalkDir(proj+"/.swarm", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if strings.Contains(string(data), promptLogMarker) {
			t.Errorf("%s holds the marker: %q", path, data)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// promptLogEvents are the two events, each with its keys.
var promptLogEvents = map[string]string{promptLogSubmit: promptLogSubmitKeys, promptLogExpansion: promptLogExpansionKeys}

// If an event logs no line, two lines, a value of the input, unsorted keys, the lead's pane (its readers
// would take a prompt as the lead's work) or a line with no file to turn the log on, or if a command's
// expansion gets the reminder too, this goes red.
func TestPromptLog(t *testing.T) {
	for event, keys := range promptLogEvents {
		t.Run(event, func(t *testing.T) {
			proj := promptLogProject(t)
			promptLogRun(t, proj, event, promptLogID, true)
			promptLogWant(t, proj, "prompt-hook\t"+event+"\t-\tok ~~ id="+promptLogID+" keys="+keys+" version=1.2.3")
		})
		t.Run(event+" with no file", func(t *testing.T) {
			proj := promptLogProject(t)
			if err := os.Remove(proj + promptLogFile); err != nil {
				t.Fatal(err)
			}
			promptLogRun(t, proj, event, promptLogID, true)
			promptLogWant(t, proj, "")
		})
	}
}

// If an id that is no short plain id reaches the log, text in its place would too: this goes red.
func TestPromptLogID(t *testing.T) {
	for name, id := range map[string]string{
		"none": "", "text": "you missed " + promptLogMarker, "an LF": `a\n` + promptLogMarker, "65 characters": strings.Repeat("a", 65),
	} {
		t.Run(name, func(t *testing.T) {
			proj := promptLogProject(t)
			promptLogRun(t, proj, promptLogSubmit, id, true)
			promptLogWant(t, proj, "prompt-hook\tUserPromptSubmit\t-\tok ~~ id=- keys="+promptLogSubmitKeys+" version=1.2.3")
		})
	}
}

// If an agent's session, a session in the project that the lead file does not name, or a project the tests
// must not write to (SWARM_FORBID_PROJECT) gets a line, this goes red.
func TestPromptLogOtherSessions(t *testing.T) {
	for _, c := range []struct {
		name, lead string // the lead file's session
		env        string // set to forbid's project, or to a name
		reminds    bool
	}{
		{name: "an agent", lead: "s1", env: "SWARM_AGENT"},
		{name: "an agent's gh caller", lead: "s1", env: "SWARM_GH_CALLER"},
		{name: "another session leads", lead: "s2", reminds: true},
		{name: "no lead file", reminds: true},
		{name: "the checkout the tests run from", lead: "s1", env: "SWARM_FORBID_PROJECT", reminds: true},
	} {
		for event := range promptLogEvents {
			t.Run(c.name+", "+event, func(t *testing.T) {
				proj := promptLogProject(t)
				if c.env != "" {
					t.Setenv(c.env, proj)
				}
				if err := os.Remove(leadfile.Path(proj)); err != nil {
					t.Fatal(err)
				}
				if c.lead != "" {
					leadStopWrite(t, leadfile.Path(proj), hookLeadClaim(c.lead, 0, "-"))
				}
				promptLogRun(t, proj, event, promptLogID, c.reminds)
				promptLogWant(t, proj, "")
			})
		}
	}
}

// If a line that cannot be written (events.tsv is a folder here) stops the prompt, prints, or costs the
// lead its reminder, this goes red.
func TestPromptLogCannotWrite(t *testing.T) {
	for event := range promptLogEvents {
		t.Run(event, func(t *testing.T) {
			proj := promptLogProject(t)
			if err := os.Mkdir(proj+"/.swarm/events.tsv", 0o755); err != nil {
				t.Fatal(err)
			}
			promptLogRun(t, proj, event, promptLogID, true)
		})
	}
}
