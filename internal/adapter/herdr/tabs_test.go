package herdr

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

// If TabList named no workspace, or another one, close would read the lead's own tabs for a
// conductor whose tab is in its HLD's workspace; if it gave stderr too, the JSON would not parse.
func TestTabListGivesWorkspaceTabs(t *testing.T) {
	log := runnerCallsStub(t, `echo '{"result":{"tabs":[]}}'; echo noise >&2`)
	got, err := Runner{}.TabList("w2")
	if err != nil || string(got) != "{\"result\":{\"tabs\":[]}}\n" {
		t.Errorf("TabList(w2) = %q, %v; want herdr's stdout and no error", got, err)
	}
	b, _ := os.ReadFile(log)
	if argv := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n"); !slices.Equal(argv, []string{"tab", "list", "--workspace", "w2"}) {
		t.Errorf("herdr got %q; want tab list --workspace w2", argv)
	}
}

// If TabList took a failed herdr as a good read, tab_ids would find no tab of the label and close
// would drop a record whose tab is still open.
func TestTabListFailsOnFailedHerdr(t *testing.T) {
	stub(t, "herdr", `echo '{"result":{"tabs":[]}}'; exit 1`)
	if _, err := (Runner{}).TabList("w1"); err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("TabList() on a herdr that exits 1 = %v; want an error that is no cut", err)
	}
}

// If TabList ran herdr without its fixed bound, a hung herdr would hang close.
func TestTabListCutAtFixedBound(t *testing.T) {
	old := panesWait
	panesWait = cutBound
	t.Cleanup(func() { panesWait = old })
	stub(t, "herdr", "exec sleep "+sleepSecs)
	timed(t, "TabList", func() {
		if got, err := (Runner{}).TabList("w1"); !errors.Is(err, context.DeadlineExceeded) || got != nil {
			t.Errorf("TabList() past its bound = %q, %v; want no output and a cut", got, err)
		}
	})
}
