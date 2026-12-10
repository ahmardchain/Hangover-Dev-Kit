package diag

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	// The node's VM panic log (gno.land/pkg/sdk/vm/keeper.go doRecover):
	//   panic: <message>
	//   <Func> at <pkgpath>/<file>.gno:<line>
	rePanicMsg   = regexp.MustCompile(`(?m)^panic: (.*)$`)
	reVMPanic    = regexp.MustCompile(`VM panic: ([^\n]*)`)
	rePanicFrame = regexp.MustCompile(`(?m)^\s*(\S+) at (gno\.land/[^\s:]+)/([^/\s:]+\.gno):(\d+)\s*$`)
	// p/<addr>/whyfail: "<realm path>: <Func>: <code>: <detail>"
	reWhyfail = regexp.MustCompile(`^(gno\.land/r/\S+): ([A-Za-z_][A-Za-z0-9_]*): ([a-z][a-z0-9_]*): (.*)$`)
)

// ParsePanic extracts a realm panic from a node log, or nil.
func ParsePanic(text string) *PanicInfo {
	msg := ""
	if m := rePanicMsg.FindStringSubmatch(text); m != nil {
		msg = strings.TrimSpace(m[1])
	} else if m := reVMPanic.FindStringSubmatch(text); m != nil {
		msg = strings.TrimSpace(m[1])
	}
	frames := rePanicFrame.FindAllStringSubmatch(text, -1)
	if msg == "" && len(frames) == 0 {
		return nil
	}
	p := &PanicInfo{Message: msg}
	seen := map[string]bool{}
	for _, fr := range frames {
		line, _ := strconv.Atoi(fr[4])
		key := fr[1] + fr[2] + fr[3] + fr[4]
		if seen[key] {
			continue
		}
		seen[key] = true
		p.Frames = append(p.Frames, Frame{Func: fr[1], Pkg: fr[2], File: fr[3], Line: line})
	}
	p.Whyfail = decodeWhyfail(p)
	return p
}

// decodeWhyfail decodes a structured panic, and only accepts it when the realm
// and function it names are on the stack: the message alone is just text.
func decodeWhyfail(p *PanicInfo) *Whyfail {
	m := reWhyfail.FindStringSubmatch(p.Message)
	if m == nil {
		return nil
	}
	w := &Whyfail{Realm: m[1], Func: m[2], Code: m[3], Detail: m[4]}
	for _, fr := range p.Frames {
		if fr.Pkg == w.Realm && fr.Func == w.Func {
			return w
		}
	}
	return nil
}

// realmFrame is the first frame not inside a pure package (the realm code
// that panicked, rather than a helper such as whyfail.Abort).
func realmFrame(p *PanicInfo) *Frame {
	for i := range p.Frames {
		if strings.HasPrefix(p.Frames[i].Pkg, "gno.land/r/") {
			return &p.Frames[i]
		}
	}
	if len(p.Frames) > 0 {
		return &p.Frames[0]
	}
	return nil
}

func rulePanic(e *Engine, ctx context.Context, f *Failure) *Diagnosis {
	p := ParsePanic(f.Text)
	if p == nil {
		return nil
	}
	d := &Diagnosis{Class: Panic, Label: Verified, Panic: p}
	fr := realmFrame(p)
	where := ""
	if fr != nil {
		where = fmt.Sprintf("%s in %s/%s:%d", fr.Func, fr.Pkg, fr.File, fr.Line)
		d.Facts = append(d.Facts, Fact{Text: "the panic was raised at " + where})
	}
	d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("panic message: %q", p.Message)})
	if w := p.Whyfail; w != nil {
		d.Explanation = fmt.Sprintf("The realm %s refused the call in %s with the structured reason %q: %s. This is the realm's own check, decoded exactly from its whyfail panic (realm and function match the stack).", w.Realm, w.Func, w.Code, w.Detail)
		d.Fix = fmt.Sprintf("Meet the condition %s.%s checks for %q, then call again. Codes are stable, so scripts can branch on %q.", shortPath(w.Realm), w.Func, w.Code, w.Code)
	} else {
		d.Explanation = fmt.Sprintf("The realm's own code panicked%s with %q. The transaction was rolled back; only the fee was charged. The message is the realm author's, so it says which precondition failed.", ifWhere(where), p.Message)
		d.Fix = "Read the realm's check at that line (see source) and meet it: the argument values, the caller, or the realm's current state. If you wrote the realm, consider p/…/whyfail so callers get a stable code."
	}
	if fr != nil && e.Chain != nil {
		if src, proof, err := e.Chain.File(ctx, fr.Pkg, fr.File); err == nil && src != "" {
			d.Source = snippet(fr.Pkg, fr.File, fr.Line, src, e.Chain.Net.Gnoweb)
			d.Source.Proof = &proof
			if fr.Line <= len(strings.Split(src, "\n")) {
				d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("on-chain source line %d: %s", fr.Line, strings.TrimSpace(strings.Split(src, "\n")[fr.Line-1])), Proof: &proof})
			}
		}
	}
	return d
}

func ifWhere(w string) string {
	if w == "" {
		return ""
	}
	return " (" + w + ")"
}

func shortPath(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

func snippet(pkg, file string, line int, src, gnoweb string) *Snippet {
	lines := strings.Split(src, "\n")
	first := line - 3
	if first < 1 {
		first = 1
	}
	last := line + 2
	if last > len(lines) {
		last = len(lines)
	}
	s := &Snippet{Pkg: pkg, File: file, Line: line, First: first}
	if first <= last {
		s.Lines = lines[first-1 : last]
	}
	if gnoweb != "" {
		s.URL = fmt.Sprintf("%s/%s$source&file=%s#L%d", gnoweb, strings.TrimPrefix(pkg, "gno.land/"), file, line)
	}
	return s
}

func (e *Engine) unknown(ctx context.Context, f *Failure) *Diagnosis {
	d := &Diagnosis{Class: Unknown, Label: Inferred, Confidence: "low"}
	raw := firstNonEmpty(f.Detail, f.Error)
	if raw == "" {
		d.Explanation = "Hangover found no error in this input. Paste the whole gnokey output (stdout and stderr: run it with 2>&1)."
		d.Fix = "Re-run your command as: gnokey maketx … 2>&1 | hangover explain"
		return d
	}
	d.Explanation = "No Hangover rule matches this error yet. The chain's own message is below."
	d.Fix = "Hangover has no rule for this error yet. Read the chain's message below; if you work out the cause, add it to the casebook (command below) so the next person gets the answer."
	if strings.Contains(raw, "internal error") || strings.Contains(f.Text, "recovered:") {
		d.Explanation = "The node hit an internal error (a recovered Go panic in the VM), not a check your transaction failed. These usually point at a VM bug or a package that is not live."
	}
	return d
}

var (
	reNum   = regexp.MustCompile(`-?\d+`)
	reAddr  = regexp.MustCompile(`g1[0-9a-z]{38}`)
	reQuote = regexp.MustCompile(`"[^"]*"`)
)

// Signature is a stable key for a failure, used to look it up in the
// casebook: class plus the realm and normalized message for panics.
func Signature(d Diagnosis, f Failure) string {
	switch d.Class {
	case Panic:
		if d.Panic != nil && d.Panic.Whyfail != nil {
			// whyfail codes are stable by contract, so the key leaves out
			// the free-text detail.
			w := d.Panic.Whyfail
			return "whyfail|" + w.Realm + "|" + w.Func + "|" + w.Code
		}
		if d.Panic != nil {
			pkg := ""
			if fr := realmFrame(d.Panic); fr != nil {
				pkg = fr.Pkg
			}
			return "panic|" + pkg + "|" + NormalizeMessage(d.Panic.Message)
		}
	case Unknown:
		return "unknown|" + NormalizeMessage(firstNonEmpty(f.Detail, f.Error))
	}
	return string(d.Class)
}

// NormalizeMessage strips the parts of an error that vary between runs:
// numbers, addresses and quoted values.
func NormalizeMessage(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	s = reAddr.ReplaceAllString(s, "<addr>")
	s = reQuote.ReplaceAllString(s, `"…"`)
	s = reNum.ReplaceAllString(s, "N")
	if len(s) > 160 {
		s = s[:160]
	}
	return s
}
