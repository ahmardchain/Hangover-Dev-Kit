// Command classpage writes the failure-class reference from the engine's own
// class list (diag.Classes, the source of `hangover classes`):
//
//   - web/classes.html, the playground's class reference
//   - docs/FAILURE-CLASSES.md, the table between <!-- classes:start --> and <!-- classes:end -->
//
// Each class links to a real example from corpus/cases.yaml that the
// playground runs on load (?ex=<id>).
//
//	go run ./scripts/classpage
package main

import (
	"fmt"
	"html"
	"os"
	"regexp"
	"strings"

	"github.com/ahmardchain/hangover/internal/corpus"
	"github.com/ahmardchain/hangover/internal/diag"
)

const (
	site = "https://hangover-pied.vercel.app"
	repo = "https://github.com/ahmardchain/Hangover-Dev-Kit"
)

// Preferred examples: our own Onyx failures with proof the fix works.
var prefer = map[string]string{
	"out_of_gas":       "onyx-addpkg-oog",
	"package_not_live": "onyx-call-own-parked",
	"realm_panic":      "onyx-whyfail-onchain",
	"insufficient_fee": "onyx-addpkg-fee",
	"signature":        "onyx-chainid",
}

type ex struct{ id, summary, kind string }

func examples() map[string]ex {
	cases, err := corpus.Load(".")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	out := map[string]ex{}
	pick := func(c corpus.Case) ex {
		k := "gnokey capture"
		if c.Tx != "" {
			k = "Onyx tx"
		}
		return ex{c.ID, c.Summary, k}
	}
	for _, c := range cases {
		if prefer[c.Class] == c.ID {
			out[c.Class] = pick(c)
		}
	}
	for _, c := range cases { // otherwise the first Onyx tx, then the first capture
		if _, ok := out[c.Class]; !ok && c.Tx != "" {
			out[c.Class] = pick(c)
		}
	}
	for _, c := range cases {
		if _, ok := out[c.Class]; !ok && c.Class != "success" {
			out[c.Class] = pick(c)
		}
	}
	return out
}

var (
	reCode = regexp.MustCompile("`([^`]+)`")
	reLink = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
)

func mdToHTML(s string) string {
	s = html.EscapeString(s)
	s = reLink.ReplaceAllStringFunc(s, func(m string) string {
		p := reLink.FindStringSubmatch(m)
		u := p[2]
		if !strings.HasPrefix(u, "http") {
			u = repo + "/blob/main/" + u
		}
		return `<a href="` + u + `">` + p[1] + `</a>`
	})
	return reCode.ReplaceAllString(s, "<code>$1</code>")
}

func page(ex map[string]ex) string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }
	w(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Hangover: Gno.land failure classes</title>
<meta name="description" content="Every failure class Hangover recognizes on Gno.land (Onyx), what it means, the fix Hangover gives, and a real failure to run in the playground.">
<link rel="preconnect" href="https://fonts.googleapis.com">
<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
<link href="https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600&family=Source+Serif+4:opsz,wght@8..60,600&family=JetBrains+Mono:wght@400&display=swap" rel="stylesheet">
<style>
:root{color-scheme:light dark;--bg:light-dark(#ffffff,#10191e);--ink:light-dark(#121212,#e9eef1);--mute:light-dark(#555c61,#9aa8b0);--red:light-dark(#e3120b,#ff5a4e);--slate:light-dark(#2e6f8e,#7cc0de);--panel:light-dark(#e3ecf0,#18252c);--rule:light-dark(#cfd9de,#2a3a43)}
*{box-sizing:border-box;min-width:0}html,body{margin:0}
body{background:var(--bg);color:var(--ink);font:16px/1.55 Inter,system-ui,sans-serif}
a{color:var(--slate)}
.band{padding:clamp(20px,3vw,40px) max(5vw,16px)}.wrap{max-width:1100px;margin:0 auto}
header{border-bottom:1px solid var(--rule)}
.tab{display:inline-block;background:var(--red);color:#fff;font-weight:600;padding:4px 12px;margin-bottom:14px;text-decoration:none}
h1{font:600 clamp(30px,4vw,44px)/1.08 "Source Serif 4",Georgia,serif;letter-spacing:-.02em;margin:0 0 10px}
.lede{color:var(--mute);margin:0;max-width:70ch}
.cls{border-top:1px solid var(--rule);padding:18px 0;display:grid;grid-template-columns:minmax(0,15rem) minmax(0,1fr);gap:6px 28px}
.cls h2{font:15px "JetBrains Mono",ui-monospace,monospace;color:var(--red);margin:3px 0 0;overflow-wrap:anywhere}
.cls p{margin:0 0 6px}.cls .m{font-weight:600}
.cls .ex{font-size:14px;color:var(--mute)}
code{font:14px "JetBrains Mono",ui-monospace,monospace;overflow-wrap:anywhere}
footer{border-top:1px solid var(--rule);font-size:14px;color:var(--mute)}
@media(max-width:700px){.cls{grid-template-columns:minmax(0,1fr)}}
</style>
</head>
<body>
<header class="band"><div class="wrap">
<a class="tab" href="./">Hangover</a>
<h1>Failure classes</h1>
<p class="lede">Every class Hangover can name on Gno.land, what it means, and the fix it gives. The list is the engine's own, the same one <code>hangover classes</code> prints. Each "see a real one" link opens a real failure in the <a href="./">playground</a> and runs it.</p>
</div></header>
<main class="band"><div class="wrap">
`)
	for _, c := range diag.Classes {
		id := string(c.Class)
		w("<section class=\"cls\" id=\"%s\"><h2>%s</h2><div>\n", id, id)
		w("<p class=\"m\">%s</p>\n", html.EscapeString(strings.ToUpper(c.Title[:1])+c.Title[1:]))
		w("<p>Fix Hangover gives: %s</p>\n", mdToHTML(c.Fix))
		if e, ok := ex[id]; ok {
			w("<p class=\"ex\"><a href=\"./?ex=%s\">See a real one</a> (%s): %s</p>\n", e.id, e.kind, html.EscapeString(e.summary))
		} else {
			w("<p class=\"ex\">No corpus example: anything no rule matches lands here, with the chain's message verbatim.</p>\n")
		}
		w("</div></section>\n")
	}
	w(`</div></main>
<footer class="band"><div class="wrap"><p>Generated from <code>internal/diag/types.go</code> by <code>scripts/classpage</code>. Source: <a href="%s">%s</a></p></div></footer>
</body>
</html>
`, repo, strings.TrimPrefix(repo, "https://"))
	return b.String()
}

// docsLink rewrites a repo-root relative link so it resolves from docs/.
// Absolute URLs are left alone. The playground page rewrites links itself.
func docsLink(md string) string {
	re := regexp.MustCompile(`\]\(([^)\s#]+)\)`)
	return re.ReplaceAllStringFunc(md, func(m string) string {
		u := re.FindStringSubmatch(m)[1]
		if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "mailto:") {
			return m
		}
		return "](../" + u + ")"
	})
}

func readme(ex map[string]ex) string {
	var b strings.Builder
	b.WriteString("| Class | Meaning | Typical fix Hangover gives | Real example |\n|---|---|---|---|\n")
	for _, c := range diag.Classes {
		id := string(c.Class)
		link := "none (no rule matched)"
		if e, ok := ex[id]; ok {
			link = fmt.Sprintf("[run it](%s/?ex=%s)", site, e.id)
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s |\n", id, c.Title, docsLink(c.Fix), link)
	}
	return b.String()
}

func main() {
	ex := examples()
	if err := os.WriteFile("web/classes.html", []byte(page(ex)), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	const path = "docs/FAILURE-CLASSES.md"
	s, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	const a, z = "<!-- classes:start -->\n", "<!-- classes:end -->"
	i, j := strings.Index(string(s), a), strings.Index(string(s), z)
	if i < 0 || j < i {
		fmt.Fprintln(os.Stderr, path+": classes markers not found")
		os.Exit(1)
	}
	out := string(s[:i+len(a)]) + readme(ex) + string(s[j:])
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("class reference written: web/classes.html, " + path)
}
