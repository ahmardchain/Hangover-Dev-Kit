// Command onyxstats classifies every failed Onyx transaction offline (from
// the error text alone) and prints a histogram. Input is an indexer answer to
// getTransactions(where:{success:{eq:false}}) saved as JSON:
//
//	go run ./scripts/onyxstats failed.json
package main

import (
	"context"
	"fmt"
	"os"
	"sort"

	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/internal/diag"
)

func main() {
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	txs, err := chain.ParseTxSnapshots(raw)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	e := &diag.Engine{}
	count := map[diag.Class]int{}
	unknown := []string{}
	lo, hi := int64(1<<62), int64(0)
	for _, tx := range txs {
		d := e.Diagnose(context.Background(), diag.FailureFromTx(tx))
		count[d.Class]++
		if d.Class == diag.Unknown {
			unknown = append(unknown, tx.Hash)
		}
		lo, hi = min(lo, tx.BlockHeight), max(hi, tx.BlockHeight)
	}
	type kv struct {
		c diag.Class
		n int
	}
	var rows []kv
	for c, n := range count {
		rows = append(rows, kv{c, n})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].n > rows[j].n })
	fmt.Printf("%d failed transactions, heights %d to %d\n", len(txs), lo, hi)
	for _, r := range rows {
		fmt.Printf("%-24s %4d  %5.1f%%\n", r.c, r.n, 100*float64(r.n)/float64(len(txs)))
	}
	for _, h := range unknown {
		fmt.Println("unknown:", h)
	}
}

func init() {
	if len(os.Args) > 2 && os.Args[2] == "sample" {
		raw, _ := os.ReadFile(os.Args[1])
		txs, _ := chain.ParseTxSnapshots(raw)
		e := &diag.Engine{}
		seed := uint64(20261210)
		for i := 0; i < 30; i++ {
			seed = seed*6364136223846793005 + 1442695040888963407
			tx := txs[int(seed>>33)%len(txs)]
			f := diag.FailureFromTx(tx)
			d := e.Diagnose(context.Background(), f)
			det := f.Detail
			if len(det) > 110 {
				det = det[:110]
			}
			fmt.Printf("%-22s | %s\n", d.Class, det)
		}
		os.Exit(0)
	}
}
