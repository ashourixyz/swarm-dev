package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// If bridgeDetached started its copy from argv[0], which bin/swarm.sh's exec sets to swarm.sh, a name no
// folder on this PATH holds, the read would not run and this goes red.
func TestReportReadRunAsSwarmSh(t *testing.T) {
	t.Parallel()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	tellMust(t, os.Mkdir(filepath.Join(root, "bin"), 0o755))
	writeExecutable(t, filepath.Join(root, "bin", "gh"), reportReadGh)
	cmd := exec.Command(self, "_report-read", root, "20", pollSeparator, "gh", "repo", "view", "https://github.com/o/r1")
	cmd.Args[0] = "swarm.sh"
	cmd.Dir, cmd.Env = root, mainEnv(root, "PATH="+root+"/bin:/usr/bin:/bin")
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		t.Fatalf("%v, stderr %q; want the read", err, exit.Stderr)
	}
	if err != nil || string(out) != "o/r1\n" {
		t.Errorf("printed %q (%v), want o/r1", out, err)
	}
}
