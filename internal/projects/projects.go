// Package projects is the list of the projects on this machine: one plain file, one absolute path a line
// and nothing else. swarm.sh lead adds the project it leads, and swarm.sh waits --projects reads it. No
// read removes a line, so a project whose folder has gone stays listed until the user deletes its line.
package projects

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// File is the list at Path.
type File struct {
	Store iface.RegularStore
	Path  string
}

// List gives each line of the file in its order, a line listed twice once and an empty one not at all. No
// file gives none. A line is given as it stands, so one that is no absolute path is the caller's to name.
func (f File) List() ([]string, error) {
	text, err := f.read()
	if err != nil {
		return nil, err
	}
	var paths []string
	for line := range strings.Lines(text) {
		if line = strings.TrimSuffix(line, "\n"); line != "" && !slices.Contains(paths, line) {
			paths = append(paths, line)
		}
	}
	return paths, nil
}

// Add adds project, unless a line holds it already, and reports whether it did. It writes one line, after
// a newline of its own when the file's last line has none. A project that is no absolute path, or that one
// line cannot hold, is an error, as is anything at Path but a regular file, and then nothing is written.
func (f File) Add(project string) (bool, error) {
	if !filepath.IsAbs(project) || strings.Contains(project, "\n") {
		return false, fmt.Errorf("%q is not an absolute path on one line", project)
	}
	text, err := f.read()
	if err != nil {
		return false, err
	}
	if slices.Contains(strings.Split(text, "\n"), project) {
		return false, nil
	}
	line := project + "\n"
	if text != "" && !strings.HasSuffix(text, "\n") {
		line = "\n" + line
	}
	if err := f.Store.AppendRegular(f.Path, line); err != nil {
		return false, err
	}
	return true, nil
}

// read is the file's text, "" when there is none. A relative Path is an error, since it would name
// another file from each folder.
func (f File) read() (string, error) {
	if !filepath.IsAbs(f.Path) {
		return "", fmt.Errorf("%q is not an absolute path", f.Path)
	}
	data, err := f.Store.ReadRegular(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(data), err
}
