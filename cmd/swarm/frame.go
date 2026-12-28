package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// bin/swarm.sh resolves the project, the board and the settings, then hands them to the binary in these
// variables, set only for the binary's run. Run with no project handed over, the binary works out the
// same values itself, under the same names (main.go's mainBuild). Each setting <key> comes as
// SWARMDEV_CFG_<key> (its value) and SWARMDEV_SRC_<key> (where the value came from). The binary keeps
// no list of the keys: it reads every SWARMDEV_CFG_ name it finds.
const (
	envHome        = "SWARMDEV_HOME"
	envProject     = "SWARMDEV_PROJECT"
	envBoard       = "SWARMDEV_BOARD"
	envBoardRel    = "SWARMDEV_BOARD_REL"
	envBoardInRepo = "SWARMDEV_BOARD_IN_REPO"
	envDieFile     = "SWARMDEV_DIE_FILE"
	envFieldsFile  = "SWARMDEV_FIELDS_FILE"
	envCfgPrefix   = "SWARMDEV_CFG_"
	envSrcPrefix   = "SWARMDEV_SRC_"
)

// The report constants and log paths bash holds, handed over in these variables so a ported report reads
// bash's one copy and derives none of them. Each is set on every run, empty values included, but the
// backlog conductor's name, which binary_run sets only for the entries bin/lib/binary.sh's
// BINARY_BACKLOG_ENTRIES names.
const (
	frameEnvClaudeProjects   = "SWARMDEV_CLAUDE_PROJECTS"   // bin/lib/agents.sh's CLAUDE_PROJECTS
	frameEnvAgentsLog        = "SWARMDEV_AGENTS_LOG"        // agents.sh's AGENTS_LOG
	frameEnvEventsLog        = "SWARMDEV_EVENTS_LOG"        // agents.sh's EVENTS_LOG
	frameEnvSessionsDir      = "SWARMDEV_SESSIONS_DIR"      // agents.sh's SESSIONS_DIR
	frameEnvFindingsLog      = "SWARMDEV_FINDINGS_LOG"      // the findings log, <project>/.swarm/<reports.sh's FINDINGS_LOG_NAME>
	frameEnvFindingReviewers = "SWARMDEV_FINDING_REVIEWERS" // reports.sh's FINDING_REVIEWERS
	frameEnvBuilderRoles     = "SWARMDEV_BUILDER_ROLES"     // bin/swarm.sh's BUILDER_ROLES
	frameEnvAgentKinds       = "SWARMDEV_AGENT_KINDS"       // bin/lib/build.sh's AGENT_KINDS
	frameEnvNoAgentStarts    = "SWARMDEV_NO_AGENT_STARTS"   // bin/lib/lifecycle.sh's NO_AGENT_STARTS
	frameEnvAgentNameMax     = "SWARMDEV_AGENT_NAME_MAX"    // swarm.sh's AGENT_NAME_MAX
	frameEnvGhCache          = "SWARMDEV_GH_CACHE"          // reports.sh's GH_CACHE: empty turns the gh cache off
	frameEnvBacklogConductor = "SWARMDEV_BACKLOG_CONDUCTOR" // build.sh's conductor_name backlog
)

// The paths and limits an agent start reads, as bash holds them, so the Go derives none of them. binary_run
// sets each on every run, empty values included; read each through its accessor, which fails when the name
// is unset, as only a run of the binary outside binary_run leaves it.
const (
	frameEnvStateDir            = "SWARMDEV_STATE_DIR"              // bin/swarm.sh's STATE_DIR
	frameEnvPaneDir             = "SWARMDEV_PANE_DIR"               // bin/lib/agents.sh's PANE_DIR
	frameEnvLeadDir             = "SWARMDEV_LEAD_DIR"               // bin/lib/lifecycle.sh's LEAD_DIR
	frameEnvResumeDir           = "SWARMDEV_RESUME_DIR"             // agents.sh's RESUME_DIR, under CLAUDE_CONFIG_DIR
	frameEnvVersionsDir         = "SWARMDEV_VERSIONS_DIR"           // agents.sh's VERSIONS_DIR
	frameEnvRetiredLog          = "SWARMDEV_RETIRED_LOG"            // agents.sh's RETIRED_LOG
	frameEnvPanesPerTab         = "SWARMDEV_PANES_PER_TAB"          // swarm.sh's PANES_PER_TAB
	frameEnvHerdrStartMs        = "SWARMDEV_HERDR_START_MS"         // agents.sh's HERDR_START_MS
	frameEnvEnvReadyMs          = "SWARMDEV_ENV_READY_MS"           // agents.sh's ENV_READY_MS
	frameEnvPromptTimeoutMs     = "SWARMDEV_PROMPT_TIMEOUT_MS"      // agents.sh's PROMPT_TIMEOUT_MS
	frameEnvSlowPromptTimeoutMs = "SWARMDEV_SLOW_PROMPT_TIMEOUT_MS" // agents.sh's SLOW_PROMPT_TIMEOUT_MS
	frameEnvSettleReads         = "SWARMDEV_SETTLE_READS"           // agents.sh's DEFAULT_SETTLE_READS, SETTLE_READS' default
	frameEnvPromptTimeoutSet    = "SWARMDEV_PROMPT_TIMEOUT_SET"     // agents.sh's PROMPT_TIMEOUT_SET: 1 or 0
	frameEnvAgentShell          = "SWARMDEV_AGENT_SHELL"            // agents.sh's AGENT_SHELL
	frameEnvClaudeJSON          = "SWARMDEV_CLAUDE_JSON"            // the .claude.json require_trusted reads
)

// What the board's writers read, as bash holds it: handover reads the board's paths, and log-finding the
// finding kind rule. binary_run sets the kind rule on every run, empty values included, and the board's
// paths wherever bash's board_paths is defined; read each through its accessor, which fails when the name
// is unset.
const (
	frameEnvBoardPaths     = "SWARMDEV_BOARD_PATHS"      // bin/lib/merge.sh's board_paths, its lines; empty for a board outside the repo
	frameEnvFindingKindRE  = "SWARMDEV_FINDING_KIND_RE"  // bin/lib/config.sh's FINDING_KIND_RE
	frameEnvFindingKindMax = "SWARMDEV_FINDING_KIND_MAX" // config.sh's FINDING_KIND_MAX
)

// What a story's start and its review brief read, as bash holds it (bin/swarm.sh and bin/lib/build.sh):
// binary_run sets each on every run, empty values included; read each
// through its accessor, which fails when the name is unset, and for the two numbers when the value is no
// whole number.
const (
	frameEnvProjectBrief    = "SWARMDEV_PROJECT_BRIEF"     // bin/swarm.sh's PROJECT_BRIEF, the path whether or not the file exists
	frameEnvStartsPerReview = "SWARMDEV_STARTS_PER_REVIEW" // bin/lib/build.sh's STARTS_PER_REVIEW
	frameEnvCapRound        = "SWARMDEV_CAP_ROUND"         // build.sh's CAP_ROUND
)

// The two merge numbers the review brief quotes (internal/brief's Handoff), as bash holds the bare constants: never
// SWARM_MERGE_CI_SECONDS, which is merge's own wait. binary_run sets each on every run, empty values
// included; read each through its accessor, which fails when the name is unset or the value is no whole number.
const (
	frameEnvMergeCISeconds  = "SWARMDEV_MERGE_CI_SECONDS"  // bin/lib/merge.sh's MERGE_CI_SECONDS
	frameEnvMergeBaseRounds = "SWARMDEV_MERGE_BASE_ROUNDS" // merge.sh's MERGE_BASE_ROUNDS
)

// What close and step-up read, as bash holds it and keeps it (the close waiter, its start and step-up's exit
// statuses): binary_run sets each on every run, empty values included; read each through its accessor, which
// fails when the name is unset, for CLOSE_IDLE_POLL when the value is no number of seconds, and for the other
// four numbers when it is no whole number.
const (
	frameEnvCloseIdleSeconds = "SWARMDEV_CLOSE_IDLE_SECONDS" // bin/lib/lifecycle.sh's CLOSE_IDLE_SECONDS, 1200 unless the user sets it
	frameEnvCloseCmdSeconds  = "SWARMDEV_CLOSE_CMD_SECONDS"  // lifecycle.sh's CLOSE_CMD_SECONDS
	frameEnvCloseIdlePoll    = "SWARMDEV_CLOSE_IDLE_POLL"    // lifecycle.sh's CLOSE_IDLE_POLL, 5 unless the user sets it
	frameEnvClosingDir       = "SWARMDEV_CLOSING_DIR"        // lifecycle.sh's CLOSING_DIR, <project>/.swarm/closing
	frameEnvStepUpPartway    = "SWARMDEV_STEP_UP_PARTWAY"    // lifecycle.sh's STEP_UP_PARTWAY
	frameEnvStepUpBusy       = "SWARMDEV_STEP_UP_BUSY"       // lifecycle.sh's STEP_UP_BUSY
)

// What restart reads, as bash holds it and keeps it (manual_mark writes the marks, and the release reads
// herdr's list within the wait): binary_run sets each on every run, empty values included; read each
// through its accessor, which fails when the name is unset, and for HERDR_LIST_WAIT when the value is no
// whole number.
const (
	frameEnvLeadManual    = "SWARMDEV_LEAD_MANUAL"     // bin/lib/lifecycle.sh's LEAD_MANUAL, <LEAD_DIR>/manual
	frameEnvHerdrListWait = "SWARMDEV_HERDR_LIST_WAIT" // bin/lib/merge.sh's HERDR_LIST_WAIT
)

// fieldSpace is what bash's [[:space:]] matches in the C locale, the whitespace event_fields turns
// into _.
const fieldSpace = " \t\n\v\f\r"

// setting is one setting the frame hands over.
type setting struct {
	key, value, source string
}

// frame is what bin/swarm.sh hands the binary, or what main.go's mainBuild built. project is empty when
// no frame was handed over and the entry needs none.
type frame struct {
	home, project, board string
	boardRel             string    // the board's path from the project root, with a trailing /; empty for a board at the root, the full path for one outside the repo
	boardInRepo          bool      // the board is inside the project's git repo (bash's BOARD_IN_REPO)
	dieFile, fieldsFile  string    // empty: the run records no outcome line or fields
	settings             []setting // sorted by key
	// The report constants and log paths, each as bash holds it. The lists are space-separated, as bash's.
	claudeProjects, agentsLog, eventsLog, sessionsDir, findingsLog string
	findingReviewers, builderRoles, agentKinds, noAgentStarts      string
	agentNameMax, ghCache                                          string
	backlog                                                        string            // read it through backlogConductor
	backlogSet                                                     bool              // binary_run set SWARMDEV_BACKLOG_CONDUCTOR, even empty
	env                                                            map[string]string // the environment with the frame's values in it, which the start fields' accessors read
}

// backlogConductor is the backlog conductor's agent name, as bash's conductor_name backlog gives it.
// Working it out starts one more binary run (_conductor backlog), so binary_run does it only for the entries
// BINARY_BACKLOG_ENTRIES in bin/lib/binary.sh names, and leaves it unset for every other entry. It
// fails when the name is unset, so an entry that reads it and is missing from that list dies at once,
// in place of reading an empty name.
func (f frame) backlogConductor() (string, error) {
	if !f.backlogSet {
		return "", errors.New(frameEnvBacklogConductor + " is unset: bin/lib/binary.sh's binary_run sets it only for the entries BINARY_BACKLOG_ENTRIES names, so add this entry there")
	}
	return f.backlog, nil
}

// frameStartField is the frame field name as binary_run set it, empty included, or an error when it is unset.
func (f frame) frameStartField(name string) (string, error) {
	v, ok := f.env[name]
	if !ok {
		return "", errors.New(name + " is unset: bin/lib/binary.sh's binary_run sets it on every run, so run this entry through bin/swarm.sh")
	}
	return v, nil
}

// Each start field's accessor: its value as bash holds it, or an error when binary_run did not set it.
func (f frame) stateDir() (string, error)        { return f.frameStartField(frameEnvStateDir) }
func (f frame) paneDir() (string, error)         { return f.frameStartField(frameEnvPaneDir) }
func (f frame) leadDir() (string, error)         { return f.frameStartField(frameEnvLeadDir) }
func (f frame) resumeDir() (string, error)       { return f.frameStartField(frameEnvResumeDir) }
func (f frame) versionsDir() (string, error)     { return f.frameStartField(frameEnvVersionsDir) }
func (f frame) retiredLog() (string, error)      { return f.frameStartField(frameEnvRetiredLog) }
func (f frame) panesPerTab() (string, error)     { return f.frameStartField(frameEnvPanesPerTab) }
func (f frame) herdrStartMs() (string, error)    { return f.frameStartField(frameEnvHerdrStartMs) }
func (f frame) envReadyMs() (string, error)      { return f.frameStartField(frameEnvEnvReadyMs) }
func (f frame) promptTimeoutMs() (string, error) { return f.frameStartField(frameEnvPromptTimeoutMs) }
func (f frame) slowPromptTimeoutMs() (string, error) {
	return f.frameStartField(frameEnvSlowPromptTimeoutMs)
}
func (f frame) settleReads() (string, error) { return f.frameStartField(frameEnvSettleReads) }
func (f frame) agentShell() (string, error)  { return f.frameStartField(frameEnvAgentShell) }
func (f frame) claudeJSON() (string, error)  { return f.frameStartField(frameEnvClaudeJSON) }

// boardPaths is board_paths' entries, one per line as bash prints them; none for a board outside the repo.
func (f frame) boardPaths() ([]string, error) {
	v, err := f.frameStartField(frameEnvBoardPaths)
	if v == "" {
		return nil, err
	}
	return strings.Split(v, "\n"), nil
}

// findingKindRE and findingKindMax are the finding kind rule: the pattern a kind matches and its most characters.
func (f frame) findingKindRE() (string, error)  { return f.frameStartField(frameEnvFindingKindRE) }
func (f frame) findingKindMax() (string, error) { return f.frameStartField(frameEnvFindingKindMax) }

// projectBrief is the project brief's path; the file may not exist, and an empty path is a value.
func (f frame) projectBrief() (string, error) { return f.frameStartField(frameEnvProjectBrief) }

// startsPerReview is how many starts review-agent's start makes of a review agent, and the story entry of a builder.
func (f frame) startsPerReview() (int, error) { return f.frameWholeField(frameEnvStartsPerReview) }

// capRound is the review round from which the round cap holds findings back.
func (f frame) capRound() (int, error) { return f.frameWholeField(frameEnvCapRound) }

// mergeCISeconds is how long merge waits for CI on a head it merged the base into, and on the base after.
func (f frame) mergeCISeconds() (int, error) { return f.frameWholeField(frameEnvMergeCISeconds) }

// mergeBaseRounds is how many rounds of merging a moved base in merge takes before it refuses.
func (f frame) mergeBaseRounds() (int, error) { return f.frameWholeField(frameEnvMergeBaseRounds) }

// closeIdleSeconds is how long the close waiter (_close-when-idle) waits for a retired review agent's turn to end.
func (f frame) closeIdleSeconds() (int, error) { return f.frameWholeField(frameEnvCloseIdleSeconds) }

// closeCmdSeconds is how long that waiter waits for the command that retired the agent to exit.
func (f frame) closeCmdSeconds() (int, error) { return f.frameWholeField(frameEnvCloseCmdSeconds) }

// closeIdlePoll is how often that waiter looks: the field's seconds, a fraction kept, as bash's sleep took them.
func (f frame) closeIdlePoll() (time.Duration, error) {
	v, err := f.frameStartField(frameEnvCloseIdlePoll)
	if err != nil {
		return 0, err
	}
	secs, err := strconv.ParseFloat(v, 64)
	// Written so a NaN, which ParseFloat takes, fails too.
	if err != nil || !(secs >= 0 && secs < math.MaxInt64/float64(time.Second)) {
		return 0, errors.New(frameEnvCloseIdlePoll + " is " + strconv.Quote(v) + ", not a number of seconds")
	}
	return time.Duration(secs * float64(time.Second)), nil
}

// closingDir holds each waiter's <name>.pid and <name>.log; an empty path is a value.
func (f frame) closingDir() (string, error) { return f.frameStartField(frameEnvClosingDir) }

// stepUpPartway is step-up's exit status when it failed after closing the builder.
func (f frame) stepUpPartway() (int, error) { return f.frameWholeField(frameEnvStepUpPartway) }

// stepUpBusy is ladder_step's status when another step-up of the story, or a restart, holds its lock.
func (f frame) stepUpBusy() (int, error) { return f.frameWholeField(frameEnvStepUpBusy) }

// leadManual holds one manual mark per builder wait --lead last read in manual mode; an empty path is a value.
func (f frame) leadManual() (string, error) { return f.frameStartField(frameEnvLeadManual) }

// herdrListWait is how many seconds a read of herdr's agent list may take by default.
func (f frame) herdrListWait() (int, error) { return f.frameWholeField(frameEnvHerdrListWait) }

// frameWholeField is the frame field name as a whole number, or an error when it is unset or no whole number.
func (f frame) frameWholeField(name string) (int, error) {
	v, err := f.frameStartField(name)
	if err != nil {
		return 0, err
	}
	n, ok := wholeNumber(v, math.MaxInt)
	if !ok {
		return 0, errors.New(name + " is " + strconv.Quote(v) + ", not a whole number: bin/lib/binary.sh's binary_run hands it over as bash holds it")
	}
	return n, nil
}

// promptTimeoutSet is whether the user set the prompt timeout's setting, not empty (prompt.Timeouts' Set).
func (f frame) promptTimeoutSet() (bool, error) {
	v, err := f.frameStartField(frameEnvPromptTimeoutSet)
	return v == "1", err
}

// readFrame reads the frame from environ, a list of name=value strings as os.Environ gives.
func readFrame(environ []string) frame {
	env := make(map[string]string, len(environ))
	for _, kv := range environ {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	return frameOf(env)
}

// frameFill is f with values, by their SWARMDEV_ names, over what the environment gave. The names values
// may leave out, the settings', the die and fields files' and the backlog conductor's, go first, so none
// a parent run left stays.
func (f frame) frameFill(values map[string]string) frame {
	env := maps.Clone(f.env)
	maps.DeleteFunc(env, func(name, _ string) bool {
		return strings.HasPrefix(name, envCfgPrefix) || strings.HasPrefix(name, envSrcPrefix) ||
			name == envDieFile || name == envFieldsFile || name == frameEnvBacklogConductor
	})
	maps.Copy(env, values)
	return frameOf(env)
}

// frameOf is the frame env holds, by name.
func frameOf(env map[string]string) frame {
	f := frame{
		home: env[envHome], project: env[envProject], board: env[envBoard],
		boardRel: env[envBoardRel], boardInRepo: env[envBoardInRepo] == "1",
		dieFile: env[envDieFile], fieldsFile: env[envFieldsFile],
		claudeProjects: env[frameEnvClaudeProjects], agentsLog: env[frameEnvAgentsLog],
		eventsLog: env[frameEnvEventsLog], sessionsDir: env[frameEnvSessionsDir],
		findingsLog: env[frameEnvFindingsLog], findingReviewers: env[frameEnvFindingReviewers],
		builderRoles: env[frameEnvBuilderRoles], agentKinds: env[frameEnvAgentKinds],
		noAgentStarts: env[frameEnvNoAgentStarts], agentNameMax: env[frameEnvAgentNameMax],
		ghCache: env[frameEnvGhCache], env: env,
	}
	f.backlog, f.backlogSet = env[frameEnvBacklogConductor]
	for k, v := range env {
		if key, ok := strings.CutPrefix(k, envCfgPrefix); ok && key != "" {
			f.settings = append(f.settings, setting{key: key, value: v, source: env[envSrcPrefix+key]})
		}
	}
	sort.Slice(f.settings, func(i, j int) bool { return f.settings[i].key < f.settings[j].key })
	return f
}

// call is one run of an entry: its arguments, its streams, the frame and the store it writes through.
type call struct {
	args           []string
	stdin          io.Reader
	stdout, stderr io.Writer
	frame          frame
	store          iface.Store
	// bridgeEnv is NAME=value pairs the bridge adds to the bash it starts, after every other variable,
	// so they reach that run alone: next hands the bash reads its report's deadline and agent list so.
	bridgeEnv []string
	// bridgeUnset is names the bridge drops from the bash it starts, as tell keeps its queued delivery's
	// variable from every start it makes (bin/lib/agents.sh's tell_agent).
	bridgeUnset []string
	// bridgeBashPath starts the bridge's bash with argv[0] its path on PATH, as bash's "${BASH}" starts a
	// swarm.sh of its own: the ladder step's _step-up (ladder_step.go) keeps the ps line ladder_step gave it.
	bridgeBashPath bool
	// ctx is the context the entry's reads run under, nil for none: status sets its signal catch's
	// (signals.go), so a TERM, HUP or INT kills each read in flight. The bridge (bridge.go) and the
	// herdr and gh reads status's wiring starts derive their own contexts from it (readCtx), and
	// Stacked's git runs under it (stacked.go).
	ctx context.Context
}

// readCtx is the call's context, or context.Background() when it has none.
func (c *call) readCtx() context.Context {
	if c.ctx == nil {
		return context.Background()
	}
	return c.ctx
}

// die stops the entry as bin/swarm.sh's die() does: msg goes on stderr after "swarm: ", and its first
// line, with no prefix, becomes the die file's only line, which main logs as the command's outcome.
// With no die file it writes no file. It returns code, the run's exit code.
func (c *call) die(code int, msg string) int {
	// The code already says the run failed; a stream or file that fails to take the line cannot change
	// it, and die() ignores both failures too.
	_, _ = fmt.Fprintln(c.stderr, "swarm: "+msg)
	return c.dieQuiet(code, msg)
}

// dieQuiet stops the entry as die does with nothing on stderr, for a die the bridged bash already
// printed there (bridgeLast's line): msg's first line becomes the die file's only line. It returns code.
func (c *call) dieQuiet(code int, msg string) int {
	if c.frame.dieFile != "" {
		first, _, _ := strings.Cut(msg, "\n")
		_ = c.store.WriteLine(c.frame.dieFile, first)
	}
	return code
}

// outcome ends the entry as bin/lib/agents.sh's tell_outcome ends a tell that sent nothing: line, bare,
// on stdout and as the die file's only line, which main logs in place of ok, and as file's only line too
// when the caller names one (a bash caller's own die file). Nothing goes on stderr. It returns 0.
func (c *call) outcome(line, file string) int {
	// As in tell_outcome, a file that cannot take the line loses it, not the tell.
	for _, f := range []string{c.frame.dieFile, file} {
		if f != "" {
			_ = c.store.WriteLine(f, line)
		}
	}
	_, _ = fmt.Fprintln(c.stdout, line)
	return 0
}

// eventFields adds key=value pairs to the fields file, which main appends to the command's events.tsv
// line, as bin/swarm.sh's event_fields does: each value's whitespace becomes _, and an empty value
// is -. With no fields file it does nothing.
func (c *call) eventFields(pairs ...string) {
	if c.frame.fieldsFile == "" {
		return
	}
	lines := make([]string, 0, len(pairs))
	for _, p := range pairs {
		k, v, _ := strings.Cut(p, "=")
		v = strings.Map(func(r rune) rune {
			if strings.ContainsRune(fieldSpace, r) {
				return '_'
			}
			return r
		}, v)
		if v == "" {
			v = "-"
		}
		lines = append(lines, k+"="+v)
	}
	// As in event_fields, a fields file that cannot be written loses the fields, not the command.
	_ = c.store.AppendLines(c.frame.fieldsFile, lines)
}

// entry is one command the binary runs.
type entry struct {
	needsFrame bool // main gives it a frame, built when none was handed over; an entry a hook calls needs none
	fixture    bool // for the tests only, so no marker under bin/ported/ names it
	timed      bool // a run that exits 0 logs its row in .swarm/run-times.tsv (main.go's mainTimed)
	run        func(c *call) int
}

// entries is the binary's table, by dispatch name. register fills it, each entry from an init in its
// own file, so a port adds a file and edits no shared line. Each entry but a fixture has a marker file
// bin/ported/<name>, which sends bin/swarm.sh's dispatch to the binary.
var entries = map[string]entry{}

// register adds e to the table as name. It panics when the table already holds name: two files that
// claim one name would leave the table to whichever init ran last, so the binary refuses to start.
func register(name string, e entry) {
	if _, held := entries[name]; held {
		panic("swarm: two entries register the name " + name)
	}
	entries[name] = e
}

func init() {
	register("wrapper-fixture", entry{needsFrame: true, fixture: true, run: wrapperFixture})
	// The reverse of the bridge: bash runs a _ entry of the binary as it runs one of its own _ arms.
	register("_wrapper-fixture", entry{needsFrame: true, fixture: true, run: wrapperFixture})
}

// fixtureBashForms are wrapper-fixture's forms still in bash: a first argument naming one hands the
// rest to that read-only _ arm of bin/swarm.sh's dispatch through the bridge, as a port hands a form it
// leaves in bash.
var fixtureBashForms = []string{"name", "board-rel"}

// fixtureStartForm is wrapper-fixture's first argument that prints the start fields alone (fixtureStartFields).
const fixtureStartForm = "start-fields"

// fixtureWriterForm is wrapper-fixture's first argument that prints the writers' fields alone (fixtureWriterFields).
const fixtureWriterForm = "writer-fields"

// fixtureStoryForm is wrapper-fixture's first argument that prints the story fields alone (fixtureStoryFields).
const fixtureStoryForm = "story-fields"

// fixtureCloseForm is wrapper-fixture's first argument that prints the close fields alone (fixtureCloseFields).
const fixtureCloseForm = "close-fields"

// fixtureRestartForm is wrapper-fixture's first argument that prints the restart fields alone (fixtureRestartFields).
const fixtureRestartForm = "restart-fields"

// fixtureMergeForm is wrapper-fixture's first argument that prints the merge fields alone (fixtureMergeFields).
const fixtureMergeForm = "merge-fields"

// wrapperFixture is the wrapper's test entry. With a first argument in fixtureBashForms it runs that
// form in bash (bridge), with fixtureStartForm it prints the start fields alone (fixtureStartFields), and
// with fixtureWriterForm the writers' fields alone (fixtureWriterFields), and with fixtureStoryForm the
// story fields alone (fixtureStoryFields), and with fixtureCloseForm the close fields alone (fixtureCloseFields),
// and with fixtureMergeForm the merge fields alone (fixtureMergeFields), and with fixtureRestartForm the
// restart fields alone (fixtureRestartFields).
// Otherwise it is the Go form: it prints the frame's project, board and home,
// the board's path in the repo and whether it is in the repo, the report constants and log paths (the
// backlog conductor's name through its accessor, or "backlog_conductor unset" when that fails), each
// argument, each line of stdin and each setting with its source, one per line in that order.
// Then, told to by its arguments, it writes fields and fails:
//
//	--field <key>=<value>   add the pair to the fields file (repeatable)
//	--fail <code>           exit with code; with --line, fail as die() does
//	--line <line>           the failure's line
func wrapperFixture(c *call) int {
	if len(c.args) > 0 && slices.Contains(fixtureBashForms, c.args[0]) {
		return c.bridge(c.args[0], c.args[1:]...)
	}
	if len(c.args) > 0 && c.args[0] == fixtureStartForm {
		return fixtureStartFields(c)
	}
	if len(c.args) > 0 && c.args[0] == fixtureWriterForm {
		return fixtureWriterFields(c)
	}
	if len(c.args) > 0 && c.args[0] == fixtureStoryForm {
		return fixtureStoryFields(c)
	}
	if len(c.args) > 0 && c.args[0] == fixtureCloseForm {
		return fixtureCloseFields(c)
	}
	if len(c.args) > 0 && c.args[0] == fixtureMergeForm {
		return fixtureMergeFields(c)
	}
	if len(c.args) > 0 && c.args[0] == fixtureRestartForm {
		return fixtureRestartFields(c)
	}
	in, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(1, "wrapper-fixture: reading stdin: "+err.Error())
	}
	f := c.frame
	out := []string{"project = " + f.project, "board = " + f.board, "home = " + f.home,
		"board_rel = " + f.boardRel, "board_in_repo = " + boolBit(f.boardInRepo),
		"claude_projects = " + f.claudeProjects, "agents_log = " + f.agentsLog, "events_log = " + f.eventsLog,
		"sessions_dir = " + f.sessionsDir, "findings_log = " + f.findingsLog,
		"finding_reviewers = " + f.findingReviewers, "builder_roles = " + f.builderRoles,
		"agent_kinds = " + f.agentKinds, "no_agent_starts = " + f.noAgentStarts,
		"agent_name_max = " + f.agentNameMax, "gh_cache = " + f.ghCache}
	if name, err := f.backlogConductor(); err != nil {
		out = append(out, "backlog_conductor unset")
	} else {
		out = append(out, "backlog_conductor = "+name)
	}
	for _, a := range c.args {
		out = append(out, "arg = "+a)
	}
	if s := strings.TrimSuffix(string(in), "\n"); len(in) > 0 {
		for _, l := range strings.Split(s, "\n") {
			out = append(out, "stdin = "+l)
		}
	}
	for _, s := range f.settings {
		out = append(out, s.key+" = "+s.value+"    ("+s.source+")")
	}
	_, _ = fmt.Fprintln(c.stdout, strings.Join(out, "\n"))
	return fixtureActs(c)
}

// fixtureStartFields prints each start field through its accessor, one `<name> = <value>` line each in
// binary_run's order, or `<name> unset` where the accessor fails; prompt_timeout_set prints as 1 or 0.
func fixtureStartFields(c *call) int {
	f := c.frame
	set, err := f.promptTimeoutSet()
	fields := []fixtureField{
		{"state_dir", f.stateDir}, {"pane_dir", f.paneDir}, {"lead_dir", f.leadDir},
		{"resume_dir", f.resumeDir}, {"versions_dir", f.versionsDir}, {"retired_log", f.retiredLog},
		{"panes_per_tab", f.panesPerTab}, {"herdr_start_ms", f.herdrStartMs}, {"env_ready_ms", f.envReadyMs},
		{"prompt_timeout_ms", f.promptTimeoutMs}, {"slow_prompt_timeout_ms", f.slowPromptTimeoutMs},
		{"settle_reads", f.settleReads},
		{"prompt_timeout_set", func() (string, error) { return boolBit(set), err }},
		{"agent_shell", f.agentShell}, {"claude_json", f.claudeJSON},
	}
	return fixturePrintFields(c, fields)
}

// fixtureWriterFields prints the writers' fields through their accessors, one `<name> = <value>` line each,
// or `<name> unset` where the accessor fails: board_paths' entries joined by |, then the kind rule.
func fixtureWriterFields(c *call) int {
	f := c.frame
	fields := []fixtureField{
		{"board_paths", func() (string, error) { p, err := f.boardPaths(); return strings.Join(p, "|"), err }},
		{"finding_kind_re", f.findingKindRE}, {"finding_kind_max", f.findingKindMax},
	}
	return fixturePrintFields(c, fields)
}

// fixtureStoryFields prints the story fields through their accessors, one `<name> = <value>` line each,
// or `<name> unset` where the accessor fails: the brief's path, then the two numbers.
func fixtureStoryFields(c *call) int {
	f := c.frame
	fields := []fixtureField{
		{"project_brief", f.projectBrief},
		{"starts_per_review", fixtureWhole(f.startsPerReview)},
		{"cap_round", fixtureWhole(f.capRound)},
	}
	return fixturePrintFields(c, fields)
}

// fixtureCloseFields prints the close fields through their accessors, one `<name> = <value>` line each,
// or `<name> unset` where the accessor fails: the three waits, the closing dir, then the two step-up statuses.
func fixtureCloseFields(c *call) int {
	f := c.frame
	fields := []fixtureField{
		{"close_idle_seconds", fixtureWhole(f.closeIdleSeconds)}, {"close_cmd_seconds", fixtureWhole(f.closeCmdSeconds)},
		{"close_idle_poll", fixtureSeconds(f.closeIdlePoll)}, {"closing_dir", f.closingDir},
		{"step_up_partway", fixtureWhole(f.stepUpPartway)}, {"step_up_busy", fixtureWhole(f.stepUpBusy)},
	}
	return fixturePrintFields(c, fields)
}

// fixtureMergeFields prints the merge fields through their accessors, one `<name> = <value>` line each,
// or `<name> unset` where the accessor fails: merge's CI wait, then its base rounds.
func fixtureMergeFields(c *call) int {
	f := c.frame
	fields := []fixtureField{
		{"merge_ci_seconds", fixtureWhole(f.mergeCISeconds)}, {"merge_base_rounds", fixtureWhole(f.mergeBaseRounds)},
	}
	return fixturePrintFields(c, fields)
}

// fixtureRestartFields prints the restart fields through their accessors, one `<name> = <value>` line each,
// or `<name> unset` where the accessor fails: the manual marks' folder, then herdr's list wait.
func fixtureRestartFields(c *call) int {
	f := c.frame
	fields := []fixtureField{{"lead_manual", f.leadManual}, {"herdr_list_wait", fixtureWhole(f.herdrListWait)}}
	return fixturePrintFields(c, fields)
}

// fixtureWhole is a whole-number accessor as a fixtureField's get, the number in decimal.
func fixtureWhole(read func() (int, error)) func() (string, error) {
	return func() (string, error) { n, err := read(); return strconv.Itoa(n), err }
}

// fixtureSeconds is a duration accessor as a fixtureField's get, in seconds with any fraction.
func fixtureSeconds(read func() (time.Duration, error)) func() (string, error) {
	return func() (string, error) {
		d, err := read()
		return strconv.FormatFloat(d.Seconds(), 'f', -1, 64), err
	}
}

// fixtureField is one field a fixture form prints: its name and its accessor.
type fixtureField struct {
	name string
	get  func() (string, error)
}

// fixturePrintFields prints each field, one `<name> = <value>` line each in order, or `<name> unset` where
// its accessor fails, and returns 0.
func fixturePrintFields(c *call, fields []fixtureField) int {
	out := make([]string, 0, len(fields))
	for _, fd := range fields {
		if v, err := fd.get(); err != nil {
			out = append(out, fd.name+" unset")
		} else {
			out = append(out, fd.name+" = "+v)
		}
	}
	_, _ = fmt.Fprintln(c.stdout, strings.Join(out, "\n"))
	return 0
}

// fixtureActs does what wrapper-fixture's arguments tell it to, and returns its exit code.
func fixtureActs(c *call) int {
	code, line := 0, ""
	for i := 0; i < len(c.args); i++ {
		flag := c.args[i]
		if flag != "--field" && flag != "--fail" && flag != "--line" {
			continue
		}
		if i+1 == len(c.args) {
			return c.die(exitUsage, "wrapper-fixture: "+flag+" takes a value")
		}
		i++
		switch v := c.args[i]; flag {
		case "--field":
			c.eventFields(v)
		case "--line":
			line = v
		case "--fail":
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 255 {
				return c.die(exitUsage, "wrapper-fixture: --fail takes an exit code from 1 to 255, not '"+v+"'")
			}
			code = n
		}
	}
	if code != 0 && line != "" {
		return c.die(code, line)
	}
	return code
}

// boolBit is 1 for true and 0 for false, the form bash hands booleans over in.
func boolBit(b bool) string {
	if b {
		return "1"
	}
	return "0"
}
