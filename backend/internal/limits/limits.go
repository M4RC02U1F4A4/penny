// Package limits is how much one user may have, and how much one export
// document may carry: generous bounds, far above what a person keeps by
// hand, that keep every list, report and import of a user within a
// reasonable amount of work and memory.
package limits

// Rows one user may have, and one export document (which is one user's
// data) may carry. Categories count the system ones.
const (
	Accounts   = 500
	Categories = 1_000
	Merchants  = 10_000
	Series     = 1_000
)

// Tokens is how many API tokens one user may have.
const Tokens = 100

// Rows of the other sections of an export document.
const (
	Valuations   = 100_000
	Transactions = 200_000
	Transfers    = 100_000
	Occurrences  = 200_000
)
