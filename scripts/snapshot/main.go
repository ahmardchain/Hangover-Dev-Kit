// Command snapshot saves the indexer's verbatim answer for Onyx tx hashes to
// corpus/onyx/, so corpus tests can run offline against real data.
//
//	go run ./scripts/snapshot <hash>...
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/ahmardchain/hangover/internal/chain"
)

func main() {
	for _, h := range os.Args[1:] {
		body, _ := json.Marshal(map[string]string{"query": chain.TxQuery(h)})
		resp, err := http.Post(chain.Onyx.Indexer, "application/json", bytes.NewReader(body))
		if err != nil {
			fmt.Fprintln(os.Stderr, h, err)
			os.Exit(1)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if _, err := chain.ParseTxSnapshot(raw); err != nil {
			fmt.Fprintln(os.Stderr, h, err, string(raw[:min(200, len(raw))]))
			os.Exit(1)
		}
		var pretty bytes.Buffer
		json.Indent(&pretty, raw, "", " ")
		name := filepath.Join("corpus", "onyx", SnapName(h)+".json")
		os.WriteFile(name, append(pretty.Bytes(), '\n'), 0o644)
		fmt.Println(name)
	}
}

// SnapName makes a base64 hash safe as a file name.
func SnapName(h string) string {
	return strings.NewReplacer("/", "_", "+", "-", "=", "").Replace(chain.NormalizeHash(h))
}
