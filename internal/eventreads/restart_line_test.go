package eventreads

import (
	"os"
	"path/filepath"
	"testing"
)

// A restart starts the same build's builder again, so a restart line, resumed or fresh, leaves the
// build's start where it was. If BuildStarted took one for a start, a restarted build's red heads and
// findings rounds would count from the restart, and this goes red.
func TestRestartLineStartsNoBuild(t *testing.T) {
	const build = "2026-10-01T09:00:00Z\tstory\te1\tw:1\tok\n" +
		"2026-10-01T09:30:00Z\ttell:findings\te1\tw:1\tok\n2026-10-01T09:40:00Z\tclose\te1\tw:1\tok\n"
	const want = "2026-10-01T09:00:00Z"
	for name, log := range map[string]string{
		"before a restart": build,
		"after a resume":   build + "2026-10-02T09:00:00Z\trestart\te1\tw:lead\tok (resumed session sess-e1)\n",
		"after a fresh one": build + "2026-10-02T09:00:00Z\trestart\te1\tw:lead\tok (fresh on opus: no session to resume)" +
			" ~~ version=0.51.2\n",
	} {
		path := filepath.Join(t.TempDir(), "events.tsv")
		if err := os.WriteFile(path, []byte(log), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := BuildStarted(eventreadsDisk{}, path, "e1", "e1"); got != want {
			t.Errorf("%s: BuildStarted = %q, want %q", name, got, want)
		}
	}
}
