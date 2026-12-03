package strings

import (
	"strings"
)

// AnyContainSubstring checks if b is a substring of any element of a.
// A trailing "\n" is appended to each element so expected values ending
// in a newline still match (preserves the original fmt.Sprintln behavior).
func AnyContainSubstring(a []string, b string) bool {
	for _, s := range a {
		if strings.Contains(s+"\n", b) {
			return true
		}
	}
	return false
}
