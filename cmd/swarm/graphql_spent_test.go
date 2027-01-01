package main

// The whole swarm on an hour whose GraphQL budget is spent: each command as the real one, its gh calls through
// the real gh shim, over a GitHub that refuses GraphQL until a reset and answers REST.

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// graphqlSpentGh is the gh behind the shim. Until the epoch second in $R/reset it refuses, in gh's own words,
// every call but gh api's REST ones, and GraphQL's own rateLimit query, which GitHub answers when it is spent.
// Its rate_limit shows GraphQL with room, as GitHub's did on 2026-12-31. It answers the reads of o/r and its
// PRs here, with a reply's head under -i, and hands the rest to movedMergeGatesFix's gh at $R/answers.
const graphqlSpentGh = `#!/bin/bash
R='%s' inc="" q=. path="" prev=""
for a in "$@"; do
  case "$prev" in --jq|-q) q="$a" ;; esac
  case "$a" in -i) inc=1 ;; repos/*|user|rate_limit) path="$a" ;; esac
  prev="$a"
done
if (( $(date +%%s) < $(<"$R/reset") )); then
  case "$*" in
    "api graphql "*"query{rateLimit{"*) cat "$R/budget"; exit ;;
    "api graphql "*) echo "gh: API rate limit already exceeded for user ID 1." >&2; exit 1 ;;
    "api "*) ;;
    *) echo "GraphQL: API rate limit already exceeded for user ID 1." >&2; exit 1 ;;
  esac
fi
case "$path" in
  rate_limit) doc="$(<"$R/rate_limit")" ;;
  user) doc='{"login":"me"}' ;;
  repos/o/r) doc='{"full_name":"o/r","default_branch":"main","allow_squash_merge":true,"allow_merge_commit":true,"allow_rebase_merge":true}' ;;
  repos/o/r/pulls/[79]) doc="$(<"$R/pull${path##*/}")" ;;
  repos/o/r/pulls\?state=closed*head=o%%3Astory%%2Fr\&*) doc="[$(<"$R/pull5")]" ;;
  repos/o/r/pulls\?*head=*) doc='[]' ;;
  repos/o/r/pulls\?state=open*) doc="[$(<"$R/pull7"),$(<"$R/pull9")]" ;;
  repos/o/r/pulls\?*) doc="[$(<"$R/pull5")]" ;;
  *) out="$("$R/answers/gh" "$@")" || { code=$?; [[ -z "$inc" ]] || printf 'HTTP/2.0 404 Not Found\r\n\r\n'; exit "$code"; }
    [[ -z "$inc" ]] || printf 'HTTP/2.0 200 OK\r\n\r\n'
    printf '%%s\n' "$out"; exit ;;
esac
[[ -z "$inc" ]] || printf 'HTTP/2.0 200 OK\r\n\r\n'
jq -r "$q" <<< "$doc"
`

// graphqlSpentSSH is the ssh git reaches github.com by: it runs git's command on the bare repo at $R/origin.git.
const graphqlSpentSSH = `#!/bin/bash
c="${*: -1}"; exec ${c%%%% *} '%s/origin.git'
`

// graphqlSpentHerdr is a herdr with no agent, pane or workspace.
const graphqlSpentHerdr = `#!/bin/sh
case "$1 $2" in "agent list"|"pane list"|"workspace list"|"tab list") echo "{\"result\":{\"$1s\":[]}}" ;; *) exit 1 ;; esac
`

// graphqlSpentClaude is a claude with no session.
const graphqlSpentClaude = `#!/bin/sh
case "$1" in --version) echo 2.1.200 ;; agents) echo "[]" ;; esac
`

// graphqlSpentBound is far longer than a command here takes, and far shorter than the reset is ahead, so a
// command that waits for the reset is cut at it.
const graphqlSpentBound = 2 * time.Minute

// graphqlSpentFix is movedMergeGatesFix with the shim in the plugin's folder, graphqlSpentGh behind it and an
// origin on github.com.
type graphqlSpentFix struct {
	*movedMergeGatesFix
	reset time.Time
}

// graphqlSpentNew makes a project with no gh_api line whose GraphQL is spent for 20 minutes. Story s is in
// review with the green draft movedMergeGatesURL, its review passed. Story r is ready with a worktree and no
// prs: entry, and its branch merged as PR 5.
func graphqlSpentNew(t *testing.T) *graphqlSpentFix {
	t.Helper()
	f := &graphqlSpentFix{movedMergeGatesFix: movedMergeGatesNew(t)}
	shim, err := filepath.Abs("../../bin/gh-shim")
	if err != nil {
		t.Fatal(err)
	}
	for _, move := range []error{os.Symlink(shim, f.home+"/bin/gh-shim"), os.Mkdir(f.root+"/answers", 0o755), os.Rename(f.bin+"/gh", f.root+"/answers/gh")} {
		if move != nil {
			t.Fatal(move)
		}
	}
	writeExecutable(t, f.bin+"/gh", fmt.Sprintf(graphqlSpentGh, f.root))
	writeExecutable(t, f.bin+"/herdr", graphqlSpentHerdr)
	writeExecutable(t, f.bin+"/claude", graphqlSpentClaude)
	writeExecutable(t, f.bin+"/ssh", fmt.Sprintf(graphqlSpentSSH, f.root))
	f.extra = []string{"GIT_SSH_COMMAND=" + f.bin + "/ssh", "GIT_SSH_VARIANT=ssh", "SWARM_SLEEP_SCALE=1", mergeHerdrEnv + "=1", "HERDR_PANE_ID=w:me",
		leadEnvDrive + "=off", leadEnvPoll + "=1", leadEnvHeadsEvery + "=1", nextCacheEnv + "=0"}
	f.git(f.proj, "remote", "set-url", "origin", "git@github.com:o/r.git")
	f.set("draft", "true")
	f.write("proj/.swarm/reviews/s.md", "head: "+movedMergeGatesHead+"\n## Findings\nnone\n")
	f.write("proj/.swarm/lead/seen", "")
	f.write("proj/.gitignore", ".swarm/\n")
	f.story("r", "status: ready", "kind: code")
	f.git(f.proj, "add", "-A")
	f.git(f.proj, "commit", "-q", "-m", "board")
	f.git(f.proj, "push", "-q", "-u", "origin", "main")
	f.git(f.proj, "worktree", "add", "-q", "-b", "story/r", f.proj+"-wt/r")
	pull := func(n int, branch, head, state, merged string, draft bool) string {
		return fmt.Sprintf(`{"number":%d,"html_url":"https://github.com/o/r/pull/%[1]d","state":%q,"merged_at":%s,"draft":%t,"mergeable":true,"changed_files":1,"body":"","title":%q,
"head":{"ref":%[5]q,"sha":%q,"repo":{"full_name":"o/r"}},"base":{"ref":"main","repo":{"full_name":"o/r"}},"user":{"login":"me"},
"created_at":"2026-12-31T00:00:00Z","updated_at":"2026-12-31T00:00:00Z","merge_commit_sha":%[6]q}`, n, state, merged, draft, branch, head)
	}
	f.write("pull7", pull(7, "story/s", movedMergeGatesHead, "open", "null", true))
	f.write("pull5", pull(5, "story/r", f.git(f.proj, "rev-parse", "HEAD"), "closed", `"2026-12-31T00:00:00Z"`, false))
	f.write("pull9", pull(9, "fix/x", strings.Repeat("9", 40), "open", "null", false))
	f.write("rate_limit", fmt.Sprintf(`{"resources":{"core":{"limit":5000,"remaining":4730,"reset":%d},"graphql":{"limit":5000,"remaining":4900,"reset":%[1]d}}}`,
		time.Now().Add(time.Hour).Unix()))
	f.resets(time.Now().Add(20 * time.Minute))
	return f
}

// resets makes at the time GraphQL is refused until.
func (f *graphqlSpentFix) resets(at time.Time) {
	f.t.Helper()
	f.reset = at.UTC().Truncate(time.Second)
	f.write("reset", strconv.FormatInt(f.reset.Unix(), 10)+"\n")
	f.write("budget", fmt.Sprintf(`{"data":{"rateLimit":{"remaining":0,"resetAt":%q}}}`, f.reset.Format(time.RFC3339)))
}

// does runs a command of swarm.sh in the project, and gives its exit code and all it printed. One that is not
// over within graphqlSpentBound fails the test.
func (f *graphqlSpentFix) does(args ...string) (int, string) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), graphqlSpentBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], args...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = f.proj, f.environ(), childWait
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	_ = cmd.Run() // its exit code says how it ended
	if ctx.Err() != nil {
		f.t.Errorf("swarm.sh %q still ran after %s:\n%s", args, graphqlSpentBound, out.String())
	}
	return cmd.ProcessState.ExitCode(), out.String()
}

// graphqlSpentUnread are what a command says of a GitHub read that failed or was refused.
var graphqlSpentUnread = []string{"gh cannot", "cannot read", "could not read", "could not list", "unlisted: not checked", "rate limit", "HTTP 404"}

// With no gh_api line and GraphQL spent, next, status, a heads pass of wait --lead, a drive tick with its
// reconcile and wait-pr each finish long before the reset, and say what they read by REST. What has no REST
// form ends at once with the rate limited: line, and works when run again after wait-github. If the shim's REST
// form, the open-PR helper, reconcile's single reads, the rate limited: line or the quiet heads pass broke, a
// spent hour would stop the swarm again: this goes red.
func TestGraphQLSpent(t *testing.T) {
	t.Parallel()
	f := graphqlSpentNew(t)
	const unlisted = "unlisted: https://github.com/o/r/pull/9 (fix/x)"
	for _, c := range []struct {
		args []string
		code int
		says []string
	}{
		{[]string{"next"}, 0, []string{unlisted}},
		// status reads GitHub for its Stacked section alone, and no story here is stacked: TestStackedGraphQLSpent has one.
		{[]string{"status"}, 0, []string{"Waiting on you\n  nothing\n", "Next\n  resume r\n"}},
		// 1 is the exit of a wait that timed out with nothing new, as its last line says.
		{[]string{"wait", "--lead", "8"}, 1, []string{"not checked: 1 PRs' review threads, until GitHub's GraphQL budget resets at ", "timeout: nothing new in "}},
		{[]string{"_drive", driveTickArg}, 0, []string{"found: r's PR https://github.com/o/r/pull/5 merged", "merged: r, marked done"}},
		{[]string{"wait-pr", movedMergeGatesURL}, 0, []string{"head " + movedMergeGatesHead, "green:\n  test (success)"}},
	} {
		code, out := f.does(c.args...)
		if code != c.code || !time.Now().Before(f.reset) {
			t.Errorf("%q: exit %d, want %d before %s:\n%s", c.args, code, c.code, f.reset, out)
		}
		for _, s := range c.says {
			if !strings.Contains(out, s) {
				t.Errorf("%q does not say %q:\n%s", c.args, s, out)
			}
		}
		for _, s := range graphqlSpentUnread {
			if strings.Contains(out, s) {
				t.Errorf("%q says %q:\n%s", c.args, s, out)
			}
		}
	}
	stopped := [][]string{{reviewThreadsName, movedMergeGatesURL}, {"_pr-ready", "s", movedMergeGatesURL}, {"merge", movedMergeGatesURL}}
	for _, args := range stopped {
		if code, out := f.does(args...); code == 0 || !strings.HasSuffix(out, movedWaitGithubLine(f.reset)) {
			t.Errorf("%q: exit %d, want a failure that ends with the rate limited: line:\n%s", args, code, out)
		}
	}
	// The mark names the reset, never a time under 5 minutes ahead (ghrate.SpentHold). So the 20 minutes pass
	// here by moving GitHub's reset and the mark together, to a few seconds ahead.
	f.resets(time.Now().Add(6 * time.Second))
	f.write("proj/"+waitGithubFile, f.read("reset"))
	if code, out := f.does(waitGithubName); code != 0 || !strings.Contains(out, "waited until "+f.reset.Format(time.RFC3339)) || time.Now().Before(f.reset) {
		t.Errorf("wait-github: exit %d, want 0 once %s has passed:\n%s", code, f.reset, out)
	}
	for _, args := range stopped {
		if code, out := f.does(args...); code != 0 || strings.Contains(out, "rate limited:") {
			t.Errorf("%q after wait-github: exit %d, want 0:\n%s", args, code, out)
		}
	}
	if ready, merges := f.calls("pr ready "), f.calls("pr merge ", "--match-head-commit "+movedMergeGatesHead); len(ready) != 1 || len(merges) != 1 {
		t.Errorf("gh marked the PR ready by %q and merged it by %q; want one of each", ready, merges)
	}
}
