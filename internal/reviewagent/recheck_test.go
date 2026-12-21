package reviewagent

import (
	"testing"
	"time"
)

// Each Recheck case's output, calls and files are bash's, as bash.txt records them: a pass, with and without
// handled points, one after a fast-forward, each argument and pane refusal, and each CI exit.
func TestRecheckMatchesBash(t *testing.T) { atheadReplayAll(t, "recheck") }

// The base read and CI each run within the bound: RecheckBound by default, else
// SWARM_RECHECK_CI_SECONDS.
func TestRecheckBounds(t *testing.T) {
	for secs, want := range map[string]time.Duration{"": RecheckBound, "5": 5 * time.Second, "0": time.Second} {
		t.Run("secs="+secs, func(t *testing.T) {
			for _, c := range atheadCases(t) {
				if c.name != "recheck-pass" {
					continue
				}
				c.kv["secs"] = secs
				_, r := atheadReplay(t, c)
				for _, left := range []time.Duration{r.infoLeft, r.ciLeft} {
					if left > want || left <= want-5*time.Second {
						t.Errorf("a read had %v left, not about %v", left, want)
					}
				}
			}
		})
	}
}
