package chain

import "testing"

func TestMinFee(t *testing.T) {
	gp := GasPrice{Gas: 1000, Price: Coin{Amount: 1, Denom: "ugnot"}}
	for _, c := range []struct{ gas, want int64 }{
		{10000000, 10000}, // local-addpkg-fee: 1ugnot was refused, 10000ugnot is the minimum
		{4350000, 4350},
		{1001, 2}, // ceil, as std.GasPrice.IsGTE requires
		{1000, 1},
	} {
		if got := gp.MinFee(c.gas); got != c.want {
			t.Errorf("MinFee(%d) = %d, want %d", c.gas, got, c.want)
		}
	}
}

func TestNormalizeHash(t *testing.T) {
	b64 := "RzxiyHt5VfinlZi3wul1rrKxx++DE0bUgS7eS0hwT68="
	for _, in := range []string{
		b64,
		"RzxiyHt5VfinlZi3wul1rrKxx--DE0bUgS7eS0hwT68",                      // base64url, unpadded
		"473c62c87b7955f8a79598b7c2e975aeb2b1c7ef831346d4812ede4b48704faf", // hex
	} {
		if got := NormalizeHash(in); got != b64 {
			t.Errorf("NormalizeHash(%q) = %q", in, got)
		}
	}
}

func TestParseCoin(t *testing.T) {
	c, err := ParseCoin("506300ugnot")
	if err != nil || c.Amount != 506300 || c.Denom != "ugnot" {
		t.Errorf("ParseCoin = %+v, %v", c, err)
	}
	if UgnotOf("1000000ugnot,5foo") != 1000000 {
		t.Errorf("UgnotOf")
	}
	if _, err := ParseCoin("ugnot"); err == nil {
		t.Errorf("ParseCoin(ugnot) should fail")
	}
}
