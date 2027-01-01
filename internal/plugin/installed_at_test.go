package plugin

import (
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// TestInstalledAt: the ID is that of the one plugin whose installPath is the folder. If the path were matched
// by its start, or a second ID, a wrong type or a file that cannot be read were taken for an answer, a case
// goes red.
func TestInstalledAt(t *testing.T) {
	const dir = "/c/pre/swarm-dev/1.2"
	entry := func(scope, path string) string { return `{"scope": "` + scope + `", "installPath": "` + path + `"}` }
	for _, c := range []struct{ name, plugins, id, why string }{
		{"one entry", `{"o@m": [` + entry("user", "/c/o") + `], "s@pre": [` + entry("user", dir) + `]}`, "s@pre", ""},
		{"a second entry of the ID", `{"s@pre": [` + entry("user", "/c/o") + `, ` + entry("project", dir) + `]}`, "s@pre", ""},
		{"a path that starts as the folder's", `{"s@pre": [` + entry("user", dir+".3") + `]}`, "", "has 0 plugins installed at " + dir},
		{"a path the folder's starts as", `{"s@pre": [` + entry("user", "/c/pre/swarm-dev/1") + `]}`, "", "has 0 plugins"},
		{"two IDs", `{"s@m": [` + entry("user", dir) + `], "s@pre": [` + entry("user", dir) + `]}`, "", "has 2 plugins"},
		{"values of another type", `{"a": 1, "b": {"installPath": "` + dir + `"}, "c": ["` + dir + `", {"installPath": ["` + dir + `"]}, {}]}`, "", "has 0 plugins"},
		{"no object of plugins", `["` + dir + `"]`, "", "could not be read"},
		{"no JSON", `{`, "", "could not be read"},
		{"no file", "", "", "could not be read"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := installedFile{}
			if c.plugins != "" {
				text := `{"version": 2, "plugins": ` + c.plugins + `}`
				f.Text = &text
			}
			file := installPut(t, f)
			id, why, ok := InstalledAt(store.Files{}, file, dir)
			if id != c.id || ok != (c.id != "") || (why == "") != ok || !strings.Contains(why, c.why) {
				t.Errorf("InstalledAt gives %q, %q, %t; want %q and %q in why", id, why, ok, c.id, c.why)
			}
			if !ok && !strings.HasPrefix(why, file+" ") {
				t.Errorf("why does not start with the file: %q", why)
			}
		})
	}
}
