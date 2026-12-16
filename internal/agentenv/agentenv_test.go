package agentenv

import (
	"os"
	"strings"
	"testing"
)

// TestLoad: the embedded lists.txt loads, and each value Load gives is its line's as written, so a
// change to the file that Load cannot read (a key missing, doubled, empty or unknown) fails here.
func TestLoad(t *testing.T) {
	l, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	raw, err := os.ReadFile("lists.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"AGENT_ENV":      strings.Join(l.AgentEnv, " "),
		"AGENT_PREFIXES": strings.Join(l.AgentPrefixes, " "),
		"AGENT_SET":      strings.Join(l.AgentSet, " "),
		"HERDR_PANE_ENV": strings.Join(l.HerdrPaneEnv, " "),
		"ZDOT_ENV":       l.ZdotEnv,
		"ZDOT_PROFILE":   l.ZdotProfile,
	}
	for _, key := range agentenvKeys {
		if line := key + "=" + want[key]; !strings.Contains("\n"+string(raw), "\n"+line+"\n") {
			t.Errorf("Load gives %s, which lists.txt has no line for", line)
		}
	}
}

// TestParseRefuses: each kind of bad file gives its own error and no lists, as bin/lib/agents.sh stops.
func TestParseRefuses(t *testing.T) {
	good := "AGENT_ENV=PATH HOME\nAGENT_PREFIXES=LC_\nAGENT_SET=SHELL\nHERDR_PANE_ENV=HERDR_PANE_ID\nZDOT_ENV=a\nZDOT_PROFILE=b\n"
	if _, err := agentenvParse("# a comment\n\n" + good); err != nil {
		t.Fatalf("a good file with a comment and a blank line: %v", err)
	}
	for _, c := range []struct{ name, text, want string }{
		{"a key missing", strings.Replace(good, "AGENT_SET=SHELL\n", "", 1), "lists.txt: AGENT_SET is missing"},
		{"a key doubled", good + "AGENT_PREFIXES=LC_ CODEX_\n", "lists.txt:7: AGENT_PREFIXES is set twice"},
		{"a key empty", strings.Replace(good, "AGENT_PREFIXES=LC_", "AGENT_PREFIXES=", 1), "lists.txt:2: AGENT_PREFIXES is empty"},
		{"a key unknown", good + "AGENT_EXTRA=X\n", "lists.txt:7: not one of AGENT_ENV AGENT_PREFIXES AGENT_SET HERDR_PANE_ENV ZDOT_ENV ZDOT_PROFILE=<value>: AGENT_EXTRA=X"},
		{"a line with no =", "AGENT_ENV\n" + good, "lists.txt:1: not one of AGENT_ENV AGENT_PREFIXES AGENT_SET HERDR_PANE_ENV ZDOT_ENV ZDOT_PROFILE=<value>: AGENT_ENV"},
		{"two keys before one =", "AGENT_ENV AGENT_PREFIXES=LC_\n" + good, "lists.txt:1: not one of AGENT_ENV AGENT_PREFIXES AGENT_SET HERDR_PANE_ENV ZDOT_ENV ZDOT_PROFILE=<value>: AGENT_ENV AGENT_PREFIXES=LC_"},
		{"a list ending in a space", strings.Replace(good, "AGENT_PREFIXES=LC_", "AGENT_PREFIXES=LC_ ", 1), "lists.txt:2: AGENT_PREFIXES is not names with one space between each: LC_ "},
		{"a list with two spaces", strings.Replace(good, "AGENT_ENV=PATH HOME", "AGENT_ENV=PATH  HOME", 1), "lists.txt:1: AGENT_ENV is not names with one space between each: PATH  HOME"},
		{"a list with a regex character", strings.Replace(good, "AGENT_PREFIXES=LC_", "AGENT_PREFIXES=LC_.*", 1), "lists.txt:2: AGENT_PREFIXES is not names with one space between each: LC_.*"},
	} {
		l, err := agentenvParse(c.text)
		if err == nil || err.Error() != c.want {
			t.Errorf("%s: error %v, want %q", c.name, err, c.want)
		}
		if l.AgentEnv != nil || l.AgentPrefixes != nil || l.ZdotEnv != "" {
			t.Errorf("%s: gave lists %+v, want none", c.name, l)
		}
	}
}
