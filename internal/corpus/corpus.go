// Package corpus loads Hangover's proof corpus: real failures (Onyx tx
// snapshots and verbatim gnokey captures) with the class and fix each must
// produce.
package corpus

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/internal/diag"
	"github.com/ahmardchain/hangover/internal/gnokey"
)

// Case is one corpus entry.
type Case struct {
	ID string `yaml:"id"`
	// Exactly one of Tx (an Onyx tx hash, snapshot in corpus/onyx/) or
	// Capture (a file in corpus/captures/).
	Tx      string `yaml:"tx,omitempty"`
	Capture string `yaml:"capture,omitempty"`
	Class   string `yaml:"class"`
	// Label is the label expected when online ("verified"/"inferred");
	// empty means not checked.
	Label string `yaml:"label,omitempty"`
	// Contains lists substrings the explanation, fix or command must hold.
	Contains []string `yaml:"contains,omitempty"`
	// Summary is the one-line cause, for the README table.
	Summary string `yaml:"summary"`
	// Fixed is the command that works (or the fix), and Evidence is the
	// proof it worked: a tx hash, capture file or a reason.
	Fixed    string `yaml:"fixed,omitempty"`
	Evidence string `yaml:"evidence,omitempty"`
}

// Load reads corpus/cases.yaml under root.
func Load(root string) ([]Case, error) {
	b, err := os.ReadFile(filepath.Join(root, "corpus", "cases.yaml"))
	if err != nil {
		return nil, err
	}
	var cs []Case
	if err := yaml.Unmarshal(b, &cs); err != nil {
		return nil, err
	}
	for _, c := range cs {
		if (c.Tx == "") == (c.Capture == "") {
			return nil, fmt.Errorf("case %s: set exactly one of tx or capture", c.ID)
		}
	}
	return cs, nil
}

// SnapName makes a base64 hash safe as a file name.
func SnapName(h string) string {
	return strings.NewReplacer("/", "_", "+", "-", "=", "").Replace(chain.NormalizeHash(h))
}

// Snapshot loads the saved indexer answer for a tx.
func Snapshot(root, hash string) (chain.Tx, error) {
	b, err := os.ReadFile(filepath.Join(root, "corpus", "onyx", SnapName(hash)+".json"))
	if err != nil {
		return chain.Tx{}, err
	}
	return chain.ParseTxSnapshot(b)
}

// Capture reads a capture file: the command from its header and the
// verbatim output after "# ---- output ----".
func Capture(root, name string) (argv []string, out string, err error) {
	f, err := os.Open(filepath.Join(root, "corpus", "captures", name))
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	var b strings.Builder
	inOut := false
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case inOut:
			b.WriteString(line + "\n")
		case line == "# ---- output ----":
			inOut = true
		case strings.HasPrefix(line, "# command: "):
			argv = gnokey.SplitShell(strings.TrimPrefix(line, "# command: "))
		}
	}
	return argv, b.String(), sc.Err()
}

// Failure builds the engine input for a case.
func (c Case) Failure(root string) (diag.Failure, error) {
	if c.Tx != "" {
		tx, err := Snapshot(root, c.Tx)
		if err != nil {
			return diag.Failure{}, err
		}
		return diag.FailureFromTx(tx), nil
	}
	argv, out, err := Capture(root, c.Capture)
	if err != nil {
		return diag.Failure{}, err
	}
	return diag.FailureFromOutput(out, argv), nil
}
