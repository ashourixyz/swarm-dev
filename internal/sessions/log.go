package sessions

// Log is the lines of session sid's log, the first path glob gives for Projects/*/<sid>.jsonl, both
// taken as patterns as LoginExpired takes them, read as Python's text mode reads it with
// errors="replace". False for a sid of "", no log, or a log that cannot be read. internal/bgtasks
// reads a session's background tasks from it.
func (s Sessions) Log(sid string) ([]string, bool) {
	if sid == "" {
		return nil, false
	}
	return s.firstLog(pyJoin(s.Projects, "*", sid+liveSuffix))
}

// LogTime is text's first 19 characters as epoch seconds, read as time.strptime's
// %Y-%m-%dT%H:%M:%S and calendar.timegm read them, as UTC. False where strptime raises: a field out of
// its range, a day the month lacks, or text left over. As cutTime, it takes ASCII digits alone.
func LogTime(text string) (int64, bool) {
	return readTime(firstChars(text, sinceLength))
}
