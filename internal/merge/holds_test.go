package merge

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// Every want here was recorded from the bash: merge_hold with costs_note, merge_pr's --board and
// --lead costs check, minor_note and port_unlisted, run out of bin/lib with each read a stub that logs
// its call (the script is in the PR). A refusal's Refusal is merge_fail's text, its Target the item
// merge_fail recorded it under, and its Hold the hold= field.

const holdTestURL = "https://github.com/o/r/pull/7"

// holdTestLog is what a hold read, said, warned and recorded, a line each, in order.
type holdTestLog []string

func (l *holdTestLog) add(format string, a ...any) { *l = append(*l, fmt.Sprintf(format, a...)) }

// out is a HoldOut that logs each line to l.
func (l *holdTestLog) out() HoldOut {
	return HoldOut{
		Say:    func(s string) { l.add("say: %s", s) },
		Warn:   func(s string) { l.add("warn: %s", s) },
		Record: func(f ...string) { l.add("record: [%s]", strings.Join(f, "] [")) },
	}
}

// holdTestCheck fails t when got or the log are not the wants.
func holdTestCheck(t *testing.T, got, want HoldVerdict, log, wantLog holdTestLog) {
	t.Helper()
	if got != want {
		t.Errorf("verdict:\n got %+v\nwant %+v", got, want)
	}
	if !reflect.DeepEqual(log, wantLog) {
		t.Errorf("log:\n got %q\nwant %q", log, wantLog)
	}
}

// If the money hold lifts a story under merge = agent alone, lifts one it cannot read, records a
// refusal under any item but the why's first word, drops hold=money, or says its lifted line twice
// over two notes, a row goes red. merge refuses before the note, so a refusal's row runs none.
func TestHoldMoney(t *testing.T) {
	unreadable := holdTestURL + " (a story on the board cannot be read, so whether it costs money is unknown)"
	lifted := "costs: s1 has costs: maybe, merged under merge_costs = on"
	for _, c := range []struct {
		name, held string
		lifted     bool
		want       HoldVerdict
		log        holdTestLog
	}{
		{"no hold", "", false, HoldVerdict{}, holdTestLog{"held " + holdTestURL}},
		{"a money hold", "s1 costs money", false,
			HoldVerdict{Refusal: "held: s1 costs money; the user merges it", Hold: "money", Target: "s1"},
			holdTestLog{"held " + holdTestURL, "lifted"}},
		{"a lifted hold and its one note", "s1 has costs: maybe, not money or none", true, HoldVerdict{},
			holdTestLog{"held " + holdTestURL, "lifted", "value /b/stories/s1.md", "say: " + lifted, "record: [merge] [item] [" + lifted + "]"}},
		{"an unreadable story under agent", unreadable, false,
			HoldVerdict{Refusal: "held: " + unreadable + "; the user merges it", Hold: "money", Target: holdTestURL},
			holdTestLog{"held " + holdTestURL}},
		{"an unreadable story under costs_lifted", unreadable, true,
			HoldVerdict{Refusal: "held: " + unreadable + "; the user merges it", Hold: "money", Target: holdTestURL},
			holdTestLog{"held " + holdTestURL}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var log holdTestLog
			var l HoldLifted
			got := l.Money(HoldMoney{
				Board:  "/b",
				URL:    holdTestURL,
				Held:   func(u string) string { log.add("held %s", u); return c.held + "\n" },
				Lifted: func() bool { log.add("lifted"); return c.lifted },
				Value:  func(s string) string { log.add("value %s", s); return "maybe\n" },
			})
			if got.Refusal == "" {
				l.Note("item", log.out())
				l.Note("item", log.out())
			}
			holdTestCheck(t, got, c.want, log, c.log)
		})
	}
}

// If an --asked-file run is held for a story's costs:, says no line or a second one under merge_costs = on,
// or lifts a why that starts with the URL or a costs: that reads unreadable, a row goes red.
func TestHoldMoneyAsked(t *testing.T) {
	const asked = "asked: s1 costs money, lifted on the user's words"
	const setting = "costs: s1 has costs: unreadable, merged under merge_costs = on"
	unread := holdTestURL + " (a story on the board cannot be read, so whether it costs money is unknown)"
	note := func(line string) holdTestLog {
		return holdTestLog{"say: " + line, "record: [merge] [item] [" + line + "]"}
	}
	for _, c := range []struct {
		name, held, value string
		lifted            bool
		want              HoldVerdict
		log               holdTestLog
	}{
		{"no hold", "", "", false, HoldVerdict{}, nil},
		{"costs: money", "s1 costs money", "money", false, HoldVerdict{}, note(asked)},
		{"costs: money, merge_costs on: one line", "s1 costs money", "money", true, HoldVerdict{}, note(asked)},
		{"another value", "s1 has costs: maybe, not money or none", "maybe", false, HoldVerdict{}, note(asked)},
		{"a costs: it cannot read", "s1 has costs: unreadable, not money or none", "unreadable", false,
			HoldVerdict{Refusal: "held: s1 has costs: unreadable, not money or none; the user merges it", Hold: "money", Target: "s1"}, nil},
		{"a costs: it cannot read, merge_costs on: the setting's lift", "s1 has costs: unreadable, not money or none", "unreadable", true, HoldVerdict{}, note(setting)},
		{"a story it cannot read", unread, "money", false, HoldVerdict{Refusal: "held: " + unread + "; the user merges it", Hold: "money", Target: holdTestURL}, nil},
		{"a story it cannot read, merge_costs on", unread, "money", true, HoldVerdict{Refusal: "held: " + unread + "; the user merges it", Hold: "money", Target: holdTestURL}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			var log holdTestLog
			var l HoldLifted
			got := l.Money(HoldMoney{
				Board: "/b", URL: holdTestURL, Asked: true,
				Held:   func(string) string { return c.held + "\n" },
				Lifted: func() bool { return c.lifted },
				Value:  func(string) string { return c.value + "\n" },
			})
			l.Note("item", log.out())
			l.Note("item", log.out())
			holdTestCheck(t, got, c.want, log, c.log)
		})
	}
}

// If the --board or --lead costs check reads an unreadable diff as one with no costs: line, names
// the wrong route, asks costs_lifted with no costs: line changed, holds a lifted line, records one
// with a hold field, or hands Path the diff other than bash's here-string does, a row goes red.
func TestHoldCostsDiff(t *testing.T) {
	const p = "board/stories/s.md"
	held := HoldVerdict{Refusal: "held: " + holdTestURL + " changes a costs: line in " + p + "; the user merges it", Hold: "money"}
	lifted := "costs: " + holdTestURL + " changes a costs: line in " + p + ", merged under merge_costs = on"
	unreadable := " gh cannot read the diff of " + holdTestURL + ", so whether it changes a costs: line is unknown"
	diff := "diff --git a/x b/x\n"
	for _, c := range []struct {
		name, route, diff, path string
		failed, lifted          bool
		want                    HoldVerdict
		log                     holdTestLog
	}{
		{"no costs: line, trailing blank lines cut", "--board", diff + "\n\n", "", false, false, HoldVerdict{},
			holdTestLog{"diff", fmt.Sprintf("path %q", diff)}},
		{"held", "--board", diff, p, false, false, held, holdTestLog{"diff", fmt.Sprintf("path %q", diff), "lifted"}},
		{"held on --lead", "--lead", diff, p, false, false, held, holdTestLog{"diff", fmt.Sprintf("path %q", diff), "lifted"}},
		{"lifted", "--board", diff, p, false, true, HoldVerdict{},
			holdTestLog{"diff", fmt.Sprintf("path %q", diff), "lifted", "say: " + lifted, "record: [merge] [" + holdTestURL + "] [" + lifted + "]"}},
		{"an unreadable diff on --board", "--board", "", p, true, true, HoldVerdict{Refusal: "--board:" + unreadable}, holdTestLog{"diff"}},
		{"an unreadable diff on --lead", "--lead", "", p, true, true, HoldVerdict{Refusal: "--lead:" + unreadable}, holdTestLog{"diff"}},
		{"an unreadable diff on --asked-file", AskedFlag, "", p, true, true, HoldVerdict{Refusal: "--asked-file:" + unreadable}, holdTestLog{"diff"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var log holdTestLog
			got := HoldCostsDiff(HoldDiff{
				Route: c.route,
				URL:   holdTestURL,
				Diff: func() (string, error) {
					log.add("diff")
					if c.failed {
						return "", errors.New("gh pr diff exited 1")
					}
					return c.diff, nil
				},
				Path:   func(d string) string { log.add("path %q", d); return c.path },
				Lifted: func() bool { log.add("lifted"); return c.lifted },
			}, holdTestURL, log.out())
			holdTestCheck(t, got, c.want, log, c.log)
		})
	}
}

// holdTestStories are the story files minor_note's cases read, by name under <board>/stories/.
var holdTestStories = map[string]string{
	"plain.md": "---\nkind: code\n---\n",
	"fix.md":   "---\nfix: true\n---\n",
	"port.md":  "---\nport: true # x\n---\n",
	"ctl.md":   "---\nfix: tr\x01ue\n---\n",
}

// holdTestIsTrue is the patch gate's judge rule, as merge-wire-holds gives it: fm_text's value of key
// (the first key: line of the front matter, the spaces after it dropped), cut at its first # and then
// its trailing blanks, is exactly true.
func holdTestIsTrue(text, key string) bool {
	lines := strings.Split(text, "\n")
	for i := 1; i < len(lines) && lines[0] == "---" && lines[i] != "---"; i++ {
		if v, ok := strings.CutPrefix(lines[i], key+":"); ok {
			v, _, _ = strings.Cut(strings.TrimLeft(v, " "), "#")
			return strings.TrimRight(v, " \t\n\v\f\r") == "true"
		}
	}
	return false
}

// holdTestMinor is a HoldMinor for the story file name on a board at the project root (root) or in a
// folder, with Files giving files and failing with failed, Own giving own, and each read logged.
func holdTestMinor(log *holdTestLog, name string, root, own bool, files string, failed bool) HoldMinor {
	m := HoldMinor{Board: "/p", Repo: "o/r", Target: strings.TrimSuffix(name[strings.LastIndexByte(name, '/')+1:], ".md")}
	if !root {
		m.Board, m.Rel = "/p/board", "board/"
	}
	for _, q := range []string{"stories/", "epics/", "hld/", "Board.base", ".obsidian/", "retros/*.md"} {
		m.BoardPaths = append(m.BoardPaths, m.Rel+q)
	}
	m.Story = m.Board + "/" + name
	m.Text = func(path string) (string, error) {
		log.add("text %s", path)
		txt, ok := holdTestStories[strings.TrimPrefix(path, m.Board+"/stories/")]
		if !ok {
			return "", errors.New("cat: " + path + ": No such file or directory")
		}
		return txt, nil
	}
	m.IsTrue = func(text, key string) bool { log.add("true %s", key); return holdTestIsTrue(text, key) }
	m.Own = func(repo string) bool { log.add("own %s", repo); return own }
	m.Files = func() (string, error) {
		log.add("files")
		if failed {
			return files, errors.New("pinned_files exited 1")
		}
		return files, nil
	}
	return m
}

// If minor_note says its note for an item that is not a story, a story it cannot read, a fix: true
// or port: true # x story, a PR in another repo or one that changes only tests/ and board files with
// one under tests/; or keeps it back for a control byte in fix:, board files alone, a code file, or a
// files read that failed; or reads the files before the fix:/port: check or plugin_own; a row goes red,
// on a board at the project root and on one in a folder.
func TestHoldMinorNote(t *testing.T) {
	const note = "say: note: %s has no fix: true or port: true, so the next release after it is a minor"
	text := func(root bool, name string) string {
		if root {
			return "text /p/" + name
		}
		return "text /p/board/" + name
	}
	for _, root := range []bool{true, false} {
		b, at := "board/", "a board in a folder"
		if root {
			b, at = "", "a board at the root"
		}
		read := func(name string, more ...string) holdTestLog {
			return append(holdTestLog{text(root, name)}, more...)
		}
		all := func(name string) holdTestLog { return read(name, "true fix", "true port", "own o/r", "files") }
		for _, c := range []struct {
			name, story, files string
			other, failed      bool
			log                holdTestLog
		}{
			{"not a story", "epics/e.md", "", false, false, nil},
			{"an unreadable story file", "stories/gone.md", "", false, false, read("stories/gone.md")},
			{"fix: true", "stories/fix.md", "", false, false, read("stories/fix.md", "true fix")},
			{"port: true # x", "stories/port.md", "", false, false, read("stories/port.md", "true fix", "true port")},
			{"a control byte in fix:", "stories/ctl.md", "M bin/x", false, false, append(all("stories/ctl.md"), fmt.Sprintf(note, "ctl"))},
			{"another repo", "stories/plain.md", "", true, false, read("stories/plain.md", "true fix", "true port", "own o/r")},
			{"tests only", "stories/plain.md", "M tests/a_test.sh\nA tests/b_test.sh\n", false, false, all("stories/plain.md")},
			{"tests and board", "stories/plain.md", "M tests/a_test.sh\nD " + b + "stories/s.md\nM " + b + "retros/v1.0.0.md", false, false, all("stories/plain.md")},
			{"board only", "stories/plain.md", "D " + b + "stories/s.md\nM " + b + "Board.base", false, false, append(all("stories/plain.md"), fmt.Sprintf(note, "plain"))},
			{"tests and code", "stories/plain.md", "M tests/a_test.sh\nM bin/x\nM tests/b_test.sh", false, false, append(all("stories/plain.md"), fmt.Sprintf(note, "plain"))},
			{"a failed files read", "stories/plain.md", "error the compare took over 60s", false, true, append(all("stories/plain.md"), fmt.Sprintf(note, "plain"))},
			{"no files", "stories/plain.md", "", false, false, append(all("stories/plain.md"), fmt.Sprintf(note, "plain"))},
		} {
			t.Run(c.name+", "+at, func(t *testing.T) {
				var log holdTestLog
				HoldMinorNote(holdTestMinor(&log, c.story, root, !c.other, c.files, c.failed), log.out())
				if !reflect.DeepEqual(log, c.log) {
					t.Errorf("log:\n got %q\nwant %q", log, c.log)
				}
			})
		}
	}
}

// If a board at the project root takes its folder test for its paths' globs and files, so that
// retros/x.sh or Board.base.py is on the board, or the files' lines are not split as bash's read
// splits them, a row goes red.
func TestHoldMinorNoteBoardPaths(t *testing.T) {
	plain := holdTestLog{"text %s", "true fix", "true port", "own o/r", "files"}
	for _, c := range []struct {
		name, files string
		root, note  bool
	}{
		{"a script beside the retros", "M tests/a_test.sh\nM retros/x.sh", true, true},
		{"Board.base.py", "M tests/a_test.sh\nM Board.base.py", true, true},
		{"blanks and tabs around the fields", "  M   tests/a b.sh  \nM\tboard/epics/e.md", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			var log holdTestLog
			m := holdTestMinor(&log, "stories/plain.md", c.root, true, c.files, false)
			HoldMinorNote(m, log.out())
			want := append(holdTestLog{}, plain...)
			want[0] = "text " + m.Story
			if c.note {
				want = append(want, "say: note: plain has no fix: true or port: true, so the next release after it is a minor")
			}
			if !reflect.DeepEqual(log, want) {
				t.Errorf("log:\n got %q\nwant %q", log, want)
			}
		})
	}
}

// If minor_note reads the PR's files for a fix: true story or a story in another repo, the count goes
// above zero.
func TestHoldMinorNoteReadsNoFiles(t *testing.T) {
	for _, c := range []struct {
		name, story string
		own         bool
	}{
		{"fix: true", "stories/fix.md", true},
		{"another repo", "stories/plain.md", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			var log holdTestLog
			m := holdTestMinor(&log, c.story, true, c.own, "M bin/x", false)
			calls := 0
			m.Files = func() (string, error) { calls++; return "M bin/x", nil }
			HoldMinorNote(m, log.out())
			if calls != 0 {
				t.Errorf("the files were read %d times, want 0", calls)
			}
		})
	}
}

// If an --asked-file run's PR no story lists merges in the plugin's own repo with no note, reads a story it
// does not have, or takes the story's words, a row goes red. So does a note for files the gate ships as a
// patch or the board alone, or in another repo, on a board at the project root and on one in a folder.
func TestHoldMinorNoteUnlisted(t *testing.T) {
	const note = "say: note: " + holdTestURL + " is in no story, so it has no fix: true or port: true, and the next release after it is a minor"
	for _, root := range []bool{true, false} {
		b := "board/"
		if root {
			b = ""
		}
		for _, c := range []struct {
			name, files   string
			other, failed bool
			log           holdTestLog
		}{
			{"code", "M cmd/x.go", false, false, holdTestLog{"own o/r", "files", note}},
			{"tests and code", "M tests/a_test.sh\nM cmd/x.go", false, false, holdTestLog{"own o/r", "files", note}},
			{"a failed files read", "M tests/a_test.sh", false, true, holdTestLog{"own o/r", "files", note}},
			{"no files", "", false, false, holdTestLog{"own o/r", "files", note}},
			{"tests only", "M tests/a_test.sh\nA tests/b_test.sh\n", false, false, holdTestLog{"own o/r", "files"}},
			{"board only", "D " + b + "stories/s.md\nM " + b + "Board.base", false, false, holdTestLog{"own o/r", "files"}},
			{"another repo", "M cmd/x.go", true, false, holdTestLog{"own o/r"}},
		} {
			t.Run(fmt.Sprintf("%s, a board at the root %v", c.name, root), func(t *testing.T) {
				var log holdTestLog
				m := holdTestMinor(&log, "stories/plain.md", root, !c.other, c.files, c.failed)
				m.Story, m.Target, m.Unlisted = "", holdTestURL, true
				HoldMinorNote(m, log.out())
				if !reflect.DeepEqual(log, c.log) {
					t.Errorf("log:\n got %q\nwant %q", log, c.log)
				}
			})
		}
	}
}

// If port_unlisted refuses on a failed read or a stray line, passes a refusal line or a stopped read,
// takes another PR's refusal for its own, or warns with other words, a row goes red.
func TestHoldPortUnlisted(t *testing.T) {
	const read = "read o/r 7 hhhh main story/s1"
	refusal := "#7 changes tests/x_test.sh, not in board/stories/s1.md's touches at the base"
	stopped := HoldVerdict{Refusal: "stopped while it read whether the story's touches list each tests/ file " + holdTestURL + " changes"}
	warn := func(why string) string {
		return "warn: warning: merge: cannot tell whether the story's touches list each tests/ file " + holdTestURL + " changes (" + why + "); merge --release checks it again"
	}
	for _, c := range []struct {
		name, out string
		rc        int
		want      HoldVerdict
		log       holdTestLog
	}{
		{"an empty answer", "", 0, HoldVerdict{}, holdTestLog{read}},
		{"a newline alone", "\n", 0, HoldVerdict{}, holdTestLog{read}},
		{"a refusal line", refusal + "\n", 0, HoldVerdict{Refusal: refusal}, holdTestLog{read}},
		{"another PR's refusal", "#8 changes tests/x_test.sh", 0, HoldVerdict{}, holdTestLog{read, warn("#8 changes tests/x_test.sh")}},
		{"a HUP", "anything", 129, stopped, holdTestLog{read}},
		{"an INT", "", 130, stopped, holdTestLog{read}},
		{"a TERM", "anything", 143, stopped, holdTestLog{read}},
		{"a failed read", "a line\nfailed: gh cannot read the PR", 1, HoldVerdict{}, holdTestLog{read, warn("gh cannot read the PR")}},
		{"a stray line", "a stray line", 0, HoldVerdict{}, holdTestLog{read, warn("a stray line")}},
		{"a refusal line from a read that failed", "#7 changes tests/x_test.sh", 1, HoldVerdict{}, holdTestLog{read, warn("#7 changes tests/x_test.sh")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var log holdTestLog
			got := HoldPortUnlisted(HoldPort{
				URL: holdTestURL, Repo: "o/r", N: "7", Head: "hhhh", Base: "main", HeadRef: "story/s1",
				Read: func(repo, n, head, base, headRef string) (string, int) {
					log.add("read %s %s %s %s %s", repo, n, head, base, headRef)
					return c.out, c.rc
				},
			}, log.out())
			holdTestCheck(t, got, c.want, log, c.log)
		})
	}
}

// If the release freeze lets a story, --lead, --board or fix-main merge past the file, holds --release,
// holds with no file, or lets an unreadable file through, a row goes red. A fix-main story's PR takes
// the story route, so its row is the story route's under the red base's exemption it never reaches.
func TestHoldRelease(t *testing.T) {
	frozen := "held: release freeze for v0.48.11 since 2026-12-25T12:30Z; rerun this merge after the lead lifts it"
	unreadable := "held: release freeze file .swarm/release-freeze cannot be read; rerun this merge after the lead lifts it"
	file := func(text string, found bool, err error) func() (string, bool, error) {
		return func() (string, bool, error) { return text, found, err }
	}
	there, gone := file("0.48.11 2026-12-25T12:30Z\n", true, nil), file("", false, nil)
	for _, c := range []struct {
		name, route string
		read        func() (string, bool, error)
		want        string
	}{
		{"story", "", there, frozen},
		{"fix-main", "", there, frozen},
		{"lead", LeadFlag, there, frozen},
		{"board", RouteBoard, there, frozen},
		{"release", RouteRelease, there, ""},
		{"a v before the version", "", file("v0.48.11 2026-12-25T12:30Z", true, nil), frozen},
		{"story, no file", "", gone, ""},
		{"lead, no file", LeadFlag, gone, ""},
		{"board, no file", RouteBoard, gone, ""},
		{"release, no file", RouteRelease, gone, ""},
		{"empty file", "", file("", true, nil), unreadable},
		{"one word", LeadFlag, file("0.48.11\n", true, nil), unreadable},
		{"three words", RouteBoard, file("0.48.11 at 12:30Z\n", true, nil), unreadable},
		{"a read that fails", "", file("", true, errors.New("permission denied")), unreadable},
		{"a read that fails, not found", "", file("", false, errors.New("permission denied")), unreadable},
		{"release, unreadable", RouteRelease, file("", true, errors.New("permission denied")), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := HoldRelease(HoldFreeze{Route: c.route, Read: c.read}); got != c.want {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}
