package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// stuckKindsNet is a stub network: it answers when up, and logs each address it is asked to reach.
type stuckKindsNet struct {
	up    bool
	asked []string
}

func (n *stuckKindsNet) Reach(addr string, _ time.Duration) error {
	n.asked = append(n.asked, addr)
	if n.up {
		return nil
	}
	return errors.New("dial tcp: lookup: no such host")
}

// stuckKindsRun runs _stuck-kinds on one read file per pane text, against net.
func stuckKindsRun(t *testing.T, net *stuckKindsNet, panes ...string) string {
	t.Helper()
	dir := t.TempDir()
	var args []string
	for i, p := range panes {
		f := filepath.Join(dir, "@"+string(rune('1'+i)))
		if err := os.WriteFile(f, []byte(p), 0o600); err != nil {
			t.Fatal(err)
		}
		args = append(args, f)
	}
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}}
	if code := stuckKinds(c, net, func(string) string { return "" }); code != 0 || errs.String() != "" {
		t.Fatalf("_stuck-kinds: exit %d, stderr %q", code, errs.String())
	}
	return out.String()
}

// If _stuck-kinds reads a network error stop as outage while the network is down, misses it once the
// network answers, dials more than once a run, or dials for a pane with no such stop, these go red.
func TestStuckKindsOutage(t *testing.T) {
	enotfound := "⏺ Running the tests.\n⏺ API Error: Can't reach the API server (ENOTFOUND)\n\n────────\n❯ \n────────\n"
	idle := "⏺ Done.\n\n────────\n❯ \n────────\n"
	down := &stuckKindsNet{}
	if got := stuckKindsRun(t, down, enotfound, idle, enotfound); got != "api-error\n-\napi-error\n" || len(down.asked) != 1 {
		t.Errorf("the network down: printed %q after %d dials; want api-error, -, api-error after 1", got, len(down.asked))
	}
	up := &stuckKindsNet{up: true}
	if got := stuckKindsRun(t, up, enotfound, idle, enotfound); got != "outage\n-\noutage\n" ||
		strings.Join(up.asked, " ") != "api.anthropic.com:443" {
		t.Errorf("the network up: printed %q after dials %q; want outage, -, outage after one to api.anthropic.com:443", got, up.asked)
	}
	none := &stuckKindsNet{up: true}
	if got := stuckKindsRun(t, none, idle); got != "-\n" || len(none.asked) != 0 {
		t.Errorf("no network stop: printed %q after %d dials; want - after none", got, len(none.asked))
	}
}
