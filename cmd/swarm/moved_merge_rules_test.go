package main

// moved_merge_rules_test.go is what swarm.sh merge asks internal/merge and internal/release before it merges a
// PR or a release, and after one, run as the real command. The rules have tests of their own there: a case
// here goes red when merge stops asking one, or drops what it answers.

import (
	"cmp"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// movedMergeRulesNoQueue is GitHub's answer for a base with no merge queue.
const movedMergeRulesNoQueue = `{"data":{"repository":{"mergeQueue":null}}}`

// A lead's own PR: once swarm.sh review lists it under the kind: lead story that covers it, merge takes it as
// any listed PR. If review refused such a story, or merge did, the lead's PR could never merge: red here.
func TestMovedMergeRulesALeadStorysPR(t *testing.T) {
	t.Parallel()
	f := movedMergeGatesNew(t)
	f.dropStory()
	f.story("l", "status: ready", "kind: lead")
	if code, out := f.run("review", "l", movedMergeGatesURL); code != 0 || !strings.Contains(out, "review: l "+movedMergeGatesURL) {
		t.Fatalf("review of a kind: lead story: exit %d, want 0 and the PR listed:\n%s", code, out)
	}
	f.merged(movedMergeGatesURL)
}

// The repo turns squash off and allows merge commits. If merge asked gh for another method, GitHub would refuse every
// merge there, or rebase one: red here.
func TestMovedMergeRulesWithSquashOff(t *testing.T) {
	t.Parallel()
	f := movedMergeGatesNew(t)
	f.set("repo", `{"squashMergeAllowed":false,"mergeCommitAllowed":true,"rebaseMergeAllowed":true}`)
	f.merged(movedMergeGatesURL)
	want := []string{"pr merge 7 --repo o/r --merge --match-head-commit " + movedMergeGatesHead}
	if got := f.calls("pr merge "); !slices.Equal(got, want) {
		t.Errorf("gh ran %q, want %q", got, want)
	}
}

// movedMergeRulesAhead commits rel to the project's main and gives origin the commit on a branch of its own, so
// origin's main can move to it later.
func movedMergeRulesAhead(f *movedMergeGatesFix, rel string) string {
	f.t.Helper()
	sha := f.commitFiles("proj", rel, "x\n")
	f.git(f.proj, "push", "-q", "origin", "HEAD:refs/heads/ahead")
	return sha
}

// main moves once the release check has passed, or the clone's origin/main does while it runs. If merge did not run the
// check again before it merges, directly or into the queue, the release would ship a commit no check read; if it forgot
// the base of a second check that passed, or read git at the clone's ref and not at the commit it fetched, it would
// report or refuse a release that ships none: red here.
func TestMovedMergeRulesAReleaseOnAMovedBase(t *testing.T) {
	t.Parallel()
	direct := []string{"mq", movedMergeRulesNoQueue}
	for _, c := range []struct {
		name, file string
		fx         []string
		clone      bool // only the clone's origin/main moves
		merges     bool
	}{
		{name: "merged directly", file: "bin/x.sh", fx: direct},
		{name: "through a merge queue", file: "bin/x.sh"},
		{name: "to a commit the check takes", file: "README.md", fx: direct, merges: true},
		{name: "in the clone alone, during the check", file: "bin/x.sh", fx: direct, clone: true, merges: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedMergeGatesNew(t)
			f.releaseOrigin()
			f.release("o/r", movedMergeGatesM)
			was := f.git(f.proj, "rev-parse", "HEAD")
			late := movedMergeRulesAhead(f, c.file)
			repo, ref, at, parent := f.root+"/origin.git", "refs/heads/main", "/commits/"+movedMergeGatesHead+"/check-runs", late
			if c.clone {
				repo, ref, at, parent = f.proj, "refs/remotes/origin/main", "/contents/.claude-plugin/plugin.json", was
			}
			f.set(append(c.fx, "commit."+movedMergeGatesM, `{"files":[],"parents":[{"sha":"`+parent+`"}]}`)...)
			var once sync.Once
			f.locked(func() {
				f.onCall = func(line string) {
					if strings.Contains(line, at) {
						once.Do(func() { f.git(repo, "update-ref", ref, late) })
					}
				}
			})
			again := "origin/main moved from " + was[:7] + " to " + late[:7] + " since the release check, so it runs again"
			if !c.merges {
				f.refused([]string{"--release", movedMergeGatesURL}, again,
					"--release: bin/x.sh changed since v1.2.0 but README.md, AGENTS.md and docs/ did not")
				return
			}
			if out := f.merged("--release", movedMergeGatesURL); strings.Contains(out, again) == c.clone || strings.Contains(f.events(), "unchecked") {
				t.Errorf("merge says %q: %v, want %v, and no unchecked commit: %s\n%s", again, c.clone, !c.clone, f.events(), out)
			}
		})
	}
}

// If merge dropped the release check's refusal, or the check read the clone's v1.2.0, which is past the change here,
// for origin's, a release would ship a change that is no fix, code with no docs, a program under commands/ as if it
// were a command's own doc, or a story under no release grant, one whose name git quotes too: red here.
func TestMovedMergeRulesAReleaseItsCheckRefuses(t *testing.T) {
	t.Parallel()
	const noDocs = " changed since v1.2.0 but README.md, AGENTS.md and docs/ did not"
	for _, c := range []struct {
		name, version, file, says string
		story                     bool // merge = human, and file is a story its PR deleted
	}{
		{name: "a patch with a change from no fix: true story", version: "1.2.1", file: "README.md",
			says: "--release: v1.2.1 is a patch, but <sha>: no merged PR has this commit: cut a minor after its retro"},
		{name: "code changed and no doc did", version: "1.3.0", file: "bin/x.sh", says: "--release: bin/x.sh" + noDocs},
		{name: "a program under commands/ changed and no doc did", version: "1.3.0", file: "commands/x.sh", says: "--release: commands/x.sh" + noDocs},
		{name: "a story under no release grant", version: "1.3.0", file: "docs/stories/naïve.md", story: true,
			says: movedMergeGatesURL + " waits on the user's merge (merge = human, and story naïve, merged since v1.2.0, is under no agreed HLD that grants release)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedMergeGatesNew(t)
			f.releaseOrigin()
			sha := f.commitFiles("proj", c.file, "x\n")
			if c.story {
				f.git(f.proj, "rm", "-q", c.file)
				f.commitFiles("proj")
				f.write("proj/.claude/swarm/config", "merge = human\n")
			}
			f.git(f.proj, "push", "-q", "origin", "HEAD:refs/heads/main")
			f.git(f.proj, "tag", "-f", "v1.2.0")
			f.release("o/r", movedMergeGatesM)
			f.set("wf.plugin.json."+movedMergeGatesHead, `{"name":"x","version":"`+c.version+`"}`)
			f.refused([]string{"--release", movedMergeGatesURL}, strings.ReplaceAll(c.says, "<sha>", sha[:7]))
			if tag, head := f.git(f.proj, "rev-parse", "v1.2.0"), f.git(f.proj, "rev-parse", "HEAD"); tag != head {
				t.Errorf("merge moved the clone's v1.2.0 from %s to %s", head, tag)
			}
		})
	}
}

// The merge commit sits on another commit than the base the release check read, so the release ships one no
// check did. If merge did not ask, it would update the plugin to it and move the agents; if it said so of a release
// that would not update the plugin anyway, its advice would be wrong: red here.
func TestMovedMergeRulesAReleaseOnAnotherParent(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, repo, url, says string
		code                  int
	}{
		{"its own repo", movedMergeGatesOwn, movedMergeGatesOwnURL,
			"refused: the release ships commits no release check read, so the plugin was not updated and no agent was moved", 0},
		{"its own repo, CI on the base not green", movedMergeGatesOwn, movedMergeGatesOwnURL, "warning: CI on the base is not green, so the plugin was not updated", 1},
		{"another repo", "o/r", movedMergeGatesURL, "o/r is not this plugin's repo (" + movedMergeGatesOwn + "), so the plugin is not updated", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedMergeGatesNew(t)
			f.releaseOrigin()
			f.release(c.repo, movedMergeGatesM)
			was := f.git(f.proj, "rev-parse", "HEAD")
			late := movedMergeRulesAhead(f, "bin/x.sh")
			f.set("mq", movedMergeRulesNoQueue, "commit."+movedMergeGatesM, `{"files":[],"parents":[{"sha":"`+late+`"}]}`)
			if c.code != 0 {
				f.set(movedMergeGatesM+".checks", movedMergeGatesCheck("test", "completed", `"failure"`))
			}
			closeTestWrite(t, f.root+"/claude/plugins/cache/swarm-dev/swarm-dev/1.3.0/bin/swarm.sh", "#!/bin/sh\necho \"$*\" >> '"+f.root+"/upgrade.log'\n")
			code, out := f.run("merge", "--release", "--upgrade", c.url)
			if merges := f.calls("pr merge "); code != c.code || len(merges) != 1 {
				t.Errorf("merge --release: exit %d, merges %q; want %d and one:\n%s", code, merges, c.code, out)
			}
			why := "unchecked: aaaaaaa's first parent is " + late[:7] + ", not " + was[:7] + ", the base the release check read, so it ships " + late[:7] + " unchecked"
			if !strings.Contains("|"+f.events()+"|", "|merge "+c.url+" "+why+"|") {
				t.Errorf("events.tsv has no merge line %q: %s", why, f.events())
			}
			if !strings.Contains(out, "\n"+c.says) || strings.Contains(out, "\nrefused:") != strings.HasPrefix(c.says, "refused:") {
				t.Errorf("merge does not say %q, or gives a refused: line it should not:\n%s", c.says, out)
			}
			if ran := f.read("claude.log") + f.read("upgrade.log"); ran != "" {
				t.Errorf("claude or the new version's upgrade ran: %q", ran)
			}
		})
	}
}

// movedMergeRulesRelease is a world whose PR 7 bumps the plugin, whose repo is o/r, to v1.3.0, published once it
// merges. herdr runs two agents in proj and one in proj2, and v1.3.0's swarm.sh logs each call to upgrade.log
// as its project, its arguments and its PATH. home is the plugin that merges. linux is the release's name for
// swarm-linux-amd64.
func movedMergeRulesRelease(t *testing.T, linux string) (w *movedMergeAfterWorld, home string) {
	t.Helper()
	const plugin = ".claude-plugin/plugin.json"
	version := func(v string) string {
		return `{"name":"x","version":"` + v + `","repository":"https://github.com/o/r"}`
	}
	w, home = movedMergeAfterNew(t), mainPlugin(t)
	scripts, err := filepath.Abs("../../scripts")
	if err != nil {
		t.Fatal(err)
	}
	for name, to := range map[string]string{".claude-plugin": w.root + "/up/.claude-plugin", "scripts": scripts} {
		if err := os.Symlink(to, home+"/"+name); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(w.proj + "/docs/stories/s.md"); err != nil {
		t.Fatal(err)
	}
	w.write("up/"+plugin, version("1.2.0"))
	w.write("up/docs/retros/v1.3.0.md", "---\ncovers: v1.2.0..v1.3.0\ndone: 2026-11-01\n---\n")
	base := w.land("retro")
	w.git("up", "update-ref", "refs/tags/v1.2.0", "HEAD")
	w.put("files", `[{"filename":"`+plugin+`","status":"modified"}]`)
	w.put("commit."+movedMergeAfterOid, `{"files":[{"filename":"`+plugin+`"}],"parents":[{"sha":"`+base+`"}]}`)
	w.put("plugin.json", version("1.2.0"))
	w.put("plugin.json."+movedMergeAfterHead, version("1.3.0"))
	var assets []string
	for _, a := range strings.Fields(linux + " swarm-darwin-arm64 swarm-darwin-amd64 swarm-linux-arm64 ghshim-darwin-arm64 ghshim-darwin-amd64 ghshim-linux-arm64 ghshim-linux-amd64 SHA256SUMS THIRD-PARTY-LICENSES") {
		assets = append(assets, `{"name":"`+a+`","state":"uploaded"}`)
	}
	w.put("release", `{"draft":false,"assets":[`+strings.Join(assets, ",")+`]}`)
	w.write("proj2/.claude/swarm/config", "")
	w.git("proj2", "init", "-q")
	writeExecutable(t, w.root+"/bin/herdr", "#!/bin/sh\n[ \"$1 $2\" != 'agent list' ] || echo '{\"result\":{\"agents\":[{\"name\":\"a\",\"cwd\":\""+w.proj+
		"\"},{\"name\":\"b\",\"cwd\":\""+w.proj+"/docs\"},{\"name\":\"c\",\"cwd\":\""+w.root+"/proj2\"}]}}'\n")
	closeTestWrite(t, w.root+movedMergeRulesNewBin+"/swarm.sh", "#!/bin/sh\necho \"$SWARM_PROJECT $* $PATH\" >> '"+w.root+"/upgrade.log'\n")
	return w, home
}

// movedMergeRulesNewBin is v1.3.0's bin folder, once the plugin is updated, under a world's root.
const movedMergeRulesNewBin = "/claude/plugins/cache/swarm-dev/swarm-dev/1.3.0/bin"

// A release moves the agents onto the new version on --upgrade, or on a yes at the terminal, once in each project
// herdr runs one in. If merge dropped --upgrade or the terminal, agents would stay on the old version unasked;
// if the upgrade kept merge's PATH, it would run the old swarm.sh and gh shim; if a file of the release counted under
// a longer name, agents would move to a release that lacks it: red here.
func TestMovedMergeRulesAReleaseMovesTheAgents(t *testing.T) {
	const asks, linux = "Move the running agents onto v1.3.0 now? [y/N]", "swarm-linux-amd64"
	for _, c := range []struct {
		name, answer, linux string
		args, says          []string
		moves               bool
	}{
		{name: "--upgrade", args: []string{"--upgrade"}, moves: true},
		{name: "answered n", answer: "n\n", says: []string{asks, "upgrade not run: the answer was 'n', not y: pass --upgrade"}},
		{name: "answered y", answer: "y\n", says: []string{asks}, moves: true},
		{name: "a file only under a longer name", linux: linux + ".bak", args: []string{"--upgrade"},
			says: []string{"warning: v1.3.0's GitHub release has no uploaded " + linux + ", so the plugin was not updated"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, home := movedMergeRulesRelease(t, cmp.Or(c.linux, linux))
			cmd := exec.Command(os.Args[0], append(append([]string{"merge", "--release"}, c.args...), movedMergeAfterURL)...)
			cmd.Dir, cmd.Stdin = w.proj, strings.NewReader(c.answer)
			cmd.Env = append(slices.Clone(w.env), envHome+"="+home, mergeEnvPlugin+"=swarm-dev@swarm-dev", mergeEnvMarket+"=swarm-dev", mergeEnvCached+"=1")
			if c.answer != "" {
				cmd.Env = append(cmd.Env, mergeEnvStdinTTY+"=1")
			}
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("merge --release: %v:\n%s", err, out)
			}
			w.has("merge's output", string(out), c.says...)
			var moved, want []string
			if c.moves {
				want = []string{w.proj + " upgrade", w.root + "/proj2 upgrade"}
			}
			for line := range strings.Lines(w.read("upgrade.log")) {
				word := strings.SplitN(strings.TrimSpace(line), " ", 3)
				moved = append(moved, word[0]+" "+word[1])
				path := strings.Split(word[2], ":")
				if path[0] != w.root+movedMergeRulesNewBin || slices.Contains(path, home+"/bin") || slices.Contains(path, home+"/bin/gh-shim") {
					t.Errorf("the upgrade in %s has PATH %q; want the new version's bin first, and no bin or gh-shim of %s", word[0], word[2], home)
				}
			}
			if !slices.Equal(moved, want) {
				t.Errorf("upgrades %q, want %q:\n%s", moved, want, out)
			}
		})
	}
}
