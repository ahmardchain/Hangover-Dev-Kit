// Hangover playground: loads the engine (Go compiled to WebAssembly), runs it
// on a tx hash or pasted gnokey output, and draws the diagnosis. Every value
// from the engine or the chain is set with textContent, never as markup.
{
  const $ = (id) => document.getElementById(id);
  const el = (tag, props = {}, ...kids) => {
    const n = document.createElement(tag);
    for (const [k, v] of Object.entries(props)) {
      if (k === "class") n.className = v;
      else if (k === "text") n.textContent = v;
      else n.setAttribute(k, v);
    }
    for (const k of kids) if (k != null && k !== false) n.append(k);
    return n;
  };
  const DEFAULT = "onyx-deposit-cap";
  let examples = [];
  let mode = "tx";
  let ready = false;
  let pending = null;

  function setMode(m) {
    mode = m;
    $("m-tx").setAttribute("aria-pressed", m === "tx");
    $("m-out").setAttribute("aria-pressed", m === "out");
    $("f-tx").hidden = m !== "tx";
    $("f-out").hidden = m !== "out";
  }
  $("m-tx").onclick = () => setMode("tx");
  $("m-out").onclick = () => setMode("out");

  // ---- engine ----
  async function loadEngine() {
    const go = new Go();
    const res = await fetch("hangover.wasm");
    if (!res.ok) throw new Error("hangover.wasm: HTTP " + res.status);
    const total = Number(res.headers.get("Content-Length")) || 0;
    const reader = res.body.getReader();
    const parts = [];
    let got = 0;
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      parts.push(value);
      got += value.length;
      const mb = (got / 1048576).toFixed(1);
      $("load").textContent = total ? `Fetching the engine… ${mb} of ${(total / 1048576).toFixed(1)} MB` : `Fetching the engine… ${mb} MB received`;
      $("bar").firstElementChild.style.width = total ? `${Math.min(100, (100 * got) / total)}%` : `${Math.min(95, got / 120000)}%`;
    }
    const bytes = new Uint8Array(got);
    let off = 0;
    for (const p of parts) { bytes.set(p, off); off += p.length; }
    const readyEvt = new Promise((r) => addEventListener("hangover-ready", r, { once: true }));
    const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
    go.run(instance);
    await readyEvt;
    ready = true;
    $("go").disabled = false;
    $("go").textContent = "Explain";
    $("load").textContent = "Engine ready. Tx lookups query Onyx's indexer and RPC directly.";
    $("bar").hidden = true;
    if (pending) { const p = pending; pending = null; p(); }
  }

  // ---- examples ----
  async function loadExamples() {
    examples = await (await fetch("examples.json")).json();
    const fails = examples.filter((x) => x.class !== "success");
    $("n-cases").textContent = fails.length;
    $("n-tx").textContent = fails.filter((x) => x.tx).length;
    $("n-cls").textContent = new Set(fails.map((x) => x.class)).size;
    $("exlist").replaceChildren(...examples.map((x) => {
      const b = el("button", { class: "ex", type: "button", "data-id": x.id },
        el("b", { text: x.class.replaceAll("_", " ") }),
        el("span", { text: x.tx ? "Onyx tx" : "gnokey capture" }),
        el("i", { text: x.summary }));
      b.onclick = () => { pick(x); window.scrollTo({ top: $("slip").offsetTop - 12, behavior: matchMedia("(max-width:820px)").matches ? "smooth" : "auto" }); };
      return b;
    }));
  }

  function pick(x) {
    for (const b of document.querySelectorAll(".ex")) b.setAttribute("aria-current", b.dataset.id === x.id);
    if (x.tx) { setMode("tx"); $("tx").value = x.tx; }
    else { setMode("out"); $("out").value = x.output; $("cmd").value = x.command || ""; }
    setURL({ ex: x.id });
    run(x);
  }

  function setURL(params) {
    const u = new URL(location.href);
    u.search = new URLSearchParams(params).toString();
    history.replaceState(null, "", u);
  }

  // ---- run ----
  $("form").onsubmit = (e) => {
    e.preventDefault();
    for (const b of document.querySelectorAll(".ex")) b.setAttribute("aria-current", "false");
    if (mode === "tx") {
      const h = $("tx").value.trim();
      if (!h) return;
      setURL({ tx: h });
      run({ tx: h });
    } else {
      const o = $("out").value;
      if (!o.trim()) return;
      setURL({});
      run({ output: o, command: $("cmd").value.trim() });
    }
  };

  async function run(x) {
    if (!ready) {
      pending = () => run(x);
      $("slip").replaceChildren(el("p", { class: "state", text: "Waiting for the engine to load…" }));
      return;
    }
    $("go").disabled = true;
    $("slip").className = "slip";
    $("slip").replaceChildren(el("p", { class: "state", text: x.tx ? "Looking the transaction up on Onyx…" : "Reading the output…" }));
    try {
      const json = x.tx ? await hangover.explainTx(x.tx) : await hangover.explainOutput(x.output, x.command || "");
      draw(JSON.parse(json), x);
    } catch (err) {
      $("slip").replaceChildren(el("p", { class: "state err", text: "Could not diagnose: " + err.message }));
    } finally {
      $("go").disabled = false;
    }
  }

  // copy buttons in the static "Connect your AI agent" section
  document.querySelectorAll("button[data-copy]").forEach((btn) => {
    btn.onclick = async () => {
      const text = document.getElementById(btn.dataset.copy).textContent;
      try { await navigator.clipboard.writeText(text); btn.textContent = "Copied"; }
      catch { btn.textContent = "Select and copy"; }
      setTimeout(() => (btn.textContent = "Copy"), 1500);
    };
  });

  // ---- draw ----
  function sec(title, ...body) {
    return el("div", { class: "sec" }, el("h3", { text: title }), ...body);
  }
  function copyBlock(text, note) {
    const pre = el("pre", { text });
    const btn = el("button", { class: "copy", type: "button", text: "Copy" });
    btn.onclick = async () => {
      try { await navigator.clipboard.writeText(text); btn.textContent = "Copied"; }
      catch { btn.textContent = "Select and copy"; }
      setTimeout(() => (btn.textContent = "Copy"), 1500);
    };
    return el("div", {}, el("div", { class: "cmd" }, pre, btn), note ? el("div", { class: "note", text: note }) : null);
  }
  function proof(p) {
    if (!p || !p.curl) return null;
    return el("details", {}, el("summary", { text: "proof: " + (p.what || "the query") }), el("pre", { text: "$ " + p.curl }));
  }

  function draw(d, x) {
    const ok = d.class === "success";
    const s = $("slip");
    s.className = ok ? "slip ok" : "slip";
    const label = d.label === "verified"
      ? el("span", { class: "label verified", text: "✔ verified" })
      : el("span", { class: "label inferred", text: "~ inferred" + (d.confidence ? `, ${d.confidence} confidence` : "") });
    const ctx = [];
    const i = d.input || {};
    if (i.tx_hash) ctx.push(`tx ${i.tx_hash}`);
    if (i.height) ctx.push(`height ${i.height.toLocaleString("en")}`);
    if (i.msg_type) ctx.push(i.msg_type);
    if (i.pkg_path) ctx.push(i.pkg_path + (i.func ? "." + i.func : ""));
    if (i.simulated) ctx.push("caught in simulation, nothing charged");
    const kids = [
      el("div", { class: "class" }, d.class, label),
      el("p", { class: "cause", text: d.title }),
      ctx.length ? el("p", { class: "ctx", text: ctx.join(" · ") }) : null,
    ];
    if (i.tx_url) kids.push(el("p", { class: "ctx" }, el("a", { href: i.tx_url, target: "_blank", rel: "noopener", text: "view the tx on gnoweb" })));
    if (d.explanation) kids.push(sec("Why", el("p", { text: d.explanation })));
    if (d.panic && d.panic.frames && d.panic.frames.length) {
      kids.push(sec("Stack", el("pre", { text: d.panic.frames.map((f) => `${f.func} at ${f.pkg}/${f.file}:${f.line}`).join("\n") })));
    }
    if (d.source && d.source.lines) {
      const pre = el("pre", { class: "src" });
      d.source.lines.forEach((ln, k) => {
        const n = d.source.first + k;
        pre.append(el("span", { class: n === d.source.line ? "ln on" : "ln" }, el("span", { class: "n", text: String(n) }), ln));
      });
      kids.push(sec(`On-chain source, ${d.source.file}:${d.source.line}`, pre,
        d.source.url ? el("p", { class: "ctx" }, el("a", { href: d.source.url, target: "_blank", rel: "noopener", text: "open in gnoweb" })) : null,
        proof(d.source.proof)));
    }
    if (d.compile_errors && d.compile_errors.length) {
      kids.push(sec("Compile errors", el("pre", { text: d.compile_errors.map((c) => `${c.file}:${c.line}:${c.col}: ${c.msg}`).join("\n") })));
    }
    if (d.migrations && d.migrations.length) {
      kids.push(sec("API migration", ...d.migrations.map((m) => el("div", { class: "mig" },
        el("strong", { text: m.title || m.id }),
        m.old ? el("p", {}, "was ", el("code", { text: m.old })) : null,
        m.new ? el("p", {}, "now ", el("code", { text: m.new })) : null,
        m.hint ? el("p", { text: m.hint }) : null))));
    }
    if (d.fix) kids.push(sec(ok ? "Next" : "Fix", el("p", { text: d.fix })));
    if (d.command) kids.push(sec("Command", copyBlock(d.command, d.command_note)));
    if (d.casebook) {
      kids.push(sec(`Casebook entry #${d.casebook.id}, ${d.casebook.votes} votes (community-written)`,
        el("p", { text: d.casebook.explanation }), el("p", { text: "Fix: " + d.casebook.fix })));
    }
    if (d.facts && d.facts.length) {
      kids.push(sec("Evidence", el("ul", { class: "facts" }, ...d.facts.map((f) => el("li", {}, f.text, proof(f.proof))))));
    }
    if (d.raw_error) kids.push(el("details", { class: "sec" }, el("summary", { text: "what the chain said, verbatim" }), el("pre", { text: d.raw_error })));
    const ex = x && x.id ? examples.find((e) => e.id === x.id) : null;
    if (ex) kids.push(el("p", { class: "share", text: "Source: " + ex.source + ". Link to this example: " + location.href }));
    s.replaceChildren(...kids);
  }

  // ---- boot ----
  const q = new URLSearchParams(location.search);
  loadExamples().then(() => {
    if (q.get("tx")) { setMode("tx"); $("tx").value = q.get("tx"); run({ tx: q.get("tx") }); }
    else {
      const x = examples.find((e) => e.id === (q.get("ex") || DEFAULT)) || examples[0];
      if (x) pick(x);
    }
  }).catch((e) => { $("exlist").textContent = "Could not load examples: " + e.message; });
  loadEngine().catch((e) => {
    $("load").textContent = "The engine failed to load: " + e.message;
    $("load").className = "hint err";
  });
}
