---
kind: code
status: ready
epic: gh-api-switch
depends_on: []
touches: [internal/ghrest/ghrest.go, internal/ghrest/fields.go, internal/ghrest/ghrest_test.go, internal/ghrest/testdata/]
estimate_lines: 290
easy: false
---

# A translator gives a gh read of a PR, a PR list or a repo its REST form

A new pure package, internal/ghrest: gh's arguments in, the arguments of one `gh api` call out, or "not known". It runs nothing. gh-shim-rest makes the shim use it, and gh-rest-open-prs uses its field map, so export that too.

- The module has no jq, so the call is `api <path> --jq '<GraphQL-shaped object> | <the caller's own filter>'`, and gh's jq does the work. With no caller filter the object is the answer.
- Reads: `pr view <number or PR URL>`, `repo view [<repo>]` and `pr list`, each with `--json`. The repo comes from `-R`/`--repo`, the PR URL, or the repo the caller of this package passes in for a call that names none. With none of the three the read is "not known". Never use gh's `{owner}/{repo}`: with an origin on another host, `gh pr view` asks that host and `gh api` asks github.com for the same name (checked with gh 2.107.0). `-R` takes owner/repo, github.com/owner/repo, an https URL and a git@ URL, as the sites pass origins.
- Branch names are data. Put one into the jq text as a JSON string literal and into the path URL-escaped. Nothing goes through a shell: the result is an argument list. The caller's own filter is passed on as the code it is, unchanged.
- Fields: the maps at docs/reference-models.md:383, :416 and :445, plus `number` and `title`. `mergeCommit` is null until the PR is merged, since REST gives the test merge there. `MERGED` comes from `merged_at`, which a list row has too. `isCrossRepository` is true when `head.repo` is null. A null `body` becomes an empty string, as GraphQL gives it.
- `pr list`: `--state`, `--head` and `--limit` (gh's default is 30). `--state open --head b` reads the open list and keeps `head.ref == b`, so a fork's PR matches as it does in gh. `--head` with any other state is "not known": REST's `head=` matches no fork, so the answer could differ.
- One page only: at 100 rows the filter calls jq's `error`, so the call fails and the caller runs the original. Never give a cut list.
- Anything else is "not known": a field that needs a second call or that no list row has (`statusCheckRollup`, `commits`, `files`, `reviews`, `reviewDecision`; `mergeable` and `changedFiles` on a list), `autoMergeRequest` (its nested names differ), a branch name for `pr view`, `--author`, `--search`, `--web`, `--template`, a host other than github.com in the arguments or in `GH_HOST`, a `GH_REPO` that is set, a missing or malformed value, `--`, or any flag it does not list.
- Read each form once against a real PR with gh, read-only, and put both answers in the PR body. This repo's last 100 closed PRs hold no closed-unmerged one and no fork's, so take those two from a public repo such as cli/cli, and trim their fixtures to the fields read.

**Done when:**

- A table test runs the built filter through jq (as cmd/swarm/moved_merge_gates_test.go:442 does) over a REST fixture and gets the GraphQL fixture's answer: `pr view` and `pr list` on an open, a merged, a closed and a fork's PR, one with a deleted fork, and `repo view`. Take `MERGED` from `state` alone, or drop the null `head.repo` case, and it goes red.
- The arguments of every single-call site in docs/reference-models.md's groups give a REST call, and each kind listed as not known gives none. Accept `statusCheckRollup` and it goes red.
- A fixture of 100 rows makes jq exit non-zero. Remove the page check and it goes red.
- The PR body shows both real answers for each of the four kinds of PR.
- A test with branch names that hold a quote, a backslash, `&`, `#`, `$(x)` and `|`: the built arguments are the exact ones expected, and the filter run through jq keeps only that branch. Join the name into the jq text raw and it goes red.
- A fixture with a null body gives an empty string, and one with an enabled auto-merge is "not known" when `autoMergeRequest` is asked for.
- A read that names no repo, with none passed in, is "not known", and no built argument ever holds `{owner}`. Fall back to the placeholder and it goes red.
