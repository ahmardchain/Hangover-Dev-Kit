//go:build js && wasm

// Command hangover-wasm is the diagnosis engine for the web playground. It
// runs the same rules as the CLI, in the browser, querying Onyx's RPC and
// indexer directly (both send Access-Control-Allow-Origin: *).
//
//	GOOS=js GOARCH=wasm go build -o web/hangover.wasm ./cmd/hangover-wasm
//
// It exposes globalThis.hangover.explainTx(hash) and
// globalThis.hangover.explainOutput(output, command), each returning a
// Promise of the diagnosis as JSON text.
package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"syscall/js"
	"time"

	"github.com/ahmardchain/hangover/internal/casebook"
	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/internal/diag"
	"github.com/ahmardchain/hangover/internal/gnokey"
)

func engine() *diag.Engine {
	c := chain.New(chain.Onyx)
	c.HTTP = &http.Client{Timeout: 30 * time.Second}
	return &diag.Engine{Chain: c, Headroom: 0.20, Casebook: casebook.Reader(c, casebook.DefaultPath)}
}

// promise runs f off the JS event loop and resolves with its JSON.
func promise(f func(ctx context.Context) (any, error)) js.Value {
	return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, args []js.Value) any {
		resolve, reject := args[0], args[1]
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			v, err := f(ctx)
			if err != nil {
				reject.Invoke(js.Global().Get("Error").New(err.Error()))
				return
			}
			b, _ := json.Marshal(v)
			resolve.Invoke(string(b))
		}()
		return nil
	}))
}

func onyx(remote string) bool {
	r := strings.TrimRight(remote, "/")
	return r == chain.Onyx.GnokeyRemote || r == chain.Onyx.RPC
}

func main() {
	api := js.Global().Get("Object").New()
	api.Set("explainTx", js.FuncOf(func(_ js.Value, args []js.Value) any {
		hash := args[0].String()
		return promise(func(ctx context.Context) (any, error) { return engine().DiagnoseTx(ctx, hash) })
	}))
	api.Set("explainOutput", js.FuncOf(func(_ js.Value, args []js.Value) any {
		out, cmd := args[0].String(), ""
		if len(args) > 1 && args[1].Type() == js.TypeString {
			cmd = args[1].String()
		}
		return promise(func(ctx context.Context) (any, error) {
			var argv []string
			if cmd != "" {
				argv = gnokey.SplitShell(cmd)
			}
			e := engine()
			// A browser cannot reach a node on the user's machine (or any
			// plain-http node from an https page): explain those offline.
			if r, ok := gnokey.ParseCommand(argv).Get("remote"); ok && !onyx(r) {
				e = &diag.Engine{Headroom: 0.20}
			}
			return e.Diagnose(ctx, diag.FailureFromOutput(out, argv)), nil
		})
	}))
	api.Set("version", "dev")
	js.Global().Set("hangover", api)
	js.Global().Call("dispatchEvent", js.Global().Get("Event").New("hangover-ready"))
	select {}
}
