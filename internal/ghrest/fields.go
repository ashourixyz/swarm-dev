package ghrest

import "strings"

// A field map gives, for each --json field gh has, the jq that reads it from one REST object. A field
// in no map has no form here: it needs a second call, or its value differs in a way one call cannot
// show.

// RowFields are the fields of a PR that a row of GET repos/<o>/<r>/pulls has, and so a PR's own
// endpoint too. merged_at tells a merged PR, since a list row has no merged. Before the merge,
// merge_commit_sha is the test merge, where GraphQL's mergeCommit is null. head.repo is null once the
// fork is deleted.
var RowFields = map[string]string{
	"number":            `.number`,
	"title":             `.title`,
	"state":             `(if .merged_at then "MERGED" else (.state | ascii_upcase) end)`,
	"headRefOid":        `.head.sha`,
	"headRefName":       `.head.ref`,
	"baseRefName":       `.base.ref`,
	"body":              `(.body // "")`,
	"url":               `.html_url`,
	"createdAt":         `.created_at`,
	"updatedAt":         `.updated_at`,
	"isDraft":           `.draft`,
	"isCrossRepository": `(.head.repo == null or .head.repo.full_name != .base.repo.full_name)`,
	"mergeCommit":       `(if .merged_at and .merge_commit_sha then {oid: .merge_commit_sha} else null end)`,
}

// PROnlyFields are the fields that GET repos/<o>/<r>/pulls/<n> has and a list row lacks.
var PROnlyFields = map[string]string{
	"changedFiles": `.changed_files`,
	"mergeable":    `(if .mergeable == null then "UNKNOWN" elif .mergeable then "MERGEABLE" else "CONFLICTING" end)`,
}

// RepoFields are the fields of GET repos/<o>/<r>. REST leaves the merge methods out for a login that
// cannot push to the repo, where GraphQL gives them, so a missing one fails the filter. REST names a
// default branch for an empty repo too, which has none, so a size of 0, as an empty one has, fails it.
var RepoFields = map[string]string{
	"nameWithOwner":      `.full_name`,
	"defaultBranchRef":   `(if (.size // 0) == 0 then error("the repo may be empty") else {name: .default_branch} end)`,
	"squashMergeAllowed": `(if .allow_squash_merge == null then error("no allow_squash_merge") else .allow_squash_merge end)`,
	"mergeCommitAllowed": `(if .allow_merge_commit == null then error("no allow_merge_commit") else .allow_merge_commit end)`,
	"rebaseMergeAllowed": `(if .allow_rebase_merge == null then error("no allow_rebase_merge") else .allow_rebase_merge end)`,
}

// Object is the jq of an object with each of names, --json's comma-separated list, read by the first
// of maps that has it. It is false when a name is in none of them.
func Object(names string, maps ...map[string]string) (string, bool) {
	var fields []string
	for name := range strings.SplitSeq(names, ",") {
		read := ""
		for _, m := range maps {
			if read = m[name]; read != "" {
				break
			}
		}
		if read == "" {
			return "", false
		}
		fields = append(fields, name+": "+read)
	}
	return "{" + strings.Join(fields, ", ") + "}", true
}
