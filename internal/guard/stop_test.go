package guard

import (
	"strings"
	"testing"
)

// stopCase is one command, as the hook hands it over, and the form StopKill must give in the lead's
// session and in an agent's, "" for a pass.
type stopCase struct {
	cmd         string   // the words, split at spaces, when words is nil
	words       []string // the words, for a word that holds a space
	lead, agent string
}

// stopSystems are the stop signals' numbers (STOP, TSTP, TTIN, TTOU) by system, as stopKill takes
// them: on macOS 17 and 18 are STOP and TSTP and 19 is CONT, on Linux 17 and 18 are CHLD and CONT.
var stopSystems = map[string]map[int]bool{
	"darwin": {17: true, 18: true, 21: true, 22: true},
	"linux":  {19: true, 20: true, 21: true, 22: true},
}

// If StopKill stops reading the numbers it is given, kill -<n> sends a STOP past it: this goes red.
func TestStopKillTakesTheNumbers(t *testing.T) {
	for _, c := range []struct {
		numbers []int
		want    string
	}{{[]int{19, 20}, StopFormSignal}, {[]int{17, 18}, ""}, {nil, ""}} {
		if form, _ := StopKill([]string{"kill", "-19", "1234"}, false, c.numbers); form != c.want {
			t.Errorf("StopKill(kill -19 1234) with the numbers %v gave %q, want %q", c.numbers, form, c.want)
		}
	}
}

// stopRun checks each case with goos's numbers, in the lead's session and in an agent's, and that a
// refusal's reason is the one its form has.
func stopRun(t *testing.T, goos string, cases []stopCase) {
	t.Helper()
	for _, c := range cases {
		words := c.words
		if words == nil {
			words = strings.Fields(c.cmd)
		}
		for _, s := range []struct {
			agent bool
			want  string
		}{{false, c.lead}, {true, c.agent}} {
			form, reason := stopKill(words, s.agent, stopSystems[goos])
			if form != s.want {
				t.Errorf("%s, agent %v: stopKill(%q) gave %q, want %q", goos, s.agent, words, form, s.want)
			}
			if want := map[string]string{"": "", StopFormSignal: stopSignalReason, StopFormPattern: stopPatternReason}[form]; reason != want {
				t.Errorf("%s, agent %v: stopKill(%q) gave the reason %q for form %q, want %q", goos, s.agent, words, reason, form, want)
			}
		}
	}
}

// If the guard stops refusing a stop signal in any one of the forms kill, pkill and killall take it
// (a name in any case, with SIG or without, -s, -n, --signal, joined or apart, in a cluster, after
// another signal or option, behind a runner or wrapper), or refuses it only in an agent's session, the
// lead can freeze an agent and break its pane: a row goes red. A process group numbered as a stop
// signal (kill -TERM -17 on macOS) is refused with them, as the system's own.
func TestStopKillRefusesStopSignals(t *testing.T) {
	s := StopFormSignal
	cases := []stopCase{
		{cmd: "kill -STOP 1234", lead: s, agent: s},
		{cmd: "kill -TSTP 1234", lead: s, agent: s},
		{cmd: "kill -TTIN 1234", lead: s, agent: s},
		{cmd: "kill -TTOU 1234", lead: s, agent: s},
		{cmd: "kill -s STOP 1234", lead: s, agent: s},
		{cmd: "kill -s TSTP 1234", lead: s, agent: s},
		{cmd: "kill -SIGSTOP 1234", lead: s, agent: s},
		{cmd: "kill -stop 1234", lead: s, agent: s},
		{cmd: "kill -s sigtstp 1234", lead: s, agent: s},
		{cmd: "kill -sSTOP 1234", lead: s, agent: s},
		{cmd: "kill -sigstop 1234", lead: s, agent: s},
		{cmd: "kill -n STOP 1234", lead: s, agent: s},
		{cmd: "kill --signal STOP 1234", lead: s, agent: s},
		{cmd: "kill --signal=TSTP 1234", lead: s, agent: s},
		{cmd: "kill -STOP -- 1234", lead: s, agent: s},
		{cmd: "kill -9 -sSTOP 1234", lead: s, agent: s},
		{cmd: "kill -s TERM -STOP 1234", lead: s, agent: s},
		{cmd: "kill -n 15 -STOP 1234", lead: s, agent: s},
		{cmd: "kill --signal=TERM -TSTP 1234", lead: s, agent: s},
		{cmd: "kill -s TERM -s STOP 1234", lead: s, agent: s},
		{cmd: "kill -STOP -L 1234", lead: s, agent: s},
		{cmd: "kill -STOP -l 1234", lead: s, agent: s},
		{cmd: "kill -s STOP -l 1234", lead: s, agent: s},
		{cmd: "kill -STOP -- -l 1234", lead: s, agent: s},
		{cmd: "kill -l -STOP 1234", lead: s, agent: s},
		{cmd: "kill -L -s STOP 1234", lead: s, agent: s},
		{cmd: "kill --list -s STOP 1234", lead: s, agent: s},
		{cmd: "kill --table -s STOP 1234", lead: s, agent: s},
		{cmd: "kill --signal -s STOP 1234", lead: s, agent: s},
		{cmd: "killall -s -s STOP claude", lead: s, agent: s},
		{cmd: "kill --timeout 5 -s STOP 1234", lead: s, agent: s},
		{cmd: "kill -s -- -s STOP 1234", lead: s, agent: s},
		{cmd: "kill -s $STOP 1234", lead: s, agent: s},
		{cmd: "kill -$TSTP 1234", lead: s, agent: s},
		{cmd: "$kill -STOP 1234", lead: s, agent: s},
		{cmd: "sudo $kill -STOP 1234", lead: s, agent: s},
		{cmd: "kill -STOP -- 1234", lead: s, agent: s},
		{words: []string{"env", "-S", `kill -s STOP\cignored`, "1234"}, lead: s, agent: s},
		{cmd: "kill -q 1 -s STOP 1234", lead: s, agent: s},
		{cmd: "kill --queue 1 --signal STOP 1234", lead: s, agent: s},
		{cmd: "/bin/kill --timeout 1000 STOP --signal CONT 1234", lead: s, agent: s},
		{cmd: "kill --timeout=1000 TSTP 1234", lead: s, agent: s},
		{cmd: "kill -TERM -STOP 1234", lead: s, agent: s},
		{cmd: "/bin/kill -STOP 1234", lead: s, agent: s},
		{words: []string{"kill", "-STOP", "$(pgrep -f claude)"}, lead: s, agent: s},
		{cmd: "pkill -STOP -f claude", lead: s, agent: s},
		{cmd: "pkill -TSTP claude", lead: s, agent: s},
		{cmd: "pkill -f claude -SIGSTOP", lead: s, agent: s},
		{cmd: "pkill --signal STOP claude", lead: s, agent: s},
		{cmd: "pkill --signal=stop claude", lead: s, agent: s},
		{cmd: "killall -STOP claude", lead: s, agent: s},
		{cmd: "killall -s STOP claude", lead: s, agent: s},
		{cmd: "killall -s TSTP claude", lead: s, agent: s},
		{cmd: "killall -sSTOP claude", lead: s, agent: s},
		{cmd: "killall --signal TSTP claude", lead: s, agent: s},
		{cmd: "killall -qs STOP claude", lead: s, agent: s},
		{cmd: "killall --sig=STOP claude", lead: s, agent: s},
		{cmd: "killall --si STOP claude", lead: s, agent: s},
		{cmd: "pkill --sig TSTP claude", lead: s, agent: s},
		{cmd: "kill --sig STOP 1234", lead: s, agent: s},
		{cmd: "kill --s=TSTP 1234", lead: s, agent: s},
		{cmd: "killall -qsSTOP claude", lead: s, agent: s},
		{cmd: "killall -u me -s TSTP claude", lead: s, agent: s},
		{cmd: "xargs kill -STOP", lead: s, agent: s},
		{cmd: "xargs -n 1 kill -s STOP", lead: s, agent: s},
		{cmd: "xargs -0n1 kill -STOP", lead: s, agent: s},
		{cmd: "xargs -I {} kill -STOP {}", lead: s, agent: s},
		{cmd: "xargs --max-args 1 kill -STOP", lead: s, agent: s},
		{cmd: "sudo -u root kill -STOP 1234", lead: s, agent: s},
		{cmd: "sudo -uroot kill -STOP 1234", lead: s, agent: s},
		{cmd: "sudo --user root kill -STOP 1234", lead: s, agent: s},
		{cmd: "sudo FOO=1 -- kill -STOP 1234", lead: s, agent: s},
		{cmd: "sudo env FOO=1 /bin/kill -STOP 1234", lead: s, agent: s},
		{cmd: "command env -- FOO=1 kill -STOP 1234", lead: s, agent: s},
		{cmd: "timeout .5 /bin/kill -STOP 1234", lead: s, agent: s},
		{cmd: "/usr/bin/time -f %E /bin/kill -STOP 1234", lead: s, agent: s},
		{cmd: "xargs --max-a 1 kill -STOP", lead: s, agent: s},
		{cmd: "sudo --us root kill -STOP 1234", lead: s, agent: s},
		{cmd: "sudo -h host kill -STOP 1234", lead: s, agent: s},
		{cmd: "sudo -hhost kill -STOP 1234", lead: s, agent: s},
		{cmd: "command timeout -- 5 kill -STOP 1234", lead: s, agent: s},
		{cmd: "env -- kill -STOP 1234", lead: s, agent: s},
		{cmd: "env -S kill -STOP 1234", lead: s, agent: s},
		{cmd: "env - kill -STOP 1234", lead: s, agent: s},
		{cmd: "env -i - FOO=1 kill -STOP 1234", lead: s, agent: s},
		{words: []string{"env", "-S", "kill -s 'STOP' 1234"}, lead: s, agent: s},
		{words: []string{"env", "-S", "'kill' -STOP 1234"}, lead: s, agent: s},
		{words: []string{"env", "-S", "ki''ll -STOP 1234"}, lead: s, agent: s},
		{cmd: "env -Skill -STOP 1234", lead: s, agent: s},
		{words: []string{"env", "-S", `kill\_-STOP\_1234`}, lead: s, agent: s},
		{words: []string{"env", "-S", `kill\t-STOP 1234`}, lead: s, agent: s},
		{cmd: "env -iS/bin/kill -STOP 1234", lead: s, agent: s},
		{words: []string{"env", "--split-string=kill -STOP 1234"}, lead: s, agent: s},
		{cmd: "doas kill -STOP 1234"},
		{cmd: "xargs echo kill -STOP 1234", lead: s, agent: s},
		{cmd: "sudo -u kill echo -STOP", lead: s, agent: s},
		{cmd: "timeout 5 echo kill -STOP", lead: s, agent: s},
		{cmd: "env -iS kill -STOP 1234", lead: s, agent: s},
		{words: []string{"env", "-S", "kill -STOP 1234"}, lead: s, agent: s},
		{words: []string{"env", "--split-string=FOO=1 kill -STOP", "1234"}, lead: s, agent: s},
		{cmd: "xargs env kill -STOP", lead: s, agent: s},
		{cmd: "command timeout 5 /bin/kill -STOP 1234", lead: s, agent: s},
		{cmd: "sudo timeout -k 5 10 nohup nice -n 5 kill -STOP 1234", lead: s, agent: s},
		{cmd: "env -u HOME -C /tmp kill -STOP 1234", lead: s, agent: s},
		{cmd: "exec -a name kill -STOP 1234", lead: s, agent: s},
		{cmd: "time -p kill -STOP 1234", lead: s, agent: s},
		{cmd: "sudo kill -STOP 1234", lead: s, agent: s},
		{cmd: "command kill -STOP 1234", lead: s, agent: s},
		{cmd: "builtin kill -s TSTP 1234", lead: s, agent: s},
		{cmd: "sudo xargs pkill -STOP", lead: s, agent: s},
	}
	for _, goos := range []string{"darwin", "linux"} {
		stopRun(t, goos, cases)
	}
	// The numbers differ by system: 17 and 18 are STOP and TSTP on macOS, and CHLD and CONT on Linux.
	stopRun(t, "darwin", []stopCase{
		{cmd: "kill -TERM -17", lead: s, agent: s},
		{cmd: "kill -- -18", lead: s, agent: s},
		{words: []string{"kill", "-s", " 17", "1234"}, lead: s, agent: s},
		{cmd: "kill -17 1234", lead: s, agent: s},
		{cmd: "kill -18 1234", lead: s, agent: s},
		{cmd: "kill -s 17 1234", lead: s, agent: s},
		{cmd: "kill -n 18 1234", lead: s, agent: s},
		{cmd: "kill -n18 1234", lead: s, agent: s},
		{cmd: "kill -21 1234", lead: s, agent: s},
		{cmd: "pkill -17 claude", lead: s, agent: s},
		{cmd: "killall -18 claude", lead: s, agent: s},
		{cmd: "killall -s 17 claude", lead: s, agent: s},
	})
	stopRun(t, "linux", []stopCase{
		{cmd: "kill -TERM -19", lead: s, agent: s},
		{words: []string{"kill", "-n", "19 ", "1234"}, lead: s, agent: s},
		{cmd: "kill -19 1234", lead: s, agent: s},
		{cmd: "kill -20 1234", lead: s, agent: s},
		{cmd: "kill -s 19 1234", lead: s, agent: s},
		{cmd: "kill -22 1234", lead: s, agent: s},
		{cmd: "pkill -19 claude", lead: s, agent: s},
		{cmd: "killall --signal=20 claude", lead: s, agent: s},
	})
}

// If the guard starts refusing a CONT, a plain kill of a PID of your own, a listing or a command that
// only names kill (command -v, echo), the kills a session needs are refused: a row goes red. pkill -s
// is a session, not a signal. A kill word behind a runner counts for the STOP rule even as an argument
// (xargs echo kill -STOP is refused above), but the pattern rule reads the command the runner runs.
func TestStopKillPassesTheRest(t *testing.T) {
	p := StopFormPattern
	cases := []stopCase{
		{cmd: "kill -CONT 1234"},
		{cmd: "kill -s CONT 1234"},
		{cmd: "kill -SIGCONT 1234"},
		{cmd: "kill 1234"},
		{cmd: "kill $!"},
		{cmd: "kill -9 1234"},
		{cmd: "kill -0 1234"},
		{cmd: "kill -s TERM 1234"},
		{cmd: "kill -TERM -- 1234"},
		{cmd: "kill -l"},
		{cmd: "kill -l STOP"},
		{cmd: "kill -L"},
		{cmd: "kill -l 17"},
		{cmd: "kill -s 0 1234"},
		{cmd: "kill --timeout 1000 KILL 1234"},
		{cmd: "xargs echo kill -CONT 1234"},
		{cmd: "xargs pkill -f sleep", agent: p},
		{cmd: "kill --sig CONT 1234"},
		{cmd: "pkill --session 5 claude", agent: p},
		{cmd: "echo kill -STOP 1234"},
		{cmd: "grep -n kill -s STOP notes"},
		{cmd: "command -v kill"},
		{cmd: "command -v pkill"},
		{cmd: "command -pV killall"},
		{cmd: "xargs echo"},
		{cmd: "env kill=1 echo -STOP"},
		{cmd: "killall -u STOP claude", agent: p},
		{cmd: "pkill -CONT claude", agent: p},
		{cmd: "pkill -s STOP claude", agent: p},
		{cmd: "killall -CONT claude", agent: p},
	}
	for _, goos := range []string{"darwin", "linux"} {
		stopRun(t, goos, cases)
	}
	stopRun(t, "darwin", []stopCase{
		{cmd: "kill -19 1234"},
		{cmd: "kill -s 19 1234"},
		{cmd: "pkill -s 17 claude", agent: p},
	})
	stopRun(t, "linux", []stopCase{
		{cmd: "kill -18 1234"},
		{cmd: "kill -17 1234"},
		{cmd: "kill -n 18 1234"},
	})
}

// If an agent's kill by name, of PID 0 or of a negative PID stops being refused (the rule the hook
// held in Python), or the lead's starts being refused, a row goes red. A stop signal names its own
// form, even in an agent's pkill. The rows behind a runner hold its reading of the command it runs:
// its options and their values, NAME=value words, timeout's duration, --, env - and env -S.
func TestStopKillPatternKill(t *testing.T) {
	p := StopFormPattern
	stopRun(t, "linux", []stopCase{
		{cmd: "pkill -f sleep", agent: p},
		{cmd: "killall sleep", agent: p},
		{cmd: "/usr/bin/pkill sleep", agent: p},
		{words: []string{"kill", "$(pgrep sleep)"}, agent: p},
		{words: []string{"kill", "-9", "`pidof sleep`"}, agent: p},
		{cmd: "kill -9 -1", agent: p},
		{cmd: "kill -- -1", agent: p},
		{cmd: "kill -s KILL -- -1", agent: p},
		{cmd: "kill -s TERM -1", agent: p},
		{cmd: "/bin/kill -s TERM -1", agent: p},
		{cmd: "kill -n 9 -1", agent: p},
		{cmd: "kill -sTERM -1", agent: p},
		{cmd: "kill --signal TERM -1", agent: p},
		{cmd: "kill --signal=TERM -1", agent: p},
		{cmd: "kill 0", agent: p},
		{cmd: "kill 1234 -1", agent: p},
		{cmd: "sudo pkill sleep", agent: p},
		{cmd: "xargs pkill", agent: p},
		{cmd: "xargs kill"},
		{cmd: "xargs -n 1 pkill", agent: p},
		{cmd: "sudo -u root pkill sleep", agent: p},
		{cmd: "sudo -h host pkill sleep", agent: p},
		{cmd: "timeout 5 pkill sleep", agent: p},
		{cmd: "env -- FOO=1 pkill sleep", agent: p},
		{cmd: "env - pkill sleep", agent: p},
		{cmd: "env --unset HOME pkill sleep", agent: p},
		{words: []string{"env", "-S", "'pkill' sleep"}, agent: p},
		{cmd: "kill -1"},
		{cmd: "kill -l 0", agent: p},
		{cmd: "kill -L -s TERM -1", agent: p},
		{cmd: "kill --list -s TERM -1", agent: p},
		{cmd: "pkill -STOP sleep", lead: StopFormSignal, agent: StopFormSignal},
	})
}
