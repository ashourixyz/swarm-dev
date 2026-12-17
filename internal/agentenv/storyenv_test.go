package agentenv

import (
	"slices"
	"strings"
	"testing"
)

// TestReserved: each name reserved_env refused is refused, and a name beside each rule passes. If a
// list, a prefix or one of the fixed names (DYLD_* and LD_* included) drops out, a reserved name passes
// and this goes red; if a prefix widens past its _, a name beside it is refused and this goes red.
func TestReserved(t *testing.T) {
	l, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	reserved := []string{"PATH", "HOME", "CLAUDE_CONFIG_DIR", "CLAUDE_CODE_USE_BEDROCK", "SHELL", "ZDOTDIR", "GPG_TTY",
		"LC_ALL", "LC_", "SWARM_X", "XDG_CONFIG_HOME", "HERDR_PANE_ID", "HERDR_", "CLAUDECODE", "CLAUDE_CODE_X",
		"CLAUDE_CODE_", "CLAUDE_PID", "BASH_ENV", "ENV", "DYLD_INSERT_LIBRARIES", "DYLD_", "LD_PRELOAD", "LD_"}
	for _, n := range reserved {
		if !l.Reserved(n) {
			t.Errorf("Reserved(%q) = false, want true", n)
		}
	}
	free := []string{"FX_TOKEN", "AWS_BEARER_TOKEN_BEDROCK", "AWS_SECRET_ACCESS_KEY", "ANTHROPIC_FOUNDRY_API_KEY", "CODEX_SANDBOX",
		"ENVX", "BASH_ENVX", "CLAUDE", "CLAUDE_CODEX", "CLAUDE_PIDS", "CLAUDECODE_X", "HERDR", "DYLD", "LDX", "LC", "SWARM", "PATHX", "XPATH", ""}
	for _, n := range free {
		if l.Reserved(n) {
			t.Errorf("Reserved(%q) = true, want false", n)
		}
	}
}

// storyEnvTestEnv is the session's environment the StoryEnv cases run with.
var storyEnvTestEnv = []string{"PATH=/bin", "FX_A=a", "FX_B=", "CLAUDE_CODE_X=1"}

// TestStoryEnv: StoryEnv over env: values, each with what bash's story_env printed for it on main
// (2685741f), and exiting 0 only for names. A block list (Block) with no value is refused, and one beside a
// value is that value's to judge; a refusal names the first name that fails, in the list's order.
func TestStoryEnv(t *testing.T) {
	l, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	const f = "/p/docs/stories/s.md"
	notList := f + ": env: is not a one-line list; write it as env: [NAME, ...]"
	notSet := func(n, epic string) string {
		return f + ": env: " + n + " is not set here, so its builder would start without it. Export it in the session that runs swarm.sh, " +
			"then try again. A conductor has only the names its stories had when it started: if one runs this, the lead restarts it with " +
			"`swarm.sh conduct " + epic + "` so it picks the name up"
	}
	for _, c := range []struct {
		name, value string
		block       bool
		epic        string
		want, why   string
	}{
		{"none", "", false, "e", "", ""},
		{"an empty list", "[]", false, "e", "", ""},
		{"a block list", "", true, "e", "", notList},
		{"a block list under a comment", "# names", true, "e", "", notList},
		{"a list beside a block", "[FX_A]", true, "e", "FX_A", ""},
		{"a list's first line", "[FX_A,", false, "e", "", notList},
		{"a bare name", "FX_A", false, "e", "", notList},
		{"a tab before the list", "\t[FX_A]", false, "e", "", notList},
		{"a bracket inside", "[FX_A, [FX_B]]", false, "e", "", notList},
		{"quoted names", `["FX_A", 'FX_B']`, false, "e", "FX_A FX_B", ""},
		{"a comment and blanks after", "[FX_A]   # why", false, "e", "FX_A", ""},
		{"trailing whitespace of every kind", "[FX_A] \t\v\f\r", false, "e", "FX_A", ""},
		{"a tab between", "[FX_A,\tFX_B]", false, "e", "FX_A FX_B", ""},
		{"a name twice", "[FX_A, FX_A]", false, "e", "FX_A FX_A", ""},
		{"a carriage return inside", "[FX_A,\rFX_B]", false, "e", "", f + ": env: '\rFX_B' is not a variable name ([A-Z_][A-Z0-9_]*)"},
		{"a lowercase name", "[fx_a]", false, "e", "", f + ": env: 'fx_a' is not a variable name ([A-Z_][A-Z0-9_]*)"},
		{"a glob", "[FX_*]", false, "e", "", f + ": env: 'FX_*' is not a variable name ([A-Z_][A-Z0-9_]*)"},
		{"a reserved name, set here", "[FX_A, CLAUDE_CODE_X]", false, "e", "", f + ": env: CLAUDE_CODE_X is reserved: every agent gets it already, " +
			"herdr or the lead's own session sets it, or it loads code, so a story cannot name it"},
		{"a name not set, in an epic", "[FX_A, FX_GONE]", false, "e", "", notSet("FX_GONE", "e")},
		{"a name not set, on the backlog", "[FX_GONE]", false, "", "", notSet("FX_GONE", "--backlog")},
		{"a name not set before a bad one", "[FX_GONE, lower]", false, "e", "", notSet("FX_GONE", "e")},
	} {
		got, err := l.StoryEnv(Story{File: f, Value: c.value, Block: c.block, Epic: c.epic, Env: storyEnvTestEnv})
		why := ""
		if err != nil {
			why = err.Error()
		}
		if got != c.want || why != c.why {
			t.Errorf("%s (%q): got %q and %q, want %q and %q", c.name, c.value, got, why, c.want, c.why)
		}
	}
}

// agentEnvTestEnv is the session's environment the AgentEnvNames cases run with: names each flag adds,
// names that look like them and are not (an empty Foundry suffix, a model name with an _ in its middle),
// and the AWS secret neither flag adds.
var agentEnvTestEnv = []string{"PATH=/usr/bin:/bin", "HOME=/tmp", "FX_A=a", "ANTHROPIC_FOUNDRY_RESOURCE=r", "ANTHROPIC_FOUNDRY_API_KEY=k",
	"ANTHROPIC_FOUNDRY_=x", "ANTHROPIC_DEFAULT_OPUS_MODEL=o", "ANTHROPIC_DEFAULT_SONNET_MODEL=s", "ANTHROPIC_DEFAULT_X_Y_MODEL=z",
	"ANTHROPIC_DEFAULT__MODEL=z", "AWS_BEARER_TOKEN_BEDROCK=b", "AWS_SECRET_ACCESS_KEY=sec"}

// TestAgentEnvNames: AgentEnvNames over agent_env and the session's environment with Foundry on, Bedrock
// on, both and neither, each with what bash's agent_env_names printed for it on main (2685741f). A name the
// session lacks is missing, in order; a flag is on only as 1 or true; a name agent_env holds is not added
// twice. If the Bedrock token or a model pin is added with its flag off, the cases with neither go red.
func TestAgentEnvNames(t *testing.T) {
	foundry := "ANTHROPIC_DEFAULT_OPUS_MODEL ANTHROPIC_DEFAULT_SONNET_MODEL ANTHROPIC_FOUNDRY_API_KEY ANTHROPIC_FOUNDRY_RESOURCE"
	for _, c := range []struct {
		name, agentEnv string
		flags          []string
		want           string
	}{
		{"neither, the token in agent_env", "FX_A FX_GONE AWS_BEARER_TOKEN_BEDROCK FX_A", nil, "FX_A AWS_BEARER_TOKEN_BEDROCK FX_A"},
		{"neither", "FX_A", nil, "FX_A"},
		{"Bedrock at 0", "FX_A", []string{UseBedrock + "=0"}, "FX_A"},
		{"neither at yes or on", "FX_A FX_GONE AWS_BEARER_TOKEN_BEDROCK FX_A", []string{UseBedrock + "=yes", UseFoundry + "=on"}, "FX_A AWS_BEARER_TOKEN_BEDROCK FX_A"},
		{"Foundry at 1", "FX_A FX_GONE AWS_BEARER_TOKEN_BEDROCK FX_A", []string{UseFoundry + "=1"}, "FX_A AWS_BEARER_TOKEN_BEDROCK FX_A " + foundry},
		{"Foundry at true", "FX_A FX_GONE AWS_BEARER_TOKEN_BEDROCK FX_A", []string{UseFoundry + "=true"}, "FX_A AWS_BEARER_TOKEN_BEDROCK FX_A " + foundry},
		{"Foundry, the token not in agent_env", "FX_A", []string{UseFoundry + "=1"}, "FX_A " + foundry},
		{"Bedrock at 1", "FX_A FX_GONE AWS_BEARER_TOKEN_BEDROCK FX_A", []string{UseBedrock + "=1"},
			"FX_A AWS_BEARER_TOKEN_BEDROCK FX_A ANTHROPIC_DEFAULT_OPUS_MODEL ANTHROPIC_DEFAULT_SONNET_MODEL"},
		{"Bedrock at true", "FX_A FX_GONE AWS_BEARER_TOKEN_BEDROCK FX_A", []string{UseBedrock + "=true"},
			"FX_A AWS_BEARER_TOKEN_BEDROCK FX_A ANTHROPIC_DEFAULT_OPUS_MODEL ANTHROPIC_DEFAULT_SONNET_MODEL"},
		{"Bedrock, agent_env empty", "", []string{UseBedrock + "=1"},
			"ANTHROPIC_DEFAULT_OPUS_MODEL ANTHROPIC_DEFAULT_SONNET_MODEL AWS_BEARER_TOKEN_BEDROCK"},
		{"both", "FX_A FX_GONE AWS_BEARER_TOKEN_BEDROCK FX_A", []string{UseFoundry + "=1", UseBedrock + "=1"}, "FX_A AWS_BEARER_TOKEN_BEDROCK FX_A " + foundry},
	} {
		names, missing := AgentEnvNames(c.agentEnv, slices.Concat(agentEnvTestEnv, c.flags))
		wantMissing := []string{"FX_GONE"}
		if !strings.Contains(c.agentEnv, "FX_GONE") {
			wantMissing = nil
		}
		if got := strings.Join(names, " "); got != c.want || !slices.Equal(missing, wantMissing) {
			t.Errorf("%s: names %q, missing %q; want %q and %q", c.name, got, missing, c.want, wantMissing)
		}
	}
}
