package loop

import (
	"context"
	"fmt"
	"strings"

	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/internal/diag"
)

// PkgStatus says whether a package is live, parked (inert) or absent, and why
// (`hangover pkg`).
func PkgStatus(ctx context.Context, e *diag.Engine, path string) (diag.Diagnosis, error) {
	if e.Chain == nil {
		return diag.Diagnosis{}, fmt.Errorf("hangover pkg reads the chain; drop --offline")
	}
	// Reuse the not-live rule by presenting a synthetic call failure.
	meta, proof, err := e.Chain.PkgMeta(ctx, path)
	if err != nil {
		return diag.Diagnosis{}, err
	}
	if meta.Status == "live" {
		return diag.Diagnosis{Class: diag.Success, Label: diag.Verified, Title: "the package is live",
			Explanation: fmt.Sprintf("%s is live (creator %s).", path, meta.Creator), Fix: "Nothing to fix.",
			Facts: []diag.Fact{{Text: path + " is live", Proof: &proof}}, Input: diag.InputSummary{Origin: "pkg", PkgPath: path}}, nil
	}
	f := diag.Failure{Origin: "pkg", Text: "unexpected node with location " + path + ":0:0", Msg: &chain.Msg{PkgPath: path}}
	d := e.Diagnose(ctx, f)
	d.Facts = d.Facts[1:] // drop the synthetic "the node failed with" fact
	switch meta.Status {
	case "absent":
		d.Explanation = path + " does not exist: nothing was ever deployed or parked there."
		d.Fix = "Deploy it, or check the path."
	case "inert":
		d.Explanation = strings.Replace(d.Explanation, "You called "+path+", but that package is parked", path+" is parked", 1)
	}
	return d, nil
}
