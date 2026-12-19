package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The _base-union entry in-process, over a bare origin at <root>/o/r.git and its clone <root>/r, which
// repos_dir (<root>) names for o/r: PR 7's head adds a row to docs/port/x.tsv, and main adds another.
// internal/merge's union_test.go holds the rules; these hold what the entry reads, prints and exits.

// baseUnionTestGPG is the clone's signer: it reads the data and prints a signature.
const baseUnionTestGPG = "#!/bin/sh\ncat > /dev/null\necho '[GNUPG:] SIG_CREATED D 1 8 00 1 STUB' >&2\n" +
	"printf -- '-----BEGIN PGP SIGNATURE-----\\n\\nc3R1Yg==\\n-----END PGP SIGNATURE-----\\n'\n"

// baseUnionTestHost is a gh double that says whether PR 7's branch is a fork's, and logs each call.
type baseUnionTestHost struct {
	cross string
	calls *[]string
}

func (h baseUnionTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, strings.Join(args, " "))
	return iface.GhResult{Stdout: []byte(`{"isCrossRepository": ` + h.cross + `}`)}
}

// baseUnionTestWorld is the root, the origin, the project and PR 7's head.
type baseUnionTestWorld struct{ root, origin, proj, head string }

func baseUnionTestSetup(t *testing.T) baseUnionTestWorld {
	t.Helper()
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "t",
		"GIT_AUTHOR_EMAIL": "t@t.invalid", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t.invalid"} {
		t.Setenv(k, v)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := baseUnionTestWorld{root: root, origin: filepath.Join(root, "o", "r.git"), proj: filepath.Join(root, "proj")}
	work, clone := filepath.Join(root, "w"), filepath.Join(root, "r")
	for _, d := range []string{w.origin, work, w.proj} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	refsGit(t, w.origin, "init", "-q", "--bare")
	refsGit(t, w.proj, "init", "-q")
	refsGit(t, work, "init", "-q", "-b", "main")
	put := func(rows string) string {
		if err := os.MkdirAll(filepath.Join(work, "docs", "port"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(work, "docs", "port", "x.tsv"), []byte(rows), 0o644); err != nil {
			t.Fatal(err)
		}
		refsGit(t, work, "add", "-A")
		refsGit(t, work, "commit", "-q", "-m", rows)
		return refsGit(t, work, "rev-parse", "HEAD")
	}
	put("a\n")
	refsGit(t, work, "checkout", "-q", "-b", "pr")
	w.head = put("a\np\n")
	refsGit(t, work, "checkout", "-q", "main")
	put("a\nm\n")
	refsGit(t, work, "push", "-q", w.origin, "main", "pr:refs/heads/story/s", "pr:refs/pull/7/head")
	refsGit(t, root, "clone", "-q", w.origin, clone)
	gpg := filepath.Join(root, "gpg")
	if err := os.WriteFile(gpg, []byte(baseUnionTestGPG), 0o700); err != nil {
		t.Fatal(err)
	}
	refsGit(t, clone, "config", "gpg.format", "openpgp")
	refsGit(t, clone, "config", "gpg.program", gpg)
	return w
}

// baseUnionTestRun runs the entry in-process over w's project, repos_dir w.root, with stdin and gh
// saying cross, and gives its exit, stdout, stderr and gh's calls.
func baseUnionTestRun(t *testing.T, w baseUnionTestWorld, stdin io.Reader, cross string, args ...string) (int, string, string, []string) {
	t.Helper()
	var out, errs bytes.Buffer
	var calls []string
	c := &call{args: args, stdin: stdin, stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: w.proj, settings: []setting{{key: reposDirKey, value: w.root}}}}
	code := baseUnionEntry(c, prFetchRepo, baseUnionTestHost{cross: cross, calls: &calls})
	return code, out.String(), errs.String(), calls
}

// _base-union prints `union: <new> <file>` for the merge it pushed and exits 0, the brief's trailers
// from its stdin at the end of the commit's message; a fork's PR prints why on stdout alone and exits 1.
func TestBaseUnionEntryPrints(t *testing.T) {
	w := baseUnionTestSetup(t)
	trailer := "Co-Authored-By: Test Bot <bot@example.com>"
	code, out, errs, calls := baseUnionTestRun(t, w, strings.NewReader(trailer+"\n"), "true", "o/r", "7", w.head, "main", "story/s", "60", "60")
	if want := "the PR's branch is in a fork, not o/r, so merge does not push to it\n"; code != 1 || out != want || errs != "" || len(calls) != 1 {
		t.Errorf("a fork's PR: exit %d, stdout %q, stderr %q, calls %q; want exit 1, stdout %q and one gh call", code, out, errs, calls, want)
	}

	code, out, errs, calls = baseUnionTestRun(t, w, strings.NewReader(trailer+"\n"), "false", "o/r", "7", w.head, "main", "story/s", "60", "60")
	at := refsGit(t, w.origin, "rev-parse", "story/s")
	if want := "union: " + at + " docs/port/x.tsv\n"; code != 0 || out != want || errs != "" || at == w.head {
		t.Errorf("exit %d, stdout %q, stderr %q; want exit 0 and stdout %q, a new head", code, out, errs, want)
	}
	if want := "pr view 7 --repo o/r --json isCrossRepository"; strings.Join(calls, "|") != want {
		t.Errorf("gh calls %q, want %q", calls, want)
	}
	if msg := refsGit(t, w.origin, "log", "-1", "--format=%B", at); !strings.HasSuffix(msg, "\n\n"+trailer) {
		t.Errorf("message %q does not end with the trailer from stdin", msg)
	}
}

// A wrong number of arguments, a <pr> that is no digits, a <fetch wait> that is a deadline or a <moved
// wait> that is no whole number exits 1 with one line on stderr, nothing on stdout and no gh call.
func TestBaseUnionEntryUsage(t *testing.T) {
	w := baseUnionTestWorld{root: t.TempDir()}
	for name, args := range map[string][]string{
		"six arguments":     {"o/r", "7", "h", "main", "story/s", "60"},
		"a pr of no digits": {"o/r", "7x", "h", "main", "story/s", "60", "60"},
		"a moved wait 1.5":  {"o/r", "7", "h", "main", "story/s", "60", "1.5"},
		"a fetch deadline":  {"o/r", "7", "h", "main", "story/s", "@9999999999", "60"},
	} {
		code, out, errs, calls := baseUnionTestRun(t, w, strings.NewReader(""), "false", args...)
		if code != 1 || out != "" || !strings.HasPrefix(errs, "swarm: _base-union") || strings.Count(errs, "\n") != 1 || len(calls) != 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, calls %q; want exit 1 and one line on stderr", name, code, out, errs, calls)
		}
	}
}
