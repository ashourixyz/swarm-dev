package plugin

import (
	"fmt"
	"slices"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// InstalledAt is the ID of the plugin that file, Claude Code's installed_plugins.json, says is installed in
// the folder dir, and true. An entry counts when its installPath is dir, matched whole, whatever its scope,
// so its caller asks InstallPath whether the ID's one user entry is that folder too. With no such ID, more
// than one, or a file it cannot read, it gives "", why and false.
func InstalledAt(store iface.Store, file, dir string) (id, why string, ok bool) {
	b, err := store.ReadFile(file)
	v, err := pluginsValue(b, err)
	plugins, isObj := v.(pyjson.Object)
	if err != nil || !isObj {
		return "", fmt.Sprintf("%s could not be read", file), false
	}
	var ids []string
	for _, m := range plugins {
		es, _ := m.Value.([]any) // no list, no entries
		if slices.ContainsFunc(es, func(e any) bool { return isAt(e, dir) }) {
			ids = append(ids, m.Key)
		}
	}
	if len(ids) != 1 {
		return "", fmt.Sprintf("%s has %d plugins installed at %s, not one", file, len(ids), dir), false
	}
	return ids[0], "", true
}

// isAt reports whether e is an object whose installPath is the string dir.
func isAt(e any, dir string) bool {
	obj, _ := e.(pyjson.Object)
	p, _ := obj.Get(installPathKey)
	s, isStr := p.(string)
	return isStr && s == dir
}
