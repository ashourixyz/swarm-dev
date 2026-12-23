package pidlock

import (
	"strconv"
	"strings"
)

// The text a holder's command line must hold. One rule differs from lead_holder's: its grep reads the
// dot as any character, and this reads it as a dot, so a lookalike is never named and then signalled.
const (
	holdersLead    = "swarm.sh wait --lead"
	holdersUpgrade = "swarm.sh upgrade"
)

// LeadHolder is the pid in file, as written there, while that process's command line holds swarm.sh
// wait --lead, as lead_holder gives it. It is "" for a missing file, text that is no pid, a process
// that runs something else, and a command read that fails.
func LeadHolder(d Deps, file string) string {
	pid := pidlockRead(d, file)
	if !holdersRuns(d, pid, holdersLead) {
		return ""
	}
	return pid
}

// UpgradeHolder is the scope (- for every agent), pid and log of the upgrade that holds file, as
// upgrade_holder gives them: `<scope> pid <pid>, log <log>`, read from the file's first line as read -r
// pid scope log does, while that pid's command line holds swarm.sh upgrade. It is "" when none runs: a
// missing file, a first line with no newline (read fails at the end of the file), text that is no pid,
// and a command read that fails.
func UpgradeHolder(d Deps, file string) string {
	data, err := d.Store.ReadFile(file)
	if err != nil {
		return ""
	}
	first, _, ok := strings.Cut(string(data), "\n")
	if !ok {
		return ""
	}
	pid, rest := holdersWord(strings.Trim(first, " \t"))
	scope, log := holdersWord(rest)
	if !holdersRuns(d, pid, holdersUpgrade) {
		return ""
	}
	return scope + " pid " + pid + ", log " + log
}

// holdersWord cuts s, trimmed of blanks, at its first space or tab, as read splits a line under the
// default IFS: the word before it, and the rest with its leading blanks cut.
func holdersWord(s string) (word, rest string) {
	i := strings.IndexAny(s, " \t")
	if i < 0 {
		return s, ""
	}
	return s[:i], strings.TrimLeft(s[i:], " \t")
}

// holdersRuns reports whether pid, all digits as bash's ^[0-9]+$ wants, is a process whose command
// line holds marker.
func holdersRuns(d Deps, pid, marker string) bool {
	if pid == "" || strings.Trim(pid, "0123456789") != "" {
		return false
	}
	n, err := strconv.Atoi(pid)
	if err != nil {
		return false
	}
	cmd, err := d.Command(n)
	return err == nil && strings.Contains(cmd, marker)
}
