package merge

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// Each want below was recorded from bash's protected_hold, own_unknown, protected_note, grant_protected
// and merge_grant (bin/lib/merge.sh at the base of this PR) under /bin/bash 3.2, with the protected-path
// readers run by the binary and pr-hld, hld-grants, protected_record, record_event, merge_hold and
// merge_fail stubbed; the PR quotes the recorder. Where the Go differs from the bash on purpose (the
// check's error line, the grant's protected reason), the case says so.

const (
	protectedHoldTestItem = "/b/stories/s.md"
	protectedHoldTestURL  = "https://github.com/o/r/pull/7"
	protectedHoldTestHead = "abcdef0123456789abcdef0123456789abcdef01"
	protectedHoldTestHLD  = "/b/hld/a.md"
	protectedHoldTestWait = protectedHoldTestURL + " waits on the user's merge (merge = human, and no HLD grants merge for it)"
	protectedHoldTestNote = " (plugin_repo could not answer whether o/r is this plugin's own repo, so its own paths are held in every repo)"
)

// protectedHoldTestPR is story s's PR, its item in review, under merge_protected setting, its files
// read with exit and files.
func protectedHoldTestPR(setting string, exit int, files string) ProtectedHoldPR {
	return ProtectedHoldPR{
		Target: "s", Repo: "o/r", URL: protectedHoldTestURL, Head: protectedHoldTestHead, Base: "main",
		Item: protectedHoldTestItem, Setting: setting, FilesExit: exit, Files: files,
	}
}

// protectedHoldHeldFor is the refusal for a PR held for path, note after it.
func protectedHoldHeldFor(path, note string) string {
	return "held: s changes " + path + ", which only the user merges" + note + "; the user merges it"
}

// protectedHoldLifted is the line for a PR whose protected path is lifted under setting.
func protectedHoldLifted(path, setting string) string {
	return "protected path: " + path + ", merged under merge_protected = " + setting
}

// protectedHoldWarn is protected_note's warning when the record of what cannot be written.
func protectedHoldWarn(what string) string {
	if what != "" {
		what = " (" + what + ")"
	}
	return "warning: merge: cannot record on " + protectedHoldTestItem + " whether " + protectedHoldTestURL + " is held" + what +
		"; status and wait --lead may not show it"
}

// protectedHoldLog is a ProtectedHoldIO and ProtectedHoldGrantReads that logs each call, by name, in
// order, with what each record, event, line and warning was.
type protectedHoldLog struct {
	t  *testing.T
	pr ProtectedHoldPR
	// own and ownErr are Own's answer; recordErr is Record's.
	own       int
	ownErr    error
	recordErr error
	// hld, held, protected and hldErr are HLD's answer; grants and grantsErr are Grants'.
	hld, held string
	protected bool
	hldErr    error
	grants    []string
	grantsErr error

	calls   []string
	records []string
	events  [][]string
	says    []string
	warns   []string
}

func (l *protectedHoldLog) io() ProtectedHoldIO {
	return ProtectedHoldIO{
		Own: func() (int, error) { l.calls = append(l.calls, "own"); return l.own, l.ownErr },
		Record: func(item, url, head, what string) error {
			l.calls = append(l.calls, "record")
			if item != l.pr.Item || url != l.pr.URL || head != l.pr.Head {
				l.t.Errorf("Record(%q, %q, %q, %q); want the item, URL and head %q, %q, %q", item, url, head, what, l.pr.Item, l.pr.URL, l.pr.Head)
			}
			l.records = append(l.records, what)
			return l.recordErr
		},
		Event: func(fields []string) { l.calls = append(l.calls, "event"); l.events = append(l.events, fields) },
		Say:   func(line string) { l.calls = append(l.calls, "say"); l.says = append(l.says, line) },
		Warn:  func(line string) { l.calls = append(l.calls, "warn"); l.warns = append(l.warns, line) },
	}
}

func (l *protectedHoldLog) reads() ProtectedHoldGrantReads {
	return ProtectedHoldGrantReads{
		HLD: func() (string, string, bool, error) {
			l.calls = append(l.calls, "hld")
			return l.hld, l.held, l.protected, l.hldErr
		},
		Grants: func(hld string) ([]string, error) {
			l.calls = append(l.calls, "grants")
			if hld != l.hld {
				l.t.Errorf("Grants(%q); want the HLD read's %q", hld, l.hld)
			}
			return l.grants, l.grantsErr
		},
		Money: func() (string, string) { l.calls = append(l.calls, "money"); return "", "" },
	}
}

// protectedHoldWant is what a case must give: the calls, in order, the record writes (each what), the
// lifted line said and logged ("" for none), the warning ("" for none), and the refusal and its hold.
type protectedHoldWant struct {
	calls, records []string
	lifted, warn   string // lifted is each lifted line, a newline between two
	refusal, hold  string
}

// check fails t when out and l are not want.
func (want protectedHoldWant) check(t *testing.T, l *protectedHoldLog, out ProtectedHoldOutcome) {
	t.Helper()
	if out.Refusal != want.refusal || out.Hold != want.hold {
		t.Errorf("refusal %q, hold %q; want %q, %q", out.Refusal, out.Hold, want.refusal, want.hold)
	}
	if !slices.Equal(l.calls, want.calls) {
		t.Errorf("calls %q; want %q", l.calls, want.calls)
	}
	if !slices.Equal(l.records, want.records) {
		t.Errorf("records %q; want %q", l.records, want.records)
	}
	var says []string
	var events [][]string
	if want.lifted != "" {
		says = strings.Split(want.lifted, "\n")
		for _, line := range says {
			events = append(events, []string{"merge", "s", line})
		}
	}
	if !slices.Equal(l.says, says) || !slices.EqualFunc(l.events, events, slices.Equal) {
		t.Errorf("said %q, logged %q; want %q, %q", l.says, l.events, says, events)
	}
	var warns []string
	if want.warn != "" {
		warns = []string{want.warn}
	}
	if !slices.Equal(l.warns, warns) {
		t.Errorf("warned %q; want %q", l.warns, warns)
	}
}

// protectedHoldThree is a PR's files with path between a free file and hooks/z.sh, a held one under
// every setting but on, so a held line must name the first path the setting does not lift.
func protectedHoldThree(path string) string {
	return "modified README.md\nmodified " + path + "\nmodified hooks/z.sh"
}

// If the hold lifts a path merge_protected does not lift (code lifting .claude-plugin/ or hooks/), holds
// one it lifts, reads the paths only as written, names a path after the first, lets an unreadable list
// through, leaves out or misplaces own_unknown's note, records with no item in review, or fails to warn
// on a record it cannot write, its case goes red.
func TestProtectedHoldUnderMergeAgent(t *testing.T) {
	held := func(path string) protectedHoldWant {
		return protectedHoldWant{calls: []string{"own", "record"}, records: []string{path}, refusal: protectedHoldHeldFor(path, ""), hold: ProtectedHoldKind}
	}
	lifted := func(path, setting string) protectedHoldWant {
		return protectedHoldWant{calls: []string{"own", "record", "say", "event"}, records: []string{""}, lifted: protectedHoldLifted(path, setting)}
	}
	pass := protectedHoldWant{calls: []string{"own", "record"}, records: []string{""}}
	unreadable := "held: s (its files at abcdef0 could not be read: gh: HTTP 502\nsecond line, so whether it changes a path only the user merges is unknown); the user merges it"
	cases := []struct {
		name      string
		pr        ProtectedHoldPR
		own       int
		recordErr bool
		want      protectedHoldWant
	}{
		{"off, a code path", protectedHoldTestPR("off", 0, protectedHoldThree("internal/merge/x.go")), 0, false, held("internal/merge/x.go")},
		{"off, a .claude-plugin/ path", protectedHoldTestPR("off", 0, protectedHoldThree(".claude-plugin/plugin.json")), 0, false, held(".claude-plugin/plugin.json")},
		{"off, a hooks/ path", protectedHoldTestPR("off", 0, protectedHoldThree("hooks/x.sh")), 0, false, held("hooks/x.sh")},
		{"on, a code path", protectedHoldTestPR("on", 0, protectedHoldThree("internal/merge/x.go")), 0, false, lifted("internal/merge/x.go", "on")},
		{"on, a .claude-plugin/ path", protectedHoldTestPR("on", 0, protectedHoldThree(".claude-plugin/plugin.json")), 0, false, lifted(".claude-plugin/plugin.json", "on")},
		{"on, a hooks/ path", protectedHoldTestPR("on", 0, protectedHoldThree("hooks/x.sh")), 0, false, lifted("hooks/x.sh", "on")},
		{"code, a code path beside hooks/z.sh", protectedHoldTestPR("code", 0, protectedHoldThree("internal/merge/x.go")), 0, false, held("hooks/z.sh")},
		{"code, a .claude-plugin/ path", protectedHoldTestPR("code", 0, protectedHoldThree(".claude-plugin/plugin.json")), 0, false, held(".claude-plugin/plugin.json")},
		{"code, a hooks/ path", protectedHoldTestPR("code", 0, protectedHoldThree("hooks/x.sh")), 0, false, held("hooks/x.sh")},
		{"code, a code path alone", protectedHoldTestPR("code", 0, "modified internal/merge/x.go"), 0, false, lifted("internal/merge/x.go", "code")},
		{"code, a code path in other letter case", protectedHoldTestPR("code", 0, "modified Internal/Merge/x.go"), 0, false, lifted("Internal/Merge/x.go", "code")},
		{"off, Hooks/x.sh", protectedHoldTestPR("off", 0, "modified Hooks/x.sh"), 0, false, held("Hooks/x.sh")},
		{"off, a line with no status", protectedHoldTestPR("off", 0, "hooks/x.sh"), 0, false, held("hooks/x.sh")},
		{"off, README.md alone", protectedHoldTestPR("off", 0, "modified README.md"), 0, false, pass},
		{"off, no file", protectedHoldTestPR("off", 0, ""), 0, false, pass},
		{"an unreadable list", protectedHoldTestPR("off", 1, "gh: HTTP 502\nsecond line"), 0, false, protectedHoldWant{
			calls: []string{"record"}, records: []string{"unreadable: gh: HTTP 502"}, refusal: unreadable, hold: ProtectedHoldKind,
		}},
		{"own answer 2, a code path", protectedHoldTestPR("off", 0, "modified internal/merge/x.go"), 2, false, protectedHoldWant{
			calls: []string{"own", "record"}, records: []string{"internal/merge/x.go"},
			refusal: protectedHoldHeldFor("internal/merge/x.go", protectedHoldTestNote), hold: ProtectedHoldKind,
		}},
		{"own answer 2, a code path in other letter case", protectedHoldTestPR("off", 0, "modified Internal/Merge/x.go"), 2, false, protectedHoldWant{
			calls: []string{"own", "record"}, records: []string{"Internal/Merge/x.go"},
			refusal: protectedHoldHeldFor("Internal/Merge/x.go", protectedHoldTestNote), hold: ProtectedHoldKind,
		}},
		{"own answer 2, a hooks/ path: no note", protectedHoldTestPR("off", 0, "modified hooks/x.sh"), 2, false, held("hooks/x.sh")},
		{"own answer 1, a code path", protectedHoldTestPR("off", 0, "modified internal/merge/x.go"), 1, false, pass},
		{"a failed record write on a hold", protectedHoldTestPR("off", 0, "modified hooks/x.sh"), 0, true, protectedHoldWant{
			calls: []string{"own", "record", "warn"}, records: []string{"hooks/x.sh"}, warn: protectedHoldWarn("hooks/x.sh"),
			refusal: protectedHoldHeldFor("hooks/x.sh", ""), hold: ProtectedHoldKind,
		}},
		{"a failed record write on a pass", protectedHoldTestPR("off", 0, "modified README.md"), 0, true, protectedHoldWant{
			calls: []string{"own", "record", "warn"}, records: []string{""}, warn: protectedHoldWarn(""),
		}},
		{"a failed record write on a lifted path", protectedHoldTestPR("on", 0, "modified hooks/x.sh"), 0, true, protectedHoldWant{
			calls: []string{"own", "record", "warn", "say", "event"}, records: []string{""}, warn: protectedHoldWarn(""),
			lifted: protectedHoldLifted("hooks/x.sh", "on"),
		}},
		{"a failed record write on an unreadable list", protectedHoldTestPR("off", 1, "gh: HTTP 502"), 0, true, protectedHoldWant{
			calls: []string{"record", "warn"}, records: []string{"unreadable: gh: HTTP 502"}, warn: protectedHoldWarn("unreadable: gh: HTTP 502"),
			refusal: "held: s (its files at abcdef0 could not be read: gh: HTTP 502, so whether it changes a path only the user merges is unknown); the user merges it",
			hold:    ProtectedHoldKind,
		}},
	}
	for _, lead := range []struct {
		name  string
		pr    ProtectedHoldPR
		want  protectedHoldWant
		calls []string
	}{
		{"held", protectedHoldTestPR("off", 0, "modified hooks/x.sh"), held("hooks/x.sh"), []string{"own"}},
		{"passed", protectedHoldTestPR("off", 0, "modified README.md"), pass, []string{"own"}},
		{"lifted", protectedHoldTestPR("on", 0, "modified hooks/x.sh"), lifted("hooks/x.sh", "on"), []string{"own", "say", "event"}},
		{"with an unreadable list", protectedHoldTestPR("off", 1, "gh: HTTP 502"), protectedHoldWant{
			refusal: "held: s (its files at abcdef0 could not be read: gh: HTTP 502, so whether it changes a path only the user merges is unknown); the user merges it",
			hold:    ProtectedHoldKind,
		}, nil},
	} {
		lead.pr.Item = ""
		lead.want.calls, lead.want.records = lead.calls, nil
		cases = append(cases, struct {
			name      string
			pr        ProtectedHoldPR
			own       int
			recordErr bool
			want      protectedHoldWant
		}{"a --lead PR with no item, " + lead.name + ": no record", lead.pr, 0, false, lead.want})
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := &protectedHoldLog{t: t, pr: c.pr, own: c.own}
			if c.recordErr {
				l.recordErr = errors.New("board state: cannot write")
			}
			c.want.check(t, l, ProtectedHold(c.pr, l.io()))
		})
	}
}

// If an own-repo read that fails lets the PR through, records anything but the check's unreadable
// line, or refuses with no hold= field, this goes red. Bash's line said the check `exited <rc>`; the
// Go's names the read's error, since the check itself runs in process.
func TestProtectedHoldCheckErrorHolds(t *testing.T) {
	pr := protectedHoldTestPR("on", 0, "modified README.md")
	l := &protectedHoldLog{t: t, pr: pr, ownErr: errors.New("plugin.json: permission denied")}
	protectedHoldWant{
		calls: []string{"own", "record"}, records: []string{"unreadable: the protected-path check could not run"},
		refusal: "held: s (the protected-path check on its files at abcdef0 failed: plugin.json: permission denied, " +
			"so whether it changes a path only the user merges is unknown); the user merges it",
		hold: ProtectedHoldKind,
	}.check(t, l, ProtectedHold(pr, l.io()))
}

// protectedHoldAsked is pr on an --asked-file run.
func protectedHoldAsked(pr ProtectedHoldPR) ProtectedHoldPR {
	pr.Asked = true
	return pr
}

// If an --asked-file run holds a protected path, names one after the first, says no line or the setting's,
// or says one for a PR with no protected path, its case goes red. So does a lift of a file list it could
// not read, past an own-repo read that failed, or of a path held only as that read had no answer.
func TestProtectedHoldAsked(t *testing.T) {
	lifted := func(path string) protectedHoldWant {
		return protectedHoldWant{calls: []string{"own", "record", "say", "event"}, records: []string{""},
			lifted: "asked: s changes " + path + ", a protected path, lifted on the user's words"}
	}
	for _, c := range []struct {
		name, setting string
		exit          int
		files         string
		own           int
		ownErr        error
		want          protectedHoldWant
	}{
		{"off, a hooks/ path", "off", 0, "modified README.md\nmodified hooks/x.sh\nmodified Makefile", 0, nil, lifted("hooks/x.sh")},
		{"off, an own-repo path", "off", 0, protectedHoldThree("internal/merge/x.go"), 0, nil, lifted("internal/merge/x.go")},
		{"code, a path it does not lift", "code", 0, protectedHoldThree("internal/merge/x.go"), 0, nil, lifted("internal/merge/x.go")},
		{"on: the asked line alone", "on", 0, "modified hooks/x.sh", 0, nil, lifted("hooks/x.sh")},
		{"own answer 2, a hooks/ path", "off", 0, "modified hooks/x.sh", 2, nil, lifted("hooks/x.sh")},
		{"own answer 2, a code path after a hooks/ one", "off", 0, "modified hooks/x.sh\nmodified internal/merge/x.go", 2, nil, protectedHoldWant{
			calls: []string{"own", "record"}, records: []string{"internal/merge/x.go"},
			refusal: protectedHoldHeldFor("internal/merge/x.go", protectedHoldTestNote), hold: ProtectedHoldKind,
		}},
		{"own answer 2, a code path merge_protected lifts", "on", 0, "modified internal/merge/x.go", 2, nil, lifted("internal/merge/x.go")},
		{"no protected path", "off", 0, "modified README.md", 0, nil, protectedHoldWant{calls: []string{"own", "record"}, records: []string{""}}},
		{"an unreadable list", "on", 1, "gh: HTTP 502", 0, nil, protectedHoldWant{
			calls: []string{"record"}, records: []string{"unreadable: gh: HTTP 502"}, hold: ProtectedHoldKind,
			refusal: "held: s (its files at abcdef0 could not be read: gh: HTTP 502, so whether it changes a path only the user merges is unknown); the user merges it",
		}},
		{"a failed own-repo read", "on", 0, "modified hooks/x.sh", 0, errors.New("plugin.json: permission denied"), protectedHoldWant{
			calls: []string{"own", "record"}, records: []string{"unreadable: the protected-path check could not run"}, hold: ProtectedHoldKind,
			refusal: "held: s (the protected-path check on its files at abcdef0 failed: plugin.json: permission denied, " +
				"so whether it changes a path only the user merges is unknown); the user merges it",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			pr := protectedHoldAsked(protectedHoldTestPR(c.setting, c.exit, c.files))
			l := &protectedHoldLog{t: t, pr: pr, own: c.own, ownErr: c.ownErr}
			c.want.check(t, l, ProtectedHold(pr, l.io()))
		})
	}
}

// If the grant step lets a PR through that merge_grant refuses, words a refusal otherwise, matches a
// grant by substring (merges), runs the protected hold before merge_grant or on files story_files did not
// keep, or skips the money hold after a pass, its case goes red. Each protected-path case's HLD read
// answers as Find does for those files and setting: Find takes the names as written, with Unlifted over
// them, so Hooks/x.sh is under the HLD and the grant's own hold, in any case of letters, judges it.
func TestProtectedHoldGrant(t *testing.T) {
	under := func(l *protectedHoldLog) { l.hld, l.grants = protectedHoldTestHLD, []string{"merge"} }
	findHolds := func(path string) func(*protectedHoldLog) {
		return func(l *protectedHoldLog) {
			h := prHLDProtectedHeld("o/r", path, Own)
			l.held, l.protected = h.String(), h.ProtectedPath()
		}
	}
	lifted := func(path, setting string) protectedHoldWant {
		return protectedHoldWant{calls: []string{"hld", "grants", "own", "record", "say", "event", "money"}, records: []string{""}, lifted: protectedHoldLifted(path, setting)}
	}
	waits := func(why string) protectedHoldWant {
		return protectedHoldWant{calls: []string{"hld"}, refusal: protectedHoldTestURL + " waits on the user's merge (merge = human, and " + why + ")"}
	}
	refused := func(why string, calls ...string) protectedHoldWant {
		return protectedHoldWant{calls: calls, refusal: why}
	}
	two := func(path string) string { return "modified README.md\nmodified " + path }
	cases := []struct {
		name  string
		pr    ProtectedHoldPR
		kept  bool
		reads func(*protectedHoldLog)
		want  protectedHoldWant
	}{
		// Under off, Find holds every protected path as written, and bash's line said no HLD grants merge for it.
		{"off, a code path: Find's reason", protectedHoldTestPR("off", 0, two("internal/merge/x.go")), false, findHolds("internal/merge/x.go"),
			waits("the PR changes internal/merge/x.go, which only the user merges")},
		{"off, a .claude-plugin/ path: Find's reason", protectedHoldTestPR("off", 0, two(".claude-plugin/plugin.json")), false, findHolds(".claude-plugin/plugin.json"),
			waits("the PR changes .claude-plugin/plugin.json, which only the user merges")},
		{"off, a hooks/ path: Find's reason", protectedHoldTestPR("off", 0, two("hooks/x.sh")), false, findHolds("hooks/x.sh"),
			waits("the PR changes hooks/x.sh, which only the user merges")},
		{"on, a code path", protectedHoldTestPR("on", 0, two("internal/merge/x.go")), true, under, lifted("internal/merge/x.go", "on")},
		{"on, a .claude-plugin/ path", protectedHoldTestPR("on", 0, two(".claude-plugin/plugin.json")), true, under, lifted(".claude-plugin/plugin.json", "on")},
		{"on, a hooks/ path", protectedHoldTestPR("on", 0, two("hooks/x.sh")), true, under, lifted("hooks/x.sh", "on")},
		{"code, a code path", protectedHoldTestPR("code", 0, two("internal/merge/x.go")), true, under, lifted("internal/merge/x.go", "code")},
		{"code, a .claude-plugin/ path: Find's reason", protectedHoldTestPR("code", 0, two(".claude-plugin/plugin.json")), true, findHolds(".claude-plugin/plugin.json"),
			waits("the PR changes .claude-plugin/plugin.json, which only the user merges")},
		{"code, a hooks/ path: Find's reason", protectedHoldTestPR("code", 0, two("hooks/x.sh")), true, findHolds("hooks/x.sh"),
			waits("the PR changes hooks/x.sh, which only the user merges")},
		{"code, Hooks/x.sh: held", protectedHoldTestPR("code", 0, "modified Hooks/x.sh"), true, under, protectedHoldWant{
			calls: []string{"hld", "grants", "own", "record"}, records: []string{"Hooks/x.sh"}, refusal: protectedHoldHeldFor("Hooks/x.sh", ""), hold: ProtectedHoldKind,
		}},
		// Under off, story_files keeps the files too (protected-hold-grant), and the hold lifts none.
		{"off, Hooks/x.sh: held", protectedHoldTestPR("off", 0, "modified Hooks/x.sh"), true, under, protectedHoldWant{
			calls: []string{"hld", "grants", "own", "record"}, records: []string{"Hooks/x.sh"}, refusal: protectedHoldHeldFor("Hooks/x.sh", ""), hold: ProtectedHoldKind,
		}},
		{"off, Hooks/x.sh on an --asked-file run: lifted", protectedHoldAsked(protectedHoldTestPR("off", 0, "modified Hooks/x.sh")), true, under, protectedHoldWant{
			calls: []string{"hld", "grants", "own", "record", "say", "event", "money"}, records: []string{""},
			lifted: "asked: s changes Hooks/x.sh, a protected path, lifted on the user's words",
		}},
		{"on, an unreadable list", protectedHoldTestPR("on", 2, "error the compare took over 60s"), true, under, protectedHoldWant{
			calls: []string{"hld", "grants", "record"}, records: []string{"unreadable: error the compare took over 60s"},
			refusal: "held: s (its files at abcdef0 could not be read: error the compare took over 60s, so whether it changes a path only the user merges is unknown); the user merges it",
			hold:    ProtectedHoldKind,
		}},
		{"the head moved", protectedHoldTestPR("off", 0, two("README.md")), false, func(l *protectedHoldLog) {
			l.hldErr = &PRHLDMoved{Head: "0123456789abcdef0123456789abcdef01234567", Base: "main"}
		}, refused("the head of "+protectedHoldTestURL+" is 0123456, not abcdef0, so no grant covers it: review the new head", "hld")},
		{"the base moved", protectedHoldTestPR("off", 0, two("README.md")), false, func(l *protectedHoldLog) {
			l.hldErr = &PRHLDMoved{Head: protectedHoldTestHead, Base: "release"}
		}, refused("the base of "+protectedHoldTestURL+" is release, not main, so no grant covers it: review it against release", "hld")},
		{"an HLD it cannot tell", protectedHoldTestPR("off", 0, two("README.md")), false, func(l *protectedHoldLog) {
			l.hldErr = errors.New("grants: a story on the board cannot be read")
		}, refused("cannot tell which HLD "+protectedHoldTestURL+" is under, so it waits on the user's merge", "hld")},
		{"grants it cannot read", protectedHoldTestPR("off", 0, two("README.md")), false, func(l *protectedHoldLog) {
			l.hld, l.grantsErr = protectedHoldTestHLD, errors.New("grants: [merge")
		}, refused("the grants: of "+protectedHoldTestHLD+" cannot be read, so "+protectedHoldTestURL+" waits on the user's merge", "hld", "grants")},
		{"no HLD and no reason", protectedHoldTestPR("off", 0, two("README.md")), false, func(*protectedHoldLog) {}, waits("no HLD grants merge for it")},
		{"no HLD for a reason that is no protected path's", protectedHoldTestPR("off", 0, two("README.md")), false, func(l *protectedHoldLog) {
			l.held = "docs/stories/u.md is under no agreed HLD"
		}, waits("no HLD grants merge for it")},
		{"grants epics and stories", protectedHoldTestPR("off", 0, two("README.md")), false, func(l *protectedHoldLog) {
			l.hld, l.grants = protectedHoldTestHLD, []string{"epics", "stories"}
		}, refused(protectedHoldTestWait, "hld", "grants")},
		{"grants merges, no grant", protectedHoldTestPR("off", 0, two("README.md")), false, func(l *protectedHoldLog) {
			l.hld, l.grants = protectedHoldTestHLD, []string{"merges"}
		}, refused(protectedHoldTestWait, "hld", "grants")},
		{"no grants", protectedHoldTestPR("off", 0, two("README.md")), false, func(l *protectedHoldLog) { l.hld = protectedHoldTestHLD },
			refused(protectedHoldTestWait, "hld", "grants")},
		{"grants epics and merge", protectedHoldTestPR("off", 0, two("README.md")), false, func(l *protectedHoldLog) {
			l.hld, l.grants = protectedHoldTestHLD, []string{"epics", "merge"}
		}, protectedHoldWant{calls: []string{"hld", "grants", "money"}}},
		{"on, refused by the grant: no protected hold and no lifted line", protectedHoldTestPR("on", 0, "modified hooks/x.sh"), true, func(l *protectedHoldLog) {
			l.hld, l.grants = protectedHoldTestHLD, []string{"epics"}
		}, refused(protectedHoldTestWait, "hld", "grants")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.pr.Kept = c.kept
			l := &protectedHoldLog{t: t, pr: c.pr}
			c.reads(l)
			c.want.check(t, l, ProtectedHoldGrant(c.pr, l.reads(), l.io()))
		})
	}
}

// An --asked-file run. If a no-grant why still refuses, goes on without its line, or skips the protected
// hold or the money hold after it, its case goes red. So does a head or base that moved off the pin and is
// let through, or a PR a grant covers that says the line.
func TestProtectedHoldGrantAsked(t *testing.T) {
	line := AskedGrantLine("s")
	lifted := func(reads ...string) protectedHoldWant {
		return protectedHoldWant{calls: append(reads, "say", "event", "own", "record", "money"), records: []string{""}, lifted: line}
	}
	hld := func(grants ...string) func(*protectedHoldLog) {
		return func(l *protectedHoldLog) { l.hld, l.grants = protectedHoldTestHLD, grants }
	}
	fails := func(err error) func(*protectedHoldLog) { return func(l *protectedHoldLog) { l.hldErr = err } }
	for _, c := range []struct {
		name, file string
		reads      func(*protectedHoldLog)
		want       protectedHoldWant
	}{
		{"no HLD", "bin/x.sh", func(*protectedHoldLog) {}, lifted("hld")},
		{"an HLD it cannot tell", "bin/x.sh", fails(errors.New("grants: a story on the board cannot be read")), lifted("hld")},
		{"grants it cannot read", "bin/x.sh", func(l *protectedHoldLog) {
			l.hld, l.grantsErr = protectedHoldTestHLD, errors.New("grants: [merge")
		}, lifted("hld", "grants")},
		{"grants epics and stories", "bin/x.sh", hld("epics", "stories"), lifted("hld", "grants")},
		{"no HLD for a protected path: both lines", "hooks/x.sh", func(l *protectedHoldLog) {
			h := prHLDProtectedHeld("o/r", "hooks/x.sh", Own)
			l.held, l.protected = h.String(), h.ProtectedPath()
		}, protectedHoldWant{calls: []string{"hld", "say", "event", "own", "record", "say", "event", "money"}, records: []string{""},
			lifted: line + "\n" + AskedProtectedLine("s", "hooks/x.sh")}},
		{"no HLD, an own-repo read that failed: the line, then the hold", "bin/x.sh", func(l *protectedHoldLog) { l.ownErr = errors.New("no plugin.json") },
			protectedHoldWant{calls: []string{"hld", "say", "event", "own", "record"}, records: []string{"unreadable: the protected-path check could not run"}, lifted: line,
				refusal: "held: s (the protected-path check on its files at abcdef0 failed: no plugin.json, so whether it changes a path only the user merges is unknown); the user merges it", hold: ProtectedHoldKind}},
		{"the head moved", "bin/x.sh", fails(&PRHLDMoved{Head: "0123456789abcdef0123456789abcdef01234567", Base: "main"}),
			protectedHoldWant{calls: []string{"hld"}, refusal: "the head of " + protectedHoldTestURL + " is 0123456, not abcdef0, so no grant covers it: review the new head"}},
		{"the base moved", "bin/x.sh", fails(&PRHLDMoved{Head: protectedHoldTestHead, Base: "release"}),
			protectedHoldWant{calls: []string{"hld"}, refusal: "the base of " + protectedHoldTestURL + " is release, not main, so no grant covers it: review it against release"}},
		{"a grant covers it: no line", "bin/x.sh", hld("merge"), protectedHoldWant{calls: []string{"hld", "grants", "own", "record", "money"}, records: []string{""}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			pr := protectedHoldAsked(protectedHoldTestPR("off", 0, "modified "+c.file))
			pr.Kept = true
			l := &protectedHoldLog{t: t, pr: pr}
			c.reads(l)
			c.want.check(t, l, ProtectedHoldGrant(pr, l.reads(), l.io()))
		})
	}
}

// The fix: under merge = human, a PR the grant read, Find itself, puts under no HLD for a protected path
// is refused naming Find's reason, the one `swarm.sh grants <PR URL>` prints after `held: `, and not
// "no HLD grants merge for it". If the grant step drops that reason, or Find stops marking it, these go
// red: a path as written, an own-repo path when plugin_repo cannot answer, and a path whose control
// character Find escapes.
func TestProtectedHoldGrantNamesFindsProtectedReason(t *testing.T) {
	for _, c := range []struct {
		name, path, plugin, why string
	}{
		{"a hooks/ path", "hooks/x.sh", prHLDTestOwn, "the PR changes hooks/x.sh, which only the user merges"},
		{"an own-repo path, plugin_repo with no answer", "internal/merge/x.go", "",
			"the PR changes internal/merge/x.go, which only the user merges" + protectedHoldTestNote},
		{"a path with a control character", "hooks/x\rmerge", prHLDTestOwn, `the PR changes hooks/x\rmerge, which only the user merges`},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := prHLDFor(t, prHLDTestPR{files: []string{"modified:README.md", "modified:" + c.path}}.host(t), "s")
			p.PluginRepo = c.plugin
			hld, held, err := prHLDFindRun(t, p, prHLDTestURL, "", "")
			if hld != "" || err != nil || held.String() != c.why || !held.ProtectedPath() {
				t.Fatalf("Find = %q, %q (protected path %v), %v; want none, %q, a protected path's", hld, held, held.ProtectedPath(), err, c.why)
			}
			got := protectedHoldGrantFind(t, hld, held, err)
			if want := prHLDTestURL + " waits on the user's merge (merge = human, and " + c.why + ")"; got.Refusal != want || got.Hold != "" {
				t.Errorf("refusal %q, hold %q; want %q and no hold", got.Refusal, got.Hold, want)
			}
		})
	}
}

// A PR Find puts under no HLD for any reason but a protected path keeps merge_grant's line: here story
// u, which has no epic. If the grant step names that reason too, this goes red.
func TestProtectedHoldGrantKeepsTheLineForOtherReasons(t *testing.T) {
	p := prHLDFor(t, prHLDTestPR{files: []string{"modified:bin/x.go"}}.host(t), "u")
	hld, held, err := prHLDFindRun(t, p, prHLDTestURL, "", "")
	if hld != "" || err != nil || held.ProtectedPath() || !strings.Contains(held.String(), "is under no agreed HLD") {
		t.Fatalf("Find = %q, %q (protected path %v), %v; want none, story u's reason", hld, held, held.ProtectedPath(), err)
	}
	if got, want := protectedHoldGrantFind(t, hld, held, err).Refusal, prHLDTestURL+" waits on the user's merge (merge = human, and no HLD grants merge for it)"; got != want {
		t.Errorf("refusal %q; want %q", got, want)
	}
}

// protectedHoldGrantFind is the grant step's refusal on a PR whose grant read gave hld, held and err,
// as merge-switch hands Find's answer over, the PR's files kept under merge_protected = code.
func protectedHoldGrantFind(t *testing.T, hld string, held Held, err error) ProtectedHoldOutcome {
	t.Helper()
	pr := protectedHoldTestPR("code", 0, "modified hooks/x.sh")
	pr.URL, pr.Kept = prHLDTestURL, true
	l := &protectedHoldLog{t: t, pr: pr}
	reads := l.reads()
	reads.HLD = func() (string, string, bool, error) { return hld, held.String(), held.ProtectedPath(), err }
	out := ProtectedHoldGrant(pr, reads, l.io())
	if len(l.calls) > 0 {
		t.Errorf("calls %q after a refused grant; want none", l.calls)
	}
	return out
}
