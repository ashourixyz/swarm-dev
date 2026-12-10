package sections

import "github.com/redscaresu/swarm-dev/internal/iface"

// flowRunSkip is the name flow never runs as a section: the Python runner's own flow_<name>.py name,
// bin/lib/flow_report.py, which its glob of flow_*.py found beside the sections.
const flowRunSkip = "report"

// FlowNames returns the sections a flow run runs, as bin/lib/flow_report.py, the Python runner, picked
// them: given, as given, repeats and all, or with none given, flow's markers under home in name order.
// Either way it leaves out every report. A name is never split, on a comma or anything else: bash splits the names
// into words before they reach here.
func FlowNames(store iface.Store, home string, given []string) ([]string, error) {
	names := given
	if len(names) == 0 {
		var err error
		if names, err = Markers(store, home, FlowRunner); err != nil {
			return nil, err
		}
	}
	kept := make([]string, 0, len(names))
	for _, n := range names {
		if n != flowRunSkip {
			kept = append(kept, n)
		}
	}
	return kept, nil
}

// RunFlow runs flow's sections names through Run's rules, each with in, whose Args are the context
// arguments, the values of FlowKeys, that each section reads with ReadFlow. A name with no section
// prints `error: <name>: no flow section <name>` under its heading, and the rest still run. RunFlow
// returns 1 when any section failed, else 0.
func RunFlow(names []string, in Input) int {
	return runNames(FlowRunner, names, in, flowRunMissing)
}

// flowRunMissing is the error line of a flow section name that has none.
func flowRunMissing(name string) string {
	return "no flow section " + name
}
