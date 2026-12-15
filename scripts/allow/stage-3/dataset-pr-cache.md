---
story: dataset-pr-cache
kind: stage
---

# dataset takes a merged story's PRs from outcomes' read

dataset no longer runs its own `gh pr list --head story/<slug> --state merged` for a merged story.
outcomes' one PR list of each story already holds each merged PR's URL, merge time, merge commit and headlines, and hands them on.
So each fixture that runs dataset drops those calls from its calls, and their lines from the gh shim's .swarm/gh-calls.tsv.
Nothing else differs: the fixtures' outcomes answers carry the same merge commit and headlines as their merged lists, so both trees write the same dataset.jsonl.

## dataset file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
```

## dataset calls:fg

```diff
-gh pr list --head story/alpha --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
-gh pr list --head story/beta --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
-gh pr list --head story/delta --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
-gh pr list --head story/gamma --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
-gh pr list --head story/outcomes-story-with-a-name-past-thirty-two --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
```

## dataset_kept file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
```

## dataset_kept calls:fg

```diff
-gh pr list --head story/alpha --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
-gh pr list --head story/beta --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
-gh pr list --head story/delta --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
-gh pr list --head story/gamma --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
-gh pr list --head story/outcomes-story-with-a-name-past-thirty-two --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
```

## dataset_skips file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
```

```diff
 <time>	-	swarm.sh dataset	auth status	rest	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
```

## dataset_skips calls:fg

```diff
-gh pr list --head story/alpha --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
-gh pr list --head story/beta --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
```

```diff
-gh pr list --head story/outcomes-story-with-a-name-past-thirty-two --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
```

## dataset_empty_text file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
```

## dataset_empty_text calls:fg

```diff
-gh pr list --head story/alpha --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
-gh pr list --head story/beta --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
-gh pr list --head story/outcomes-story-with-a-name-past-thirty-two --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
```

## dataset_cmd_body file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
 <time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
-<time>	-	swarm.sh dataset	pr list	graphql	-	0
```

## dataset_cmd_body calls:fg

```diff
-gh pr list --head story/alpha --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
-gh pr list --head story/beta --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
-gh pr list --head story/delta --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
-gh pr list --head story/gamma --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
-gh pr list --head story/outcomes-story-with-a-name-past-thirty-two --state merged --json url\,mergedAt\,mergeCommit\,commits --jq .\[\]\ \|\ \[.url\,\ .mergedAt\,\ .mergeCommit.oid\ //\ \"\"\,\ \(\[.commits\[\].messageHeadline\ \|\ gsub\(\"\[\\t\\n\\r\]\"\;\ \"\ \"\)\]\ \|\ join\(\"\\u0001\"\)\)\]\ \|\ @tsv
```

