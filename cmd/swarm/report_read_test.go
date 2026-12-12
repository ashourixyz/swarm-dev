package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/reportcache"
)

// reportReadGh is a gh stub for these tests: a repo view names o/r1, and r1's PR list has one PR.
const reportReadGh = `#!/bin/sh
case "$1 $2" in
  "repo view") echo o/r1 ;;
  "pr list") [ "$4" = o/r1 ] && echo "1 abc story/s1" ;;
  *) exit 1 ;;
esac
`

// If the detached form did not run a chain's list with the origin's answer, or did not keep it, the
// report's own read of r1's list would find nothing kept and ask gh again: this goes red.
func TestReportReadFillKeepsAChainsList(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(reportReadGh), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := t.TempDir()
	list := []string{"gh", "pr", "list", "-R"}
	args := []string{dir, keptAge, reportcache.Separator, "gh", "repo", "view", "https://github.com/o/r1", reportcache.Then}
	args = append(append(args, list...), reportcache.Answer)
	var out, errs bytes.Buffer
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}}
	if code := reportReadFill(c, c.args); code != 0 || out.String() != "1 abc story/s1\n" {
		t.Fatalf("fill = exit %d, %q (stderr %q); want exit 0, r1's list", code, out.String(), errs.String())
	}
	out.Reset()
	kept := &call{
		args:  append([]string{dir, keptAge, pollSeparator}, append(list, "o/r1")...),
		stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
	}
	if code := reportReads(kept); code != 0 || out.String() != "1 abc story/s1\n" {
		t.Errorf("kept form after the fill = exit %d, %q; want exit 0, r1's list", code, out.String())
	}
}
