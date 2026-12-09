package pyfmt

// ErrDateRange is Python's OverflowError for an astimezone() that leaves years 1..9999, for a
// section that reads a time's local day and must tell that error from a ValueError.
const ErrDateRange = timeOutOfRange
