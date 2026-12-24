package main

import (
	"errors"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/upgraderound"
)

// The forms of _upgrade-round, its first argument.
const (
	upgradeRoundStories    = "stories"
	upgradeRoundUnanswered = "unanswered"
	upgradeRoundGone       = "gone"
)

// upgradeRoundGoneArgs is how many arguments the gone form takes after its name: <list> <stories>
// <backlog-conductor>.
const upgradeRoundGoneArgs = 3

// upgradeRoundUnansweredArgs is how many arguments the unanswered form takes after its name: <dir>
// <name> <round-ms>.
const upgradeRoundUnansweredArgs = 3

// The board's story files, as bash's `board stories` lists them, and the front-matter key read.
const (
	upgradeRoundStoriesDir = "stories"
	upgradeRoundEpicsDir   = "epics"
	upgradeRoundStoryGlob  = "*.md"
	upgradeRoundStoryExt   = ".md"
	upgradeRoundReadme     = "README.md"
	upgradeRoundEpicKey    = "epic"
)

// The fields of a line of the stories table (slug, builder, review agent, epic) and of the run's list
// (name, pane, role, version).
const (
	upgradeRoundStoryFields = 4
	upgradeRoundListFields  = 4
)

// upgradeRoundMark starts the file in the run's folder that holds when an agent first read unknown,
// in milliseconds since the epoch, and how many unknown reads in a row it has had: unanswered-<name>,
// one line "<ms> <reads>".
const upgradeRoundMark = "unanswered-"

// upgradeRoundUsage is the line each refusal of a bad call ends with.
const upgradeRoundUsage = "_upgrade-round takes stories, unanswered <dir> <name> <round-ms>, or gone <list> <stories> <backlog-conductor>"

func init() {
	// bash's upgrade_reread runs the stories form once a round, and upgrade_unanswered the unanswered form.
	register("_upgrade-round", entry{needsFrame: true, run: upgradeRound})
}

// upgradeRound is the _upgrade-round entry. `_upgrade-round stories` prints the round's table of the
// board's stories (upgraderound.Rows): slug, builder, review agent and epic, tab-separated, one line
// a story, sorted by slug. A story gone since the list was made is left out; one that cannot be read
// fails with 1 and one line, as a table that missed it could give an agent the wrong epic.
// `_upgrade-round unanswered <dir> <name> <round-ms>` is the bound on <name>, which has just read
// unknown: the first time, it writes the time and a count of 1 to <dir>/unanswered-<name> and prints
// nothing; each later time, it counts the read and prints the reason once upgraderound.Unanswered says
// the bound has passed. `_upgrade-round gone <list> <stories> <backlog-conductor>` reads the run's
// list (name, pane, role and version, tab-separated) and the table the stories form made, and prints
// the name of each agent whose story or epic has left the board (upgraderound.Board.Gone), one a
// line, in the list's order; it fails with 1 and one line when the board's stories folder cannot be
// listed, so a board it cannot see skips no agent. Every form exits 0, 1 with
// one line when a file cannot be read or written, and exitUsage with one line for a bad call.
func upgradeRound(c *call) int {
	if len(c.args) == 1 && c.args[0] == upgradeRoundStories {
		return upgradeRoundTable(c)
	}
	if len(c.args) == 1+upgradeRoundUnansweredArgs && c.args[0] == upgradeRoundUnanswered {
		return upgradeRoundBound(c, c.args[1], c.args[2], c.args[3])
	}
	if len(c.args) == 1+upgradeRoundGoneArgs && c.args[0] == upgradeRoundGone {
		return upgradeRoundGoneForm(c, c.args[1], c.args[2], c.args[3])
	}
	return c.die(exitUsage, upgradeRoundUsage+", and was given "+strconv.Quote(strings.Join(c.args, " ")))
}

// upgradeRoundTable is the stories form.
func upgradeRoundTable(c *call) int {
	stories, err := upgradeRoundRead(c)
	if err != nil {
		return c.die(1, "_upgrade-round: "+err.Error())
	}
	var b strings.Builder
	for _, row := range upgraderound.Rows(stories) {
		b.WriteString(row.Slug + "\t" + row.Builder + "\t" + row.Review + "\t" + row.Epic + "\n")
	}
	if _, err := c.stdout.Write([]byte(b.String())); err != nil {
		return 1
	}
	return 0
}

// upgradeRoundRead is the board's stories, each its slug and its epic, as the stories form and the
// upgrade entry's rounds (upgrade.go) read them. A story gone since the list was made is left out; the
// error names a folder that cannot be listed or a story that cannot be read.
func upgradeRoundRead(c *call) ([]upgraderound.Story, error) {
	dir := c.frame.board + "/" + upgradeRoundStoriesDir
	items, err := c.store.Glob(dir, upgradeRoundStoryGlob)
	if err != nil {
		return nil, errors.New("cannot list " + dir + ": " + err.Error())
	}
	r := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	stories := make([]upgraderound.Story, 0, len(items))
	for _, item := range items {
		if path.Base(item) == upgradeRoundReadme {
			continue
		}
		epic, _, err := r.FM(item, upgradeRoundEpicKey)
		if err != nil {
			return nil, errors.New("cannot read " + item + ": " + err.Error())
		}
		if !r.Store.IsFile(item) {
			continue // gone since the list was made
		}
		stories = append(stories, upgraderound.Story{
			Slug: strings.TrimSuffix(path.Base(item), upgradeRoundStoryExt),
			Epic: strings.TrimRight(string(epic), "\n"),
		})
	}
	return stories, nil
}

// upgradeRoundBound is the unanswered form, for <name> in the run's folder <dir>.
func upgradeRoundBound(c *call, dir, name, roundArg string) int {
	if !upgradeRoundName(name) {
		return c.die(exitUsage, "_upgrade-round: "+strconv.Quote(name)+" is no agent name; "+upgradeRoundUsage)
	}
	roundMs, err := strconv.ParseInt(roundArg, 10, 64)
	if err != nil || roundMs <= 0 {
		return c.die(exitUsage, "_upgrade-round: <round-ms> is a whole number above 0, not "+strconv.Quote(roundArg)+"; "+upgradeRoundUsage)
	}
	mark := dir + "/" + upgradeRoundMark + name
	now := clock.Real().UnixMilli()
	data, err := c.store.ReadFile(mark)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return c.die(1, "_upgrade-round: cannot read "+mark+": "+err.Error())
	}
	first, reads, ok := upgradeRoundMarkRead(data)
	if err != nil || !ok {
		first, reads = now, 0 // the first unknown read, or a mark that holds no time: the bound starts now
	}
	reads++
	if werr := c.store.WriteLine(mark, strconv.FormatInt(first, 10)+" "+strconv.Itoa(reads)); werr != nil {
		return c.die(1, "_upgrade-round: cannot write "+mark+": "+werr.Error())
	}
	if over, why := upgraderound.Unanswered(first, now, roundMs, reads); over {
		if _, err := c.stdout.Write([]byte(why + "\n")); err != nil {
			return 1
		}
	}
	return 0
}

// upgradeRoundMarkRead reads a mark's "<ms> <reads>" line; ok is false for anything else.
func upgradeRoundMarkRead(data []byte) (first int64, reads int, ok bool) {
	f := strings.Fields(string(data))
	if len(f) != 2 {
		return 0, 0, false
	}
	first, ferr := strconv.ParseInt(f[0], 10, 64)
	reads, rerr := strconv.Atoi(f[1])
	return first, reads, ferr == nil && rerr == nil && reads > 0
}

// upgradeRoundName reports whether name is an agent name, as bash's agent_name gives them: lower-case
// letters, digits, _ and -, so it names a file in the run's folder and nothing outside it.
func upgradeRoundName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		ch := name[i]
		if (ch < 'a' || ch > 'z') && (ch < '0' || ch > '9') && ch != '_' && ch != '-' {
			return false
		}
	}
	return true
}

// upgradeRoundGoneForm is the gone form: the agents of the run's <list> whose story or epic is not in
// the board's table <stories>, or in its epic files.
func upgradeRoundGoneForm(c *call, list, stories, backlog string) int {
	board, err := upgradeRoundBoardOf(c, backlog)
	if err != nil {
		return c.die(1, "_upgrade-round: "+err.Error())
	}
	table, err := c.store.ReadFile(stories)
	if err != nil {
		return c.die(1, "_upgrade-round: cannot read "+stories+": "+err.Error())
	}
	agents, err := c.store.ReadFile(list)
	if err != nil {
		return c.die(1, "_upgrade-round: cannot read "+list+": "+err.Error())
	}
	for _, line := range strings.Split(string(table), "\n") {
		if f := strings.Split(line, "\t"); len(f) == upgradeRoundStoryFields {
			board.Rows = append(board.Rows, upgraderound.Row{Slug: f[0], Builder: f[1], Review: f[2], Epic: f[3]})
		}
	}
	var b strings.Builder
	for _, line := range strings.Split(string(agents), "\n") {
		f := strings.Split(line, "\t")
		if len(f) < upgradeRoundListFields || f[0] == "" {
			continue
		}
		if board.Gone(upgraderound.Agent{Name: f[0], Role: f[2]}) {
			b.WriteString(f[0] + "\n")
		}
	}
	if _, err := c.stdout.Write([]byte(b.String())); err != nil {
		return 1
	}
	return 0
}

// upgradeRoundBoardOf is the gone check's board, its rows left for the caller: the backlog conductor's
// name, the builder roles and the board's epics. The error names the stories folder when it cannot be
// listed, so a board it cannot see skips no agent, and the epics folder when it is there but cannot be.
func upgradeRoundBoardOf(c *call, backlog string) (upgraderound.Board, error) {
	storiesDir := c.frame.board + "/" + upgradeRoundStoriesDir
	if _, err := c.store.ReadDir(storiesDir); err != nil {
		return upgraderound.Board{}, errors.New("cannot list " + storiesDir + ": " + err.Error())
	}
	epicsDir := c.frame.board + "/" + upgradeRoundEpicsDir
	// Glob gives no paths and no error for a folder it cannot read, so read it first: only a folder that
	// is not there (a board with no epics) may be treated as holding none.
	if _, err := c.store.ReadDir(epicsDir); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return upgraderound.Board{}, errors.New("cannot list " + epicsDir + ": " + err.Error())
	}
	epicFiles, err := c.store.Glob(epicsDir, upgradeRoundStoryGlob)
	if err != nil {
		return upgraderound.Board{}, errors.New("cannot list " + epicsDir + ": " + err.Error())
	}
	board := upgraderound.Board{Backlog: backlog, BuilderRoles: strings.Fields(c.frame.builderRoles)}
	for _, item := range epicFiles {
		if path.Base(item) != upgradeRoundReadme {
			board.Epics = append(board.Epics, strings.TrimSuffix(path.Base(item), upgradeRoundStoryExt))
		}
	}
	return board, nil
}
