package main

import (
	"reflect"
	"testing"
)

// envOf is a lookupEnv over env alone.
func envOf(env map[string]string) lookupEnv {
	return func(name string) (string, bool) {
		v, ok := env[name]
		return v, ok
	}
}

// TestPaneEnv pins how the pane entries read bash's prefixes. If SWARM_OWN were split on spaces
// alone, the newline and \x1c rows of own_panes's text would read as one pane, and the first check
// goes red. If an unset SWARM_OWN or SWARM_SESSIONS read as empty, an entry would go on with no
// panes or no sessions where the Python fails, and the unset checks go red.
func TestPaneEnv(t *testing.T) {
	set := envOf(map[string]string{envOwn: " w1:p1\nw1:p2\x1cw2:p3  ", envSessions: "[]", envTabs: `{"result":{}}`})
	own, ok := ownPanes(set)
	if want := map[string]bool{"w1:p1": true, "w1:p2": true, "w2:p3": true}; !ok || !reflect.DeepEqual(own, want) {
		t.Errorf("ownPanes = %v, %v; want %v, true", own, ok, want)
	}
	if s, ok := sessionList(set); s != "[]" || !ok {
		t.Errorf("sessionList = %q, %v; want %q, true", s, ok, "[]")
	}
	if got := tabList(set); got != `{"result":{}}` {
		t.Errorf("tabList = %q; want SWARM_TABS as set", got)
	}
	unset := envOf(map[string]string{})
	if own, ok := ownPanes(unset); ok || own != nil {
		t.Errorf("ownPanes with SWARM_OWN unset = %v, %v; want nil, false", own, ok)
	}
	if s, ok := sessionList(unset); ok {
		t.Errorf("sessionList with SWARM_SESSIONS unset = %q, true; want false", s)
	}
	if got := tabList(unset); got != "" {
		t.Errorf("tabList with SWARM_TABS unset = %q; want empty", got)
	}
	// An empty SWARM_OWN is set: no panes, where an unset one fails.
	if own, ok := ownPanes(envOf(map[string]string{envOwn: ""})); !ok || len(own) != 0 {
		t.Errorf("ownPanes with SWARM_OWN empty = %v, %v; want no panes, true", own, ok)
	}
}
