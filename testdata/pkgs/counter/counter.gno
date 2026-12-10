package counter

import "strconv"

var (
	owner address
	count int
)

func init() {
	owner = address("g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr")
}

// Inc adds n to the counter. It refuses non-positive steps.
func Inc(cur realm, n int) int {
	if n <= 0 {
		panic("counter: Inc: step must be positive, got " + strconv.Itoa(n))
	}
	count += n
	return count
}

// Reset can only be called by the owner.
func Reset(cur realm) {
	if cur.Previous().Address() != owner {
		panic("counter: Reset: caller is not the owner")
	}
	count = 0
}

func Render(_ string) string { return "count: " + strconv.Itoa(count) }
