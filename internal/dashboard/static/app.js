"use strict";
(function () {
  const $ = (id) => document.getElementById(id);
  const PROVIDERS = ["claude-code", "codex", "antigravity", "openrouter", "chatgpt"];
  const COLORS = { "claude-code": "var(--p-claude)", codex: "var(--p-codex)", antigravity: "var(--p-antigravity)", openrouter: "var(--p-openrouter)", chatgpt: "var(--p-chatgpt)", unknown: "var(--p-unknown)" };
  const LABELS = { "claude-code": "Claude Code", codex: "Codex", antigravity: "Antigravity", openrouter: "OpenRouter", chatgpt: "ChatGPT", unknown: "Other" };
  const state = { days: 30, page: "overview", logOffset: 0 };

  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  const num = (n) => Number(n || 0).toLocaleString();
  const compact = (n) => Intl.NumberFormat(undefined, { notation: "compact", maximumFractionDigits: 1 }).format(n || 0);
  const usd = (n) => (n ? "$" + Number(n).toFixed(n < 1 ? 4 : 2) : "–");
  const ms = (n) => (!n ? "–" : n < 1000 ? n + " ms" : (n / 1000).toFixed(1) + " s");
  const when = (unix) => (unix ? new Date(unix * 1000).toLocaleString() : "–");

  async function api(path, opts = {}) {
    const res = await fetch("api/" + path, {
      credentials: "same-origin",
      ...opts,
      headers: { "Content-Type": "application/json", "X-Agid-Dashboard": "1", ...(opts.headers || {}) },
    });
    if (res.status === 401) {
      const body = await res.json().catch(() => ({}));
      showLogin(body.password_set);
      throw new Error("login required");
    }
    const body = await res.json();
    if (!res.ok) throw new Error(body.error || res.statusText);
    return body;
  }

  // ---- login ----
  function showLogin(passwordSet) {
    $("app").classList.add("hidden");
    $("login").classList.remove("hidden");
    if (passwordSet === false) {
      $("login-hint").textContent = "No dashboard password is set. Run `agid dashboard` on this machine to get a sign-in link.";
    }
  }
  $("login-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    $("login-error").textContent = "";
    const res = await fetch("api/login", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ password: $("password").value }) });
    if (res.ok) { $("login").classList.add("hidden"); start(); }
    else $("login-error").textContent = res.status === 429
      ? "Too many attempts. Try again in 15 minutes, or run `agid dashboard` on this machine for a sign-in link."
      : "Wrong password.";
  });
  $("logout").addEventListener("click", async () => { await api("logout", { method: "POST" }).catch(() => {}); location.reload(); });

  // ---- theme ----
  // brand/theme.js sets data-theme before the page paints (the pick, or else the system setting) and
  // keeps it current; this button names the other theme and picks it.
  const root = document.documentElement;
  const isDark = () => root.dataset.theme === "dark";
  const showTheme = () => { $("theme").textContent = isDark() ? "Light theme" : "Dark theme"; };
  new MutationObserver(showTheme).observe(root, { attributes: true, attributeFilter: ["data-theme"] });
  showTheme();
  $("theme").addEventListener("click", () => window.subsrelayTheme.pick(isDark() ? "light" : "dark"));

  // ---- navigation ----
  const PLANS = { free: "Free", cloud: "Cloud", business: "Business" };
  const TITLES = { start: "Get started", overview: "Overview", usage: "Usage", logs: "Logs", keys: "API keys", providers: "Providers", settings: "Settings" };
  function go(page) {
    if (!TITLES[page]) page = "overview";
    state.page = page;
    document.querySelectorAll(".page").forEach((el) => el.classList.add("hidden"));
    $("page-" + page).classList.remove("hidden");
    document.querySelectorAll(".sidebar a").forEach((a) => a.classList.toggle("active", a.dataset.page === page));
    $("page-title").textContent = TITLES[page];
    $("range").classList.toggle("hidden", !["overview", "usage"].includes(page));
    load();
  }
  window.addEventListener("hashchange", () => go(location.hash.slice(1)));
  $("range").addEventListener("click", (e) => {
    const d = e.target.dataset.days;
    if (!d) return;
    state.days = Number(d);
    document.querySelectorAll("#range button").forEach((b) => b.classList.toggle("active", b === e.target));
    load();
  });

  function load() {
    const f = { start: loadStart, overview: loadOverview, usage: loadUsage, logs: loadLogs, keys: loadKeys, providers: loadProviders, settings: loadSettings }[state.page];
    f().catch((err) => { if (err.message !== "login required") console.error(err); });
  }

  // ---- get started ----
  // What is left to set up: the agents (each with a test prompt), the link to the SubsRelay
  // account, and a first API key. While a link waits for approval in the portal, the page asks
  // for the link's state every few seconds.
  const setPill = (id, done) => { $(id).className = "pill " + (done ? "ok" : "off"); $(id).textContent = done ? "Done" : "To do"; };
  let linkTimer = 0;
  // Each agent's last test prompt, by name, so the page keeps it when it asks /start again.
  const tests = {};
  async function loadStart() {
    clearTimeout(linkTimer);
    const d = await api("start");
    const agents = d.agents.filter((a) => a.enabled);
    setPill("agents-state", agents.some((a) => a.ready));
    $("agents-list").innerHTML = agents.map((a) => `<div class="step-row" data-agent="${esc(a.name)}">
        <span class="name"><span class="dot" style="background:${COLORS[a.name] || COLORS.unknown}"></span>${esc(LABELS[a.name] || a.name)}</span>
        <span class="pill ${a.ready ? "ok" : "err"}">${a.ready ? "ready" : "not ready"}</span>
        <span class="detail muted small">${esc(a.detail)}</span>
        ${a.testable ? `<button type="button" data-test="${esc(a.name)}"${tests[a.name]?.running ? " disabled" : ""}>Send a test prompt</button>` : ""}
        <span class="result small ${tests[a.name]?.cls || ""}">${esc(tests[a.name]?.text || "")}</span></div>`).join("") ||
      `<p class="muted">No agents are set up yet. Run <code>agid setup</code> on this computer.</p>`;

    const acct = d.account, link = d.link;
    $("step-link").classList.toggle("hidden", !acct);
    if (acct) {
      setPill("link-state", acct.linked);
      $("link-text").textContent = acct.linked
        ? `Linked to ${acct.account || "your account"}${PLANS[acct.plan] ? " on " + PLANS[acct.plan] : ""}.`
        : "SubsRelay needs a free account. Requests are refused until this computer is linked.";
      $("link-start").parentElement.classList.toggle("hidden", acct.linked || link.running);
      $("link-pending").classList.toggle("hidden", acct.linked || !link.running || !link.code);
      $("link-error").textContent = acct.linked ? "" : link.error || "";
      if (!acct.linked && link.running && link.code) {
        $("link-code").textContent = link.code;
        $("link-url").href = link.url;
        $("link-wait").textContent = "Waiting for you to approve it" + (link.expires ? ` (until ${new Date(link.expires * 1000).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })})` : "") + "…";
      }
      if (!acct.linked && link.running) linkTimer = setTimeout(waitForLink, 3000);
    }
    setPill("key-state", d.keys > 0);
    $("base-url").textContent = $("app-url").textContent = d.base_url;
    setPill("app-state", d.used);
    $("app-text").innerHTML = d.used
      ? `An app has called SubsRelay. See its requests in <a href="#logs">Logs</a>.`
      : d.keys > 0 ? "This step is done when an app sends its first request with one of your keys." : "Create an API key first.";
    return d;
  }
  // While a link waits for approval, ask only for its state (/start runs every agent's checks),
  // and load the whole page again once it ends or a new code shows.
  async function waitForLink() {
    if (state.page !== "start") return;
    const d = await api("link").catch(() => null);
    if (!d || (d.link.running && !d.account?.linked && (d.link.code || "") === $("link-code").textContent)) {
      linkTimer = setTimeout(waitForLink, 3000);
      return;
    }
    loadStart().catch(() => {});
  }
  $("link-start").addEventListener("click", async () => {
    $("link-error").textContent = "";
    $("link-start").disabled = true;
    try { await api("link", { method: "POST" }); } catch (err) { if (err.message !== "login required") $("link-error").textContent = err.message; }
    $("link-start").disabled = false;
    loadStart().catch(() => {});
  });
  $("key-go").addEventListener("click", () => { location.hash = "keys"; });
  $("agents-list").addEventListener("click", async (e) => {
    const name = e.target.dataset.test;
    if (!name) return;
    // Shown in whichever row the page has drawn by the time the reply comes.
    const show = (t) => {
      tests[name] = t;
      const row = $("agents-list").querySelector(`[data-agent="${CSS.escape(name)}"]`);
      if (!row) return;
      const out = row.querySelector(".result"), btn = row.querySelector("[data-test]");
      out.className = "result small " + t.cls;
      out.textContent = t.text;
      if (btn) btn.disabled = !!t.running;
    };
    show({ running: true, cls: "muted", text: "Waiting for a reply…" });
    try {
      const r = await api(`providers/${encodeURIComponent(name)}/test`, { method: "POST" });
      show(r.ok ? { cls: "", text: `Replied “${r.reply}” in ${r.seconds.toFixed(1)} s.` } : { cls: "error", text: r.error });
    } catch (err) { show({ cls: "error", text: err.message }); }
  });

  // ---- settings ----
  // The working folder and the dashboard password are saved to config.toml and used at once. Who
  // can reach the API is only shown: a new address needs TLS settings and a restart. Starting at
  // login is the system's own setting (a logon task, launchd or systemd), shown where it exists.
  const say = (id, text, ok) => { $(id).className = "small " + (ok ? "result-ok" : "error"); $(id).textContent = text.charAt(0).toUpperCase() + text.slice(1); };
  async function loadSettings() {
    const d = await api("settings");
    if (document.activeElement !== $("ws-input")) $("ws-input").value = d.workspace;
    $("reach-text").innerHTML = d.local
      ? `Only this computer, at <code>${esc(d.listen)}</code>.`
      : `Address <code>${esc(d.listen)}</code>. Programs on other computers that can reach it can use the API with a key.`;
    $("config-file").textContent = $("ws-config").textContent = d.config_file;
    // Reached from other computers, the folder is shown but changed only in config.toml.
    $("ws-input").readOnly = !d.local;
    $("ws-save").classList.toggle("hidden", !d.local);
    $("ws-remote").classList.toggle("hidden", d.local);
    $("pw-state").className = "pill " + (d.password_set ? "ok" : "off");
    $("pw-state").textContent = d.password_set ? "Set" : "Not set";
    $("pw-text").innerHTML = d.password_set
      ? "Sign in with this password, or with a one-time link from <code>agid dashboard</code> on this computer."
      : "Without a password, you sign in with one-time links from <code>agid dashboard</code> on this computer. Set one to sign in from the browser alone.";
    $("pw-current-row").classList.toggle("hidden", !d.password_set);
    $("pw-current").required = d.password_set;
    $("pw-remove").classList.toggle("hidden", !d.password_set);
    $("pw-save").textContent = d.password_set ? "Change password" : "Set password";
    showStartAtLogin(d.start_at_login);
    loadUninstall().catch((err) => { if (err.message !== "login required") console.error(err); });
    return d;
  }
  function showStartAtLogin(st) {
    $("login-start").classList.toggle("hidden", !st.available);
    if (!st.available) return;
    $("login-start-state").className = "pill " + (st.on ? "ok" : "off");
    $("login-start-state").textContent = st.on ? "On" : "Off";
    $("login-start-text").innerHTML = st.on
      ? "SubsRelay starts in the background when you sign in to this computer."
      : "SubsRelay doesn&rsquo;t start by itself. After a restart, run <code>agid serve</code> to start it.";
    $("login-start-toggle").textContent = st.on ? "Turn off" : "Turn on";
    $("login-start-toggle").dataset.on = st.on ? "1" : "";
    if (st.error) say("login-start-result", st.error, false);
  }
  $("login-start-toggle").addEventListener("click", async () => {
    const on = !$("login-start-toggle").dataset.on;
    $("login-start-toggle").disabled = true;
    $("login-start-result").textContent = "";
    try {
      showStartAtLogin(await api("settings/start-at-login", { method: "POST", body: JSON.stringify({ on }) }));
      say("login-start-result", on ? "Turned on. SubsRelay keeps running now too." : "Turned off. SubsRelay keeps running until you restart or sign out.", true);
    } catch (err) { if (err.message !== "login required") say("login-start-result", err.message, false); }
    $("login-start-toggle").disabled = false;
  });
  $("ws-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    $("ws-result").textContent = "";
    try {
      const r = await api("settings/workspace", { method: "POST", body: JSON.stringify({ workspace: $("ws-input").value }) });
      $("ws-input").value = r.workspace;
      say("ws-result", "Saved. New runs use this folder.", true);
    } catch (err) { if (err.message !== "login required") say("ws-result", err.message, false); }
  });
  async function savePassword(password) {
    $("pw-result").textContent = "";
    try {
      const r = await api("settings/password", { method: "POST", body: JSON.stringify({ current: $("pw-current").value, password }) });
      $("pw-current").value = $("pw-new").value = "";
      await loadSettings();
      say("pw-result", r.password_set ? "Password saved." : "Password removed. Sign in with a link from agid dashboard from now on.", true);
    } catch (err) { if (err.message !== "login required") say("pw-result", err.message, false); }
  }
  $("pw-form").addEventListener("submit", (e) => { e.preventDefault(); savePassword($("pw-new").value); });
  $("pw-remove").addEventListener("click", () => {
    if (!$("pw-current").value) { say("pw-result", "Enter the current password to remove it.", false); $("pw-current").focus(); return; }
    savePassword("");
  });

  // ---- uninstall ----
  // Remove everything, or the program only, as `agid uninstall` does. The page shows what each
  // removes and keeps here, and asks once more. The server answers, then stops and deletes its
  // files, so the page ends on a screen of its own and asks the server nothing more.
  let unPlan = null;
  const unMode = () => (document.querySelector('input[name="un-mode"]:checked') || {}).value;
  async function loadUninstall() {
    const d = await api("uninstall");
    $("uninstall").classList.toggle("hidden", !d.available);
    if (!d.available) return;
    unPlan = d;
    // Reached from other computers, it is uninstalled only on this computer.
    $("un-remote").classList.toggle("hidden", d.local);
    document.querySelectorAll('input[name="un-mode"]').forEach((i) => { i.disabled = !d.local; });
    showUninstallPlan();
  }
  function showUninstallPlan() {
    const m = unMode(), p = m && unPlan && unPlan[m];
    $("un-plan").classList.toggle("hidden", !p);
    $("un-go").disabled = !p || !unPlan.local;
    $("un-go").textContent = m === "program" ? "Remove the program" : m === "everything" ? "Remove everything" : "Uninstall";
    if (!p) return;
    const items = (xs) => (xs || []).map((x) => `<li>${esc(x)}</li>`).join("");
    $("un-removes").innerHTML = items(p.removes);
    $("un-keeps").innerHTML = items(p.keeps);
  }
  document.querySelectorAll('input[name="un-mode"]').forEach((i) => i.addEventListener("change", showUninstallPlan));
  function showSteps(id, steps) {
    $(id).innerHTML = steps.map((s) => `<li class="${s.error ? "fail" : ""}">${esc(s.what)}${s.error ? ": " + esc(s.error) : ""}</li>`).join("");
    $(id).classList.toggle("hidden", !steps.length);
  }
  $("un-go").addEventListener("click", async () => {
    const m = unMode();
    if (!m) return;
    const ask = m === "everything"
      ? "Remove SubsRelay and everything it keeps on this computer? Your API keys, settings and usage are deleted. This can't be undone."
      : "Remove the SubsRelay program? Your settings, API keys and data stay for a later install.";
    if (!window.confirm(ask)) return;
    $("un-go").disabled = true;
    $("un-result").textContent = "";
    $("un-steps").classList.add("hidden");
    try {
      // Not api(): a failure here comes with the steps taken, to show them.
      const res = await fetch("api/uninstall", { method: "POST", credentials: "same-origin",
        headers: { "Content-Type": "application/json", "X-Agid-Dashboard": "1" }, body: JSON.stringify({ mode: m }) });
      const body = await res.json().catch(() => ({}));
      if (res.status === 401) { showLogin(body.password_set); return; }
      if (!res.ok) {
        say("un-result", body.error || res.statusText, false);
        if (body.steps) showSteps("un-steps", body.steps);
        $("un-go").disabled = false;
        return;
      }
      showGone(m, body);
    } catch (err) {
      say("un-result", err.message, false);
      $("un-go").disabled = false;
    }
  });
  function showGone(m, r) {
    showSteps("gone-steps", (r.steps || []).concat([{ what: m === "everything"
      ? `Deleting the data folder ${r.data_dir} and the agid program, ${r.program}, as SubsRelay stops`
      : `Deleting the agid program, ${r.program}, as SubsRelay stops` }]));
    $("gone-text").textContent = m === "everything"
      ? "To use SubsRelay again, install it from subsrelay.com."
      : `Your settings, API keys and data are still in ${r.data_dir}. Install SubsRelay again from subsrelay.com to carry on where you left off.`;
    $("app").classList.add("hidden");
    $("gone").classList.remove("hidden");
    document.title = "SubsRelay is uninstalled";
  }

  // ---- overview ----
  async function loadOverview() {
    const d = await api("overview?days=" + state.days);
    const s = d.summary;
    const errRate = s.requests ? ((s.errors / s.requests) * 100).toFixed(1) + "%" : "–";
    const tiles = [
      ["Requests", num(s.requests), s.errors ? num(s.errors) + " failed" : "no failures"],
      ["Tokens", compact(s.input_tokens + s.output_tokens), compact(s.input_tokens) + " in · " + compact(s.output_tokens) + " out"],
      ["Estimated cost", usd(s.cost_usd), "API-equivalent; plans are not billed per token"],
      ["Error rate", errRate, ""],
      ["Latency", ms(s.p50_latency_ms), "p95 " + ms(s.p95_latency_ms)],
      ["First token", ms(s.p50_ttft_ms), "median, streamed requests"],
    ];
    const a = d.account;
    if (a && a.linked) {
      const plan = PLANS[a.plan] || "No plan";
      tiles.unshift(["Plan", plan, a.account || "SubsRelay account"]);
    }
    const notice = a && a.problem;
    $("plan-notice").classList.toggle("hidden", !notice);
    $("plan-notice").innerHTML = notice
      ? `<strong>Requests are refused.</strong> ${esc(notice)}` +
        (a.checkin_error ? `<div class="muted small">Last check-in failed: ${esc(a.checkin_error)}</div>` : "")
      : "";
    $("tiles").innerHTML = tiles.map(([l, v, sub]) => `<div class="tile"><div class="label">${esc(l)}</div><div class="value">${esc(v)}</div><div class="sub">${esc(sub)}</div></div>`).join("");
    const days = dayRange(d.since, state.days);
    const present = PROVIDERS.filter((p) => d.series.some((x) => x.provider === p)).concat(d.series.some((x) => !PROVIDERS.includes(x.provider)) ? ["unknown"] : []);
    $("legend-req").innerHTML = present.map((p) => `<span><i style="background:${COLORS[p]}"></i>${esc(LABELS[p])}</span>`).join("");
    $("chart-requests").innerHTML = stackedBars(days, d.series, present, (x) => x.requests, num);
    $("chart-tokens").innerHTML = stackedBars(days, d.series, present, (x) => x.input_tokens + x.output_tokens, compact);
  }

  function dayRange(since, n) {
    const out = [];
    const [y, m, dd] = since.split("-").map(Number);
    for (let i = 0; i < n; i++) {
      const t = new Date(y, m - 1, dd + i);
      out.push(`${t.getFullYear()}-${String(t.getMonth() + 1).padStart(2, "0")}-${String(t.getDate()).padStart(2, "0")}`);
    }
    return out;
  }

  // Stacked bars: each provider's share of a day's total.
  function stackedBars(days, series, providers, value, fmt) {
    const byDay = {};
    for (const x of series) {
      const p = PROVIDERS.includes(x.provider) ? x.provider : "unknown";
      (byDay[x.day] ||= {})[p] = ((byDay[x.day] || {})[p] || 0) + value(x);
    }
    const totals = days.map((d) => providers.reduce((a, p) => a + ((byDay[d] || {})[p] || 0), 0));
    const max = Math.max(...totals);
    if (!max) return `<div class="empty">No requests in this period yet.</div>`;
    const W = 900, H = 220, L = 48, B = 24, T = 8;
    const step = niceStep(max / 4);
    const top = Math.ceil(max / step) * step;
    const bw = (W - L) / days.length;
    const y = (v) => T + (H - T - B) * (1 - v / top);
    let svg = `<svg viewBox="0 0 ${W} ${H}" role="img">`;
    for (let v = 0; v <= top; v += step) {
      svg += `<line class="grid" x1="${L}" x2="${W}" y1="${y(v)}" y2="${y(v)}"/><text x="${L - 6}" y="${y(v) + 4}" text-anchor="end">${esc(fmt(v))}</text>`;
    }
    const labelEvery = Math.ceil(days.length / 10);
    days.forEach((d, i) => {
      let base = 0;
      const x = L + i * bw + bw * 0.15, w = Math.max(1, bw * 0.7);
      const tip = [d].concat(providers.map((p) => `${LABELS[p]}: ${fmt((byDay[d] || {})[p] || 0)}`)).join("\n");
      svg += `<g><title>${esc(tip)}</title>`;
      for (const p of providers) {
        const v = (byDay[d] || {})[p] || 0;
        if (!v) continue;
        svg += `<rect x="${x}" y="${y(base + v)}" width="${w}" height="${y(base) - y(base + v)}" style="fill:${COLORS[p]}"/>`;
        base += v;
      }
      svg += `</g>`;
      if (i % labelEvery === 0) svg += `<text x="${x + w / 2}" y="${H - 6}" text-anchor="middle">${esc(d.slice(5))}</text>`;
    });
    return svg + `</svg>`;
  }

  function niceStep(raw) {
    if (raw <= 1) return 1;
    const p = Math.pow(10, Math.floor(Math.log10(raw)));
    for (const m of [1, 2, 2.5, 5, 10]) if (raw <= m * p) return m * p;
    return 10 * p;
  }

  // ---- usage ----
  async function loadUsage() {
    const [k, m] = await Promise.all([api("usage?by=key&days=" + state.days), api("usage?by=model&days=" + state.days)]);
    const head = (first) => `<tr><th>${first}</th><th class="num">Requests</th><th class="num">Errors</th><th class="num">Input tokens</th><th class="num">Output tokens</th><th class="num">Est. cost</th><th class="num">Avg latency</th><th>Last used</th></tr>`;
    const row = (label, g) => `<tr><td>${label}</td><td class="num">${num(g.requests)}</td><td class="num">${num(g.errors)}</td><td class="num">${num(g.input_tokens)}</td><td class="num">${num(g.output_tokens)}</td><td class="num">${usd(g.cost_usd)}</td><td class="num">${ms(g.avg_latency_ms)}</td><td>${esc(when(Math.floor(g.last_used / 1000)))}</td></tr>`;
    $("usage-keys").innerHTML = head("Key") + (k.rows.map((g) => row(esc(g.label) + ` <span class="muted small">${esc(g.key)}</span>`, g)).join("") || emptyRow(8));
    $("usage-models").innerHTML = head("Model") + (m.rows.map((g) => row(`<span class="dot" style="background:${COLORS[g.provider] || COLORS.unknown}"></span>` + esc(g.label), g)).join("") || emptyRow(8));
  }
  const emptyRow = (n) => `<tr><td colspan="${n}" class="empty">No requests in this period yet.</td></tr>`;

  // ---- logs ----
  async function loadLogs() {
    const q = new URLSearchParams({ limit: 50, offset: state.logOffset });
    if ($("f-provider").value) q.set("provider", $("f-provider").value);
    if ($("f-model").value) q.set("model", $("f-model").value.trim());
    if ($("f-errors").checked) q.set("errors", "1");
    const d = await api("logs?" + q);
    $("logs-table").innerHTML = `<tr><th>Time</th><th>Key</th><th>Model</th><th>Status</th><th class="num">Latency</th><th class="num">Tokens in/out</th><th class="num">Cost</th><th class="num">Tools</th><th>Error</th></tr>` +
      (d.rows.map((r) => `<tr><td>${esc(new Date(r.ts).toLocaleString())}</td><td>${esc(r.key_name)}</td><td><span class="dot" style="background:${COLORS[r.provider] || COLORS.unknown}"></span>${esc(r.model)}${r.streamed ? ' <span class="muted small">stream</span>' : ""}</td><td><span class="pill ${r.status < 400 ? "ok" : "err"}">${r.status}</span></td><td class="num">${ms(r.latency_ms)}</td><td class="num">${num(r.input_tokens)} / ${num(r.output_tokens)}</td><td class="num">${usd(r.cost_usd)}</td><td class="num">${r.tool_calls || ""}</td><td class="wrap">${esc(r.error_type ? r.error_type + ": " + r.error_message : "")}</td></tr>`).join("") || emptyRow(9));
    $("prev").disabled = state.logOffset === 0;
    $("next").disabled = d.rows.length < 50;
  }
  $("f-apply").addEventListener("click", () => { state.logOffset = 0; loadLogs(); });
  $("prev").addEventListener("click", () => { state.logOffset = Math.max(0, state.logOffset - 50); loadLogs(); });
  $("next").addEventListener("click", () => { state.logOffset += 50; loadLogs(); });

  // ---- keys ----
  async function loadKeys() {
    const d = await api("keys");
    // Global keys work through Cloud; until this machine's plan has Cloud, keys are local only.
    const anyGlobal = d.keys.some((k) => k.scope === "global" && !k.revoked_at);
    $("key-scope").classList.toggle("hidden", !d.cloud);
    if (!d.cloud) $("key-scope").value = "local";
    const showScope = d.cloud || anyGlobal;
    $("key-profile").innerHTML = d.profiles.sort((a, b) => a.name.localeCompare(b.name)).map((p) => `<option value="${esc(p.name)}" ${p.name === "readonly" ? "selected" : ""}>${esc(p.name)}</option>`).join("");
    const pill = { active: "ok", disabled: "off", expired: "err", revoked: "err" };
    $("keys-table").innerHTML = `<tr><th>Name</th><th>Key</th><th>Profile</th>${showScope ? "<th>Scope</th>" : ""}<th>Created</th><th>Last used</th><th>Expires</th><th>Status</th><th></th></tr>` +
      (d.keys.map((k) => {
        const live = !k.revoked_at;
        const actions = live ? [
          `<button data-rotate="${esc(k.id)}">Rotate</button>`,
          k.status === "disabled" ? `<button data-enable="${esc(k.id)}">Enable</button>` : k.active ? `<button data-disable="${esc(k.id)}">Disable</button>` : "",
          k.scope === "global" ? `<button data-scope="${esc(k.id)}" data-to="local">Make local</button>`
            : d.cloud ? `<button data-scope="${esc(k.id)}" data-to="global">Make global</button>` : "",
          `<button data-revoke="${esc(k.id)}">Revoke</button>`,
        ].filter(Boolean).join(" ") : "";
        return `<tr><td>${esc(k.name)}</td><td><code>${esc(k.prefix)}</code></td><td>${esc(k.profile)}</td>${showScope ? `<td>${esc(k.scope)}</td>` : ""}<td>${esc(when(k.created_at))}</td><td>${esc(when(k.last_used_at))}</td><td>${esc(k.expires_at ? when(k.expires_at) : "never")}</td><td><span class="pill ${pill[k.status] || ""}">${esc(k.status)}</span></td><td class="actions">${actions}</td></tr>`;
      }).join("") || emptyRow(showScope ? 9 : 8));
  }
  $("key-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      const d = await api("keys", { method: "POST", body: JSON.stringify({ name: $("key-name").value, profile: $("key-profile").value, expires_days: Number($("key-expiry").value), scope: $("key-scope").value }) });
      showNewKey(d);
      $("key-name").value = "";
      loadKeys();
    } catch (err) { alertError(err); }
  });
  // The new key, once, with what a program needs to use it: the base URL, the models its profile
  // allows, and a request to try from a terminal (curl, or PowerShell's Invoke-RestMethod on Windows).
  let newKey = null;
  function showNewKey(d) {
    newKey = d;
    $("new-key-value").textContent = d.key;
    $("new-key-url").textContent = d.base_url;
    const models = d.models || [];
    $("new-key-models").innerHTML = models.length
      ? models.slice(0, 6).map((m) => `<code>${esc(m)}</code>`).join(" ") + (models.length > 6 ? ` <span class="muted small">and ${models.length - 6} more (GET /v1/models lists them)</span>` : "")
      : `<span class="muted">None yet: this key&rsquo;s profile allows no model that is set up. See Providers.</span>`;
    const os = (navigator.userAgentData && navigator.userAgentData.platform) || navigator.platform || "";
    showTry(/^Win/i.test(os) ? "ps" : "sh");
    $("new-key").classList.remove("hidden");
    $("new-key").scrollIntoView({ block: "nearest" });
  }
  function showTry(shell) {
    const d = newKey, model = (d.models || [])[0] || "MODEL";
    const body = JSON.stringify({ model, messages: [{ role: "user", content: "Say hello" }] });
    $("new-key-try").textContent = shell === "ps"
      ? `(Invoke-RestMethod ${d.base_url}/chat/completions -Method Post \`\n  -Headers @{ Authorization = "Bearer ${d.key}" } \`\n  -ContentType "application/json" \`\n  -Body '${body}').choices[0].message.content`
      : `curl ${d.base_url}/chat/completions \\\n  -H "Authorization: Bearer ${d.key}" \\\n  -H "Content-Type: application/json" \\\n  -d '${body}'`;
    document.querySelectorAll(".try .tabs button").forEach((b) => b.setAttribute("aria-selected", String(b.dataset.shell === shell)));
  }
  document.querySelector(".try .tabs").addEventListener("click", (e) => { if (e.target.dataset.shell) showTry(e.target.dataset.shell); });
  $("new-key-done").addEventListener("click", () => {
    $("new-key").classList.add("hidden");
    $("new-key-value").textContent = $("new-key-try").textContent = "";
    newKey = null;
  });
  // Copy buttons copy the text of the element they name.
  document.addEventListener("click", async (e) => {
    const id = e.target.dataset && e.target.dataset.copy;
    if (!id) return;
    const text = $(id).textContent;
    try { await navigator.clipboard.writeText(text); } catch {
      const r = document.createRange(); r.selectNodeContents($(id));
      const sel = window.getSelection(); sel.removeAllRanges(); sel.addRange(r);
      return;
    }
    const was = e.target.textContent;
    e.target.textContent = "Copied";
    setTimeout(() => { e.target.textContent = was; }, 1500);
  });
  $("keys-table").addEventListener("click", async (e) => {
    const { revoke, rotate, disable, enable, scope, to } = e.target.dataset;
    if (disable) {
      try { await api(`keys/${encodeURIComponent(disable)}/disable`, { method: "POST" }); loadKeys(); } catch (err) { alertError(err); }
    } else if (enable) {
      try { await api(`keys/${encodeURIComponent(enable)}/enable`, { method: "POST" }); loadKeys(); } catch (err) { alertError(err); }
    } else if (scope) {
      if (to === "global" && !window.confirm("Make this key global? It will also work through Cloud, from anywhere.")) return;
      try { await api(`keys/${encodeURIComponent(scope)}/scope`, { method: "POST", body: JSON.stringify({ scope: to }) }); loadKeys(); } catch (err) { alertError(err); }
    } else if (revoke) {
      if (!window.confirm("Revoke this key? Programs using it will stop working.")) return;
      try { await api(`keys/${encodeURIComponent(revoke)}/revoke`, { method: "POST" }); loadKeys(); } catch (err) { alertError(err); }
    } else if (rotate) {
      if (!window.confirm("Replace this key with a new one? The old key stops working now; give programs the new key.")) return;
      try { const d = await api(`keys/${encodeURIComponent(rotate)}/rotate`, { method: "POST" }); showNewKey(d); loadKeys(); } catch (err) { alertError(err); }
    }
  });
  function alertError(err) { if (err.message !== "login required") window.alert(err.message); }

  // ---- providers ----
  async function loadProviders() {
    $("providers-grid").innerHTML = `<div class="card muted">Checking providers…</div>`;
    const d = await api("providers");
    const cards = d.providers.map((p) => `<div class="card"><h3><span class="dot" style="background:${COLORS[p.name] || COLORS.unknown}"></span>${esc(LABELS[p.name] || p.name)}</h3>
      <div><span class="pill ${!p.enabled ? "" : p.ready ? "ok" : "err"}">${!p.enabled ? "not set up" : p.ready ? "ready" : p.too_old ? "needs an update" : p.signed_in || p.check_failed ? "not ready" : "needs sign-in"}</span></div>
      ${p.version ? `<div class="muted small">Version ${esc(p.version)}</div>` : ""}${p.detail ? `<div class="muted small">${esc(p.detail)}</div>` : ""}</div>`);
    if (d.openrouter_key) {
      const k = d.openrouter_key;
      cards.push(`<div class="card"><h3>OpenRouter credits</h3><div>Used ${usd(k.usage)}${k.limit != null ? " of " + usd(k.limit) : ""}</div><div class="muted small">${k.is_free_tier ? "Free tier" : "Paid account"}</div></div>`);
    }
    cards.push(`<div class="card"><h3>Server</h3><div class="muted small">Listening on ${esc(d.listen)}</div><div class="muted small">Workspace ${esc(d.workspace)}</div><div class="muted small">Change providers with <code>agid providers</code></div></div>`);
    $("providers-grid").innerHTML = cards.join("");
    $("models").innerHTML = `<tr><th>Model id</th><th>Provider</th></tr>` + (d.models.map((m) => `<tr><td><code>${esc(m.id)}</code></td><td>${esc(LABELS[m.provider] || m.provider)}</td></tr>`).join("") || emptyRow(2));
  }

  // ---- version and update notice ----
  // The running version, and a notice when a newer release is out. "Not now" hides the notice
  // for that release until a newer one comes out. Where SubsRelay can update itself, Update now
  // installs the release and restarts SubsRelay, and the page waits for the new version.
  async function loadVersion() {
    const d = await api("version");
    $("version").textContent = d.version && d.version !== "dev" ? " · " + d.version : "";
    let later = null;
    try { later = localStorage.getItem("subsrelay-update-later"); } catch {}
    $("update").classList.toggle("hidden", !d.update || later === d.update);
    if (!d.update) return;
    $("update-title").textContent = `SubsRelay ${d.update} is out (you have ${d.version})`;
    $("update-command").textContent = d.command;
    $("update-now-row").classList.toggle("hidden", !d.can_update);
    $("update-how").textContent = d.can_update
      ? "Update now downloads it, checks it and restarts SubsRelay with it, which takes a few seconds. Your keys and settings stay as they are. Or run this in a terminal on this computer:"
      : "To update, run this in a terminal on this computer. SubsRelay restarts with the new version, and your keys and settings stay as they are.";
    $("update-now").onclick = () => updateNow(d.update);
    $("update-later").onclick = () => {
      try { localStorage.setItem("subsrelay-update-later", d.update); } catch {}
      $("update").classList.add("hidden");
    };
  }

  async function updateNow(release) {
    const busy = (on) => { $("update-now").disabled = on; $("update-later").disabled = on; };
    const say = (text) => { $("update-state").textContent = text; };
    busy(true);
    say(`Downloading SubsRelay ${release}…`);
    let r;
    try {
      r = await api("update", { method: "POST" });
    } catch (err) {
      busy(false);
      say(err.message === "login required" ? "" : err.message);
      return;
    }
    if (!r.restarting) {
      $("update-now").classList.add("hidden");
      say(`SubsRelay ${r.version} is installed. Stop SubsRelay where it runs and start it again (agid serve) to use it.`);
      return;
    }
    say(`Restarting SubsRelay with ${r.version}…`);
    // The old SubsRelay answers until it stops, then nothing does until the new one starts.
    const until = Date.now() + 90000;
    while (Date.now() < until) {
      await new Promise((ok) => setTimeout(ok, 1000));
      const res = await fetch("api/version", { credentials: "same-origin", headers: { "X-Agid-Dashboard": "1" } }).catch(() => null);
      if (res && res.status === 401) return location.reload(); // the new one asks to sign in again
      const v = res && res.ok ? await res.json().catch(() => null) : null;
      if (v && v.version === r.version) return location.reload();
    }
    say("SubsRelay hasn't come back yet. Check it with `agid service status`, or start it with `agid service restart`.");
  }

  // Opens the page in the address, or else Get started while something there is left to do.
  async function start() {
    $("app").classList.remove("hidden");
    loadVersion().catch((err) => { if (err.message !== "login required") console.error(err); });
    let page = location.hash.slice(1);
    if (!page) {
      const d = await api("start").catch(() => null);
      // A slow CLI check can finish after the user has opened Providers.
      if (location.hash) return;
      page = d && ((d.account && !d.account.linked) || !d.keys || !d.agents.some((a) => a.ready)) ? "start" : "overview";
    }
    go(page);
  }
  // Probe the session, then start.
  fetch("api/keys", { credentials: "same-origin" }).then(async (r) => {
    if (r.status === 401) { const b = await r.json().catch(() => ({})); showLogin(b.password_set); } else start();
  });
})();
