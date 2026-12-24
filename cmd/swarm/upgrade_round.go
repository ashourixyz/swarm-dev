package main

import (
	"errors"
	"io/fs"
	"path"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/upgraderound"
)

// The board's story files, as bash's `board stories` lists them, and the front-matter key read.
const (
	upgradeRoundStoriesDir = "stories"
	upgradeRoundEpicsDir   = "epics"
	upgradeRoundStoryGlob  = "*.md"
	upgradeRoundStoryExt   = ".md"
	upgradeRoundReadme     = "README.md"
	upgradeRoundEpicKey    = "epic"
)

// upgradeRoundRead is the board's stories, each its slug and its epic, as the upgrade entry's rounds
// (upgrade.go) read them for the round's table (upgraderound.Rows). A story gone since the list was
// made is left out; the error names a folder that cannot be listed or a story that cannot be read.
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

// upgradeRoundBoardOf is the gone check's board (upgrade.go's gone), its rows left for the caller: the backlog conductor's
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
