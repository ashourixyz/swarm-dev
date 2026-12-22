package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// readerReleaseTimeout bounds each bash run of the wrappers.
const readerReleaseTimeout = 2 * time.Minute

// readerReleaseHead is the release PR's head commit: the gh stub serves plugin.json there at
// readerReleaseHeadVersion's version, and git never reads it.
const readerReleaseHead = "1111111111111111111111111111111111111111"

// readerReleaseHeadVersion names the version the gh stub serves at the head, 1.3.0 when unset.
const readerReleaseHeadVersion = "READER_RELEASE_HEAD_VERSION"

// readerReleaseTarget is MERGE_TARGET, the PR as the user gave it.
const readerReleaseTarget = "https://github.com/o/r/pull/7"

// readerReleaseRetro is the retro gate's pass line for the minor, 1.2.0 to 1.3.0.
const readerReleaseRetro = "retro gate: v1.3.0 is a minor; docs/retros/v1.3.0.md covers v1.2.0..v1.3.0, done 2026-11-01"

// readerReleaseNoGrant is the grant's refusal under merge = human, past --release:, as no story merged
// since the tag.
const readerReleaseNoGrant = readerReleaseTarget + " waits on the user's merge (merge = human, and no story was merged into main since v1.2.0, so no HLD covers it)"

// readerReleaseBoardPaths is board_paths' lines for a board in docs/.
const readerReleaseBoardPaths = "docs/stories/\ndocs/epics/\ndocs/hld/\ndocs/Board.base\ndocs/.obsidian/\ndocs/retros/*.md"

// readerReleaseStub is the gh stub: plugin.json at the head at readerReleaseHeadVersion's version, at
// any other ref at 1.2.0, and the PR's body empty. Any other call fails.
const readerReleaseStub = `#!/bin/sh
case "$*" in
  *"/contents/.claude-plugin/plugin.json?ref=` + readerReleaseHead + `") printf '{"name":"x","version":"%s","hooks":{}}\n' "${` + readerReleaseHeadVersion + `:-1.3.0}" ;;
  *"/contents/.claude-plugin/plugin.json?ref="*) printf '{"name":"x","version":"1.2.0","hooks":{}}\n' ;;
  "pr view 7 --repo o/r --json body") printf '{"body":null}\n' ;;
  *) exit 1 ;;
esac
`

// readerReleaseFx is a project whose origin, a bare repo beside it, has main at one commit tagged
// v1.2.0, which holds the done retro for v1.3.0 and an empty board in docs/; home is a plugin root
// whose plugin.json names acme/widgets, and base is main's commit. The gh stub is first on PATH.
type readerReleaseFx struct {
	proj, home, base string
}

// readerReleaseGit runs git -C dir with args, failing the test when it fails, and gives its stdout
// with the trailing newline off.
func readerReleaseGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	got, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: readerNonfixTestBound, Args: args})
	if err != nil || got.TimedOut || got.Code != 0 {
		t.Fatalf("git %q: %v, exit %d: %s", args, err, got.Code, got.Stderr)
	}
	return strings.TrimRight(got.Stdout, "\n")
}

// readerReleaseProject makes the fixture; git reads no config of the user's.
func readerReleaseProject(t *testing.T) readerReleaseFx {
	t.Helper()
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t",
	} {
		t.Setenv(k, v)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fx := readerReleaseFx{proj: filepath.Join(root, "proj"), home: readerHome(t, `{"repository": "https://github.com/acme/widgets"}`)}
	origin, bin := filepath.Join(root, "origin.git"), filepath.Join(root, "bin")
	readerReleaseGit(t, root, "init", "-q", "--bare", "--template=", "-b", "main", origin)
	for name, text := range map[string]string{
		"README.md":              "x\n",
		"docs/stories/README.md": "# Stories\n",
		"docs/retros/v1.3.0.md":  "---\ncovers: v1.2.0..v1.3.0\ndone: 2026-11-01\n---\n\n# Retro: v1.3.0\n",
	} {
		path := filepath.Join(fx.proj, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	readerReleaseGit(t, fx.proj, "init", "-q", "--template=", "-b", "main")
	readerReleaseGit(t, fx.proj, "remote", "add", "origin", origin)
	readerReleaseGit(t, fx.proj, "add", "-A")
	readerReleaseGit(t, fx.proj, "commit", "-q", "-m", "init")
	readerReleaseGit(t, fx.proj, "tag", "v1.2.0")
	readerReleaseGit(t, fx.proj, "push", "-q", "origin", "main", "v1.2.0")
	fx.base = readerReleaseGit(t, fx.proj, "rev-parse", "HEAD")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(bin, "gh"), readerReleaseStub)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TMPDIR", t.TempDir())
	return fx
}

// readerReleaseCall runs `_reader <form> "" - 30 <args> -- :(exclude)docs/` in fx's frame, its board in
// docs/, with the board's paths set to *paths (unset when nil). It gives the exit code, stdout and
// stderr.
func readerReleaseCall(fx readerReleaseFx, paths *string, form string, args ...string) (int, string, string) {
	var out, errs strings.Builder
	env := map[string]string{}
	if paths != nil {
		env[frameEnvBoardPaths] = *paths
	}
	c := &call{
		args:  slices.Concat([]string{form, "", "-", "30"}, args, []string{"--", ":(exclude)docs/"}),
		stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{home: fx.home, project: fx.proj, board: filepath.Join(fx.proj, "docs"), boardRel: "docs/", boardInRepo: true, env: env},
	}
	return reader(c), out.String(), errs.String()
}

// readerReleaseArgs is the forms' six arguments for a PR into base under the merge setting merge.
func readerReleaseArgs(base, merge string) []string {
	return []string{"o/r", base, readerReleaseHead, "7", readerReleaseTarget, merge}
}

// The forms' contract with bash's wrappers: on a pass the pass lines, then RELEASE_BASE, an empty
// RELEASE_TAG (a minor) and RELEASE_VERSION, and exit 0; on a refusal the pass lines printed before it,
// then one failed: line with --release: off, and exit 1. release-moved over the commit release-check
// read prints the three lines alone; over another it says origin/main moved and checks again. If the
// form put the tag last (a command substitution would drop its empty line), kept --release: on, lost
// the retro line before a refusal, read the merge setting wrong, or ran no check again on a move, a
// row goes red.
func TestReaderRelease(t *testing.T) {
	fx := readerReleaseProject(t)
	paths := readerReleaseBoardPaths
	passed := readerReleaseRetro + "\n" + fx.base + "\n\n1.3.0\n"
	for _, tc := range []struct {
		name, form, version string
		args                []string
		code                int
		out                 string
	}{
		{"a minor that passes", readerReleaseCheck, "", readerReleaseArgs("main", "agent"), 0, passed},
		{"a PR into dev", readerReleaseCheck, "", readerReleaseArgs("dev", "agent"), 1,
			"failed: " + readerReleaseTarget + " goes into dev, not main, the project's base\n"},
		{"a version below the base's", readerReleaseCheck, "1.1.9", readerReleaseArgs("main", "agent"), 1,
			"failed: " + readerReleaseTarget + ": its version 1.1.9 is not greater than '1.2.0' on main\n"},
		{"merge = human, no story since the tag: the retro line, then the grant's refusal", readerReleaseCheck, "",
			readerReleaseArgs("main", "human"), 1, readerReleaseRetro + "\nfailed: " + readerReleaseNoGrant + "\n"},
		{"origin/main where the check read it", readerReleaseMoved, "",
			append(readerReleaseArgs("main", "agent"), fx.base, "1.3.0", ""), 0, fx.base + "\n\n1.3.0\n"},
		{"origin/main moved: says so and checks again", readerReleaseMoved, "",
			append(readerReleaseArgs("main", "agent"), strings.Repeat("0", 40), "1.3.0", ""), 0,
			"origin/main moved from 0000000 to " + fx.base[:7] + " since the release check, so it runs again\n" + passed},
		{"origin/main moved, and the check again refuses", readerReleaseMoved, "",
			append(readerReleaseArgs("main", "human"), strings.Repeat("0", 40), "1.3.0", ""), 1,
			"origin/main moved from 0000000 to " + fx.base[:7] + " since the release check, so it runs again\n" + readerReleaseRetro + "\nfailed: " + readerReleaseNoGrant + "\n"},
	} {
		t.Setenv(readerReleaseHeadVersion, tc.version)
		code, out, errs := readerReleaseCall(fx, &paths, tc.form, tc.args...)
		if code != tc.code || out != tc.out || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, nothing", tc.name, code, out, errs, tc.code, tc.out)
		}
	}
}

// origin's main moves after the project last fetched, so the project's origin/main still names the commit
// the check read. release-moved fetches, says main moved and checks the new commit. If the fetch were
// lost, it would pass on the stale origin/main, and the release would ship a commit no check read.
func TestReaderReleaseMovedFetches(t *testing.T) {
	fx := readerReleaseProject(t)
	readerReleaseGit(t, fx.proj, "commit", "-q", "--allow-empty", "-m", "two")
	late := readerReleaseGit(t, fx.proj, "rev-parse", "HEAD")
	readerReleaseGit(t, fx.proj, "push", "-q", "origin", "main:refs/heads/later")
	readerReleaseGit(t, filepath.Join(filepath.Dir(fx.proj), "origin.git"), "update-ref", "refs/heads/main", late)
	paths := readerReleaseBoardPaths
	code, out, errs := readerReleaseCall(fx, &paths, readerReleaseMoved, append(readerReleaseArgs("main", "agent"), fx.base, "1.3.0", "")...)
	want := "origin/main moved from " + fx.base[:7] + " to " + late[:7] + " since the release check, so it runs again\n" +
		readerReleaseRetro + "\n" + late + "\n\n1.3.0\n"
	if code != 0 || out != want || errs != "" {
		t.Errorf("code %d, stdout %q, stderr %q; want 0, %q, nothing", code, out, errs, want)
	}
}

// Another number of arguments, no --, or a frame with no board paths stops with exitUsage, one line
// on stderr and nothing on stdout, which release_reader --failed-line turns into a refusal.
func TestReaderReleaseRefuses(t *testing.T) {
	fx := readerReleaseProject(t)
	paths := readerReleaseBoardPaths
	for _, tc := range []struct {
		name  string
		paths *string
		form  string
		args  []string
	}{
		{"release-check with five arguments", &paths, readerReleaseCheck, readerReleaseArgs("main", "agent")[:5]},
		{"release-moved with release-check's six", &paths, readerReleaseMoved, readerReleaseArgs("main", "agent")},
		{"release-check with no board paths in the frame", nil, readerReleaseCheck, readerReleaseArgs("main", "agent")},
	} {
		code, out, errs := readerReleaseCall(fx, tc.paths, tc.form, tc.args...)
		if prefix := "swarm: _reader " + tc.form; code != exitUsage || out != "" || !strings.HasPrefix(errs, prefix) || strings.Count(errs, "\n") != 1 {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, nothing, one line starting %q", tc.name, code, out, errs, exitUsage, prefix)
		}
	}
	var out, errs strings.Builder
	c := &call{args: []string{readerReleaseCheck, "", "-", "30", "o/r"}, stdin: strings.NewReader(""), stdout: &out, stderr: &errs,
		store: store.Files{}, frame: frame{project: fx.proj, env: map[string]string{frameEnvBoardPaths: paths}}}
	if code := reader(c); code != exitUsage || out.String() != "" || strings.Count(errs.String(), "\n") != 1 {
		t.Errorf("no --: code %d, stdout %q, stderr %q; want %d, nothing, one line", code, out.String(), errs.String(), exitUsage)
	}
}

// readerReleaseMerge is merge's run on o/r's PR 7 into main, as far as its release check needs it, in fx's
// project under the merge setting value, its stdout kept.
func readerReleaseMerge(fx readerReleaseFx, value string) (*mergeRun, *strings.Builder) {
	var out strings.Builder
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: io.Discard, store: store.Files{},
		frame: frame{home: fx.home, project: fx.proj, board: filepath.Join(fx.proj, "docs"), boardRel: "docs/", boardInRepo: true,
			env: map[string]string{frameEnvBoardPaths: readerReleaseBoardPaths}, settings: []setting{{key: mergeKey, value: value}}}}
	return &mergeRun{c: c, a: merge.RouteArgs{Repo: "o/r", N: "7"}, pr: merge.RoutePR{Base: "main"}, target: readerReleaseTarget}, &out
}

// merge's release check is release_check's and release_moved's contract in process (release_lines): on
// a pass it prints the pass lines and keeps the base, tag and version; release_moved over another base
// says so and checks again; on a refusal it prints the lines before it and refuses with --release: and
// the form's reason. If it lost the prefix, dropped the lines before a refusal, kept a refused check's
// base, or read the merge setting wrong, a row goes red.
func TestMergeReleaseCheckAsReleaseLinesGaveIt(t *testing.T) {
	fx := readerReleaseProject(t)
	for _, tc := range []struct {
		name, setting, was, why, out, base string
	}{
		{"release_check passes", "agent", "", "", readerReleaseRetro + "\n", fx.base},
		{"release_moved, origin/main moved: checks again", "agent", strings.Repeat("0", 40), "",
			"origin/main moved from 0000000 to " + fx.base[:7] + " since the release check, so it runs again\n" + readerReleaseRetro + "\n", fx.base},
		{"release_moved, origin/main where it was", "agent", fx.base, "", "", fx.base},
		{"release_check: the grant refuses", "human", "", readerReleaseRefused + readerReleaseNoGrant, readerReleaseRetro + "\n", ""},
	} {
		m, out := readerReleaseMerge(fx, tc.setting)
		why := ""
		if tc.was == "" {
			why = m.releaseCheck(false, readerReleaseHead)
		} else {
			m.rel = release.CheckOut{Base: tc.was, Version: "1.3.0"}
			why = m.releaseCheck(true, readerReleaseHead)
		}
		if why != tc.why || out.String() != tc.out || tc.why == "" && (m.rel.Base != tc.base || m.rel.Version != "1.3.0" || m.rel.Tag != "") {
			t.Errorf("%s: refusal %q, stdout %q, kept %+v; want %q, %q, base %s, version 1.3.0, no tag", tc.name, why, out.String(), m.rel, tc.why, tc.out, tc.base)
		}
	}
}
