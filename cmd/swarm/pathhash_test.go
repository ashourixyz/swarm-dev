package main

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// pathHashRun runs the entry with args, its stdout out, and gives its exit code and stderr.
func pathHashRun(out *strings.Builder, args ...string) (int, string) {
	var errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: out, stderr: &errs, store: store.Files{}}
	return pathHash(c), errs.String()
}

// If the entry printed a newline after the digits, bash's $(path_hash) would hide it but a caller that
// read the raw bytes would not; if it hashed another argument, or printed nothing, a conductor name would
// change. Each want is what `printf '%s' <dir> | cksum` gives, as bash's path_hash printed it.
func TestPathHashPrintsTheDigitsAlone(t *testing.T) {
	for _, tc := range []struct{ dir, want string }{
		{"/Users/a/Work/app", "2640d6"},
		{"/Users/b/Work/app-71", "008384"},
		{"", "ffffff"},
	} {
		var out strings.Builder
		code, errs := pathHashRun(&out, tc.dir)
		if code != 0 || out.String() != tc.want || errs != "" {
			t.Errorf("_path-hash %q: code %d, stdout %q, stderr %q; want 0, %q, nothing", tc.dir, code, out.String(), errs, tc.want)
		}
	}
}

// With a wrong number of arguments the entry stops in one line with exitUsage and prints no digits.
func TestPathHashArgumentCount(t *testing.T) {
	for _, args := range [][]string{{}, {"/a", "/b"}} {
		var out strings.Builder
		code, errs := pathHashRun(&out, args...)
		// Written out here, not taken from pathhash.go, so a change there goes red.
		want := "swarm: _path-hash takes <dir>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if code != exitUsage || out.String() != "" || errs != want {
			t.Errorf("_path-hash %q: code %d, stdout %q, stderr %q; want %d, nothing, %q", args, code, out.String(), errs, exitUsage, want)
		}
	}
}

// pathHashBrokenOut is a stdout that takes nothing.
type pathHashBrokenOut struct{}

func (pathHashBrokenOut) Write([]byte) (int, error) { return 0, errors.New("closed pipe") }

// If the entry exited 0 when stdout took no digits, bash would read an empty hash as a good one and
// build a conductor name with none, so this goes red.
func TestPathHashFailsWhenStdoutFails(t *testing.T) {
	var errs strings.Builder
	c := &call{args: []string{"/a"}, stdin: strings.NewReader(""), stdout: pathHashBrokenOut{}, stderr: &errs, store: store.Files{}}
	if code := pathHash(c); code != exitUsage || errs.String() != "swarm: _path-hash cannot write the hash: closed pipe\n" {
		t.Errorf("code %d, stderr %q; want %d and the write's line", code, errs.String(), exitUsage)
	}
}
