package main

import (
	"io"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/hookinput"
)

// prompt_log.go logs which prompts reach the lead's hooks, for one day's test (the epic prompt-hook-day).

// promptLogFile, under the project, turns the log on while it exists. The lead writes and deletes it by hand.
const promptLogFile = "/.swarm/lead/prompt-log"

// promptLogCommand is the line's command column.
const promptLogCommand = "prompt-hook"

// promptLogPluginRoot is the plugin's folder, which Claude Code sets for a plugin's hooks. The line's
// version= comes from its plugin.json.
const promptLogPluginRoot = "CLAUDE_PLUGIN_ROOT"

// The events that are logged. Claude Code sends the second one when a typed command expands.
const (
	promptLogSubmit    = "UserPromptSubmit"
	promptLogExpansion = "UserPromptExpansion"
)

// promptLogNone stands for an id or a key that is not promptLogPlain, and for no id.
const promptLogNone = "-"

// promptLogPlain is an id or a key that may be logged as it is: short, and no text a person typed.
var promptLogPlain = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// promptLog appends `prompt-hook <event> - ok ~~ id=<prompt id> keys=<key>,... version=<v>` to project's
// events.tsv, while promptLogFile is there and the lead file names the session (hookLead.leads, as
// hookLead.project does not read that file for a session started inside the project). v is the hook's
// input. No other value of it is logged. A line that cannot be written is dropped, as the prompt goes on.
func promptLog(lead hookLead, project string, v hookinput.Values) {
	if v.HookEventName != promptLogSubmit && v.HookEventName != promptLogExpansion {
		return
	}
	if _, err := lead.store.Stat(project + promptLogFile); err != nil || !lead.leads(project) {
		return
	}
	keys := make([]string, len(v.Keys))
	for i, key := range v.Keys {
		keys[i] = promptLogWord(key)
	}
	log := events.New(lead.store, project, lead.getenv(promptLogPluginRoot), io.Discard)
	log.NoPane = true // a prompt is no work of the lead's, and readers take a line from its pane as work
	_ = log.Append(clock.Real(), promptLogCommand, v.HookEventName, "",
		"id="+promptLogWord(v.PromptID), "keys="+strings.Join(keys, ","))
}

// promptLogWord is s when it is promptLogPlain, else promptLogNone.
func promptLogWord(s string) string {
	if !promptLogPlain.MatchString(s) {
		return promptLogNone
	}
	return s
}
