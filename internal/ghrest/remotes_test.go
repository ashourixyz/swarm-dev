package ghrest

import "testing"

// A folder's repo is the one github.com repo that every remote's URLs name. If RemotesRepo took the first
// remote alone, a repo `gh repo set-default` overrides, or a folder's path for a repo, a row goes red.
func TestRemotesRepo(t *testing.T) {
	const origin = "origin\thttps://github.com/o/r.git (fetch)\norigin\thttps://github.com/o/r.git (push)\n"
	for _, c := range []struct{ name, remotes, resolved, want string }{
		{"one remote", origin, "", "o/r"},
		{"a partial clone", "origin\tgit@github.com:o/r (fetch) [blob:none]\n", "", "o/r"},
		{"two remotes of one repo", origin + "up\tgit@github.com:o/r.git (fetch)\n", "remote.up.gh-resolved base\n", "o/r"},
		{"gh's default is another repo", origin, "remote.origin.gh-resolved up/r\n", ""},
		{"gh's default has no value", origin, "remote.origin.gh-resolved\n", ""},
		{"two repos", origin + "up\thttps://github.com/up/r (fetch)\n", "", ""},
		{"another host too", origin + "up\thttps://ghe.io/o/r (fetch)\n", "", ""},
		{"an ssh alias", "origin\twork:o/r (fetch)\n", "", ""},
		{"a folder", "origin\to/r (fetch)\n", "", ""},
		{"a repo name gh refuses", "origin\thttps://github.com/o/.. (fetch)\n", "", ""},
		{"no URL", "origin\n", "", ""},
		{"no remote", "", "", ""},
	} {
		if got := RemotesRepo(c.remotes, c.resolved); got != c.want {
			t.Errorf("%s: RemotesRepo = %q, want %q", c.name, got, c.want)
		}
	}
}
