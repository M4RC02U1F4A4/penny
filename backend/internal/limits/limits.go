// Package limits is how much one user may have, and how much one export
// document may carry: generous bounds, far above what a person keeps by
// hand, that keep every list, report and import of a user within a
// reasonable amount of work and memory. It also holds the shape of the
// values both the API and the import accept: the length of a text, the
// form of a colour or an icon.
package limits

import (
	"regexp"
	"unicode/utf8"
)

// Rows one user may have, and one export document (which is one user's
// data) may carry. Categories count the system ones.
const (
	Accounts   = 500
	Categories = 1_000
	Merchants  = 10_000
	Series     = 1_000
	Budgets    = 2_000
	Events     = 1_000
	Goals      = 500
)

// BudgetAmounts is how many amounts the history of one budget may have:
// a change a month for fifty years.
const BudgetAmounts = 600

// SplitParts is how many parts one split payment may have.
const SplitParts = 50

// OwedShares is how many shares others owe back one expense may have
// (issue #200), and how many one receipt may close.
const OwedShares = 50

// PushSubscriptions is how many devices one user may receive notifications
// on (issue #156).
const PushSubscriptions = 20

// The years a budget may start or end in, and the longest custom budget
// in days (five years): a budget's figures walk its periods, and its pace
// lists the payments of the series over its current period.
const (
	BudgetFirstYear  = 1970
	BudgetLastYear   = 2200
	BudgetCustomDays = 1830
)

// Tokens is how many API tokens one user may have.
const Tokens = 100

// Rows of the other sections of an export document.
const (
	Valuations   = 100_000
	Transactions = 200_000
	Transfers    = 100_000
	Occurrences  = 200_000
	GoalMoves    = 100_000
)

// Lengths of texts: names, descriptions and notes in characters, external
// ids in bytes.
const (
	NameLength        = 60
	DescriptionLength = 200
	NoteLength        = 2000
	ExternalIDLength  = 200
)

// MaxEveryN is the longest interval of a recurring series, in its units.
const MaxEveryN = 1000

var (
	colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	iconPattern  = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
)

// ValidName is a name of an account, category, merchant or token: not
// empty, at most NameLength characters.
func ValidName(s string) bool { return s != "" && utf8.RuneCountInString(s) <= NameLength }

// TooLong reports a text of more than max characters.
func TooLong(s string, max int) bool { return utf8.RuneCountInString(s) > max }

// ValidExternalID is an external id of 1 to ExternalIDLength bytes.
func ValidExternalID(s string) bool { return s != "" && len(s) <= ExternalIDLength }

// ValidColor is a colour as #rrggbb.
func ValidColor(s string) bool { return colorPattern.MatchString(s) }

// ValidIcon is an icon name: lowercase letters, digits and dashes.
func ValidIcon(s string) bool { return iconPattern.MatchString(s) }
