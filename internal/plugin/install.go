package plugin

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// Install's keys in Claude Code's installed_plugins.json: the top level's plugins object, and an entry's
// scope and installPath.
const (
	pluginsKey     = "plugins"
	scopeKey       = "scope"
	installPathKey = "installPath"
)

// userScope is the scope of an install for the user, which Installed and InstallPath count alone.
const userScope = "user"

// idSep parts a plugin ID, <plugin>@<marketplace>, at its first @.
const idSep = "@"

// errUnreadable stands for the exception the Python caught: the file, its JSON or its shape.
var errUnreadable = errors.New("plugin: installed_plugins.json could not be read")

// Installed is bin/swarm.sh's plugin_installed, rule for rule, for a copy whose plugin_id left
// PLUGIN_CACHED as cached says. file is Claude Code's installed_plugins.json and name is this plugin's
// name, the part of PLUGIN before its last @, which the caller passes.
//
// A cached copy reads nothing and gives "", "" and true: PLUGIN stays. Otherwise it gives the one ID
// <name>@<marketplace>, with a marketplace, that has a user entry in file, "" and true. With none (or no
// file), more than one, or a file it cannot read, it gives "", PLUGIN_WHY's line and false. The IDs are
// plugins' keys; one counts when its value is a list holding an object whose scope is the string user.
// The file is read as json.load reads it (pyjson.Decode); a top level with no plugins object cannot be
// read, nor can a folder, while a missing file records no install.
//
// The ID and the line lose their trailing LFs, as bash's $( ) drops them. Two failures of the Python's
// own are not copied: a print of a lone surrogate, which bash read as an empty line, and nesting deeper
// than Python's recursion limit and within pyjson's.
func Installed(store iface.Store, file, name string, cached bool) (id, why string, ok bool) {
	if cached {
		return "", "", true
	}
	run := fmt.Sprintf("run claude plugin update %s@<marketplace> for the install you mean", name)
	ids, err := userInstalls(store, file, name)
	if err != nil {
		return "", trimLF(fmt.Sprintf("%s could not be read: %s", file, run)), false
	}
	switch len(ids) {
	case 1:
		return trimLF(ids[0]), "", true
	case 0:
		return "", trimLF(fmt.Sprintf("%s records no user install of %s: %s", file, name, run)), false
	}
	updates := make([]string, len(ids))
	for i, id := range ids {
		updates[i] = "claude plugin update " + id
	}
	return "", trimLF(fmt.Sprintf("%s records %d user installs of %s (%s): run %s", file, len(ids), name,
		strings.Join(ids, ", "), strings.Join(updates, " or "))), false
}

// userInstalls is the sorted IDs in file of name's installs with a user entry: none for a missing file,
// and errUnreadable for any other failure. Go's byte order is Python's code point order, a lone
// surrogate's WTF-8 included.
func userInstalls(store iface.Store, file, name string) ([]string, error) {
	b, err := store.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	v, err := pluginsValue(b, err)
	if err != nil {
		return nil, err
	}
	plugins, isObj := v.(pyjson.Object)
	if !isObj {
		return nil, errUnreadable
	}
	var ids []string
	for _, m := range plugins {
		plugin, market, _ := strings.Cut(m.Key, idSep)
		if plugin != name || market == "" {
			continue
		}
		if es, isList := m.Value.([]any); isList && hasUser(es) {
			ids = append(ids, m.Key)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

// hasUser reports whether es holds a user entry.
func hasUser(es []any) bool {
	return slices.ContainsFunc(es, isUser)
}

// isUser reports whether e is an object whose scope is the string user, as the Python's
// isinstance(e, dict) and e.get("scope") == "user".
func isUser(e any) bool {
	obj, isObj := e.(pyjson.Object)
	if !isObj {
		return false
	}
	scope, _ := obj.Get(scopeKey)
	s, isStr := scope.(string)
	return isStr && s == userScope
}

// InstallPath is bin/swarm.sh's installed_path, rule for rule: the installPath of the one user entry
// under plugins[id] in file, Claude Code's installed_plugins.json, and true; or the line it printed
// why not, and false. id matches a key exactly, and no version folder is guessed.
//
// The four lines: the file could not be read (missing, a folder, not JSON as json.load reads it, or
// shaped so the Python raised); it has no user entries, or more than one; or the one has no installPath
// that is a non-empty string. Python's `id in plugins` is copied for each type plugins may be: an
// object's key, a list's equal string element, a string's substring; for a list or a string that holds
// id the index then raised, and for any other type the `in` did. An entry value that is an object or a
// string iterates to no entries; one that is no list, object or string raised. The path loses its
// trailing LFs, as bash's $( ) drops them.
func InstallPath(store iface.Store, file, id string) (string, bool) {
	unreadable := fmt.Sprintf("%s could not be read", file)
	b, err := store.ReadFile(file)
	plugins, err := pluginsValue(b, err)
	if err != nil {
		return unreadable, false
	}
	es, err := entriesFor(plugins, id)
	if err != nil {
		return unreadable, false
	}
	var users []pyjson.Object
	for _, e := range es {
		if isUser(e) {
			users = append(users, e.(pyjson.Object))
		}
	}
	if len(users) != 1 {
		count := "no"
		if len(users) > 0 {
			count = fmt.Sprint(len(users))
		}
		return trimLF(fmt.Sprintf("%s has %s user entries for %s", file, count, id)), false
	}
	p, _ := users[0].Get(installPathKey)
	if s, isStr := p.(string); isStr && s != "" {
		return trimLF(s), true
	}
	return trimLF(fmt.Sprintf("the user entry for %s in %s has no installPath", id, file)), false
}

// pluginsValue is the plugins value of the file text b, which a read gave with err, whatever its type:
// errUnreadable when the read failed, b is not JSON, or its top level is no object with a plugins key.
func pluginsValue(b []byte, err error) (any, error) {
	if err != nil {
		return nil, errUnreadable
	}
	top, err := pyjson.Decode(b)
	if err != nil {
		return nil, errUnreadable
	}
	obj, isObj := top.(pyjson.Object)
	if !isObj {
		return nil, errUnreadable
	}
	v, has := obj.Get(pluginsKey)
	if !has {
		return nil, errUnreadable
	}
	return v, nil
}

// entriesFor is the Python's `es = d["plugins"][pid] if pid in d["plugins"] else []`, then its
// iteration of es, for plugins of each type: the items it iterates, or errUnreadable where it raised.
// Only a list's items can be entries, so an object's keys and a string's characters come back as none.
func entriesFor(plugins any, id string) ([]any, error) {
	switch p := plugins.(type) {
	case pyjson.Object:
		v, has := p.Get(id)
		if !has {
			return nil, nil
		}
		switch es := v.(type) {
		case []any:
			return es, nil
		case pyjson.Object, string:
			return nil, nil
		}
		return nil, errUnreadable
	case []any:
		if slices.Contains(p, any(id)) {
			return nil, errUnreadable
		}
		return nil, nil
	case string:
		if strings.Contains(p, id) {
			return nil, errUnreadable
		}
		return nil, nil
	}
	return nil, errUnreadable
}

// trimLF drops s's trailing LFs, as bash's $( ) does to what it captures.
func trimLF(s string) string {
	return strings.TrimRight(s, "\n")
}
