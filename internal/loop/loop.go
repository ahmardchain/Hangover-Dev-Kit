// Package loop is the dev-loop half of Hangover: check your setup (doctor),
// deploy, call and watch a package, each with right-sized flags, and a
// Hangover diagnosis whenever something fails. Every command is a thin layer
// over the same pieces `hangover fix`, `hangover pkg` and `hangover tx` use:
// gnokey does the signing (keys never leave it), internal/fix sizes the flags,
// internal/diag explains failures.
package loop

import (
	"bufio"
	"bytes"
	"context"
	"debug/buildinfo"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/internal/diag"
	"github.com/ahmardchain/hangover/internal/fix"
	"github.com/ahmardchain/hangover/internal/gnokey"
)

// Env is what the loop commands talk to. Tests replace every field.
type Env struct {
	// Net is the default network (Onyx).
	Net chain.Network
	// RPCOverride is passed on to chain clients (sandbox relays, tests).
	RPCOverride string
	// Engine explains failures. Its Chain may be nil (offline).
	Engine   *diag.Engine
	Headroom float64
	// Exec runs a command and returns its combined output.
	Exec func(ctx context.Context, argv []string, stdin io.Reader) (string, error)
	// LookPath finds a binary (exec.LookPath).
	LookPath func(string) (string, error)
	// BuildVersion reads the module version recorded in a Go binary.
	BuildVersion func(path string) (string, error)
	Now          func() time.Time
	Sleep        func(ctx context.Context, d time.Duration) error
}

// Defaults fills unset fields with the real implementations.
func (e *Env) Defaults() {
	if e.Net.ChainID == "" {
		e.Net = chain.Onyx
	}
	if e.Headroom <= 0 {
		e.Headroom = 0.20
	}
	if e.Exec == nil {
		e.Exec = ExecCombined
	}
	if e.LookPath == nil {
		e.LookPath = exec.LookPath
	}
	if e.BuildVersion == nil {
		e.BuildVersion = func(p string) (string, error) {
			bi, err := buildinfo.ReadFile(p)
			if err != nil {
				return "", err
			}
			return bi.Main.Version, nil
		}
	}
	if e.Now == nil {
		e.Now = time.Now
	}
	if e.Sleep == nil {
		e.Sleep = func(ctx context.Context, d time.Duration) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		}
	}
	if e.Engine == nil {
		e.Engine = &diag.Engine{Headroom: e.Headroom}
	}
}

// Target says which node and key a command uses.
type Target struct {
	Gnokey  string // gnokey binary (default "gnokey")
	Key     string // key name in the gnokey keybase
	Home    string // gnokey -home
	ChainID string // default: the network's
	Remote  string // gnokey -remote; default: the network's
	// Password, when set, is fed to gnokey with -insecure-password-stdin.
	Password *string
}

func (e *Env) target(t Target) Target {
	if t.Gnokey == "" {
		t.Gnokey = "gnokey"
	}
	if t.ChainID == "" {
		t.ChainID = e.Net.ChainID
	}
	if t.Remote == "" {
		t.Remote = e.Net.GnokeyRemote
	}
	return t
}

// client returns a chain client for the node t.Remote talks to. Proofs name
// the network's public RPC when the remote is that network (or a relay to
// it); otherwise the remote itself.
func (e *Env) client(t Target) *chain.Client {
	if t.Remote == e.Net.GnokeyRemote || t.ChainID == e.Net.ChainID {
		c := chain.New(e.Net)
		c.RPCOverride = e.RPCOverride
		if t.Remote != e.Net.GnokeyRemote && e.RPCOverride == "" {
			c.RPCOverride = httpBase(t.Remote)
		}
		return c
	}
	base := httpBase(t.Remote)
	return chain.New(chain.Network{Name: t.Remote, ChainID: t.ChainID, RPC: base, GnokeyRemote: t.Remote})
}

func httpBase(remote string) string {
	b := strings.TrimRight(remote, "/")
	switch {
	case strings.HasPrefix(b, "tcp://"):
		return "http://" + strings.TrimPrefix(b, "tcp://")
	case !strings.Contains(b, "://"):
		return "http://" + b
	}
	return strings.TrimSuffix(b, ":443")
}

// common gnokey flags for maketx.
func (t Target) maketxTail() []string {
	a := []string{"-chainid", t.ChainID, "-remote", t.Remote}
	if t.Home != "" {
		a = append(a, "-home", t.Home)
	}
	if t.Password != nil {
		a = append(a, "-insecure-password-stdin")
	}
	return append(a, t.Key)
}

func (t Target) stdin() io.Reader {
	if t.Password != nil {
		return strings.NewReader(*t.Password + "\n")
	}
	return nil
}

// Confirm asks before broadcasting. It returns true only for an explicit yes.
type Confirm func(prompt string) bool

// AskLine returns a Confirm that prints prompt to w and reads one line from r
// byte by byte (so nothing meant for gnokey is swallowed).
func AskLine(r io.Reader, w io.Writer) Confirm {
	return func(prompt string) bool {
		fmt.Fprint(w, prompt+" [y/N] ")
		var b bytes.Buffer
		one := make([]byte, 1)
		for {
			n, err := r.Read(one)
			if n == 1 {
				if one[0] == '\n' {
					break
				}
				b.WriteByte(one[0])
			}
			if err != nil {
				break
			}
		}
		a := strings.ToLower(strings.TrimSpace(b.String()))
		return a == "y" || a == "yes"
	}
}

// ReadPassword reads one line from r byte by byte.
func ReadPassword(r io.Reader) string {
	var b bytes.Buffer
	one := make([]byte, 1)
	for {
		n, err := r.Read(one)
		if n == 1 {
			if one[0] == '\n' {
				break
			}
			b.WriteByte(one[0])
		}
		if err != nil {
			break
		}
	}
	return strings.TrimRight(b.String(), "\r")
}

// ExecCombined runs argv and returns stdout+stderr. A nil stdin means the
// process's own stdin.
func ExecCombined(ctx context.Context, argv []string, stdin io.Reader) (string, error) {
	c := exec.CommandContext(ctx, argv[0], argv[1:]...)
	var b bytes.Buffer
	c.Stdout, c.Stderr = &b, &b
	if stdin != nil {
		c.Stdin = stdin
	} else {
		c.Stdin = os.Stdin
	}
	err := c.Run()
	return b.String(), err
}

// sized runs fix on argv (simulate only) and returns its result.
func (e *Env) sized(ctx context.Context, argv []string, t Target) (*fix.Result, error) {
	return fix.Run(ctx, argv, fix.Options{Headroom: e.Headroom, Engine: e.Engine, Exec: e.Exec, Stdin: t.stdin(), Stderr: io.Discard})
}

// send broadcasts argv once and returns gnokey's output, its parse, and the
// diagnosis when it failed.
func (e *Env) send(ctx context.Context, argv []string, t Target) (string, gnokey.Output, *diag.Diagnosis) {
	out, _ := e.Exec(ctx, argv, t.stdin())
	p := gnokey.ParseOutput(out)
	if p.OK && p.Error == "" {
		return out, p, nil
	}
	d := e.Engine.Diagnose(ctx, diag.FailureFromOutput(out, argv))
	return out, p, &d
}

// keyAddress finds a key's address with `gnokey list`.
func (e *Env) keyAddress(ctx context.Context, t Target) (string, []string, error) {
	argv := []string{t.Gnokey, "list"}
	if t.Home != "" {
		argv = append(argv, "-home", t.Home)
	}
	out, err := e.Exec(ctx, argv, strings.NewReader(""))
	if err != nil && out == "" {
		return "", argv, err
	}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		// "0. hangover-test (local) - addr: g1… pub: gpub1…, path: <nil>"
		line := sc.Text()
		_, rest, ok := strings.Cut(line, ". ")
		if !ok {
			continue
		}
		name, _, _ := strings.Cut(rest, " ")
		if name != t.Key {
			continue
		}
		_, a, ok := strings.Cut(rest, "addr: ")
		if !ok {
			continue
		}
		addr, _, _ := strings.Cut(a, " ")
		return addr, argv, nil
	}
	return "", argv, nil
}

func stamp(t time.Time) string { return t.UTC().Format("15:04:05Z") }
