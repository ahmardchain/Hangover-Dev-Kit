package fix

import (
	"context"
	"io"
	"os"
	osexec "os/exec"
	"strings"
	"testing"

	"github.com/ahmardchain/hangover/internal/diag"
	"github.com/ahmardchain/hangover/internal/gnokey"
)

func realSim(t *testing.T) string {
	b, err := os.ReadFile("../../corpus/captures/local-simulate-only.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, out, _ := strings.Cut(string(b), "# ---- output ----\n")
	return out
}

// The user's under-sized deploy is measured with the real simulation output
// captured from a local node, then sized: gas × 1.2 rounded to 10k, fee at the
// printed gas price, deposit × 1.2 rounded to 1000.
func TestSizesFromRealSimulation(t *testing.T) {
	var calls [][]string
	exec := func(ctx context.Context, argv []string, stdin io.Reader) (string, error) {
		calls = append(calls, argv)
		return realSim(t), nil
	}
	argv := gnokey.SplitShell(`gnokey maketx addpkg -pkgpath gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/run5/counter -pkgdir testdata/pkgs/counter -gas-fee 1000ugnot -gas-wanted 1000000 -max-deposit 1000ugnot -chainid hangover-local -remote http://127.0.0.1:26657 hangover-test`)
	res, err := Run(context.Background(), argv, Options{Engine: &diag.Engine{}, Exec: exec, Stderr: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("exec called %d times, want 1 (simulation only, no broadcast)", len(calls))
	}
	sim := strings.Join(calls[0], " ")
	if !strings.Contains(sim, "-simulate only") || strings.Contains(sim, "-max-deposit") {
		t.Errorf("simulation argv = %q", sim)
	}
	if res.GasUsed != 3623647 || res.StorageFee != 506300 {
		t.Errorf("measured %d gas / %d ugnot", res.GasUsed, res.StorageFee)
	}
	if res.GasWanted != 4350000 || res.GasFee != 4350 || res.MaxDeposit != 608000 {
		t.Errorf("sized gas %d fee %d deposit %d, want 4350000 4350 608000", res.GasWanted, res.GasFee, res.MaxDeposit)
	}
	c := gnokey.ParseCommand(res.Argv)
	for k, want := range map[string]string{"gas-wanted": "4350000", "gas-fee": "4350ugnot", "max-deposit": "608000ugnot", "chainid": "hangover-local"} {
		if v, _ := c.Get(k); v != want {
			t.Errorf("-%s = %q, want %q", k, v, want)
		}
	}
	if res.Argv[len(res.Argv)-1] != "hangover-test" {
		t.Errorf("key name not last: %q", res.Argv)
	}
}

// A simulation that fails for a reason sizing cannot fix comes back as a
// diagnosis, and nothing is broadcast even with Send.
func TestSimulationFailureIsDiagnosed(t *testing.T) {
	b, err := os.ReadFile("../../corpus/captures/local-addpkg-exists.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, out, _ := strings.Cut(string(b), "# ---- output ----\n")
	n := 0
	exec := func(ctx context.Context, argv []string, stdin io.Reader) (string, error) { n++; return out, nil }
	argv := gnokey.SplitShell(`gnokey maketx addpkg -pkgpath gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/run2/counter -pkgdir testdata/pkgs/counter -gas-fee 10000ugnot -gas-wanted 10000000 hangover-test`)
	res, err := Run(context.Background(), argv, Options{Engine: &diag.Engine{}, Exec: exec, Send: true, Stderr: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if res.Diagnosis == nil || res.Diagnosis.Class != diag.PkgExists {
		t.Fatalf("diagnosis = %+v", res.Diagnosis)
	}
	if n != 1 || res.Sent != "" {
		t.Errorf("exec ran %d times, sent %q: must not broadcast after a failed simulation", n, res.Sent)
	}
}

func TestRejectsNonMaketx(t *testing.T) {
	if _, err := Run(context.Background(), []string{"gnokey", "list"}, Options{Engine: &diag.Engine{}}); err == nil {
		t.Error("gnokey list accepted")
	}
}

func TestGnokeyMissing(t *testing.T) {
	argv := strings.Fields("gnokey maketx call -pkgpath gno.land/r/demo/x -func F -gas-fee 1000ugnot -gas-wanted 1000000 -chainid onyx-1 mykey")
	exec := func(ctx context.Context, argv []string, stdin io.Reader) (string, error) {
		return "", &osexec.Error{Name: argv[0], Err: osexec.ErrNotFound}
	}
	_, err := Run(context.Background(), argv, Options{Engine: &diag.Engine{}, Exec: exec, Stderr: io.Discard})
	if err == nil || !strings.Contains(err.Error(), "not installed or not on PATH") || !strings.Contains(err.Error(), "gno.land/cmd/gnokey@v1.8.1-rc.1") {
		t.Fatalf("want a gnokey-not-found error, got %v", err)
	}
}
