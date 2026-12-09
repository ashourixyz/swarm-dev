package stacktext

import (
	"strings"
	"testing"
)

// testNudge is a child c1 stacked on p, whose PR merged into main.
var testNudge = Nudge{
	Child: "c1", Parent: "p", ParentPR: "https://github.com/o/r/pull/1",
	ChildPR: "https://github.com/o/r/pull/11", Base: "main",
}

// If the nudge drops the fetch and merge of origin/<base>, or the go build and vet step, or moves the
// build after the push, a stacked builder pushes a branch whose Go may not build once a sibling
// landed, and this goes red.
func TestRestackMergesTheBaseThenBuildsBeforeThePush(t *testing.T) {
	got := Restack(testNudge)
	steps := []string{
		"`git pull --ff-only origin story/c1`",
		"`git fetch origin` and `git merge origin/main`",
		"`go build ./... && go vet ./...`",
		"push that merge at once",
	}
	at := -1
	for _, s := range steps {
		i := strings.Index(got, s)
		if i < 0 {
			t.Fatalf("Restack's text lacks %q:\n%s", s, got)
		}
		if i <= at {
			t.Errorf("Restack's text names %q before the step it must follow:\n%s", s, got)
		}
		at = i
	}
}

// If the restack nudge stops carrying the base-merge push rule, for its own base, a restacked
// builder holds its merge behind a local test run again, and this goes red.
func TestRestackCarriesTheBaseMergePush(t *testing.T) {
	got := Restack(testNudge)
	if !strings.Contains(got, BaseMergePush("main")+"\n") {
		t.Errorf("Restack's text lacks BaseMergePush(\"main\") as a line of its own:\n%s", got)
	}
	if strings.Contains(got, "Re-run the tests") {
		t.Errorf("Restack's text still has the builder re-run its tests before the push:\n%s", got)
	}
}

// If the push rule stops naming the base, stops saying to push a clean merge at once and wait on it
// with wait-pr, stops ruling out a local test for it, or stops keeping local tests to the files the
// builder changed, builders hold a clean merge behind a long local run again, and this goes red.
func TestBaseMergePushPushesACleanMergeAtOnce(t *testing.T) {
	got := BaseMergePush("dev")
	for _, s := range []string{
		"Once you have merged `origin/dev` into your branch with no change of your own",
		"push that merge at once and wait on its CI with `swarm.sh wait-pr`, running no local test for it",
		"Run local tests only for the files you changed yourself, such as a conflict you resolved.",
	} {
		if !strings.Contains(got, s) {
			t.Errorf("BaseMergePush lacks %q: %s", s, got)
		}
	}
	if strings.Contains(got, "\n") {
		t.Errorf("BaseMergePush is more than one line: %q", got)
	}
}

// If the nudge stops naming the parent's PR, the child's PR or the base, the builder cannot tell
// which merge it is about, and this goes red; so does a text that does not end in a newline, which
// bash writes to the nudge file as is.
func TestRestackNamesThePRsAndTheBase(t *testing.T) {
	got := Restack(testNudge)
	for _, s := range []string{
		"p's PR https://github.com/o/r/pull/1 has merged, and your PR https://github.com/o/r/pull/11 is stacked on it",
		"put p's commits on `main` under new hashes",
		"If `origin/main` is already in your branch, there is nothing to do.",
	} {
		if !strings.Contains(got, s) {
			t.Errorf("Restack's text lacks %q:\n%s", s, got)
		}
	}
	if !strings.HasSuffix(got, "\n") {
		t.Errorf("Restack's text does not end in a newline: %q", got)
	}
}

// If the brief's rule stops forbidding a merge of another story's branch, or stops naming the Stacked
// line and the nudge as the only lines that may name one, a builder merges its unmerged parent's
// branch again, and this goes red.
func TestParentRuleNamesTheStackedLineAndTheNudge(t *testing.T) {
	got := ParentRule()
	for _, s := range []string{"Merge no other story's branch into yours", "a Stacked line", "a restack nudge names it"} {
		if !strings.Contains(got, s) {
			t.Errorf("ParentRule lacks %q: %s", s, got)
		}
	}
	if strings.Contains(got, "\n") {
		t.Errorf("ParentRule is more than one line: %q", got)
	}
}
