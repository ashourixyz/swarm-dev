package review

import "testing"

// A restart starts the same build's builder again, so a restart line, resumed or fresh, leaves the PR's
// round and its review's start as they were. If Rounds took one for a build start or a findings round, a
// restarted story would get its rounds again, or lose one, and this goes red.
func TestRoundsRestartLine(t *testing.T) {
	const build = "2026-10-01T09:00:00Z\tstory\te1\tw:1\tok\n2026-10-01T09:20:00Z\treview-agent\te1\tw:1\tok\n" +
		"2026-10-01T09:30:00Z\ttell:findings\te1\tw:1\tok\n2026-10-01T09:40:00Z\tclose\te1\tw:1\tok\n"
	for name, log := range map[string]string{
		"before a restart": build,
		"after a resume":   build + "2026-10-02T09:00:00Z\trestart\te1\tw:lead\tok (resumed session sess-e1)\n",
		"after a fresh one": build + "2026-10-02T09:00:00Z\trestart\te1\tw:lead\tok (fresh on opus: no session to resume)" +
			" ~~ version=0.51.2\n",
	} {
		st := roundsStore{files: map[string][]byte{roundsTestEvents: []byte(log)}}
		if round, started := Rounds(st, roundsTestEvents, "e1"); round != 2 || started != 1 {
			t.Errorf("%s: Rounds = %d, %d, want 2, 1", name, round, started)
		}
	}
}
