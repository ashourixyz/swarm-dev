package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	writeExecutable(t, gpg, baseUnionTestGPG)
	refsGit(t, clone, "config", "gpg.format", "openpgp")
	refsGit(t, clone, "config", "gpg.program", gpg)
	return w
}
