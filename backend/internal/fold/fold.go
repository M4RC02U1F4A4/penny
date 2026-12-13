// Package fold turns text into the form searches compare: without accents
// and in lower case, every letter's (issue #230). It is the same rule as
// the interface's fold (frontend/src/lib/search.tsx): canonical
// decomposition, combining marks removed, lower case.
package fold

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// String returns s folded: "Caffè" and "CAFFÈ" both become "caffe".
func String(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
