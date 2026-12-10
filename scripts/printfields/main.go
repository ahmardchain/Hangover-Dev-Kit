// Command printfields prints the indexer field selection Hangover uses for a
// transaction, on one line, for building a getTransactions query by hand.
package main

import (
	"fmt"

	"github.com/ahmardchain/hangover/internal/chain"
)

func main() { fmt.Println(chain.TxFields()) }
