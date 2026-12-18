// Keep each agent's last result across a refresh, including the link status poll.
const setupTests = new Map<string, { text: string; running?: boolean; failed?: boolean }>()
let setupPoll: number
let setupRevision = 0

async function loadStart(initial?: any) {
  clearTimeout(setupPoll)
  const revision = ++setupRevision
  const data = initial ?? (await api('start'))
  if (state.page !== 'start' || revision !== setupRevision) return
  syncSetup(data)

  const agents = (data.agents ?? []).filter((a) => a.enabled)
  const ready = agents.some((a) => a.ready)
  const account = data.account
  const steps = [...(account ? [!!account.linked] : []), ready, data.keys > 0, !!data.used]
  const done = steps.filter(Boolean).length
  const next = steps.indexOf(false)
  const complete = next === -1
  let current = 0

  // This is an illustration of the route, independent of the connected providers.
  const wires = [
    'M35 25H84C119 25 105 59 140 59H170',
    'M35 75H170',
    'M35 125H84C119 125 105 91 140 91H170',
    'M222 59H252C287 59 273 25 308 25H357',
    'M222 75H357',
    'M222 91H252C287 91 273 125 308 125H357',
  ]
  function diagram() {
    return `<div class="setup-art" role="img" aria-label="Example route from AI providers through agid to connected apps">
      <svg viewBox="0 0 392 150" fill="none" aria-hidden="true">
        ${wires
          .map(
            (path, i) => `<path d="${path}" stroke="var(--line-input)" stroke-width="1.6"/>
          <path class="setup-pulse" style="animation-delay:-${[0.4, 1.6, 2.7, 2.3, 0.2, 1][i]}s" d="${path}" pathLength="100"/>`,
          )
          .join('')}
      </svg>
      ${['claude-code', 'codex', 'antigravity'].map((p, i) => `<span class="setup-node" style="top:${((i + 0.5) * 100) / 3}%">${brand(p, 21)}</span>`).join('')}
      <div class="setup-chip"><img src="brand/mark.svg" width="34" height="34" alt=""></div>
      ${[icon('Workflow', 20), icon('SquareTerminal', 20), icon('PanelsTopLeft', 20)].map((g, i) => `<span class="setup-node setup-output" style="top:${((i + 0.5) * 100) / 3}%">${g}</span>`).join('')}
    </div>`
  }
  function step(title: string, body: string, controls = '') {
    const i = current++
    return `<li class="setup-step ${steps[i] ? 'is-done' : i === next ? 'is-next' : ''}">
      <span class="setup-check" aria-label="${steps[i] ? 'Complete' : 'Incomplete'}">${steps[i] ? icon('Check', 15) : i + 1}</span>
      <div class="setup-copy"><div class="setup-summary"><div><h3>${title}</h3>${body}</div>${controls}</div></div>
    </li>`
  }
  const guides = [
    ['n8n', 'n8n', icon('Workflow', 18)],
    ['OpenAI Python', 'openai-python', icon('SquareTerminal', 18)],
    ['OpenAI Node.js', 'openai-node', icon('CodeXml', 18)],
    ['LangChain', 'langchain-python', icon('Network', 18)],
    ['Open WebUI', 'open-webui', icon('PanelsTopLeft', 18)],
    ['Continue', 'continue', icon('Bot', 18)],
  ]
  function portalLink(url: string) {
    // The address is supplied by the machine service. Never navigate a script URL.
    try {
      const target = new URL(url)
      if (
        target.protocol === 'https:' ||
        (target.protocol === 'http:' && ['localhost', '127.0.0.1', '[::1]'].includes(target.hostname))
      ) {
        return `<a class="btn primary" target="_blank" rel="noopener noreferrer" href="${esc(target.href)}">Open portal ${icon('ArrowUpRight', 16)}</a>`
      }
    } catch {}
    return '<span class="error">Invalid approval link. Try linking again.</span>'
  }
  function accountStep() {
    if (!account) return ''
    const link = data.link || {}
    if (account.linked) {
      return step(
        'Link this computer',
        `<p class="muted">Connected to <strong>${esc(account.account || 'your account')}</strong>${planNames[account.plan] ? ' · ' + esc(planNames[account.plan]) : ''}</p>
        ${account.problem ? `<p class="error">${esc(account.problem)}</p>` : ''}`,
      )
    }
    if (link.running) {
      const expires = link.expires
        ? new Date(link.expires * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
        : ''
      return step(
        'Link this computer',
        link.code
          ? `
        <p class="muted">Sign in to the portal and approve only if the codes match.</p>
        <div class="row wrap setup-link"><code>${esc(link.code)}</code>${portalLink(link.url)}</div>
        <p class="small muted" role="status">Waiting for approval${expires ? ' until ' + esc(expires) : ''}…</p>`
          : '<p class="muted" role="status">Requesting an approval code…</p>',
      )
    }
    return step(
      'Link this computer',
      `<p class="muted">An account is required for API requests, even on Free.</p><p class="error" id="setup-link-error" role="alert">${esc(sentence(link.error))}</p>`,
      '<button class="btn primary" id="setup-link">Link computer</button>',
    )
  }
  function agentStep() {
    const i = current++
    const rows = agents
      .map((a) => {
        const result = setupTests.get(a.name)
        return `<div class="setup-agent" data-agent="${esc(a.name)}">
        <div class="setup-agent-row">
          <div class="setup-agent-name"><span class="row strong">${brand(a.name, 19)}${esc(label(a.name))}</span>
            ${a.detail ? `<p class="small muted setup-detail">${esc(a.detail)}</p>` : ''}
          </div>
          ${pill(a.ready ? 'Ready' : 'Not ready', a.ready ? 'ok' : 'warn')}
          ${a.testable ? `<button class="btn sm" data-setup-test aria-label="Send a test prompt to ${esc(label(a.name))}" ${result?.running ? 'disabled' : ''}>${icon('Play', 13)} Test prompt</button>` : ''}
        </div>
        <p class="small setup-test-result ${result?.failed ? 'error' : result?.running ? 'muted' : 'success'}" role="status">${esc(result?.text || '')}</p>
      </div>`
      })
      .join('')
    return `<li class="setup-step ${ready ? 'is-done' : i === next ? 'is-next' : ''}">
      <span class="setup-check" aria-label="${ready ? 'Complete' : 'Incomplete'}">${ready ? icon('Check', 15) : i + 1}</span>
      <div class="setup-copy">
        <div class="between wrap"><h3>Set up an agent</h3><a href="#providers" class="link">Providers ${icon('ArrowRight', 15)}</a></div>
        ${rows ? `<div class="setup-agents">${rows}</div>` : '<p class="muted">No agents configured yet.</p>'}
        <p class="muted setup-add">Run <button class="setup-command" id="setup-command" aria-label="Copy agid setup"><code>agid setup</code>${icon('Copy', 13)}</button> on this computer to add or change agents.</p>
      </div>
    </li>`
  }
  if (
    !mount(`<div class="stack setup-root">
    <section class="card setup-intro">
      <div>
        <h2>${account?.problem ? 'Check your account' : complete ? 'Your API is ready' : 'Set up your local API'}</h2>
        <p class="muted">${done} of ${steps.length} steps complete${complete ? '' : ' · Start with any step'}</p>
        <div class="setup-progress" role="progressbar" aria-label="Setup progress" aria-valuenow="${done}" aria-valuemin="0" aria-valuemax="${steps.length}">
          ${steps.map((_, i) => `<span class="${i < done ? 'filled' : ''}"></span>`).join('')}
        </div>
      </div>${diagram()}
    </section>
    <div class="setup-grid">
      <ol class="card setup-list" aria-label="Setup checklist">
        ${accountStep()}
        ${agentStep()}
        ${step(
          'Create an API key',
          `<p class="muted">${data.keys ? `${num(data.keys)} active key${data.keys === 1 ? '' : 's'}. ` : ''}Use a separate key for each app.</p>`,
          `<button class="btn ${data.keys ? '' : 'primary'}" id="setup-key">${icon('Plus', 16)} Create key</button>`,
        )}
        ${step(
          'Send your first request',
          `<p class="muted">${data.used ? 'An app has made a request with your key.' : data.keys ? 'Connect an app, send a request and refresh to check it.' : 'Create a key first, then follow an integration guide.'}</p>`,
          data.used ? `<a href="#logs" class="link">View logs ${icon('ArrowRight', 15)}</a>` : '',
        )}
      </ol>
      <aside class="card setup-guide">
        <h2>Connect an app</h2>
        <p class="muted">Enter the base URL and your API key in an OpenAI-compatible app, then choose a model.</p>
        <div class="setup-code"><code>${esc(data.base_url)}</code><button class="btn ghost square" id="setup-url" title="Copy base URL" aria-label="Copy base URL">${icon('Copy', 16)}</button></div>
        <h3>Integration guides</h3>
        <div class="setup-guides">
          ${guides
            .map(
              ([
                name,
                path,
                glyph,
              ]) => `<a target="_blank" rel="noopener noreferrer" href="https://docs.subsrelay.com/integrations/${path}">
            <span>${glyph}</span>${name}${icon('ArrowUpRight', 16)}</a>`,
            )
            .join('')}
        </div>
        <a class="link" target="_blank" rel="noopener noreferrer" href="https://docs.subsrelay.com/integrations">All guides ${icon('ArrowUpRight', 16)}</a>
      </aside>
    </div>
  </div>`)
  )
    return

  const element = document.querySelector('.setup-root')
  const here = () => state.page === 'start' && revision === setupRevision && element?.isConnected
  $('setup-url').onclick = () => copy(data.base_url)
  $('setup-command').onclick = () => copy('agid setup')
  $('setup-key').onclick = () => createKey()
  const startLink = $('setup-link') as HTMLButtonElement
  if (startLink)
    startLink.onclick = async () => {
      startLink.disabled = true
      startLink.textContent = 'Requesting code…'
      $('setup-link-error').textContent = ''
      try {
        const nextLink = await post('link')
        if (!here()) return
        if (nextLink.running) await loadStart({ ...data, link: nextLink })
        else refresh()
      } catch (e) {
        if (!here()) return
        $('setup-link-error').textContent = e.message
        startLink.disabled = false
        startLink.textContent = 'Link computer'
      }
    }

  // Poll only the lightweight link endpoint while portal approval is pending.
  async function pollLink() {
    if (!here()) return
    const result = await api('link').catch(() => null)
    if (!here()) return
    if (result && (!result.link?.running || result.account?.linked || result.link?.code !== data.link.code)) {
      await loadStart({ ...data, link: result.link, account: result.account })
    } else setupPoll = window.setTimeout(pollLink, 3000)
  }
  if (account && !account.linked && data.link?.running) setupPoll = window.setTimeout(pollLink, 3000)

  document.querySelectorAll<HTMLButtonElement>('[data-setup-test]').forEach((button) => {
    button.onclick = async () => {
      const name = button.closest<HTMLElement>('[data-agent]').dataset.agent
      function show(text: string, failed = false, running = false) {
        setupTests.set(name, { text, running, failed })
        const row = document.querySelector(`.setup-agent[data-agent="${CSS.escape(name)}"]`)
        if (!row) return
        const control = row.querySelector<HTMLButtonElement>('button')
        if (control) control.disabled = running
        const output = row.querySelector<HTMLElement>('.setup-test-result')
        output.className = `small setup-test-result ${failed ? 'error' : running ? 'muted' : 'success'}`
        output.textContent = text
      }
      show('Waiting for a reply…', false, true)
      try {
        const r = await post(`providers/${encodeURIComponent(name)}/test`)
        if (r.ok) show(`Replied “${r.reply}” in ${Number(r.seconds).toFixed(1)} s.`)
        else show(sentence(r.error) || 'No reply received.', true)
      } catch (e) {
        show(e.message, true)
      }
    }
  })
}
