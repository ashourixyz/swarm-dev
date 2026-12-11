package retro

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/findingsopen"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// This file is swarm.sh retro itself, as retro_report had it: the flags, the reads (reads.go), the two
// head lines, the open findings in a temp file, then the sections, which the wiring runs.

// Usage is retro's usage line, which every bad flag stops with.
const Usage = "usage: swarm.sh retro [--since <tag>] [--memory <dir>]"

// The flags retro takes, each with a value.
const (
	retroSinceFlag  = "--since"
	retroMemoryFlag = "--memory"
)

// retroTagRe is the form --since's tag must have: a ref's name, with no shell or git syntax in it.
var retroTagRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)

// retroTempName is the temp file's name under the temp folder, before the dot and random part
// StampStore.CreateTemp adds, as mktemp's template retro-findings.XXXXXX had it.
const retroTempName = "retro-findings"

// ErrNoTemp is Run's error when it cannot make the temp file, with mktemp's die line.
var ErrNoTemp = errors.New("retro: cannot make a temp file")

// Input is one run of retro: its arguments, the frame's paths, where the temp file goes, and what it
// reads and writes through.
type Input struct {
	Args []string
	// Project, Board and Home are the frame's project, board and plugin root (SWARM_HOME).
	Project, Board, Home string
	// ClaudeProjects, Events and Findings are the frame's CLAUDE_PROJECTS, EVENTS_LOG and findings log.
	ClaudeProjects, Events, Findings string
	// TempDir is the folder the temp file goes in: TMPDIR, or /tmp when that is empty.
	TempDir string
	// Store makes the temp file at mode 0600, as mktemp does (CreateTemp).
	Store  iface.StampStore
	Repo   iface.Repo
	Stdout io.Writer
	// Stderr takes the line when the temp file cannot be removed.
	Stderr io.Writer
	// Sections runs retro's sections with the 8 context arguments _retro-sections takes, writing what
	// they print to stdout, and returns the code the run exits with: 1 when a section failed.
	Sections func(context []string, stdout io.Writer) int
}

// Flags are retro's flags as given: an empty value is a flag left out.
type Flags struct {
	Tag, Memory string
}

// ParseFlags reads retro's arguments. --since takes a tag in retroTagRe's form and --memory any value
// that is not empty; a later flag of the same name wins. Anything else, and a flag with no value, is
// an error whose text is Usage.
func ParseFlags(args []string) (Flags, error) {
	var f Flags
	for i := 0; i < len(args); i += 2 {
		v := ""
		if i+1 < len(args) {
			v = args[i+1]
		}
		switch {
		case args[i] == retroSinceFlag && retroTagRe.MatchString(v):
			f.Tag = v
		case args[i] == retroMemoryFlag && v != "":
			f.Memory = v
		default:
			return Flags{}, errors.New(Usage)
		}
	}
	return f, nil
}

// Plan is what retro reads before its sections run: the tag, its window's first day, the swarm.sh
// that wrote the report and the memory folder.
type Plan struct {
	Tag, Day, Writer, Memory string
}

// Read fills the flags' gaps and reads the rest, in retro_report's order: MemoryDir when --memory is
// not given, DefaultTag when --since is not, then CheckTag, WindowDay and Writer. The first read that
// fails stops it with that read's error.
func Read(in Input, f Flags) (Plan, error) {
	p := Plan{Tag: f.Tag, Memory: f.Memory}
	var err error
	if p.Memory == "" {
		if p.Memory, err = MemoryDir(in.Repo, in.Project, in.ClaudeProjects); err != nil {
			return Plan{}, err
		}
	}
	if p.Tag == "" {
		if p.Tag, err = DefaultTag(in.Repo, in.Project); err != nil {
			return Plan{}, err
		}
	}
	if err = CheckTag(in.Repo, in.Project, p.Tag); err != nil {
		return Plan{}, err
	}
	if p.Day, err = WindowDay(in.Repo, in.Project, p.Tag); err != nil {
		return Plan{}, err
	}
	if p.Writer, err = Writer(in.Store, in.Repo, in.Home); err != nil {
		return Plan{}, err
	}
	return p, nil
}

// Head is the report's first lines: the tag and its day, the writer, then a blank line.
func Head(p Plan) string {
	return "retro since " + p.Tag + ": from " + p.Day + ", the day of its commit\n" +
		"written by swarm.sh at " + p.Writer + "\n\n"
}

// Run is swarm.sh retro. It reads the flags and the Plan, prints Head, writes the open findings from
// the window's day (findingsopen.Open over the findings log and the board) to a new temp file under
// TempDir, one line each, then runs the sections with their context and returns their code. The temp
// file is removed when the sections end, whatever their code. What the sections print is held until
// then, and written to Stdout after the removal: a reader that closes the pipe early, such as head,
// makes a write to a closed stdout end the process, and so cannot leave the file behind. An error is
// a stop: a bad flag, a read that failed, Head that cannot be written, or a temp file it cannot make
// (ErrNoTemp), each before any section ran, with retro_report's die line; or a report it cannot
// write once the sections ran. The run then exits 1.
func Run(in Input) (int, error) {
	f, err := ParseFlags(in.Args)
	if err != nil {
		return 0, err
	}
	p, err := Read(in, f)
	if err != nil {
		return 0, err
	}
	if _, err := io.WriteString(in.Stdout, Head(p)); err != nil {
		return 0, fmt.Errorf("retro: cannot write the report: %w", err)
	}
	lines, err := findingsopen.Open(in.Store, in.Repo, in.Findings, in.Board, p.Day)
	if err != nil {
		return 0, err
	}
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	open, err := in.Store.CreateTemp(strings.TrimSuffix(in.TempDir, "/")+"/"+retroTempName, []byte(b.String()))
	if err != nil {
		return 0, ErrNoTemp
	}
	var held bytes.Buffer
	code := retroSections(in, &held, []string{p.Tag, p.Day, in.Project, in.Board, in.Events, in.Findings, p.Memory, open})
	if _, err := in.Stdout.Write(held.Bytes()); err != nil {
		return 0, fmt.Errorf("retro: cannot write the report: %w", err)
	}
	return code, nil
}

// retroSections runs the sections over ctx with their stdout in held, then removes open, the temp
// file, in a defer, so a panic that gets past sections.Run's own recover removes it too.
func retroSections(in Input, held io.Writer, ctx []string) int {
	open := ctx[len(ctx)-1]
	defer func() {
		if err := in.Store.Remove(open); err != nil && !errors.Is(err, fs.ErrNotExist) {
			_, _ = fmt.Fprintln(in.Stderr, "retro: cannot remove the temp file "+open+": "+err.Error())
		}
	}()
	return in.Sections(ctx, held)
}
