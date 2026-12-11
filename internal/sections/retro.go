package sections

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
)

// RetroRunner is retro's runner name: its markers are bin/sections/retro/<name>.
const RetroRunner = "retro"

// RetroKeys are retro_report.py's KEYS: the context a retro section gets as its arguments, in this order.
var RetroKeys = strings.Fields("tag day project board events findings memory findings_open")

// EnvFindingReviewers is the name a section reads the reviewer list by, which the finding readers need
// to read findings.tsv. swarm.sh retro (cmd/swarm/retro.go) answers it from the frame through Getenv.
const EnvFindingReviewers = "SWARM_FINDING_REVIEWERS"

// Retro is a retro section's context, read as retro_report.py reads it.
type Retro struct {
	Args []Field // RetroKeys with their values
}

// Value returns key's value, or "" for a key it does not hold.
func (r Retro) Value(key string) string {
	for _, a := range r.Args {
		if a.Key == key {
			return a.Value
		}
	}
	return ""
}

// ReadRetro reads a retro section's context from its arguments, the values of RetroKeys in order. It
// fails on any other number of arguments.
func ReadRetro(args []string) (Retro, error) {
	if len(args) != len(RetroKeys) {
		return Retro{}, fmt.Errorf("a retro section takes the %d context arguments %s, and was given %d",
			len(RetroKeys), strings.Join(RetroKeys, " "), len(args))
	}
	var r Retro
	for i, k := range RetroKeys {
		r.Args = append(r.Args, Field{k, args[i]})
	}
	return r, nil
}

// retroFixtureExit is the file under the memory folder whose number the retro fixture exits with.
const retroFixtureExit = "fixture-exit"

func init() {
	Register(RetroRunner, fixtureName, Section{Fixture: true, Run: retroFixture})
}

// retroFixture is the retro runner's test section. It prints its context a line each, as a .py
// section given the same context prints them:
//
//	<key> = <value>       each of RetroKeys
//	open = <line>         each line of the findings_open file, read as UTF-8 and split as str.splitlines
//	reviewers = <value>   SWARM_FINDING_REVIEWERS
//
// Then, when <memory>/fixture-exit holds a number n from 1 to 255, it exits with n. With the wrong
// number of arguments, a findings_open file it cannot read, or a fixture-exit that is there and cannot
// be read, it says so on stderr and exits 2.
func retroFixture(in Input) int {
	r, err := ReadRetro(in.Args)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, "fixture: "+err.Error())
		return 2
	}
	open, err := in.Store.ReadFile(r.Value("findings_open"))
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, "fixture: "+err.Error())
		return 2
	}
	var b strings.Builder
	for _, a := range r.Args {
		b.WriteString(a.Key + " = " + a.Value + "\n")
	}
	// string([]rune(...)) turns each invalid byte into U+FFFD, as Python's errors="replace" does for a
	// byte that starts no UTF-8 sequence.
	for _, l := range splitLines(string([]rune(string(open)))) {
		b.WriteString("open = " + l + "\n")
	}
	b.WriteString("reviewers = " + in.Getenv(EnvFindingReviewers) + "\n")
	if _, err := io.WriteString(in.Stdout, b.String()); err != nil {
		return 1
	}
	data, err := in.Store.ReadFile(filepath.Join(r.Value("memory"), retroFixtureExit))
	if errors.Is(err, fs.ErrNotExist) {
		return 0
	}
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, "fixture: "+err.Error())
		return 2
	}
	if n, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && n >= 1 && n <= 255 {
		return n
	}
	return 0
}
