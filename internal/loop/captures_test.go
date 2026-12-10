package loop

import (
	"os"
	"strings"
	"testing"
)

// The dev-loop captures are real runs against Onyx (scripts/capture.sh wrote
// them; the tx hashes are on chain). This pins what each one shows.
func TestOnyxLoopCaptures(t *testing.T) {
	for name, want := range map[string][]string{
		"onyx-loop-doctor":     {"# exit: 0", "✔ gnokey", "v1.8.1-rc.1", "✔ chain id", "✔ key", "✔ funds", "✔ namespace", "✔ package path", "✔ gas price", "✔ storage price", "Ready to deploy."},
		"onyx-loop-deploy":     {"# exit: 0", "sized   3073491 gas measured → -gas-wanted 3690000 -gas-fee 3690ugnot", "OK at height 1750496", "gVTYTUW75WtXYXtGuyNQ9sk+r1br+t4jNbFeCF3JvVk=", "is inert (waiting for a package approver to enable it)", "tipjar/v2 is live"},
		"onyx-loop-call-panic": {"# exit: 1", "nothing was broadcast", "cause: realm_panic", `"bad_amount"`, "hangoverdemo.gno:25", "casebook", "#1"},
		"onyx-loop-call-ok":    {"# exit: 0", "-gas-wanted 2030000", "OK at height 1750520", "TYmyMCyhh5Bv+rdoK1P7vUJkgJT6TX+n7ebU/SMEtyg="},
		"onyx-loop-watch":      {"# exit: 0", "tipjar/v2 is live", "vm/qpkgmeta_json"},
	} {
		b, err := os.ReadFile("../../corpus/captures/" + name + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		if !strings.Contains(s, "# remote: https://rpc.onyx.testnets.gno.land:443") {
			t.Errorf("%s: not an Onyx capture", name)
		}
		for _, w := range want {
			if !strings.Contains(s, w) {
				t.Errorf("%s lacks %q", name, w)
			}
		}
	}
}
