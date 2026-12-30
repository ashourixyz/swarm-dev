package main

// The cases tests/flow_test.sh held of flow's idle_slots section: how long ready stories waited while no
// build of theirs ran, under a conductor and with none.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// movedReportsIdleFx is a project root/idle whose runs read no gh.
type movedReportsIdleFx struct{ root, p string }

func movedReportsIdleSetup(t *testing.T) movedReportsIdleFx {
	t.Helper()
	root := movedReportsRoot(t)
	f := movedReportsIdleFx{root: root, p: root + "/idle"}
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	writeExecutable(t, root+"/bin/gh", movedReportsFlowGh)
	tellWrite(t, f.p+"/.swarm/events.tsv", "")
	tellWrite(t, f.p+"/.swarm/agents.tsv", "")
	movedReportsGit(t, f.p, "init", "-q")
	return f
}

// do runs a script of one step a line on the board, on 2026-10-01 unless a time names its day:
//
//	epic <slug> <status>
//	story <slug> <epic> <touches> [<field>: <value>; ...]  a ready code story; - for no epic; a later kind or status wins
//	state <slug> <status>                                   the board state's status of it
//	log <session> <slug> <time>                             a session log that starts and ends then
//	build <slug> <session or ->                             its line in agents.tsv
//	ev <time> <command> <slug> [<outcome>]                  its line in events.tsv
func (f movedReportsIdleFx) do(t *testing.T, script string) {
	t.Helper()
	at := func(s string) string {
		if len(s) == len("15:04") {
			s = "2026-10-01T" + s
		}
		return s + ":00Z"
	}
	for _, l := range strings.Split(strings.TrimSpace(script), "\n") {
		w := strings.SplitN(strings.TrimSpace(l), " ", 4)
		switch w[0] {
		case "epic":
			tellWrite(t, f.p+"/docs/epics/"+w[1]+".md", "---\nstatus: "+w[2]+"\n---\n")
		case "story":
			touches, more, _ := strings.Cut(w[3], " | ")
			fields := map[string]string{"kind": "code", "status": "ready", "epic": w[2], "touches": "[" + touches + "]"}
			for _, kv := range strings.Split(more, "; ") {
				if k, v, ok := strings.Cut(kv, ": "); ok {
					fields[k] = v
				}
			}
			body := "---\n"
			for _, k := range []string{"kind", "status", "epic", "repo", "touches"} {
				if v := fields[k]; v != "" && v != "-" {
					body += k + ": " + v + "\n"
				}
			}
			tellWrite(t, f.p+"/docs/stories/"+w[1]+".md", body+"---\n")
		case "state":
			tellWrite(t, f.p+"/.swarm/board-state/stories/"+w[1], "status: "+w[2]+"\n")
		case "log":
			movedReportsFlowLog(t, f.root, "idle", w[1], w[2], at(w[3]), "", "")
		case "build":
			movedReportsAppend(t, f.p+"/.swarm/agents.tsv", movedReportsFlowBuild("2026-10-01", w[1], w[2]))
		case "ev":
			slug, outcome, _ := strings.Cut(w[3], " ")
			if outcome == "" {
				outcome = "ok"
			}
			movedReportsAppend(t, f.p+"/.swarm/events.tsv", movedReportsFlowEvent(at(w[1]), w[2], slug, outcome))
		default:
			t.Fatalf("no such step: %s", l)
		}
	}
}

// commit commits what is staged of the board at the time at.
func (f movedReportsIdleFx) commit(t *testing.T, at, message string) {
	t.Helper()
	movedReportsGitIn(t, f.p, []string{"GIT_AUTHOR_DATE=" + at, "GIT_COMMITTER_DATE=" + at}, "", "commit", "-qm", message)
}

// merged commits slug's story, then its deletion, as a merge of its PR leaves the board.
func (f movedReportsIdleFx) merged(t *testing.T, slug string) {
	t.Helper()
	file := "docs/stories/" + slug + ".md"
	movedReportsGit(t, f.p, "add", file)
	f.commit(t, "2026-12-01T00:00:00Z", slug)
	movedReportsGit(t, f.p, "rm", "-q", file)
	f.commit(t, "2026-12-01T00:00:01Z", slug+" merged")
}

// idle is flow's idle_slots section with args, and its stderr's lines before the heading.
func (f movedReportsIdleFx) idle(t *testing.T, args ...string) string {
	t.Helper()
	_, out := movedReportsRun(t, f.p, movedReportsEnv(t, f.root, "SWARM_FLOW_SECTIONS=idle_slots"), append([]string{"flow"}, args...)...)
	return strings.TrimSpace(strings.Replace(out, "## idle_slots\n", "", 1))
}

// movedReportsIdleHead is the section's header.
const movedReportsIdleHead = "epic\tidle_min\tno_conductor_min\tmost_ready"

// movedReportsIdleRow is the header and one epic's row: its idle minutes, those with no conductor and the most ready.
func movedReportsIdleRow(epic string, idle, none, most int) string {
	return fmt.Sprintf("%s\n%s\t%d\t%d\t%d", movedReportsIdleHead, epic, idle, none, most)
}

// The base rules, on one board that grows. If a ready story's wait under a conductor were not idle, or
// one with no conductor counted as idle, the first case fails; if touches did not hold a story back, a
// build from before --since included, or a story never built did not wait to the window's end, or
// board-state did not ready one, or the same file in another repo clashed, the rest do.
func TestMovedReportsIdleConductor(t *testing.T) {
	t.Parallel()
	f := movedReportsIdleSetup(t)
	f.do(t, `epic e9 active
epic e10 active
story ia e9 src/a.sh
story ib e9 src/b.sh
story ic e10 src/c.sh
state ib review
log sia ia 10:10
log sib ib 09:30
log sic ic 12:20
ev 09:00 conduct e9
ev 10:00 unblock ia
ev 11:00 close ib
ev 12:00 unblock ic`)
	// ib's day in agents.tsv is the 30th, so --since 2026-10-01 leaves it out of flow's windowed stories.
	tellWrite(t, f.p+"/.swarm/agents.tsv", movedReportsFlowBuild("2026-10-01", "ia", "sia")+movedReportsFlowBuild("2026-09-30", "ib", "sib")+movedReportsFlowBuild("2026-10-01", "ic", "sic"))
	movedReportsIs(t, "a ready story under its conductor is idle, and one with none counts under no conductor", f.idle(t), movedReportsIdleHead+"\ne10\t0\t20\t1\ne9\t10\t0\t1\nall\t10\t20\t1")
	movedReportsIs(t, "--epic prints that epic's row alone", f.idle(t, "--epic", "e9"), movedReportsIdleRow("e9", 10, 0, 1))
	f.do(t, "story ia e9 src/a.sh:f\nstory ib e9 src/b.sh, src/a.sh:f")
	movedReportsIs(t, "a story that clashes with a running build is not idle, one from before --since too", f.idle(t, "--since", "2026-10-01", "--epic", "e9"), movedReportsIdleRow("e9", 0, 0, 1))
	f.do(t, "story id e9 src/d.sh\nev 13:00 unblock id")
	movedReportsIs(t, "a ready story with no build yet is idle to the window's end", f.idle(t, "--until", "2026-10-01", "--epic", "e9"), movedReportsIdleRow("e9", 660, 0, 1))
	// ie's file says blocked and its board-state ready. ig builds from 13:00 on, touching src/d.sh in repo other.
	f.do(t, `story ie e9 src/d.sh | status: blocked
state ie ready
ev 13:00 unblock ie
story ig e9 src/d.sh | repo: other
log sig ig 13:00
build ig sig`)
	movedReportsIs(t, "a story readied in board-state is ready, and its file in another repo is no clash", f.idle(t, "--until", "2026-10-01", "--epic", "e9"), movedReportsIdleRow("e9", 660, 0, 2))
	movedReportsIs(t, "with nothing ready in the window, a line says so", f.idle(t, "--since", "2026-09-01", "--until", "2026-09-01"), "no story was ready in the window")
	movedReportsIs(t, "with nothing ready of an epic, a line says so", f.idle(t, "--since", "2026-10-02", "--epic", "nope"), "no story of epic nope was ready in the window")
}

// movedReportsIdleLong are three slugs of over 32 characters, which agents.tsv holds cut to 32.
var movedReportsIdleLong = [...]string{"a-story-whose-slug-runs-past-thirty-two", "another-story-whose-slug-is-over-32", "a-third-story-whose-slug-is-over-32"}

// Which events ready a story and which end its wait, an epic a case, none with a conductor: every minute
// waited counts under no conductor. Each case's board is alone in its epic, so the runs go at once. If a
// readying event (an unblock, a board commit, a close, a reset, a reconcile's reopen) were missed or
// taken at another time, a build with no session log not counted as one, a review's close read as a drop,
// a close matched to the wrong build, or a story next would not build counted, its case's minutes change.
func TestMovedReportsIdleReadying(t *testing.T) {
	t.Parallel()
	f := movedReportsIdleSetup(t)
	cut := func(i int) string { return movedReportsIdleLong[i][:32] }
	const pr = "ok (https://github.com/o/r/pull/9)"
	const none = -1 // no story of the epic was ready
	cases := []struct {
		epic, name    string
		minutes, most int
		script        string
	}{
		{"e11", "a story is ready from the later of its unblock and the board's commit to its status", 240, 1, "ev 09:00 unblock ih\nstory ih e11 src/h.sh"},
		{"e12", "a story readied on a board branch is ready from the merge, not the branch commit", 120, 1, "story ij e12 src/j.sh"},
		{"e13", "a story a close sent back to ready waits again from that close", 550, 1,
			"story il e13 src/l.sh\nlog sil il 14:00\nbuild il sil\nev 13:50 unblock il\nev 15:00 close il"},
		{"e14", "a ready story in a later epic is not waiting", none, 0, "epic e14 later\nstory in e14 src/n.sh\nev 23:00 unblock in"},
		{"e15", "a build with no session log still counts as a build", none, 0, "story io e15 src/o.sh\nbuild io -\nev 10:00 unblock io"},
		{"e16", "a close after a build with no session log sends its story back to ready", 540, 1,
			"story ip e16 src/p.sh\nbuild ip -\nev 10:00 unblock ip\nev 15:00 close ip"},
		// it's retry starts when the build before it ended, not at 00:00, so it holds iu back.
		{"e17", "a same-day retry with no session log keeps its order after the build it followed", 0, 1,
			"story it e17 src/t.sh\nstory iu e17 src/t.sh\nlog sit it 10:00\nlog siu iu 12:10\nbuild it sit\nbuild it -\nbuild iu siu\nev 11:00 close it\nev 12:00 unblock iu"},
		{"e18", "the close after a review leaves the story in review, not ready", 60, 1,
			"story iv e18 src/v.sh\nlog siv iv 10:00\nbuild iv siv\nev 09:00 unblock iv\nev 11:00 review iv " + pr + "\nev 12:00 close iv"},
		{"e38", "a reconcile that reopens a story readies it", 300, 1,
			"story iv2 e38 src/v2.sh\nlog siv2 iv2 10:00\nbuild iv2 siv2\nev 09:00 unblock iv2\nev 11:00 review iv2 " + pr + "\nev 12:00 close iv2\nev 20:00 reconcile iv2 ok (reopened)"},
		{"e19", "the close after a kept event leaves the story in review", 60, 1,
			"story iw e19 src/w.sh\nlog siw iw 10:00\nbuild iw siw\nev 09:00 unblock iw\nev 11:00 kept iw " + pr + "\nev 12:00 close iw"},
		{"e39", "a reset readies a story", 180, 1,
			"story iw2 e39 src/w2.sh\nlog siw2 iw2 10:00\nbuild iw2 siw2\nev 09:00 unblock iw2\nev 11:00 kept iw2 " + pr + "\nev 12:00 close iw2\nev 22:00 reset:held iw2 ok (lifted)"},
		{"e20", "a second close after a review sends the story back to ready", 720, 1,
			"story ix e20 src/x.sh\nlog six ix 10:00\nbuild ix six\nev 09:00 unblock ix\nev 11:00 review ix " + pr + "\nev 12:00 close ix\nev 13:00 close ix"},
		{"e21", "a retry with no session log after a close that sent its story back is a build", 60, 1,
			"story iy e21 src/y.sh\nlog siy iy 10:00\nbuild iy siy\nbuild iy -\nev 09:00 unblock iy\nev 15:00 close iy"},
		{"e22", "each wait counts, the one between a failed build and its retry too", 180, 1,
			"story iz e22 src/z.sh\nlog siz1 iz 10:00\nlog siz2 iz 13:00\nbuild iz siz1\nbuild iz siz2\nev 09:00 unblock iz\nev 11:00 close iz"},
		{"e23", "touches resolve a bare file under the repos dir, as the clash rule does", 0, 1,
			"story jq e23 src/q.sh, Makefile | repo: other\nstory jr e23 Makefile | repo: other\nlog sjq jq 10:30\nlog sjr jr 09:00\nbuild jq sjq\nbuild jr sjr\nev 10:00 unblock jq\nev 12:00 close jr"},
		{"e24", "a story whose own build still runs is not waiting", none, 0,
			"story ka e24 src/ka.sh\nlog ska ka 10:00\nbuild ka ska\nev 11:00 reconcile ka ok (reopened)"},
		{"e25", "a ready story of a kind no agent builds is not waiting", none, 0, "story kb e25 src/kb.sh | kind: research\nev 23:00 unblock kb"},
		{"e26", "a ready story in a split epic is not waiting", none, 0, "epic e26 split\nstory kc e26 src/kc.sh\nev 23:00 unblock kc"},
		{"e27", "a ready story in an epic with no file is not waiting", none, 0, "story kd e27 src/kd.sh\nev 23:00 unblock kd"},
		{"e28", "reconcile's finish ends a merged story's build", 30, 1,
			"story ma e28 src/m.sh\nstory mb e28 src/m.sh\nlog sma ma 09:00\nlog smb mb 10:30\nbuild ma sma\nbuild mb smb\nev 10:00 reconcile ma ok (finished by its PR)\nev 10:00 unblock mb"},
		{"e29", "a kept event and its close in one second, then the drop, send the story back", 720, 1,
			"story mc e29 src/mc.sh\nlog smc mc 10:00\nbuild mc smc\nev 09:00 unblock mc\nev 11:00 kept mc " + pr + "\nev 11:00 close mc\nev 13:00 close mc"},
		// The two closes end md's build and its log-less retry, so me is not held; md waits until me's build.
		{"e30", "two closes in one second end two builds", 80, 2,
			"story md e30 src/md.sh\nstory me e30 src/md.sh\nlog smd md 10:00\nlog sme me 12:20\nbuild md smd\nbuild md -\nbuild me sme\nev 11:00 close md\nev 11:00 close md\nev 12:00 unblock me"},
		{"e31", "a close at its retry's first second ends the build before it", 0, 1,
			"story mf e31 src/mf.sh\nstory mg e31 src/mf.sh\nlog smf1 mf 10:00\nlog smf2 mf 11:00\nlog smg mg 11:20\nbuild mf smf1\nbuild mf smf2\nbuild mg smg\nstate mf review\nev 11:00 close mf\nev 12:00 close mf\nev 11:10 unblock mg"},
		{"e32", "a build the readying close ended, however short, is no build since", 850, 1,
			"story mh e32 src/mh.sh\nlog smh mh 10:00\nbuild mh smh\nev 09:50 unblock mh\nev 10:00 close mh"},
		{"e33", "a long slug's log-less build is its own build", none, 0,
			"story " + movedReportsIdleLong[0] + " e33 src/long.sh\nbuild " + cut(0) + " -\nev 10:00 unblock " + movedReportsIdleLong[0]},
		{"e34", "a reset before a story's first build starts that wait", 10, 1, "story mi e34 src/mi.sh\nlog smi mi 10:10\nbuild mi smi\nev 10:00 reset mi ok (retry)"},
		{"e35", "a merged long slug's touches are read by its full slug, whichever build named it first", 0, 1,
			"story " + movedReportsIdleLong[1] + " e35 src/long2.sh\nstory mj e35 src/long2.sh\nlog slong2 " + movedReportsIdleLong[1] + " 10:00\nlog smj mj 11:30\nbuild " + cut(1) + " -\nbuild " + cut(1) + " slong2\nbuild mj smj\nev 10:00 close " + cut(1) + "\nev 11:00 unblock mj"},
		{"e36", "a wait two spans cover counts its story once", 120, 1, "story mk e36 src/mk.sh\nlog smk mk 13:00\nbuild mk -\nbuild mk smk\nev 11:00 close mk"},
		{"e37", "a long slug with a log-less build keeps its board epic", 780, 1,
			"story " + movedReportsIdleLong[2] + " e37 src/long3.sh\nbuild " + cut(2) + " -\nev 11:00 close " + cut(2)},
	}
	tellWrite(t, f.root+"/other/Makefile", "")
	for _, tc := range cases {
		if tc.epic != "e27" {
			f.do(t, "epic "+tc.epic+" active")
		}
		f.do(t, tc.script)
	}
	movedReportsGit(t, f.p, "add", "docs/stories/ih.md")
	f.commit(t, "2026-10-01T20:00:00Z", "ih")
	// ij is committed ready on a side branch at 18:00 and merged at 22:00.
	movedReportsGit(t, f.p, "add", "docs/stories/ij.md")
	tree, main := movedReportsGit(t, f.p, "write-tree"), movedReportsGit(t, f.p, "rev-parse", "HEAD")
	commit := func(at string, args ...string) string {
		return movedReportsGitIn(t, f.p, []string{"GIT_AUTHOR_DATE=" + at, "GIT_COMMITTER_DATE=" + at}, "", append([]string{"commit-tree", tree}, args...)...)
	}
	side := commit("2026-10-01T18:00:00Z", "-p", main, "-m", "ij")
	movedReportsGit(t, f.p, "update-ref", "HEAD", commit("2026-10-01T22:00:00Z", "-p", main, "-p", side, "-m", "merge"))
	f.merged(t, movedReportsIdleLong[1])
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			want := movedReportsIdleRow(tc.epic, 0, tc.minutes, tc.most)
			if tc.minutes == none {
				want = "no story of epic " + tc.epic + " was ready in the window"
			}
			if got := f.idle(t, "--until", "2026-10-01", "--epic", tc.epic); got != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// The backlog, and a git that fails. ik waits under the backlog's conductor from 10:00, and im, merged
// since and touching ik's file, builds 11:00-11:30. in, merged too, touches another file, so two
// stories' texts are read. If the close of the epic backlog-cleanup's conductor ended the backlog's, or
// a merged story's text with a byte that is not UTF-8 were lost, the minutes change; if a git show that
// fails were silent, or said once per story, the second case fails.
func TestMovedReportsIdleBacklog(t *testing.T) {
	t.Parallel()
	f := movedReportsIdleSetup(t)
	f.do(t, `story ik - src/k.sh
log sim im 2026-10-02T11:00
build im sim
log sin in 2026-10-02T11:00
build in sin
ev 2026-10-02T09:00 conduct --backlog
ev 2026-10-02T10:00 unblock ik
ev 2026-10-02T11:30 close im
ev 2026-10-02T11:30 close in
ev 2026-10-02T12:00 close conduct-backlog-cleanup`)
	tellWrite(t, f.p+"/docs/stories/im.md", "---\nkind: code\ntouches: [src/k.sh]\n---\n\xff\n")
	f.merged(t, "im")
	tellWrite(t, f.p+"/docs/stories/in.md", "---\nkind: code\ntouches: [src/n.sh]\n---\n")
	f.merged(t, "in")
	day := []string{"--since", "2026-10-02", "--until", "2026-10-02"}
	movedReportsIs(t, "only the backlog's own conductor ends its run, and a merged story's odd bytes still read", f.idle(t, day...), movedReportsIdleHead+"\nall\t810\t0\t1")

	real, err := exec.LookPath("git")
	tellMust(t, err)
	real, err = filepath.Abs(real)
	tellMust(t, err)
	writeExecutable(t, f.root+"/bin/git", "#!/bin/sh\nfor a; do [ \"$a\" = show ] && { echo 'fatal: show refused' >&2; exit 128; }; done\nexec '"+real+"' \"$@\"\n")
	var got []string
	for _, l := range strings.Split(f.idle(t, day...), "\n") {
		if strings.HasPrefix(l, "warning: idle_slots: git show in ") {
			_, l, _ = strings.Cut(l, " failed ")
		}
		got = append(got, l)
	}
	movedReportsIs(t, "a git call that fails warns once", strings.Join(got, "\n"), "(fatal: show refused): what it reads is left out\n"+movedReportsIdleHead+"\nall\t840\t0\t1")
}
