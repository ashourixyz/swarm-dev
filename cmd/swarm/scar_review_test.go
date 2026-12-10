package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// scarReviewHost is a gh stub: it logs each call's arguments, with the --input file's text as it was
// when gh ran, and answers as GitHub's create-issue call does.
type scarReviewHost struct {
	calls  [][]string
	bodies []string
}

func (h *scarReviewHost) Run(_ context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, args)
	for i, a := range args {
		if a == "--input" && i+1 < len(args) {
			b, err := os.ReadFile(args[i+1])
			if err != nil {
				return iface.GhResult{Exit: 1, Stderr: []byte(err.Error())}
			}
			h.bodies = append(h.bodies, string(b))
		}
	}
	return iface.GhResult{Stdout: []byte(`{"number": 500, "html_url": "https://github.com/o/r/issues/500"}`)}
}

// scarReviewGit is a git stub that is no repo, so the project is its own main checkout; it logs the
// arguments of each call.
type scarReviewGit struct {
	iface.Repo
	calls [][]string
}

func (g *scarReviewGit) Run(call iface.GitCall) (iface.GitResult, error) {
	g.calls = append(g.calls, call.Args)
	return iface.GitResult{Code: 128}, nil
}

// The text of the fixture's notes that only they hold, so a test can see where it went.
const (
	scarReviewSecret   = "PRIVATE-NOTE-TEXT-1"
	scarReviewKeyMark  = "KEY-FILE-TEXT"
	scarReviewNotesFix = "What changed from 9.8.0 to 9.9.0:\n\n## v9.9.0\n\n" +
		"  - Local tests run in the binary (https://github.com/o/r/pull/80), which closes https://github.com/o/r/issues/77.\n" +
		"  - queue_minutes now defaults to 5 (https://github.com/o/r/pull/81).\n\n" +
		"Release pages: https://github.com/o/r/releases/tag/v9.9.0 https://github.com/o/r/releases\n"
)

// scarReviewFixture is a fixture machine under one temp root: the installed plugin, a project, the
// Claude config folder with the user's CLAUDE.md, and the project's memory folder.
type scarReviewFixture struct {
	root, home, project, config, memory string
	host                                *scarReviewHost
	git                                 *scarReviewGit
}

func scarReviewSetup(t *testing.T) *scarReviewFixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &scarReviewFixture{root: root, home: filepath.Join(root, "plugin"), project: filepath.Join(root, "project"),
		config: filepath.Join(root, "claude"), host: &scarReviewHost{}, git: &scarReviewGit{}}
	f.memory = filepath.Join(f.config, "projects", scarReviewFolder(f.project), "memory")
	files := map[string]string{
		filepath.Join(f.home, ".claude-plugin", "plugin.json"): `{"version": "9.9.0", "repository": "https://github.com/O/R"}`,
		filepath.Join(f.home, "AGENTS.md"):                     "# AGENTS.md\n- A merge retries its read (https://github.com/o/r/pull/90).\n",
		filepath.Join(f.home, "docs", "running.md"):            "# Running\nNothing here names a PR.\n",
		filepath.Join(f.project, "board", "stories", "x.md"):   "story\n",
		filepath.Join(f.config, "CLAUDE.md"): "# Mine\n- Set queue_minutes to 5 by hand.\n- Always run the tests.\n" +
			"- Retry swarm.sh merge on a network failure: see o/r#90.\n",
		filepath.Join(f.memory, "covered.md"): "---\nname: Slow local tests\n---\nswarm-dev's tests are slow here; " +
			"https://github.com/o/r/issues/77 tracks it. " + scarReviewSecret + "\n",
		filepath.Join(f.memory, "needed.md"): "---\nname: Restart idle reviewers\n---\nRestart idle swarm.sh review agents by hand.\n",
		filepath.Join(f.memory, "other.md"):  "---\nname: Coffee\n---\nThe user likes coffee.\n",
		filepath.Join(f.memory, "MEMORY.md"): "- [Slow](covered.md) — slow tests\n- [Coffee](other.md) — coffee\n",
		filepath.Join(root, "id_key.pem"):    "swarm-dev " + scarReviewKeyMark + "\n",
	}
	for p, body := range files {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A note that is a link to a key file is never read.
	if err := os.Symlink(filepath.Join(root, "id_key.pem"), filepath.Join(f.memory, "linked.md")); err != nil {
		t.Fatal(err)
	}
	return f
}

// run runs _scar-review with args and stdin in the fixture, and gives its exit code, stdout and stderr.
func (f *scarReviewFixture) run(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errs bytes.Buffer
	c := &call{args: args, stdin: strings.NewReader(stdin), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{home: f.home, project: f.project, board: filepath.Join(f.project, "board"),
			settings: []setting{{key: "queue_minutes", value: "10"}, {key: "merge", value: "human"}}}}
	env := map[string]string{envClaudeConfig: f.config, envUserHome: filepath.Join(f.root, "nohome")}
	d := scarReviewDeps{host: f.host, repo: f.git, getenv: func(k string) string { return env[k] },
		now: func() time.Time { return time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC) }}
	code := scarReviewCmd(c, d)
	return code, out.String(), errs.String()
}

// snapshot is every file under the fixture's root and what it holds, a link by its target.
func (f *scarReviewFixture) snapshot(t *testing.T) map[string]string {
	t.Helper()
	got := map[string]string{}
	err := filepath.WalkDir(f.root, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		if e.Type()&fs.ModeSymlink != 0 {
			to, err := os.Readlink(p)
			got[p] = "-> " + to
			return err
		}
		b, err := os.ReadFile(p)
		got[p] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// scarReviewSame fails t when after differs from before, naming each path that changed.
func scarReviewSame(t *testing.T, what string, before, after map[string]string) {
	t.Helper()
	for p, b := range before {
		if a, ok := after[p]; !ok || a != b {
			t.Errorf("%s: %s changed or went", what, p)
		}
	}
	for p := range after {
		if _, ok := before[p]; !ok {
			t.Errorf("%s: %s was made", what, p)
		}
	}
}

// If the review stops reporting a note covered when a release line names the issue it names (or the
// PR the line names stops being the one it reports), calls a CLAUDE.md line covered when only an
// installed doc line names its PR (a doc names PRs as history too), stops calling a shared setting unclear, calls a note nothing
// covers anything but still needed, lists a note with no swarm-dev word, or reads a note that is a
// link to a key file, this goes red.
func TestScarReviewReportsEachVerdict(t *testing.T) {
	f := scarReviewSetup(t)
	before := f.snapshot(t)
	code, out, errs := f.run(t, scarReviewNotesFix, "--notes", "-")
	if code != 0 || errs != "" {
		t.Fatalf("exit %d, stderr %q", code, errs)
	}
	want := []string{
		"Lead notes on swarm-dev, read on this machine against 9.9.0 and the release notes since 9.8.0; " +
			"no check lines, as this machine holds no install of 9.8.0 to find the docs lines that changed:",
		"  covered: memory:covered.md (Slow local tests): by https://github.com/o/r/pull/80, as both name https://github.com/o/r/issues/77: " +
			"v9.9.0: - Local tests run in the binary (https://github.com/o/r/pull/80), which closes https://github.com/o/r/issues/77.",
		`  unclear: user-claude:2 "- Set queue_minutes to 5 by hand.": may be covered by https://github.com/o/r/pull/81, as both name queue_minutes: ` +
			"v9.9.0: - queue_minutes now defaults to 5 (https://github.com/o/r/pull/81).",
		`  unclear: user-claude:4 "- Retry swarm.sh merge on a network failure: see o/r#90.": may be covered by AGENTS.md:2, as both name https://github.com/o/r/pull/90: ` +
			"- A merge retries its read (https://github.com/o/r/pull/90).",
		"  still needed: memory:needed.md (Restart idle reviewers)",
		"Lead notes: 1 covered, 2 unclear, 0 to check, 1 still needed, of 4 that name swarm-dev (memory notes left out, with no swarm-dev word: 1). " +
			"Delete a covered one: swarm.sh _scar-review delete <id>. Draft an issue for a still-needed one: swarm.sh _scar-review issue <id>.",
	}
	if got := strings.Split(strings.TrimSuffix(out, "\n"), "\n"); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("report:\n%s\nwant:\n%s", out, strings.Join(want, "\n"))
	}
	if strings.Contains(out, "other.md") || strings.Contains(out, "Coffee") || strings.Contains(out, scarReviewKeyMark) {
		t.Errorf("the report lists a note with no swarm-dev word, or the linked key file: %s", out)
	}
	scarReviewSame(t, "the report", before, f.snapshot(t))
	if len(f.host.calls) != 0 {
		t.Errorf("the report ran gh: %q", f.host.calls)
	}
}

// scarReviewWrite writes each file of files, its path under root, making its folders.
func scarReviewWrite(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, body := range files {
		p = filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// If a note that quotes swarm.sh finish, and cites no PR, stops being listed check beside the changed
// docs line that names `finish`, the lead's notes on behaviour the docs now cover are all still needed.
// If a docs line the older version held already counts as changed, a note whose command no changed
// line names (swarm.sh tidy) is listed check too. If two notes that share only a PR number are unclear
// for that alone, a PR they both cite as history reads as a fix. If a flag stops being matched with its
// command, or a word such as review-finished or prose "finish" counts as the command, the line names
// the wrong thing. If the review takes a folder beside the install as the old version when its
// plugin.json names another, or stops taking the notes' from as --since, or --since takes a path, it
// compares the wrong docs. Each goes red here.
func TestScarReviewChecksNotesByBehaviour(t *testing.T) {
	f := scarReviewSetup(t)
	agents := "# AGENTS.md\n- A merge retries its read (https://github.com/o/r/pull/90).\n- `swarm.sh tidy` closes empty panes.\n"
	scarReviewWrite(t, f.root, map[string]string{
		"9.8.0/.claude-plugin/plugin.json": `{"version": "9.8.0"}`,
		"9.8.0/AGENTS.md":                  agents,
		"9.8.0/docs/running.md":            "# Running\nNothing here names a PR.\n",
		"9.7.0/.claude-plugin/plugin.json": `{"version": "9.6.0"}`,
		"9.7.0/AGENTS.md":                  "# AGENTS.md\n",
		"plugin/AGENTS.md":                 agents + "- When builds finish, review-finished is logged.\n",
		"plugin/docs/running.md": "# Running\nNothing here names a PR.\n- `finish <slug>` moves the epic file to `done/`.\n" +
			"- `swarm.sh merge --release` refuses a patch with no fix.\n",
	})
	scarReviewWrite(t, f.memory, map[string]string{
		"finish.md":  "---\nname: Finish emptied epics by hand\n---\nOnce an epic's stories are gone, run `swarm.sh finish <slug>` myself.\n",
		"tidy.md":    "---\nname: Tidy hourly\n---\nRun swarm.sh tidy by hand each hour.\n",
		"share-a.md": "---\nname: Slow retry\n---\nswarm-dev retries slowly; see o/r#90.\n",
		"share-b.md": "---\nname: Docs PR\n---\nswarm-dev's docs PR was o/r#90.\n",
		"release.md": "---\nname: Patch releases\n---\nswarm.sh merge --release refuses a patch: bump by hand.\n",
	})
	code, out, errs := f.run(t, "", "--since", "9.8.0")
	if code != 0 || errs != "" {
		t.Fatalf("exit %d, stderr %q", code, errs)
	}
	want := []string{
		"Lead notes on swarm-dev, read on this machine against 9.9.0's docs alone (no release notes were given); " +
			"check lines name the docs lines changed since 9.8.0:",
		"  check: memory:finish.md (Finish emptied epics by hand): read docs/running.md:3, as both name swarm.sh finish: " +
			"- `finish <slug>` moves the epic file to `done/`.",
		"  check: memory:release.md (Patch releases): read docs/running.md:4, as both name swarm.sh merge --release: " +
			"- `swarm.sh merge --release` refuses a patch with no fix.",
		`  check: user-claude:4 "- Retry swarm.sh merge on a network failure: see o/r#90.": read docs/running.md:4, as both name swarm.sh merge: ` +
			"- `swarm.sh merge --release` refuses a patch with no fix.",
		"  still needed: memory:covered.md (Slow local tests)",
		"  still needed: memory:needed.md (Restart idle reviewers)",
		"  still needed: memory:share-a.md (Slow retry)",
		"  still needed: memory:share-b.md (Docs PR)",
		"  still needed: memory:tidy.md (Tidy hourly)",
		`  still needed: user-claude:2 "- Set queue_minutes to 5 by hand."`,
		"Lead notes: 0 covered, 0 unclear, 3 to check, 6 still needed, of 9 that name swarm-dev (memory notes left out, with no swarm-dev word: 1). " +
			"Delete a covered one: swarm.sh _scar-review delete <id>. Draft an issue for a still-needed one: swarm.sh _scar-review issue <id>.",
	}
	if got := strings.TrimSuffix(out, "\n"); got != strings.Join(want, "\n") {
		t.Errorf("report:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}

	code, out, _ = f.run(t, scarReviewNotesFix, "--notes", "-", "--upgrade")
	for _, line := range []string{
		"Lead notes on swarm-dev, read on this machine against 9.9.0 and the release notes since 9.8.0; check lines name the docs lines changed since 9.8.0:\n",
		"\n  covered: memory:covered.md: by https://github.com/o/r/pull/80",
		"\n  check: memory:finish.md: read docs/running.md:3, as both name swarm.sh finish: ",
	} {
		if code != 0 || !strings.Contains(out, line) {
			t.Errorf("--notes with no --since: exit %d, stdout %q; want %q, the notes' from taken as --since", code, out, line)
		}
	}

	for _, since := range []string{"9.7.0", "9.6.0"} {
		code, out, _ = f.run(t, "", "--since", since)
		if code != 0 || !strings.Contains(out, "; no check lines, as this machine holds no install of "+since+" to find the docs lines that changed:\n") ||
			strings.Contains(out, "  check: ") {
			t.Errorf("--since %s, a folder whose plugin.json names another version or no folder: exit %d, stdout %q; want no check lines, saying why", since, code, out)
		}
	}
	for _, args := range [][]string{{"--since", "../9.8.0"}, {"--since"}, {"--since", "9.8.0", "delete", "memory:tidy.md"}} {
		if code, _, errs := f.run(t, "", args...); code != exitUsage || !strings.Contains(errs, scarReviewUsage) {
			t.Errorf("%q: exit %d, stderr %q; want it refused with the usage", args, code, errs)
		}
	}
}

// If --upgrade prints a note's name or a line's text, upgrade's log keeps a copy of the lead's private
// notes; if it stops printing nothing when no note or line names swarm-dev, an upgrade prints an empty
// report in the middle of its block; if the report stops saying it read no release notes, or why it has
// no check lines, a report against the docs alone reads as one against a release, or as one where no
// note matched a changed docs line. Each goes red here.
func TestScarReviewUpgradeFormAndNoNotes(t *testing.T) {
	f := scarReviewSetup(t)
	code, out, _ := f.run(t, scarReviewNotesFix, "--notes", "-", "--upgrade")
	if code != 0 || !strings.Contains(out, "  covered: memory:covered.md: by https://github.com/o/r/pull/80") ||
		!strings.Contains(out, "\n  unclear: user-claude:2: may be covered by") || !strings.Contains(out, "swarm.sh _scar-review shows each one's text.") {
		t.Errorf("--upgrade: exit %d, stdout %q; want each by its id", code, out)
	}
	for _, private := range []string{"Slow local tests", "Restart idle reviewers", "Set queue_minutes to 5 by hand", "Retry swarm.sh merge on a network"} {
		if strings.Contains(out, private) {
			t.Errorf("--upgrade printed %q, a note's own text: %s", private, out)
		}
	}
	for _, p := range []string{filepath.Join(f.config, "CLAUDE.md"), filepath.Join(f.memory, "covered.md"), filepath.Join(f.memory, "needed.md")} {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
	if code, out, _ := f.run(t, scarReviewNotesFix, "--notes", "-", "--upgrade"); code != 0 || out != "" {
		t.Errorf("--if-any with no swarm-dev note: exit %d, stdout %q; want 0 and nothing", code, out)
	}
	code, out, _ = f.run(t, "")
	if code != 0 || !strings.HasPrefix(out, "Lead notes on swarm-dev, read on this machine against 9.9.0's docs alone (no release notes were given); "+
		"no check lines, as no older version was named (--since <version>):\n") ||
		!strings.Contains(out, "Lead notes: 0 covered, 0 unclear, 0 to check, 0 still needed, of 0 that name swarm-dev (memory notes left out, with no swarm-dev word: 1). ") {
		t.Errorf("no notes and no release notes: exit %d, stdout %q", code, out)
	}
}

// If delete stops asking first, deletes on a no or an empty answer, keeps no copy, keeps a copy that
// differs from the note, leaves the note's line in MEMORY.md, or takes out a CLAUDE.md line other than
// the one it showed, this goes red.
func TestScarReviewDeleteAsksAndKeepsACopy(t *testing.T) {
	f := scarReviewSetup(t)
	note := filepath.Join(f.memory, "covered.md")
	noteText, _ := os.ReadFile(note)
	indexText, _ := os.ReadFile(filepath.Join(f.memory, "MEMORY.md"))
	for _, answer := range []string{"", "n\n", "nope\n"} {
		before := f.snapshot(t)
		code, out, _ := f.run(t, answer, "delete", "memory:covered.md")
		if code != 0 || !strings.Contains(out, "  | "+strings.Split(string(noteText), "\n")[3]) || !strings.Contains(out, "Delete it?") ||
			!strings.Contains(out, "Left "+note+" as it was.") {
			t.Errorf("answer %q: exit %d, stdout %q; want the note shown, the question, and left as it was", answer, code, out)
		}
		scarReviewSame(t, "a no to delete", before, f.snapshot(t))
	}
	code, out, errs := f.run(t, "y\n", "delete", "memory:covered.md")
	copies := filepath.Join(f.project, ".swarm", "scar-review")
	kept := scarReviewCopy(t, copies, "20261209-100000-memory-covered.md.")
	keptIndex := scarReviewCopy(t, copies, "20261209-100000-MEMORY.md-before-covered.md.")
	if code != 0 || !strings.Contains(out, "Deleted "+note+"; its copy is "+kept+".") {
		t.Fatalf("a yes: exit %d, stdout %q, stderr %q", code, out, errs)
	}
	if _, err := os.Stat(note); !os.IsNotExist(err) {
		t.Errorf("a yes left the note: %v", err)
	}
	if got, _ := os.ReadFile(kept); string(got) != string(noteText) {
		t.Errorf("the copy holds %q, want the note as it was, %q", got, noteText)
	}
	if got, _ := os.ReadFile(filepath.Join(f.memory, "MEMORY.md")); string(got) != "- [Coffee](other.md) — coffee\n" {
		t.Errorf("MEMORY.md after: %q, want only the other note's line", got)
	}
	if got, _ := os.ReadFile(keptIndex); string(got) != string(indexText) {
		t.Errorf("MEMORY.md's copy holds %q, want %q", got, indexText)
	}

	claude := filepath.Join(f.config, "CLAUDE.md")
	claudeText, _ := os.ReadFile(claude)
	if code, out, _ := f.run(t, "yes\n", "delete", "user-claude:2"); code != 0 || !strings.Contains(out, "Took line 2 out of "+claude) {
		t.Fatalf("a yes for a line: exit %d, stdout %q", code, out)
	}
	if got, _ := os.ReadFile(claude); string(got) != "# Mine\n- Always run the tests.\n- Retry swarm.sh merge on a network failure: see o/r#90.\n" {
		t.Errorf("CLAUDE.md after: %q, want line 2 alone gone", got)
	}
	if got, _ := os.ReadFile(scarReviewCopy(t, copies, "20261209-100000-user-claude-2.")); string(got) != string(claudeText) {
		t.Errorf("CLAUDE.md's copy holds %q, want %q", got, claudeText)
	}
	if code, _, errs := f.run(t, "y\n", "delete", "memory:other.md"); code != exitUsage || !strings.Contains(errs, "no note or line memory:other.md names swarm-dev") {
		t.Errorf("a note with no swarm-dev word: exit %d, stderr %q; want it refused", code, errs)
	}
}

// scarReviewCopy is the one copy in copies whose name starts with prefix. It fails t when there is
// not exactly one, or when the copy is readable by anyone but its owner.
func scarReviewCopy(t *testing.T, copies, prefix string) string {
	t.Helper()
	entries, _ := os.ReadDir(copies)
	var found []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), prefix) {
			found = append(found, filepath.Join(copies, e.Name()))
		}
	}
	if len(found) != 1 {
		t.Fatalf("copies starting %q in %s: %q, want one", prefix, copies, found)
	}
	if info, err := os.Stat(found[0]); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the copy %s: %v, mode %v; want 0600, as the note may be private", found[0], err, info.Mode().Perm())
	}
	return found[0]
}

// scarReviewLinkTo starts a scarReviewEditing text that swaps the file for a link to the rest.
const scarReviewLinkTo = "link:"

// scarReviewEditing is a stdin that, at its first read, writes text to path, as another session that
// edits a note while delete asks, and then answers yes.
type scarReviewEditing struct {
	t          *testing.T
	path, text string
	done       bool
}

func (e *scarReviewEditing) Read(p []byte) (int, error) {
	if e.done {
		return 0, io.EOF
	}
	e.done = true
	var err error
	if target, ok := strings.CutPrefix(e.text, scarReviewLinkTo); ok {
		if err = os.Remove(e.path); err == nil {
			err = os.Symlink(target, e.path)
		}
	} else {
		err = os.WriteFile(e.path, []byte(e.text), 0o644)
	}
	if err != nil {
		e.t.Fatal(err)
	}
	return copy(p, "y\n"), nil
}

// If delete stops checking that a note is still the one it showed, a yes deletes text the user never
// saw; if a project CLAUDE.md that is a symlink is read, a project can point the review at any file.
// Either way this goes red.
func TestScarReviewDeleteRefusesAChangedNoteAndAProjectLink(t *testing.T) {
	f := scarReviewSetup(t)
	note := filepath.Join(f.memory, "covered.md")
	edited := "---\nname: Slow local tests\n---\nswarm-dev: a newer line the user has not seen.\n"
	var out, errs bytes.Buffer
	c := &call{args: []string{"delete", "memory:covered.md"}, stdin: &scarReviewEditing{t: t, path: note, text: edited},
		stdout: &out, stderr: &errs, store: store.Files{}, frame: frame{home: f.home, project: f.project, board: filepath.Join(f.project, "board")}}
	d := scarReviewDeps{host: f.host, repo: f.git, getenv: func(k string) string { return map[string]string{envClaudeConfig: f.config}[k] },
		now: func() time.Time { return time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC) }}
	if code := scarReviewCmd(c, d); code != scarReviewFailed || !strings.Contains(errs.String(), "changed while it asked; nothing was copied or deleted") {
		t.Errorf("a note edited while it asked: exit %d, stderr %q; want it refused", code, errs.String())
	}
	if got, _ := os.ReadFile(note); string(got) != edited {
		t.Errorf("the edited note now holds %q, want %q", got, edited)
	}
	out.Reset()
	errs.Reset()
	c.stdin = &scarReviewEditing{t: t, path: note, text: scarReviewLinkTo + filepath.Join(f.root, "id_key.pem")}
	if code := scarReviewCmd(c, d); code != scarReviewFailed || !strings.Contains(errs.String(), "is no longer a regular file; nothing was read or deleted") {
		t.Errorf("a note swapped for a link while it asked: exit %d, stderr %q; want it refused", code, errs.String())
	}
	claude := filepath.Join(f.config, "CLAUDE.md")
	c.args = []string{"delete", "user-claude:4"}
	c.stdin = &scarReviewEditing{t: t, path: claude, text: scarReviewLinkTo + filepath.Join(f.root, "id_key.pem")}
	errs.Reset()
	if code := scarReviewCmd(c, d); code != scarReviewFailed || !strings.Contains(errs.String(), "line 4 of "+claude+" changed while it asked; nothing was copied or deleted") {
		t.Errorf("the user's CLAUDE.md retargeted while it asked: exit %d, stderr %q; want it refused", code, errs.String())
	}
	copies := filepath.Join(f.project, ".swarm", "scar-review")
	entries, _ := os.ReadDir(copies)
	if len(entries) != 0 {
		t.Errorf("a refused delete kept copies: %v", entries)
	}
	if err := os.Remove(claude); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if b, _ := os.ReadFile(filepath.Join(copies, e.Name())); strings.Contains(string(b), scarReviewKeyMark) {
			t.Errorf("the linked key file was copied to %s", e.Name())
		}
	}

	secret := filepath.Join(f.root, "outside.txt")
	if err := os.WriteFile(secret, []byte("swarm-dev "+scarReviewKeyMark+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(f.project, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	if _, out, _ := f.run(t, ""); strings.Contains(out, "project-claude") || strings.Contains(out, scarReviewKeyMark) {
		t.Errorf("a project CLAUDE.md that links outside was read: %s", out)
	}
	if err := os.Remove(filepath.Join(f.project, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.project, "CLAUDE.md"), []byte("- Use swarm.sh next.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, out, _ := f.run(t, ""); !strings.Contains(out, `still needed: project-claude:1 "- Use swarm.sh next."`) {
		t.Errorf("a plain project CLAUDE.md was not read: %s", out)
	}
}

// If the board's words lose the board at the project's root (board_dir = .) or one outside the
// project, a note that names only the board is skipped: this goes red.
func TestScarReviewBoardWords(t *testing.T) {
	for _, c := range []struct {
		project, board string
		want           []string
	}{
		{"/p", "/p/board", []string{"/p/board/stories/", "board/stories/", "/p/board/epics/", "board/epics/"}},
		{"/p", "/p", []string{"/p/stories/", "stories/", "/p/epics/", "epics/"}},
		{"/p", "/elsewhere/b", []string{"/elsewhere/b/stories/", "/elsewhere/b/epics/"}},
	} {
		if got := scarReviewBoard(c.project, c.board); strings.Join(got, " ") != strings.Join(c.want, " ") {
			t.Errorf("scarReviewBoard(%q, %q) = %q, want %q", c.project, c.board, got, c.want)
		}
	}
}

// If issue stops showing the draft first, files it on a no or an empty answer, sends anything to gh
// before a yes, files it on another repo, or drops the note's text from the body it files, this goes
// red. It also goes red if the body's temp file is left behind.
func TestScarReviewIssueFilesOnlyOnAYes(t *testing.T) {
	f := scarReviewSetup(t)
	for _, answer := range []string{"", "n\n"} {
		before := f.snapshot(t)
		code, out, _ := f.run(t, answer, "issue", "memory:covered.md")
		if code != 0 || !strings.Contains(out, "Title: A lead still works around this in swarm-dev 9.9.0: Slow local tests") ||
			!strings.Contains(out, "> swarm-dev's tests are slow here") || !strings.Contains(out, "Not filed: nothing left this machine.") {
			t.Errorf("answer %q: exit %d, stdout %q; want the draft shown and nothing filed", answer, code, out)
		}
		scarReviewSame(t, "a no to issue", before, f.snapshot(t))
	}
	if len(f.host.calls) != 0 {
		t.Fatalf("gh ran before a yes: %q", f.host.calls)
	}
	before := f.snapshot(t)
	code, out, errs := f.run(t, "y\n", "issue", "memory:covered.md")
	if code != 0 || !strings.Contains(out, "Filed: https://github.com/o/r/issues/500") {
		t.Fatalf("a yes: exit %d, stdout %q, stderr %q", code, out, errs)
	}
	if len(f.host.calls) != 1 || len(f.host.bodies) != 1 {
		t.Fatalf("gh calls %q, want one issue create", f.host.calls)
	}
	got := f.host.calls[0]
	want := []string{"api", "--method", "POST", "--hostname", "github.com", "repos/o/r/issues", "--input"}
	if len(got) != len(want)+1 || strings.Join(got[:len(want)], "\x00") != strings.Join(want, "\x00") {
		t.Errorf("gh ran %q, want %q and the request file", got, want)
	}
	if strings.Contains(strings.Join(got, " "), "Slow local tests") || strings.Contains(strings.Join(got, " "), scarReviewSecret) {
		t.Errorf("gh's arguments carry the note's text, which a process listing shows: %q", got)
	}
	var req struct{ Title, Body string }
	if err := json.Unmarshal([]byte(f.host.bodies[0]), &req); err != nil ||
		req.Title != "A lead still works around this in swarm-dev 9.9.0: Slow local tests" ||
		!strings.Contains(req.Body, "> swarm-dev's tests are slow here; https://github.com/o/r/issues/77 tracks it. "+scarReviewSecret) {
		t.Errorf("the request filed: %q (%v), want the title and the note quoted", f.host.bodies[0], err)
	}
	scarReviewSame(t, "a filed issue", before, f.snapshot(t))
}

// If any form of _scar-review sends a note's text out of the machine other than through the issue a
// yes files (to gh before a yes, or to git), or the report or a no writes it to a file, this goes
// red: the note's text is seen only on stdout.
func TestScarReviewSendsNoNoteText(t *testing.T) {
	f := scarReviewSetup(t)
	before := f.snapshot(t)
	runs := [][]string{{"--notes", "-"}, {"delete", "memory:covered.md"}, {"issue", "memory:covered.md"}}
	for _, args := range runs {
		_, out, errs := f.run(t, scarReviewNotesFix, args...)
		if strings.Contains(errs, scarReviewSecret) {
			t.Errorf("%q wrote the note's text on stderr: %q", args, errs)
		}
		if args[0] != "--notes" && !strings.Contains(out, scarReviewSecret) {
			t.Errorf("%q did not show the note on stdout: %q", args, out)
		}
	}
	scarReviewSame(t, "the report and a no", before, f.snapshot(t))
	if len(f.host.calls) != 0 {
		t.Errorf("gh ran with no yes: %q", f.host.calls)
	}
	for _, c := range f.git.calls {
		if strings.Contains(strings.Join(c, " "), scarReviewSecret) {
			t.Errorf("git was given the note's text: %q", c)
		}
	}
}

// scarReviewBrokenOut is a stdout whose every write fails, as one on a full disk.
type scarReviewBrokenOut struct{}

func (scarReviewBrokenOut) Write([]byte) (int, error) {
	return 0, errors.New("no space left on device")
}

// If issue or delete takes a piped yes when the note or draft it shows could not be written, a note
// the user never saw is filed or deleted: this goes red.
func TestScarReviewFailsClosedWhenItCannotShow(t *testing.T) {
	f := scarReviewSetup(t)
	before := f.snapshot(t)
	for _, args := range [][]string{{"issue", "memory:covered.md"}, {"delete", "memory:covered.md"}} {
		var errs bytes.Buffer
		c := &call{args: args, stdin: strings.NewReader("y\n"), stdout: scarReviewBrokenOut{}, stderr: &errs, store: store.Files{},
			frame: frame{home: f.home, project: f.project, board: filepath.Join(f.project, "board")}}
		d := scarReviewDeps{host: f.host, repo: f.git, getenv: func(k string) string { return map[string]string{envClaudeConfig: f.config}[k] },
			now: time.Now}
		if code := scarReviewCmd(c, d); code != scarReviewFailed || !strings.Contains(errs.String(), "failed, so nothing was") {
			t.Errorf("%q with a broken stdout: exit %d, stderr %q; want it to stop", args, code, errs.String())
		}
	}
	if len(f.host.calls) != 0 {
		t.Errorf("gh ran though the draft was never shown: %q", f.host.calls)
	}
	scarReviewSame(t, "a broken stdout", before, f.snapshot(t))
}

// If the review stops listing the executable scripts in the memory folder (a folder below it too) and
// the project's .swarm/, stops naming the command that now does a script's job (by its name, or by its
// first comment), suggests a command for a script whose job it does not know (benchmark-api.sh and
// unlock-keychain.sh share a word with a job, but do another), lists a file with no
// execute bit, a dot name or a link to a key file, or prints nothing under --upgrade when only scripts
// are there to list, this goes red.
func TestScarReviewListsScripts(t *testing.T) {
	f := scarReviewSetup(t)
	scripts := map[string]string{
		filepath.Join(f.memory, "lock-steward.sh"):                 "#!/bin/sh\nrm -r \"$1\"\n",
		filepath.Join(f.memory, "tidy-photos.sh"):                  "#!/bin/sh\n# Resize the holiday photos.\n",
		filepath.Join(f.memory, "tools", "q"):                      "#!/bin/sh\n\n# List the PRs stuck in review.\ngh pr list\n",
		filepath.Join(f.project, ".swarm", "time-tests"):           "#!/bin/sh\n",
		filepath.Join(f.project, ".swarm", ".hidden-lock-steward"): "#!/bin/sh\n",
		filepath.Join(f.memory, "benchmark-api.sh"):                "#!/bin/sh\n# Benchmark the project's API.\n",
		filepath.Join(f.memory, "unlock-keychain.sh"):              "#!/bin/sh\n# Unlock the login keychain.\n",
		filepath.Join(f.project, ".swarm", "measure"):              "#!/bin/sh\n# Measure the queue of jobs.\n",
	}
	for p, body := range scripts {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(f.memory, "unlock.txt"), []byte("not run\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(f.root, "id_key.pem"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(f.root, "id_key.pem"), filepath.Join(f.memory, "lock-reap.sh")); err != nil {
		t.Fatal(err)
	}
	code, out, errs := f.run(t, "")
	if code != 0 || errs != "" {
		t.Fatalf("exit %d, stderr %q", code, errs)
	}
	var got []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "  script: ") {
			got = append(got, l)
		}
	}
	want := []string{
		"  script: memory/benchmark-api.sh: no known job, so no suggestion",
		"  script: memory/lock-steward.sh: a lock steward, a job swarm-dev now does: board-lock-stale (v0.41.0): " +
			"a board lock whose writer died is broken at the next take, and swarm.sh unblock stops after 3 minutes. Delete it once the user agrees.",
		"  script: memory/tidy-photos.sh: no known job, so no suggestion",
		"  script: memory/tools/q: a queue lister, a job swarm-dev now does: swarm.sh next and swarm.sh status, " +
			"with their unmerged:, queued: and stuck: lines. Delete it once the user agrees.",
		"  script: memory/unlock-keychain.sh: no known job, so no suggestion",
		"  script: .swarm/measure: no known job, so no suggestion",
		"  script: .swarm/time-tests: a timing script, a job swarm-dev now does: swarm.sh optimise, " +
			"which suggests a test cap and stack_on_clash from measured waits. Delete it once the user agrees.",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("script lines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !strings.Contains(out, "Scripts: 3 of 7 do a job swarm-dev now does. ") {
		t.Errorf("the last line does not count the scripts: %s", out)
	}
	for _, p := range []string{filepath.Join(f.config, "CLAUDE.md"), filepath.Join(f.memory, "covered.md"), filepath.Join(f.memory, "needed.md")} {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
	if code, out, _ := f.run(t, "", "--upgrade"); code != 0 || !strings.Contains(out, "\n  script: memory/tidy-photos.sh: no known job") {
		t.Errorf("--upgrade with scripts and no swarm-dev note: exit %d, stdout %q; want the scripts listed", code, out)
	}
}
