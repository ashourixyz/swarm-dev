package main

import (
	"os"
	"testing"
)

// _brief-trailers prints the frame's commit_trailers, then the trailers in the file the frame's project
// brief path names, exits 0 and writes nothing; a missing brief names none, and one that cannot be read
// says so. An argument or a frame with no project brief field exits exitUsage. If the entry reads another
// setting or path, or drops a stop, a row goes red.
func TestBriefTrailersEntry(t *testing.T) {
	root := t.TempDir()
	md, locked := root+"/brief.md", root+"/locked.md"
	for path, mode := range map[string]os.FileMode{md: 0o644, locked: 0} {
		if err := os.WriteFile(path, []byte("End with `C-By: c <c@x>` and A-By: a <a@x>.\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	base := []string{"SWARMDEV_HOME=/plugin", "SWARMDEV_PROJECT=/proj", "SWARMDEV_BOARD=/proj/docs",
		"SWARMDEV_CFG_commit_trailers=A-By: a <a@x> ; B-By: b <b@x>"}
	brief := func(path string) []string { return append(base[:len(base):len(base)], "SWARMDEV_PROJECT_BRIEF="+path) }
	config := "A-By: a <a@x>\nB-By: b <b@x>\n"
	for _, c := range []struct {
		name           string
		env            []string
		args           []string
		code           int
		stdout, stderr string
	}{
		{"both", brief(md), nil, 0, config + "C-By: c <c@x>\n", ""},
		{"no brief file", brief(root + "/none.md"), nil, 0, config, ""},
		{"a brief that is a folder", brief(root), nil, 0, config, ""},
		{"a brief it cannot read", brief(locked), nil, 0, config,
			"swarm: could not read " + locked + ": open " + locked + ": permission denied\n"},
		{"an argument", brief(md), []string{"x"}, exitUsage, "", "swarm: _brief-trailers takes no argument, and was given 1\n"},
		{"no project brief field", base, nil, exitUsage, "",
			"swarm: _brief-trailers: SWARMDEV_PROJECT_BRIEF is unset: bin/lib/binary.sh's binary_run sets it on every run, so run this entry through bin/swarm.sh\n"},
	} {
		if c.name == "a brief it cannot read" && os.Geteuid() == 0 {
			continue // root reads any file
		}
		got := runFixture(t, c.env, "", append([]string{"_brief-trailers"}, c.args...)...)
		if got.code != c.code || got.stdout != c.stdout || got.stderr != c.stderr || len(got.writes) != 0 {
			t.Errorf("%s: code %d, stdout %q, stderr %q, writes %v; want %d, %q, %q and no write",
				c.name, got.code, got.stdout, got.stderr, got.writes, c.code, c.stdout, c.stderr)
		}
	}
}
