package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Outside a herdr pane (HERDR_ENV unset), each of review-agent's three forms dies with require_herdr's
// words, its first line in the die file for main to log, and starts nothing: no program on PATH runs
// (each stub would leave a mark) and no file goes under the project's .swarm.
func TestReviewAgentOutsideHerdr(t *testing.T) {
	sha := "0123456789abcdef0123456789abcdef01234567"
	for name, args := range map[string][]string{
		"start":   {"s", "https://github.com/o/r/pull/7"},
		"next":    {reviewAgentNext, "s", "https://github.com/o/r/pull/7"},
		"recheck": {reviewAgentRecheck, "s", "https://github.com/o/r/pull/7", sha, "a.sh:1"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			bin, proj, mark := filepath.Join(root, "bin"), filepath.Join(root, "proj"), filepath.Join(root, "ran")
			for _, dir := range []string{bin, filepath.Join(proj, "docs", "stories")} {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for _, prog := range []string{"herdr", "gh", "git", "claude"} {
				stub := "#!/bin/sh\necho " + prog + " >> " + mark + "\n"
				if err := os.WriteFile(filepath.Join(bin, prog), []byte(stub), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			story := "---\nstatus: review\n---\n\n# s\n\n**Done when:**\n- s holds\n"
			if err := os.WriteFile(filepath.Join(proj, "docs", "stories", "s.md"), []byte(story), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)
			t.Setenv(agentHerdrEnv, "")
			die := filepath.Join(root, "die")
			var stdout, stderr bytes.Buffer
			c := &call{args: args, stdout: &stdout, stderr: &stderr, store: store.Files{},
				frame: frame{project: proj, board: filepath.Join(proj, "docs"), dieFile: die, env: map[string]string{}}}
			code := reviewAgentRun(c, []string{"PATH=" + bin, "HERDR_PANE_ID=w:1"})
			if code != 1 || stderr.String() != "swarm: "+reviewAgentNoHerdr+"\n" || stdout.Len() != 0 {
				t.Errorf("exit %d, stdout %q, stderr %q; want 1, nothing and require_herdr's line", code, stdout.String(), stderr.String())
			}
			if got, _ := os.ReadFile(die); string(got) != reviewAgentNoHerdr+"\n" {
				t.Errorf("the die file holds %q, want require_herdr's line", got)
			}
			if ran, err := os.ReadFile(mark); err == nil {
				t.Errorf("it started %q", ran)
			}
			if _, err := os.Stat(filepath.Join(proj, ".swarm")); err == nil {
				t.Error("it made the project's .swarm")
			}
		})
	}
}

// reviewAgentTestDiff is a git whose diff prints diff, then ends with code, or past its bound.
type reviewAgentTestDiff struct {
	iface.Repo
	code    int
	timeout bool
}

// reviewAgentTestPrefix is a wording fix of doc.md's line 3 alone, as far as a cut diff shows.
const reviewAgentTestPrefix = "diff --git a/doc.md b/doc.md\nindex 1..2 100644\n--- a/doc.md\n+++ b/doc.md\n@@ -3 +3 @@\n-line 3\n+line three\n"

func (g reviewAgentTestDiff) Run(iface.GitCall) (iface.GitResult, error) {
	return iface.GitResult{Stdout: reviewAgentTestPrefix, Code: g.code, TimedOut: g.timeout}, nil
}

// --recheck's diff passes only when git's diff ended well: one that failed or ran past its bound after
// a prefix that rewrites the named line alone is refused, as bash's pipefail refused it, since the rest
// of the diff is unseen.
func TestReviewAgentHunksNeedAWholeDiff(t *testing.T) {
	points := []string{"doc.md:3"}
	if why, ok := reviewAgentHunks(reviewAgentTestDiff{}, "wt", "old", "new", points); !ok {
		t.Fatalf("a whole diff of the named line was refused: %q", why)
	}
	for name, g := range map[string]reviewAgentTestDiff{"failed": {code: 128}, "cut": {code: -1, timeout: true}} {
		if why, ok := reviewAgentHunks(g, "wt", "old", "new", points); ok || !strings.HasPrefix(why, "could not be read: git diff ") {
			t.Errorf("a %s diff: ok %v, why %q; want a refusal that says the diff could not be read", name, ok, why)
		}
	}
}
