package merge

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// Each mode of ci_gate over recorded gh answers, in process through CIGate. A case passes when its
// stdout, stderr, exit code and gh calls, in order, are its wants.
//
// One file per mode, testdata/ci_gate_cases/<mode>.cases, and one for each mode in cigateCasesModes: a
// mode with no case file, and a case file for no mode there, fail. The behind, merged, queue and pushed
// modes have none, as behind_test.go and queue_test.go run them. Blank lines and # lines are skipped.
// Then each case:
//
//	case <name>
//	args <argv>             ci_gate's arguments (`args` alone: none)
//	env <NAME>=<value>      one variable; a run gets only these
//	file {dir}/<path> <text>
//	                        a line of <text> in that file under the run's {dir}, written before its
//	                        first run, such as another wait's record in main's records folder
//	again                   the case runs a second time, right after the first
//	gh <argv>               an answer to the gh call with exactly this argv; under it, indented:
//	  exit <n>              its exit code (0 when left out)
//	  out <text>            a line it prints on stdout (`out` alone: an empty line)
//	  err <text>            a line it prints on stderr
//	want exit <n>           the run's exit code (required); with again, one line for each run, in order
//	want out <text>         a line the run prints on stdout, and `want err <text>` one on stderr
//	want call <argv>        the next gh call, as its argv
//
// An <argv> is its words split at each space, with `\ ` for a space inside a word. In a gh or want call
// line, `\n` is a newline inside a word, as in a GraphQL query. The answers for one argv are used in
// order, and the last again once all are used. A call with no answer fails the test.
// {now-<n>} or {now+<n>} in an answer is that many seconds from the run's clock, as %Y-%m-%dT%H:%M:%SZ
// in UTC. The clock starts at cigateCasesNow, and each sleep moves it one second, whatever its length, so
// a wait that polls at 0 seconds and is never answered still runs out of time.
// {dir} in an args, env or file line is a directory of the case's own, made empty for each case, such as
// a memo file's or the poll cache's. With again, the second run gets the same {dir}, and the answers go
// on from where the first left them. The wants then hold both runs' stdout, stderr and gh calls, the
// first's before the second's.

const (
	cigateCasesDir = "testdata/ci_gate_cases"
	// cigateCasesFewest is how many cases the files held when they moved here, so a file cut short fails.
	cigateCasesFewest = 175
)

// cigateCasesModes are the modes a case file must cover, one file each.
var cigateCasesModes = []string{"admin", "age", "base", "files", "files-status", "fixed", "head", "main", "poll", "queued", "required", "stop"}

// cigateCasesNow is each case's clock at its start: past every time the files write out in full.
var cigateCasesNow = time.Date(2027, 1, 15, 8, 0, 0, 0, time.UTC)

var cigateCasesTime = regexp.MustCompile(`\{now([+-][0-9]+)\}`)

// cigateCasesRan is what a case wants of its runs, and what they left: each part one line or more.
type cigateCasesRan struct{ stdout, stderr, exits, calls string }

// cigateCase is one case of a file.
type cigateCase struct {
	name    string
	args    []string
	env     map[string]string
	files   [][2]string // each line of the case's files: the path as the file writes it, then the text
	runs    int
	answers []recorded
	want    cigateCasesRan
}

// cigateCasesWords is an argv's words.
func cigateCasesWords(argv string) []string {
	words := strings.Split(strings.ReplaceAll(argv, `\ `, "\x1f"), " ")
	for i, w := range words {
		words[i] = strings.ReplaceAll(w, "\x1f", " ")
	}
	return words
}

// cigateCasesTimed is text with each {now±<n>} as that time.
func cigateCasesTimed(text string) string {
	return cigateCasesTime.ReplaceAllStringFunc(text, func(m string) string {
		n, _ := strconv.Atoi(cigateCasesTime.FindStringSubmatch(m)[1])
		return cigateCasesNow.Add(time.Duration(n) * time.Second).Format("2006-01-02T15:04:05Z")
	})
}

// cigateCasesParse reads a case file's text. It fails the test on a line it does not read, on a file with
// no case and on a case with no want exit.
func cigateCasesParse(t *testing.T, text string) []*cigateCase {
	t.Helper()
	var cases []*cigateCase
	for i, line := range strings.Split(text, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if name, ok := strings.CutPrefix(line, "case "); ok {
			cases = append(cases, &cigateCase{name: name, env: map[string]string{}, runs: 1})
			continue
		}
		if len(cases) == 0 || !cases[len(cases)-1].cigateCasesRead(line) {
			t.Errorf("line %d: a line this test does not read: %s", i+1, line)
		}
	}
	if len(cases) == 0 {
		t.Error("the file has no case")
	}
	for _, c := range cases {
		if c.want.exits == "" {
			t.Errorf("%s: has no want exit", c.name)
		}
	}
	return cases
}

// cigateCasesRead takes one line of the case, and reports whether the format has it.
func (c *cigateCase) cigateCasesRead(line string) bool {
	if answer, ok := strings.CutPrefix(line, "  "); ok {
		return len(c.answers) > 0 && c.cigateCasesReadAnswer(answer)
	}
	word, rest, more := strings.Cut(line, " ")
	switch word {
	case "args":
		if more {
			c.args = cigateCasesWords(rest)
		}
	case "again":
		c.runs = 2
		return !more
	case "env":
		name, value, ok := strings.Cut(rest, "=")
		c.env[name] = value
		return ok
	case "file":
		path, text, ok := strings.Cut(rest, " ")
		c.files = append(c.files, [2]string{path, text})
		return ok && strings.HasPrefix(path, "{dir}/")
	case "gh":
		c.answers = append(c.answers, recorded{args: cigateCasesWords(strings.ReplaceAll(rest, `\n`, "\n"))})
	case "want":
		return c.cigateCasesReadWant(rest)
	default:
		return false
	}
	return true
}

// cigateCasesReadAnswer takes a line under a gh line, without its indent.
func (c *cigateCase) cigateCasesReadAnswer(line string) bool {
	word, rest, _ := strings.Cut(line, " ")
	r := &c.answers[len(c.answers)-1].result
	switch word {
	case "exit":
		n, err := strconv.Atoi(rest)
		r.Exit = n
		return err == nil
	case "out":
		r.Stdout = append(r.Stdout, cigateCasesTimed(rest)+"\n"...)
	case "err":
		r.Stderr = append(r.Stderr, cigateCasesTimed(rest)+"\n"...)
	default:
		return false
	}
	return true
}

// cigateCasesReadWant takes a want line, without its first word.
func (c *cigateCase) cigateCasesReadWant(line string) bool {
	word, rest, _ := strings.Cut(line, " ")
	switch word {
	case "exit":
		c.want.exits += rest + "\n"
	case "out":
		c.want.stdout += rest + "\n"
	case "err":
		c.want.stderr += rest + "\n"
	case "call":
		c.want.calls += rest + "\n"
	default:
		return false
	}
	return true
}

// cigateCasesRun runs the case on program, CIGate or the self-check's sample, with a {dir} of its own.
func (c *cigateCase) cigateCasesRun(t *testing.T, program func(Deps, []string) int) cigateCasesRan {
	t.Helper()
	dir := t.TempDir()
	placed := func(s string) string { return strings.ReplaceAll(s, "{dir}", dir) }
	files := store.Files{}
	for _, f := range c.files {
		if err := files.AppendLine(placed(f[0]), f[1]); err != nil {
			t.Fatal(err)
		}
	}
	args := make([]string, len(c.args))
	for i, a := range c.args {
		args[i] = placed(a)
	}
	host, clock := &seqHost{t: t, answers: c.answers}, &testClock{at: cigateCasesNow, step: time.Second}
	var stdout, stderr bytes.Buffer
	d := Deps{Host: host, Store: files, Getenv: func(k string) string { return placed(c.env[k]) }, Now: clock.now, Sleep: clock.sleep,
		Pid: os.Getpid(), Stdout: &stdout, Stderr: &stderr, StopContext: new(fakeStops).context, IgnoreStops: func(f func()) { f() }}
	var got cigateCasesRan
	for range c.runs {
		got.exits += strconv.Itoa(program(d, args)) + "\n"
	}
	got.stdout, got.stderr = stdout.String(), stderr.String()
	for _, call := range host.calls {
		for i, w := range call {
			call[i] = strings.NewReplacer("\n", `\n`, " ", `\ `).Replace(w)
		}
		got.calls += strings.Join(call, " ") + "\n"
	}
	return got
}

// cigateCasesPart is one part of a run that is not as wanted.
type cigateCasesPart struct{ name, want, got string }

// cigateCasesDiffers is each part of got that is not as the case wants it.
func (c *cigateCase) cigateCasesDiffers(got cigateCasesRan) []cigateCasesPart {
	var parts []cigateCasesPart
	for _, p := range []cigateCasesPart{
		{"stdout", c.want.stdout, got.stdout},
		{"stderr", c.want.stderr, got.stderr},
		{"exit code", c.want.exits, got.exits},
		{"gh calls", c.want.calls, got.calls},
	} {
		if p.want != p.got {
			parts = append(parts, p)
		}
	}
	return parts
}

// If a mode printed another line, or on another stream, exited otherwise, or made another gh call or the
// same ones in another order, over the gh answers a case records, its case goes red. So does a mode whose
// case file is gone, cut short or not read whole.
func TestCIGateCases(t *testing.T) {
	entries, err := os.ReadDir(cigateCasesDir)
	if err != nil {
		t.Fatal(err)
	}
	left, total := slices.Clone(cigateCasesModes), 0
	for _, e := range entries {
		mode, _ := strings.CutSuffix(e.Name(), ".cases")
		at := slices.Index(left, mode)
		if at < 0 || mode == e.Name() {
			t.Errorf("%s/%s is for no mode in cigateCasesModes", cigateCasesDir, e.Name())
			continue
		}
		left = slices.Delete(left, at, at+1)
		t.Run(mode, func(t *testing.T) {
			text, err := os.ReadFile(filepath.Join(cigateCasesDir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range cigateCasesParse(t, string(text)) {
				total++
				t.Run(c.name, func(t *testing.T) {
					for _, p := range c.cigateCasesDiffers(c.cigateCasesRun(t, CIGate)) {
						t.Errorf("%s not as wanted\nwant %q\ngot  %q", p.name, p.want, p.got)
					}
				})
			}
		})
	}
	if len(left) > 0 {
		t.Errorf("the modes %q have no case file in %s", left, cigateCasesDir)
	}
	if total < cigateCasesFewest {
		t.Errorf("%s holds %d cases; want %d or more", cigateCasesDir, total, cigateCasesFewest)
	}
}

// cigateCasesSelfCheck is a case for cigateCasesSample that uses each part of the format: an argv with a
// space, one with a newline, an answer used twice, a time, a stderr line, {dir}, a file, an env and again.
const cigateCasesSelfCheck = `# a comment
case each part of a want counts
args one two\ words {dir}/given/note
env SAMPLE={dir}/given/note
file {dir}/given/note a line the case wrote
again
gh api -H Accept:\ x repos/o/r/time
  out {now-630}
gh api -f q=one\ two\nthree
  exit 1
  err HTTP 502
gh api -f q=one\ two\nthree
  out query ok
want out [two words] true a line the case wrote
want out 10 minutes ago
want out [two words] true a line the case wrote
want out 10 minutes ago
want out query ok
want err HTTP 502
want exit 6
want exit 5
want call api -H Accept:\ x repos/o/r/time
want call api -f q=one\ two\nthree
want call api -H Accept:\ x repos/o/r/time
want call api -f q=one\ two\nthree
`

// cigateCasesSample prints what it was given and gh's answers, and exits 5 plus its last gh call's exit.
func cigateCasesSample(d Deps, args []string) int {
	note, _ := d.Store.ReadFile(args[2])
	at := d.Host.Run(context.Background(), "api", "-H", "Accept: x", "repos/o/r/time")
	then, _ := time.Parse(time.RFC3339, strings.TrimSpace(string(at.Stdout)))
	query := d.Host.Run(context.Background(), "api", "-f", "q=one two\nthree")
	out := "[" + args[1] + "] " + strconv.FormatBool(args[2] == d.Getenv("SAMPLE")) + " " + string(note) +
		strconv.Itoa(int(d.Now().Sub(then)/time.Minute)) + " minutes ago\n" + string(query.Stdout)
	_, _ = d.Stdout.Write([]byte(out))
	_, _ = d.Stderr.Write(query.Stderr)
	return 5 + query.Exit
}

// If the runner stopped comparing one of a case's four parts, every case would pass whatever that part
// was: this goes red, as the sample case wanted wrong in one part must fail on that part alone.
func TestCIGateCasesCountsEachPart(t *testing.T) {
	for _, c := range []struct{ line, instead, part string }{
		{"", "", ""},
		{"want out query ok\n", "", "stdout"},
		{"want err HTTP 502\n", "", "stderr"},
		{"want exit 5\n", "want exit 0\n", "exit code"},
		{"want call api -f q=one\\ two\\nthree\n", "", "gh calls"},
	} {
		text := strings.Replace(cigateCasesSelfCheck, c.line, c.instead, 1)
		if c.line != "" && text == cigateCasesSelfCheck {
			t.Fatalf("the sample case has no line %q", c.line)
		}
		var failed []string
		for _, sample := range cigateCasesParse(t, text) {
			for _, p := range sample.cigateCasesDiffers(sample.cigateCasesRun(t, cigateCasesSample)) {
				failed = append(failed, p.name)
			}
		}
		if got := strings.Join(failed, ", "); got != c.part {
			t.Errorf("the sample case with %q for %q failed on %q; want %q", c.instead, c.line, got, c.part)
		}
	}
}
