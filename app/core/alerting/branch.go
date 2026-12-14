package alerting

import "strings"

// NormalizeBranchId is the one spelling of a Branch id that is stored and
// matched: surrounding whitespace is dropped so "B1 " and "B1" are the same
// Branch. Case is kept, because stored ids already match case-sensitively.
// A blank result means no Branch was given.
func NormalizeBranchId(branchId string) string {
	return strings.TrimSpace(branchId)
}
