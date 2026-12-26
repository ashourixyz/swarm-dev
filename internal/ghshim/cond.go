package ghshim

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/pathhash"
)

// condClockRE matches a jq filter that reads the clock or the environment (now, env or $ENV as a
// word), as the shim's CLOCK_RE does: a kept output of it would hold an old time or value.
var condClockRE = regexp.MustCompile(`(^|[^A-Za-z0-9_])(now|env|\$ENV)([^A-Za-z0-9_]|$)`)

// CondArgs reports whether a gh call with args may go conditional, as the bash shim's cond_args did
// (v0.48.11's bin/gh-shim/gh:124-143), and whether it pages (--paginate). The call is `api`, then one REST path
// (not graphql, and with no { of an {owner} or {repo} gh would fill from the folder's repo) and only
// these flags: --paginate, -H/--header with no If- header of the caller's own, -q/--jq with no clock
// or environment read (condClockRE), -X/--method GET, --hostname and -p/--preview. Any other flag,
// a flag missing its value, or a second path leaves the call plain. As in the bash, an empty
// argument in the path's place is taken for no path yet.
func CondArgs(args []string) (ok, paged bool) {
	if len(args) == 0 || args[0] != "api" {
		return false, false
	}
	path := ""
	for i := 1; i < len(args); i++ {
		a := args[i]
		if a == "--paginate" {
			paged = true
			continue
		}
		if !strings.HasPrefix(a, "-") {
			if path != "" {
				return false, paged
			}
			path = a
			continue
		}
		if i+1 >= len(args) || !condFlag(a, args[i+1]) {
			return false, paged
		}
		i++
	}
	path, _, _ = strings.Cut(path, "?")
	return path != "" && !strings.Contains(path, "{") && path != "graphql" && !strings.HasSuffix(path, "/graphql"), paged
}

// condFlag reports whether flag, with value after it, keeps a call conditional.
func condFlag(flag, value string) bool {
	switch flag {
	case "-H", "--header":
		return len(value) < 3 || !strings.EqualFold(value[:3], "if-")
	case "-q", "--jq":
		return !condClockRE.MatchString(value)
	case "-X", "--method":
		return strings.EqualFold(value, "get")
	case "--hostname", "-p", "--preview":
		return true
	}
	return false
}

// Key is the kept file's key for a call, as the bash shim's `printf '%q ' "${GH_HOST:-}" "$@"` wrote it
// (v0.48.11's bin/gh-shim/gh:200): each word bash-quoted and followed by a space, so the bash shim and this one
// keep a call in one file. On the ASCII arguments the swarm passes it matches bash 3.2 and 5 alike;
// another argument (a ~ that starts it, bytes past ASCII) may key differently in one of them, which
// costs only a plain read.
func Key(host string, args []string) string {
	var b strings.Builder
	for _, w := range append([]string{host}, args...) {
		b.WriteString(agentenv.Quote(w))
		b.WriteByte(' ')
	}
	return b.String()
}

// Checksum is `cksum <<< s` as the bash shim's checksum gave it (v0.48.11's bin/gh-shim/gh:145-150): the CRC and
// length of s and the newline the here-string adds, as <crc>-<length>.
func Checksum(s string) string {
	s += "\n"
	return fmt.Sprintf("%d-%d", pathhash.CRC(s), len(s))
}
