type UsageRow = {
  key: string
  label: string
  provider?: string
  requests: number
  errors: number
  input_tokens: number
  output_tokens: number
  cost_usd: number
  avg_latency_ms: number
  last_used: number
}
type UsageSort = Exclude<keyof UsageRow, 'provider' | 'key'>
let usageBy: 'key' | 'model' = 'key'
let usageSort: UsageSort = 'requests'
let usageAsc = false
let usageMetric: 'requests' | 'tokens' | 'cost_usd' = 'requests'
let usageGeneration = 0

async function loadUsage() {
  const generation = ++usageGeneration
  const days = state.days
  const [keys, models] = await Promise.all([
    api('usage?by=key&days=' + days),
    api('usage?by=model&days=' + days),
  ])
  if (generation !== usageGeneration || state.page !== 'usage' || state.days !== days) return
  const data: { key: UsageRow[]; model: UsageRow[] } = { key: keys.rows, model: models.rows }
  const total = (name: 'input_tokens' | 'output_tokens') => data.key.reduce((n, row) => n + row[name], 0)
  const input = total('input_tokens')
  const output = total('output_tokens')
  const tokens = input + output
  const percent = (n: number) => (tokens ? (100 * n) / tokens : 0)
  const legend = (name: string, value: number, kind: string) =>
    `<div class="between usage-legend">
       <span class="row"><i class="${kind}"></i>${name}</span>
       <span class="mono">${num(value)}<span class="muted">${percent(value).toFixed(1)}%</span></span>
     </div>`
  if (
    !mount(`<div class="usage-root stack">
      <div class="usage-charts">
        <section class="usage-split card">
          <h2>Token usage</h2>
          <div class="usage-token-count mono">${num(tokens)}</div>
          <div class="usage-share" aria-hidden="true">
            <div class="usage-in" style="flex-grow:${percent(input)}"></div>
            <div class="usage-out" style="flex-grow:${percent(output)}"></div>
          </div>
          ${legend('Input', input, 'usage-in')}${legend('Output', output, 'usage-out')}
        </section>
        <section class="card usage-top">
          <div class="between">
            <h2>Top models</h2>
            <select id="usage-metric" aria-label="Rank models by">
              <option value="requests">Requests</option>
              <option value="tokens">Tokens</option>
              <option value="cost_usd">Est. cost</option>
            </select>
          </div>
          <div id="usage-ranks"></div>
        </section>
      </div>
      <section class="card usage-details">
        <div class="usage-controls">
          <div class="tabs" role="group" aria-label="Group usage">
            <button id="usage-key">By API key</button>
            <button id="usage-model">By model</button>
          </div>
          <label class="usage-search">${icon('Search', 16)}<input type="search" id="usage-query" autocomplete="off"></label>
          <button id="usage-export" class="btn" title="Export filtered rows to CSV" aria-label="Export filtered rows to CSV">${icon('FileDown', 16)}<span>Export CSV</span></button>
        </div>
        <div class="usage-sort-mobile">
          <label for="usage-order">Sort by</label>
          <select id="usage-order"></select>
          <button id="usage-direction" class="btn square"></button>
        </div>
        <div id="usage-table"></div>
        <footer class="usage-foot muted small">${icon('Info', 15)}<span>Estimates use API rates for comparison. Your subscription is billed separately.</span></footer>
      </section>
    </div>`)
  )
    return
  const metric = $('usage-metric') as HTMLSelectElement
  const query = $('usage-query') as HTMLInputElement
  const exportButton = $('usage-export') as HTMLButtonElement
  const table = $('usage-table')
  const order = $('usage-order') as HTMLSelectElement
  const direction = $('usage-direction')
  const groups = ['key', 'model'] as const
  metric.value = usageMetric
  function modelChart() {
    const value = (row: UsageRow) =>
      usageMetric === 'tokens' ? row.input_tokens + row.output_tokens : row[usageMetric]
    const top = [...data.model].sort((a, b) => value(b) - value(a)).slice(0, 4)
    const max = top.length ? value(top[0]) : 0
    const target = $('usage-ranks')
    target.innerHTML = top.length
      ? top
          .map((r) => {
            const n = value(r)
            const display = usageMetric === 'cost_usd' ? usd(n) : num(n)
            const provider = r.provider || 'unknown'
            const model = esc(r.label || r.key || 'Unknown model')
            return `<button class="usage-rank" title="View logs for ${model}" aria-label="View logs for ${model}, ${display} ${esc(metric.selectedOptions[0].text)}">
        <span class="row">${brand(provider, 20)}<span>${model}</span></span>
        <span class="usage-bar"><span style="background:${color(provider)};width:${max ? (100 * n) / max : 0}%"></span></span>
        <span class="mono">${display}</span>
      </button>`
          })
          .join('')
      : '<p class="muted">No model activity in this period.</p>'
    target.querySelectorAll('button').forEach((button, index) => {
      button.onclick = () => openLogs({ model: top[index].key })
    })
  }
  metric.onchange = () => {
    usageMetric = metric.value as typeof usageMetric
    modelChart()
  }
  const columns = (): [UsageSort, string][] => [
    ['label', usageBy === 'key' ? 'API key' : 'Model'],
    ['requests', 'Requests'],
    ['errors', 'Errors'],
    ['input_tokens', 'Input tokens'],
    ['output_tokens', 'Output tokens'],
    ['cost_usd', 'Est. cost'],
    ['avg_latency_ms', 'Avg. latency'],
    ['last_used', 'Last used'],
  ]
  function sortBy(column: UsageSort) {
    usageAsc = usageSort === column ? !usageAsc : column === 'label'
    usageSort = column
    draw()
  }
  function sortRows() {
    const text = query.value.trim().toLowerCase()
    return data[usageBy]
      .filter((r) => [r.label, r.key, r.provider && label(r.provider)].join(' ').toLowerCase().includes(text))
      .sort((a, b) => {
        const delta = usageSort === 'label' ? a.label.localeCompare(b.label) : a[usageSort] - b[usageSort]
        return (usageAsc ? delta : -delta) || a.key.localeCompare(b.key)
      })
  }
  function usageRow(r: UsageRow) {
    const name = esc(r.label || r.key || 'Unknown')
    const mark =
      usageBy === 'model'
        ? brand(r.provider || '', 22)
        : `<span class="usage-key-icon">${icon('KeyRound', 15)}</span>`
    const sub = usageBy === 'model' ? esc(label(r.provider || '')) : esc(r.key)
    return `<tr>
      <td><div class="row">${mark}<div class="usage-name">
        <strong title="${name}">${name}</strong><span class="small muted${usageBy === 'key' ? ' mono' : ''}" title="${sub}">${sub}</span>
      </div></div></td>
      <td class="num" data-title="Requests">${num(r.requests)}</td>
      <td class="num ${r.errors ? 'error' : 'muted'}" data-title="Errors">${num(r.errors)}</td>
      <td class="num" data-title="Input tokens">${num(r.input_tokens)}</td>
      <td class="num" data-title="Output tokens">${num(r.output_tokens)}</td>
      <td class="num" data-title="Est. cost">${usd(r.cost_usd)}</td>
      <td class="num" data-title="Avg. latency">${ms(r.avg_latency_ms)}</td>
      <td class="usage-last muted" data-title="Last used" title="${esc(when(r.last_used / 1000))}">${esc(ago(r.last_used / 1000))}</td>
      <td><button class="usage-open" title="View logs for ${name}" aria-label="View logs for ${name}">${icon('ArrowUpRight', 16)}</button></td>
    </tr>`
  }
  function draw() {
    const rows = sortRows()
    exportButton.disabled = !rows.length
    order.value = usageSort
    direction.setAttribute('aria-label', usageAsc ? 'Sort descending' : 'Sort ascending')
    direction.innerHTML = usageAsc ? icon('ArrowUp') : icon('ArrowDown')
    if (!rows.length) {
      table.innerHTML = data[usageBy].length
        ? empty('Search', 'No matches', 'Try another name or clear the search.')
        : empty(
            'ChartColumnBig',
            'No usage in this period',
            'Choose a longer date range or send your first request.',
          )
      return
    }
    const header = columns()
      .map(([column, name]) => {
        const sorted = column === usageSort
        const order = usageAsc ? 'ascending' : 'descending'
        const indicator = sorted
          ? usageAsc
            ? icon('ArrowUp', 13)
            : icon('ArrowDown', 13)
          : icon('ArrowUpDown', 12)
        return `<th${sorted ? ` aria-sort="${order}"` : ''}>
        <button data-sort="${column}" title="Sort by ${name}">${name}${indicator}</button></th>`
      })
      .join('')
    table.innerHTML = `<table aria-label="Usage by ${usageBy}"><thead><tr>${header}<th aria-label="View logs"></th></tr></thead>
      <tbody>${rows.map(usageRow).join('')}</tbody></table>`
    table.querySelectorAll<HTMLButtonElement>('[data-sort]').forEach((button) => {
      button.onclick = () => {
        sortBy(button.dataset.sort as UsageSort)
        table.querySelector<HTMLButtonElement>('[aria-sort] button')?.focus({ preventScroll: true })
      }
    })
    table.querySelectorAll<HTMLTableRowElement>('tbody tr').forEach((tr, i) => {
      tr.onclick = () => openLogs({ [usageBy]: rows[i].key })
    })
  }
  function group() {
    for (const id of groups) {
      const btn = $('usage-' + id)
      btn.classList.toggle('active', usageBy === id)
      btn.setAttribute('aria-pressed', String(usageBy === id))
    }
    query.value = ''
    query.placeholder = usageBy === 'key' ? 'Search API keys' : 'Search models'
    query.setAttribute('aria-label', query.placeholder)
    order.innerHTML = columns()
      .map(([id, name]) => `<option value="${id}">${name}</option>`)
      .join('')
    draw()
  }
  for (const id of groups)
    $('usage-' + id).onclick = () => {
      usageBy = id
      group()
    }
  order.onchange = () => sortBy(order.value as UsageSort)
  direction.onclick = () => sortBy(usageSort)
  query.oninput = draw
  exportButton.onclick = () => {
    // Escape CSV quotes and keep untrusted labels from becoming spreadsheet formulas.
    const csvCell = (v: string | number) => {
      const text = typeof v === 'string' && /^[\s\u0000-\u001f]*[=+@-]/.test(v) ? "'" + v : String(v)
      return '"' + text.replace(/"/g, '""') + '"'
    }
    const lines = [
      [
        'Name',
        usageBy === 'key' ? 'Key ID' : 'Provider',
        'Requests',
        'Errors',
        'Input tokens',
        'Output tokens',
        'Est. cost (USD)',
        'Avg. latency (ms)',
        'Last used (UTC)',
      ],
      ...sortRows().map((r) => [
        r.label,
        usageBy === 'key' ? r.key : r.provider || '',
        r.requests,
        r.errors,
        r.input_tokens,
        r.output_tokens,
        r.cost_usd,
        r.avg_latency_ms,
        r.last_used ? new Date(r.last_used).toISOString() : '',
      ]),
    ]
    const csv = lines.map((row) => row.map(csvCell).join(',')).join('\r\n')
    const file = URL.createObjectURL(new Blob([csv], { type: 'text/csv;charset=utf-8' }))
    const link = document.createElement('a')
    link.href = file
    link.download = `subsrelay-usage-${usageBy}-${days}d.csv`
    link.click()
    window.setTimeout(() => URL.revokeObjectURL(file), 30000)
  }
  modelChart()
  group()
}
