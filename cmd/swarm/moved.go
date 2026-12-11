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

// movedLessonsTarget is where lessons' recurring kinds are now.
var movedLessonsTarget = movedTarget{"outcomes' recurring block", "outcomes [--since YYYY-MM-DD]"}

// movedLessonsUsage is lessons' usage line.
const movedLessonsUsage = "usage: swarm.sh lessons [--all]"

func init() {
	for name, t := range movedTargets {
		register(name, entry{needsFrame: true, run: func(c *call) int { return movedCmd(c, name, t) }})
	}
	register("lessons", entry{needsFrame: true, run: movedLessons})
}

// movedLessons is swarm.sh lessons, folded into outcomes' recurring block: with no argument or exactly
// --all it prints movedCmd's line and exits 0; anything else dies with its usage line and exit 1, as
// bash's dispatch arm did.
func movedLessons(c *call) int {
	if len(c.args) > 1 || (len(c.args) == 1 && c.args[0] != "--all") {
		return c.die(1, movedLessonsUsage)
	}
	return movedCmd(c, "lessons", movedLessonsTarget)
}

// movedCmd is swarm.sh cost, features and review-yield, as bash's moved() was, and lessons once
// movedLessons has checked its arguments: it prints the one line
// `swarm.sh <name> is now <where>: swarm.sh <run>` and exits 0, whatever its arguments. It writes no
// file but the die file; a stdout that fails to take the line exits 1.
func movedCmd(c *call, name string, t movedTarget) int {
	if _, err := c.stdout.Write([]byte("swarm.sh " + name + " is now " + t.where + ": swarm.sh " + t.run + "\n")); err != nil {
		return c.die(1, name+": writing the line: "+err.Error())
	}
	return 0
}
