// Package framefields computes the values of the frame bin/swarm.sh hands the binary (cmd/swarm/frame.go)
// from the project, the board and the settings, by the rules of the bash that sets them today. Nothing
// runs it yet: port-frame's frame-build-wire gives its values to the frame's accessors.
package framefields

import (
	"errors"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/config"
	"github.com/redscaresu/swarm-dev/internal/startenv"
)

// FieldsIn is what the frame's values are worked out from.
type FieldsIn struct {
	Entry        string            // the entry's dispatch name: the backlog conductor's name is given only to some
	Project      string            // bash's PROJECT_DIR, a real path
	Board        string            // bash's BOARD, absolute, and a real path where the board exists
	ProjectIsGit bool              // the project has a .git (bash's PROJECT_IS_GIT)
	Config       config.Config     // the settings, as config.Parse gives them
	Env          map[string]string // the environment; a name that is set but empty is in it
}

// The environment names that override a value.
const (
	fieldsEnvHome             = "HOME"
	fieldsEnvClaudeConfigDir  = "CLAUDE_CONFIG_DIR"
	fieldsEnvClaudeProjects   = "CLAUDE_PROJECTS_DIR"
	fieldsEnvAgentShell       = "SWARM_AGENT_SHELL"
	fieldsEnvPromptTimeoutMs  = "SWARM_PROMPT_TIMEOUT_MS"
	fieldsEnvCloseIdleSeconds = "SWARM_CLOSE_IDLE_SECONDS"
	fieldsEnvCloseIdlePoll    = "SWARM_CLOSE_IDLE_POLL"
	fieldsEnvGhCache          = "SWARM_GH_CACHE"
)

const (
	fieldsPromptTimeoutMs  = "60000"        // PROMPT_TIMEOUT_MS with no override
	fieldsCloseIdleSeconds = "1200"         // CLOSE_IDLE_SECONDS with no override
	fieldsCloseIdlePoll    = "5"            // CLOSE_IDLE_POLL with no override
	fieldsFindingsLogName  = "findings.tsv" // FINDINGS_LOG_NAME
	fieldsMsPerSettleRead  = 5000           // the prompt timeout that DEFAULT_SETTLE_READS counts one read for
)

// fieldsConstants are the values nothing overrides, as bin/swarm.sh and bin/lib/*.sh hold them.
var fieldsConstants = map[string]string{
	"SWARMDEV_FINDING_REVIEWERS":      "codex fallback code-review ci conductor lead skeptic critic split-critic escaped",
	"SWARMDEV_BUILDER_ROLES":          "code code-risky code-sonnet docs chore escalate verify",
	"SWARMDEV_AGENT_KINDS":            "code docs chore",
	"SWARMDEV_NO_AGENT_STARTS":        "story escalate agent step-up _step-up restart review-agent",
	"SWARMDEV_AGENT_NAME_MAX":         "32",
	"SWARMDEV_PANES_PER_TAB":          "4",
	"SWARMDEV_HERDR_START_MS":         "60000",
	"SWARMDEV_ENV_READY_MS":           "60000",
	"SWARMDEV_SLOW_PROMPT_TIMEOUT_MS": "300000",
	"SWARMDEV_FINDING_KIND_RE":        "^[a-z0-9]+(-[a-z0-9]+)*$",
	"SWARMDEV_FINDING_KIND_MAX":       "32",
	"SWARMDEV_STARTS_PER_REVIEW":      "3",
	"SWARMDEV_CAP_ROUND":              "2",
	"SWARMDEV_MERGE_CI_SECONDS":       "1800",
	"SWARMDEV_MERGE_BASE_ROUNDS":      "3",
	"SWARMDEV_CLOSE_CMD_SECONDS":      "1200",
	"SWARMDEV_STEP_UP_PARTWAY":        "4",
	"SWARMDEV_STEP_UP_BUSY":           "5",
	"SWARMDEV_HERDR_LIST_WAIT":        "30",
}

// fieldsBacklogEntries are the entries given the backlog conductor's name (BINARY_BACKLOG_ENTRIES in
// bin/lib/binary.sh). The accessor fails for any other, so an entry that reads the name is listed there.
var fieldsBacklogEntries = []string{
	"outcomes", "dataset", "flow", "next", "_step", "_next-form", "_lead-queue", "status", "tidy", "reconcile",
	"_close-when-idle", "close", "_close-agent", "_shut-agent", "_close-pane", "_pane-closed", "_agent-fields",
	"_story-conductor", "_review-brief", "review-agent", "step-up", "_step-up",
}

// Fields is every value of the frame, keyed by its SWARMDEV_ name: the settings' values and sources too.
// A value that is empty is in the map, as an accessor fails on a missing name. SWARMDEV_BACKLOG_CONDUCTOR
// alone may be missing (fieldsBacklogEntries). It leaves out the three a caller already has:
// SWARMDEV_HOME, the plugin's folder, SWARMDEV_BIN, the binary, and SWARMDEV_DISPATCHED, which says
// swarm.sh's dispatch started the run.
//
// It fails where bash stops as it loads: with neither HOME nor CLAUDE_CONFIG_DIR, and with a prompt
// timeout that is no whole number.
func Fields(in FieldsIn) (map[string]string, error) {
	if _, ok := in.Env[fieldsEnvHome]; !ok && in.Env[fieldsEnvClaudeConfigDir] == "" {
		return nil, errors.New(fieldsEnvHome + " is not set, and neither is " + fieldsEnvClaudeConfigDir + ", so Claude Code's folder is not known")
	}
	timeout := fieldsOr(in.Env[fieldsEnvPromptTimeoutMs], fieldsPromptTimeoutMs)
	reads, err := fieldsSettleReads(timeout)
	if err != nil {
		return nil, err
	}
	out := maps.Clone(fieldsConstants)
	out["SWARMDEV_PROMPT_TIMEOUT_MS"] = timeout
	out["SWARMDEV_PROMPT_TIMEOUT_SET"] = fieldsBit(in.Env[fieldsEnvPromptTimeoutMs] != "")
	out["SWARMDEV_SETTLE_READS"] = reads
	out["SWARMDEV_AGENT_SHELL"] = fieldsOr(in.Env[fieldsEnvAgentShell], startenv.DefaultShell)
	out["SWARMDEV_CLOSE_IDLE_SECONDS"] = fieldsOr(in.Env[fieldsEnvCloseIdleSeconds], fieldsCloseIdleSeconds)
	out["SWARMDEV_CLOSE_IDLE_POLL"] = fieldsOr(in.Env[fieldsEnvCloseIdlePoll], fieldsCloseIdlePoll)
	if slices.Contains(fieldsBacklogEntries, in.Entry) {
		out["SWARMDEV_BACKLOG_CONDUCTOR"] = conductor.Name(in.Project, conductor.Backlog)
	}
	maps.Copy(out, fieldsPaths(in))
	maps.Copy(out, fieldsBoard(in))
	maps.Copy(out, fieldsSettings(in))
	return out, nil
}

// fieldsPaths are the files and folders under the project, and Claude Code's own.
func fieldsPaths(in FieldsIn) map[string]string {
	swarm := in.Project + "/.swarm"
	claude := fieldsOr(in.Env[fieldsEnvClaudeConfigDir], in.Env[fieldsEnvHome]+"/.claude")
	// An override that is set but empty turns the cache off, so it is a value here.
	ghCache, ok := in.Env[fieldsEnvGhCache]
	if !ok {
		ghCache = swarm + "/gh-cache"
	}
	return map[string]string{
		"SWARMDEV_AGENTS_LOG":      swarm + "/agents.tsv",
		"SWARMDEV_EVENTS_LOG":      swarm + "/events.tsv",
		"SWARMDEV_RETIRED_LOG":     swarm + "/retired.tsv",
		"SWARMDEV_FINDINGS_LOG":    fieldsFindingsLog(swarm, fieldsFindingsLogName),
		"SWARMDEV_SESSIONS_DIR":    swarm + "/sessions",
		"SWARMDEV_STATE_DIR":       swarm + "/state",
		"SWARMDEV_PANE_DIR":        swarm + "/panes",
		"SWARMDEV_VERSIONS_DIR":    swarm + "/versions",
		"SWARMDEV_CLOSING_DIR":     swarm + "/closing",
		"SWARMDEV_LEAD_DIR":        swarm + "/lead",
		"SWARMDEV_LEAD_MANUAL":     swarm + "/lead/manual",
		"SWARMDEV_GH_CACHE":        ghCache,
		"SWARMDEV_PROJECT_BRIEF":   in.Project + "/.claude/swarm/brief.md",
		"SWARMDEV_RESUME_DIR":      claude + "/swarm-dev/resume",
		"SWARMDEV_CLAUDE_PROJECTS": fieldsOr(in.Env[fieldsEnvClaudeProjects], claude+"/projects"),
		// Claude Code keeps this one beside ~/.claude, but inside a CLAUDE_CONFIG_DIR.
		"SWARMDEV_CLAUDE_JSON": fieldsOr(in.Env[fieldsEnvClaudeConfigDir], in.Env[fieldsEnvHome]) + "/.claude.json",
	}
}

// fieldsFindingsLog is the findings log named name in the folder swarm, empty with no name, by bash's rule.
// Fields always has the name, as every swarm.sh run does: bin/lib/reports.sh sets it with no condition.
func fieldsFindingsLog(swarm, name string) string {
	if name == "" {
		return ""
	}
	return swarm + "/" + name
}

// fieldsBoard is the project, the board and where the board sits in the project's repo. The board's paths
// are always given, and empty for a board outside the repo. bash leaves them unset where board_paths is not
// defined, which no swarm.sh run reaches: bin/swarm.sh sources bin/lib/merge.sh before its first binary_run.
// Only a test that sources bin/lib/binary.sh alone does.
func fieldsBoard(in FieldsIn) map[string]string {
	rel := ""
	if in.Board != in.Project {
		rel = strings.TrimPrefix(in.Board, in.Project+"/") + "/"
	}
	inRepo := in.ProjectIsGit && strings.HasPrefix(in.Board+"/", in.Project+"/")
	paths := ""
	if inRepo {
		paths = strings.Join([]string{rel + "stories/", rel + "epics/", rel + "hld/", rel + "Board.base",
			rel + ".obsidian/", rel + "retros/*.md"}, "\n")
	}
	return map[string]string{
		"SWARMDEV_PROJECT":       in.Project,
		"SWARMDEV_BOARD":         in.Board,
		"SWARMDEV_BOARD_REL":     rel,
		"SWARMDEV_BOARD_IN_REPO": fieldsBit(inRepo),
		"SWARMDEV_BOARD_PATHS":   paths,
	}
}

// fieldsSettings is each setting's value and source as `swarm.sh config` shows them: board_dir is the
// board, and repos_dir an absolute path, the project's parent when the setting is empty.
func fieldsSettings(in FieldsIn) map[string]string {
	out := make(map[string]string, 2*len(in.Config.Settings))
	for _, s := range in.Config.Settings {
		v := s.Value
		switch {
		case s.Name == "board_dir":
			v = in.Board
		case s.Name == "repos_dir" && v == "":
			v = filepath.Dir(in.Project)
		case s.Name == "repos_dir" && !strings.HasPrefix(v, "/"):
			v = in.Project + "/" + v
		}
		out["SWARMDEV_CFG_"+s.Name], out["SWARMDEV_SRC_"+s.Name] = v, s.Source
	}
	return out
}

// fieldsWholeRE is a whole number as bash's arithmetic reads one: decimal, 0x hex, or octal after a 0.
var fieldsWholeRE = regexp.MustCompile(`^[+-]?(0[xX][0-9a-fA-F]+|[0-9]+)$`)

// fieldsSettleReads is DEFAULT_SETTLE_READS for a prompt timeout of ms: one read for each 5 seconds, and
// at least one. bash also works out an expression such as 60*1000 or a blank here; no start could use
// either as its timeout, so both are refused.
func fieldsSettleReads(ms string) (string, error) {
	trimmed := strings.TrimSpace(ms)
	n, err := strconv.ParseInt(trimmed, 0, 64)
	if err != nil || !fieldsWholeRE.MatchString(trimmed) {
		return "", errors.New(fieldsEnvPromptTimeoutMs + " is " + strconv.Quote(ms) + ", not a whole number of milliseconds")
	}
	return strconv.FormatInt(max(n/fieldsMsPerSettleRead, 1), 10), nil
}

// fieldsOr is v, or def when v is empty, as bash's ${v:-def}.
func fieldsOr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// fieldsBit is a yes or no as bash holds it: 1 or 0.
func fieldsBit(yes bool) string {
	if yes {
		return "1"
	}
	return "0"
}
