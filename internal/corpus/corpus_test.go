package corpus_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/internal/corpus"
	"github.com/ahmardchain/hangover/internal/diag"
)

const root = "../.."

// TestCorpusOffline runs every case through the engine with no network:
// only the error text and the snapshot are used. Every case must land on
// its class.
func TestCorpusOffline(t *testing.T) {
	cases, err := corpus.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) < 25 {
		t.Errorf("corpus has %d cases, want at least 25", len(cases))
	}
	e := &diag.Engine{}
	for _, c := range cases {
		t.Run(c.ID, func(t *testing.T) {
			f, err := c.Failure(root)
			if err != nil {
				t.Fatal(err)
			}
			if c.Tx != "" && f.Tx.Hash != chain.NormalizeHash(c.Tx) {
				t.Fatalf("snapshot holds tx %s, case names %s", f.Tx.Hash, c.Tx)
			}
			d := e.Diagnose(context.Background(), f)
			if os.Getenv("CORPUS_DUMP") != "" {
				t.Logf("class=%s label=%s title=%q\nfix=%s\ncmd=%s", d.Class, d.Label, d.Title, d.Fix, d.Command)
			}
			if string(d.Class) != c.Class {
				t.Errorf("class = %s, want %s (title %q)", d.Class, c.Class, d.Title)
			}
			if c.Capture != "" { // snapshots are checked online; captures need no chain for these strings
				all := d.Explanation + "\n" + d.Fix + "\n" + d.Command
				for _, s := range c.Contains {
					if !strings.Contains(all, s) {
						t.Errorf("output lacks %q:\n%s", s, all)
					}
				}
			}
		})
	}
}

// TestCorpusOnline re-fetches every Onyx tx live and runs the full engine
// (indexer + RPC). Set HANGOVER_ONLINE=1; HANGOVER_RPC may point at a relay.
func TestCorpusOnline(t *testing.T) {
	if os.Getenv("HANGOVER_ONLINE") == "" {
		t.Skip("set HANGOVER_ONLINE=1 to query Onyx")
	}
	cases, err := corpus.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	cl := chain.New(chain.Onyx)
	cl.RPCOverride = os.Getenv("HANGOVER_RPC")
	e := &diag.Engine{Chain: cl}
	for _, c := range cases {
		if c.Tx == "" {
			continue
		}
		t.Run(c.ID, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			d, err := e.DiagnoseTx(ctx, c.Tx)
			if err != nil {
				t.Fatal(err)
			}
			if string(d.Class) != c.Class {
				t.Errorf("class = %s, want %s", d.Class, c.Class)
			}
			if c.Label != "" && string(d.Label) != c.Label {
				t.Errorf("label = %s, want %s", d.Label, c.Label)
			}
			all := d.Explanation + "\n" + d.Fix + "\n" + d.Command
			for _, s := range c.Contains {
				if !strings.Contains(all, s) {
					t.Errorf("output lacks %q:\n%s", s, all)
				}
			}
		})
	}
}
