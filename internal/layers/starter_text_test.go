package layers

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// starterTextFolders hold the shell that stays, the starter and the hooks. Each folder of
// starterTextData is data the binary embeds, not code.
var (
	starterTextFolders = []string{"bin", "hooks"}
	starterTextData    = []string{"bin/settings", "bin/sections", "bin/readonly"}
)

// starterTextFiles are files the walk must read, so one that reads the wrong folder cannot pass.
var starterTextFiles = []string{"bin/swarm.sh", "bin/binary.sh", "bin/gh-shim/gh", "hooks/merge-guard.sh", "hooks/hooks.json"}

// The one call of a banned program that stays: the time limit on the release download, which runs before
// there is a binary to do it in Go, as macOS has no timeout(1). It is matched on its whole text, so
// another program behind the same options fails.
const (
	starterTextKeptFile = "bin/binary.sh"
	starterTextKeptCall = `perl -MPOSIX=WNOHANG -e 'my ($g, $t) = (shift, shift);`
)

// The reasons starterTextFaults gives, each with its fix.
const (
	starterTextProgram = "names a program the starter and the hooks may not run: write it in Go"
	starterTextWait    = "a call that can wait forever: make it from the binary, with a deadline"
	starterTextStatus  = "reads an agent's state from herdr: the binary reads it from the agent's session"
	starterTextRegex   = "=~ with an expansion outside quotes: quote it, or end the line with # loose-match: ok <reason>"
	starterTextGlob    = "a glob that holds an expansion: compare whole words, or end the line with # loose-match: ok <reason>"
)

// starterTextBans are the banned words. A ban with shell set reads shell files alone: hooks.json has
// timeouts and matchers of its own. The ["'}]* takes the end of a "${GH:-gh}" command word.
var starterTextBans = []struct {
	why   string
	shell bool
	word  *regexp.Regexp
}{
	{starterTextProgram, false, regexp.MustCompile(`(?:^|[^\w.-])(?:python[0-9.]*|[gm]?awk|sed|perl|curl|[ef]?grep)(?:[^\w-]|$)`)},
	{starterTextWait, true, regexp.MustCompile(`\bgh["'}]*\s+run\b|\bagent\s+wait\b|\bwait-output\b|--wait(?:[^\w-]|$)`)},
	{starterTextStatus, true, regexp.MustCompile(`agent_status|\bherdr["'}]*\s+agent\s+read\b`)},
}

var (
	starterTextShebang   = regexp.MustCompile(`^#!.*[/ ](?:ba)?sh(?:\s|$)`)
	starterTextQuoted    = regexp.MustCompile(`\\.|'[^']*'|"(?:\\.|[^"\\])*"`)
	starterTextExpansion = regexp.MustCompile(`\$[{(\w@*#?]`)
	starterTextOK        = regexp.MustCompile(`(?:^|\s)#\s*loose-match:\s*ok\s+\S`)
	starterTextRegexEnd  = regexp.MustCompile(`\s(?:\]\]|&&|\|\|)`) // what ends the regex after a =~
	starterTextCompare   = regexp.MustCompile(`\s(?:==|!=|=)\s+((?:\\.|'[^']*'|"(?:\\.|[^"\\])*"|\$\{[^}]*\}|[^\s'"\\])+)`)
	starterTextNoExpand  = regexp.MustCompile(`\\.|'[^']*'`)
	starterTextNoGlob    = regexp.MustCompile(`\\.|'[^']*'|"(?:\\.|[^"\\])*"|\$\{[^}]*\}`)
	// *" ${n} "* finds a whole word of a spaced list, and "${dir}/"* or "${x}:"* a prefix that ends at a separator.
	starterTextExactGlob = regexp.MustCompile(`^(?:\*" (?:\\.|[^"\\])* "\*|"(?:\\.|[^"\\])*[/:]"\*)$`)
)

// starterTextFaults is why each line of the file name, by its slash path, fails: "<path>:<line>: <why>:
// <line>" each. A comment line is skipped, but for a #! on the first. A line that ends in \ is read with
// the next one, at the first one's number.
func starterTextFaults(name, text string) []string {
	shell := strings.HasSuffix(name, ".sh") || starterTextShebang.MatchString(text)
	lines := strings.Split(text, "\n")
	var faults []string
	for i := 0; i < len(lines); i++ {
		at, line := i+1, lines[i]
		if strings.HasPrefix(strings.TrimSpace(line), "#") && (i > 0 || !strings.HasPrefix(line, "#!")) {
			continue
		}
		for strings.HasSuffix(line, `\`) && i+1 < len(lines) {
			i++
			line = strings.TrimSuffix(line, `\`) + " " + lines[i]
		}
		for _, why := range starterTextLine(name, line, shell) {
			faults = append(faults, fmt.Sprintf("%s:%d: %s: %s", name, at, why, strings.TrimSpace(line)))
		}
	}
	return faults
}

// starterTextLine is why one line of the file name fails.
func starterTextLine(name, line string, shell bool) []string {
	var why []string
	if name == starterTextKeptFile {
		line = strings.Replace(line, starterTextKeptCall, "", 1)
	}
	for _, ban := range starterTextBans {
		if (shell || !ban.shell) && ban.word.MatchString(line) {
			why = append(why, ban.why)
		}
	}
	bare := starterTextQuoted.ReplaceAllString(line, `""`)
	if !shell || starterTextOK.MatchString(bare) {
		return why
	}
	if slices.ContainsFunc(strings.Split(bare, "=~")[1:], func(rest string) bool {
		return starterTextExpansion.MatchString(starterTextRegexEnd.Split(rest, 2)[0])
	}) {
		why = append(why, starterTextRegex)
	}
	if slices.ContainsFunc(starterTextCompare.FindAllStringSubmatch(line, -1), func(m []string) bool { return starterTextLooseGlob(m[1]) }) {
		why = append(why, starterTextGlob)
	}
	return why
}

// starterTextLooseGlob reports whether word, the right side of a comparison, has a * outside quotes and
// an expansion, in none of the two exact forms.
func starterTextLooseGlob(word string) bool {
	return strings.Contains(starterTextNoGlob.ReplaceAllString(word, ""), "*") &&
		starterTextExpansion.MatchString(starterTextNoExpand.ReplaceAllString(word, "")) &&
		!starterTextExactGlob.MatchString(word)
}

// TestStarterText reads the shell that stays, every file under bin/ and hooks/ but the data folders and
// *.md. If one names a program the Go port took out, waits on gh or herdr, reads herdr's word for an
// agent, or matches a regex or glob built from a variable, this goes red, naming its file and line.
func TestStarterText(t *testing.T) {
	root, _ := moduleRoot(t)
	var read []string
	for _, folder := range starterTextFolders {
		err := filepath.WalkDir(filepath.Join(root, folder), func(file string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, file)
			if err != nil {
				return err
			}
			name := filepath.ToSlash(rel)
			if d.IsDir() {
				if slices.Contains(starterTextData, name) {
					return filepath.SkipDir
				}
				return nil
			}
			if path.Ext(name) == ".md" {
				return nil
			}
			data, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			read = append(read, name)
			for _, fault := range starterTextFaults(name, string(data)) {
				t.Error(fault)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("read %s", strings.Join(read, ", "))
	for _, name := range starterTextFiles {
		if !slices.Contains(read, name) {
			t.Errorf("the walk did not read %s", name)
		}
	}
}

// TestStarterTextFindsEachForm holds each ban to made-up lines: one for each form it must find, at its
// line, and one for each look-alike it must pass. A ban that finds nothing, or too much, turns this red.
func TestStarterTextFindsEachForm(t *testing.T) {
	const sh, kept = "bin/x.sh", "  " + starterTextKeptCall
	for _, c := range []struct {
		name, text string
		line       int
		why        string // "" for a look-alike
	}{
		// A banned program, in each place one can stand.
		{sh, "x=1\npython3 -c 1", 2, starterTextProgram},
		{"hooks/x.sh", "x=1\npython3 -c 1", 2, starterTextProgram},
		{sh, "python -c 1", 1, starterTextProgram},
		{sh, "python3.11 -c 1", 1, starterTextProgram},
		{sh, "/usr/bin/awk 1 f", 1, starterTextProgram},
		{sh, "gawk 1 f", 1, starterTextProgram},
		{sh, "mawk 1 f", 1, starterTextProgram},
		{sh, "env sed p", 1, starterTextProgram},
		{sh, `bash -c "curl -s x"`, 1, starterTextProgram},
		{sh, `x="$(perl -ne 1 f)"`, 1, starterTextProgram},
		{sh, `x=$(grep "${y}" f)`, 1, starterTextProgram},
		{sh, `egrep x f`, 1, starterTextProgram},
		{sh, `fgrep x f`, 1, starterTextProgram},
		{sh, "grep x f # \xff", 1, starterTextProgram},
		{sh, "cat f |\\\n  sed p", 1, starterTextProgram},
		{"hooks/x.json", `{"command": "python3 x"}`, 1, starterTextProgram},
		{"bin/x", "#!/usr/bin/env python3\nprint(1)", 1, starterTextProgram},
		{sh, "# python3, awk and sed\n  # curl", 0, ""},
		{sh, "awk_ish; my-sed; perl-x; x.sed; pgrepx", 0, ""},
		// The one perl that stays, in its file alone.
		{starterTextKeptFile, kept + " $t = 1 if $t < 1;", 0, ""},
		{starterTextKeptFile, kept + "' 5 | sed p", 1, starterTextProgram},
		{starterTextKeptFile, strings.Replace(kept, "-MPOSIX=WNOHANG", "-MPOSIX", 1), 1, starterTextProgram},
		{starterTextKeptFile, strings.Replace(kept, "my ($g", "exec; my ($g", 1), 1, starterTextProgram},
		{sh, kept, 1, starterTextProgram},
		// A regex built from a variable.
		{sh, `[[ "${x}" =~ ${y} ]] || :`, 1, starterTextRegex},
		{sh, `[[ $x =~ $y ]]`, 1, starterTextRegex},
		{sh, `[[ $x =~ ^${y}- ]]`, 1, starterTextRegex},
		{sh, `[[ -n "${v}" && "${v}" =~ ^(a|${b})$ ]]`, 1, starterTextRegex},
		{sh, `[[ $x =~ (foo ${v}) ]]`, 1, starterTextRegex},
		{sh, `[[ $x =~ ^fixed$ ]] || [[ $x =~ ${y} ]]`, 1, starterTextRegex},
		{sh, `[[ $x =~ ^fixed$ && -n $y ]]`, 0, ""},
		{"bin/x", "#!/usr/bin/env bash\n[[ $x =~ ${y} ]]", 2, starterTextRegex},
		{sh, `[[ $x =~ ${y} ]]; echo '# loose-match: ok this is data'`, 1, starterTextRegex},
		{sh, `[[ $x =~ ${y} ]]   # loose-match: ok`, 1, starterTextRegex},
		{sh, `[[ $x =~ ${y} ]]   # loose-match: ok y is a fixed regex`, 0, ""},
		{sh, `[[ $x =~ "${y}" ]]`, 0, ""},
		{sh, `[[ "${x}" =~ ^"${y}"-[0-9]+$ ]]`, 0, ""},
		{sh, `[[ $x =~ ^\${y}$ ]]`, 0, ""},
		{sh, `[[ $x =~ (a b)c ]] && echo ${v}`, 0, ""},
		// A glob built from a variable.
		{sh, `[[ "${x}" == *${y}* ]] || :`, 1, starterTextGlob},
		{sh, `[[ "${x}" = *${y}* ]] || :`, 1, starterTextGlob},
		{sh, `[[ "${x}" != *"${y}"* ]]`, 1, starterTextGlob},
		{sh, `[[ "${x}" == "${y}"* ]]`, 1, starterTextGlob},
		{sh, `[[ "${x}" == *"${y}" ]]`, 1, starterTextGlob},
		{sh, `[[ "${x}" == *"${y} ${z}"* ]]`, 1, starterTextGlob},
		{sh, `[[ "${x}" == "${y}"*"${z}" ]]`, 1, starterTextGlob},
		{sh, `[[ "${x}" == *"${y}"* ]]   # loose-match: ok a fixture`, 0, ""},
		{sh, `[[ " ${x} " == *" ${y} "* ]]`, 0, ""},
		{sh, `[[ " ${x} " != *" ${y}#${n} "* ]]`, 0, ""},
		{sh, `[[ "${x}" == "${dir}/"* ]]`, 0, ""},
		{sh, `[[ "${x}" == "${y}:"* ]]`, 0, ""},
		{sh, `[[ "${x}" == "${y}" ]]`, 0, ""},
		{sh, `[[ "${x}" == "commit "* ]]`, 0, ""},
		{sh, `[[ "${x}" == '${y}'* ]]`, 0, ""},
		// A call that can wait forever.
		{sh, `gh run download "${id}"`, 1, starterTextWait},
		{sh, `"${GH:-gh}" run view 1`, 1, starterTextWait},
		{sh, `herdr agent wait "${t}"`, 1, starterTextWait},
		{sh, "herdr agent \\\n  wait x", 1, starterTextWait},
		{sh, `herdr pane wait-output "${p}"`, 1, starterTextWait},
		{sh, `herdr agent prompt a hi --wait`, 1, starterTextWait},
		{sh, `herdr agent prompt a hi --wait-for x`, 0, ""},
		{sh, `echo "gh runs"`, 0, ""},
		{"hooks/x.json", `{"timeout": 30, "command": "agent wait"}`, 0, ""},
		// herdr's word for an agent.
		{sh, `: agent_status`, 1, starterTextStatus},
		{sh, `herdr agent read x | head`, 1, starterTextStatus},
		{sh, `herdr agent list`, 0, ""},
	} {
		got := starterTextFaults(c.name, c.text)
		switch want := fmt.Sprintf("%s:%d: %s: ", c.name, c.line, c.why); {
		case c.why == "" && len(got) != 0:
			t.Errorf("%s with %q: got %q; want no fault", c.name, c.text, got)
		case c.why != "" && (len(got) != 1 || !strings.HasPrefix(got[0], want)):
			t.Errorf("%s with %q: got %q; want one fault that starts %q", c.name, c.text, got, want)
		}
	}
}
