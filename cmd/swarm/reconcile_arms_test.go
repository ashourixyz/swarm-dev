package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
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
// or loses what it prints, this goes red. The pull's last stderr line must come back as its why and not
// be printed, with the line before it still printed.
func TestReconcileArmsRunTheirArm(t *testing.T) {
	const whole = "an earlier line\nthe last line\n"
	for _, tc := range []struct {
		name, argv, stderr, why string
		run                     func(c *call) (int, string)
	}{
		{"restack", "[_restack-children][p][https://u/1][https://u/2]", whole, "", func(c *call) (int, string) {
			return reconcileArmsRestack(c, "p", []string{"https://u/1", "https://u/2"}), ""
		}},
		{"pull", "[_pull-board-repo]", "an earlier line\n", "the last line", reconcileArmsPull},
		{"close idle start", "[_close-idle-start][review-a][w:1][4321]", whole, "", func(c *call) (int, string) {
			return reconcileArmsCloseIdleStart(c, "review-a", "w:1", 4321), ""
		}},
		{"green mains", "[_green-mains]", whole, "", func(c *call) (int, string) { return reconcileArmsGreenMains(c), "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := bridgeStub(t, reconcileArmsStub)
			var out, errs bytes.Buffer
			c := bridgeCall(home, &out)
			c.stderr = &errs
			code, why := tc.run(c)
			if code != 3 || why != tc.why || out.String() != "said\n" || errs.String() != tc.stderr {
				t.Errorf("code %d, why %q, stdout %q, stderr %q; want 3, %q, %q, %q",
					code, why, out.String(), errs.String(), tc.why, "said\n", tc.stderr)
			}
			argv, err := os.ReadFile(filepath.Join(home, "bin", "record"))
			if err != nil || string(argv) != tc.argv {
				t.Errorf("the stub was given %s (%v), want %s", argv, err, tc.argv)
			}
		})
	}
}

// If a pull that succeeds gives a why, or keeps back a line it printed on stderr, this goes red.
func TestReconcileArmsPullThatSucceeds(t *testing.T) {
	var out, errs bytes.Buffer
	c := bridgeCall(bridgeStub(t, strings.Replace(reconcileArmsStub, "exit 3", "exit 0", 1)), &out)
	c.stderr = &errs
	code, why := reconcileArmsPull(c)
	if code != 0 || why != "" || errs.String() != "an earlier line\nthe last line\n" {
		t.Errorf("code %d, why %q, stderr %q; want 0, no why and both lines", code, why, errs.String())
	}
}
