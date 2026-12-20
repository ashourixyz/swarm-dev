package storyprs

import "github.com/redscaresu/swarm-dev/internal/frontmatter"

// Words is bash's pr_words: a prs: value's URLs, split as frontmatter.PRWords splits it, in its order.
// Each URL is as the story spells it, its case and leading zeroes kept, where Match compares canon's
// spelling: review --head compares exact URLs. One thing bash did is left out: it matched a word with a
// *, a ? or a [ against the files in its folder, and no PR URL holds one.
func Words(value string) []string { return frontmatter.PRWords(value) }
