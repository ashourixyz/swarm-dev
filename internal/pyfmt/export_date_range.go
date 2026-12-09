package pyfmt

// ErrDateRange is Python's OverflowError for an astimezone() that leaves years 1..9999, the one
// error LocalDate gives that is no ValueError, so a section can tell the two apart.
const ErrDateRange = timeOutOfRange
