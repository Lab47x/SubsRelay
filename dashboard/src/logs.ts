// Local request metadata. Logs are filtered by agid, including exact model IDs.
type LogFilters = { provider?: string; key?: string; model?: string; errors?: boolean }
type RequestLog = {
  id: number
  ts: number
  provider: string
  model: string
  key_id: string
  key_name: string
  status: number
  endpoint: string
  streamed: boolean
  error_type: string
  error_message: string
  input_tokens: number
  output_tokens: number
  tool_calls: number
  ttft_ms: number
  latency_ms: number
  cost_usd: number
}
let logFilters: LogFilters = {}
let logOffset = 0
let logGeneration = 0
let logTimer: number | undefined
const logPageSize = 10

function openLogs(filters: LogFilters = {}) {
  logFilters = { ...filters }
  logOffset = 0
  closeModal()
  if (state.page === 'logs') refresh()
  else go('logs')
}

function logRequest(offset: number, filters: LogFilters): Promise<{ rows: RequestLog[] }> {
  // Fetch one extra row to distinguish an exact page from a page with more results.
  const params = new URLSearchParams({ offset: String(offset), limit: String(logPageSize + 1) })
  for (const field of ['provider', 'key', 'model'] as const) {
    if (filters[field]) params.set(field, filters[field]!)
  }
  if (filters.errors) params.set('errors', '1')
  return api('logs?' + params)
}

function logFailure(status: number, type: string): string {
  switch (status) {
    case 400:
      return 'Invalid request'
    case 401:
      return 'Authentication failed'
    case 403:
      return 'Access denied'
    case 404:
      return 'Resource unavailable'
    case 408:
    case 504:
      return 'Request timed out'
    case 413:
      return 'Request too large'
    case 429:
      return 'Rate limit reached'
    case 502:
      return 'Upstream error'
    case 503:
      return 'Service unavailable'
    default:
      return type ? sentence(type.replace(/[_-]/g, ' ').slice(0, 48)) : 'Request failed'
  }
}

function logStatus(status: number) {
  return pill(String(status || 'Unknown'), !status ? 'neutral' : status >= 400 ? 'err' : 'ok')
}

function logDetails(r: RequestLog) {
  const info = (name: string, value: string) => `<div><dt>${name}</dt><dd>${value}</dd></div>`
  const stat = (name: string, value: string) =>
    `<div><div class="small muted">${name}</div><strong class="mono">${value}</strong></div>`
  const hints: Record<number, string> = {
    400: 'Check the model ID, messages and tool definitions in your app.',
    401: 'Check the API key in your app and the provider’s sign-in status.',
    403: 'Check which models and actions the key’s profile allows.',
    404: 'Check the endpoint and compare the model ID with the list in Providers.',
    408: 'Check your connection and try a shorter request.',
    413: 'Send fewer messages or reduce the input size.',
    429: 'Wait before retrying. Check the provider’s usage limits if this keeps happening.',
    502: 'Check that the provider is ready and try sending a test prompt.',
    503: 'Check the provider’s status and try again in a moment.',
    504: 'Check the provider’s connection and try a shorter request.',
  }
  // Keep long diagnostic output collapsed. Do not repeat likely credentials from upstream errors.
  const diagnostic = (r.error_message || '')
    .replace(
      /(\b(?:authorization|x-api-key|api[_-]?key|token)\b["']?\s*[:=]\s*["']?(?:bearer\s+)?)[^"\s,}]+/gi,
      '$1[redacted]',
    )
    .replace(/\b(?:bearer\s+|sk-|agid_)[\w.~-]{8,}/gi, '[redacted]')
  const failure = r.status >= 400 || r.error_type || diagnostic
  modal(
    'Request details',
    `
    <div class="log-detail stack">
      <header class="between">
        <div class="row">
          ${brand(r.provider, 32)}
          <div><h3>${esc(r.model || 'Unknown model')}</h3><p class="muted">${esc(label(r.provider))}</p></div>
        </div>
        ${logStatus(r.status)}
      </header>
      ${
        failure
          ? `<div class="log-failure">
        <div class="row error strong">${icon('CircleAlert', 18)}${esc(logFailure(r.status, r.error_type))}</div>
        ${hints[r.status] ? `<p>${hints[r.status]}</p>` : ''}
        ${diagnostic || r.error_type ? `<details><summary>Technical details</summary><pre>${esc([r.error_type, diagnostic].filter(Boolean).join('\n'))}</pre></details>` : ''}
      </div>`
          : ''
      }
      <div class="log-stats">
        ${stat('Latency', ms(r.latency_ms))}
        ${stat('First token', ms(r.ttft_ms))}
        ${stat('Est. cost', usd(r.cost_usd))}
      </div>
      <dl class="log-fields">
        ${info('Time', esc(new Date(r.ts).toLocaleString('en-GB', { dateStyle: 'medium', timeStyle: 'medium' })))}
        ${info('Endpoint', `<code>${esc(r.endpoint || '—')}</code>`)}
        ${info('API key', esc(r.key_name || r.key_id || '—'))}
        ${info('Streaming', r.streamed ? 'Yes' : 'No')}
        ${info('Input tokens', num(r.input_tokens))}
        ${info('Output tokens', num(r.output_tokens))}
        ${info('Tool calls', num(r.tool_calls))}
        ${r.id != null ? info('Request ID', `<code>${esc(r.id)}</code>`) : ''}
      </dl>
      <p class="muted small">Estimated cost uses API pricing. Your subscription is billed separately.</p>
      <div class="row wrap">
        ${r.model ? `<button class="btn" id="log-view-model">${icon('ListFilter')}Model logs</button>` : ''}
        ${r.key_id ? `<button class="btn" id="log-view-key">${icon('KeyRound')}Key logs</button>` : ''}
      </div>
    </div>`,
    'drawer',
  )
  if (r.model) $('log-view-model').onclick = () => openLogs({ model: r.model })
  if (r.key_id) $('log-view-key').onclick = () => openLogs({ key: r.key_id })
}

async function loadLogs() {
  window.clearTimeout(logTimer)
  const generation = ++logGeneration
  const [initial, keys] = await Promise.all([
    logRequest(logOffset, logFilters),
    api('keys').catch(() => ({ keys: [] })),
  ])
  if (generation !== logGeneration || state.page !== 'logs') return
  const options = (items: Map<string, string>, selected?: string) =>
    [...items]
      .map(
        ([id, name]) =>
          `<option value="${esc(id)}"${selected === id ? ' selected' : ''}>${esc(name)}</option>`,
      )
      .join('')
  const knownKeys = new Map<string, string>()
  const knownProviders = new Map<string, string>()
  for (const item of keys.keys || []) knownKeys.set(item.id, item.name || item.id)
  for (const id of PROVIDERS) knownProviders.set(id, label(id))
  if (logFilters.provider) knownProviders.set(logFilters.provider, label(logFilters.provider))
  if (logFilters.key && !knownKeys.has(logFilters.key)) knownKeys.set(logFilters.key, logFilters.key)
  const suggestions = new Set<string>()
  for (const r of initial.rows) {
    if (r.key_id) knownKeys.set(r.key_id, r.key_name || r.key_id)
    if (r.provider) knownProviders.set(r.provider, label(r.provider))
    if (r.model) suggestions.add(r.model)
  }
  if (
    !mount(
      `<div class="logs-root card">
      <form class="logs-filters" id="logs-filters">
        <label class="logs-search">
          ${icon('Search', 17)}
          <input type="search" name="model" list="logs-suggestions" placeholder="Filter by model ID" aria-label="Exact model ID" title="Enter a full model ID" autocomplete="off" spellcheck="false" value="${esc(logFilters.model || '')}">
          <datalist id="logs-suggestions">${[...suggestions].map((id) => `<option value="${esc(id)}"></option>`).join('')}</datalist>
        </label>
        <select name="provider" aria-label="Provider"><option value="">All providers</option>${options(knownProviders, logFilters.provider)}</select>
        <select name="key" aria-label="API key"><option value="">All API keys</option>${options(knownKeys, logFilters.key)}</select>
        <label class="logs-errors"><input type="checkbox" name="errors"${logFilters.errors ? ' checked' : ''}>Errors only</label>
        <button type="button" class="link" id="logs-reset">Reset</button>
      </form>
      <div id="logs-results"></div>
      <div class="between logs-pager">
        <span id="logs-position" role="status" class="muted"></span>
        <div class="row">
          <button class="btn sm" id="logs-prev" aria-label="Previous page">${icon('ChevronLeft', 15)}<span>Previous</span></button>
          <button class="btn sm" id="logs-next" aria-label="Next page"><span>Next</span>${icon('ChevronRight', 15)}</button>
        </div>
      </div>
    </div>`,
      '<button class="btn" id="logs-follow" title="Refresh recent requests every 5 seconds"></button>',
    )
  )
    return
  const form = $('logs-filters') as HTMLFormElement
  const root = $('logs-results')
  const prev = $('logs-prev') as HTMLButtonElement
  const next = $('logs-next') as HTMLButtonElement
  const reset = $('logs-reset') as HTMLButtonElement
  const follow = $('logs-follow') as HTMLButtonElement
  const current = () => generation === logGeneration && state.page === 'logs' && root.isConnected
  const filtered = () => Object.values(logFilters).some(Boolean)
  let sequence = 0
  let live = false
  let searchTimer: number | undefined
  function render(data: { rows: RequestLog[] }) {
    const rows = data.rows.slice(0, logPageSize)
    const today = new Date().toDateString()
    function row(r: RequestLog, index: number) {
      const date = new Date(r.ts)
      const clock = date.toLocaleTimeString('en-GB', { hour12: false })
      const day =
        date.toDateString() === today
          ? ''
          : date.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })
      const model = esc(r.model || 'Unknown model')
      return `<tr data-row="${index}">
        <td class="logs-time mono muted" title="${esc(date.toLocaleString('en-GB'))}">${clock}${day ? `<small>${esc(day)}</small>` : ''}</td>
        <td class="logs-model">
          <div class="row">${brand(r.provider, 21)}
            <div><div class="logs-name">
              <span title="${esc(label(r.provider))} · ${model}">${model}</span>
              ${r.streamed ? `<span class="logs-stream muted" title="Streamed" aria-label="Streamed">${icon('AudioLines', 14)}</span>` : ''}
            </div>${r.status >= 400 ? `<small class="error">${esc(logFailure(r.status, r.error_type))}</small>` : ''}</div>
          </div>
        </td>
        <td class="logs-key"><span title="${esc(r.key_name)}">${esc(r.key_name || '—')}</span></td>
        <td class="logs-status">${logStatus(r.status)}</td>
        <td class="num logs-duration">${ms(r.latency_ms)}</td>
        <td class="num logs-tokens">${num(r.input_tokens)} <span class="muted">/</span> ${num(r.output_tokens)}</td>
        <td class="num logs-cost">${usd(r.cost_usd)}</td>
        <td class="num logs-tools">${r.tool_calls ? num(r.tool_calls) : '–'}</td>
        <td class="logs-open"><button aria-label="Request details for ${model} at ${clock}">${icon('ChevronRight', 16)}</button></td>
      </tr>`
    }
    const emptyState = filtered()
      ? empty('Search', 'No matching requests', 'Check the full model ID or reset your filters.')
      : empty('ScrollText', 'No requests yet', 'Requests from your apps will appear here.')
    root.innerHTML = rows.length
      ? `<table class="logs-table" aria-label="Request log">
      <thead><tr><th>Time</th><th>Model</th><th>API key</th><th>Status</th>
        <th class="num">Latency</th><th class="num">Tokens in / out</th><th class="num">Est. cost</th>
        <th class="num logs-tools">Tools</th><th aria-label="Details"></th></tr></thead>
      <tbody>${rows.map(row).join('')}</tbody></table>`
      : logOffset
        ? empty('ScrollText', 'No older requests', 'Go to the previous page to view newer requests.')
        : emptyState
    root.querySelectorAll<HTMLTableRowElement>('tr[data-row]').forEach((tr, i) => {
      tr.onclick = () => logDetails(rows[i])
    })
    prev.disabled = !logOffset
    next.disabled = data.rows.length <= logPageSize
    reset.hidden = !filtered()
    $('logs-position').textContent = rows.length
      ? `${num(logOffset + 1)}–${num(logOffset + rows.length)} · Page ${num(1 + logOffset / logPageSize)}`
      : '0 requests'
  }

  function schedule() {
    window.clearTimeout(logTimer)
    if (live && current())
      logTimer = window.setTimeout(() => {
        if (!current() || !live) return
        if (
          document.hidden ||
          document.querySelector('dialog[open]') ||
          root.contains(document.activeElement)
        )
          schedule()
        else request(true)
      }, 5000)
  }
  function setLive(value: boolean) {
    live = value
    follow.setAttribute('aria-pressed', String(live))
    follow.innerHTML = live ? icon('Pause', 16) + 'Pause updates' : icon('Radio', 16) + 'Live updates'
    schedule()
  }
  async function request(background = false) {
    if (!current()) return
    const stamp = ++sequence
    window.clearTimeout(logTimer)
    root.setAttribute('aria-busy', 'true')
    if (!background) {
      next.disabled = prev.disabled = true
      $('logs-position').textContent = 'Loading requests…'
    }
    try {
      const response = await logRequest(logOffset, logFilters)
      if (stamp === sequence && current()) render(response)
    } catch (error) {
      if (stamp !== sequence || !current() || (error as Error).message === 'login required') return
      setLive(false)
      if (background) toast('Live updates paused. Refresh to try again.', true)
      else {
        root.innerHTML = empty(
          'CircleAlert',
          'Could not load requests',
          'Refresh to try again or change the filters.',
        )
        reset.hidden = !filtered()
        prev.disabled = !logOffset
        $('logs-position').textContent = 'Load failed'
      }
    } finally {
      if (stamp === sequence && current()) {
        root.removeAttribute('aria-busy')
        schedule()
      }
    }
  }
  function apply() {
    window.clearTimeout(searchTimer)
    if (!current()) return
    const values = new FormData(form)
    logFilters = {
      provider: String(values.get('provider') || ''),
      model: String(values.get('model') || '').trim(),
      key: String(values.get('key') || ''),
      errors: values.has('errors'),
    }
    logOffset = 0
    request()
  }
  form.onsubmit = (event) => {
    event.preventDefault()
    apply()
  }
  form.oninput = (event) => {
    if ((event.target as HTMLInputElement).name !== 'model') return
    window.clearTimeout(searchTimer)
    searchTimer = window.setTimeout(apply, 300)
  }
  form.onchange = (event) => {
    if ((event.target as HTMLInputElement).name !== 'model') apply()
  }
  reset.onclick = () => {
    form.querySelectorAll<HTMLSelectElement | HTMLInputElement>('select,input').forEach((el) => {
      if (el instanceof HTMLInputElement && el.type === 'checkbox') el.checked = false
      else el.value = ''
    })
    apply()
  }
  function page(direction: number) {
    setLive(false)
    logOffset = Math.max(0, logOffset + direction * logPageSize)
    request()
    form.scrollIntoView({ block: 'nearest' })
  }
  next.onclick = () => page(1)
  prev.onclick = () => page(-1)
  follow.onclick = () => {
    setLive(!live)
    if (live) {
      logOffset = 0
      request()
    }
  }
  setLive(false)
  render(initial)
}
