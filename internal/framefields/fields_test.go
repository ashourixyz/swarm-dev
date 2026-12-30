package framefields

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/config"
)

// fieldsConfig is the settings text gives, read from path.
func fieldsConfig(t *testing.T, path, text, home string) config.Config {
	t.Helper()
	cfg, _, err := config.Parse(path, []byte(text), home)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// fieldsCheck fails for each name whose value in got is not want's, a missing name included.
func fieldsCheck(t *testing.T, got, want map[string]string) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if v, ok := got[name]; !ok || v != want[name] {
			t.Errorf("%s = %q (given: %t), want %q", name, v, ok, want[name])
		}
	}
}

// fieldsUnset is every value but the settings', for the project /w/proj with its board at docs/, HOME /h
// and no override. The entry is one that is not given the backlog conductor's name.
var fieldsUnset = map[string]string{
	"SWARMDEV_PROJECT": "/w/proj", "SWARMDEV_BOARD": "/w/proj/docs",
	"SWARMDEV_BOARD_REL": "docs/", "SWARMDEV_BOARD_IN_REPO": "1",
	"SWARMDEV_BOARD_PATHS":     "docs/stories/\ndocs/epics/\ndocs/hld/\ndocs/Board.base\ndocs/.obsidian/\ndocs/retros/*.md",
	"SWARMDEV_CLAUDE_PROJECTS": "/h/.claude/projects", "SWARMDEV_RESUME_DIR": "/h/.claude/swarm-dev/resume",
	"SWARMDEV_CLAUDE_JSON": "/h/.claude.json", "SWARMDEV_AGENTS_LOG": "/w/proj/.swarm/agents.tsv",
	"SWARMDEV_EVENTS_LOG": "/w/proj/.swarm/events.tsv", "SWARMDEV_SESSIONS_DIR": "/w/proj/.swarm/sessions",
	"SWARMDEV_FINDINGS_LOG": "/w/proj/.swarm/findings.tsv", "SWARMDEV_GH_CACHE": "/w/proj/.swarm/gh-cache",
	"SWARMDEV_STATE_DIR": "/w/proj/.swarm/state", "SWARMDEV_PANE_DIR": "/w/proj/.swarm/panes",
	"SWARMDEV_LEAD_DIR": "/w/proj/.swarm/lead", "SWARMDEV_LEAD_MANUAL": "/w/proj/.swarm/lead/manual",
	"SWARMDEV_VERSIONS_DIR": "/w/proj/.swarm/versions", "SWARMDEV_RETIRED_LOG": "/w/proj/.swarm/retired.tsv",
	"SWARMDEV_CLOSING_DIR": "/w/proj/.swarm/closing", "SWARMDEV_PROJECT_BRIEF": "/w/proj/.claude/swarm/brief.md",
	"SWARMDEV_FINDING_REVIEWERS": "codex fallback code-review ci conductor lead skeptic critic split-critic escaped",
	"SWARMDEV_BUILDER_ROLES":     "code code-risky code-sonnet docs chore escalate verify",
	"SWARMDEV_AGENT_KINDS":       "code docs chore",
	"SWARMDEV_NO_AGENT_STARTS":   "story escalate agent step-up _step-up restart review-agent",
	"SWARMDEV_AGENT_NAME_MAX":    "32", "SWARMDEV_PANES_PER_TAB": "4",
	"SWARMDEV_HERDR_START_MS": "60000", "SWARMDEV_ENV_READY_MS": "60000",
	"SWARMDEV_PROMPT_TIMEOUT_MS": "60000", "SWARMDEV_SLOW_PROMPT_TIMEOUT_MS": "300000",
	"SWARMDEV_SETTLE_READS": "12", "SWARMDEV_PROMPT_TIMEOUT_SET": "0", "SWARMDEV_AGENT_SHELL": "/bin/zsh -f",
	"SWARMDEV_FINDING_KIND_RE": "^[a-z0-9]+(-[a-z0-9]+)*$", "SWARMDEV_FINDING_KIND_MAX": "32",
	"SWARMDEV_STARTS_PER_REVIEW": "3", "SWARMDEV_CAP_ROUND": "2",
	"SWARMDEV_MERGE_CI_SECONDS": "1800", "SWARMDEV_MERGE_BASE_ROUNDS": "3",
	"SWARMDEV_CLOSE_IDLE_SECONDS": "1200", "SWARMDEV_CLOSE_CMD_SECONDS": "1200", "SWARMDEV_CLOSE_IDLE_POLL": "5",
	"SWARMDEV_STEP_UP_PARTWAY": "4", "SWARMDEV_STEP_UP_BUSY": "5", "SWARMDEV_HERDR_LIST_WAIT": "30",
}

func TestFields(t *testing.T) {
	base := FieldsIn{Entry: "_pane-gone", Project: "/w/proj", Board: "/w/proj/docs", ProjectIsGit: true,
		Config: fieldsConfig(t, "/w/proj/.claude/swarm/config", "merge = agent\n", "/h")}
	for _, c := range []struct {
		name string
		env  map[string]string // beside HOME=/h
		edit func(*FieldsIn)
		want map[string]string // where it differs from fieldsUnset
	}{
		{name: "no override"},
		{name: "each override empty", env: map[string]string{"CLAUDE_CONFIG_DIR": "", "CLAUDE_PROJECTS_DIR": "",
			"SWARM_AGENT_SHELL": "", "SWARM_PROMPT_TIMEOUT_MS": "", "SWARM_CLOSE_IDLE_SECONDS": "", "SWARM_CLOSE_IDLE_POLL": "",
			"SWARM_GH_CACHE": ""}, want: map[string]string{"SWARMDEV_GH_CACHE": ""}},
		{name: "SWARM_AGENT_SHELL", env: map[string]string{"SWARM_AGENT_SHELL": "/bin/sh"},
			want: map[string]string{"SWARMDEV_AGENT_SHELL": "/bin/sh"}},
		{name: "SWARM_PROMPT_TIMEOUT_MS", env: map[string]string{"SWARM_PROMPT_TIMEOUT_MS": "10000"},
			want: map[string]string{"SWARMDEV_PROMPT_TIMEOUT_MS": "10000", "SWARMDEV_PROMPT_TIMEOUT_SET": "1", "SWARMDEV_SETTLE_READS": "2"}},
		{name: "SWARM_CLOSE_IDLE_SECONDS", env: map[string]string{"SWARM_CLOSE_IDLE_SECONDS": "7"},
			want: map[string]string{"SWARMDEV_CLOSE_IDLE_SECONDS": "7"}},
		{name: "SWARM_CLOSE_IDLE_POLL", env: map[string]string{"SWARM_CLOSE_IDLE_POLL": "0.2"},
			want: map[string]string{"SWARMDEV_CLOSE_IDLE_POLL": "0.2"}},
		{name: "SWARM_GH_CACHE", env: map[string]string{"SWARM_GH_CACHE": "/cache"},
			want: map[string]string{"SWARMDEV_GH_CACHE": "/cache"}},
		{name: "CLAUDE_CONFIG_DIR", env: map[string]string{"CLAUDE_CONFIG_DIR": "/cc"},
			want: map[string]string{"SWARMDEV_CLAUDE_PROJECTS": "/cc/projects", "SWARMDEV_RESUME_DIR": "/cc/swarm-dev/resume",
				"SWARMDEV_CLAUDE_JSON": "/cc/.claude.json"}},
		{name: "CLAUDE_PROJECTS_DIR", env: map[string]string{"CLAUDE_CONFIG_DIR": "/cc", "CLAUDE_PROJECTS_DIR": "/logs"},
			want: map[string]string{"SWARMDEV_CLAUDE_PROJECTS": "/logs", "SWARMDEV_RESUME_DIR": "/cc/swarm-dev/resume",
				"SWARMDEV_CLAUDE_JSON": "/cc/.claude.json"}},
		{name: "a board at the root", edit: func(in *FieldsIn) { in.Board = in.Project },
			want: map[string]string{"SWARMDEV_BOARD": "/w/proj", "SWARMDEV_BOARD_REL": "",
				"SWARMDEV_BOARD_PATHS": "stories/\nepics/\nhld/\nBoard.base\n.obsidian/\nretros/*.md"}},
		{name: "a board beside the project, its name longer", edit: func(in *FieldsIn) { in.Board = "/w/proj-board" },
			want: map[string]string{"SWARMDEV_BOARD": "/w/proj-board", "SWARMDEV_BOARD_REL": "/w/proj-board/",
				"SWARMDEV_BOARD_IN_REPO": "0", "SWARMDEV_BOARD_PATHS": ""}},
		{name: "a project with no .git", edit: func(in *FieldsIn) { in.ProjectIsGit = false },
			want: map[string]string{"SWARMDEV_BOARD_IN_REPO": "0", "SWARMDEV_BOARD_PATHS": ""}},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := base
			in.Env = map[string]string{"HOME": "/h"}
			maps.Copy(in.Env, c.env)
			if c.edit != nil {
				c.edit(&in)
			}
			got, err := Fields(in)
			if err != nil {
				t.Fatal(err)
			}
			want := maps.Clone(fieldsUnset)
			maps.Copy(want, c.want)
			fieldsCheck(t, got, want)
			for name := range got {
				if _, ok := want[name]; !ok && !strings.HasPrefix(name, "SWARMDEV_CFG_") && !strings.HasPrefix(name, "SWARMDEV_SRC_") {
					t.Errorf("%s is given, and is not among the wanted names", name)
				}
			}
		})
	}
}

// fieldsBacklogRecorded is the entries bash gave the backlog conductor's name, recorded from its
// BINARY_BACKLOG_ENTRIES at main 602af08c5. An entry added since is in fieldsBacklogEntries alone.
const fieldsBacklogRecorded = "outcomes dataset flow next _step _next-form _lead-queue status tidy reconcile " +
	"_close-when-idle close _close-agent _shut-agent _close-pane _pane-closed _agent-fields _story-conductor " +
	"_review-brief review-agent step-up _step-up"

// TestFieldsBacklogConductor: each entry bash gave the name still gets it, and it is missing for any other.
func TestFieldsBacklogConductor(t *testing.T) {
	const name = "SWARMDEV_BACKLOG_CONDUCTOR"
	in := FieldsIn{Project: "/private/tmp/cn-rec/a/app", Board: "/private/tmp/cn-rec/a/app/docs", Env: map[string]string{"HOME": "/h"}}
	wants := map[string]string{"merge": "", "": ""}
	for _, entry := range strings.Fields(fieldsBacklogRecorded) {
		wants[entry] = "conduct-backlog-app-c4361f"
	}
	for entry, want := range wants {
		in.Entry = entry
		got, err := Fields(in)
		if err != nil {
			t.Fatal(err)
		}
		if v, ok := got[name]; v != want || ok != (want != "") {
			t.Errorf("entry %q: %s = %q (given: %t), want %q (given: %t)", entry, name, v, ok, want, want != "")
		}
	}
}

func TestFieldsFindingsLogNoName(t *testing.T) {
	if got := fieldsFindingsLog("/w/proj/.swarm", ""); got != "" {
		t.Errorf("fieldsFindingsLog with no name = %q, want it empty", got)
	}
}

func TestFieldsSettings(t *testing.T) {
	const path = "/w/proj/.claude/swarm/config"
	for _, c := range []struct{ name, text, repos, reposSrc string }{
		{"no repos_dir", "board_dir = docs/../board\nmerge = agent\n", "/w", "default"},
		{"a relative repos_dir", "board_dir = docs/../board\nmerge = agent\nrepos_dir = sub\n", "/w/proj/sub", path + ":3"},
		{"a repos_dir under home", "board_dir = docs/../board\nmerge = agent\nrepos_dir = ~/src\n", "/h/src", path + ":3"},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := fieldsConfig(t, path, c.text, "/h")
			got, err := Fields(FieldsIn{Project: "/w/proj", Board: "/w/proj/board", Config: cfg,
				Env: map[string]string{"HOME": "/h"}})
			if err != nil {
				t.Fatal(err)
			}
			fieldsCheck(t, got, map[string]string{
				"SWARMDEV_CFG_board_dir": "/w/proj/board", "SWARMDEV_SRC_board_dir": path + ":1",
				"SWARMDEV_CFG_merge": "agent", "SWARMDEV_SRC_merge": path + ":2",
				"SWARMDEV_CFG_repos_dir": c.repos, "SWARMDEV_SRC_repos_dir": c.reposSrc,
			})
			for _, key := range config.Keys() {
				if _, ok := got["SWARMDEV_CFG_"+key]; !ok {
					t.Errorf("SWARMDEV_CFG_%s is missing", key)
				}
			}
			for _, s := range cfg.Settings {
				if s.Name != "board_dir" && s.Name != "repos_dir" {
					fieldsCheck(t, got, map[string]string{"SWARMDEV_CFG_" + s.Name: s.Value, "SWARMDEV_SRC_" + s.Name: s.Source})
				}
			}
		})
	}
}

// TestFieldsSettleReads: each want is what bash's DEFAULT_SETTLE_READS gives, and "" where Fields refuses.
func TestFieldsSettleReads(t *testing.T) {
	for ms, want := range map[string]string{"60000": "12", "14999": "2", "4999": "1", "0": "1", "-7": "1", "+10000": "2",
		"60000 ": "12", "010000": "1", "0x4E20": "4", "60s": "", "abc": "", "08": "", "1_000": "", "0b1": "", "0o17": "", " ": ""} {
		got, err := fieldsSettleReads(ms)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("fieldsSettleReads(%q) = %q, %v, want %q", ms, got, err, want)
		}
	}
}

// TestFieldsStops: Fields fails for each environment bash stopped under as it loaded.
func TestFieldsStops(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"no HOME and no CLAUDE_CONFIG_DIR": {},
		"a prompt timeout of 60s":          {"HOME": "/h", "SWARM_PROMPT_TIMEOUT_MS": "60s"},
	} {
		if got, err := Fields(FieldsIn{Project: "/w/proj", Board: "/w/proj", Env: env}); err == nil {
			t.Errorf("%s: Fields gave %d values, want an error", name, len(got))
		}
	}
}
