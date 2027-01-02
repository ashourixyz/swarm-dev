package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
)

// stepsDir holds one file per change to the store's tables, and stepsReadme there gives a file's form.
const (
	stepsDir    = "steps"
	stepsReadme = "README.md"
)

// stepsBuiltIn is stepsDir as this binary carries it.
//
//go:embed steps
var stepsBuiltIn embed.FS

// stepsName is the form of a step's file name, <NNN>-<what>.txt.
var stepsName = regexp.MustCompile(`^[0-9]{3}-[a-z0-9]+(-[a-z0-9]+)*\.txt$`)

// step is one change to the store's tables.
type step struct {
	name string // its file, as a path from this package's folder
	sql  string
}

// stepsRead gives the steps in files' stepsDir in order, so the step numbered n is at n-1. It fails on a
// file with another form of name, and on a number that is not one more than the last.
func stepsRead(files fs.FS) ([]step, error) {
	entries, err := fs.ReadDir(files, stepsDir)
	if err != nil {
		return nil, err
	}
	var steps []step
	for _, entry := range entries {
		if entry.Name() == stepsReadme {
			continue
		}
		name := stepsDir + "/" + entry.Name()
		if !stepsName.MatchString(entry.Name()) {
			return nil, fmt.Errorf("%s is not named <NNN>-<what>.txt", name)
		}
		if next := fmt.Sprintf("%03d", len(steps)+1); !strings.HasPrefix(entry.Name(), next+"-") {
			return nil, fmt.Errorf("%s comes where number %s belongs", name, next)
		}
		text, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		steps = append(steps, step{name: name, sql: string(text)})
	}
	return steps, nil
}

// stepsRun brings the store's tables up to the last of steps, in the transaction conn has open, and gives
// the number they were at. When it raises that number it records release beside it, and fails before the
// first step when release is not x.y.z. It changes nothing in a store whose number is none of this binary's,
// and gives a *ReleaseError for one that a later build wrote.
func stepsRun(conn *sql.Conn, steps []step, release string) (from int, err error) {
	if err := conn.QueryRowContext(context.Background(), "PRAGMA user_version").Scan(&from); err != nil {
		return 0, err
	}
	if from > len(steps) {
		return from, releaseNewer(conn, release)
	}
	if from < 0 {
		return from, fmt.Errorf("the tables of %s are at number %d, and this version knows 0 to %d", File, from, len(steps))
	}
	if from == len(steps) {
		return from, nil
	}
	wrote, err := releaseNumber(release)
	if err != nil {
		return from, fmt.Errorf("update the tables of %s: %w", File, err)
	}
	for _, s := range steps[from:] {
		if _, err := conn.ExecContext(context.Background(), s.sql); err != nil {
			return from, fmt.Errorf("update the tables of %s with %s: %w", File, s.name, err)
		}
	}
	_, err = conn.ExecContext(context.Background(), fmt.Sprintf("PRAGMA user_version = %d; PRAGMA application_id = %d", len(steps), wrote))
	return from, err
}
