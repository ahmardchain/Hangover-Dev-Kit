// Command agentdocs writes the "Connect your AI agent" material from
// internal/mcp (tool list, tool docs, agent prompt), so the playground,
// llms.txt and the README cannot drift from what the MCP server serves:
//
//   - web/index.html, between <!-- agents:start --> and <!-- agents:end -->
//
//   - web/llms.txt
//
//   - docs/REFERENCE.md, between <!-- agents:start --> and <!-- agents:end -->
//
//     go run ./scripts/agentdocs
package main

import (
	"fmt"
	"html"
	"os"
	"regexp"
	"strings"

	"github.com/ahmardchain/hangover/internal/mcp"
)

const (
	site      = "https://hangover-pied.vercel.app"
	repo      = "https://github.com/ahmardchain/Hangover-Dev-Kit"
	install   = "go install github.com/ahmardchain/hangover/cmd/hangover@latest"
	download  = "curl -fsSL https://github.com/ahmardchain/Hangover-Dev-Kit/releases/latest/download/hangover_$(uname -s)_$(uname -m).tar.gz | tar -xz hangover && sudo mv hangover /usr/local/bin/"
	releases  = "https://github.com/ahmardchain/Hangover-Dev-Kit/releases/latest"
	claudeAdd = "claude mcp add hangover -- hangover mcp"
	jsonCfg   = `{ "mcpServers": { "hangover": { "command": "hangover", "args": ["mcp"] } } }`
	demoURL   = repo + "/blob/main/docs/agent-demo.md"
	hosted    = site + "/mcp"
	hostedAdd = "claude mcp add --transport http hangover-hosted " + site + "/mcp"
)

// hostedLimits mirrors internal/mcp/http.go.
var hostedLimits = fmt.Sprintf("explain_tx and explain_output only (no fix_command, doctor, deploy or call: they need your gnokey and keys). Stateless Streamable HTTP, one JSON-RPC message per POST. At most %d requests per minute per IP and %d per minute overall, per server instance; requests up to %d KiB and %d seconds. No accounts, no keys, nothing stored. For unlimited use and the local tools, install it and run `hangover mcp` locally.",
	mcp.PerIPPerMinute, mcp.AllPerMinute, mcp.MaxBody>>10, int(mcp.RequestTimeout.Seconds()))

// client config locations, each checked against the vendor's docs on 2026-12-10.
type client struct{ Name, Where, Doc string }

var clients = []client{
	{"Claude Code", "`claude mcp add` writes it for you (local scope by default; `--scope project` writes `.mcp.json` in the project root, `--scope user` writes `~/.claude.json`).", "https://code.claude.com/docs/en/mcp"},
	{"Cursor", "`~/.cursor/mcp.json` for every project, or `.cursor/mcp.json` in one project.", "https://cursor.com/docs/context/mcp"},
	{"Claude Desktop", "macOS `~/Library/Application Support/Claude/claude_desktop_config.json`, Windows `%APPDATA%\\Claude\\claude_desktop_config.json` (Settings → Developer → Edit Config opens it). Use the absolute path to `hangover` here, e.g. the output of `echo $(go env GOPATH)/bin/hangover`: apps started from the dock may not have Go's bin folder on their PATH.", "https://modelcontextprotocol.io/docs/develop/connect-local-servers"},
}

var tick = regexp.MustCompile("`([^`]+)`")

func h(s string) string { return tick.ReplaceAllString(html.EscapeString(s), "<code>$1</code>") }

func pre(id, text string) string {
	return fmt.Sprintf(`<div class="cmd"><pre id="%s">%s</pre><button class="copy" type="button" data-copy="%s">Copy</button></div>`, id, html.EscapeString(text), id)
}

func section() string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	w(`<section class="band agents" id="agents" aria-labelledby="agents-h"><div class="wrap">`)
	w(`<h2 id="agents-h">Connect your AI agent</h2>`)
	w(`<p class="lede">Coding agents guess gnokey flags too. Give them Hangover over MCP, so they read the cause before they retry.</p>`)
	w(`<div class="agrid"><div>`)
	w(`<h3>1. Install: download the binary or go install</h3>`)
	w(`<p class="sub">Linux or macOS, no Go needed</p>%s<p class="note">Windows and every other build: <a href="%s">latest release</a>.</p>`, pre("a-download", download), releases)
	w(`<p class="sub">Or with Go 1.24+</p>%s<p class="note">The binary lands in <code>$(go env GOPATH)/bin</code>.</p>`, pre("a-install", install))
	w(`<h3>2. Connect</h3>`)
	w(`<p class="sub">Claude Code</p>%s`, pre("a-claude", claudeAdd))
	w(`<p class="sub">Cursor, Claude Desktop and other clients that read an <code>mcpServers</code> file</p>%s`, pre("a-json", jsonCfg))
	w(`<dl class="where">`)
	for _, c := range clients {
		w(`<dt>%s</dt><dd>%s <a href="%s">docs</a></dd>`, html.EscapeString(c.Name), h(c.Where), c.Doc)
	}
	w(`</dl>`)
	w(`<h3>No install: hosted endpoint</h3>`)
	w(`<p class="sub">For clients that connect to a URL (Streamable HTTP):</p>%s`, pre("a-hosted", hosted))
	w(`<p class="sub">Claude Code</p>%s`, pre("a-hosted-claude", hostedAdd))
	w(`<p class="note">%s</p>`, h(hostedLimits))
	w(`</div><div>`)
	w(`<h3>3. Tools the agent gets</h3>`)
	w(`<table class="tools"><thead><tr><th>Tool</th><th>Takes</th><th>Returns</th></tr></thead><tbody>`)
	for _, d := range mcp.ToolDocs {
		w(`<tr><td><code>%s</code><br><span>%s</span></td><td>%s</td><td>%s</td></tr>`, d.Name, h(d.Summary), h(d.Inputs), h(d.Returns))
	}
	w(`</tbody></table>`)
	w(`<p class="note"><code>fix_command</code> runs your local gnokey with <code>-simulate only</code>, so it needs gnokey installed and never broadcasts. The explain tools need only the network. The server also offers this prompt as the MCP prompt <code>debug_gnokey_failure</code>.</p>`)
	w(`<h3>4. Prompt for your agent</h3>`)
	w(`<p class="sub">Paste into <code>CLAUDE.md</code>, <code>AGENTS.md</code> or <code>.cursorrules</code>.</p>%s`, pre("a-prompt", mcp.AgentPrompt))
	w(`<p class="note">Tested with a real agent on corpus case <code>onyx-deposit-cap</code> and on a failing deploy: <a href="%s">unedited transcript</a>. In the second run the agent skipped step 2; the transcript says so.</p>`, demoURL)
	w(`<p class="note">Agents that read URLs can set themselves up from <a href="llms.txt">/llms.txt</a>.</p>`)
	w(`</div></div></div></section>`)
	return b.String()
}

func llms() string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	w("# Hangover")
	w("")
	w("> Hangover Dev Kit tells Gno.land builders exactly why a transaction failed and hands back a gnokey command that works, so no more guessing gas, fees or deposits.")
	w("")
	w("It explains failed transactions and gnokey commands on the Onyx testnet (onyx-1), labels each claim verified (checked with a chain query) or inferred, and returns a corrected gnokey command with -gas-wanted, -gas-fee and -max-deposit sized from a simulation and live chain prices.")
	w("")
	w("Use it over MCP instead of guessing gnokey flags. Source: %s . Playground: %s .", repo, site)
	w("")
	w("## Install")
	w("")
	w("Download the binary (Linux or macOS; Windows builds are on %s):", releases)
	w("")
	w("    %s", download)
	w("")
	w("Or with Go 1.24+:")
	w("")
	w("    %s", install)
	w("")
	w("## Connect (MCP over stdio)")
	w("")
	w("Claude Code:")
	w("")
	w("    %s", claudeAdd)
	w("")
	w("Clients that read an mcpServers JSON file:")
	w("")
	w("    %s", jsonCfg)
	w("")
	for _, c := range clients {
		w("- %s: %s (%s)", c.Name, c.Where, c.Doc)
	}
	w("")
	w("## Hosted endpoint (no install)")
	w("")
	w("    %s", hosted)
	w("")
	w("Claude Code: `%s`. %s", hostedAdd, hostedLimits)
	w("")
	w("## Tools")
	w("")
	for _, d := range mcp.ToolDocs {
		w("- %s: %s Takes %s. Returns %s.", d.Name, d.Summary, d.Inputs, d.Returns)
	}
	w("")
	w("fix_command, doctor, deploy and call need gnokey installed locally. fix_command and doctor never broadcast; deploy and call broadcast only with confirm \"yes\", which an agent may set only after the user approves the exact command. The server also serves the MCP prompt debug_gnokey_failure with the text below.")
	w("")
	w("## Prompt for agents")
	w("")
	w("Add to CLAUDE.md, AGENTS.md or .cursorrules:")
	w("")
	for _, l := range strings.Split(mcp.AgentPrompt, "\n") {
		w("    %s", l)
	}
	w("")
	w("## More")
	w("")
	w("- Agent transcript: %s", demoURL)
	w("- README: %s#readme", repo)
	w("- Verified facts behind every rule: %s/blob/main/docs/VERIFIED.md", repo)
	return b.String()
}

func readme() string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	w("Download the binary or `go install` it ([Install the CLI](#install-the-cli)), then connect it:")
	w("")
	w("```bash\n%s\n```", claudeAdd)
	w("")
	w("Other clients read an `mcpServers` file:\n\n```json\n%s\n```\n", jsonCfg)
	for _, c := range clients {
		w("- **%s:** %s ([docs](%s))", c.Name, c.Where, c.Doc)
	}
	w("")
	w("**No install:** a hosted endpoint at `%s` (Streamable HTTP). Claude Code: `%s`. %s", hosted, hostedAdd, hostedLimits)
	w("")
	w("| Tool | Takes | Returns |\n|---|---|---|")
	for _, d := range mcp.ToolDocs {
		w("| `%s`: %s | %s | %s |", d.Name, d.Summary, strings.ReplaceAll(d.Inputs, "|", "\\|"), d.Returns)
	}
	w("")
	w("`fix_command` needs gnokey installed locally and never broadcasts. The server also supports MCP `prompts`: `prompts/get debug_gnokey_failure` returns the prompt below, with the failed command and output appended when the client passes them.")
	w("")
	w("**Prompt for your agent** (for `CLAUDE.md`, `AGENTS.md` or `.cursorrules`):")
	w("")
	w("```text\n%s\n```", mcp.AgentPrompt)
	w("")
	w("Tested with a real coding agent on corpus case `onyx-deposit-cap` and on a failing deploy whose returned command then worked first time: [agent-demo.md](agent-demo.md) (unedited; in one run the agent skipped step 2, and the transcript says so). Agents that read URLs can use [%s/llms.txt](%s/llms.txt).", site, site)
	return b.String()
}

func splice(path, body string) {
	b, err := os.ReadFile(path)
	if err != nil {
		fail(err)
	}
	s := string(b)
	const start, end = "<!-- agents:start -->", "<!-- agents:end -->"
	i, j := strings.Index(s, start), strings.Index(s, end)
	if i < 0 || j < i {
		fail(fmt.Errorf("%s: markers %s / %s not found", path, start, end))
	}
	s = s[:i+len(start)] + "\n" + body + "\n" + s[j:]
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		fail(err)
	}
}

func fail(err error) { fmt.Fprintln(os.Stderr, err); os.Exit(1) }

func main() {
	splice("web/index.html", section())
	splice("docs/REFERENCE.md", readme())
	if err := os.WriteFile("web/llms.txt", []byte(llms()), 0o644); err != nil {
		fail(err)
	}
	fmt.Println("agent docs written: web/index.html, docs/REFERENCE.md, web/llms.txt")
}
