// Package gnokey parses what gnokey prints and rewrites gnokey command lines.
//
// Formats verified against gno v1.8.1-rc.1 (tm2/pkg/crypto/keys/client) and
// real captures in corpus/captures.
package gnokey

import (
	"regexp"
	"strconv"
	"strings"
)

// Output is the parsed result block gnokey prints for maketx.
type Output struct {
	Raw          string
	OK           bool // printed "OK!"
	GasWanted    int64
	GasUsed      int64
	Height       int64
	StorageDelta int64 // bytes
	StorageFee   int64 // ugnot
	TotalTxCost  int64
	Info         string
	TxHash       string
	PkgPath      string
	// Suggested is gnokey's own "suggested gas-wanted" (5% margin) if printed.
	Suggested int64
	// Estimated is "estimated gas usage" printed by -simulate only.
	Estimated int64
	// SuggestedFee is the "gas fee: NNNugnot" printed by -simulate only.
	SuggestedFee int64
	// GasPrice is "current gas price: 1ugnot/1000gas" if printed.
	GasPrice string
	// Error is the "Data:" line of the --= Error =-- block.
	Error string
	// Detail is the most specific message trace (the chain's own text).
	Detail    string
	Simulated bool // HEIGHT 0 and no hash: nothing reached a block
}

var (
	reField   = regexp.MustCompile(`(?m)^(GAS WANTED|GAS USED|HEIGHT|STORAGE DELTA|STORAGE FEE|TOTAL TX COST|INFO|TX HASH|PKGPATH):[ \t]*(.*)$`)
	reNum     = regexp.MustCompile(`-?\d+`)
	reSugg    = regexp.MustCompile(`suggested gas-wanted \(gas used \+ 5%\): (\d+)`)
	reEst     = regexp.MustCompile(`estimated gas usage: (\d+) \(suggested, with \d+% margin: (\d+)\), gas fee: (\d+)ugnot, current gas price: (\S+)`)
	reData    = regexp.MustCompile(`(?m)^Data: (.*)$`)
	reTrace   = regexp.MustCompile(`(?m)^\s*\d+\s+\S+:\d+ - (.*)$`)
	reLogWrap = regexp.MustCompile(`^(deliver|check) transaction failed: log:(msg:\d+,success:false,log:)?`)
)

// ParseOutput parses gnokey stdout+stderr.
func ParseOutput(s string) Output {
	o := Output{Raw: s}
	o.OK = strings.Contains(s, "\nOK!") || strings.HasPrefix(s, "OK!")
	for _, m := range reField.FindAllStringSubmatch(s, -1) {
		v := strings.TrimSpace(m[2])
		num := func() int64 {
			n, _ := strconv.ParseInt(reNum.FindString(v), 10, 64)
			return n
		}
		switch m[1] {
		case "GAS WANTED":
			o.GasWanted = num()
		case "GAS USED":
			o.GasUsed = num()
		case "HEIGHT":
			o.Height = num()
		case "STORAGE DELTA":
			o.StorageDelta = num()
		case "STORAGE FEE":
			o.StorageFee = num()
		case "TOTAL TX COST":
			o.TotalTxCost = num()
		case "INFO":
			o.Info = v
		case "TX HASH":
			o.TxHash = v
		case "PKGPATH":
			o.PkgPath = v
		}
	}
	if m := reSugg.FindStringSubmatch(s); m != nil {
		o.Suggested, _ = strconv.ParseInt(m[1], 10, 64)
	}
	if m := reEst.FindStringSubmatch(s); m != nil {
		o.Estimated, _ = strconv.ParseInt(m[1], 10, 64)
		o.Suggested, _ = strconv.ParseInt(m[2], 10, 64)
		o.SuggestedFee, _ = strconv.ParseInt(m[3], 10, 64)
		o.GasPrice = m[4]
	}
	if m := reData.FindStringSubmatch(s); m != nil {
		o.Error = strings.TrimSpace(m[1])
	}
	o.Detail = Detail(s)
	o.Simulated = o.Height == 0 && o.TxHash == ""
	return o
}

// Detail returns the chain's most specific error message in a gnokey error
// block or a node log: the deepest "N file:line - message" trace whose message
// is not just a wrapper, with "deliver transaction failed: log:" prefixes
// removed.
func Detail(s string) string {
	var best string
	for _, m := range reTrace.FindAllStringSubmatch(s, -1) {
		msg := strings.TrimSpace(m[1])
		msg = reLogWrap.ReplaceAllString(msg, "")
		if msg == "" || strings.HasPrefix(msg, "--= Error =--") {
			continue
		}
		if strings.HasPrefix(msg, "querying") || strings.HasPrefix(msg, "VM panic: ") && best != "" {
			continue
		}
		best = msg
	}
	return best
}

// ---- command lines ----

// Command is a parsed gnokey command line. Flags keep their original order so
// a rewrite changes only what it has to.
type Command struct {
	Bin  string   // gnokey binary as typed
	Sub  []string // e.g. ["maketx","addpkg"]
	Args []Arg
	Pos  []string // positional args after flags (key name, run file)
}

// Arg is one flag occurrence.
type Arg struct {
	Name  string // without dashes
	Value string
	Bool  bool // a flag given without a value (e.g. -broadcast)
	Dash  string
}

// boolean flags gnokey accepts without a value.
var boolFlags = map[string]bool{
	"broadcast": true, "insecure-password-stdin": true, "quiet": true, "json": true,
}

// ParseCommand parses argv (argv[0] is the gnokey binary).
func ParseCommand(argv []string) Command {
	c := Command{}
	if len(argv) == 0 {
		return c
	}
	c.Bin = argv[0]
	i := 1
	for i < len(argv) && !strings.HasPrefix(argv[i], "-") {
		c.Sub = append(c.Sub, argv[i])
		i++
		if len(c.Sub) == 2 || (len(c.Sub) == 1 && c.Sub[0] != "maketx") {
			break
		}
	}
	for i < len(argv) {
		a := argv[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			c.Pos = append(c.Pos, a)
			i++
			continue
		}
		dash := "-"
		if strings.HasPrefix(a, "--") {
			dash = "--"
		}
		name := strings.TrimLeft(a, "-")
		if k, v, ok := strings.Cut(name, "="); ok {
			c.Args = append(c.Args, Arg{Name: k, Value: v, Dash: dash})
			i++
			continue
		}
		if boolFlags[name] || i+1 >= len(argv) {
			c.Args = append(c.Args, Arg{Name: name, Bool: true, Dash: dash})
			i++
			continue
		}
		c.Args = append(c.Args, Arg{Name: name, Value: argv[i+1], Dash: dash})
		i += 2
	}
	return c
}

// Kind returns "addpkg", "call", "run", "send", ... or "".
func (c Command) Kind() string {
	if len(c.Sub) >= 2 && c.Sub[0] == "maketx" {
		return c.Sub[1]
	}
	return ""
}

// Get returns a flag's value.
func (c Command) Get(name string) (string, bool) {
	for _, a := range c.Args {
		if a.Name == name {
			return a.Value, true
		}
	}
	return "", false
}

// Set replaces a flag's value, or appends the flag before positional args.
func (c *Command) Set(name, value string) {
	for i, a := range c.Args {
		if a.Name == name {
			c.Args[i].Value = value
			c.Args[i].Bool = false
			return
		}
	}
	c.Args = append(c.Args, Arg{Name: name, Value: value, Dash: "-"})
}

// Del removes a flag.
func (c *Command) Del(name string) {
	out := c.Args[:0]
	for _, a := range c.Args {
		if a.Name != name {
			out = append(out, a)
		}
	}
	c.Args = out
}

// Argv returns the command as an argv slice.
func (c Command) Argv() []string {
	out := []string{c.Bin}
	out = append(out, c.Sub...)
	for _, a := range c.Args {
		if a.Bool {
			out = append(out, a.Dash+a.Name)
		} else {
			out = append(out, a.Dash+a.Name, a.Value)
		}
	}
	return append(out, c.Pos...)
}

// String renders the command for a shell, one flag per line.
func (c Command) String() string {
	var b strings.Builder
	b.WriteString(Quote(c.Bin))
	for _, s := range c.Sub {
		b.WriteString(" " + s)
	}
	for _, a := range c.Args {
		b.WriteString(" \\\n  " + a.Dash + a.Name)
		if !a.Bool {
			b.WriteString(" " + Quote(a.Value))
		}
	}
	for _, p := range c.Pos {
		b.WriteString(" \\\n  " + Quote(p))
	}
	return b.String()
}

var safe = regexp.MustCompile(`^[A-Za-z0-9_./:=@%+,-]+$`)

// Quote shell-quotes s when needed.
func Quote(s string) string {
	if s != "" && safe.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// SplitShell splits a pasted command line into argv, honouring quotes and
// backslash-newline continuations. It is not a full shell parser.
func SplitShell(s string) []string {
	s = strings.ReplaceAll(s, "\\\r\n", " ")
	s = strings.ReplaceAll(s, "\\\n", " ")
	var out []string
	var cur strings.Builder
	in := false
	var q rune
	esc := false
	for _, r := range s {
		switch {
		case esc:
			// POSIX: inside double quotes a backslash escapes only these.
			if q == '"' && !strings.ContainsRune("\\\"$`", r) {
				cur.WriteRune('\\')
			}
			cur.WriteRune(r)
			esc = false
		case q == '\'':
			if r == q {
				q = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\\':
			esc, in = true, true
		case q == '"':
			if r == q {
				q = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			q = r
			in = true
		case r == ' ' || r == '\t' || r == '\n':
			if in {
				out = append(out, cur.String())
				cur.Reset()
				in = false
			}
		default:
			cur.WriteRune(r)
			in = true
		}
	}
	if in {
		out = append(out, cur.String())
	}
	return out
}
