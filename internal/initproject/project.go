package initproject

import (
	"io"

	"github.com/redscaresu/swarm-dev/internal/allowrule"
)

// projectClaudeDir is the folder of the project's swarm settings, which init makes.
const projectClaudeDir = ".claude/swarm"

// Project is init_project: it sets the project up from the installed plugin, its steps in order,
// each step's lines on Out before the next step runs. Board's Dir is the board's path as the frame
// gives it, a folder that may not be there yet: Run makes it and reads its physical path. Repo's Dir
// is the project's root, as Board's Project is, and Claude reads the user's Claude Code settings.
type Project struct {
	Out    io.Writer
	Board  Board
	Repo   Repo
	Claude allowrule.Reader
}

// Run runs init's steps: the board's templates, .claude/swarm/ and its config, the .gitignore lines,
// the CI workflow and its gate, the pre-commit hook, the files to commit, then the Claude Code steps
// only the user can take and the trust step. It never writes over a file that exists, but for an
// unedited older Board.base. A second run changes nothing. It stops at the first step that fails.
func (p Project) Run() error {
	b := p.Board
	if err := b.Store.MkdirAll(b.Dir); err != nil {
		return err
	}
	dir, err := b.Store.RealPath(b.Dir)
	if err != nil {
		return err
	}
	b.Dir = dir
	templates := Templates(b.Store, b.Templates)
	// The board the CI gate and the hook are given: repoOutside for one outside the repo.
	board := repoOutside
	if b.boardInRepo() {
		board = b.boardRel()
	}
	for _, step := range []func() error{
		func() error { return p.lines(b.Copy(templates)) },
		func() error { return p.claudeDir(b) },
		func() error { return p.line(b.Config()) },
		func() error { return p.lines(b.GitIgnore()) },
		func() error { return p.text(p.Repo.CI(board)) },
		func() error { return p.text(p.Repo.Hook(board)) },
		func() error { return p.text(p.Repo.CommitStep(board, templates), nil) },
		func() error { return p.lines(ClaudeSteps(p.Claude), nil) },
	} {
		if err := step(); err != nil {
			return err
		}
	}
	return p.line("Last step: run claude once in "+b.Project+" and accept the folder trust prompt. Agents won't start until it is trusted.", nil)
}

// claudeDir makes the project's .claude/swarm/, and says so, unless it is there.
func (p Project) claudeDir(b Board) error {
	path := b.Project + "/" + projectClaudeDir
	if info, err := b.Store.Stat(path); err == nil && info.IsDir() {
		return nil
	}
	if err := b.Store.MkdirAll(path); err != nil {
		return err
	}
	return p.line("created "+projectClaudeDir+"/", nil)
}

// text prints what a step gave, then gives the step's error, else the print's.
func (p Project) text(s string, stepErr error) error {
	if _, err := io.WriteString(p.Out, s); err != nil && stepErr == nil {
		return err
	}
	return stepErr
}

// line is text for a step that gives one line with no newline, or "" for none.
func (p Project) line(s string, stepErr error) error {
	if s != "" {
		s += "\n"
	}
	return p.text(s, stepErr)
}

// lines is text for a step that gives its lines with no newlines.
func (p Project) lines(all []string, stepErr error) error {
	s := ""
	for _, l := range all {
		s += l + "\n"
	}
	return p.text(s, stepErr)
}
