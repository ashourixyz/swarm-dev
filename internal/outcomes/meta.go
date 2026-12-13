// Package outcomes is swarm.sh outcomes moved to Go. meta.go is what was bash's outcomes_report's per-story loop
// (bin/lib/reports.sh, before the port): one meta line per story the rows name, with its kind, risk, PRs, epic and
// whether gh answered, and the .swarm/outcomes-prs.tsv cache of the PRs of a story whose PRs can no
// longer change. Report
// (report.go) runs it.
package outcomes

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// metaGHSeconds is how long one story's gh pr list may run before it is killed (OUTCOMES_GH_SECONDS).
// bash set no bound.
const metaGHSeconds = 60

// metaCacheName is the cache file under the project, as bash's OUTCOMES_PRS_CACHE names it.
const metaCacheName = "/.swarm/outcomes-prs.tsv"

// The parts of a story's file on the board, BOARD/stories/<slug>.md.
const (
	metaStories = "/stories/"
	metaSuffix  = ".md"
)

// The story fields the loop reads. metaKind and metaFrom go through fm for a story on the board.
const (
	metaKind  = "kind"
	metaFrom  = "escalated_from"
	metaRisk  = "risk"
	metaEpic  = "epic"
	metaRepo  = "repo"
	metaLead  = "lead"
	metaStat  = "status"
	metaBlock = "blocked"    // the status that keeps an on-board story's PRs in the cache
	metaCode  = "code"       // the kind of a story whose text names none
	metaAsked = "1"          // the asked field when gh answered for a story with text
	metaOpen  = "OPEN"       // the PR state that keeps a story's PRs out of the cache
	metaDflt  = " (default)" // the suffix escalated_from's value drops
)

// The PR fields gh's filter gives on each line: the first metaPRFields go into the meta line, and the
// metaPendingField'th counts the checks still running.
const (
	metaPRFields     = 8
	metaStateField   = 2
	metaPendingField = 9
)

// metaWarn is the line stderr gets when the cache cannot be written: the file, then the story.
const metaWarn = "swarm: outcomes: cannot write %s; %s's PRs are read from gh again next run\n"

// metaGHFields is the --json list the gh pr list asks for.
const metaGHFields = "url,state,mergedAt,createdAt,baseRefName,commits,statusCheckRollup,closedAt"

// metaFilter is outcomes_report's --jq filter byte for byte, so gh evaluates it as before and the gh
// shim logs the same call. Per PR: url, state, mergedAt, createdAt, the commits that merge the base
// in, the head's checks as startedAt/completedAt/conclusion, the other commits' dates, closedAt and
// the checks still pending.
const metaFilter = `def base_merge($b): .messageHeadline | startswith("Merge ") and ((ltrimstr("Merge ")
          | ltrimstr("remote-tracking ") | ltrimstr("branch ") | split(" ")[0] | ltrimstr("\u0027") | rtrimstr("\u0027")
          | ltrimstr("origin/")) == $b);
        .[] | .baseRefName as $b | [.url, .state, .mergedAt // "", .createdAt, ([.commits[] | select(base_merge($b))] | length),
          ([.statusCheckRollup[]? | (.startedAt // "") + "/" + (.completedAt // "") + "/" + (.conclusion // .state // "")] | join(";")),
          ([.commits[] | select(base_merge($b) | not) | .committedDate] | join(";")), .closedAt // "",
          ([.statusCheckRollup[]? | select((.status != null and .status != "COMPLETED") or .state == "PENDING" or .state == "EXPECTED")] | length)] | @tsv`

// MetaIn is what Meta reads besides the rows. Board, ProjectDir and ReposDir are bash's BOARD,
// PROJECT_DIR and REPOS_DIR, as bash holds them.
type MetaIn struct {
	Store      iface.Store
	Board      string
	ProjectDir string
	ReposDir   string
	// Text is story_text: a story's file on the board, else its last version before a merge deleted
	// it. found says there was one; failed says the read failed, which bash read as no text.
	Text func(slug string) (text []byte, found, failed bool)
	// Host gives the gh that runs in a folder, as `(cd <dir> && gh ...)` does.
	Host func(dir string) iface.CodeHost
	// Cache is GH_CACHE set and not empty: the outcomes-prs.tsv cache is on.
	Cache bool
	// Fresh is GH_FRESH (flow --no-cache): no cached line is read, and what gh answers is still written.
	Fresh bool
	// Stderr gets the line saying the cache could not be written.
	Stderr io.Writer
}

// Meta is outcomes_report's per-story loop over rows, the outcomes rows as text: one line per slug,
// `<slug> <kind> <risk> <prs> <epic> <asked>` tab-separated, each with a newline, the slugs in byte
// order. A slug is a row's second field, as cut -f2 gives it, kept when it matches
// ^[a-z0-9][a-z0-9_-]*$. Its error is a story on the board whose kind or escalated_from cannot be
// read, where set -e stopped bash's loop.
func Meta(rows string, in MetaIn) (string, error) {
	var out strings.Builder
	for _, slug := range metaSlugs(rows) {
		line, err := metaStory(in, rows, slug)
		if err != nil {
			return "", err
		}
		out.WriteString(line)
	}
	return out.String(), nil
}

// metaItem is what metaPRs reads of one story: its slug, its text as $( ) left it, its cache key,
// and whether its PRs may be kept in the cache: metaKeepable, and its text read did not fail, since
// a story whose text could not be read may name a repo gh was not asked in.
type metaItem struct {
	slug, txt, key string
	keep           bool
}

// metaStory is one slug's meta line.
func metaStory(in MetaIn, rows, slug string) (string, error) {
	fm := frontmatter.Reader{Store: in.Store, Board: in.Board, ProjectDir: in.ProjectDir}
	text, found, failed := in.Text(slug)
	if !found || failed {
		text = nil
	}
	// The text as bash's $( ) left it. Every test of it below is of this, never of found.
	txt := metaSub(text)
	item := in.Board + metaStories + slug + metaSuffix
	onBoard := in.Store.IsFile(item)
	var kind, from, status string
	if onBoard {
		var err error
		if kind, err = metaFM(fm, item, metaKind); err != nil {
			return "", err
		}
		if from, err = metaFM(fm, item, metaFrom); err != nil {
			return "", err
		}
		if status, err = metaFM(fm, item, metaStat); err != nil {
			return "", err
		}
	} else {
		kind, from = metaFirst(txt, metaKind), metaFirst(txt, metaFrom)
	}
	if txt != "" && kind == "" {
		kind = metaCode
	}
	if kind == metaLead && from != "" {
		kind = strings.TrimSuffix(from, metaDflt)
	}
	keep := !failed && metaKeepable(onBoard, status)
	prs, asked := metaPRs(in, metaItem{slug: slug, txt: txt, key: metaKey(rows, slug), keep: keep})
	return slug + "\t" + kind + "\t" + metaFirst(txt, metaRisk) + "\t" + prs + "\t" + metaFirst(txt, metaEpic) + "\t" + asked + "\n", nil
}

// metaKeepable reports whether a story's PRs can be kept in the cache: it is off the board, with its
// text or without, or on the board with status blocked. A story on the board in any other status may
// have a build in flight whose PR is not open yet, so it is read every run.
func metaKeepable(onBoard bool, status string) bool {
	return !onBoard || status == metaBlock
}

// metaPRs is a story's PRs field and asked: its cached line when it is keepable, the cache is on and
// fresh is off and a line has its key; otherwise gh's answer, written to the cache once it can no
// longer change (metaSettled), an empty answer included. A story with no repo, or a gh that fails,
// cannot start or runs past metaGHSeconds, has no PRs and asked empty, and nothing is written. asked
// is metaAsked for a story with text, whether its PRs came from gh or the cache.
func metaPRs(in MetaIn, it metaItem) (prs, asked string) {
	if it.txt != "" {
		asked = metaAsked
	}
	if it.keep && in.Cache && !in.Fresh {
		if prs, ok := metaCached(in, it); ok {
			return prs, asked
		}
	}
	dir, err := base.RepoDir(in.Store, in.ProjectDir, in.ReposDir, metaFirst(it.txt, metaRepo))
	if err != nil {
		return "", ""
	}
	got, ok := metaGH(in.Host(dir), it.slug)
	if !ok {
		return "", ""
	}
	prs = metaJoin(got)
	if it.keep && in.Cache && metaSettled(got) {
		metaWrite(in, it, prs)
	}
	return prs, asked
}

// metaGH runs the story's gh pr list and gives its stdout as $( ) leaves it, and whether gh exited 0.
func metaGH(host iface.CodeHost, slug string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), metaGHSeconds*time.Second)
	defer cancel()
	got := host.Run(ctx, "pr", "list", "--head", "story/"+slug, "--state", "all", "--json", metaGHFields, "--jq", metaFilter)
	if got.NoStart != nil || got.CutShort || got.Signal != 0 || got.Exit != 0 {
		return "", false
	}
	return metaSub(got.Stdout), true
}

// metaJoin is `cut -f1-8 | tr '\t' ' ' | paste -sd, -` over gh's lines.
func metaJoin(got string) string {
	lines := strings.Split(got, "\n")
	for i, l := range lines {
		lines[i] = strings.ReplaceAll(metaCut(l, metaPRFields), "\t", " ")
	}
	return strings.Join(lines, ",")
}

// metaCut is cut -f1-n of one line: the line whole when it has no tab, else its first n fields.
func metaCut(line string, n int) string {
	if !strings.Contains(line, "\t") {
		return line
	}
	f := strings.Split(line, "\t")
	return strings.Join(f[:min(n, len(f))], "\t")
}

// metaSettled reports that no line of gh's answer has a PR OPEN or a check pending (its 9th field
// above 0), as awk tests them, so the answer can be cached.
func metaSettled(got string) bool {
	for _, l := range strings.Split(got, "\n") {
		if metaAwkField(l, metaStateField) == metaOpen || metaAwkPositive(metaAwkField(l, metaPendingField)) {
			return false
		}
	}
	return true
}

// metaAwkPositive is awk's `$9 > 0`: a number above 0 when the field looks like one, else the field
// compared to "0" as a string.
func metaAwkPositive(f string) bool {
	t := strings.Trim(f, " \t\n")
	if n, err := strconv.ParseFloat(t, 64); err == nil && strings.Trim(t, "+-.0123456789eE") == "" {
		return n > 0
	}
	return f > "0"
}

// metaCached is the cache's first line with the story's slug and key: its third field, and true. A
// cache that cannot be read, or has no such line, gives false.
func metaCached(in MetaIn, it metaItem) (string, bool) {
	data, err := in.Store.ReadFile(in.ProjectDir + metaCacheName)
	if err != nil {
		return "", false
	}
	for _, l := range metaRecords(data) {
		if metaAwkField(l, 1) == it.slug && metaAwkField(l, 2) == it.key {
			return metaAwkField(l, 3), true
		}
	}
	return "", false
}

// metaWrite makes the cache hold every line of another slug and then the story's `<slug> <key> <prs>`,
// renamed over it as bash's `.$$` file and mv were. When that fails, or the cache is a folder, stderr
// gets metaWarn and the run goes on: a read-only report never fails on a write that only saves a gh call.
func metaWrite(in MetaIn, it metaItem, prs string) {
	cache, slug := in.ProjectDir+metaCacheName, it.slug
	ok := in.Store.MkdirAll(cache[:strings.LastIndexByte(cache, '/')]) == nil
	if ok {
		if info, err := in.Store.Stat(cache); err == nil && info.IsDir() {
			ok = false
		}
	}
	if ok {
		var kept bytes.Buffer
		if data, err := in.Store.ReadFile(cache); err == nil {
			for _, l := range metaRecords(data) {
				if metaAwkField(l, 1) != slug {
					kept.WriteString(l + "\n")
				}
			}
		}
		kept.WriteString(slug + "\t" + it.key + "\t" + prs + "\n")
		ok = in.Store.WriteAtomic(cache, kept.Bytes()) == nil
	}
	if !ok {
		_, _ = fmt.Fprintf(in.Stderr, metaWarn, cache, slug)
	}
}

// metaKey is the cache's key for slug: the newest agents.tsv day among its rows and the rows that
// day, `<day>/<count>`, or "" when it has none. The days compare as strings, as awk compares them.
func metaKey(rows, slug string) string {
	day, n := "", 0
	for _, l := range metaRecords([]byte(metaTrim(rows) + "\n")) {
		if metaAwkField(l, 2) != slug {
			continue
		}
		d := metaAwkField(l, 1)
		if d > day {
			day, n = d, 0
		}
		if d == day {
			n++
		}
	}
	if day == "" {
		return ""
	}
	return day + "/" + strconv.Itoa(n)
}

// metaSlugs is `cut -f2 <<< rows | sort -u` with each slug that does not match
// ^[a-z0-9][a-z0-9_-]*$ dropped. The order is bytes', as sort's in the C locale.
func metaSlugs(rows string) []string {
	var slugs []string
	for _, l := range strings.Split(metaTrim(rows), "\n") {
		s := l
		if f := strings.Split(l, "\t"); len(f) > 1 {
			s = f[1]
		}
		if metaSlug(s) {
			slugs = append(slugs, s)
		}
	}
	slices.Sort(slugs)
	return slices.Compact(slugs)
}

// metaSlug reports whether s matches ^[a-z0-9][a-z0-9_-]*$.
func metaSlug(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		lowerOrDigit := c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
		if !lowerOrDigit && (i == 0 || c != '_' && c != '-') {
			return false
		}
	}
	return s != ""
}

// metaFM is `$(fm <item> <key>)`: fm's value without its trailing newlines, or fm's error.
func metaFM(fm frontmatter.Reader, item, key string) (string, error) {
	out, _, err := fm.FM(item, key)
	if err != nil {
		return "", err
	}
	return metaSub(out), nil
}

// metaFirst is `$(sed -n 's/^<key>: *//p' <<< text | head -1)`: the rest of the text's first line
// that starts `<key>:`, the spaces after the colon dropped, or "".
func metaFirst(text, key string) string {
	for _, l := range strings.Split(text, "\n") {
		if v, ok := strings.CutPrefix(l, key+":"); ok {
			return strings.TrimLeft(v, " ")
		}
	}
	return ""
}

// metaAwkField is awk -F'\t' $n of one record: its n'th tab-separated field, or "".
func metaAwkField(record string, n int) string {
	f := strings.Split(record, "\t")
	if record == "" || n > len(f) {
		return ""
	}
	return f[n-1]
}

// metaRecords is the records awk reads from data: each line without its newline, and a last line
// with none kept.
func metaRecords(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// metaSub is b as bash's $( ) leaves it: its NUL bytes dropped and its trailing newlines cut.
func metaSub(b []byte) string {
	return metaTrim(string(bytes.ReplaceAll(b, []byte{0}, nil)))
}

// metaTrim is s with its trailing newlines cut.
func metaTrim(s string) string { return strings.TrimRight(s, "\n") }
