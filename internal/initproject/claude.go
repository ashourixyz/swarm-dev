package initproject

import (
	"errors"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/allowrule"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// claudeDone is AUTO_MODE_DONE's path in the project: the user's word that auto mode's setup ran,
// the date init --auto-mode-done wrote. v0.28.0: the 'Teach auto mode' dialog and permission prompts
// froze builder panes for hours.
const claudeDone = ".swarm/auto-mode-done"

// ClaudeSteps is init_claude: the steps in Claude Code only the user can take. When r.Allowed finds
// no rule that lets swarm.sh merge run, the step that adds allowrule.Rule to the user's settings
// (r.Files()[0]), naming each file it read, a project's by its path in the project. Until
// AutoModeSetUp, the step that runs /auto-mode-setup and the command that records it ran. It prints no
// byte of any settings file.
func ClaudeSteps(r allowrule.Reader) []string {
	var lines []string
	files := r.Files()
	if !r.Allowed() {
		read := make([]string, len(files))
		for i, f := range files {
			read[i] = strings.TrimPrefix(f, r.Project+"/")
		}
		lines = append(lines,
			"Claude Code's settings have no permissions.allow rule that lets swarm.sh merge run (read "+strings.Join(read, ", ")+").",
			"Your step: add \""+allowrule.Rule+"\" to permissions.allow in "+files[0]+". Under merge = agent, or an HLD that grants merge, Claude Code refuses every swarm.sh merge an agent runs without it, and you merge each PR by hand.")
	}
	if AutoModeSetUp(r) {
		return lines
	}
	return append(lines,
		"Auto mode has not learned your environment: "+files[0]+" has no autoMode.environment, and nobody ran swarm.sh init --auto-mode-done here.",
		"Your step: run /auto-mode-setup once in claude, so no agent's pane stops on the 'Teach auto mode' dialog. Then run swarm.sh init --auto-mode-done here, and init stops printing this step.")
}

// AutoModeSetUp is auto_mode_set_up: whether auto mode's setup has run. The user said so (a regular
// file at claudeDone), or the user's settings (r.Files()[0]) hold a non-empty autoMode.environment,
// the list /auto-mode-setup writes there. Claude Code offers the 'Teach auto mode' dialog only while
// that list, merged from the user's, flag and managed policy settings, is empty; it takes autoMode
// from no project settings file. So a user whose org sets the list in managed settings runs
// init --auto-mode-done.
//
// The file is read as the Python's json.load(...)["autoMode"]["environment"] read it, through
// pyjson: a file that cannot be read or is not JSON, a top that is not an object, an autoMode that is
// not an object (a string or a list, which raised TypeError), and an environment that is missing or
// not a list all read as not set up. It reads only that list.
func AutoModeSetUp(r allowrule.Reader) bool {
	if r.Store.IsFile(r.Project + "/" + claudeDone) {
		return true
	}
	data, err := r.Store.ReadFile(r.Files()[0])
	if err != nil {
		return false
	}
	top, err := pyjson.Decode(data)
	if err != nil {
		return false
	}
	auto, _ := claudeMember(top, "autoMode")
	env, _ := claudeMember(auto, "environment")
	list, ok := env.([]any)
	return ok && len(list) > 0
}

// claudeMember is key's value in v, when v is an object that has it.
func claudeMember(v any, key string) (any, bool) {
	obj, ok := v.(pyjson.Object)
	if !ok {
		return nil, false
	}
	return obj.Get(key)
}

// AutoModeDone is auto_mode_done, swarm.sh init --auto-mode-done: today's local date, from
// internal/clock, written to claudeDone in project, .swarm/ made first, so init stops printing that
// step. It writes nothing outside .swarm/. It returns its line, or the die text when the folder or
// the file cannot be written, and the clock's error when it cannot tell the date.
func AutoModeDone(store iface.Store, project string) (string, error) {
	today, err := clock.Today()
	if err != nil {
		return "", err
	}
	path := project + "/" + claudeDone
	if store.MkdirAll(project+"/.swarm") != nil || store.WriteFile(path, []byte(today.Format(time.DateOnly)+"\n")) != nil {
		return "", errors.New("init: cannot write " + path)
	}
	return "recorded that auto mode's setup ran, in " + claudeDone + "; init no longer prints that step", nil
}
