package codexstart

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The tab prefixes of a planning tab, whose agents write their answers under .swarm/: scope-<epic>
// (plan-epic's) and plan-<hld> (plan-hld's).
const (
	scopeTab = "scope-"
	planTab  = "plan-"
)

// markMode is the mode Mark makes a mark with, before the umask, as touch makes a file.
const markMode = 0o666

// OutDir is where tab's agents write their answers, as bash's codex_out_dir gave it:
// <project>/.swarm/<epic> for scope-<epic> and <project>/.swarm/<hld> for plan-<hld>, joined as text
// so a path is never cleaned. Empty for any other tab, and for a bare scope- or plan-.
func OutDir(project, tab string) string {
	for _, prefix := range []string{scopeTab, planTab} {
		if rest, ok := strings.CutPrefix(tab, prefix); ok && rest != "" {
			return project + "/.swarm/" + rest
		}
	}
	return ""
}

// MarkPath is the start mark Mark writes for agent name in tab: <OutDir>/started/<name>. Empty when
// there is none: a tab with no OutDir, or a name that is no file name (empty, holding a /, or starting
// with a dot).
func MarkPath(project, tab, name string) string {
	dir := OutDir(project, tab)
	if dir == "" || name == "" || strings.Contains(name, "/") || strings.HasPrefix(name, ".") {
		return ""
	}
	return dir + "/started/" + name
}

// Mark writes MarkPath's mark through store, as bash's plan_mark touched it: its folder made as mkdir
// -p makes it, then the mark made empty, or emptied, so its time is this start's. The mark is the
// attempt's own record of the agents it starts, which the plan lines read beside the tab record. It
// writes nothing where MarkPath is empty, and returns the os error of the step that failed.
func Mark(store iface.Store, project, tab, name string) error {
	path := MarkPath(project, tab, name)
	if path == "" {
		return nil
	}
	if err := store.MkdirAll(path[:strings.LastIndex(path, "/")]); err != nil {
		return err
	}
	return store.WriteFilePerm(path, nil, markMode)
}

// untrustedValue is the trust_level value that marks a project untrusted in codex's config.toml.
const untrustedValue = `"untrusted"`

// trustKey is the key under a [projects."<root>"] table that holds its trust level.
const trustKey = "trust_level"

// Distrusts reports whether config, the text of codex's config.toml, marks root untrusted, as bash's
// codex_distrusts read it with awk: a line in the table [projects."<root>"] (its header compared with
// its leading and trailing space dropped) that starts, after any space, with trust_level, any space,
// =, any space and "untrusted". A line that starts with [ after any space starts the next table.
// root is compared as given; start_agent passes no root holding a quote, backslash or control
// character.
func Distrusts(config, root string) bool {
	want := `[projects."` + root + `"]`
	table := ""
	for line := range strings.SplitSeq(config, "\n") {
		rest := strings.TrimLeft(line, space)
		if strings.HasPrefix(rest, "[") {
			table = strings.TrimRight(rest, space)
			continue
		}
		if table == want && untrusted(rest) {
			return true
		}
	}
	return false
}

// untrusted reports whether rest, a line with its leading space dropped, sets trust_level to
// "untrusted": the key, any space, =, any space, then the quoted value, whatever follows it.
func untrusted(rest string) bool {
	v, ok := strings.CutPrefix(rest, trustKey)
	if !ok {
		return false
	}
	v, ok = strings.CutPrefix(strings.TrimLeft(v, space), "=")
	return ok && strings.HasPrefix(strings.TrimLeft(v, space), untrustedValue)
}
