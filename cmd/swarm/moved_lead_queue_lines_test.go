package main

// The lines each kind of item gives a poll: what wait_lead_agents, wait_lead_lines, wait_lead_refused and
// wait_lead_review held through swarm.sh as bash tests under tests/. The texts are internal/leadagents',
// internal/prqueue's and internal/usage's own tests'; these hold that a poll prints each one, once.

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/leadwait"
)

const (
	movedLeadQueueLinesH2    = movedLeadQueueOlderH
	movedLeadQueueLinesMerge = "merge: s " + leadWaitTestURL
	movedLeadQueueLinesStop  = "review-s stopped on " + leadWaitTestHead + ": merge: the head is not green: test pending"
	movedLeadQueueLinesRead  = ".swarm/usage-reading"
	// movedLeadQueueLinesStart is what gh.log's lines of a head's check runs start with, before its sha.
	movedLeadQueueLinesStart = "api --paginate repos/o/r/commits/"
)

// movedLeadQueueLinesStep is one poll: what changes before it, all it prints (nothing when lines is empty),
// and what holds after it.
type movedLeadQueueLinesStep struct {
	rule  string
	do    func(m *movedLeadQueue)
	lines []string
	after func(m *movedLeadQueue)
}

// movedLeadQueueLinesEpic makes epic e active, its conductor running, and story s of it with lines.
func movedLeadQueueLinesEpic(m *movedLeadQueue, lines ...string) {
	m.t.Helper()
	m.put("docs/epics/e.md", "---\nstatus: active\n---\n\n# e\n")
	m.item("s", append([]string{"kind: code", "epic: e"}, lines...)...)
	m.listed("conduct-e:working")
}

// movedLeadQueueLinesRefused is movedLeadQueueLinesEpic with s's PR reviewed and its merge refused as refusal
// says, none when it is empty.
func movedLeadQueueLinesRefused(m *movedLeadQueue, refusal string, lines ...string) {
	m.t.Helper()
	movedLeadQueueLinesEpic(m, append([]string{"status: review", "prs: " + leadWaitTestURL}, lines...)...)
	m.event("review", "s", 10*time.Minute, "ok ("+leadWaitTestURL+")")
	if refusal != "" {
		m.event("merge", "s", 9*time.Minute, refusal)
	}
}

// movedLeadQueueLinesNote writes the review agent's stop note for s, and its tell to conduct-e, that long ago.
func movedLeadQueueLinesNote(m *movedLeadQueue, ago time.Duration) {
	m.t.Helper()
	at := clock.Real().Add(-ago)
	for rel, text := range map[string]string{"s.stop.md": movedLeadQueueLinesStop, "s.stop.told": "conduct-e"} {
		m.put(".swarm/reviews/"+rel, text+"\n")
		tellMust(m.t, os.Chtimes(m.path(".swarm/reviews/"+rel), at, at))
	}
}

// movedLeadQueueLinesDirty makes slug's worktree a repo of one commit, pushed nowhere, with an uncommitted edit
// on it, and gives the commit's time as the sign hold names it.
func movedLeadQueueLinesDirty(m *movedLeadQueue, slug string) string {
	m.t.Helper()
	const at = "2026-10-29T10:00:00Z"
	rel := "proj-wt/" + slug
	m.set(rel+"/f", "a\n")
	for _, args := range [][]string{{"init", "-q"}, {"config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*"}, {"add", "f"}, {"commit", "-qm", "f"}} {
		cmd := exec.Command("git", append([]string{"-C", m.root + "/" + rel, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_COMMITTER_DATE="+at)
		if out, err := cmd.CombinedOutput(); err != nil {
			m.t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	m.set(rel+"/f", "b\n")
	return at
}

// movedLeadQueueLinesTurn is a session log's line for a turn of a million tokens on model, that long ago.
func movedLeadQueueLinesTurn(id, model string, ago time.Duration) string {
	return `{"timestamp":"` + movedLeadQueueAgo(ago) + `","message":{"id":"` + id + `","model":"` + model + `","usage":{"input_tokens":1000000}}}` + "\n"
}

// movedLeadQueueLinesChecks is how many reads gh.log holds of sha's check runs.
func (m *movedLeadQueue) movedLeadQueueLinesChecks(sha string) int {
	return m.logged("gh", movedLeadQueueLinesStart+sha+"/check-runs")
}

// movedLeadQueueLinesReview is `swarm.sh review <slug> <PR URL>`, in this process.
func movedLeadQueueLinesReview(m *movedLeadQueue, slug, url string) {
	m.t.Helper()
	c, _, errs := m.call(m.t, m.env, slug, url)
	if code := reviewCmd(c); code != 0 {
		m.t.Fatalf("review %s: exit %d, stderr %q", slug, code, errs)
	}
}

// If a poll left out a kind of line, printed one beside it, or printed it again while it stood, the lead would
// miss what waits on it, act on a refusal twice, or wake for old news: this goes red, naming the kind. Each
// case is one board, and each step one poll of it.
func TestMovedLeadQueueLines(t *testing.T) {
	const stopped = "stopped: s (" + movedLeadQueueLinesStop + "), exit: act on its why as conduct-e's review rule says, or start a conductor for the story and send it the note with swarm.sh tell <conductor> note "
	type steps = []movedLeadQueueLinesStep
	// held is a case of a merge refused with refusal, for what the protected-path check found (none for ""),
	// whose merge: line why ends.
	held := func(refusal, what, why string, lines ...string) steps {
		return steps{{"a held: refusal gives its merge: line alone, on the first poll", func(m *movedLeadQueue) {
			movedLeadQueueLinesRefused(m, "held: s "+refusal, lines...)
			if what != "" {
				m.put(".swarm/board-state/stories/s", "protected: "+leadWaitTestURL+" "+leadWaitTestHead+" "+strconv.FormatInt(clock.Real().Unix(), 10)+" "+what+"\n")
			}
		}, []string{movedLeadQueueLinesMerge + why}, nil}, {rule: "and none on the next"}}
	}
	for _, c := range []struct {
		name  string
		cfg   []string
		steps func(m *movedLeadQueue) steps
	}{
		{"reported", nil, func(*movedLeadQueue) steps {
			return steps{{"a conductor's report with a story still an agent's prints reported:", func(m *movedLeadQueue) {
				movedLeadQueueLinesEpic(m, "status: ready")
				m.put(".swarm/conduct-e.report.md", "# conduct-e report\n")
			}, []string{"reported: e (1 stories still an agent's), exit: swarm.sh conduct e"}, nil}, {rule: "and none on the next poll"}}
		}},
		{"sign-blocked", nil, func(*movedLeadQueue) steps {
			return steps{{"a live builder that cannot sign its uncommitted work prints sign-blocked:", func(m *movedLeadQueue) {
				m.item("b", "kind: code", "status: ready")
				m.listed("b:working")
				m.event("incident", "b", 0, "sign-blocked: b (unsigned work since "+movedLeadQueueLinesDirty(m, "b")+")")
			}, []string{leadAgentLinesTestSign}, nil}, {rule: "and none on the next poll"}}
		}},
		{"unpushed", nil, func(*movedLeadQueue) steps {
			return steps{{"a live builder with a clean codex round and nothing pushed since prints unpushed:", func(m *movedLeadQueue) {
				m.item("b", "kind: code", "status: ready")
				m.listed("b:working")
				movedLeadQueueLinesDirty(m, "b")
				m.event("codex-review", "main", time.Hour, "ok ~~ slug=b role=code codex=reviewed findings=0")
			}, []string{"unpushed: b (codex clean 30 min ago, nothing pushed), exit: swarm.sh wait --idle b && swarm.sh tell b nudge <file>, in the background"}, nil},
				{rule: "and none on the next poll"}}
		}},
		{"plan-stalled", nil, func(*movedLeadQueue) steps {
			return steps{{"a working plan agent that has written nothing for an hour prints plan-stalled:", func(m *movedLeadQueue) {
				// The epic is older than its start mark, or the mark would be an earlier plan's.
				m.put("docs/epics/pl.md", "---\nstatus: active\n---\n\n# pl\n")
				m.put(".swarm/pl/started/survey-pl", "")
				for rel, ago := range map[string]time.Duration{"docs/epics/pl.md": 3 * time.Hour, ".swarm/pl/started/survey-pl": 2 * time.Hour} {
					at := clock.Real().Add(-ago)
					tellMust(m.t, os.Chtimes(m.path(rel), at, at))
				}
				m.listed("survey-pl:working")
				m.put(".swarm/state/scope-pl", "w:p1 survey-pl\n")
			}, []string{"plan-stalled: pl survey (output unchanged 60 min, working), exit: herdr pane close w:p1, then /swarm-dev:plan-epic pl (it starts that agent again from its .partial)"}, nil},
				{rule: "and none on the next poll"}}
		}},
		{"note", nil, func(m *movedLeadQueue) steps {
			const note = ".swarm/inbox/to-lead-e-refused.md"
			line := func(text string) []string {
				return []string{"note: " + m.path(note) + ": " + text + ", exit: read it, then delete it"}
			}
			return steps{
				{"a conductor's note to the lead prints note:", func(m *movedLeadQueue) { m.put(note, "\n# story x was refused\nwhy\n") }, line("# story x was refused"), nil},
				{rule: "and none on the next poll"},
				{"and again once its first line changes", func(m *movedLeadQueue) { m.put(note, "# story x was refused again\n") }, line("# story x was refused again"), nil},
			}
		}},
		{"held beside a running conductor", nil, func(*movedLeadQueue) steps {
			return steps{{"a new held story wakes the lead while a conductor runs", func(m *movedLeadQueue) {
				m.listed("conduct-e:working")
				m.put(".swarm/state/tab-n", "w:c conduct-e\nw:n n\n")
				m.item("n", "kind: lead", "status: ready", "escalated_from: code", "held_for: cleared-on-error")
			}, []string{"held: n (cleared-on-error)"}, func(m *movedLeadQueue) {
				m.is("the poll asks herdr for its agent list once, and reads no pane", leadWaitTestLog(m.root, "herdr.log"), "agent list\n")
				m.is("and leaves the panes' records as they are", m.read(".swarm/state/tab-n"), "w:c conduct-e\nw:n n\n")
			}}, {rule: "and none on the next poll"}}
		}},
		{"usage", []string{leadWaitUsageKey + "=25"}, func(m *movedLeadQueue) steps {
			const layout, log = "2006-01-02T15:04:05Z", "claude/-proj/s.jsonl"
			read, resets := clock.Real().Add(-time.Minute).UTC(), clock.Real().Add(72*time.Hour).UTC()
			turns := movedLeadQueueLinesTurn("o1", "claude-opus-5-5", 2*time.Minute) + movedLeadQueueLinesTurn("f1", "claude-fable-5-2", 110*time.Second)
			m.env = append(m.env, leadEnvUsageEvery+"=0")
			return steps{{"an estimate past usage_warn_percent prints usage:, calibrated by the reading", func(m *movedLeadQueue) {
				m.put(movedLeadQueueLinesRead, read.Format(layout)+" "+resets.Format(layout)+" 30 20\n")
				m.set(log, turns)
			}, []string{"usage: estimate 30% of the week from " + resets.Add(-7*24*time.Hour).Format(time.DateOnly) +
				" and 20% of Fable's own limit, at or past usage_warn_percent 25 (calibrated " + read.Format("2006-01-02T15:04") +
				"+00:00; /usage is the truth), exit: check /usage, as nothing stops on this"}, nil},
				{rule: "and none on the next poll of that week, though the estimate grew", do: func(m *movedLeadQueue) {
					m.set(log, turns+movedLeadQueueLinesTurn("o2", "claude-opus-5-5", 30*time.Second))
				}}}
		}},
		{"stopped", []string{"merge=agent"}, func(m *movedLeadQueue) steps {
			return steps{
				{rule: "a stop note inside its grace prints nothing", do: func(m *movedLeadQueue) {
					movedLeadQueueLinesRefused(m, "the head is not green: test pending")
					movedLeadQueueLinesNote(m, 0)
				}},
				{"past it, its stopped: line alone", func(m *movedLeadQueue) { movedLeadQueueLinesNote(m, time.Hour) },
					[]string{stopped + m.path(".swarm/reviews/s.stop.md")}, nil},
				{rule: "and none on the next poll"},
			}
		}},
		{"held for money", []string{"merge=agent"}, func(*movedLeadQueue) steps {
			return held("costs money; the user merges it ~~ hold=money", "", "", "costs: money")
		}},
		{"held for a protected path", []string{"merge=agent"}, func(*movedLeadQueue) steps {
			return held("changes .github/workflows/ci.yml, which only the user merges; the user merges it ~~ hold=protected",
				".github/workflows/ci.yml", " (held: changes .github/workflows/ci.yml; exit: the user merges it)")
		}},
		{"held for unread files", []string{"merge=agent"}, func(*movedLeadQueue) steps {
			return held("(its files could not be read: gh: HTTP 502); the user merges it ~~ hold=protected",
				"unreadable: gh: HTTP 502", " (held: its files could not be read: gh: HTTP 502; exit: the user merges it)")
		}},
		{"held for a check that could not run", []string{"merge=agent"}, func(*movedLeadQueue) steps {
			return held("(the protected-path check on its files exited 2); the user merges it ~~ hold=protected",
				"unreadable: the protected-path check could not run", " (held: its files could not be read: the protected-path check could not run; exit: the user merges it)")
		}},
		{"held for dropped base lines", []string{"merge=agent"}, func(*movedLeadQueue) steps {
			const exit = "the builder restores them in a commit of its own, or the user reads the PR's answer and merges by hand"
			return held("(dropped base lines: 2, first a.sh: x); "+exit+" ~~ hold=dropped-lines",
				"dropped base lines: 2, first a.sh: x", " (held: dropped base lines: 2, first a.sh: x; exit: "+exit+")")
		}},
		{"a stop note under merge = human", []string{"merge=human"}, func(*movedLeadQueue) steps {
			return steps{{"a PR that waits on the user's merge prints merge:, and no stopped: for its note", func(m *movedLeadQueue) {
				movedLeadQueueLinesRefused(m, "")
				movedLeadQueueLinesNote(m, time.Hour)
			}, []string{movedLeadQueueLinesMerge}, nil}}
		}},
		{"a review story's head", nil, func(*movedLeadQueue) steps {
			// checks is a step's check of how many times it read the check runs of the head sha.
			checks := func(rule, sha string, n int) func(m *movedLeadQueue) {
				return func(m *movedLeadQueue) {
					m.is(rule, m.movedLeadQueueLinesChecks(sha), n)
					m.relog("gh")
				}
			}
			return steps{
				{"a red head prints nothing", func(m *movedLeadQueue) {
					m.item("s", "kind: code", "status: review", "prs: "+leadWaitTestURL)
					m.set(leadWaitTestHead+".checks", `{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"failure","html_url":"u"}]}`)
				}, nil, nil},
				{"once green, it prints merge:", func(m *movedLeadQueue) { m.unset(leadWaitTestHead+".checks", "gh.log") }, []string{movedLeadQueueLinesMerge}, func(m *movedLeadQueue) {
					m.is("and logs lead-woken once", m.events("lead-woken", "s"), 1)
					checks("ci_gate reads a green head once", leadWaitTestHead, 1)(m)
				}},
				{"and none on the next poll", nil, nil, checks("nor reads that head's checks again", leadWaitTestHead, 0)},
				{"a new head that is green prints nothing new", func(m *movedLeadQueue) { m.set("head", movedLeadQueueLinesH2+"\n") }, nil,
					checks("ci_gate reads the new head", movedLeadQueueLinesH2, 1)},
				{"a poll whose gh pr view fails prints nothing", func(m *movedLeadQueue) { m.set("view.fail", "") }, nil, nil},
				{"nor does the next, which can read the head", func(m *movedLeadQueue) { m.unset("view.fail", "gh.log") }, nil,
					checks("and the green head outlived the failed read", movedLeadQueueLinesH2, 0)},
			}
		}},
		{"a check read that hangs", nil, func(m *movedLeadQueue) steps {
			var start time.Time
			return steps{
				{"it is cut at SWARM_LEAD_PRS_WAIT and prints unread:, not merge:", func(m *movedLeadQueue) {
					m.item("s", "kind: code", "status: review", "prs: "+leadWaitTestURL)
					m.set("checks.hang", "")
					m.env = append(m.env, leadEnvPRsWait+"=1")
					start = time.Now()
				}, []string{"unread: s " + leadWaitTestURL + " (wait --lead could not read a PR's head, CI or review-bot threads: gh failed or timed out), exit: check gh auth status and that gh can see the repo, and tell the user if either fails"}, func(m *movedLeadQueue) {
					m.check("and is not waited for", time.Since(start) < 40*time.Second)
				}},
				{rule: "and none on the next poll"},
				{"once the read answers, merge:", func(m *movedLeadQueue) {
					m.unset("checks.hang")
					m.env = append(m.env, leadEnvPRsWait+"=30")
				}, []string{movedLeadQueueLinesMerge}, nil},
			}
		}},
		{"a green head under merge = agent", []string{"merge=agent"}, func(*movedLeadQueue) steps {
			return steps{
				{rule: "a green story its review agent merges prints nothing", do: func(m *movedLeadQueue) { movedLeadQueueLinesRefused(m, "") }},
				{rule: "nor does one with two PRs", do: func(m *movedLeadQueue) {
					m.item("s", "kind: code", "epic: e", "status: review", "prs: "+leadWaitTestURL+" "+strings.TrimSuffix(leadWaitTestURL, "7")+"8")
				}},
			}
		}},
		{"a story whose HLD grants merge", []string{"merge=human"}, func(*movedLeadQueue) steps {
			hld := func(m *movedLeadQueue, grants string) {
				m.put("docs/hld/g.md", "---\nstatus: agreed\ngrants: ["+grants+"]\n---\n\n# g\n")
			}
			return steps{
				{rule: "with no merge grant, a reviewed PR whose review agent went is the user's: nothing", do: func(m *movedLeadQueue) {
					m.set(leadWaitTestHead+".checks", `{"total_count":1,"check_runs":[{"name":"test","status":"in_progress","conclusion":null,"html_url":"u"}]}`)
					hld(m, "epics, stories")
					movedLeadQueueLinesEpic(m, "status: review", "prs: "+leadWaitTestURL)
					m.put("docs/epics/e.md", "---\nstatus: active\nhld: g\n---\n\n# e\n")
					m.put(".swarm/briefs/review-s.md", "Review "+leadWaitTestURL+", the PR of story s, at its head "+leadWaitTestHead+", in this worktree.\n")
					m.put(".swarm/reviews/s.head", leadWaitTestHead+"\n")
					m.set("proj-wt/s/f", "")
					for i, command := range []string{"story", "review-agent", "review", "close"} {
						m.event(command, "s", time.Hour-time.Duration(i)*time.Minute)
					}
				}},
				{"with one, it needs the lead: no-review:", func(m *movedLeadQueue) { hld(m, "merge") },
					[]string{"no-review: s " + leadWaitTestURL + ", exit: swarm.sh review-agent s " + leadWaitTestURL + ", or the fallback reviewer"}, nil},
			}
		}},
		{"kept", nil, func(*movedLeadQueue) steps {
			return steps{
				{"a kept PR prints kept:, never merge:, though its head is green", func(m *movedLeadQueue) {
					m.item("s", "kind: code", "status: review", "prs: "+leadWaitTestURL, "kept: 2026-10-22 close stalled (not reviewed)")
				}, []string{"kept: s " + leadWaitTestURL + " (not reviewed)"}, nil},
				{"once swarm.sh review clears kept:, it prints merge:", func(m *movedLeadQueue) { movedLeadQueueLinesReview(m, "s", leadWaitTestURL) },
					[]string{movedLeadQueueLinesMerge}, nil},
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := movedLeadQueueNew(t, c.cfg...)
			for _, s := range c.steps(m) {
				if s.do != nil {
					s.do(m)
				}
				m.poll()
				code := 1
				if len(s.lines) > 0 {
					code = 0
				}
				m.says(s.rule, code, s.lines...)
				if s.after != nil {
					s.after(m)
				}
			}
		})
	}
	t.Run("a story file it cannot read", func(t *testing.T) {
		m := movedLeadQueueNew(t)
		m.item("h", "kind: lead", "status: ready", "escalated_from: code", "held_for: paused")
		m.poll()
		m.says("the good poll prints its held: line", 0, "held: h (paused)")
		seen := m.read(".swarm/lead/seen")
		m.item("n", "kind: lead", "status: ready", "escalated_from: code", "held_for: paused")
		leadReadsTestLock(t, m.path("docs/stories/h.md"))
		m.poll()
		m.is("the poll fails", m.code, 1)
		m.check("saying one wait-failed: line on stdout, and which file on stderr",
			strings.HasPrefix(m.out, "wait-failed: exit 1, exit: swarm.sh wait --lead\n") && strings.Count(m.out, "wait-failed:") == 1 && strings.Contains(m.out, "docs/stories/h.md"))
		m.is("and seen stays as the good poll left it", m.read(".swarm/lead/seen"), seen)
	})
}

// If the fold's word that a merge came in, or which stories merged, did not reach the poll, a merged story's
// line would stand until the next heads pass was due, or wake the lead again: this goes red.
func TestMovedLeadQueueLinesMerged(t *testing.T) {
	m := movedLeadQueueNew(t)
	m.item("s", "kind: code", "status: review", "prs: "+leadWaitTestURL)
	m.poll()
	m.says("the good poll prints its merge: line", 0, movedLeadQueueLinesMerge)
	m.relog("gh")
	folds := 0
	m.pollsWith(4, func(d *leadwait.Deps) {
		fold := d.Fold
		d.Fold = func(lines string, quiet bool) bool {
			printed := fold(lines, quiet)
			if folds++; folds == 2 {
				m.is("a poll with no merge event makes no heads pass of its own", m.logged("gh", movedLeadQueueLists), 1)
				m.event("merge", "s", 0)
			}
			return printed
		}
	}, leadEnvHeadsEvery+"=3600")
	m.is("a merge event runs one heads pass on the next poll", m.logged("gh", movedLeadQueueLists), 2)
	m.is("and the queue it saves names no line for the story", strings.TrimSpace(m.read(".swarm/lead/seen")), "")
}

// If the poll did not read herdr again before it prints a line that says an agent is missing, a builder that
// started after the poll's first read would be started twice: this goes red.
func TestMovedLeadQueueLinesReadsHerdrAgain(t *testing.T) {
	m := movedLeadQueueLocal(t)
	m.item("b", "kind: code", "status: ready", "touches: [b.sh]")
	old := clock.Real().Add(-24 * time.Hour)
	tellMust(t, os.Chtimes(m.path("docs/stories/b.md"), old, old))
	m.pollsWith(1, func(d *leadwait.Deps) {
		fold := d.Fold
		d.Fold = func(lines string, quiet bool) bool { m.listed("b:working"); return fold(lines, quiet) }
	})
	m.silent("an idle: line whose builder the second read lists does not print")
	m.is("herdr's list is read twice on that poll", m.logged("herdr", "agent list"), 2)
	m.listed()
	m.poll()
	m.says("a later poll whose two reads both lack it prints the line", 0, "idle: b is ready with no build, exit: swarm.sh story --strict b")
}
