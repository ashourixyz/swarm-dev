package main

// The variables a report hands down to the reads made under it.
const (
	envReportEnd  = "SWARM_REPORT_END"       // the report's deadline, epoch seconds to the millisecond
	envReportSkip = "SWARM_REPORT_SKIP_FILE" // where a pane read the deadline cut is recorded
)
