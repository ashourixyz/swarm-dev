package main

// The cases tests/flow_test.sh held of flow's merge_ins section: a project whose own repo, a second repo
// s2 and origin's pull refs hold the merge-ins of PRs #1 to #20, one a story m<n>.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// movedReportsMergeInsGh answers each story's PR (m3's, m4's and m18's with 2 merge-ins, the rest 1), its
// base branch and its commits, from G/<n>. It cannot read #4, and #11's answer has no base branch.
const movedReportsMergeInsGh = `#!/bin/sh
n="${4#story/m}"; n="${n#repos/o/r/pulls/}"; n="${n%%/*}"
row() { printf 'https://github.com/o/r/pull/%s\tMERGED\t2026-10-01T12:00:00Z\t2026-10-01T10:00:00Z\t%s\n' "$n" "$1"; }
case "$1 $2 $3 $4" in
  "pr list --head story/m"[34]|"pr list --head story/m18") row 2 ;;
  "pr list --head story/m"*) row 1 ;;
  "api repos/o/r/pulls/4 "*) echo "HTTP 404: Not Found" >&2; exit 1 ;;
  "api repos/o/r/pulls/11 "*) echo '{"base":{}}' ;;
  "api repos/o/r/pulls/"*) echo '{"base":{"ref":"main"}}' ;;
  "api --paginate --slurp repos/o/r/pulls/"*/commits*) cat "$G/$n" ;;
  "api "*) exit 1 ;;
esac
`

// movedReportsMergeInsFx is the fixture: root/s the project, root/s2 the second repo.
type movedReportsMergeInsFx struct{ root, s, s2 string }

// git runs git in the project and git2 in s2.
func (f movedReportsMergeInsFx) git(t *testing.T, args ...string) string {
	t.Helper()
	return movedReportsGit(t, f.s, args...)
}

func (f movedReportsMergeInsFx) git2(t *testing.T, args ...string) string {
	t.Helper()
	return movedReportsGit(t, f.s2, args...)
}

// conflicted runs `git merge -q <ref>` in dir, which stops on a conflict.
func (f movedReportsMergeInsFx) conflicted(t *testing.T, dir, ref string) {
	t.Helper()
	cmd := exec.Command("git", "-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "merge", "-q", ref)
	cmd.Env = mainEnv(f.root)
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("git merge %s in %s stopped on no conflict: %s", ref, dir, out)
	}
}

// side makes branch from from in the project, whose one commit writes text to each path.
func (f movedReportsMergeInsFx) side(t *testing.T, branch, from, text string, paths ...string) {
	t.Helper()
	f.git(t, "checkout", "-qb", branch, from)
	for _, p := range paths {
		tellWrite(t, f.s+"/"+p, text+"\n")
	}
	f.git(t, append([]string{"add", "--"}, paths...)...)
	f.git(t, "commit", "-qm", branch)
}

// mergeIn points branch at a commit that merges base into ours with tree's tree.
func (f movedReportsMergeInsFx) mergeIn(t *testing.T, branch, tree, ours, base, subject string) {
	t.Helper()
	f.git(t, "branch", "-f", branch, f.git(t, "commit-tree", tree+"^{tree}", "-p", ours, "-p", base, "-m", subject+" into "+branch))
}

// commits writes gh's commits of PR n, each a sha and a message.
func (f movedReportsMergeInsFx) commits(t *testing.T, n int, commits ...[2]string) {
	t.Helper()
	var list []string
	for _, c := range commits {
		list = append(list, fmt.Sprintf(`{"sha":%q,"commit":{"message":%q}}`, c[0], c[1]))
	}
	tellWrite(t, f.root+"/gh/"+strconv.Itoa(n), "[["+strings.Join(list, ",")+"]]")
}

// movedReportsMergeInsMain is the subject every merge-in made by git merge has here.
const movedReportsMergeInsMain = "Merge branch 'main'"

// movedReportsMergeInsSetup makes the fixture. Of the merge-ins, m1's and m7's (in s2) conflict on f;
// m2's, m13's and m6's (in s2, and origin's refs/pull/6/head alone) are clean ones behind, and m10's is
// another strategy's; m5's has h changed and e added by hand; m3's brings nothing, and gh lists 1 of 2;
// m8's is nowhere, and an option stands for its second's sha; m9's has one parent; m12's is in no repo,
// s2's origin not being o/r; m14's names a tree git does not have; m15's is a hand fix whose diff the git
// stub fails. m16's, m18's two and m19's conflict on reference docs, m17's on code and m20's on
// templates/docs/reference.md.
func movedReportsMergeInsSetup(t *testing.T) movedReportsMergeInsFx {
	t.Helper()
	root := movedReportsRoot(t)
	f := movedReportsMergeInsFx{root: root, s: root + "/s", s2: root + "/s2"}
	movedReportsGit(t, root, "init", "-q", "-b", "main", f.s)
	tellWrite(t, f.s+"/f", "a\n")
	f.git(t, "add", "f")
	f.git(t, "commit", "-qm", "base")
	f.side(t, "story/m1", "main", "c", "f")
	f.side(t, "story/m2", "main", "b", "b")
	f.side(t, "story/m5", "main", "h", "h")
	f.side(t, "story/m10", "main", "x", "x")
	f.git(t, "checkout", "-q", "main")
	tellWrite(t, f.s+"/f", "m\n")
	f.git(t, "commit", "-qam", "m")
	f.side(t, "story/m3", "main", "n", "n")
	f.git(t, "branch", "ours2", "story/m2")

	f.git(t, "checkout", "-q", "story/m1")
	f.conflicted(t, f.s, "main")
	tellWrite(t, f.s+"/f", "cm\n")
	f.git(t, "commit", "-qam", movedReportsMergeInsMain+" into story/m1")
	f.git(t, "checkout", "-q", "story/m2")
	f.git(t, "merge", "-q", "-m", "Merge remote-tracking branch 'origin/main' into story/m2", "main")
	f.git(t, "checkout", "-q", "story/m5")
	f.git(t, "merge", "-q", "--no-commit", "main")
	tellWrite(t, f.s+"/h", "hand\n")
	tellWrite(t, f.s+"/e\tvil", "e\n")
	f.git(t, "add", "-A")
	f.git(t, "commit", "-qm", movedReportsMergeInsMain+" into story/m5")
	f.mergeIn(t, "story/m10", "main", "story/m10", "main", movedReportsMergeInsMain)
	f.git(t, "checkout", "-qb", "story/m9", "main")
	f.git(t, "commit", "-q", "--allow-empty", "-m", movedReportsMergeInsMain+" into story/m9")
	f.mergeIn(t, "story/m3", "story/m3", "story/m3", "main", "Merge origin/main")

	movedReportsGit(t, root, "clone", "-q", "--bare", f.s, root+"/s.git")
	f.git(t, "remote", "add", "origin", "https://github.com/o/r.git")
	f.git(t, "config", "url."+root+"/s.git.insteadOf", "https://github.com/o/r.git")
	movedReportsGit(t, root, "clone", "-q", root+"/s.git", f.s2)
	f.git2(t, "checkout", "-qb", "story/m6", "origin/main~1")
	tellWrite(t, f.s2+"/six", "six\n")
	f.git2(t, "add", "six")
	f.git2(t, "commit", "-qm", "six")
	f.git2(t, "merge", "-q", "-m", "Merge remote-tracking branch 'origin/main' into story/m6", "origin/main")
	f.git2(t, "push", "-q", "origin", "story/m6:refs/pull/6/head")
	f.git2(t, "checkout", "-qb", "story/m7", "origin/main~1")
	tellWrite(t, f.s2+"/f", "seven\n")
	f.git2(t, "commit", "-qam", "seven")
	f.conflicted(t, f.s2, "origin/main")
	tellWrite(t, f.s2+"/f", "7m\n")
	f.git2(t, "commit", "-qam", movedReportsMergeInsMain+" into story/m7")

	raw := fmt.Sprintf("tree %s\nparent %s\nparent %s\nauthor t <t@t> 0 +0000\ncommitter t <t@t> 0 +0000\n\n%s into story/m14\n",
		strings.Repeat("1", 40), f.git(t, "rev-parse", "ours2"), f.git(t, "rev-parse", "main"), movedReportsMergeInsMain)
	f.git(t, "branch", "-f", "story/m14", movedReportsGitIn(t, f.s, nil, raw, "hash-object", "-t", "commit", "-w", "--literally", "--stdin"))
	f.git(t, "checkout", "-qb", "story/m15", "ours2")
	f.git(t, "merge", "-q", "--no-ff", "--no-commit", "main")
	tellWrite(t, f.s+"/fifteen", "15\n")
	f.git(t, "add", "fifteen")
	f.git(t, "commit", "-qm", movedReportsMergeInsMain+" into story/m15")
	ref, logs := "docs/reference.md", "docs/reference-logs.md"
	for n, paths := range map[string][]string{"16": {logs}, "17": {"g"}, "18": {ref, logs}, "19": {ref}, "20": {"templates/" + ref}} {
		f.side(t, "s"+n, "main", "ours", paths...)
		f.side(t, "b"+n, "main", "base", paths...)
		f.mergeIn(t, "story/m"+n, "s"+n, "s"+n, "b"+n, movedReportsMergeInsMain)
	}
	f.side(t, "b18b", "b18", "again", logs)
	f.mergeIn(t, "story/m18", "story/m18", "story/m18", "b18b", movedReportsMergeInsMain)

	epics := map[int]string{12: "e11\nrepo: s2", 7: "e9\nrepo: s2", 13: "e10", 14: "e12", 15: "e12", 16: "e13", 17: "e13", 18: "e14", 19: "e15", 20: "e15"}
	var agents string
	for n := 1; n <= 20; n++ {
		epic := epics[n]
		if epic == "" {
			epic = "e9"
		}
		m := "m" + strconv.Itoa(n)
		tellWrite(t, f.s+"/docs/stories/"+m+".md", "---\nkind: code\nstatus: ready\nepic: "+epic+"\n---\n")
		agents += movedReportsFlowBuild("2026-10-01", m, "-")
		repo := f.s
		if n == 6 || n == 7 {
			repo = f.s2
		}
		at := func(rev string) string { return movedReportsGit(t, repo, "rev-parse", rev) }
		subject := func(rev string) string { return movedReportsGit(t, repo, "log", "-1", "--format=%s", rev) }
		tip := "story/" + m
		switch n {
		case 4, 11: // gh gives neither's commits
		case 8:
			f.commits(t, n, [2]string{"0123456789abcdef0123456789abcdef01234567", "Merge origin/main into story/m8"}, [2]string{"--output=x", "Merge origin/main into story/m8"})
		case 12:
			f.commits(t, n, [2]string{"fedcba9876543210fedcba9876543210fedcba98", "Merge origin/main into story/m12"})
		case 13:
			f.commits(t, n, [2]string{at("story/m2^1"), "c"}, [2]string{at("story/m2"), subject("story/m2") + "\n\nbody"})
		case 18:
			f.commits(t, n, [2]string{at("s18"), "c"}, [2]string{at(tip + "^1"), subject(tip + "^1")}, [2]string{at(tip), subject(tip)})
		default:
			f.commits(t, n, [2]string{at(tip + "^1"), "c"}, [2]string{at(tip), subject(tip) + "\n\nbody"})
		}
	}
	tellWrite(t, f.s+"/.swarm/agents.tsv", agents)
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	writeExecutable(t, root+"/bin/gh", movedReportsMergeInsGh)
	real, err := exec.LookPath("git")
	tellMust(t, err)
	real, err = filepath.Abs(real)
	tellMust(t, err)
	writeExecutable(t, root+"/bin/git", fmt.Sprintf(`#!/bin/sh
case " $* " in *" diff "*" %s %s ") echo "fatal: stub: no diff" >&2; exit 128 ;; esac
exec "%s" "$@"
`, f.git(t, "rev-parse", "main"), f.git(t, "rev-parse", "story/m15^{tree}"), real))
	return f
}

// flow's merge_ins. If a merge-in were read from the wrong repo, taken for a conflict or a clean one when
// it is not, counted twice, or dropped with no line saying why, its row or line changes. If a PR's ref
// were fetched from an origin that is not its repo, e11's line does; if a path that only holds a
// reference doc's name counted as one, or a merge-in once per doc or once per PR, the last two cases do.
func TestMovedReportsMergeIns(t *testing.T) {
	t.Parallel()
	f := movedReportsMergeInsSetup(t)
	run := func(args ...string) []string {
		_, out := movedReportsRun(t, f.s, movedReportsEnv(t, f.root, "SWARM_FLOW_SECTIONS=merge_ins", "G="+f.root+"/gh"), append([]string{"flow", "--epic"}, args...)...)
		return strings.Split(movedReportsFlowSection(out, "merge_ins"), "\n")
	}
	short := func(rev string) string { return f.git(t, "rev-parse", "--short=12", rev) }
	const head = "cause\tmerge_ins\tprs\treference_docs\n"
	const since = "2026-10-01"
	left := func(n int, why string) string {
		return "\nmerge ins: left out " + movedReportsFlowURL + "/" + strconv.Itoa(n) + ": " + why
	}
	// The first case is the only one that fetches #6, so it runs before the rest.
	movedReportsIs(t, "conflicts, hand fixes, merges behind and unread ones, each by its cause", strings.Join(run("e9", "--since", since), "\n"),
		head+"conflict\t3\t3\t0\nbehind\t3\t3\t-\nneither\t1\t1\t-\nunread\t7\t5\t-\nfile\tconflicts\nf\t2\nevil\t1\nh\t1"+
			left(11, "gh api repos/o/r/pulls/11: an answer with no base branch")+left(3, "gh lists 1 of the 2 merge-ins outcomes counted")+
			left(4, "gh api repos/o/r/pulls/4: HTTP 404: Not Found")+"\nmerge ins: fetched refs/pull/6/head into "+f.s+
			left(8, "0123456789ab: not in "+f.s+": git fetch origin refs/pull/8/head: fatal: couldn't find remote ref refs/pull/8/head")+
			left(8, "gh gives '--output=x' as a merge-in's sha")+left(9, short("story/m9")+": 1 parent(s), not a merge of two"))
	movedReportsIs(t, "under --epic with no --since, every PR of the epic", strings.Join(run("e9", "--until", "2026-12-31")[:2], "\n"), head+"conflict\t3\t3\t0")
	last := func(got []string) string { return got[len(got)-1] }
	movedReportsIs(t, "with no PRs in the window, none read", last(run("e9", "--since", "2026-10-02")), "none read")
	movedReportsIs(t, "a clean merge-in alone, none conflicted", last(run("e10", "--since", since)), "none conflicted")
	unread := func(n string) string {
		return head + "conflict\t0\t0\t0\nbehind\t0\t0\t-\nneither\t0\t0\t-\nunread\t" + n + "\t" + n + "\t-\nnone read"
	}
	movedReportsIs(t, "an origin that is not the PR's repo is never fetched from", strings.Join(run("e11", "--since", since), "\n"),
		unread("1")+left(12, "fedcba987654: not in "+f.s2+": its origin is not github.com/o/r"))
	got := run("e12", "--since", since)
	for i, l := range got {
		if before, _, ok := strings.Cut(l, ": git diff: "); ok && strings.Contains(l, "/14: ") {
			got[i] = before + ": git diff: ..." // git's own words for a tree it does not have
		}
	}
	movedReportsIs(t, "a git diff that fails leaves its merge-in unread, naming the error", strings.Join(got, "\n"),
		unread("2")+left(14, short("story/m14")+": git diff: ...")+left(15, short("story/m15")+": git diff: fatal: stub: no diff"))
	conflicts := func(prs, docs, files string) string {
		return "conflict\t2\t" + prs + "\t" + docs + "\nbehind\t0\t0\t-\nneither\t0\t0\t-\nunread\t0\t0\t-\nfile\tconflicts\n" + files
	}
	movedReportsIs(t, "a conflict on a reference doc counts under reference_docs and one on a code file does not", strings.Join(run("e13", "--since", since), "\n"),
		head+conflicts("2", "1", "docs/reference-logs.md\t1\ng\t1"))
	movedReportsIs(t, "reference_docs counts each merge-in once, not once per doc nor once per PR", strings.Join(run("e14", "--since", since), "\n"),
		head+conflicts("1", "2", "docs/reference-logs.md\t2\ndocs/reference.md\t1"))
	movedReportsIs(t, "a path that only holds a reference doc's name does not count", strings.Join(run("e15", "--since", since), "\n"),
		head+conflicts("2", "1", "docs/reference.md\t1\ntemplates/docs/reference.md\t1"))
}
