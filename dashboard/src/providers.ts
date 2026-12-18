interface RelayProvider {
  name: string
  enabled: boolean
  ready: boolean
  too_old?: boolean
  check_failed?: boolean
  signed_in?: boolean
  version?: string
  detail?: string
}
interface RelayCatalog {
  providers: RelayProvider[]
  models: { id: string; provider: string }[]
  openrouter_key?: { usage: number; limit?: number; is_free_tier: boolean }
  listen: string
  workspace: string
}

function providerBadge(p: RelayProvider) {
  if (!p.enabled) return pill('Not set up')
  if (p.ready) return pill('Ready', 'ok')
  if (p.too_old) return pill('Update needed', 'warn')
  if (p.signed_in || p.check_failed) return pill('Not ready', 'err')
  return pill('Sign in', 'warn')
}

function providerCredits(data: RelayCatalog) {
  const key = data.openrouter_key
  if (!key) return ''
  const money = (n: number) => (n ? usd(n) : '$0.00')
  return `<section class="provider-box">
    <div class="between wrap"><h3>OpenRouter credits</h3><span class="muted">${key.is_free_tier ? 'Free tier' : 'Paid account'}</span></div>
    <p class="mono">${money(key.usage)}${key.limit != null ? ' of ' + money(key.limit) : ''} used</p>
    ${key.limit > 0 ? `<progress aria-label="OpenRouter credit usage" max="${Number(key.limit)}" value="${Math.min(key.usage, key.limit)}"></progress>` : ''}
  </section>`
}

async function loadProviders() {
  const epoch = pageLoad
  const data: RelayCatalog = await api('providers')
  if (state.page !== 'providers' || pageLoad !== epoch) return
  const names = [...new Set([...data.providers.map((p) => p.name), ...data.models.map((m) => m.provider)])]
  const actions = `<button class="btn primary" id="provider-manage" aria-label="Manage providers">${icon('SlidersHorizontal')} <span>Manage<span class="manage-label"> providers</span></span></button>`
  const cards = data.providers
    .map((p, i) => {
      const count = data.models.filter((m) => m.provider === p.name).length
      const hint = !p.enabled
        ? 'Set up'
        : !p.ready
          ? 'View details'
          : count + (count === 1 ? ' model' : ' models')
      return `<button class="card provider-item" data-provider-index="${i}" aria-haspopup="dialog">
      <span class="between wrap">${brand(p.name, 32)}${providerBadge(p)}</span>
      <strong>${esc(label(p.name))}</strong>
      <span class="between muted">${hint}${icon('ChevronRight', 16)}</span>
    </button>`
    })
    .join('')
  if (
    !mount(
      `<div class="stack provider-page">
    ${
      cards
        ? `<section class="provider-grid" aria-label="Provider status">${cards}</section>`
        : `<div class="card">${empty('Server', 'No providers configured', 'Open Manage providers for the local setup command.')}</div>`
    }
    ${!data.providers.some((p) => p.name === 'openrouter') ? providerCredits(data) : ''}
    <section class="card provider-models">
      <div class="between wrap provider-tools">
        <h2 class="row">Available models <span class="mono" id="provider-count" aria-live="polite"></span></h2>
        <div class="row wrap">
          <label class="provider-search">${icon('Search', 16)}<input id="provider-query" type="search" placeholder="Search models" aria-label="Search models" autocomplete="off"></label>
          <select id="provider-filter" aria-label="Filter by provider">
            <option value="">All providers</option>${names.map((n) => `<option value="${esc(n)}">${esc(label(n))}</option>`).join('')}
          </select>
        </div>
      </div>
      <div id="provider-results"></div>
    </section>
  </div>`,
      actions,
    )
  )
    return
  $('provider-manage').onclick = () => providerSetup(data)
  document.querySelectorAll<HTMLButtonElement>('[data-provider-index]').forEach((button) => {
    button.onclick = () => providerDetails(data, data.providers[Number(button.dataset.providerIndex)])
  })
  const search = $('provider-query') as HTMLInputElement
  const select = $('provider-filter') as HTMLSelectElement
  const list = $('provider-results')
  function draw() {
    const query = search.value.toLowerCase().trim()
    const rows = data.models.filter(
      (m) =>
        (!select.value || m.provider === select.value) &&
        [m.id, m.provider, label(m.provider)].some((s) => s.toLowerCase().includes(query)),
    )
    $('provider-count').textContent = num(rows.length)
    list.innerHTML = rows.length
      ? `<div class="table-wrap"><table class="provider-table">
      <thead><tr><th>Model ID</th><th>Provider</th><th aria-label="Copy model ID"></th></tr></thead>
      <tbody>${rows
        .map(
          (m, i) =>
            `<tr><td><code>${esc(m.id)}</code><span class="provider-mobile muted">${esc(label(m.provider))}</span></td>
          <td><button class="row" data-provider-detail="${i}">${brand(m.provider, 19)} ${esc(label(m.provider))}</button></td>
          <td><button class="btn ghost square sm" data-provider-copy="${i}" title="Copy model ID" aria-label="Copy ${esc(m.id)}">${icon('Copy', 16)}</button></td>
        </tr>`,
        )
        .join('')}</tbody>
    </table></div>`
      : select.value || query
        ? empty('Search', 'No matching models', 'Try a different model ID or provider.')
        : empty('Box', 'No models available', 'Set up a provider and refresh this page to see its models.')
    list.querySelectorAll<HTMLButtonElement>('[data-provider-copy]').forEach((button) => {
      button.onclick = () => {
        void copy(rows[Number(button.dataset.providerCopy)].id)
      }
    })
    list.querySelectorAll<HTMLButtonElement>('[data-provider-detail]').forEach((button) => {
      const provider = data.providers.find(
        (p) => p.name === rows[Number(button.dataset.providerDetail)].provider,
      )
      if (!provider) button.disabled = true
      else button.onclick = () => providerDetails(data, provider)
    })
  }
  draw()
  search.oninput = select.onchange = draw
}

function providerSetup(data: RelayCatalog) {
  modal(
    'Manage providers',
    `<div class="stack provider-pane">
    <p>Run this command in a terminal on this machine to add, remove or sign in to providers.</p>
    <div class="provider-command between wrap"><code>agid providers</code>
      <button class="btn sm" id="provider-copy-cli">${icon('Copy', 15)} Copy</button></div>
    <p class="muted">When you finish, refresh this page to check connections and reload your model list.</p>
    <div class="provider-box"><h3 class="row">${icon('Server')} Local server</h3>
      <dl><dt>Listening on</dt><dd><code>${esc(data.listen)}</code></dd>
        <dt>Workspace</dt><dd><code>${esc(data.workspace)}</code></dd></dl></div>
    </div><div class="modal-actions"><button class="btn" data-close>Close</button>
      <button id="provider-check" class="btn primary">${icon('RefreshCw')} Refresh providers</button></div>`,
  )
  $('provider-copy-cli').onclick = () => {
    void copy('agid providers')
  }
  $('provider-check').onclick = () => {
    closeModal()
    refresh()
  }
}

function providerDetails(data: RelayCatalog, p: RelayProvider) {
  const models = data.models.filter((m) => m.provider === p.name)
  const detail = p.detail || (!p.enabled ? 'Use the local setup command to connect this provider.' : '')
  modal(
    'Provider details',
    `<div class="stack provider-pane">
    <div class="between wrap"><div class="row">${brand(p.name, 32)}<h2>${esc(label(p.name))}</h2></div>${providerBadge(p)}</div>
    ${p.version ? `<div class="row muted">Version <code>${esc(p.version)}</code></div>` : ''}
    ${detail ? `<p class="muted">${esc(detail)}</p>` : ''}
    ${p.name === 'openrouter' ? providerCredits(data) : ''}
    <div id="provider-test" hidden></div>
    ${
      models.length
        ? `<section><h3>Model IDs</h3><div class="provider-ids">${models
            .map(
              (m, i) =>
                `<button class="between" data-copy-id="${i}" aria-label="Copy ${esc(m.id)}"><code>${esc(m.id)}</code>${icon('Copy', 15)}</button>`,
            )
            .join('')}</div></section>`
        : ''
    }
    <button class="btn ${p.enabled && p.ready ? '' : 'primary'}" id="provider-connect">${icon('SquareTerminal')} ${p.enabled ? 'Manage providers' : 'Set up provider'}</button>
  </div>`,
    'drawer',
  )
  $('provider-connect').onclick = () => providerSetup(data)
  document.querySelectorAll<HTMLButtonElement>('[data-copy-id]').forEach((button) => {
    button.onclick = () => {
      void copy(models[Number(button.dataset.copyId)].id)
    }
  })
  if (p.enabled && p.ready) void providerTest(p.name, $('provider-test'))
}

// The provider catalog includes non-agent backends. Only expose a test if agid supports it.
async function providerTest(name: string, host: HTMLElement) {
  host.hidden = false
  host.innerHTML = '<p class="muted small" role="status">Checking test availability…</p>'
  try {
    const start = await api('start')
    if (!host.isConnected) return
    if (!start.agents.some((a) => a.name === name && a.testable)) {
      host.hidden = true
      return
    }
    host.innerHTML = `<div class="provider-box">
      <h3>Test connection</h3>
      <p class="muted">Send a short prompt to ${esc(label(name))} using the read-only profile. Provider usage limits apply.</p>
      <button class="btn" id="provider-test-btn">${icon('Send', 15)} Send test prompt</button>
      <div role="status"></div></div>`
    const button = $('provider-test-btn') as HTMLButtonElement
    const result = host.querySelector<HTMLElement>('[role="status"]')!
    button.onclick = async () => {
      button.disabled = true
      result.className = 'muted'
      result.textContent = 'Waiting for a reply…'
      try {
        const r = await post('providers/' + encodeURIComponent(name) + '/test')
        if (!r.ok) throw new Error(sentence(r.error) || 'The provider did not reply.')
        result.className = 'success'
        result.textContent = `Replied “${r.reply}” in ${Number(r.seconds).toFixed(1)} s.`
      } catch (e) {
        result.className = 'error'
        result.textContent = e.message
      } finally {
        button.disabled = false
      }
    }
  } catch (e) {
    host.textContent = 'Could not check test availability. Reopen this panel to retry.'
  }
}
