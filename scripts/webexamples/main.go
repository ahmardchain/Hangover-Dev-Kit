// Command webexamples writes web/examples.json from corpus/cases.yaml: one
// example per case, with the verbatim captured output for capture cases.
//
//	go run ./scripts/webexamples
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/ahmardchain/hangover/internal/corpus"
)

type example struct {
	ID      string `json:"id"`
	Class   string `json:"class"`
	Summary string `json:"summary"`
	Tx      string `json:"tx,omitempty"`
	Output  string `json:"output,omitempty"`
	Command string `json:"command,omitempty"`
	Source  string `json:"source"`
}

func main() {
	cases, err := corpus.Load(".")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var out []example
	for _, c := range cases {
		ex := example{ID: c.ID, Class: c.Class, Summary: c.Summary, Tx: c.Tx}
		if c.Tx != "" {
			ex.Source = "Onyx tx, queried live"
		} else {
			argv, text, err := corpus.Capture(".", c.Capture)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			if len(argv) > 0 && strings.HasSuffix(argv[0], "/gnokey") {
				argv[0] = "gnokey"
			}
			ex.Output = strings.TrimPrefix(text, "Enter password.\n")
			ex.Command = shellJoin(argv)
			ex.Source = "captured gnokey output (corpus/captures/" + c.Capture + ")"
		}
		out = append(out, ex)
	}
	b, _ := json.MarshalIndent(out, "", " ")
	if err := os.WriteFile("web/examples.json", append(b, '\n'), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("web/examples.json:", len(out), "examples")
}

func shellJoin(argv []string) string {
	q := make([]string, len(argv))
	for i, a := range argv {
		if a != "" && strings.Trim(a, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_./:=@%+,-") == "" {
			q[i] = a
		} else {
			q[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
	}
	return strings.Join(q, " ")
}
