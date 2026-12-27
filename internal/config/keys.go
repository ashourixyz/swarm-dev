package config

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/redscaresu/swarm-dev/bin/settings"
)

// key is one setting: its name in the config file, its default, how a value is checked and its row
// in the settings table, as its file in bin/settings/ gives them.
type key struct {
	name  string
	def   string
	check string
	row   string
}

// The checks a setting's file may name. checkOneOf is followed by the words a value may be.
const (
	checkPositive    = "positive"
	checkNonNegative = "non-negative"
	checkOneOf       = "one of "
	checkCode        = "code"
)

// SettingGlob names a setting's file: <NNN>-<key>.
const SettingGlob = "[0-9][0-9][0-9]-*"

// embeddedDir is the folder the built-in files are named under in an error: they come from bin/settings/.
const embeddedDir = "bin/settings"

// The prefixes of a setting file's lines, and of its row, which must name the key.
const (
	defaultPrefix = "default:"
	checkPrefix   = "check:"
	checkLead     = "check: "
	rowPrefix     = "row:"
	rowLead       = "row: "
	rowEnd        = " |"
)

var keyNameRE = regexp.MustCompile(`^[a-z_]+$`)

// keys returns every built-in setting, in bin/settings/' name order, which is CONFIG_KEYS' order.
// It parses them on its first call, not when the package loads, so a bad file in a checkout's
// bin/settings/ (which a rebuilt binary embeds) leaves _settings-load, which reads the files on disk
// and never calls this, free to name the file in one line, where a panic at load would stop every
// entry of the binary first.
var keys = sync.OnceValue(func() []key { return mustParseKeys(settings.Files) })

// mustParseKeys is parseKeys, stopping the program when the files are bad: they are built in, so a
// bad one is a bug that the tests catch first.
func mustParseKeys(files fs.FS) []key {
	ks, err := parseKeys(files)
	if err != nil {
		panic(err)
	}
	return ks
}

// settingFile is one file that SettingGlob matched: its base name, whether it is a regular file
// (its symlinks followed) and its bytes.
type settingFile struct {
	name    string
	regular bool
	data    []byte
}

// parseKeys reads the built-in setting files, as parseSettings does.
func parseKeys(files fs.FS) ([]key, error) {
	names, err := fs.Glob(files, SettingGlob)
	if err != nil {
		return nil, err
	}
	sfs := make([]settingFile, 0, len(names))
	for _, name := range names {
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		sfs = append(sfs, settingFile{name: name, regular: true, data: data})
	}
	return parseSettings(embeddedDir, sfs)
}

// SettingsReader is what ReadSettings needs of the store: iface.Store gives it.
type SettingsReader interface {
	Glob(dir, pattern string) ([]string, error)
	IsFile(path string) bool
	ReadFile(path string) ([]byte, error)
}

// ReadSettings reads every setting file in dir, as bin/lib/config.sh's load_settings once read them in
// bash, and returns what load_settings sets for each (SettingsLines). An error names the file and
// what is wrong with it, as load_settings' die did.
func ReadSettings(st SettingsReader, dir string) (string, error) {
	paths, err := st.Glob(dir, SettingGlob)
	if err != nil {
		return "", err
	}
	sfs := make([]settingFile, 0, len(paths))
	for _, p := range paths {
		sf := settingFile{name: filepath.Base(p), regular: st.IsFile(p)}
		if sf.regular {
			if sf.data, err = st.ReadFile(p); err != nil {
				return "", fmt.Errorf("%s/%s: %w", dir, sf.name, err)
			}
		}
		sfs = append(sfs, sf)
	}
	ks, err := parseSettings(dir, sfs)
	if err != nil {
		return "", err
	}
	return settingsLines(ks), nil
}

// settingsLines is what _settings-load prints for bash: four lines a setting, in name order, its
// name, its default, its check and its row. None of them can hold a newline, since each comes from
// one line of its file.
func settingsLines(ks []key) string {
	var b strings.Builder
	for _, k := range ks {
		b.WriteString(k.name + "\n" + k.def + "\n" + k.check + "\n" + k.row + "\n")
	}
	return b.String()
}

// parseSettings reads files, in name order, as load_settings read them in bash: each line that starts
// `default:` gives the default (one space after the colon dropped), each `check: ` the check and each
// `row: ` the row, a later line over an earlier one. It refuses no files or one that is not a regular
// file, a bad name, a second file for one key, a row that is not the key's table line and a check it
// does not know. dir names the folder in each error.
func parseSettings(dir string, files []settingFile) ([]key, error) {
	noSettings := fmt.Errorf("%s: no settings: each is a file <NNN>-<key>", dir)
	if len(files) == 0 {
		return nil, noSettings
	}
	var ks []key
	for _, f := range files {
		if !f.regular {
			return nil, noSettings
		}
		where := dir + "/" + f.name
		_, name, _ := strings.Cut(f.name, "-")
		if !keyNameRE.MatchString(name) {
			return nil, fmt.Errorf("%s: a setting's name is lowercase letters and _, not '%s'", where, name)
		}
		if slices.ContainsFunc(ks, func(k key) bool { return k.name == name }) {
			return nil, fmt.Errorf("%s: %s has another file in %s", where, name, dir)
		}
		k := key{name: name}
		for _, line := range lines(f.data) {
			if v, ok := strings.CutPrefix(line, defaultPrefix); ok {
				k.def = strings.TrimPrefix(v, " ")
			} else if strings.HasPrefix(line, checkPrefix) {
				k.check = strings.TrimPrefix(line, checkLead)
			} else if strings.HasPrefix(line, rowPrefix) {
				k.row = strings.TrimPrefix(line, rowLead)
			}
		}
		if !rowNamesKey(k.row, name) {
			return nil, fmt.Errorf("%s: its row must be the table's line for %s: | `%s` | <default> | <what it does> |", where, name, name)
		}
		if !knownCheck(k.check) {
			return nil, fmt.Errorf("%s: check must be positive, non-negative, one of <words> or code, not '%s'", where, k.check)
		}
		ks = append(ks, k)
	}
	return ks, nil
}

// rowNamesKey reports whether row is name's line in the settings table, as bash's
// [[ "${row}" == "| \`${key}\` | "*" |" ]] matched it: it starts with the key's first cell and ends
// " |", the two not overlapping.
func rowNamesKey(row, name string) bool {
	lead := "| `" + name + "` | "
	return len(row) >= len(lead)+len(rowEnd) && strings.HasPrefix(row, lead) && strings.HasSuffix(row, rowEnd)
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
	ks := keys()
	names := make([]string, len(ks))
	for i, k := range ks {
		names[i] = k.name
	}
	return names
}

// RemovedKeys returns the removed keys, in REMOVED_KEYS' order.
func RemovedKeys() []string {
	return append([]string(nil), removedKeys...)
}
