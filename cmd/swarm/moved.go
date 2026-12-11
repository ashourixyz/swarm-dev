package main

// movedFlowFlags are the flags flow reads, which cost's and features' pointers name.
const movedFlowFlags = "flow [--since YYYY-MM-DD] [--until YYYY-MM-DD]"

// movedTarget is where a moved command's numbers are now: the place, and the run that prints it.
type movedTarget struct {
	where, run string
}

// movedTargets are the commands folded into flow, each with the section that now holds its numbers.
var movedTargets = map[string]movedTarget{
	"cost":         {"flow's cost section", movedFlowFlags},
	"features":     {"flow's features section", movedFlowFlags},
	"review-yield": {"flow's reviewers section", movedFlowFlags + " [--epic <slug>]"},
}

func init() {
	for name, t := range movedTargets {
		register(name, entry{needsFrame: true, run: func(c *call) int { return movedCmd(c, name, t) }})
	}
}

// movedCmd is swarm.sh cost, features and review-yield, as bash's moved() was: it prints the one
// line `swarm.sh <name> is now <where>: swarm.sh <run>` and exits 0, whatever its arguments. It
// writes no file but the die file; a stdout that fails to take the line exits 1.
func movedCmd(c *call, name string, t movedTarget) int {
	if _, err := c.stdout.Write([]byte("swarm.sh " + name + " is now " + t.where + ": swarm.sh " + t.run + "\n")); err != nil {
		return c.die(1, name+": writing the line: "+err.Error())
	}
	return 0
}
