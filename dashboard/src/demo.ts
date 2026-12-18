// Offline preview only. The production build excludes this file. All operations
// stay in memory and reset when the tab reloads. Nothing here calls agid.
const demoApi = (() => {
  const now = Date.now()
  const sec = () => Math.floor(Date.now() / 1000)
  const day = 86400
  const settings = {
    workspace: 'demo-workspace',
    listen: '127.0.0.1:8787',
    local: true,
    config_file: 'demo-config/config.toml',
    password_set: false,
    start_at_login: { available: true, on: true },
  }
  const base_url = 'http://' + settings.listen + '/v1'
  const account = { linked: true, account: 'Demo account', plan: 'cloud' }
  const profiles = [
    { name: 'readonly', description: 'Inspect files without changing them.' },
    { name: 'workspace', description: 'Read and edit files in the working folder.' },
    { name: 'chat', description: 'Use models without file access.' },
  ]
  const providers = [
    { name: 'claude-code', version: '2.1.42', detail: 'Signed in with Claude Code' },
    { name: 'codex', version: '0.112.0', detail: 'Signed in with Codex' },
    { name: 'antigravity', version: '1.21.6', detail: 'Signed in with Google' },
    { name: 'openrouter', version: '', detail: 'API key configured' },
    { name: 'chatgpt', version: '', detail: 'Sign in with ChatGPT to connect.' },
  ].map((p) => ({
    ...p,
    enabled: p.name !== 'chatgpt',
    signed_in: p.name !== 'chatgpt',
    ready: p.name !== 'chatgpt',
  }))
  const agents = providers.map(({ name, enabled, ready, detail }) => ({
    name,
    enabled,
    ready,
    detail,
    testable: ready && name !== 'openrouter',
  }))
  const models = [
    'claude-sonnet-4-6',
    'claude-opus-4-6',
    'gpt-5.4',
    'gpt-5.3-codex',
    'gemini-3.1-pro',
    'gemini-3-flash',
    'deepseek/deepseek-v3.2',
    'qwen/qwen3-coder',
  ].map((id, i) => ({ id, provider: providers[Math.floor(i / 2)].name }))

  function makeKey(
    id: string,
    name: string,
    profile: string,
    scope: string,
    age: number,
    expiry = 0,
    status = 'active',
  ) {
    return {
      id,
      name,
      profile,
      scope,
      status,
      prefix: 'agid_' + id + '_…',
      created_at: sec() - day * age,
      expires_at: expiry ? sec() + day * expiry : null,
      last_used_at: null as number | null,
      active: status === 'active',
      disabled_at: status === 'disabled' ? sec() - 9 * day : null,
      revoked_at: status === 'revoked' ? sec() - 21 * day : null,
    }
  }
  const keys = [
    makeKey('demo001', 'OpenCode', 'workspace', 'local', 103),
    makeKey('demo002', 'n8n workflows', 'readonly', 'global', 115, 42),
    makeKey('demo003', 'Hermes', 'chat', 'local', 121, 86),
    makeKey('demo004', 'Dev scripts', 'readonly', 'local', 138),
    makeKey('demo005', 'Playground', 'chat', 'local', 141, 0, 'disabled'),
    makeKey('demo006', 'Staging', 'readonly', 'global', 153, 0, 'revoked'),
  ]

  // A seeded workload gives consistent screenshots. Overview, drilldowns,
  // usage exports and filtered log pages all share the same records.
  let seed = 317
  function random() {
    seed = (Math.imul(1664525, seed) + 1013904223) >>> 0
    return seed / 4294967296
  }
  function midnight(offset: number) {
    const date = new Date(now)
    date.setHours(0, 0, 0, 0)
    date.setDate(date.getDate() - offset)
    return date.getTime()
  }
  function dayName(ts: number) {
    const date = new Date(ts)
    return [date.getFullYear(), date.getMonth() + 1, date.getDate()]
      .map((x) => String(x).padStart(2, '0'))
      .join('-')
  }
  const counts = [
    367, 471, 338, 429, 611, 564, 809, 539, 579, 872, 730, 667, 1021, 846, 945, 639, 751, 1152, 918, 992, 742,
    815, 1255, 970, 789, 1147, 1058, 1389, 1108, 1281,
  ]
  const recent = [
    // model, key, seconds ago, status
    [0, 0, 8, 200],
    [2, 1, 42, 200],
    [4, 2, 81, 200],
    [1, 3, 192, 429],
    [6, 1, 248, 200],
    [3, 0, 284, 200],
    [5, 2, 317, 200],
    [0, 3, 403, 200],
  ]
  function request(id: number, ts: number, index: number) {
    const p = random()
    const providerIndex = p < 0.47 ? 0 : p < 0.74 ? 1 : p < 0.91 ? 2 : 3
    const modelIndex = providerIndex * 2 + +(random() < 0.3)
    const choice = random()
    const keyIndex = choice < 0.41 ? 0 : choice < 0.71 ? 1 : choice < 0.9 ? 2 : 3
    const fail = random() < 0.006 ? (random() < 0.7 ? 429 : 503) : 200
    const [mi, ki, , status] = recent[index] || [modelIndex, keyIndex, 0, fail]
    const { id: model, provider } = models[mi]
    const key = keys[ki]
    if (!key.last_used_at) key.last_used_at = Math.floor(ts / 1000)
    const ok = status === 200
    const input_tokens = ok ? 70 + Math.floor(random() * 390) : 0
    const output_tokens = ok ? 20 + Math.floor(random() * 255) : 0
    const latency_ms = ok ? 310 + Math.floor(3100 * random() ** 2) : 120
    const streamed = ok && (index === 0 || random() < 0.65)
    const price = [3, 5, 2.5, 1.75, 2, 0.5, 0.28, 0.22][mi]
    return {
      id,
      ts,
      key_id: key.id,
      key_name: key.name,
      provider,
      model,
      status,
      endpoint: '/v1/chat/completions',
      latency_ms,
      streamed,
      input_tokens,
      output_tokens,
      error_type: ok ? '' : status === 429 ? 'rate_limit_exceeded' : 'provider_unavailable',
      error_message: ok
        ? ''
        : status === 429
          ? 'Provider request limit reached. Retry in 30 seconds.'
          : 'The provider did not respond in time.',
      cost_usd: (price * (input_tokens + 5 * output_tokens)) / 1e6,
      ttft_ms: streamed ? Math.floor(86 + 185 * random()) : 0,
      tool_calls: ok && (index === 0 || random() < 0.24) ? 1 + Math.floor(random() * 4) : 0,
      session_id: 'demo-' + Math.floor(id / 6).toString(36),
    }
  }
  type RequestRow = ReturnType<typeof request>
  const logs: RequestRow[] = []
  for (let daysAgo = 0; daysAgo < 90; daysAgo++) {
    const count = counts[29 - daysAgo] || 300 + Math.floor(random() * 540)
    const start = midnight(daysAgo)
    const end = daysAgo ? midnight(daysAgo - 1) : now
    // Clamp to today even when the preview opens just after midnight.
    const scale = Math.min(1, (end - start) / 960000)
    const boundary = daysAgo ? end : end - scale * 420000
    for (let i = 0; i < count; i++) {
      const index = logs.length
      const ts = recent[index]
        ? now - recent[index][2] * 1000 * scale
        : boundary - ((boundary - start) * (i + random())) / count
      logs.push(request(100000 - index, Math.floor(ts), index))
    }
  }
  function filtered(q: URLSearchParams) {
    const provider = q.get('provider'),
      model = q.get('model'),
      key = q.get('key')
    const errors = q.get('errors') === '1'
    const size = Number(q.get('limit'))
    const limit = size > 0 && size <= 500 ? size : 100
    let skip = Math.max(0, Number(q.get('offset')) || 0)
    const rows: RequestRow[] = []
    for (const r of logs) {
      if (
        (provider && r.provider !== provider) ||
        (model && r.model !== model) ||
        (key && r.key_id !== key) ||
        (errors && r.status < 400)
      )
        continue
      if (skip > 0) {
        skip--
        continue
      }
      rows.push(r)
      if (rows.length === limit) break
    }
    return { rows }
  }

  const zeros = () => ({ requests: 0, errors: 0, input_tokens: 0, output_tokens: 0, cost_usd: 0 })
  function add(sum: ReturnType<typeof zeros>, r: RequestRow) {
    sum.requests++
    if (r.status >= 400) sum.errors++
    sum.input_tokens += r.input_tokens
    sum.output_tokens += r.output_tokens
    sum.cost_usd += r.cost_usd
  }
  function aggregate(days: number) {
    type Point = ReturnType<typeof zeros> & { day: string; provider: string }
    type Group = ReturnType<typeof zeros> & {
      key: string
      label: string
      provider?: string
      avg_latency_ms: number
      last_used: number
    }
    const series = new Map<string, Point>()
    const key = new Map<string, Group>(),
      model = new Map<string, Group>()
    const summary = zeros()
    const latency: number[] = [],
      ttft: number[] = []
    const since = midnight(days - 1)
    function update(groups: Map<string, Group>, r: RequestRow, id: string, label: string, provider?: string) {
      if (!groups.has(id))
        groups.set(id, { ...zeros(), key: id, label, provider, last_used: r.ts, avg_latency_ms: 0 })
      const g = groups.get(id)!
      add(g, r)
      g.avg_latency_ms += r.latency_ms
    }
    let date = '',
      start = Infinity,
      offset = 0
    for (const r of logs) {
      if (r.ts < since) break
      if (r.ts < start) {
        start = midnight(offset++)
        date = dayName(start)
      }
      const name = date + r.provider
      if (!series.has(name)) series.set(name, { ...zeros(), day: date, provider: r.provider })
      add(series.get(name)!, r)
      add(summary, r)
      update(key, r, r.key_id, r.key_name)
      update(model, r, r.model, r.model, r.provider)
      if (r.status < 400) latency.push(r.latency_ms)
      if (r.ttft_ms) ttft.push(r.ttft_ms)
    }
    latency.sort((a, b) => a - b)
    ttft.sort((a, b) => a - b)
    const pct = (xs: number[], p: number) => xs[Math.floor((xs.length - 1) * p)] || 0
    const usage = (groups: Map<string, Group>) =>
      Array.from(groups.values())
        .sort((a, b) => b.requests - a.requests)
        .map((g) => ({ ...g, avg_latency_ms: Math.floor(g.avg_latency_ms / g.requests) }))
    return {
      overview: {
        since: dayName(since),
        account,
        summary: {
          ...summary,
          cached_tokens: 0,
          p50_latency_ms: pct(latency, 0.5),
          p95_latency_ms: pct(latency, 0.95),
          p50_ttft_ms: pct(ttft, 0.5),
        },
        series: Array.from(series.values()).sort((a, b) => a.day.localeCompare(b.day)),
      },
      key: usage(key),
      model: usage(model),
    }
  }
  const cache = new Map<number, ReturnType<typeof aggregate>>()
  function issue(name: string, profile: string, scope: string, duration: number) {
    if (!name?.trim()) throw new Error('Enter a key name.')
    if (!profiles.some((p) => p.name === profile)) throw new Error('Select a profile.')
    if (!['local', 'global'].includes(scope)) throw new Error('Select a scope.')
    const id = 'demo' + (keys.length + 1).toString(36).padStart(3, '0')
    keys.unshift(makeKey(id, name.trim(), profile, scope, 0, duration))
    return { id, key: 'agid_' + id + '_example_only', base_url, models: models.map((m) => m.id) }
  }
  const data_dir = 'demo-config'
  const program = 'demo-agid'
  const removes = ['SubsRelay program', 'Start at login and desktop shortcut']
  const keeps = ['Your project files', 'Your provider accounts']
  const data = ['Local settings, API keys and request history', 'Link to your SubsRelay account']

  function route(path: string, opts: RequestInit) {
    const [endpoint, query] = path.split('?')
    const q = new URLSearchParams(query)
    const body = opts.body ? JSON.parse(String(opts.body)) : {}
    const post = opts.method === 'POST'
    const [, id, action] = endpoint.split('/')
    if (endpoint === 'overview' || endpoint === 'usage') {
      const n = Number(q.get('days'))
      const days = n > 0 && n <= 365 ? n : 30
      if (!cache.has(days)) cache.set(days, aggregate(days))
      const stats = cache.get(days)!
      const by = q.get('by') === 'model' ? 'model' : 'key'
      return endpoint === 'overview' ? stats.overview : { by, rows: stats[by] }
    }
    if (endpoint === 'logs') return filtered(q)
    if (endpoint === 'keys') {
      if (!post) return { keys, profiles, cloud: true }
      return issue(body.name, body.profile, body.scope || 'local', body.expires_days || 0)
    }
    if (endpoint.startsWith('keys/') && post) {
      const k = keys.find((item) => item.id === decodeURIComponent(id))
      if (!k || k.revoked_at) throw new Error('This key is no longer available.')
      if (action === 'scope' && ['local', 'global'].includes(body.scope)) k.scope = body.scope
      else if (action === 'rotate' || action === 'revoke') {
        k.status = 'revoked'
        k.active = false
        k.revoked_at = sec()
        if (action === 'rotate') {
          const days = k.expires_at ? Math.max(1, Math.ceil((k.expires_at - sec()) / day)) : 0
          return issue(k.name, k.profile, k.scope, days)
        }
      } else if (action === 'enable' || action === 'disable') {
        k.active = action === 'enable'
        k.status = k.active ? 'active' : 'disabled'
        k.disabled_at = k.active ? null : sec()
      } else throw new Error('Unknown key action.')
      return { ok: true }
    }
    if (endpoint === 'providers')
      return {
        providers,
        models,
        workspace: settings.workspace,
        listen: settings.listen,
        openrouter_key: { usage: 12.94, limit: 50, is_free_tier: false },
      }
    if (endpoint.startsWith('providers/') && action === 'test' && post) {
      return agents.some((a) => a.testable && a.name === id)
        ? { ok: true, reply: 'ready', seconds: 0.8 }
        : { ok: false, error: 'This provider cannot run a test prompt.' }
    }
    const link = { running: false, error: '' }
    if (endpoint === 'start') {
      const active = keys.filter((k) => k.active)
      return {
        agents,
        keys: active.length,
        used: active.some((k) => k.last_used_at),
        base_url,
        account,
        link,
      }
    }
    if (endpoint === 'link') {
      if (post) throw new Error('This machine is already linked.')
      return { link, account }
    }
    if (endpoint === 'version') return { version: '1.4.2', update: '', can_update: true }
    if (endpoint === 'update' && post) return { version: '1.4.2', restarting: false }
    if (endpoint === 'settings') return settings
    if (endpoint === 'settings/workspace' && post) {
      if (!body.workspace?.trim()) throw new Error('Enter a folder path.')
      settings.workspace = body.workspace.trim()
      return { workspace: settings.workspace }
    }
    if (endpoint === 'settings/start-at-login' && post) {
      settings.start_at_login.on = !!body.on
      return settings.start_at_login
    }
    if (endpoint === 'settings/password' && post) {
      if (settings.password_set && !body.current) throw new Error('Enter a sample current password.')
      const len = new TextEncoder().encode(body.password || '').length
      if (len > 0 && (len < 8 || len > 72)) throw new Error('Use a password of 8 to 72 bytes.')
      settings.password_set = len > 0
      return { password_set: settings.password_set }
    }
    if (endpoint === 'uninstall') {
      if (!post)
        return {
          available: true,
          local: true,
          data_dir,
          program: { removes, keeps: [...data, ...keeps] },
          everything: { removes: [...removes, ...data], keeps },
        }
      if (!['program', 'everything'].includes(body.mode)) throw new Error('Select an uninstall option.')
      return { data_dir, program, steps: [{ what: 'Preview complete. No files were changed.' }] }
    }
    if (post && ['login', 'logout'].includes(endpoint)) return { ok: true }
    throw new Error('This action is unavailable in the sample dashboard.')
  }

  return async function demoApi(path: string, opts: RequestInit = {}): Promise<any> {
    // Consumers may sort or modify a response without changing future responses.
    return JSON.parse(JSON.stringify(route(path, opts)))
  }
})()
