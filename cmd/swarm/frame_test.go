package main

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// portedDir is bin/ported/ from this package's directory, where go test runs.
const portedDir = "../../bin/ported"

// recordingStore is the real store, with each path it is asked to write recorded.
type recordingStore struct {
	store.Files
	paths []string
}

func (s *recordingStore) WriteLine(path, line string) error {
	s.paths = append(s.paths, path)
	return s.Files.WriteLine(path, line)
}

func (s *recordingStore) AppendLines(path string, lines []string) error {
	s.paths = append(s.paths, path)
	return s.Files.AppendLines(path, lines)
}

// result is what one run left.
type result struct {
	code           int
	stdout, stderr string
	writes         []string
}

// runFixture runs args through the real table with environ as the frame and stdin as its input.
func runFixture(t *testing.T, environ []string, stdin string, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	st := &recordingStore{}
	c := &call{stdin: strings.NewReader(stdin), stdout: &stdout, stderr: &stderr, frame: readFrame(environ), store: st}
	code := run(entries, args, c)
	return result{code: code, stdout: stdout.String(), stderr: stderr.String(), writes: st.paths}
}

// handoff is a frame as bin/swarm.sh hands it over, with dieFile and fieldsFile as given.
func handoff(dieFile, fieldsFile string) []string {
	return []string{
		"PATH=/usr/bin",
		"SWARMDEV_HOME=/plugin", "SWARMDEV_PROJECT=/proj", "SWARMDEV_BOARD=/proj/docs",
		"SWARMDEV_BOARD_REL=docs/", "SWARMDEV_BOARD_IN_REPO=1",
		"SWARMDEV_DIE_FILE=" + dieFile, "SWARMDEV_FIELDS_FILE=" + fieldsFile,
		"SWARMDEV_CFG_merge=agent", "SWARMDEV_SRC_merge=config",
		"SWARMDEV_CFG_board_dir=/proj/docs", "SWARMDEV_SRC_board_dir=default",
		"SWARMDEV_CFG_goal=", "SWARMDEV_SRC_goal=default",
		"SWARMDEV_CFG_zz_new_key=a = b", "SWARMDEV_SRC_zz_new_key=config",
		"SWARMDEV_CLAUDE_PROJECTS=/claude/projects", "SWARMDEV_AGENTS_LOG=/proj/.swarm/agents.tsv",
		"SWARMDEV_EVENTS_LOG=/proj/.swarm/events.tsv", "SWARMDEV_SESSIONS_DIR=/proj/.swarm/sessions",
		"SWARMDEV_FINDINGS_LOG=/proj/.swarm/findings.tsv", "SWARMDEV_FINDING_REVIEWERS=codex ci lead",
		"SWARMDEV_BUILDER_ROLES=code docs verify", "SWARMDEV_AGENT_KINDS=code docs chore",
		"SWARMDEV_NO_AGENT_STARTS=story agent", "SWARMDEV_AGENT_NAME_MAX=32",
		"SWARMDEV_GH_CACHE=/proj/.swarm/gh-cache", "SWARMDEV_BACKLOG_CONDUCTOR=conduct-backlog-proj-abc123",
		"SWARMDEV_STATE_DIR=/proj/.swarm/state", "SWARMDEV_PANE_DIR=/proj/.swarm/panes",
		"SWARMDEV_LEAD_DIR=/proj/.swarm/lead", "SWARMDEV_RESUME_DIR=/claude/swarm-dev/resume",
		"SWARMDEV_VERSIONS_DIR=/proj/.swarm/versions", "SWARMDEV_RETIRED_LOG=/proj/.swarm/retired.tsv",
		"SWARMDEV_PANES_PER_TAB=4", "SWARMDEV_HERDR_START_MS=60001", "SWARMDEV_ENV_READY_MS=60002",
		"SWARMDEV_PROMPT_TIMEOUT_MS=60003", "SWARMDEV_SLOW_PROMPT_TIMEOUT_MS=300000", "SWARMDEV_SETTLE_READS=12",
		"SWARMDEV_PROMPT_TIMEOUT_SET=1", "SWARMDEV_AGENT_SHELL=/bin/zsh -f", "SWARMDEV_CLAUDE_JSON=/claude/.claude.json",
		"SWARMDEV_BOARD_PATHS=docs/stories/\ndocs/epics/\ndocs/retros/*.md",
		"SWARMDEV_FINDING_KIND_RE=^[a-z0-9]+(-[a-z0-9]+)*$", "SWARMDEV_FINDING_KIND_MAX=32",
	}
}

// reportFieldLines are the lines wrapper-fixture prints for handoff's report constants and log paths.
var reportFieldLines = []string{
	"claude_projects = /claude/projects", "agents_log = /proj/.swarm/agents.tsv",
	"events_log = /proj/.swarm/events.tsv", "sessions_dir = /proj/.swarm/sessions",
	"findings_log = /proj/.swarm/findings.tsv", "finding_reviewers = codex ci lead",
	"builder_roles = code docs verify", "agent_kinds = code docs chore",
	"no_agent_starts = story agent", "agent_name_max = 32",
	"gh_cache = /proj/.swarm/gh-cache", "backlog_conductor = conduct-backlog-proj-abc123",
}

// If the fixture drops a frame value, a setting the binary keeps no list for, an argument or stdin,
// or prints them out of order, this goes red.
func TestFixturePrintsTheFrame(t *testing.T) {
	r := runFixture(t, handoff("", ""), "one\ntwo\n", "wrapper-fixture", "x", "y z")
	want := strings.Join(slices.Concat([]string{
		"project = /proj", "board = /proj/docs", "home = /plugin",
		"board_rel = docs/", "board_in_repo = 1"},
		reportFieldLines,
		[]string{"arg = x", "arg = y z",
			"stdin = one", "stdin = two",
			"board_dir = /proj/docs    (default)",
			"goal =     (default)",
			"merge = agent    (config)",
			"zz_new_key = a = b    (config)",
		}), "\n") + "\n"
	if r.code != 0 || r.stdout != want || r.stderr != "" {
		t.Errorf("wrapper-fixture with the frame: code %d, stdout %q, stderr %q; want 0, %q, nothing", r.code, r.stdout, r.stderr, want)
	}
}

// With no project handed over, main builds the frame: the accessors read the built values, and none a
// parent run left (handoff's are all of /proj's). If a value of the parent's stays, or the gh shim's
// variables miss the built project, in the frame or for the run's children, this goes red.
func TestFixtureBuildsTheFrame(t *testing.T) {
	root := mainFixture(t)
	for _, name := range []string{"PATH", "SWARM_GH_LOG", "SWARM_GH_VIA", mainWorkflowCacheVar} {
		t.Setenv(name, os.Getenv(name)) // mainGhEnv sets them in this process: the test's end puts them back
	}
	t.Setenv("SWARM_SLEEP_SCALE", "")
	env := slices.DeleteFunc(handoff(root+"/parent-die", root+"/parent-fields"), func(kv string) bool { return strings.HasPrefix(kv, envProject+"=") })
	var stderr bytes.Buffer
	c := &call{stderr: &stderr, store: store.Files{}, frame: readFrame(append(env, "HOME="+root, "SWARM_PROJECT="+root+"/repo"))}
	if code := mainFrame(entries, []string{"wrapper-fixture"}, c); code != 0 || stderr.String() != "" {
		t.Fatalf("mainFrame = %d, stderr %q; want 0, nothing", code, stderr.String())
	}
	mainGhEnv([]string{"wrapper-fixture"}, c.frame)
	f := c.frame
	state, err := f.stateDir()
	if f.home != "/plugin" || f.project != root+"/repo" || f.board != root+"/repo/board" || state != root+"/repo/.swarm/state" || err != nil {
		t.Errorf("the built frame: home %q, project %q, board %q, state dir %q (%v); want /plugin and %s/repo's", f.home, f.project, f.board, state, err, root)
	}
	if f.dieFile != "" || f.fieldsFile != "" || f.backlogSet || f.setting("zz_new_key") != "" || f.setting("merge") != "agent" {
		t.Errorf("the built frame keeps a parent's value: die file %q, fields file %q, backlog name set %v, zz_new_key %q, merge %q",
			f.dieFile, f.fieldsFile, f.backlogSet, f.setting("zz_new_key"), f.setting("merge"))
	}
	const ghLog = "SWARM_GH_LOG"
	if want := root + "/repo/.swarm/gh-calls.tsv"; f.env[ghLog] != want || os.Getenv(ghLog) != want {
		t.Errorf("%s is %q in the frame and %q for the run's children; want %q", ghLog, f.env[ghLog], os.Getenv(ghLog), want)
	}
}

// If a failure stops writing its first line to the die file, writes the prefix there, or loses its
// code, this goes red; so does a run that writes a file when the die file is empty.
func TestFixtureFailsAsDieDoes(t *testing.T) {
	dieFile := filepath.Join(t.TempDir(), "die")
	r := runFixture(t, handoff(dieFile, ""), "", "wrapper-fixture", "--fail", "3", "--line", "L went wrong\nsecond line")
	if r.code != 3 || r.stderr != "swarm: L went wrong\nsecond line\n" {
		t.Errorf("--fail 3: code %d, stderr %q; want 3, %q", r.code, r.stderr, "swarm: L went wrong\nsecond line\n")
	}
	if got, err := os.ReadFile(dieFile); err != nil || string(got) != "L went wrong\n" {
		t.Errorf("--fail 3: the die file holds %q (%v), want %q", got, err, "L went wrong\n")
	}

	r = runFixture(t, handoff("", ""), "", "wrapper-fixture", "--fail", "3", "--line", "L")
	if r.code != 3 || r.stderr != "swarm: L\n" || len(r.writes) != 0 {
		t.Errorf("--fail 3 with no die file: code %d, stderr %q, wrote %q; want 3, %q, no file", r.code, r.stderr, r.writes, "swarm: L\n")
	}
}

// If a failure with no line prints one or writes the die file, the wrapper's 'failed (exit N)'
// outcome is lost, and this goes red.
func TestFixtureFailsWithNoLine(t *testing.T) {
	dieFile := filepath.Join(t.TempDir(), "die")
	r := runFixture(t, handoff(dieFile, ""), "", "wrapper-fixture", "--fail", "3")
	if r.code != 3 || r.stderr != "" || len(r.writes) != 0 {
		t.Errorf("--fail 3 with no line: code %d, stderr %q, wrote %q; want 3, nothing, no file", r.code, r.stderr, r.writes)
	}
}

// If the fields stop reaching the fields file in event_fields' form, this goes red.
func TestFixtureWritesFields(t *testing.T) {
	fields := filepath.Join(t.TempDir(), "fields")
	r := runFixture(t, handoff("", fields), "", "wrapper-fixture", "--field", "pr=a b\tc", "--field", "empty=")
	got, err := os.ReadFile(fields)
	if r.code != 0 || err != nil || string(got) != "pr=a_b_c\nempty=-\n" {
		t.Errorf("--field: code %d, fields file %q (%v); want 0, %q", r.code, got, err, "pr=a_b_c\nempty=-\n")
	}
}

// If a name with no entry runs anything, or says anything but the usage on stdout, this goes red.
func TestUnknownNameExits2(t *testing.T) {
	r := runFixture(t, handoff("", ""), "", "no-such-command", "x")
	if r.code != 2 || r.stdout != usageText || r.stderr != "" {
		t.Errorf("an unknown name: code %d, stdout %.80q, stderr %q; want 2, the usage, nothing", r.code, r.stdout, r.stderr)
	}
}

// markerMismatch lists each entry of table, fixtures aside, with no marker file in dir, and each
// marker with no entry. A missing dir has no markers.
func markerMismatch(table map[string]entry, dir string) ([]string, error) {
	des, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	markers := map[string]bool{}
	for _, de := range des {
		markers[de.Name()] = true
	}
	var bad []string
	for name, e := range table {
		if !e.fixture && !markers[name] {
			bad = append(bad, "the entry "+name+" has no marker "+filepath.Join(dir, name))
		}
	}
	for name := range markers {
		if _, ok := table[name]; !ok {
			bad = append(bad, "the marker "+filepath.Join(dir, name)+" names no entry of the table")
		}
	}
	slices.Sort(bad)
	return bad, nil
}

// If the table and bin/ported/ name different entries, bin/swarm.sh sends a name to a binary that
// lacks it, or keeps a ported one in bash: this goes red.
func TestTableMatchesMarkers(t *testing.T) {
	bad, err := markerMismatch(entries, portedDir)
	if err != nil || len(bad) != 0 {
		t.Errorf("the table and %s differ (%v):\n%s", portedDir, err, strings.Join(bad, "\n"))
	}
}

// If register stops refusing a name the table already holds, a second file that claims a name silently
// replaces the first file's entry: this goes red. It registers into a copy of the real table, so the
// real one stays as the inits left it.
func TestRegisterPanicsOnAHeldName(t *testing.T) {
	saved := entries
	entries = maps.Clone(saved)
	t.Cleanup(func() { entries = saved })
	const held = "_require-trusted"
	if _, ok := entries[held]; !ok {
		t.Fatalf("the table does not hold %s, so this test checks nothing", held)
	}
	defer func() {
		got, _ := recover().(string)
		if want := "swarm: two entries register the name " + held; got != want {
			t.Errorf("register of a held name panicked with %q, want %q", got, want)
		}
	}()
	register(held, entry{run: func(*call) int { return 0 }})
	t.Errorf("register of the held name %s returned, want a panic", held)
}

// If the check stops catching an entry with no marker or a marker with no entry, or counts a fixture
// or a missing directory against the table, this goes red.
func TestMarkerCheckCatchesEachSide(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "marked"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	noop := func(*call) int { return 0 }
	cases := []struct {
		name  string
		table map[string]entry
		dir   string
		want  []string
	}{
		{"matched", map[string]entry{"marked": {run: noop}, "fix": {fixture: true, run: noop}}, dir, nil},
		{"entry with no marker", map[string]entry{"marked": {run: noop}, "new": {run: noop}}, dir,
			[]string{"the entry new has no marker " + filepath.Join(dir, "new")}},
		{"marker with no entry", map[string]entry{}, dir,
			[]string{"the marker " + filepath.Join(dir, "marked") + " names no entry of the table"}},
		{"missing dir", map[string]entry{"fix": {fixture: true, run: noop}}, filepath.Join(dir, "none"), nil},
	}
	for _, tc := range cases {
		bad, err := markerMismatch(tc.table, tc.dir)
		if err != nil || !slices.Equal(bad, tc.want) {
			t.Errorf("%s: markerMismatch = %q (%v), want %q", tc.name, bad, err, tc.want)
		}
	}
}

// If readFrame ignores SWARMDEV_BOARD_REL or SWARMDEV_BOARD_IN_REPO, or reads an empty rel as unset or
// a 0 as true, this goes red.
func TestFrameReadsTheBoardFields(t *testing.T) {
	for _, tc := range []struct {
		name, rel, inRepo string
		wantRel           string
		wantIn            bool
	}{
		{"board at the root", "", "1", "", true},
		{"board in a subdirectory", "docs/", "1", "docs/", true},
		{"board outside the repo", "/elsewhere/board/", "0", "/elsewhere/board/", false},
	} {
		f := readFrame([]string{"SWARMDEV_PROJECT=/proj", "SWARMDEV_BOARD_REL=" + tc.rel, "SWARMDEV_BOARD_IN_REPO=" + tc.inRepo})
		if f.boardRel != tc.wantRel || f.boardInRepo != tc.wantIn {
			t.Errorf("%s: read rel %q and in-repo %v; want %q and %v", tc.name, f.boardRel, f.boardInRepo, tc.wantRel, tc.wantIn)
		}
	}
}

// If readFrame drops or swaps any of the report constants and log paths, reads an empty one as anything
// but empty, or the backlog accessor fails on a name binary_run set, this goes red.
func TestFrameReadsTheReportFields(t *testing.T) {
	f := readFrame(handoff("", ""))
	got := []string{f.claudeProjects, f.agentsLog, f.eventsLog, f.sessionsDir, f.findingsLog,
		f.findingReviewers, f.builderRoles, f.agentKinds, f.noAgentStarts, f.agentNameMax, f.ghCache}
	want := []string{"/claude/projects", "/proj/.swarm/agents.tsv", "/proj/.swarm/events.tsv",
		"/proj/.swarm/sessions", "/proj/.swarm/findings.tsv", "codex ci lead", "code docs verify",
		"code docs chore", "story agent", "32", "/proj/.swarm/gh-cache"}
	if !slices.Equal(got, want) {
		t.Errorf("readFrame's report fields = %q, want %q", got, want)
	}
	if name, err := f.backlogConductor(); err != nil || name != "conduct-backlog-proj-abc123" {
		t.Errorf("backlogConductor() = %q, %v; want %q, no error", name, err, "conduct-backlog-proj-abc123")
	}
	// GH_CACHE empty turns the gh cache off, so it must stay empty, as must a name bash set empty.
	f = readFrame([]string{"SWARMDEV_PROJECT=/proj", "SWARMDEV_GH_CACHE=", "SWARMDEV_BACKLOG_CONDUCTOR="})
	if name, err := f.backlogConductor(); f.ghCache != "" || err != nil || name != "" {
		t.Errorf("an empty gh cache and backlog name: read %q and %q, %v; want both empty, no error", f.ghCache, name, err)
	}
}

// If the backlog accessor stops failing when binary_run left SWARMDEV_BACKLOG_CONDUCTOR unset, an entry
// missing from BINARY_BACKLOG_ENTRIES reads an empty name and goes on: this goes red. So does a
// fixture that stops saying so.
func TestFrameBacklogConductorFailsUnset(t *testing.T) {
	env := slices.DeleteFunc(handoff("", ""), func(kv string) bool { return strings.HasPrefix(kv, frameEnvBacklogConductor+"=") })
	name, err := readFrame(env).backlogConductor()
	wantErr := "SWARMDEV_BACKLOG_CONDUCTOR is unset: bin/lib/binary.sh's binary_run sets it only for the entries BINARY_BACKLOG_ENTRIES names, so add this entry there"
	if err == nil || err.Error() != wantErr || name != "" {
		t.Errorf("backlogConductor() with the name unset = %q, %v; want nothing and %q", name, err, wantErr)
	}
	r := runFixture(t, env, "", "wrapper-fixture")
	if r.code != 0 || !slices.Contains(strings.Split(r.stdout, "\n"), "backlog_conductor unset") {
		t.Errorf("wrapper-fixture with the name unset: code %d, stdout %q; want 0 and a line %q", r.code, r.stdout, "backlog_conductor unset")
	}
}

// frameStartFieldReads are the start fields' string accessors, each with the name it reads and handoff's value.
var frameStartFieldReads = []struct {
	name string
	read func(frame) (string, error)
	want string
}{
	{frameEnvStateDir, frame.stateDir, "/proj/.swarm/state"},
	{frameEnvPaneDir, frame.paneDir, "/proj/.swarm/panes"},
	{frameEnvLeadDir, frame.leadDir, "/proj/.swarm/lead"},
	{frameEnvResumeDir, frame.resumeDir, "/claude/swarm-dev/resume"},
	{frameEnvVersionsDir, frame.versionsDir, "/proj/.swarm/versions"},
	{frameEnvRetiredLog, frame.retiredLog, "/proj/.swarm/retired.tsv"},
	{frameEnvPanesPerTab, frame.panesPerTab, "4"},
	{frameEnvHerdrStartMs, frame.herdrStartMs, "60001"},
	{frameEnvEnvReadyMs, frame.envReadyMs, "60002"},
	{frameEnvPromptTimeoutMs, frame.promptTimeoutMs, "60003"},
	{frameEnvSlowPromptTimeoutMs, frame.slowPromptTimeoutMs, "300000"},
	{frameEnvSettleReads, frame.settleReads, "12"},
	{frameEnvAgentShell, frame.agentShell, "/bin/zsh -f"},
	{frameEnvClaudeJSON, frame.claudeJSON, "/claude/.claude.json"},
}

// frameWithout is handoff with name taken out, as a run outside binary_run leaves it.
func frameWithout(name string) []string {
	return slices.DeleteFunc(handoff("", ""), func(kv string) bool { return strings.HasPrefix(kv, name+"=") })
}

// If an accessor reads another field, drops its value, or reads an empty one as unset, this goes red.
func TestFrameReadsTheStartFields(t *testing.T) {
	f := readFrame(handoff("", ""))
	for _, r := range frameStartFieldReads {
		if got, err := r.read(f); err != nil || got != r.want {
			t.Errorf("the accessor for %s = %q, %v; want %q, no error", r.name, got, err, r.want)
		}
		empty := append(frameWithout(r.name), r.name+"=")
		if got, err := r.read(readFrame(empty)); err != nil || got != "" {
			t.Errorf("the accessor for %s set empty = %q, %v; want empty, no error", r.name, got, err)
		}
	}
	for _, tc := range []struct {
		value string
		want  bool
	}{{"1", true}, {"0", false}, {"", false}} {
		env := append(frameWithout(frameEnvPromptTimeoutSet), frameEnvPromptTimeoutSet+"="+tc.value)
		if got, err := readFrame(env).promptTimeoutSet(); err != nil || got != tc.want {
			t.Errorf("promptTimeoutSet() with %q = %v, %v; want %v, no error", tc.value, got, err, tc.want)
		}
	}
}

// If any accessor stops failing on its field unset, an entry run outside binary_run reads an empty path or
// limit and goes on: this goes red.
func TestFrameStartFieldsFailUnset(t *testing.T) {
	for _, r := range frameStartFieldReads {
		got, err := r.read(readFrame(frameWithout(r.name)))
		want := r.name + " is unset: bin/lib/binary.sh's binary_run sets it on every run, so run this entry through bin/swarm.sh"
		if err == nil || err.Error() != want || got != "" {
			t.Errorf("the accessor for %s with it unset = %q, %v; want nothing and %q", r.name, got, err, want)
		}
	}
	if got, err := readFrame(frameWithout(frameEnvPromptTimeoutSet)).promptTimeoutSet(); err == nil || got {
		t.Errorf("promptTimeoutSet() with it unset = %v, %v; want false and an error", got, err)
	}
}

// If wrapper-fixture's start-fields form drops a field, prints it out of binary_run's order, or prints an
// unset one as empty, the dispatch check reads the wrong lines: this goes red.
func TestFixturePrintsTheStartFields(t *testing.T) {
	r := runFixture(t, handoff("", ""), "", "wrapper-fixture", fixtureStartForm)
	want := strings.Join([]string{
		"state_dir = /proj/.swarm/state", "pane_dir = /proj/.swarm/panes", "lead_dir = /proj/.swarm/lead",
		"resume_dir = /claude/swarm-dev/resume", "versions_dir = /proj/.swarm/versions",
		"retired_log = /proj/.swarm/retired.tsv", "panes_per_tab = 4", "herdr_start_ms = 60001",
		"env_ready_ms = 60002", "prompt_timeout_ms = 60003", "slow_prompt_timeout_ms = 300000",
		"settle_reads = 12", "prompt_timeout_set = 1", "agent_shell = /bin/zsh -f",
		"claude_json = /claude/.claude.json"}, "\n") + "\n"
	if r.code != 0 || r.stdout != want || r.stderr != "" {
		t.Errorf("wrapper-fixture %s: code %d, stdout %q, stderr %q; want 0, %q, nothing", fixtureStartForm, r.code, r.stdout, r.stderr, want)
	}
	r = runFixture(t, frameWithout(frameEnvRetiredLog), "", "wrapper-fixture", fixtureStartForm)
	if !slices.Contains(strings.Split(r.stdout, "\n"), "retired_log unset") {
		t.Errorf("wrapper-fixture %s with the retired log unset: stdout %q; want a line %q", fixtureStartForm, r.stdout, "retired_log unset")
	}
}

// If an accessor reads another field, drops a value, splits the board's paths anywhere but at a newline, or
// reads an empty field as unset, this goes red.
func TestFrameReadsTheWriterFields(t *testing.T) {
	f := readFrame(handoff("", ""))
	if got, err := f.boardPaths(); err != nil || !slices.Equal(got, []string{"docs/stories/", "docs/epics/", "docs/retros/*.md"}) {
		t.Errorf("boardPaths() = %q, %v; want the three entries, no error", got, err)
	}
	if got, err := f.findingKindRE(); err != nil || got != "^[a-z0-9]+(-[a-z0-9]+)*$" {
		t.Errorf("findingKindRE() = %q, %v; want handoff's pattern, no error", got, err)
	}
	if got, err := f.findingKindMax(); err != nil || got != "32" {
		t.Errorf("findingKindMax() = %q, %v; want 32, no error", got, err)
	}
	// A board outside the repo has no paths, which is no failure.
	if got, err := readFrame(append(frameWithout(frameEnvBoardPaths), frameEnvBoardPaths+"=")).boardPaths(); err != nil || got != nil {
		t.Errorf("boardPaths() set empty = %q, %v; want none, no error", got, err)
	}
}

// If any writer field's accessor stops failing on its field unset, handover or log-finding run outside
// binary_run reads no board paths or no kind rule and goes on: this goes red.
func TestFrameWriterFieldsFailUnset(t *testing.T) {
	for _, tc := range []struct {
		name string
		read func(frame) (string, error)
	}{
		{frameEnvBoardPaths, func(f frame) (string, error) { p, err := f.boardPaths(); return strings.Join(p, "|"), err }},
		{frameEnvFindingKindRE, frame.findingKindRE},
		{frameEnvFindingKindMax, frame.findingKindMax},
	} {
		got, err := tc.read(readFrame(frameWithout(tc.name)))
		want := tc.name + " is unset: bin/lib/binary.sh's binary_run sets it on every run, so run this entry through bin/swarm.sh"
		if err == nil || err.Error() != want || got != "" {
			t.Errorf("the accessor for %s with it unset = %q, %v; want nothing and %q", tc.name, got, err, want)
		}
	}
}

// If wrapper-fixture's writer-fields form drops a field or prints an unset one as empty, the dispatch check
// reads the wrong lines: this goes red.
func TestFixturePrintsTheWriterFields(t *testing.T) {
	r := runFixture(t, handoff("", ""), "", "wrapper-fixture", fixtureWriterForm)
	want := "board_paths = docs/stories/|docs/epics/|docs/retros/*.md\n" +
		"finding_kind_re = ^[a-z0-9]+(-[a-z0-9]+)*$\nfinding_kind_max = 32\n"
	if r.code != 0 || r.stdout != want || r.stderr != "" {
		t.Errorf("wrapper-fixture %s: code %d, stdout %q, stderr %q; want 0, %q, nothing", fixtureWriterForm, r.code, r.stdout, r.stderr, want)
	}
	r = runFixture(t, frameWithout(frameEnvBoardPaths), "", "wrapper-fixture", fixtureWriterForm)
	if !slices.Contains(strings.Split(r.stdout, "\n"), "board_paths unset") {
		t.Errorf("wrapper-fixture %s with the board's paths unset: stdout %q; want a line %q", fixtureWriterForm, r.stdout, "board_paths unset")
	}
}

// frameStoryHandoff is handoff with the story fields, as binary_run hands them over, and name taken out
// when it is not empty.
func frameStoryHandoff(name string) []string {
	env := append(handoff("", ""), frameEnvProjectBrief+"=/proj/.claude/swarm/brief.md",
		frameEnvStartsPerReview+"=3", frameEnvCapRound+"=2")
	return slices.DeleteFunc(env, func(kv string) bool { return name != "" && strings.HasPrefix(kv, name+"=") })
}

// frameStoryWholeReads are the story fields' whole-number accessors, each with the name it reads and
// frameStoryHandoff's value.
var frameStoryWholeReads = []struct {
	name string
	read func(frame) (int, error)
	want int
}{
	{frameEnvStartsPerReview, frame.startsPerReview, 3},
	{frameEnvCapRound, frame.capRound, 2},
}

// If an accessor reads another field, drops its value, or reads an empty brief path as unset, this goes red.
func TestFrameReadsTheStoryFields(t *testing.T) {
	f := readFrame(frameStoryHandoff(""))
	if got, err := f.projectBrief(); err != nil || got != "/proj/.claude/swarm/brief.md" {
		t.Errorf("projectBrief() = %q, %v; want the brief's path, no error", got, err)
	}
	empty := append(frameStoryHandoff(frameEnvProjectBrief), frameEnvProjectBrief+"=")
	if got, err := readFrame(empty).projectBrief(); err != nil || got != "" {
		t.Errorf("projectBrief() set empty = %q, %v; want empty, no error", got, err)
	}
	for _, r := range frameStoryWholeReads {
		if got, err := r.read(f); err != nil || got != r.want {
			t.Errorf("the accessor for %s = %d, %v; want %d, no error", r.name, got, err, r.want)
		}
		zero := append(frameStoryHandoff(r.name), r.name+"=0")
		if got, err := r.read(readFrame(zero)); err != nil || got != 0 {
			t.Errorf("the accessor for %s set to 0 = %d, %v; want 0, no error", r.name, got, err)
		}
	}
}

// If any story field's accessor stops failing on its field unset, or a number's on a value that is no whole
// number, an entry run outside binary_run, or handed a bad value, reads an empty path or a 0 and goes on:
// this goes red.
func TestFrameStoryFieldsFail(t *testing.T) {
	unset := func(name string) string {
		return name + " is unset: bin/lib/binary.sh's binary_run sets it on every run, so run this entry through bin/swarm.sh"
	}
	if got, err := readFrame(frameStoryHandoff(frameEnvProjectBrief)).projectBrief(); err == nil || err.Error() != unset(frameEnvProjectBrief) || got != "" {
		t.Errorf("projectBrief() with it unset = %q, %v; want nothing and %q", got, err, unset(frameEnvProjectBrief))
	}
	for _, r := range frameStoryWholeReads {
		if got, err := r.read(readFrame(frameStoryHandoff(r.name))); err == nil || err.Error() != unset(r.name) || got != 0 {
			t.Errorf("the accessor for %s with it unset = %d, %v; want 0 and %q", r.name, got, err, unset(r.name))
		}
		for _, v := range []string{"2x", "", "-1", "+2", " 2"} {
			env := append(frameStoryHandoff(r.name), r.name+"="+v)
			want := r.name + " is " + strconv.Quote(v) + ", not a whole number: bin/lib/binary.sh's binary_run hands it over as bash holds it"
			if got, err := r.read(readFrame(env)); err == nil || err.Error() != want || got != 0 {
				t.Errorf("the accessor for %s set to %q = %d, %v; want 0 and %q", r.name, v, got, err, want)
			}
		}
	}
}

// If wrapper-fixture's story-fields form drops a field or prints a failed one as a value, the dispatch check
// reads the wrong lines: this goes red.
func TestFixturePrintsTheStoryFields(t *testing.T) {
	r := runFixture(t, frameStoryHandoff(""), "", "wrapper-fixture", fixtureStoryForm)
	want := "project_brief = /proj/.claude/swarm/brief.md\nstarts_per_review = 3\ncap_round = 2\n"
	if r.code != 0 || r.stdout != want || r.stderr != "" {
		t.Errorf("wrapper-fixture %s: code %d, stdout %q, stderr %q; want 0, %q, nothing", fixtureStoryForm, r.code, r.stdout, r.stderr, want)
	}
	for _, tc := range []struct {
		env  []string
		line string
	}{
		{frameStoryHandoff(frameEnvProjectBrief), "project_brief unset"},
		{frameStoryHandoff(frameEnvStartsPerReview), "starts_per_review unset"},
		{append(frameStoryHandoff(frameEnvCapRound), frameEnvCapRound+"=2x"), "cap_round unset"},
	} {
		r = runFixture(t, tc.env, "", "wrapper-fixture", fixtureStoryForm)
		if !slices.Contains(strings.Split(r.stdout, "\n"), tc.line) {
			t.Errorf("wrapper-fixture %s: stdout %q; want a line %q", fixtureStoryForm, r.stdout, tc.line)
		}
	}
}

// frameCloseHandoff is handoff with the close fields, as binary_run hands them over, and name taken out
// when it is not empty.
func frameCloseHandoff(name string) []string {
	env := append(handoff("", ""), frameEnvCloseIdleSeconds+"=1200", frameEnvCloseCmdSeconds+"=1200",
		frameEnvCloseIdlePoll+"=5", frameEnvClosingDir+"=/proj/.swarm/closing",
		frameEnvStepUpPartway+"=4", frameEnvStepUpBusy+"=5")
	return slices.DeleteFunc(env, func(kv string) bool { return name != "" && strings.HasPrefix(kv, name+"=") })
}

// frameCloseWholeReads are the close fields' whole-number accessors, each with the name it reads and
// frameCloseHandoff's value.
var frameCloseWholeReads = []struct {
	name string
	read func(frame) (int, error)
	want int
}{
	{frameEnvCloseIdleSeconds, frame.closeIdleSeconds, 1200},
	{frameEnvCloseCmdSeconds, frame.closeCmdSeconds, 1200},
	{frameEnvStepUpPartway, frame.stepUpPartway, 4},
	{frameEnvStepUpBusy, frame.stepUpBusy, 5},
}

// If an accessor reads another field or drops its value, this goes red.
func TestFrameReadsTheCloseFields(t *testing.T) {
	f := readFrame(frameCloseHandoff(""))
	if got, err := f.closingDir(); err != nil || got != "/proj/.swarm/closing" {
		t.Errorf("closingDir() = %q, %v; want the closing dir, no error", got, err)
	}
	for _, r := range frameCloseWholeReads {
		if got, err := r.read(f); err != nil || got != r.want {
			t.Errorf("the accessor for %s = %d, %v; want %d, no error", r.name, got, err, r.want)
		}
	}
}

// If any close field's accessor stops failing on its field unset, or a number's on a value that is no whole
// number, an entry run outside binary_run reads an empty path or a 0 and goes on: this goes red.
func TestFrameCloseFieldsFail(t *testing.T) {
	unset := func(name string) string {
		return name + " is unset: bin/lib/binary.sh's binary_run sets it on every run, so run this entry through bin/swarm.sh"
	}
	if got, err := readFrame(frameCloseHandoff(frameEnvClosingDir)).closingDir(); err == nil || err.Error() != unset(frameEnvClosingDir) || got != "" {
		t.Errorf("closingDir() with it unset = %q, %v; want nothing and %q", got, err, unset(frameEnvClosingDir))
	}
	for _, r := range frameCloseWholeReads {
		if got, err := r.read(readFrame(frameCloseHandoff(r.name))); err == nil || err.Error() != unset(r.name) || got != 0 {
			t.Errorf("the accessor for %s with it unset = %d, %v; want 0 and %q", r.name, got, err, unset(r.name))
		}
		env := append(frameCloseHandoff(r.name), r.name+"=2x")
		if got, err := r.read(readFrame(env)); err == nil || got != 0 {
			t.Errorf("the accessor for %s set to 2x = %d, %v; want 0 and an error", r.name, got, err)
		}
	}
}

// If closeIdlePoll drops a fraction, SWARM_CLOSE_IDLE_POLL=0.2 stops the waiter or makes it poll with no
// sleep; if it takes a value bash's sleep refused, or an unset field, the waiter spins: this goes red.
func TestFrameCloseIdlePoll(t *testing.T) {
	for v, want := range map[string]time.Duration{"5": 5 * time.Second, "0.2": 200 * time.Millisecond, "0": 0} {
		f := readFrame(append(frameCloseHandoff(frameEnvCloseIdlePoll), frameEnvCloseIdlePoll+"="+v))
		if got, err := f.closeIdlePoll(); err != nil || got != want {
			t.Errorf("closeIdlePoll() of %q = %v, %v; want %v, no error", v, got, err, want)
		}
	}
	for _, v := range []string{"", "2x", "-1", "NaN", "Inf", "1e300"} {
		f := readFrame(append(frameCloseHandoff(frameEnvCloseIdlePoll), frameEnvCloseIdlePoll+"="+v))
		if got, err := f.closeIdlePoll(); err == nil || got != 0 {
			t.Errorf("closeIdlePoll() of %q = %v, %v; want 0 and an error", v, got, err)
		}
	}
	if got, err := readFrame(frameCloseHandoff(frameEnvCloseIdlePoll)).closeIdlePoll(); err == nil || got != 0 {
		t.Errorf("closeIdlePoll() with it unset = %v, %v; want 0 and an error", got, err)
	}
}

// If wrapper-fixture's close-fields form drops a field or prints a failed one as a value, the dispatch check
// reads the wrong lines: this goes red.
func TestFixturePrintsTheCloseFields(t *testing.T) {
	r := runFixture(t, frameCloseHandoff(""), "", "wrapper-fixture", fixtureCloseForm)
	want := "close_idle_seconds = 1200\nclose_cmd_seconds = 1200\nclose_idle_poll = 5\nclosing_dir = /proj/.swarm/closing\nstep_up_partway = 4\nstep_up_busy = 5\n"
	if r.code != 0 || r.stdout != want || r.stderr != "" {
		t.Errorf("wrapper-fixture %s: code %d, stdout %q, stderr %q; want 0, %q, nothing", fixtureCloseForm, r.code, r.stdout, r.stderr, want)
	}
	r = runFixture(t, frameCloseHandoff(frameEnvClosingDir), "", "wrapper-fixture", fixtureCloseForm)
	if !slices.Contains(strings.Split(r.stdout, "\n"), "closing_dir unset") {
		t.Errorf("wrapper-fixture %s: stdout %q; want a line closing_dir unset", fixtureCloseForm, r.stdout)
	}
}

// frameRestartHandoff is handoff with the restart fields, as binary_run hands them over, and name taken
// out when it is not empty.
func frameRestartHandoff(name string) []string {
	env := append(handoff("", ""), frameEnvLeadManual+"=/proj/.swarm/lead/manual", frameEnvHerdrListWait+"=30")
	return slices.DeleteFunc(env, func(kv string) bool { return name != "" && strings.HasPrefix(kv, name+"=") })
}

// The restart fields case: if either accessor reads another field, drops its value, or stops failing on
// its field unset (or herdrListWait on a value that is no whole number), an entry run outside binary_run
// reads an empty folder or a 0-second wait and goes on: this goes red.
func TestFrameRestartFields(t *testing.T) {
	f := readFrame(frameRestartHandoff(""))
	if got, err := f.leadManual(); err != nil || got != "/proj/.swarm/lead/manual" {
		t.Errorf("leadManual() = %q, %v; want the manual marks' folder, no error", got, err)
	}
	if got, err := f.herdrListWait(); err != nil || got != 30 {
		t.Errorf("herdrListWait() = %d, %v; want 30, no error", got, err)
	}
	unset := func(name string) string {
		return name + " is unset: bin/lib/binary.sh's binary_run sets it on every run, so run this entry through bin/swarm.sh"
	}
	if got, err := readFrame(frameRestartHandoff(frameEnvLeadManual)).leadManual(); err == nil || err.Error() != unset(frameEnvLeadManual) || got != "" {
		t.Errorf("leadManual() with it unset = %q, %v; want nothing and %q", got, err, unset(frameEnvLeadManual))
	}
	if got, err := readFrame(frameRestartHandoff(frameEnvHerdrListWait)).herdrListWait(); err == nil || err.Error() != unset(frameEnvHerdrListWait) || got != 0 {
		t.Errorf("herdrListWait() with it unset = %d, %v; want 0 and %q", got, err, unset(frameEnvHerdrListWait))
	}
	for _, v := range []string{"", "2x", "-1"} {
		env := append(frameRestartHandoff(frameEnvHerdrListWait), frameEnvHerdrListWait+"="+v)
		if got, err := readFrame(env).herdrListWait(); err == nil || got != 0 {
			t.Errorf("herdrListWait() of %q = %d, %v; want 0 and an error", v, got, err)
		}
	}
	r := runFixture(t, frameRestartHandoff(""), "", "wrapper-fixture", fixtureRestartForm)
	want := "lead_manual = /proj/.swarm/lead/manual\nherdr_list_wait = 30\n"
	if r.code != 0 || r.stdout != want || r.stderr != "" {
		t.Errorf("wrapper-fixture %s: code %d, stdout %q, stderr %q; want 0, %q, nothing", fixtureRestartForm, r.code, r.stdout, r.stderr, want)
	}
	r = runFixture(t, frameRestartHandoff(frameEnvLeadManual), "", "wrapper-fixture", fixtureRestartForm)
	if !slices.Contains(strings.Split(r.stdout, "\n"), "lead_manual unset") {
		t.Errorf("wrapper-fixture %s: stdout %q; want a line lead_manual unset", fixtureRestartForm, r.stdout)
	}
}

// frameMergeHandoff is handoff with the merge fields, as binary_run hands them over, and name taken out
// when it is not empty.
func frameMergeHandoff(name string) []string {
	env := append(handoff("", ""), frameEnvMergeCISeconds+"=1800", frameEnvMergeBaseRounds+"=3")
	return slices.DeleteFunc(env, func(kv string) bool { return name != "" && strings.HasPrefix(kv, name+"=") })
}

// frameMergeWholeReads are the merge fields' accessors, each with the name it reads and frameMergeHandoff's value.
var frameMergeWholeReads = []struct {
	name string
	read func(frame) (int, error)
	want int
}{
	{frameEnvMergeCISeconds, frame.mergeCISeconds, 1800},
	{frameEnvMergeBaseRounds, frame.mergeBaseRounds, 3},
}

// If a merge field's accessor reads another field or drops its value, or stops failing on its field unset or
// on a value that is no whole number, the review brief quotes a wrong or empty wait: this goes red.
func TestFrameMergeFields(t *testing.T) {
	unset := func(name string) string {
		return name + " is unset: bin/lib/binary.sh's binary_run sets it on every run, so run this entry through bin/swarm.sh"
	}
	for _, r := range frameMergeWholeReads {
		if got, err := r.read(readFrame(frameMergeHandoff(""))); err != nil || got != r.want {
			t.Errorf("the accessor for %s = %d, %v; want %d, no error", r.name, got, err, r.want)
		}
		if got, err := r.read(readFrame(frameMergeHandoff(r.name))); err == nil || err.Error() != unset(r.name) || got != 0 {
			t.Errorf("the accessor for %s with it unset = %d, %v; want 0 and %q", r.name, got, err, unset(r.name))
		}
		want := r.name + ` is "2x", not a whole number: bin/lib/binary.sh's binary_run hands it over as bash holds it`
		if got, err := r.read(readFrame(append(frameMergeHandoff(r.name), r.name+"=2x"))); err == nil || err.Error() != want || got != 0 {
			t.Errorf("the accessor for %s set to 2x = %d, %v; want 0 and %q", r.name, got, err, want)
		}
	}
}

// If wrapper-fixture's merge-fields form drops a field or prints a failed one as a value, the dispatch check
// reads the wrong lines: this goes red.
func TestFixturePrintsTheMergeFields(t *testing.T) {
	r := runFixture(t, frameMergeHandoff(""), "", "wrapper-fixture", fixtureMergeForm)
	want := "merge_ci_seconds = 1800\nmerge_base_rounds = 3\n"
	if r.code != 0 || r.stdout != want || r.stderr != "" {
		t.Errorf("wrapper-fixture %s: code %d, stdout %q, stderr %q; want 0, %q, nothing", fixtureMergeForm, r.code, r.stdout, r.stderr, want)
	}
	r = runFixture(t, frameMergeHandoff(frameEnvMergeBaseRounds), "", "wrapper-fixture", fixtureMergeForm)
	if !slices.Contains(strings.Split(r.stdout, "\n"), "merge_base_rounds unset") {
		t.Errorf("wrapper-fixture %s: stdout %q; want a line merge_base_rounds unset", fixtureMergeForm, r.stdout)
	}
}

// frameOutcomeCall is a call whose frame's die file is dieFile, over the real store.
func frameOutcomeCall(dieFile string) (*call, *bytes.Buffer, *bytes.Buffer) {
	out, errs := &bytes.Buffer{}, &bytes.Buffer{}
	return &call{stdout: out, stderr: errs, frame: frame{dieFile: dieFile}, store: store.Files{}}, out, errs
}

// If outcome drops the line from stdout, the die file or the file the caller names, prints on
// stderr, or fails the run, this goes red.
func TestOutcomeLeavesTheBareLine(t *testing.T) {
	dir := t.TempDir()
	line := "queued: review-x (busy); delivered when its turn ends, so do not tell it again"
	for name, tc := range map[string]struct{ dieFile, named string }{
		"the die file":   {dieFile: filepath.Join(dir, "die")},
		"the named file": {named: filepath.Join(dir, "named")},
	} {
		c, out, errs := frameOutcomeCall(tc.dieFile)
		if code := c.outcome(line, tc.named); code != 0 || out.String() != line+"\n" || errs.Len() != 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want 0, the line, nothing", name, code, out, errs)
		}
		for _, f := range []string{tc.dieFile, tc.named} {
			if got, err := os.ReadFile(f); f != "" && (err != nil || string(got) != line+"\n") {
				t.Errorf("%s: %s holds %q, %v; want the line", name, f, got, err)
			}
		}
	}
}

// If dieQuiet prints on stderr, or leaves another line or exit, this goes red.
func TestDieQuietWritesTheDieFileAlone(t *testing.T) {
	die := filepath.Join(t.TempDir(), "die")
	c, out, errs := frameOutcomeCall(die)
	if code := c.dieQuiet(4, "the rule's die\nmore"); code != 4 || out.Len() != 0 || errs.Len() != 0 {
		t.Errorf("exit %d, stdout %q, stderr %q; want 4 and nothing", code, out, errs)
	}
	if got, err := os.ReadFile(die); err != nil || string(got) != "the rule's die\n" {
		t.Errorf("the die file holds %q, %v", got, err)
	}
}
