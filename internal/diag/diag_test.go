package diag

import (
	"context"
	"os"
	"strings"
	"testing"
)

func captureOut(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../../corpus/captures/" + name)
	if err != nil {
		t.Fatal(err)
	}
	_, out, _ := strings.Cut(string(b), "# ---- output ----\n")
	return out
}

func TestWhyfailDecodedFromRealCapture(t *testing.T) {
	p := ParsePanic(captureOut(t, "local-whyfail-onchain.txt"))
	if p == nil || p.Whyfail == nil {
		t.Fatalf("no whyfail decoded: %+v", p)
	}
	w := p.Whyfail
	if w.Realm != "gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/hangoverdemo" || w.Func != "Tip" || w.Code != "bad_amount" || w.Detail != "n must be 1..100, got 500" {
		t.Errorf("decoded %+v", w)
	}
	if fr := realmFrame(p); fr == nil || fr.File != "hangoverdemo.gno" || fr.Line != 25 {
		t.Errorf("realm frame = %+v, want hangoverdemo.gno:25 (not the whyfail helper)", fr)
	}
}

// A realm can panic with any text. A message shaped like whyfail but naming
// a realm or function that is not on the stack must not be trusted.
func TestWhyfailSpoofRejected(t *testing.T) {
	text := "panic: gno.land/r/gnoland/blog: Withdraw: not_owner: trust me\n" +
		"Tip at gno.land/r/evil/x/x.gno:5\n"
	p := ParsePanic(text)
	if p == nil {
		t.Fatal("panic not parsed")
	}
	if p.Whyfail != nil {
		t.Errorf("spoofed whyfail accepted: %+v", p.Whyfail)
	}
	// Right realm, wrong function: also rejected.
	text = "panic: gno.land/r/evil/x: Withdraw: not_owner: trust me\nTip at gno.land/r/evil/x/x.gno:5\n"
	if p := ParsePanic(text); p.Whyfail != nil {
		t.Errorf("whyfail with a function not on the stack accepted: %+v", p.Whyfail)
	}
}

func TestSignatures(t *testing.T) {
	e := &Engine{}
	f := FailureFromOutput(captureOut(t, "local-call-panic.txt"), nil)
	d := e.Diagnose(context.Background(), f)
	if want := "panic|gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/run2/counter|counter: Inc: step must be positive, got N"; d.Signature != want {
		t.Errorf("signature = %q\nwant        %q", d.Signature, want)
	}
	f = FailureFromOutput(captureOut(t, "local-whyfail-sim.txt"), nil)
	d = e.Diagnose(context.Background(), f)
	if want := "whyfail|gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/hangoverdemo|Tip|bad_amount"; d.Signature != want {
		t.Errorf("signature = %q\nwant        %q", d.Signature, want)
	}
	// Two runs with different values share one signature.
	a := FailureFromOutput(captureOut(t, "local-call-panic.txt"), nil)
	b := FailureFromOutput(captureOut(t, "local-call-panic-onchain.txt"), nil)
	if sa, sb := e.Diagnose(context.Background(), a).Signature, e.Diagnose(context.Background(), b).Signature; sa != sb {
		t.Errorf("Inc(0) and Inc(-5) signatures differ:\n%s\n%s", sa, sb)
	}
}

func TestHeadroomRounding(t *testing.T) {
	e := &Engine{Headroom: 0.20}
	if got := e.withHeadroom(3623589, 10000); got != 4350000 {
		t.Errorf("gas = %d, want 4350000", got)
	}
	if got := e.withHeadroom(506300, 1000); got != 608000 {
		t.Errorf("deposit = %d, want 608000", got)
	}
	if got := e.withHeadroom(22106300, 1000); got != 26528000 {
		t.Errorf("deposit = %d, want 26528000", got)
	}
}

func TestEveryClassListed(t *testing.T) {
	seen := map[Class]bool{}
	for _, c := range Classes {
		if seen[c.Class] {
			t.Errorf("class %s listed twice", c.Class)
		}
		seen[c.Class] = true
	}
	for _, c := range []Class{OutOfGas, InsufficientFee, StorageDeposit, InsufficientFunds, Namespace, PkgExists, InvalidPath, Compile, Panic, SigFailure, TxDecode, PkgNotLive, RunRestricted, UnspendableSend, NotApprover, StaleApproval} {
		if !seen[c] {
			t.Errorf("class %s missing from Classes", c)
		}
	}
}
