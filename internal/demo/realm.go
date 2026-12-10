package demo

// benchSource is a small realm in the shape of the Onyx rubricbench case:
// FillDummies grows on-chain state, so a tiny -max-deposit is rejected with
// the storage-deposit error WhyFail classifies.
const benchSource = `package bench

import "strings"

// rows is the state FillDummies grows on purpose.
var rows []string

// FillDummies appends n fixed-size strings.
func FillDummies(cur realm, n int) int {
	for i := 0; i < n; i++ {
		rows = append(rows, strings.Repeat("x", 256))
	}
	return len(rows)
}
`

func gnomod(pkgPath string) string {
	return "module = \"" + pkgPath + "\"\ngno = \"0.9\"\n"
}
