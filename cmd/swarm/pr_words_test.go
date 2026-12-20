package main

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// prWordsBroken is a stdout that takes nothing.
type prWordsBroken struct{}

func (prWordsBroken) Write([]byte) (int, error) { return 0, errors.New("closed pipe") }

// If the entry printed other than the URLs on one line, as the story spells them, or anything for a value
// with none, or exited other than 0, bash's PR_WORDS would hold another list, so this goes red.
func TestPRWordsPrintsTheURLs(t *testing.T) {
	for _, c := range []struct{ value, want string }{
		{"[\"https://GitHub.com/O/r/pull/007\", https://github.com/o/r/pull/8]\n", "https://GitHub.com/O/r/pull/007 https://github.com/o/r/pull/8\n"},
		{"[]\n", ""}, {"", ""},
	} {
		got := runFixture(t, handoff("", ""), c.value, "_pr-words")
		if got.code != 0 || got.stdout != c.want || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("_pr-words on %q: exit %d, stdout %q, stderr %q, writes %q; want exit 0, stdout %q and nothing else",
				c.value, got.code, got.stdout, got.stderr, got.writes, c.want)
		}
	}
}

// If the entry took an argument (the value, say) in silence, it would read an empty stdin as a story with
// no PR, so this goes red.
func TestPRWordsRefusesAnArgument(t *testing.T) {
	got := runFixture(t, handoff("", ""), "", "_pr-words", "[a]")
	// Written out here, not taken from pr_words.go, so a change there goes red.
	want := "swarm: _pr-words takes no argument, the prs: value on stdin, and was given 1 argument(s)\n"
	if got.code != exitUsage || got.stdout != "" || got.stderr != want {
		t.Errorf("exit %d, stdout %q, stderr %q; want %d, nothing, %q", got.code, got.stdout, got.stderr, exitUsage, want)
	}
}

// If the entry exited 0 when stdin failed, or when stdout took no URL, review --head would read a story
// with no PR and miss one it must cover, so this goes red.
func TestPRWordsFailsWhenAStreamFails(t *testing.T) {
	for _, c := range []struct {
		name   string
		stdin  io.Reader
		stdout io.Writer
		want   string
	}{
		{"stdin", iotest.ErrReader(errors.New("input/output error")), io.Discard, "swarm: _pr-words cannot read the value: input/output error\n"},
		{"stdout", strings.NewReader("a"), prWordsBroken{}, "swarm: _pr-words cannot print the URLs: closed pipe\n"},
	} {
		var errs strings.Builder
		code := prWords(&call{stdin: c.stdin, stdout: c.stdout, stderr: &errs, store: store.Files{}})
		if code != 1 || errs.String() != c.want {
			t.Errorf("a failed %s: code %d, stderr %q; want 1, %q", c.name, code, errs.String(), c.want)
		}
	}
}
