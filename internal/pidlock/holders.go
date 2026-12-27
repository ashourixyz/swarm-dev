package pidlock

import (
	"fmt"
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
	if runs, err := holdersRuns(d, pid, holdersLead); err != nil || !runs {
		return ""
	}
	return pid
}

// holdersLeadTake is LeadHolder as Take reads it: a command read that fails names no holder, so a newer
// wait --lead takes the file over (docs/reference-lead.md).
func holdersLeadTake(d Deps, file string) (string, error) { return LeadHolder(d, file), nil }

// UpgradeHolder is the scope (- for every agent), pid and log of the upgrade that holds file, as
// upgrade_holder gives them: `<scope> pid <pid>, log <log>`, read from the file's first line as read -r
// pid scope log does, while that pid's command line holds swarm.sh upgrade. It is "" when none runs: a
// missing file, a first line with no newline (read fails at the end of the file), and text that is no
// pid. A command read that fails or is cut short is "" and an error that names the pid and file, as that
// upgrade may still run: Take and upgrade's own check refuse on it, and a report reads it as none running.
func UpgradeHolder(d Deps, file string) (string, error) {
	data, err := d.Store.ReadFile(file)
	if err != nil {
		return "", nil
	}
	first, _, ok := strings.Cut(string(data), "\n")
	if !ok {
		return "", nil
	}
	pid, rest := holdersWord(strings.Trim(first, " \t"))
	scope, log := holdersWord(rest)
	runs, err := holdersRuns(d, pid, holdersUpgrade)
	if err != nil {
		return "", fmt.Errorf("upgrade: ps could not say whether pid %s in %s still runs an upgrade (%w), so nothing was started: "+
			"run it again, or remove that file if none runs", pid, file, err)
	}
	if !runs {
		return "", nil
	}
	return scope + " pid " + pid + ", log " + log, nil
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
// line holds marker. The error is the command read's.
func holdersRuns(d Deps, pid, marker string) (bool, error) {
	if pid == "" || strings.Trim(pid, "0123456789") != "" {
		return false, nil
	}
	n, err := strconv.Atoi(pid)
	if err != nil {
		return false, nil
	}
	cmd, err := d.Command(n)
	return err == nil && strings.Contains(cmd, marker), err
}
