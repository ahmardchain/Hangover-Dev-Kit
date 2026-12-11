// Package demo runs `hangover whyfail --demo`: it starts a local gnodev
// node, funds a throwaway key (no faucet, no real account), deploys a
// rubricbench-style realm, and broadcasts a FillDummies call whose
// -max-deposit is too small. WhyFail diagnoses that real rejection.
// With --fix it resends the command WhyFail computed and shows the success.
package demo

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/internal/diag"
	"github.com/ahmardchain/hangover/internal/gnokey"
)

const (
	keyName = "whyfail-demo"
	// lowDeposit is the cap on the call that is supposed to fail. The
	// replacement cap comes from WhyFail's diagnosis, not from here.
	lowDeposit = "1000ugnot"
	fillCount  = "8"
)

// Result is what the demo prints, as data.
type Result struct {
	Class         string `json:"class"`
	Label         string `json:"label"`
	Fix           string `json:"fix"`
	Command       string `json:"command,omitempty"`
	ChainError    string `json:"chain_error"`
	FailedTx      string `json:"failed_tx,omitempty"`
	OKTx          string `json:"ok_tx,omitempty"`
	GasUsed       int64  `json:"gas_used,omitempty"`
	ResendDeposit string `json:"resend_deposit,omitempty"`
	Summary       string `json:"summary"`
}

// Options selects binaries and whether to apply the fix.
type Options struct {
	Apply  bool
	Gnokey string
	Gnodev string
	// Root is GNOROOT for gnodev. Empty asks the environment, then the module cache.
	Root string
	// Stderr receives progress. It is not the transcript.
	Stderr io.Writer
}

// Run performs the demo. It never returns key material.
func Run(ctx context.Context, o Options) (*Result, error) {
	if o.Stderr == nil {
		o.Stderr = io.Discard
	}
	gnokeyBin, err := bin(o.Gnokey, "HANGOVER_GNOKEY", "gnokey")
	if err != nil {
		return nil, err
	}
	gnodevBin, err := bin(o.Gnodev, "HANGOVER_GNODEV", "gnodev")
	if err != nil {
		return nil, err
	}
	home, err := os.MkdirTemp("", "hangover-whyfail-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(home)
	if err := os.Chmod(home, 0o700); err != nil {
		return nil, err
	}

	addr, err := addKey(ctx, gnokeyBin, home)
	if err != nil {
		return nil, err
	}
	pkgPath := "gno.land/r/" + addr + "/bench"
	pkgDir := filepath.Join(home, "bench")
	if err := os.Mkdir(pkgDir, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "bench.gno"), []byte(benchSource), 0o600); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "gnomod.toml"), []byte(gnomod(pkgPath)), 0o600); err != nil {
		return nil, err
	}

	port, err := freePort()
	if err != nil {
		return nil, err
	}
	remote := "http://127.0.0.1:" + port
	root := o.Root
	if root == "" {
		root = gnoRoot()
	}
	node, err := startNode(ctx, gnodevBin, home, root, port, pkgDir, o.Stderr)
	if err != nil {
		return nil, err
	}
	defer node.stop()

	base := []string{
		"-gas-fee", "50000ugnot",
		"-gas-wanted", "50000000",
		"-chainid", "dev",
		"-remote", remote,
		"-home", home,
		"-insecure-password-stdin",
	}
	if err := waitForAccount(ctx, remote, addr); err != nil {
		node.stop()
		return nil, err
	}
	fmt.Fprintln(o.Stderr, "sending FillDummies with -max-deposit", lowDeposit)
	failArgv := append([]string{gnokeyBin, "maketx", "call",
		"-pkgpath", pkgPath, "-func", "FillDummies", "-args", fillCount,
		"-max-deposit", lowDeposit, "-simulate", "skip"}, base...)
	failArgv = append(failArgv, keyName)
	failOut, failErr := runKey(ctx, failArgv)
	parsedFail := gnokey.ParseOutput(failOut)
	if parsedFail.OK {
		return nil, fmt.Errorf("the under-deposited call succeeded; the demo needs it to be rejected:\n%s", scrub(failOut))
	}
	if !strings.Contains(failOut, "not enough deposit") {
		return nil, fmt.Errorf("expected a storage-deposit rejection, got: %s", scrub(firstErr(failOut, failErr)))
	}

	d := (&diag.Engine{Headroom: 0.20}).Diagnose(ctx, diag.FailureFromOutput(failOut, failArgv))
	if d.Class != diag.StorageDeposit {
		return nil, fmt.Errorf("WhyFail class %s, want storage_deposit_cap\nfix: %s", d.Class, d.Fix)
	}
	res := &Result{
		Class:      string(d.Class),
		Label:      string(d.Label),
		Fix:        d.Fix,
		Command:    d.Command,
		ChainError: rejectionText(failOut),
		FailedTx:   parsedFail.TxHash,
	}
	if !o.Apply {
		res.Summary = fmt.Sprintf("before: rejected %s  after: not sent (diagnose only)", res.Class)
		return res, nil
	}
	argv, err := commandArgv(gnokeyBin, d.Command)
	if err != nil {
		return nil, err
	}
	// The number on the resent call is the one WhyFail wrote into the command.
	got, ok := gnokey.ParseCommand(argv).Get("max-deposit")
	if !ok || got == lowDeposit || got == "" {
		return nil, fmt.Errorf("WhyFail did not compute a new -max-deposit (got %q)", got)
	}
	// Printed with the resend section, after the diagnosis, not here.
	// Stderr is flushed while the node is still running, before stdout.
	res.ResendDeposit = got
	okOut, okErr := runKey(ctx, argv)
	parsedOK := gnokey.ParseOutput(okOut)
	if !parsedOK.OK || parsedOK.TxHash == "" {
		return nil, fmt.Errorf("fixed call did not succeed: %s", scrub(firstErr(okOut, okErr)))
	}
	res.OKTx = parsedOK.TxHash
	res.GasUsed = parsedOK.GasUsed
	res.Summary = fmt.Sprintf("before: rejected %s  after: OK tx %s gas %d", res.Class, res.OKTx, res.GasUsed)
	return res, nil
}

// commandArgv turns WhyFail's rendered command back into argv and points it
// at bin. It refuses a command that is not itself a gnokey maketx (for
// example "hangover fix -- ...", which would shell out again).
func commandArgv(bin, rendered string) ([]string, error) {
	rendered = strings.TrimSpace(rendered)
	if rendered == "" {
		return nil, fmt.Errorf("WhyFail did not return a command to send")
	}
	if !strings.HasPrefix(rendered, "gnokey ") && !strings.Contains(rendered, "maketx") {
		return nil, fmt.Errorf("WhyFail's command is not a gnokey maketx this demo can send: %s", rendered)
	}
	argv := gnokey.SplitShell(rendered)
	if gnokey.ParseCommand(argv).Kind() == "" {
		return nil, fmt.Errorf("could not parse WhyFail's command: %s", rendered)
	}
	argv[0] = bin
	return argv, nil
}

func bin(explicit, envKey, name string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	if v := os.Getenv(envKey); v != "" {
		return v, nil
	}
	p, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("%s is not on PATH (install gno v1.8.1-rc.1; %s)", name, err)
	}
	return p, nil
}

func addKey(ctx context.Context, gnokeyBin, home string) (string, error) {
	// gnokey prints the mnemonic here. It is discarded, not returned.
	cmd := exec.CommandContext(ctx, gnokeyBin, "add", keyName, "-home", home, "-insecure-password-stdin")
	cmd.Stdin = strings.NewReader("\n")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	out, err := cmd.CombinedOutput()
	if err != nil && !bytes.Contains(out, []byte("addr:")) {
		return "", fmt.Errorf("could not create the throwaway key")
	}
	addr := addrFrom(string(out))
	if addr == "" {
		// Some builds print the address only from `list`.
		list := exec.CommandContext(ctx, gnokeyBin, "list", "-home", home)
		list.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		listed, lerr := list.CombinedOutput()
		if lerr != nil && addrFrom(string(listed)) == "" {
			return "", fmt.Errorf("could not read the throwaway key's address")
		}
		addr = addrFrom(string(listed))
	}
	if addr == "" {
		return "", fmt.Errorf("could not read the throwaway key's address")
	}
	return addr, nil
}

var reAddr = regexp.MustCompile(`g1[0-9a-z]{38}`)

func addrFrom(s string) string {
	return reAddr.FindString(s)
}

func startNode(ctx context.Context, gnodevBin, home, root, port, pkgDir string, stderr io.Writer) (*node, error) {
	args := []string{
		"staging",
		"-home", home,
		"-deploy-key", keyName,
		"-chain-id", "dev",
		"-no-web",
		"-no-examples",
		"-no-watch",
		"-node-rpc-listener", "127.0.0.1:" + port,
		"-log-format", "json",
	}
	if root != "" {
		args = append(args, "-root", root)
	}
	cmd := exec.CommandContext(ctx, gnodevBin, append(args, pkgDir)...)
	cmd.Env = append(os.Environ(), "GNOROOT="+root)
	// A new session so gnodev cannot change the caller's terminal modes.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	var logs bytes.Buffer
	cmd.Stdout = &logs
	cmd.Stderr = &logs
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start gnodev: %w", err)
	}
	n := &node{cmd: cmd, logs: &logs, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(n.done)
	}()
	remote := "http://127.0.0.1:" + port + "/status"
	client := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-n.done:
			return nil, fmt.Errorf("gnodev exited before it was ready: %s", scrub(tail(&logs)))
		default:
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, remote, nil)
		if err == nil {
			resp, err := client.Do(req)
			if err == nil {
				resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					fmt.Fprintln(stderr, "gnodev ready at", "http://127.0.0.1:"+port)
					return n, nil
				}
			}
		}
		select {
		case <-ctx.Done():
			n.stop()
			return nil, ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
	n.stop()
	return nil, fmt.Errorf("gnodev did not open %s: %s", remote, scrub(tail(&logs)))
}

type node struct {
	cmd  *exec.Cmd
	logs *bytes.Buffer
	done chan struct{}
}

func (n *node) stop() {
	if n == nil || n.cmd.Process == nil {
		return
	}
	_ = n.cmd.Process.Kill()
	<-n.done
}

func runKey(ctx context.Context, argv []string) (string, error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdin = strings.NewReader("\n")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// waitForAccount blocks until gnodev has committed the premined account.
// Broadcasting earlier signs account number 0 and the chain rejects it.
func waitForAccount(ctx context.Context, remote, addr string) error {
	cl := chain.New(chain.Network{Name: "dev", ChainID: "dev", RPC: remote, GnokeyRemote: remote})
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		acc, _, err := cl.Account(ctx, addr)
		if err == nil && acc.Exists {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return fmt.Errorf("throwaway account %s was not premined on gnodev", addr)
}

func rejectionText(out string) string {
	const needle = "not enough deposit to cover the storage usage:"
	if i := strings.Index(out, needle); i >= 0 {
		line := out[i:]
		if nl := strings.IndexByte(line, '\n'); nl >= 0 {
			line = line[:nl]
		}
		return strings.TrimSpace(line)
	}
	if d := gnokey.ParseOutput(out).Detail; d != "" {
		return d
	}
	return strings.TrimSpace(out)
}

func firstErr(out string, err error) string {
	out = strings.TrimSpace(out)
	if out != "" {
		if len(out) > 1200 {
			out = out[len(out)-1200:]
		}
		return out
	}
	if err != nil {
		return err.Error()
	}
	return "no output"
}

func tail(b *bytes.Buffer) string {
	s := b.String()
	if len(s) > 2000 {
		s = s[len(s)-2000:]
	}
	return s
}

// scrub drops lines that would reveal a mnemonic. gnodev logs its built-in
// deployer seed when that key is not already in the temp home.
func scrub(s string) string {
	var b strings.Builder
	for _, line := range strings.Split(s, "\n") {
		if strings.Contains(strings.ToLower(line), "mnemonic") {
			b.WriteString("[redacted]\n")
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

func freePort() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port), nil
}

func gnoRoot() string {
	if v := os.Getenv("GNOROOT"); v != "" {
		return v
	}
	cache := os.Getenv("GOMODCACHE")
	if cache == "" {
		out, err := exec.Command("go", "env", "GOMODCACHE").Output()
		if err != nil {
			return ""
		}
		cache = strings.TrimSpace(string(out))
	}
	matches, _ := filepath.Glob(filepath.Join(cache, "github.com", "gnolang", "gno@*"))
	if len(matches) == 0 {
		return ""
	}
	return matches[len(matches)-1]
}
