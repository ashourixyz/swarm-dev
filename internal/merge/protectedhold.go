package merge

// merge's protected-path hold and its grant step under merge = human, rule for rule from
// bin/lib/merge.sh's protected_hold, own_unknown, protected_note, grant_protected and merge_grant.
// Every read and write comes in as a func, so it starts no process. The binary's merge (cmd/swarm/merge.go)
// wires it.
//
// Where the Go is not the bash word for word:
//   - The protected check runs in process (Protected, Unlifted), so it cannot exit non-zero. Its one
//     failure is the own-repo read's error, and the refusal names that error where bash's named the
//     exit (protectedHoldNoCheckWhy).
//   - Own is read once. Bash's own_unknown read own_repo again, after protected_paths had read it.
//   - Under merge = human, a PR the grant read puts under no HLD for a protected path is refused naming
//     Find's reason, as `swarm.sh grants <PR URL>` prints it after `held: ` (protectedHoldWaitsFor).
//     Bash's _reader pr-hld dropped the reason, so merge_grant said no HLD grants merge for it.
//   - Under merge = human the grant's hold runs whatever merge_protected says, where bash's ran only when
//     it was not off. The grant read takes the paths as written, so under off a path in another case of
//     letters (Hooks/x.sh) passed it and merged; now the hold reads it in any case, lifts none, and holds it.

import (
	"errors"
	"slices"
	"strings"
)

// ProtectedHoldKind is the hold= field each protected-path refusal carries.
const ProtectedHoldKind = "protected"

const (
	protectedHoldEventKind  = "merge"                                  // record_event's first field for the lifted line
	protectedHoldGrantMerge = "merge"                                  // the HLD grant that lets merge = human merge
	protectedHoldShortSHA   = 7                                        // ${head:0:7}
	protectedHoldUnreadable = "unreadable: "                           // what starts the record of a hold whose check could not judge
	protectedHoldNoCheck    = "the protected-path check could not run" // that record's why when the check failed
	protectedHoldOwnUnknown = 2                                        // own_repo's exit when plugin_repo cannot answer
	protectedHoldUserMerges = "; the user merges it"                   // what ends each held: refusal
)

// The own_repo exits Own gives besides protectedHoldOwnUnknown: any other answer is OwnUnknown too.
const (
	protectedHoldOwn    = 0
	protectedHoldNotOwn = 1
)

// ProtectedHoldPR is the PR the hold judges, as merge_pr has it. Each field is text, put into the
// hold's words as given.
type ProtectedHoldPR struct {
	Target string // MERGE_TARGET: the story's slug, or the URL off the story route
	Repo   string // the PR's owner/repo, which own_unknown's note names
	URL    string
	Head   string // the pinned head, its first 7 characters in the lines
	Base   string // the pinned base branch, which the grant's moved-base line names
	// Item is the item in review's file (merge_pr's f), where each verdict is recorded; "" for a --lead
	// PR, where nothing is.
	Item    string
	Setting string // merge_protected
	// FilesExit and Files are pinned_files' exit and output: on 0, a "<status> <path>" line a file; on
	// any other exit, why the files could not be read.
	FilesExit int
	Files     string
	// Kept says story_files kept the files for the grant's hold (GuardFiles.Grant set): on the story
	// route and --lead under merge = human, whatever merge_protected says.
	Kept  bool
	Asked bool // an --asked-file run: the user asked for this PR's merge
}

// ProtectedHoldIO is what the hold reads and writes, each called in bash's order and only where bash
// calls it.
type ProtectedHoldIO struct {
	// Own is own_repo's answer for the PR's repo, its exit: 0 the plugin's own repo, 1 another, 2 when
	// plugin_repo cannot answer. An error is a read that could not run, and holds the PR.
	Own func() (int, error)
	// Record is protected_record: on item, keyed to url at head, what the hold found, or "" to drop the
	// record. A write that fails says why on stderr itself, as protected_record's die does, and returns
	// an error.
	Record func(item, url, head, what string) error
	// Event is record_event, given its fields in order.
	Event func(fields []string)
	// Say prints a line on stdout, and Warn one on stderr.
	Say, Warn func(line string)
}

// ProtectedHoldOutcome is the hold's answer: the refusal and its hold= kind ("" for none), or a
// Refusal of "" to go on.
type ProtectedHoldOutcome struct {
	Refusal, Hold string
}

// ProtectedHold is protected_hold, which merge_pr runs on the story route under merge = agent, from
// story_files, and under merge = human through ProtectedHoldGrant. A list that could not be read, and
// an own-repo read that failed, hold the PR, since whether it changes a protected path is then unknown.
// The paths, each line's past its first space (cut -f2-), are read in any case of letters (Protected),
// and merge_protected lifts those Unlifted drops. A PR whose protected paths are all lifted prints and
// logs its first one with the setting, and goes on; a PR with one that is not is held, naming the first
// such path. With Asked every path found is lifted, whatever merge_protected says, and AskedProtectedLine
// is the one line. The two unreadable holds stand, and so does the hold on a path that is protected only
// because the own-repo read had no answer (protectedHoldOwnNote). Each verdict is recorded on the item in review (protectedHoldNote), and a pass drops it.
func ProtectedHold(pr ProtectedHoldPR, io ProtectedHoldIO) ProtectedHoldOutcome {
	if pr.FilesExit != 0 {
		first, _, _ := strings.Cut(pr.Files, "\n")
		protectedHoldNote(pr, io, protectedHoldUnreadable+first)
		return protectedHoldHeld(pr.Target + " (its files at " + protectedHoldShort(pr.Head) + " could not be read: " + pr.Files +
			", so whether it changes a path only the user merges is unknown)")
	}
	answer, err := io.Own()
	if err != nil {
		protectedHoldNote(pr, io, protectedHoldUnreadable+protectedHoldNoCheck)
		return protectedHoldHeld(pr.Target + " (" + protectedHoldNoCheckWhy(pr.Head, err) + ", so whether it changes a path only the user merges is unknown)")
	}
	found := Protected(protectedHoldPaths(pr.Files), protectedHoldState(answer), true)
	held := Unlifted(found, pr.Setting)
	if pr.Asked {
		held = slices.DeleteFunc(slices.Clone(held), func(path string) bool { return protectedHoldOwnNote(pr.Repo, path, answer) == "" })
	}
	if len(found) > 0 && len(held) == 0 {
		protectedHoldNote(pr, io, "")
		line := "protected path: " + found[0] + ", merged under merge_protected = " + pr.Setting
		if pr.Asked {
			line = AskedProtectedLine(pr.Target, found[0])
		}
		io.Say(line)
		io.Event([]string{protectedHoldEventKind, pr.Target, line})
		return ProtectedHoldOutcome{}
	}
	if len(held) == 0 {
		protectedHoldNote(pr, io, "")
		return ProtectedHoldOutcome{}
	}
	protectedHoldNote(pr, io, held[0])
	return protectedHoldHeld(pr.Target + " changes " + held[0] + ", which only the user merges" + protectedHoldOwnNote(pr.Repo, held[0], answer))
}

// protectedHoldNoCheckWhy is the Go form of bash's "the protected-path check on its files at <h7>
// exited <rc>": the check runs in process, so what failed is the own-repo read, and err says why.
func protectedHoldNoCheckWhy(head string, err error) string {
	return "the protected-path check on its files at " + protectedHoldShort(head) + " failed: " + err.Error()
}

// protectedHoldHeld is the refusal `held: <what>; the user merges it`, with hold=protected.
func protectedHoldHeld(what string) ProtectedHoldOutcome {
	return ProtectedHoldOutcome{Refusal: "held: " + what + protectedHoldUserMerges, Hold: ProtectedHoldKind}
}

// protectedHoldPaths is pinned_files' lines as `cut -d' ' -f2-` gives them: each past its first space,
// a line with none as it is.
func protectedHoldPaths(files string) []string {
	lines := strings.Split(files, "\n")
	for i, line := range lines {
		if _, path, ok := strings.Cut(line, " "); ok {
			lines[i] = path
		}
	}
	return lines
}

// protectedHoldState is own_repo's exit as the OwnState protected_paths reads: any answer but own and
// another is OwnUnknown, so the check fails closed.
func protectedHoldState(answer int) OwnState {
	switch answer {
	case protectedHoldOwn:
		return Own
	case protectedHoldNotOwn:
		return NotOwn
	}
	return OwnUnknown
}

// protectedHoldOwnNote is own_unknown: when path is under an own-repo directory, in any case of letters,
// and the own-repo answer is protectedHoldOwnUnknown, the note that plugin_repo could not answer for
// repo, so the path was held whatever the repo; else "".
func protectedHoldOwnNote(repo, path string, answer int) string {
	if !OwnDir(path, true) || answer != protectedHoldOwnUnknown {
		return ""
	}
	return " (plugin_repo could not answer whether " + repo + " is this plugin's own repo, so its own paths are held in every repo)"
}

// protectedHoldNote is protected_note: the hold's verdict, what ("" to drop the record), recorded on the
// item in review. With no item (a --lead PR) it records nothing. A write that fails warns, and never
// hides the hold or stops a merge.
func protectedHoldNote(pr ProtectedHoldPR, io ProtectedHoldIO, what string) {
	if pr.Item == "" {
		return
	}
	if io.Record(pr.Item, pr.URL, pr.Head, what) == nil {
		return
	}
	if what != "" {
		what = " (" + what + ")"
	}
	io.Warn("warning: merge: cannot record on " + pr.Item + " whether " + pr.URL + " is held" + what + "; status and wait --lead may not show it")
}

// protectedHoldShort is s's first protectedHoldShortSHA bytes, as ${s:0:7} gives a SHA's.
func protectedHoldShort(s string) string {
	return s[:min(len(s), protectedHoldShortSHA)]
}

// ProtectedHoldGrantReads are the grant step's reads, and whether the user asked for the merge.
type ProtectedHoldGrantReads struct {
	// Asked is an --asked-file run, which goes past the hold on a PR no grant covers.
	Asked bool
	// HLD is the grant read, PRHLD.Find on the PR pinned at its head and base: the one agreed HLD file
	// over it, or "" for none with Find's Held, its text and whether it is a protected path's
	// (Held.ProtectedPath). Its error is a *PRHLDMoved for a PR whose head or base moved off the pin;
	// any other error is a PR it cannot resolve.
	HLD func() (hld, held string, protected bool, err error)
	// Grants is hld_grants: the grants an HLD file's grants: lists, or an error when they cannot be read.
	Grants func(hld string) ([]string, error)
	// Money is merge_hold, the costs: hold: its refusal and hold= kind, or "" to go on.
	Money func() (refusal, hold string)
}

// ProtectedHoldGrant is merge_pr's grant step under merge = human: merge_grant, then the protected hold
// on the files story_files kept for it (grant_protected), under every merge_protected value, then the
// money hold. So a protected path the grant read missed, written in another case of letters, waits on
// the user unless merge_protected or Asked lifts it. A PR no grant covers is refused as such
// (protectedHoldGrantWhy), with no hold= field, and its protected hold never runs, so it never logs a
// lifted line. Under Asked such a PR says and logs AskedGrantLine and goes on to the holds after it; one
// whose head or base moved off the pin is refused all the same.
func ProtectedHoldGrant(pr ProtectedHoldPR, reads ProtectedHoldGrantReads, io ProtectedHoldIO) ProtectedHoldOutcome {
	if why, moved := protectedHoldGrantWhy(pr, reads); why != "" {
		if moved || !reads.Asked {
			return ProtectedHoldOutcome{Refusal: why}
		}
		line := AskedGrantLine(pr.Target)
		io.Say(line)
		io.Event([]string{protectedHoldEventKind, pr.Target, line})
	}
	if pr.Kept {
		if out := ProtectedHold(pr, io); out.Refusal != "" {
			return out
		}
	}
	refusal, hold := reads.Money()
	return ProtectedHoldOutcome{Refusal: refusal, Hold: hold}
}

// protectedHoldGrantWhy is merge_grant: why the PR waits on the user's merge, or "" when the one agreed
// HLD over it at the pinned head and base grants merge. A PR whose head or base moved, one whose HLD
// cannot be told, an HLD whose grants: cannot be read, and an HLD whose grants do not hold the word
// merge (merges is not it) each wait, saying which. So does a PR under no HLD, naming Find's reason
// when that is a protected path (protectedHoldWaitsFor). moved says why names a moved head or base.
func protectedHoldGrantWhy(pr ProtectedHoldPR, reads ProtectedHoldGrantReads) (why string, moved bool) {
	hld, held, protected, err := reads.HLD()
	var off *PRHLDMoved
	switch {
	case errors.As(err, &off) && off.Head != pr.Head:
		return "the head of " + pr.URL + " is " + protectedHoldShort(off.Head) + ", not " + protectedHoldShort(pr.Head) +
			", so no grant covers it: review the new head", true
	case errors.As(err, &off):
		return "the base of " + pr.URL + " is " + off.Base + ", not " + pr.Base + ", so no grant covers it: review it against " + off.Base, true
	case err != nil:
		return "cannot tell which HLD " + pr.URL + " is under, so it waits on the user's merge", false
	case hld == "":
		return protectedHoldWaitsFor(pr.URL, held, protected), false
	}
	grants, err := reads.Grants(hld)
	if err != nil {
		return "the grants: of " + hld + " cannot be read, so " + pr.URL + " waits on the user's merge", false
	}
	if !slices.Contains(grants, protectedHoldGrantMerge) {
		return protectedHoldWaitsFor(pr.URL, "", false), false
	}
	return "", false
}

// protectedHoldWaitsFor is merge_grant's line for a PR no HLD grant covers: under no HLD for a protected
// path, named by held, Find's reason; else, an HLD with no merge grant included, no HLD grants merge.
func protectedHoldWaitsFor(url, held string, protected bool) string {
	why := "no HLD grants merge for it"
	if protected && held != "" {
		why = held
	}
	return url + " waits on the user's merge (merge = human, and " + why + ")"
}
