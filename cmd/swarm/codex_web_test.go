package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The _codex-web entry prints the web search a pane codex starts with, then its start flags, one word a
// line, and says on stderr when a Bedrock provider turned search off. The rules are internal/codexstart's
// tests. If the entry read no config file, lost a flag or said nothing for Bedrock, this goes red.
func TestCodexWebEntry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("model_provider = \"amazon-bedrock\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := runFixture(t, append(handoff(), "SWARMDEV_CFG_codex_web=live"), "", "_codex-web", "cx", "high", path)
	want := strings.Join([]string{"disabled", "-c", "features.hooks=false", "-c", `model_reasoning_effort="high"`,
		"-c", "check_for_update_on_startup=false", "-c", `approval_policy="never"`, "-c", `web_search="disabled"`}, "\n") + "\n"
	why := "swarm: cx: codex starts with web search off, as its provider (amazon-bedrock) cannot run it\n"
	if got.code != 0 || got.stdout != want || got.stderr != why || len(got.writes) != 0 {
		t.Errorf("_codex-web: exit %d, stdout %q, stderr %q, writes %q; want exit 0, %q, %q and no write",
			got.code, got.stdout, got.stderr, got.writes, want, why)
	}
}
