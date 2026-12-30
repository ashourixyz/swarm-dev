package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// baseMovedTestHead is the head every case compares.
const baseMovedTestHead = "1111111111111111111111111111111111111111"

// baseMovedTestCompareEnv holds the compare's answer the stub gh prints; "hang" hangs it.
const baseMovedTestCompareEnv = "BASE_MOVED_TEST_COMPARE"

// baseMovedTestWorld is a project at <root>/proj, a git repo whose origin is originTestURL, and a stub gh
// first on PATH that logs each call to <root>/gh.log, answers the compare as baseMovedTestCompareEnv
// says and names the origin Acme/Widgets. A hang starts a child sleep, its pid in <root>/children
// (refsChildren), and sleeps.
type baseMovedTestWorld struct{ root, proj, log string }

func baseMovedTestSetup(t *testing.T) baseMovedTestWorld {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	w := baseMovedTestWorld{root: root, proj: filepath.Join(root, "proj"), log: filepath.Join(root, "gh.log")}
	for _, d := range []string{w.proj, filepath.Join(root, "stub")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	refsGit(t, w.proj, "init", "-q")
	refsGit(t, w.proj, "remote", "add", "origin", originTestURL)
	script := "#!/bin/sh\necho \"$*\" >> " + strconv.Quote(w.log) + "\ncase \"$1\" in\n" +
		"  repo) echo '{\"nameWithOwner\":\"Acme/Widgets\"}' ;;\n" +
		"  api) [ \"$" + baseMovedTestCompareEnv + "\" != hang ] || { sleep 30 & echo $! >> " +
		strconv.Quote(filepath.Join(root, refsChildren)) + "; exec sleep 30; }\n" +
		"       echo \"$" + baseMovedTestCompareEnv + "\" ;;\n" +
		"esac\n"
	writeExecutable(t, filepath.Join(root, "stub", "gh"), script)
	t.Setenv("PATH", filepath.Join(root, "stub")+string(os.PathListSeparator)+os.Getenv("PATH"))
	return w
}

// baseMovedTestArgs is the entry's arguments for repo's PR, waits wait, with merged as <merged>.
func baseMovedTestArgs(repo, wait, merged string) []string {
	return []string{repo, baseMovedTestHead, "main", "7", "docs/stories/\ndocs/epics/", wait, "0", merged}
}
