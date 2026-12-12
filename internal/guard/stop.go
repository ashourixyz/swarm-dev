package guard

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

// The forms StopKill refuses, as the hook names them in its refusal and its events.tsv line.
const (
	StopFormSignal  = "stop signal"
	StopFormPattern = "pattern-kill"
)

// stopSignalReason is why a stop signal is refused, and what to run instead.
const stopSignalReason = "A STOP signal freezes the process, and a frozen agent breaks its pane's terminal. " +
	"Keep a story from building with `swarm.sh hold --lead <slug> <why>`, or end an agent with `swarm.sh close <agent>`. " +
	"`kill -CONT <pid>` wakes a process already stopped"

// stopPatternReason is why an agent's kill by pattern is refused, and what to run instead.
const stopPatternReason = "A kill by name, of PID 0 or of a negative PID can hit another session's process: " +
	"kill by PID, the one you started ($!), or with stop_test_group (tests/test_helpers.sh) in a test"

// stopPrograms are the programs StopKill reads: each sends the signal its words give.
var stopPrograms = map[string]bool{"kill": true, "pkill": true, "killall": true}

// stopRunners run a later word as the command, so StopKill reads the kill one runs (pgrep -f x | xargs
// kill -STOP, sudo env FOO=1 kill -STOP, timeout .5 kill -STOP), behind any number of them in any order.
var stopRunners = map[string]bool{
	"builtin": true, "command": true, "env": true, "exec": true, "nice": true, "nohup": true, "sudo": true,
	"time": true, "timeout": true, "xargs": true,
}

// stopNames are the signals whose default action stops a process, by name with no SIG.
var stopNames = map[string]bool{"STOP": true, "TSTP": true, "TTIN": true, "TTOU": true}

// stopByName is a word that finds its PIDs by a pattern: $(pgrep ...), $(pidof ...) or the backtick form.
var stopByName = regexp.MustCompile("(\\$\\(|`)\\s*(pgrep|pidof)\\b")

// stopEvery is a PID that signals more than one process: 0 (the caller's group) or a negative one
// (a group, or every process the user owns for -1).
var stopEvery = regexp.MustCompile(`^(0|-[0-9]+)$`)

// StopKill is the guard's verdict on words, one simple command from its program on: the hook has read
// past its assignments and its if and loop words, and leaves every wrapper to stopRunners. agent is whether
// the call is a swarm agent's, and numbers are the stop signals' numbers on this system (stopNames'
// signals, which the caller reads from syscall: 17 is STOP on macOS and CHLD on Linux). It returns the
// refused form and its reason, or two empty strings when the command passes.
func StopKill(words []string, agent bool, numbers []int) (string, string) {
	set := map[int]bool{}
	for _, n := range numbers {
		set[n] = true
	}
	return stopKill(words, agent, set)
}

// stopKill is StopKill with the stop signals' numbers as a set.
//
// In every session it refuses a stop signal (stopNames, in any case, with or without SIG, or a number
// in numbers) in any kill words may run (stopCandidates): the program is kill, pkill or killall, by its
// base name, or it is a runner (stopRunners) with such a word after it. In a candidate, any word that
// names one counts (stopScan), wherever it stands, -- and after it too, since the kills differ in where
// they read one: bash 3.2 sends kill -s TERM -STOP <pid> a STOP, util-linux kill -q 1 -s STOP <pid>
// one, and bash 3.2 kill -s -- -s STOP <pid> one, the first -- the value of -s.
// A kill of a process group whose number is a stop signal's (kill -TERM -17 on macOS) is refused with
// them: groups that low are the system's. So is a listing that names one as an option (kill -l -STOP),
// since bash 3.2 has no -L and sends kill -L -s STOP <pid> a STOP; kill -l STOP, a bare word, passes.
//
// In an agent's session it also refuses every pkill and killall, and a kill of PIDs found by pgrep or
// pidof, of PID 0 or of a negative PID, in the command words run as stopCommand reads it, so command -v
// pkill, which runs nothing, passes.
func stopKill(words []string, agent bool, numbers map[int]bool) (string, string) {
	for _, c := range stopCandidates(words) {
		for _, sig := range stopScan(c[1:], stopBase(c[0])) {
			if stopIs(sig, numbers) {
				return StopFormSignal, stopSignalReason
			}
		}
	}
	words = stopCommand(words)
	if !agent || len(words) == 0 {
		return "", ""
	}
	if stopBase(words[0]) != "kill" {
		return StopFormPattern, stopPatternReason
	}
	if stopOthers(stopKillPIDs(words[1:])) {
		return StopFormPattern, stopPatternReason
	}
	return "", ""
}

// stopCandidates are the kill commands words may run, each from its kill program on: words itself when
// its program is kill, pkill or killall, and, when its program is a runner, the words from each later
// kill token on (stopProgramIn), every word split into its tokens (stopTokens), so env -S 'kill -STOP
// 1' counts. It reads none of a runner's options, so no option it misreads can hide a STOP; a kill that
// is only a runner's argument (xargs echo kill -STOP) counts too, which refuses more, never less.
func stopCandidates(words []string) [][]string {
	if len(words) == 0 {
		return nil
	}
	if stopPrograms[stopBase(words[0])] {
		return [][]string{words}
	}
	if !stopRunners[stopBase(words[0])] {
		return nil
	}
	tokens := stopTokens(words[1:])
	var candidates [][]string
	for k, t := range tokens {
		if program := stopProgramIn(t); program != "" {
			candidates = append(candidates, append([]string{program}, tokens[k+1:]...))
		}
	}
	return candidates
}

// stopProgramIn is the kill program token t names, or "": t itself, or the value an option joins to it,
// after its = (--split-string=kill) or after the letters of a short option (-Skill, -iS/bin/kill).
func stopProgramIn(t string) string {
	values := []string{t}
	if _, after, ok := strings.Cut(t, "="); ok {
		values = append(values, after)
	}
	if strings.HasPrefix(t, "-") && !strings.HasPrefix(t, "--") {
		for i := 2; i < len(t); i++ {
			values = append(values, t[i:])
		}
	}
	for _, v := range values {
		if stopPrograms[stopBase(v)] {
			return v
		}
	}
	return ""
}

// stopBase is w's base name, a $ before it dropped: the hook's parser reads bash's $'kill' as $kill.
func stopBase(w string) string {
	return path.Base(strings.TrimPrefix(w, "$"))
}

// stopTokens is words split at spaces and at the escapes env -S splits at (stopSeparators), with every
// quote and backslash dropped: what env -S makes of its string ("kill -s 'STOP' 1" and kill\_-STOP\_1
// are kill, -STOP, 1). It reads more words as a kill, never fewer. env -S's ${NAME} is not expanded.
func stopTokens(words []string) []string {
	var tokens []string
	for _, w := range words {
		for _, t := range strings.Fields(stopSeparators.Replace(w)) {
			tokens = append(tokens, stopUnquote.Replace(t))
		}
	}
	return tokens
}

// stopSeparators are the escapes env -S reads as a space between arguments: \_ and the whitespace ones,
// and \c, which ends its string (kill -s STOP\cignored is kill -s STOP).
var stopSeparators = strings.NewReplacer(`\_`, " ", `\t`, " ", `\n`, " ", `\v`, " ", `\f`, " ", `\r`, " ", `\c`, " ")

// stopUnquote drops the quotes and backslashes stopTokens drops.
var stopUnquote = strings.NewReplacer("'", "", `"`, "", `\`, "")

// stopCommand is words from the kill program they run: words itself when its program is one, the
// command a runner runs when that is one (stopRunnerCommand), or nil for any other command.
func stopCommand(words []string) []string {
	for len(words) > 0 && stopRunners[stopBase(words[0])] {
		words = stopRunnerCommand(stopBase(words[0]), words[1:])
	}
	if len(words) == 0 || !stopPrograms[stopBase(words[0])] {
		return nil
	}
	return words
}

// stopRunnerShorts are each runner's short options that take a value: the rest of their word, or the
// next word when they end it (xargs -n 1, xargs -n1, sudo -u root, timeout -k 5). sudo's -h takes the
// next word as a host when one follows, as sudo reads it.
var stopRunnerShorts = map[string]string{
	"env": "CPSu", "exec": "a", "nice": "n", "sudo": "CDRTUacghprtu", "time": "fo", "timeout": "ks",
	"xargs": "EIJLPRSadns",
}

// stopRunnerOptional are each runner's short options whose value, when they have one, is the rest of
// their word alone (xargs -i{}). Nothing after one is an option letter.
var stopRunnerOptional = map[string]string{"xargs": "eil"}

// stopRunnerLongs are each runner's long options that take the next word as their value when no = joins
// it. stopLong matches an abbreviation of one too, as getopt_long takes it (xargs --max-a 1).
var stopRunnerLongs = map[string]map[string]bool{
	"env":     {"--chdir": true, "--split-string": true, "--unset": true},
	"nice":    {"--adjustment": true},
	"time":    {"--format": true, "--output": true},
	"timeout": {"--kill-after": true, "--signal": true},
	"sudo": {"--auth-type": true, "--chdir": true, "--chroot": true, "--close-from": true, "--command-timeout": true,
		"--group": true, "--host": true, "--login-class": true, "--other-user": true, "--prompt": true, "--role": true,
		"--type": true, "--user": true},
	"xargs": {"--arg-file": true, "--delimiter": true, "--max-args": true, "--max-chars": true, "--max-procs": true,
		"--process-slot-var": true},
}

// stopAssignment is a NAME=value word, which env and sudo (stopRunnerAssigns) set in the command's
// environment before the command.
var stopAssignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// stopRunnerAssigns are the runners that take NAME=value words before the command.
var stopRunnerAssigns = map[string]bool{"env": true, "sudo": true}

// stopRunnerSkips is how many words a runner takes past its options before the command: timeout's duration.
var stopRunnerSkips = map[string]int{"timeout": 1}

// stopSplitLong is env's long option whose value it splits into more arguments, as it does -S's.
var stopSplitLong = map[string]bool{"--split-string": true}

// stopRunnerCommand is the command runner runs, from args, its arguments: the first word past its
// options, their values, the NAME=value words of a runner in stopRunnerAssigns and the words
// stopRunnerSkips names. -- ends the options alone, so env -- FOO=1 kill and timeout -- 5 kill still
// reach the kill, and so does the first assignment or skipped word. A -- after those is passed over
// too (sudo FOO=1 -- kill), which reads more commands as a kill, never fewer, and so is a lone -
// (env -). env's -S and --split-string split their value into more of env's arguments (stopTokens).
// It is nil when there is none, and when command only looks the name up (-v or -V) and runs nothing.
func stopRunnerCommand(runner string, args []string) []string {
	skip, options := stopRunnerSkips[runner], true
	for k := 0; k < len(args); k++ {
		w := args[k]
		switch {
		case w == "--":
			options = false
		case options && w == "-":
		case options && strings.HasPrefix(w, "--"):
			name, value, joined := strings.Cut(w, "=")
			if !joined && stopLong(name, stopRunnerLongs[runner]) && k+1 < len(args) {
				k++
				value = args[k]
			}
			if runner == "env" && stopLong(name, stopSplitLong) {
				args, k = append(stopTokens([]string{value}), args[k+1:]...), -1
			}
		case options && len(w) > 1 && w[0] == '-':
			if runner == "command" && strings.ContainsAny(w[1:], "vV") {
				return nil
			}
			letter, value, next := stopRunnerOption(runner, w)
			if next && k+1 < len(args) {
				k++
				value = args[k]
			}
			if runner == "env" && letter == 'S' {
				args, k = append(stopTokens([]string{value}), args[k+1:]...), -1
			}
		case stopRunnerAssigns[runner] && stopAssignment.MatchString(w):
			options = false
		case skip > 0:
			skip, options = skip-1, false
		default:
			return args[k:]
		}
	}
	return nil
}

// stopSignalLong is the long option that names the signal: --signal, or any abbreviation of it.
var stopSignalLong = map[string]bool{"--signal": true}

// stopLong reports whether w, a long option with its =value cut off, is one of longs or an abbreviation
// of one: --s, --si and --sig for --signal. An abbreviation that two options share counts for both,
// which reads more words as values and more commands as a kill, never fewer.
func stopLong(w string, longs map[string]bool) bool {
	w, _, _ = strings.Cut(w, "=")
	if len(w) < len("--s") {
		return false
	}
	for long := range longs {
		if strings.HasPrefix(long, w) {
			return true
		}
	}
	return false
}

// stopRunnerOption reads runner's short option cluster w (xargs -0n1) as getopt does: the first letter
// that takes a value (0 for none) takes the rest of w as its value, or the next word when it ends w
// (next true), so xargs -n1 takes nothing after it.
func stopRunnerOption(runner, w string) (letter byte, value string, next bool) {
	for i := 1; i < len(w); i++ {
		switch {
		case strings.IndexByte(stopRunnerOptional[runner], w[i]) >= 0:
			return w[i], w[i+1:], false
		case strings.IndexByte(stopRunnerShorts[runner], w[i]) >= 0:
			return w[i], w[i+1:], i == len(w)-1
		}
	}
	return 0, "", false
}

// stopKillPIDs is kill's PIDs, every word any of the shells' kills may read as one. The value of -s,
// -n or --signal is no PID, nor is the first other word starting with - (the signal, or a listing
// flag); from the next word on, every word is one, past -- too. So kill -s TERM -1 counts -1, which
// zsh and BSD kill signal as every process, though bash 3.2 reads it as a signal, and so does kill -L
// -s TERM -1, since bash 3.2 has no -L and sends that TERM.
func stopKillPIDs(args []string) (pids []string) {
	named := false
	for k := 0; k < len(args); k++ {
		w := args[k]
		switch {
		case w == "--":
			return append(pids, args[k+1:]...)
		case w == "-s" || w == "-n" || (stopLong(w, stopSignalLong) && !strings.Contains(w, "=")):
			k++
			named = true
		case stopLong(w, stopSignalLong) || (len(w) > 2 && (strings.HasPrefix(w, "-s") || strings.HasPrefix(w, "-n"))):
			named = true
		case !named && len(w) > 1 && w[0] == '-':
			named = true
		default:
			return append(pids, args[k:]...)
		}
	}
	return pids
}

// stopValues are each kill program's short options that take a value: the rest of their word, or the
// next word when they end it, as getopt reads a cluster. kill's -n and -s take the signal and
// util-linux's -q a number to queue with it; psmisc killall's -s takes the signal, and -n, -o, -u, -y
// and -Z other values. pkill has none here: its -s is a session, never a signal.
var stopValues = map[string]string{"kill": "nqs", "killall": "Znosuy"}

// stopTimeoutLong is util-linux kill's --timeout <ms> <sig>, which sends sig ms after the first signal.
var stopTimeoutLong = map[string]bool{"--timeout": true}

// stopSignalShorts are the short options of stopValues whose value is the signal.
var stopSignalShorts = map[string]string{"kill": "ns", "killall": "s"}

// stopScan is every signal program's arguments may name, read from every word, -- and after it too:
// -<sig> as a whole word, --signal <sig> and --signal=<sig> (the option abbreviated or not), kill's
// --timeout <ms> <sig>, and the value of a stopSignalShorts option, alone or at the end of a cluster
// (killall -qs STOP, kill -sSTOP). A -sigstop reads both ways, so it is SIGSTOP too. A value an option
// takes from the next word is read as an option word too, so no option hides the one after it: bash
// 3.2 sends kill --signal -s STOP <pid> a STOP, where GNU reads -s as the value of --signal.
func stopScan(args []string, program string) []string {
	values, sigs := stopValues[program], stopSignalShorts[program]
	var signals []string
	for k := 0; k < len(args); k++ {
		w := args[k]
		switch {
		case stopLong(w, stopSignalLong):
			_, value, joined := strings.Cut(w, "=")
			if !joined && k+1 < len(args) {
				value = args[k+1]
			}
			signals = append(signals, value)
		case program == "kill" && stopLong(w, stopTimeoutLong):
			at := k + 1
			if _, _, joined := strings.Cut(w, "="); !joined {
				at++
			}
			if at < len(args) {
				signals = append(signals, args[at])
			}
		case strings.HasPrefix(w, "--"):
		case len(w) > 1 && w[0] == '-':
			signals = append(signals, w[1:])
			for i := 1; i < len(w); i++ {
				if strings.IndexByte(values, w[i]) < 0 {
					continue
				}
				value := w[i+1:]
				if value == "" && k+1 < len(args) {
					value = args[k+1]
				}
				if strings.IndexByte(sigs, w[i]) >= 0 {
					signals = append(signals, value)
				}
				break
			}
		}
	}
	return signals
}

// stopIs reports whether sig names a stop signal: a number in numbers, or a name in stopNames in any
// case, with or without SIG before it, and with any spaces around it (bash sends kill -s ' 17' a STOP)
// or a $ before it (the hook's parser reads bash's $'STOP' as $STOP; a $STOP that is a variable is
// refused too, which refuses more, never less).
func stopIs(sig string, numbers map[int]bool) bool {
	sig = strings.TrimPrefix(strings.TrimSpace(sig), "$")
	if n, err := strconv.Atoi(sig); err == nil {
		return numbers[n]
	}
	return stopNames[strings.TrimPrefix(strings.ToUpper(sig), "SIG")]
}

// stopOthers reports whether pids, a kill's PIDs, name processes found by a pattern, or 0 or a
// negative PID.
func stopOthers(pids []string) bool {
	for _, w := range pids {
		if stopByName.MatchString(w) || stopEvery.MatchString(w) {
			return true
		}
	}
	return false
}
