package agentnames

import (
	"errors"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// builderLists are herdr agent lists, each with the answer bash's builder_state gave for builder-s over
// a state folder whose records name panes w1:p1 and w1:p2, recorded by running its json expression on
// the list: builder-s in an own pane is open; in another project's pane, or another name in an own
// pane, is none; a list that is not JSON, has no result.agents, or holds a non-object before any match
// is unknown; a match before a non-object is open, as any() stops there.
var builderLists = []struct {
	name, list, want string
}{
	{"open", `{"result":{"agents":[{"name":"builder-s","pane_id":"w1:p2"}]}}`, BuilderOpen},
	{"other pane", `{"result":{"agents":[{"name":"builder-s","pane_id":"w9:p1"}]}}`, BuilderNone},
	{"other name", `{"result":{"agents":[{"name":"builder-t","pane_id":"w1:p1"}]}}`, BuilderNone},
	{"pane a number", `{"result":{"agents":[{"name":"builder-s","pane_id":7}]}}`, BuilderNone},
	{"no agents", `{"result":{"agents":[]}}`, BuilderNone},
	{"not json", `herdr: cannot reach the server`, BuilderUnknown},
	{"no result", `{"agents":[]}`, BuilderUnknown},
	{"non-object first", `{"result":{"agents":[5,{"name":"builder-s","pane_id":"w1:p1"}]}}`, BuilderUnknown},
	{"match first", `{"result":{"agents":[{"name":"builder-s","pane_id":"w1:p1"},5]}}`, BuilderOpen},
}

// TestBuilderState holds builder_state's answers inside herdr, over builderLists and a list that fails
// (unknown). With the unknown answers read as none, the not-JSON, no-result and failed-list cases go red.
func TestBuilderState(t *testing.T) {
	state := agentnamesState(t, map[string]string{"t-tab": "w1:p1 builder-s\nw1:p2 builder-t\n"})
	for _, c := range builderLists {
		b := Builder{InHerdr: true, List: func() ([]byte, error) { return []byte(c.list), nil }, State: state, Name: "builder-s"}
		if got := BuilderState(store.Files{}, b); got != c.want {
			t.Errorf("%s: BuilderState = %q, want %q", c.name, got, c.want)
		}
	}
	failed := Builder{InHerdr: true, List: func() ([]byte, error) { return nil, errors.New("exit 1") }, State: state, Name: "builder-s"}
	if got := BuilderState(store.Files{}, failed); got != BuilderUnknown {
		t.Errorf("a failed list: BuilderState = %q, want %q", got, BuilderUnknown)
	}
}

// TestBuilderStateOutsideHerdr holds that outside herdr builder_state is none and herdr is never called,
// even where its list would say open: with the HERDR_ENV check dropped, the call is counted and the
// answer is open.
func TestBuilderStateOutsideHerdr(t *testing.T) {
	state := agentnamesState(t, map[string]string{"t-tab": "w1:p1 builder-s\nw1:p2 builder-t\n"})
	calls := 0
	b := Builder{List: func() ([]byte, error) {
		calls++
		return []byte(builderLists[0].list), nil
	}, State: state, Name: "builder-s"}
	if got := BuilderState(store.Files{}, b); got != BuilderNone || calls != 0 {
		t.Errorf("outside herdr: BuilderState = %q after %d herdr calls, want %q after none", got, calls, BuilderNone)
	}
}
