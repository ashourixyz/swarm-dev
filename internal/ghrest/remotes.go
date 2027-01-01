package ghrest

import "strings"

// remotesBase is the gh-resolved value of a remote that is itself gh's repo for the folder. Any other
// value names another repo.
const remotesBase = "base"

// RemotesRepo is the one <owner>/<repo> on github.com that gh takes a call naming no repo to mean in a
// folder, or "" when that is not sure. remotes is what `git remote -v` prints there: every URL in it must
// name that repo. resolved is what `git config --get-regexp` prints for the remotes' gh-resolved keys,
// which `gh repo set-default` writes: a repo named there is another than the remote's own.
func RemotesRepo(remotes, resolved string) string {
	repo := ""
	for line := range strings.Lines(remotes) {
		f := strings.Fields(line) // the remote's name, its URL and (fetch) or (push)
		if len(f) < 2 {
			return ""
		}
		// A bare owner/repo, which -R takes for a repo on github.com, is a folder here.
		m := ghrestURLRE.FindStringSubmatch(f[1])
		if m == nil || ghrestNoneRE.MatchString(m[1]) || (repo != "" && m[1] != repo) {
			return ""
		}
		repo = m[1]
	}
	for line := range strings.Lines(resolved) {
		if _, value, _ := strings.Cut(strings.TrimSpace(line), " "); value != remotesBase {
			return ""
		}
	}
	return repo
}
