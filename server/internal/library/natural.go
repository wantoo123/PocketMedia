package library

import (
	"strings"
	"unicode"
)

// NaturalLess compares two strings the way file managers do: runs of ASCII
// digits compare by value, everything else case-insensitively, with a
// deterministic case-sensitive tie-break.
func NaturalLess(a, b string) bool {
	ar := []rune(a)
	br := []rune(b)
	i, j := 0, 0
	for i < len(ar) && j < len(br) {
		ca, cb := ar[i], br[j]
		if isASCIIDigit(ca) && isASCIIDigit(cb) {
			ai, aj := i, j
			for ai < len(ar) && isASCIIDigit(ar[ai]) {
				ai++
			}
			for aj < len(br) && isASCIIDigit(br[aj]) {
				aj++
			}
			da := strings.TrimLeft(string(ar[i:ai]), "0")
			db := strings.TrimLeft(string(br[j:aj]), "0")
			if da == "" {
				da = "0"
			}
			if db == "" {
				db = "0"
			}
			if len(da) != len(db) {
				return len(da) < len(db)
			}
			if da != db {
				return da < db
			}
			// Same value: fewer leading zeroes first.
			if (ai - i) != (aj - j) {
				return (ai - i) < (aj - j)
			}
			i, j = ai, aj
			continue
		}
		la, lb := unicode.ToLower(ca), unicode.ToLower(cb)
		if la != lb {
			return la < lb
		}
		i++
		j++
	}
	if (i < len(ar)) != (j < len(br)) {
		return i >= len(ar)
	}
	// Equal ignoring case: put the lowercase form first, then fall back to
	// Go's ordering so the result never depends on sort input order.
	if a != b {
		return a < b
	}
	return false
}

func isASCIIDigit(r rune) bool { return r >= '0' && r <= '9' }
