// Package limits is how much of each kind of row one export document may
// carry: generous bounds, far above what a person keeps by hand, that keep
// the work and the memory of one import within reason.
package limits

// Rows of each section of an export document.
const (
	Accounts     = 500
	Categories   = 1_000
	Merchants    = 10_000
	Valuations   = 100_000
	Transactions = 200_000
	Transfers    = 100_000
	Series       = 1_000
	Occurrences  = 200_000
)
