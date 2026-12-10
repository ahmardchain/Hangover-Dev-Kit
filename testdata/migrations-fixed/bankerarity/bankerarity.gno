package bankerarity

import "chain/banker"

func Pay(cur realm, to address) {
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	_ = b
}
