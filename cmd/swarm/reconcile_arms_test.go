package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// reconcileArmsStub is a bin/swarm.sh that records its arguments in brackets, says a line on stdout and
// two on stderr, and exits 3.
const reconcileArmsStub = `#!/usr/bin/env bash
printf '[%s]' "$@" > "$(dirname "$0")/record"
echo "said"
echo "an earlier line" >&2
echo "the last line" >&2
exit 3
`

// If a bridge func runs another arm, drops, reorders or joins an argument, changes the arm's exit code
// or loses what it prints, this goes red. The pull has no arm: pull_board_test.go tests it.
func TestReconcileArmsRunTheirArm(t *testing.T) {
	const whole = "an earlier line\nthe last line\n"
	for _, tc := range []struct {
		name, argv string
		run        func(c *call) int
	}{
		{"restack", "[_restack-children][p][https://u/1][https://u/2]", func(c *call) int {
			return reconcileArmsRestack(c, "p", []string{"https://u/1", "https://u/2"})
		}},
		{"close idle start", "[_close-idle-start][review-a][w:1][4321]", func(c *call) int {
			return reconcileArmsCloseIdleStart(c, "review-a", "w:1", 4321)
		}},
		{"green mains", "[_green-mains]", reconcileArmsGreenMains},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := bridgeStub(t, reconcileArmsStub)
			var out, errs bytes.Buffer
			c := bridgeCall(home, &out)
			c.stderr = &errs
			if code := tc.run(c); code != 3 || out.String() != "said\n" || errs.String() != whole {
				t.Errorf("code %d, stdout %q, stderr %q; want 3, %q, %q", code, out.String(), errs.String(), "said\n", whole)
			}
			argv, err := os.ReadFile(filepath.Join(home, "bin", "record"))
			if err != nil || string(argv) != tc.argv {
				t.Errorf("the stub was given %s (%v), want %s", argv, err, tc.argv)
			}
		})
	}
}
