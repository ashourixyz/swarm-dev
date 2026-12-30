package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// The heads of the watch's PR and of its base.
const (
	watchBaseGreenPR   = "1234567890abcdef1234567890abcdef12345678"
	watchBaseGreenMain = "dddddddddddddddddddddddddddddddddddddddd"
)

// watchBaseGreenGh is gh over o/svc, each call logged to gh.log: story y's PR #2 by REST alone, and main's
// head, whose one check, lint, which main requires, fails while a file red is beside the stub.
const watchBaseGreenGh = `#!/bin/sh
echo "$*" >> "$WATCH_TEST_ROOT/gh.log"
sha=` + watchBaseGreenMain + `
c=success; [ ! -e "$WATCH_TEST_ROOT/red" ] || c=failure
case "$*" in
  "repo view"*) echo o/svc ;;
  "api graphql"*) echo "stub gh: GraphQL is off" >&2; exit 1 ;;
  "api --paginate repos/o/svc/pulls"*) echo "2 ` + watchBaseGreenPR + ` story/y 1" ;;
  "api --jq .sha repos/o/svc/commits/main") echo "$sha" ;;
  *"commits/$sha/check-runs"*) echo '{"total_count":1,"check_runs":[{"id":1,"name":"lint","status":"completed","conclusion":"'"$c"'","started_at":"2026-12-30T09:00:00Z","completed_at":"2026-12-30T09:01:00Z","details_url":"https://ci/1","check_suite":{"id":1}}]}' ;;
  *"commits/$sha/status"*) echo '{"state":"success","total_count":0,"statuses":[]}' ;;
  *"repos/o/svc/actions/runs"*) echo '{"total_count":0,"workflow_runs":[]}' ;;
  *"repos/o/svc/rules/branches/main"*) echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"lint"}]}}]' ;;
  *"repos/o/svc/branches/main/protection"*) echo '{"message":"Branch not protected"}'; echo "gh: Branch not protected (HTTP 404)" >&2; exit 1 ;;
  *) echo "stub gh: unexpected $*" >&2; exit 1 ;;
esac
`

// watchBaseGreenSleep is the nap: the first runs on-nap, a script beside the stub, and marks gh.log, and the third
// fails, which ends a watch that found nothing to say.
const watchBaseGreenSleep = `#!/bin/sh
echo nap >> "$WATCH_TEST_ROOT/gh.log"
n=$(grep -c '^nap$' "$WATCH_TEST_ROOT/gh.log")
[ "$n" != 1 ] || . "$WATCH_TEST_ROOT/on-nap"
[ "$n" -lt 3 ]
`

// watchBaseGreenRun is one watch of repo svc over story y, in review with PR #2, whose head a review
// passed, and events as events.tsv. files are written beside the stubs first, and onNap runs in the first
// pause. It gives the watch's stdout, and gh's calls before that pause and after it.
func watchBaseGreenRun(t *testing.T, events, onNap string, files map[string]string) (out string, before, after []string) {
	t.Helper()
	fx := watchTestSetup(t)
	writeExecutable(t, fx.root+"/bin/gh", watchBaseGreenGh)
	writeExecutable(t, fx.root+"/bin/sleep", watchBaseGreenSleep)
	all := map[string]string{
		"on-nap":                       onNap,
		"proj/docs/stories/y.md":       "---\nstatus: review\nkind: code\nepic: fin\nrepo: svc\nprs: https://github.com/o/svc/pull/2\n---\n",
		"proj/.swarm/reviews/y.md":     "head: " + watchBaseGreenPR + "\n\n## Findings\n\nNone.\n",
		"proj/.swarm/events.tsv":       events,
		"proj/.swarm/state/watch-seen": "done " + watchBaseGreenPR + "\nqueued " + watchBaseGreenPR[:watchShortSha] + "\n",
	}
	for f, body := range files {
		all[f] = body
	}
	for f, body := range all {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(fx.root, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(fx.root, f), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", fx.root+"/bin:"+os.Getenv("PATH"))
	t.Setenv("WATCH_TEST_ROOT", fx.root)
	t.Setenv(watchHerdrEnv, "")
	t.Setenv(watchUntilEnv, "")
	t.Setenv("SWARM_SLEEP_SCALE", "0.02")
	var stdout, stderr bytes.Buffer
	c := &call{args: []string{"svc"}, stdout: &stdout, stderr: &stderr, store: store.Files{},
		frame: frame{project: fx.proj, board: fx.proj + "/docs", agentKinds: "code", eventsLog: fx.proj + "/.swarm/events.tsv",
			settings: []setting{{key: reposDirKey, value: fx.root + "/repos"}, {key: wakeFloorKey, value: watchFloorOff}}}}
	catch := func(parent context.Context, _ func(), _ func(int)) (context.Context, func()) {
		return parent, func() {}
	}
	code := watchRun(c, catch, func(int) { t.Error("the catch exited") })
	if (code == 0) != (stdout.Len() > 0) {
		t.Errorf("exit %d with stdout %q; stderr:\n%s", code, stdout.String(), stderr.String())
	}
	log, err := os.ReadFile(fx.root + "/gh.log")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stderr.String(), "unexpected") {
		t.Errorf("a read the stub does not know; stderr:\n%s", stderr.String())
	}
	first, rest, _ := strings.Cut(string(log), "nap\n")
	return stdout.String(), strings.Split(strings.TrimSpace(first), "\n"), strings.Split(strings.TrimSpace(rest), "\n")
}

// If the watch asked another rule than merge's, or read the wrong board, log or repo for it, it would say
// nothing once the base goes green, or say it while merge refuses. A red head, and an open fix-main story
// over a head that reads green, each hold the line back for a poll; it comes on the next, once the head
// is green and the story gone. With no PR waiting, no poll reads the base.
func TestWatchBaseGreenAsksMergesRule(t *testing.T) {
	const said = "base-green: o/svc main takes merges again: y (swarm.sh merge https://github.com/o/svc/pull/2)\n"
	event := func(command, target, outcome string) string {
		return "2026-12-30T09:01:00Z\t" + command + "\t" + target + "\tw:1\t" + outcome + " ~~ version=0.51.1\n"
	}
	redHead := event("merge", "y", "main is red at ddddddd: lint (failure); nothing but a fix-main story's PR merges into main until CI there is green; run swarm.sh merge again then")
	fixOpen := event("main-red", watchBaseGreenMain, "o/svc main lint (failure)") +
		event("merge", "y", "fix-main-ddddddd is open, as main of o/svc went red: nothing but a fix-main story's PR merges into main until that fix lands and CI there is green; run swarm.sh merge again then")
	base := func(calls []string) int { return strings.Count(strings.Join(calls, "\n"), "commits/main") }

	t.Run("a red head", func(t *testing.T) {
		out, before, after := watchBaseGreenRun(t, redHead, `rm "$WATCH_TEST_ROOT/red"`, map[string]string{"red": ""})
		if out != said || base(before) != 1 || base(after) != 1 {
			t.Errorf("stdout %q, want %q; the base read %d and %d times, want once a poll", out, said, base(before), base(after))
		}
	})
	t.Run("an open fix-main story", func(t *testing.T) {
		out, before, after := watchBaseGreenRun(t, fixOpen, `rm "$WATCH_TEST_ROOT/proj/docs/stories/fix-main-ddddddd.md"`,
			map[string]string{"proj/docs/stories/fix-main-ddddddd.md": "---\nstatus: ready\nkind: code\n---\n"})
		if out != said || base(before) != 0 || base(after) != 1 {
			t.Errorf("stdout %q, want %q; the base read %d and %d times, want 0 while the story is open, then 1", out, said, base(before), base(after))
		}
	})
	t.Run("no PR waiting", func(t *testing.T) {
		out, before, after := watchBaseGreenRun(t, redHead+event("merge", "y", "the head 1234567 is not green: lint (failure)"), ":", nil)
		if calls := strings.Join(append(before, after...), "\n"); out != "" || strings.Contains(calls, "commits/") {
			t.Errorf("stdout %q, want none; gh ran\n%s\nwant no read of the base", out, calls)
		}
	})
}
