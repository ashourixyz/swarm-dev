// Package startretry holds the rules a start's retry reads, moved to Go from bash. tabpane.go is bash's
// tab_pane (bin/lib/build.sh), which the binary's _tab-pane entry (cmd/swarm/tab_pane.go) runs for
// build_story's retry; reviewagent's StartFailed calls TabPane in process.
package startretry

import (
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// TabPaneWait bounds TabPane's one herdr pane list. bash's had none; this is its WORKSPACE_WAIT, 30 s.
const TabPaneWait = 30 * time.Second

// TabPane is tab_pane <tab> <name>: the last pane that tab's records hold under name and that herdr's
// pane list still holds, or "". The records are the file <state>/<tab>, then each <state>/<tab>-<n...>
// (a digit after the dash) in name order, read end to end as cat joined them. A line counts when it
// is two words, cut at spaces and tabs as awk cut it, the second name. It is "" when herdr gives no
// list, or one bash's Python read failed on, before any record is read.
func TabPane(st iface.Store, h iface.Workspaces, state, tab, name string) string {
	out, err := h.PaneList(TabPaneWait)
	if err != nil {
		return ""
	}
	live, err := tabPaneLive(out)
	if err != nil {
		return ""
	}
	pane := ""
	for line := range strings.SplitSeq(string(tabPaneRecords(st, state, tab)), "\n") {
		f := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
		if len(f) == 2 && f[1] == name && live[f[0]] {
			pane = f[0]
		}
	}
	return pane
}

// tabPaneRecords is the bytes of tab's record files, <tab> first and then each <tab>-<digit...> in name
// order; a file that cannot be read adds nothing.
func tabPaneRecords(st iface.Store, state, tab string) []byte {
	paths := []string{state + "/" + tab}
	if entries, err := st.ReadDir(state); err == nil {
		var names []string
		for _, e := range entries {
			n := e.Name()
			if rest, ok := strings.CutPrefix(n, tab+"-"); ok && rest != "" && rest[0] >= '0' && rest[0] <= '9' {
				names = append(names, n)
			}
		}
		sort.Strings(names)
		for _, n := range names {
			paths = append(paths, state+"/"+n)
		}
	}
	var all []byte
	for _, p := range paths {
		if data, err := st.ReadFile(p); err == nil {
			all = append(all, data...)
		}
	}
	return all
}

// tabPaneLive is each pane_id in herdr's pane list, as bash's
// ' '.join(p['pane_id'] for p in d['result']['panes']) read them. It fails where that raised: a list
// that is no JSON, with no result.panes list, or with a pane that is no object or whose pane_id is no
// string. As awk's index(" <live> ", " " $1 " ") matched a word of that join, each space-cut word of an
// id is live.
func tabPaneLive(out []byte) (map[string]bool, error) {
	v, err := pyjson.Decode(out)
	if err != nil {
		return nil, err
	}
	d, _ := v.(pyjson.Object)
	r, _ := d.Get("result")
	ro, _ := r.(pyjson.Object)
	panes, _ := ro.Get("panes")
	list, ok := panes.([]any)
	if !ok {
		return nil, errors.New("no result.panes list")
	}
	live := map[string]bool{}
	for _, p := range list {
		m, _ := p.(pyjson.Object)
		v, _ := m.Get("pane_id")
		id, ok := v.(string)
		if !ok {
			return nil, errors.New("a pane with no pane_id string")
		}
		for w := range strings.SplitSeq(id, " ") {
			live[w] = true
		}
	}
	return live, nil
}
