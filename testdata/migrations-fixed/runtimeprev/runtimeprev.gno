package runtimeprev

func Who(cur realm) address {
	return cur.Previous().Address()
}
