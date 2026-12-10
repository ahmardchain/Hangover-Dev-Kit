package gnokey

import (
	"os"
	"strings"
	"testing"
)

func capture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../../corpus/captures/" + name)
	if err != nil {
		t.Fatal(err)
	}
	_, out, _ := strings.Cut(string(b), "# ---- output ----\n")
	return out
}

func TestParseOutputSimulateOnly(t *testing.T) {
	o := ParseOutput(capture(t, "local-simulate-only.txt"))
	if !o.OK || !o.Simulated {
		t.Errorf("OK=%v Simulated=%v, want both", o.OK, o.Simulated)
	}
	if o.GasUsed != 3623647 || o.GasWanted != 10000000 {
		t.Errorf("gas used/wanted = %d/%d", o.GasUsed, o.GasWanted)
	}
	if o.StorageDelta != 5063 || o.StorageFee != 506300 {
		t.Errorf("storage = %d bytes / %d ugnot", o.StorageDelta, o.StorageFee)
	}
	if o.Estimated != 3623647 || o.Suggested != 3804830 || o.SuggestedFee != 3805 || o.GasPrice != "1ugnot/1000gas" {
		t.Errorf("estimate = %d/%d/%d/%q", o.Estimated, o.Suggested, o.SuggestedFee, o.GasPrice)
	}
}

func TestParseOutputOnChainFailure(t *testing.T) {
	o := ParseOutput(capture(t, "local-addpkg-oog-onchain.txt"))
	if o.OK || o.Simulated {
		t.Errorf("OK=%v Simulated=%v, want neither", o.OK, o.Simulated)
	}
	if o.TxHash != "mX7SZsaOGLO7gzeRLfHYiMaIOgRpgIJ8jRA/GomrtAo=" || o.Height != 26 {
		t.Errorf("hash/height = %q/%d", o.TxHash, o.Height)
	}
	if o.GasUsed != 1549179 {
		t.Errorf("gas used = %d", o.GasUsed)
	}
}

func TestDetailTakesDeepestMessage(t *testing.T) {
	d := Detail(capture(t, "local-addpkg-fee.txt"))
	want := "insufficient fees; got: {Gas-Wanted: 10000000, Gas-Fee 1ugnot}, fee required: 1ugnot/1000gas as block gas price"
	if d != want {
		t.Errorf("Detail = %q\nwant      %q", d, want)
	}
}

func TestCommandRoundTrip(t *testing.T) {
	argv := SplitShell(`gnokey maketx call -pkgpath gno.land/r/x/y -func Add -args 'a b' -args "it's" -gas-fee 1ugnot -gas-wanted 100 -remote https://rpc.onyx.testnets.gno.land:443 mykey`)
	c := ParseCommand(argv)
	if c.Kind() != "call" {
		t.Fatalf("Kind = %q", c.Kind())
	}
	if v, _ := c.Get("pkgpath"); v != "gno.land/r/x/y" {
		t.Errorf("pkgpath = %q", v)
	}
	c.Set("gas-wanted", "4350000")
	c.Set("max-deposit", "608000ugnot")
	c.Del("remote")
	got := strings.Join(c.Argv(), "\x00")
	for _, want := range []string{"-gas-wanted\x004350000", "-max-deposit\x00608000ugnot", "-args\x00a b", "-args\x00it's"} {
		if !strings.Contains(got, want) {
			t.Errorf("argv lacks %q: %q", want, c.Argv())
		}
	}
	if strings.Contains(got, "-remote") {
		t.Errorf("-remote not deleted: %q", c.Argv())
	}
	if last := c.Argv()[len(c.Argv())-1]; last != "mykey" {
		t.Errorf("key name moved: last arg %q", last)
	}
	// String() must re-parse to the same argv (it is what users paste).
	if again := ParseCommand(SplitShell(strings.ReplaceAll(c.String(), "\\\n", " "))).Argv(); strings.Join(again, "\x00") != got {
		t.Errorf("String() does not round-trip:\n%q\n%q", again, c.Argv())
	}
}
