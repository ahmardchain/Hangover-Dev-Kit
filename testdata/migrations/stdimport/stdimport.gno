package stdimport

import "std"

func Who(cur realm) address {
	return std.PreviousRealm().Address()
}
