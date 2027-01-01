package main

// The tests of swarm.sh wait-github over a clock of its own (waitGithub).

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// If the wait ended before the mark, the rerun would meet the same refusal; if it ran on past it, or waited
// for no mark, the review would stand still; if it missed a mark another command moved on, it would end early.
func TestWaitGithub(t *testing.T) {
	start := time.Unix(1700000000, 0)
	const none = "no wait: .swarm/gh-graphql-spent names no GraphQL reset ahead\n"
	for _, c := range []struct {
		name string
		mark time.Duration // how far ahead the mark is, 0 for none
		move time.Duration // how far ahead another command moves it during the first nap, 0 for none
		want time.Duration // how long the wait takes
		says string
	}{
		{name: "a mark ahead", mark: 20 * time.Minute, want: 20*time.Minute + waitGithubSlack,
			says: "waited until 2023-11-14T22:33:20Z, when GitHub's GraphQL budget was to reset: run the command again\n"},
		{name: "a mark moved on meanwhile", mark: time.Minute, move: 20 * time.Minute, want: 20*time.Minute + waitGithubSlack,
			says: "waited until 2023-11-14T22:33:20Z, when GitHub's GraphQL budget was to reset: run the command again\n"},
		{name: "no mark", says: none},
		{name: "a mark that has passed", mark: -time.Minute, says: none},
		{name: "a mark over an hour ahead", mark: 2 * time.Hour, says: none},
	} {
		t.Run(c.name, func(t *testing.T) {
			proj, now, out := t.TempDir(), start, bytes.Buffer{}
			put := func(ahead time.Duration) {
				path := filepath.Join(proj, waitGithubFile)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(strconv.FormatInt(start.Add(ahead).Unix(), 10)+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if c.mark != 0 {
				put(c.mark)
			}
			run := &call{stdout: &out, stderr: &out, frame: frame{project: proj}, store: store.Files{}}
			code := waitGithub(context.Background(), run, func() time.Time { return now }, func(_ context.Context, d time.Duration) {
				if c.move != 0 && now.Equal(start) {
					put(c.move)
				}
				now = now.Add(d)
			})
			if code != 0 || now.Sub(start) != c.want || out.String() != c.says {
				t.Errorf("exit %d after %s: %q; want 0 after %s: %q", code, now.Sub(start), out.String(), c.want, c.says)
			}
		})
	}
}
