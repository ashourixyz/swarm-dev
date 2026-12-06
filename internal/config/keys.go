package config

import (
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/bin/settings"
)

// key is one setting: its name in the config file, its default and how a value is checked, as its
// file in bin/settings/ gives them.
type key struct {
	name  string
	def   string
	check string
}

// The checks a setting's file may name. checkOneOf is followed by the words a value may be.
const (
	checkPositive    = "positive"
	checkNonNegative = "non-negative"
	checkOneOf       = "one of "
	checkCode        = "code"
)

// settingGlob names a setting's file: <NNN>-<key>.
const settingGlob = "[0-9][0-9][0-9]-*"

var keyNameRE = regexp.MustCompile(`^[a-z_]+$`)

// keys is every setting, in bin/settings/' name order, which is CONFIG_KEYS' order.
var keys = mustParseKeys(settings.Files)

// mustParseKeys is parseKeys, stopping the program when the files are bad: they are built in, so a
// bad one is a bug that the tests catch first.
func mustParseKeys(files fs.FS) []key {
	ks, err := parseKeys(files)
	if err != nil {
		panic(err)
	}
	return ks
}

// parseKeys reads every setting file in files as bin/swarm.sh's load_settings reads it: each line
// that starts `default:` gives the default (one space after the colon dropped), each `check: ` the
// check, a later line over an earlier one. It refuses a bad name, a second file for one key and a
// check it does not know.
func parseKeys(files fs.FS) ([]key, error) {
	names, err := fs.Glob(files, settingGlob)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("bin/settings: no settings: each is a file <NNN>-<key>")
	}
	var ks []key
	for _, file := range names {
		_, name, _ := strings.Cut(file, "-")
		if !keyNameRE.MatchString(name) {
			return nil, fmt.Errorf("bin/settings/%s: a setting's name is lowercase letters and _, not '%s'", file, name)
		}
		if slices.ContainsFunc(ks, func(k key) bool { return k.name == name }) {
			return nil, fmt.Errorf("bin/settings/%s: %s has another file in bin/settings", file, name)
		}
		data, err := fs.ReadFile(files, file)
		if err != nil {
			return nil, err
		}
		k := key{name: name}
		for _, line := range lines(data) {
			if v, ok := strings.CutPrefix(line, "default:"); ok {
				k.def = strings.TrimPrefix(v, " ")
			} else if strings.HasPrefix(line, "check:") {
				k.check = strings.TrimPrefix(line, "check: ")
			}
		}
		if !knownCheck(k.check) {
			return nil, fmt.Errorf("bin/settings/%s: check must be positive, non-negative, one of <words> or code, not '%s'", file, k.check)
		}
		ks = append(ks, k)
	}
	return ks, nil
}

// knownCheck reports whether check is one a setting's file may name.
func knownCheck(check string) bool {
	switch check {
	case checkPositive, checkNonNegative, checkCode:
		return true
	}
	return strings.HasPrefix(check, checkOneOf) && len(check) > len(checkOneOf)
}

// removedKeys are the keys an older swarm-dev read, in REMOVED_KEYS' order: a config that sets one
// still loads, with a warning, whatever its value.
var removedKeys = []string{"pr_per", "finished", "review_bot", "keep_panes"}

// silentKey was removed with lessons; a config that sets it loads with no warning, whatever its value.
const silentKey = "lessons_file"

// Keys returns every setting's name, in CONFIG_KEYS' order.
func Keys() []string {
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = k.name
	}
	return names
}

// RemovedKeys returns the removed keys, in REMOVED_KEYS' order.
func RemovedKeys() []string {
	return append([]string(nil), removedKeys...)
}
