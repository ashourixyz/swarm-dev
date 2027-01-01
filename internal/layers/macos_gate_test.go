package layers

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// macosGateOnlyBoard is the test of scope's verdict that the shards' runner and LIGHT lines share.
const macosGateOnlyBoard = "needs.scope.outputs.board_only == 'true'"

// If the shards ran on macos-15 for a merge group whatever scope said, a board-only group would wait for
// the few macOS runners; if they defaulted to board-only, a code group would skip the macOS tests.
// If macos-tests stopped failing on a skipped, failed or cancelled shard, a shard that did not pass would
// pass the queue. Any of these turns this red.
func TestMacosGateShards(t *testing.T) {
	jobs := jobsRead(t, "macos.yml")
	shard, ok := jobs["macos-shard"]
	if !ok {
		t.Fatal("macos.yml has no macos-shard job")
	}
	head := strings.Join(shard.head, "\n")
	runs := jobsHeadLine(shard, "runs-on")
	for _, want := range []string{"'macos-15'", "needs.scope.result == 'success'", macosGateOnlyBoard, "github.event_name == 'pull_request'"} {
		if !strings.Contains(runs, want) {
			t.Errorf("macos-shard runs-on %q lacks %q", runs, want)
		}
	}
	if !strings.Contains(runs, "'ubuntu-latest' || 'macos-15'") {
		t.Errorf("macos-shard runs-on %q must default to macos-15", runs)
	}
	if strings.Contains(runs, "github.event_name == 'push'") {
		t.Errorf("macos-shard runs-on %q names push: a push always runs macOS", runs)
	}
	if !strings.Contains(head, "needs: scope") || !strings.Contains(head, "if: ${{ !cancelled() }}") {
		t.Errorf("macos-shard head %q must need scope and run when it did not succeed", head)
	}
	if _, ok := jobs["scope"]; !ok {
		t.Error("macos.yml has no scope job")
	}
	for _, fault := range jobsRequiredFaults(jobs, "macos-tests") {
		t.Errorf("macos-tests %s", fault)
	}
}

// jobsHeadLine is the value of the key in a job's head, or "".
func jobsHeadLine(job jobsJob, key string) string {
	for _, line := range job.head {
		if v, ok := strings.CutPrefix(line, key+":"); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// macosGateGit runs git in dir and fails the test on an error.
func macosGateGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// macosGateSeed is the first commit's files: code, board files, a version file and a board.md beside them.
const macosGateSeed = "mkdir -p board code; echo a > code/a.go; echo a > board/a.md; echo v > plugin.json"

// macosGateVerdict runs the scope job's own script over a repo made in two commits: the first holds
// macosGateSeed, the second applies change (a shell script run in the repo). base, when set, replaces the
// first commit's sha as the base.
func macosGateVerdict(t *testing.T, change string, baseOverride *string) string {
	t.Helper()
	dir := t.TempDir()
	macosGateGit(t, dir, "init", "-q")
	sh := func(script string) {
		cmd := exec.Command("sh", "-e", "-c", script)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", script, err, out)
		}
	}
	sh(macosGateSeed)
	macosGateGit(t, dir, "add", "-A")
	macosGateGit(t, dir, "commit", "-q", "-m", "base", "--allow-empty")
	sha := macosGateGit(t, dir, "rev-parse", "HEAD")
	sh(change)
	macosGateGit(t, dir, "add", "-A")
	macosGateGit(t, dir, "commit", "-q", "-m", "head", "--allow-empty")
	base := sha
	if baseOverride != nil {
		base = *baseOverride
	}
	step := jobsRead(t, "macos.yml")["scope"].steps
	var script string
	for _, s := range step {
		if run := jobsField(s, "run"); strings.Contains(run, "board_only") {
			script = run
		}
	}
	if script == "" {
		t.Fatal("the scope job has no script that sets board_only")
	}
	out := filepath.Join(t.TempDir(), "out")
	cmd := exec.Command("bash", "-e", "-c", script)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "BASE_SHA="+base, "GITHUB_OUTPUT="+out)
	if res, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("scope script: %v\n%s", err, res)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(got))
}

// Each case runs the job's script over a real repo. Dropping --no-renames, matching `board` without its
// slash, or defaulting to board-only turns a case red.
func TestMacosGateScript(t *testing.T) {
	unknown, empty := "0123456789012345678901234567890123456789", ""
	for _, c := range []struct {
		name, change string
		base         *string
		want         string
	}{
		{"only board files", "echo b > board/a.md; echo c > board/new.md", nil, "true"},
		{"board and a Go file", "echo b > board/a.md; echo b > code/a.go", nil, "false"},
		{"a file moved from code into board", "git mv code/a.go board/a.go", nil, "false"},
		{"board.md at the top", "echo b > board.md", nil, "false"},
		{"a version bump", "echo w > plugin.json", nil, "false"},
		{"an empty diff", "true", nil, "false"},
		{"an unknown base", "echo b > board/a.md", &unknown, "false"},
		{"an empty base", "echo b > board/a.md", &empty, "false"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := macosGateVerdict(t, c.change, c.base)
			if got != "board_only="+c.want {
				t.Errorf("verdict %q; want board_only=%s", got, c.want)
			}
		})
	}
}
