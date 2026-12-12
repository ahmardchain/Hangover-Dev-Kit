package loop

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	osexec "os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/internal/diag"
)

const addr = "g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr"

// node is a fake gno.land RPC: /status and the abci_query paths the loop reads.
type node struct {
	chainID  string
	balance  string            // "96498250ugnot"
	metas    []string          // successive qpkgmeta_json answers (last one repeats); "!500" fails that query
	evals    map[string]string // qeval expr substring → answer
	mu       sync.Mutex
	metaCall int
}

func (n *node) serve(t *testing.T) *httptest.Server {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/status" {
			fmt.Fprintf(w, `{"result":{"node_info":{"network":%q}}}`, n.chainID)
			return
		}
		path := strings.Trim(r.URL.Query().Get("path"), `"`)
		data, _ := hex.DecodeString(strings.TrimPrefix(r.URL.Query().Get("data"), "0x"))
		var out string
		switch {
		case strings.HasPrefix(path, "bank/balances/"):
			out = fmt.Sprintf("%q", n.balance)
		case path == "auth/gasprice":
			out = `{"gas":"1000","price":"1ugnot"}`
		case path == "params/vm:p:storage_price":
			out = `"100ugnot"`
		case path == "vm/qeval":
			out = "(false bool)"
			for k, v := range n.evals {
				if strings.Contains(string(data), k) {
					out = v
				}
			}
		case path == "vm/qpkgmeta_json":
			n.mu.Lock()
			i := n.metaCall
			if i >= len(n.metas) {
				i = len(n.metas) - 1
			}
			n.metaCall++
			n.mu.Unlock()
			out = n.metas[i]
			if out == "!500" {
				http.Error(w, "node unavailable", http.StatusInternalServerError)
				return
			}
		default:
			out = "null"
		}
		b, _ := json.Marshal(map[string]any{"result": map[string]any{"response": map[string]any{"ResponseBase": map[string]any{
			"Error": nil, "Data": base64.StdEncoding.EncodeToString([]byte(out))}}}})
		w.Write(b)
	}))
	t.Cleanup(s.Close)
	return s
}

// capture returns the gnokey output saved in corpus/captures/<name>.txt.
func capture(t *testing.T, name string) string {
	b, err := os.ReadFile("../../corpus/captures/" + name + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	_, out, _ := strings.Cut(string(b), "# ---- output ----\n")
	return out
}

const gnokeyList = "0. hangover-test (local) - addr: " + addr + " pub: gpub1pgfj7ard9eg82cjtv4u4xetrwqer2dntxyfzxz3pqgawzk0s9mrq58sr25xys32wghg4ze36f5c3fhy2yw90r95vgpq6gh303gj, path: <nil>\n"

func testEnv(srv *httptest.Server, exec func(ctx context.Context, argv []string, stdin io.Reader) (string, error)) *Env {
	cl := chain.New(chain.Onyx)
	cl.RPCOverride = srv.URL
	now := time.Date(2026, 12, 10, 6, 0, 0, 0, time.UTC)
	return &Env{
		Net: chain.Onyx, RPCOverride: srv.URL,
		Engine:       &diag.Engine{Chain: cl},
		Exec:         exec,
		LookPath:     func(string) (string, error) { return "/usr/local/bin/gnokey", nil },
		BuildVersion: func(string) (string, error) { return "v1.8.1-rc.1", nil },
		Now:          func() time.Time { return now },
		Sleep:        func(ctx context.Context, d time.Duration) error { now = now.Add(d); return nil },
	}
}

func TestDoctorAllGreen(t *testing.T) {
	n := &node{chainID: "onyx-1", balance: "96498250ugnot", metas: []string{`{"status":"absent"}`},
		evals: map[string]string{`"` + addr + `","` + addr + `"`: "(true bool)"}}
	srv := n.serve(t)
	e := testEnv(srv, func(ctx context.Context, argv []string, _ io.Reader) (string, error) {
		if argv[1] != "list" {
			t.Fatalf("doctor ran %q: it must only read the keybase", argv)
		}
		return gnokeyList, nil
	})
	r := e.Doctor(context.Background(), DoctorOptions{Target: Target{Key: "hangover-test", Remote: srv.URL}, PkgPath: "gno.land/r/" + addr + "/tipjar"})
	if !r.OK() {
		t.Fatalf("doctor failed: %+v", r.Checks)
	}
	var b bytes.Buffer
	WriteReport(&b, r, true)
	out := b.String()
	for _, want := range []string{"✔ gnokey", "v1.8.1-rc.1", "✔ chain id", "✔ key", addr, "✔ funds", "96.49825 GNOT", "✔ namespace", "✔ package path", "is free",
		"✔ gas price", "10000ugnot", "✔ storage price", "100ugnot per byte", "$ go version -m", "vm/qeval", "Ready to deploy."} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
}

func TestDoctorFailures(t *testing.T) {
	n := &node{chainID: "onyx-1", balance: "", metas: []string{`{"status":"live"}`}}
	srv := n.serve(t)
	e := testEnv(srv, func(ctx context.Context, argv []string, _ io.Reader) (string, error) { return gnokeyList, nil })
	e.BuildVersion = func(string) (string, error) { return "v1.5.0", nil }
	r := e.Doctor(context.Background(), DoctorOptions{Target: Target{Key: "hangover-test", Remote: srv.URL, ChainID: "test5"}, PkgPath: "gno.land/r/kodam27/questlib"})
	got := map[string]Check{}
	for _, c := range r.Checks {
		got[c.Name] = c
	}
	for name, want := range map[string]string{
		"gnokey":       "tx_decode",
		"chain id":     "use -chainid onyx-1",
		"funds":        "faucet.gno.land",
		"namespace":    "kodam27 belongs to someone else",
		"package path": "already taken",
	} {
		c := got[name]
		if c.Status != Fail || !strings.Contains(c.Text+" "+c.Fix, want) {
			t.Errorf("%s: %s %q / %q, want ✗ mentioning %q", name, c.Status, c.Text, c.Fix, want)
		}
	}
	if r.OK() {
		t.Error("report OK with failures")
	}
}

func TestDoctorGnokeyMissing(t *testing.T) {
	n := &node{chainID: "onyx-1", metas: []string{`{"status":"absent"}`}}
	e := testEnv(n.serve(t), nil)
	e.LookPath = func(string) (string, error) { return "", osexec.ErrNotFound }
	c := e.checkGnokey(e.target(Target{}))
	if c.Status != Fail || !strings.Contains(c.Fix, "gnokey@v1.8.1-rc.1") {
		t.Errorf("%+v", c)
	}
	e.LookPath = func(string) (string, error) { return "/x/gnokey", nil }
	e.BuildVersion = func(string) (string, error) { return "(devel)", nil }
	if c := e.checkGnokey(e.target(Target{})); c.Status != Warn {
		t.Errorf("source build: %+v", c)
	}
}

// recorder is a fake gnokey: simulations answer with a real captured
// simulation, broadcasts with a real captured result.
type recorder struct {
	t      *testing.T
	sim    string
	sent   string
	calls  [][]string
	stdins []string
}

func (r *recorder) exec(ctx context.Context, argv []string, stdin io.Reader) (string, error) {
	r.calls = append(r.calls, argv)
	in := ""
	if stdin != nil {
		b, _ := io.ReadAll(stdin)
		in = string(b)
	}
	r.stdins = append(r.stdins, in)
	if strings.Contains(strings.Join(argv, " "), "-simulate only") {
		return r.sim, nil
	}
	return r.sent, nil
}

func (r *recorder) broadcasts() int {
	n := 0
	for _, c := range r.calls {
		if !strings.Contains(strings.Join(c, " "), "-simulate") {
			n++
		}
	}
	return n
}

func TestDeployDeclinedNeverBroadcasts(t *testing.T) {
	n := &node{chainID: "onyx-1", metas: []string{`{"status":"absent"}`}}
	rec := &recorder{t: t, sim: capture(t, "local-simulate-only")}
	e := testEnv(n.serve(t), rec.exec)
	asked := ""
	out, err := e.Deploy(context.Background(), DeployOptions{Target: Target{Key: "hangover-test"}, PkgDir: "./tipjar", PkgPath: "gno.land/r/" + addr + "/tipjar"},
		SendOptions{Confirm: func(p string) bool { asked = p; return false }})
	if err != nil {
		t.Fatal(err)
	}
	if out.Stage != "declined" || rec.broadcasts() != 0 {
		t.Fatalf("stage %s, %d broadcasts", out.Stage, rec.broadcasts())
	}
	if !strings.Contains(asked, "addpkg gno.land/r/g1ktg…zgzr/tipjar") || !strings.Contains(asked, "onyx-1") {
		t.Errorf("prompt %q", asked)
	}
	if !strings.Contains(out.Command, "-gas-wanted 4350000") {
		t.Errorf("sized command %q", out.Command)
	}
	// No Confirm at all also means no broadcast.
	out, _ = e.Deploy(context.Background(), DeployOptions{Target: Target{Key: "hangover-test"}, PkgDir: "d", PkgPath: "gno.land/r/" + addr + "/tipjar"}, SendOptions{})
	if out.Stage != "declined" || rec.broadcasts() != 0 {
		t.Fatalf("nil Confirm: stage %s, %d broadcasts", out.Stage, rec.broadcasts())
	}
}

func TestDeployWaitsUntilLive(t *testing.T) {
	n := &node{chainID: "onyx-1", metas: []string{
		`{"status":"inert","reason":"waiting for a package approver to enable it"}`,
		`{"status":"inert","reason":"waiting for a package approver to enable it"}`,
		`{"status":"live","creator":"` + addr + `"}`}}
	rec := &recorder{t: t, sim: capture(t, "local-simulate-only"), sent: capture(t, "fixed-onyx-deploy-hangoverdemo")}
	e := testEnv(n.serve(t), rec.exec)
	pw := ""
	var progress bytes.Buffer
	out, err := e.Deploy(context.Background(), DeployOptions{Target: Target{Key: "hangover-test", Password: &pw}, PkgDir: "./tipjar", PkgPath: "gno.land/r/" + addr + "/tipjar"},
		SendOptions{Yes: true, Progress: &progress})
	if err != nil {
		t.Fatal(err)
	}
	if out.Stage != "live" || rec.broadcasts() != 1 {
		t.Fatalf("stage %s, %d broadcasts\n%s", out.Stage, rec.broadcasts(), progress.String())
	}
	sent := strings.Join(rec.calls[1], " ")
	for _, want := range []string{"maketx addpkg", "-gas-wanted 4350000", "-gas-fee 4350ugnot", "-insecure-password-stdin", "-chainid onyx-1"} {
		if !strings.Contains(sent, want) {
			t.Errorf("broadcast %q lacks %q", sent, want)
		}
	}
	if rec.stdins[1] != "\n" {
		t.Errorf("password stdin %q", rec.stdins[1])
	}
	p := progress.String()
	for _, want := range []string{"06:00:00Z  sized", "-gas-wanted 4350000", "sent", "is inert", "06:00:30Z  watch", "is live", "live    "} {
		if !strings.Contains(p, want) {
			t.Errorf("progress lacks %q:\n%s", want, p)
		}
	}
}

func TestDeployTimesOutParked(t *testing.T) {
	n := &node{chainID: "onyx-1", metas: []string{`{"status":"inert","reason":"waiting for a package approver to enable it"}`}}
	rec := &recorder{t: t, sim: capture(t, "local-simulate-only"), sent: capture(t, "fixed-onyx-deploy-hangoverdemo")}
	e := testEnv(n.serve(t), rec.exec)
	out, err := e.Deploy(context.Background(), DeployOptions{Target: Target{Key: "k"}, PkgDir: "d", PkgPath: "gno.land/r/" + addr + "/tipjar"}, SendOptions{Yes: true, Wait: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if out.Stage != "parked" || !strings.Contains(out.Steps[len(out.Steps)-1].Detail, "hangover watch") {
		t.Fatalf("%+v", out)
	}
}

func TestCallPanicIsDiagnosedBeforeBroadcast(t *testing.T) {
	n := &node{chainID: "onyx-1", metas: []string{`{"status":"live"}`}}
	rec := &recorder{t: t, sim: capture(t, "onyx-whyfail-sim")}
	e := testEnv(n.serve(t), rec.exec)
	e.Engine.Chain = nil // offline diagnosis: the decode comes from the output alone
	out, err := e.Call(context.Background(), CallOptions{Target: Target{Key: "hangover-test"}, PkgPath: "gno.land/r/" + addr + "/hangoverdemo", Func: "Tip", Args: []string{"500"}},
		SendOptions{Yes: true})
	if err != nil {
		t.Fatal(err)
	}
	if out.Stage != "failed" || out.Failure == nil || rec.broadcasts() != 0 {
		t.Fatalf("stage %s, %d broadcasts", out.Stage, rec.broadcasts())
	}
	if out.Failure.Class != diag.Panic || out.Failure.Panic == nil || out.Failure.Panic.Whyfail == nil || out.Failure.Panic.Whyfail.Code != "bad_amount" {
		t.Errorf("diagnosis %+v", out.Failure)
	}
	sim := strings.Join(rec.calls[0], " ")
	if !strings.Contains(sim, "-func Tip -args 500") {
		t.Errorf("argv %q", sim)
	}
}

func TestCallSends(t *testing.T) {
	n := &node{chainID: "onyx-1", metas: []string{`{"status":"live"}`}}
	rec := &recorder{t: t, sim: capture(t, "local-simulate-only"), sent: capture(t, "fixed-onyx-call-claim")}
	e := testEnv(n.serve(t), rec.exec)
	out, err := e.Call(context.Background(), CallOptions{Target: Target{Key: "hangover-test"}, PkgPath: "gno.land/r/" + addr + "/hangoverdemo", Func: "Claim"},
		SendOptions{Confirm: func(string) bool { return true }})
	if err != nil {
		t.Fatal(err)
	}
	if out.Stage != "sent" || out.TxHash != "3+iCbmSxyCTviDJzFFNmAU2Ajv5fcmBGoq4fS7fSrnQ=" || out.Height != 1748592 || rec.broadcasts() != 1 {
		t.Fatalf("%+v", out)
	}
}

func TestWatch(t *testing.T) {
	n := &node{chainID: "onyx-1", metas: []string{`{"status":"inert","reason":"waiting"}`, `{"status":"inert","reason":"waiting"}`, `{"status":"live"}`}}
	e := testEnv(n.serve(t), nil)
	var b bytes.Buffer
	w, err := e.Watch(context.Background(), WatchOptions{PkgPath: "gno.land/r/x/y", Interval: 10 * time.Second}, &b)
	if err != nil {
		t.Fatal(err)
	}
	if w.Final != "live" || len(w.Steps) != 2 || w.Steps[1].At != "06:00:20Z" {
		t.Fatalf("%+v\n%s", w, b.String())
	}
	if !strings.Contains(b.String(), "06:00:00Z  watch   gno.land/r/x/y is inert (waiting)") {
		t.Errorf("%s", b.String())
	}
	n2 := &node{chainID: "onyx-1", metas: []string{`{"status":"inert"}`}}
	e = testEnv(n2.serve(t), nil)
	w, _ = e.Watch(context.Background(), WatchOptions{PkgPath: "p", Interval: 10 * time.Second, Timeout: 30 * time.Second}, nil)
	if !w.TimedOut || w.Final != "inert" {
		t.Errorf("timeout: %+v", w)
	}
}

// A failed query (a slow or dropped RPC reply) must not end the watch: on
// mainnet a deploy waits minutes for an approver, across many queries.
func TestWatchRetriesFailedQueries(t *testing.T) {
	n := &node{chainID: "onyx-1", metas: []string{`{"status":"inert"}`, "!500", "!500", `{"status":"live"}`}}
	e := testEnv(n.serve(t), nil)
	var b bytes.Buffer
	w, err := e.Watch(context.Background(), WatchOptions{PkgPath: "p", Interval: 10 * time.Second}, &b)
	if err != nil || w.Final != "live" {
		t.Fatalf("%+v %v\n%s", w, err, b.String())
	}
	if got := strings.Count(b.String(), "query failed"); got != 2 {
		t.Errorf("want 2 retry lines, got %d:\n%s", got, b.String())
	}

	// A node that keeps failing still ends the watch, with the error.
	n2 := &node{chainID: "onyx-1", metas: []string{"!500"}}
	e = testEnv(n2.serve(t), nil)
	if _, err := e.Watch(context.Background(), WatchOptions{PkgPath: "p", Interval: 10 * time.Second}, nil); err == nil {
		t.Error("a node that always fails must end the watch with an error")
	}
	if n2.metaCall != maxWatchFailures {
		t.Errorf("queried %d times, want %d", n2.metaCall, maxWatchFailures)
	}
}

func TestSplitTargetAndAsk(t *testing.T) {
	p, f, err := SplitTarget("gno.land/r/demo/v2/counter.Increment")
	if err != nil || p != "gno.land/r/demo/v2/counter" || f != "Increment" {
		t.Errorf("%q %q %v", p, f, err)
	}
	for _, bad := range []string{"Increment", "gno.land/r/x.", "noslash.F"} {
		if _, _, err := SplitTarget(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	in := strings.NewReader("y\nrest")
	if !AskLine(in, io.Discard)("go?") {
		t.Error("y refused")
	}
	if rest, _ := io.ReadAll(in); string(rest) != "rest" {
		t.Errorf("AskLine read past its line: %q left", rest)
	}
	for _, a := range []string{"\n", "n\n", "yess\n", ""} {
		if AskLine(strings.NewReader(a), io.Discard)("go?") {
			t.Errorf("%q accepted", a)
		}
	}
}
