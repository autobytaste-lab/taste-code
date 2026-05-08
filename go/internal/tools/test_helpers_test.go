package tools

// Shared helper functions for test files.
// All *_test.go files in this package can use these without redefinition.

func ptrBool(v bool) *bool       { return &v }
func ptrUint64(v uint64) *uint64 { return &v }
func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
