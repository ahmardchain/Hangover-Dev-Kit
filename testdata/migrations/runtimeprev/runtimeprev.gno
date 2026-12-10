package runtimeprev

import "chain/runtime"

func Who(cur realm) address {
	return runtime.PreviousRealm().Address()
}
