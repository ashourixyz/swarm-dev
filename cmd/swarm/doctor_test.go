package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// If the PATH lookup starts counting swarm-dev's gh shim as gh, a folder or a file with no execute bit
// as a program, or stops reading past the first folder, doctor says ok for a program that cannot run,
// and this goes red.
func TestOnPath(t *testing.T) {
	root := t.TempDir()
	shim, plain, later := filepath.Join(root, "gh-shim"), filepath.Join(root, "plain"), filepath.Join(root, "later")
	for _, d := range []string{shim, plain, later, filepath.Join(plain, "adir")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, mode := range map[string]os.FileMode{
		filepath.Join(shim, "gh"):          0o755,
		filepath.Join(plain, "noexec"):     0o644,
		filepath.Join(later, "herdr"):      0o755,
		filepath.Join(later, "python3"):    0o700,
		filepath.Join(later, "notthere-x"): 0o755,
	} {
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	path := strings.Join([]string{"", shim, plain, later}, string(os.PathListSeparator))
	for name, want := range map[string]bool{"gh": false, "noexec": false, "adir": false, "herdr": true, "python3": true, "claude": false} {
		if got := onPath(store.Files{}, path, name); got != want {
			t.Errorf("onPath(%q) = %v, want %v", name, got, want)
		}
	}
}

// If doctor starts taking an argument, so a typo such as --fix reads as a fix it never makes, this
// goes red. The call fails before any probe, printing nothing on stdout.
func TestDoctorArguments(t *testing.T) {
	got := runFixture(t, handoff("", ""), "", "doctor", "--fix")
	if got.code != exitUsage || got.stdout != "" || len(got.writes) != 0 {
		t.Errorf("doctor --fix: code %d, stdout %q, writes %v; want %d and nothing", got.code, got.stdout, got.writes, exitUsage)
	}
}
