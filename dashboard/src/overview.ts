type Traffic = {
  requests: number
  input_tokens: number
  output_tokens: number
  cost_usd: number
  errors: number
}
type Point = Traffic & { day: string; provider: string }
type PeriodSummary = Traffic & { p50_latency_ms: number; p95_latency_ms: number; p50_ttft_ms: number }
let graphMetric: 'requests' | 'tokens' = 'requests'
let graphProvider = ''
const totalTokens = (s: Pick<Traffic, 'input_tokens' | 'output_tokens'>) => s.input_tokens + s.output_tokens
const dailySum = (records: Point[]) =>
  records.reduce(
    (s, p) => ({
      requests: s.requests + p.requests,
      input_tokens: s.input_tokens + p.input_tokens,
      output_tokens: s.output_tokens + p.output_tokens,
      errors: s.errors + p.errors,
      cost_usd: s.cost_usd + p.cost_usd,
    }),
    { requests: 0, input_tokens: 0, output_tokens: 0, errors: 0, cost_usd: 0 },
  )
// Shape-preserving Hermite tangents prevent artificial peaks between observations.
function curve(values: number[], max: number, width: number, height: number, min = 0) {
  const dx = width / (values.length - 1)
  const y = values.map((v) => height - ((v - min) * height) / (max - min || 1))
  const slopes = y.map((v, i) => {
    if (i === 0) return y[1] - v
    if (i === y.length - 1) return v - y[i - 1]
    const a = v - y[i - 1],
      b = y[i + 1] - v
    return a * b <= 0 ? 0 : (2 * a * b) / (a + b)
  })
  return (
    'M0 ' +
    y[0] +
    y
      .slice(1)
      .map(
        (v, i) =>
          `C${(i + 0.34) * dx} ${y[i] + slopes[i] / 3} ${(i + 0.66) * dx} ${v - slopes[i + 1] / 3} ${(i + 1) * dx} ${v}`,
      )
      .join('')
  )
}
function overviewMetrics(s: PeriodSummary, days: Traffic[]) {
  function tile(
    key: string,
    title: string,
    glyph: string,
    value: string,
    note: string,
    series: number[],
    tint: string,
  ) {
    const trace =
      series.length > 1 && series.some(Boolean)
        ? curve(series, Math.max(...series), 100, 35, Math.min(...series) * 0.94)
        : ''
    return `<article class="stat card" style="--trace:${tint}">
      <h2>${icon(glyph, 17)}${title}</h2>
      <div class="stat-inner"><strong class="mono">${value}</strong>${
        trace
          ? `<svg viewBox="-2 -3 104 50" preserveAspectRatio="none" aria-hidden="true">
        <defs><linearGradient id="fill-${key}" x1="0" x2="0" y1="0" y2="1"><stop stop-color="var(--trace)" stop-opacity=".21"/><stop offset="1" stop-color="var(--trace)" stop-opacity="0"/></linearGradient></defs>
        <path d="${trace} L100 46H0Z" fill="url(#fill-${key})"/>
        <path d="${trace}" stroke="var(--trace)" fill="none" stroke-width="1.65" stroke-linecap="round" vector-effect="non-scaling-stroke"/>
      </svg>`
          : ''
      }</div>
      <div class="stat-meta muted">${note}</div>
    </article>`
  }
  const rate = s.requests ? (s.errors / s.requests) * 100 : 0
  return `<section class="metrics" aria-label="Totals">
    ${tile(
      'req',
      'Total requests',
      'ArrowLeftRight',
      num(s.requests),
      `${num(s.requests - s.errors)} successful`,
      days.map((t) => t.requests),
      color('claude-code'),
    )}
    ${tile('tok', 'Total tokens', 'Layers', compact(totalTokens(s)), `${compact(s.input_tokens)} in <span>·</span> ${compact(s.output_tokens)} out`, days.map(totalTokens), color('antigravity'))}
    ${tile(
      'cost',
      'Estimated cost',
      'CircleDollarSign',
      usd(s.cost_usd),
      '<span title="Equivalent API cost. Subscriptions are not billed per token.">API equivalent</span>',
      days.map((t) => t.cost_usd),
      color('openrouter'),
    )}
    ${tile(
      'rate',
      'Error rate',
      'Activity',
      s.requests ? rate.toFixed(2) + '%' : '–',
      s.errors
        ? `<button id="failed-logs">${num(s.errors)} failed requests ${icon('ArrowUpRight', 13)}</button>`
        : 'No failures',
      days.map((t) => (t.requests ? (t.errors * 100) / t.requests : 0)),
      rate >= 5 ? 'var(--danger)' : color('codex'),
    )}
  </section>`
}
function recentRequests(rows: RequestLog[]) {
  return `<section class="card recent">
    <div class="between overview-heading"><h2>Recent requests</h2>
      <button class="link" id="all-logs">View logs ${icon('ArrowRight', 16)}</button></div>
    ${
      !rows.length
        ? empty(
            'ScrollText',
            'No requests yet',
            'Once an app calls your endpoint, its recent requests will appear here.',
          )
        : `<div class="table-wrap"><table><thead><tr><th>Model</th><th>API key</th><th>Status</th><th>Latency</th><th>Tokens</th><th>Time</th><th></th></tr></thead>
      <tbody>${rows
        .map(
          (r, i) => `<tr data-recent="${i}">
        <td><button>${brand(r.provider, 20)}<span>${esc(r.model || 'Unknown model')}</span></button></td>
        <td>${esc(r.key_name || '–')}</td>
        <td>${pill(String(r.status) + (r.status >= 400 ? ' Error' : ' OK'), r.status >= 400 ? 'err' : 'ok')}</td>
        <td class="mono">${ms(r.latency_ms)}</td><td class="mono">${num(totalTokens(r))}</td>
        <td class="muted" title="${esc(when(r.ts / 1000))}">${esc(ago(r.ts / 1000))}</td>
        <td>${icon('ChevronRight', 16)}</td></tr>`,
        )
        .join('')}</tbody></table></div>`
    }
    </section>`
}
async function loadOverview() {
  const count = state.days,
    epoch = pageLoad
  const [d, logs] = await Promise.all([
    api('overview?days=' + count),
    api('logs?limit=5').catch((e) => {
      if (e.message === 'login required') throw e
      return null
    }),
  ])
  if (state.page !== 'overview' || epoch !== pageLoad) return
  const account = d.account,
    summary: PeriodSummary = d.summary,
    points: Point[] = d.series || []
  if (account) updateAccount(account)
  const days = Array.from({ length: count }, (_, i) => {
    const start = new Date(d.since + 'T12:00:00')
    start.setDate(start.getDate() + i)
    const day = [start.getFullYear(), start.getMonth() + 1, start.getDate()]
      .map((x) => String(x).padStart(2, '0'))
      .join('-')
    return {
      name: start.toLocaleDateString('en-US', { month: 'short', day: 'numeric' }),
      rows: points.filter((p) => p.day === day),
    }
  })
  const providers = [...new Set(points.map((p) => p.provider))]
  if (!providers.includes(graphProvider)) graphProvider = ''
  const notice = account?.problem
    ? `<div class="card pad error" role="alert"><strong>Requests paused</strong><p>${esc(account.problem)}</p>
    ${account.checkin_error ? `<p>Last check-in failed. ${esc(account.checkin_error)}</p>` : ''}
    <a href="#start">Review setup</a></div>`
    : ''
  if (
    !mount(`<div class="stack overview">${notice}
    ${overviewMetrics(
      summary,
      days.map((d) => dailySum(d.rows)),
    )}
    <div class="chart-pair">
      <section class="card trend">
        <div class="between overview-heading"><h2>Activity</h2>
          <div class="segmented" aria-label="Chart metric" role="group"><button id="show-requests">Requests</button><button id="show-tokens">Tokens</button></div>
        </div>
        <div id="trend-body"></div>
        <footer class="latencies">${[
          ['Median latency', summary.p50_latency_ms],
          ['P95 latency', summary.p95_latency_ms],
          ['First token', summary.p50_ttft_ms],
        ]
          .map(
            ([title, value]) =>
              `<div title="${title === 'First token' ? 'Median time to first token for streamed requests' : title}"><span>${title}</span><span class="mono">${ms(Number(value))}</span></div>`,
          )
          .join('')}</footer>
      </section>
      <section class="card share"><div class="between overview-heading"><h2>By provider</h2><a class="btn ghost square sm" href="#providers" aria-label="Open providers">${icon('ArrowUpRight', 17)}</a></div>
        <div id="distribution"></div></section>
    </div>
    ${logs ? recentRequests(logs.rows || []) : '<div class="card pad">Could not load recent requests. <a href="#logs">Open logs</a></div>'}
  </div>`)
  )
    return
  $('failed-logs')?.addEventListener('click', () => openLogs({ errors: true }))
  $('all-logs')?.addEventListener('click', () => openLogs())
  document
    .querySelectorAll<HTMLElement>('[data-recent]')
    .forEach((row) => (row.onclick = () => logDetails(logs.rows[Number(row.dataset.recent)])))
  function paint() {
    const isTokens = graphMetric === 'tokens'
    const measure = (d: Traffic) => (isTokens ? totalTokens(d) : d.requests)
    const total = measure(summary)
    for (const key of ['requests', 'tokens']) {
      const el = $('show-' + key)
      el.classList.toggle('active', key === graphMetric)
      el.setAttribute('aria-pressed', String(key === graphMetric))
    }
    if (!total) {
      $('trend-body').innerHTML = empty(
        'ChartSpline',
        'No ' + graphMetric + ' in this period',
        'Try a longer date range or send a request from an app.',
      )
      $('distribution').innerHTML = empty(
        'Blocks',
        'No activity',
        'Usage by provider appears after your first request.',
      )
      return
    }
    const shares = providers
      .map((provider) => ({
        provider,
        value: measure(dailySum(points.filter((p) => p.provider === provider))),
      }))
      .sort((a, b) => b.value - a.value)
    let offset = 0
    const donut = shares
      .map(({ provider, value }) => {
        const frac = (value / total) * 100,
          gap = shares.length === 1 ? 0 : Math.min(0.95, frac * 0.25)
        const html = `<circle cx="80" cy="80" r="68" fill="none" pathLength="100" stroke="${color(provider)}" stroke-width="18" stroke-dasharray="${frac - gap} ${100 - frac + gap}" stroke-dashoffset="${-offset - gap / 2}" opacity="${graphProvider && provider !== graphProvider ? 0.22 : 1}"/>`
        offset += frac
        return html
      })
      .join('')
    const renderLegend = () =>
      shares
        .map(
          (
            { provider, value },
            i,
          ) => `<button class="provider-share" data-share="${i}" aria-pressed="${provider === graphProvider}" title="Filter activity by ${esc(label(provider))}">
        <i style="background:${color(provider)}"></i>${brand(provider, 17)}<span>${esc(label(provider))}</span><span class="mono">${isTokens ? compact(value) : num(value)}</span><span class="mono muted">${((value / total) * 100).toFixed(1)}%</span></button>`,
        )
        .join('')
    $('distribution').innerHTML =
      `<div class="ring"><svg aria-hidden="true" viewBox="0 0 160 160">${donut}</svg>
      <div><strong class="mono">${isTokens ? compact(total) : num(total)}</strong><span>Total ${graphMetric}</span></div></div><div class="share-list">${renderLegend()}</div>`
    $('distribution')
      .querySelectorAll<HTMLElement>('[data-share]')
      .forEach(
        (button, i) =>
          (button.onclick = () => {
            graphProvider = graphProvider === shares[i].provider ? '' : shares[i].provider
            paint()
            $('distribution').querySelectorAll<HTMLElement>('[data-share]')[i].focus({ preventScroll: true })
          }),
      )
    const vals = days.map((day) =>
      measure(dailySum(day.rows.filter((r) => !graphProvider || r.provider === graphProvider))),
    )
    const highest = Math.max(...vals, 1),
      order = 10 ** Math.floor(Math.log10(highest / 4))
    // Whole-number steps: requests and tokens are counts, so the axis never reads 3.75 or 12.5.
    const step = Math.max(
      1,
      [1, 1.25, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10]
        .map((n) => n * order)
        .find((n) => n >= highest / 4 && Number.isInteger(n)) || Math.ceil(highest / 4),
    )
    const top = step * 4
    const stroke = graphProvider ? color(graphProvider) : 'var(--signal)'
    const line = vals.length > 1 ? curve(vals, top, 800, 220) : ''
    const x = (n: number) => (vals.length === 1 ? 50 : (n * 100) / (vals.length - 1))
    const y = (n: number) => (1 - vals[n] / top) * 100
    const ticks = Array.from({ length: Math.min(vals.length, innerWidth < 550 ? 4 : 6) }, (_, i) => i)
    const fmt = (n: number) => (n >= 10000 ? compact(n) : num(n))
    $('trend-body').innerHTML =
      `<div class="plot" tabindex="0" role="slider" aria-label="Daily ${graphMetric} · use arrow keys" aria-valuemin="1" aria-valuemax="${count}" aria-valuenow="${count}" aria-valuetext="${days[count - 1].name}, ${num(vals[count - 1])}" style="--stroke:${stroke}">
      ${[0, 1, 2, 3, 4].map((i) => `<div class="gridline" style="top:${i * 25}%"><span>${fmt(step * (4 - i))}</span></div>`).join('')}
      ${
        line
          ? `<svg class="curve" viewBox="0 0 800 220" preserveAspectRatio="none" aria-hidden="true">
        <defs><linearGradient id="volume" x1="0" y1="0" x2="0" y2="1"><stop stop-color="var(--stroke)" stop-opacity=".25"/><stop offset="1" stop-color="var(--stroke)" stop-opacity=".012"/></linearGradient></defs>
        <path d="${line} L800 220H0Z" fill="url(#volume)"/>
        <path d="${line}" fill="none" stroke="var(--stroke)" stroke-width="2.7" stroke-linejoin="round" stroke-linecap="round" vector-effect="non-scaling-stroke"/>
      </svg>`
          : `<div class="one-day" style="height:${100 - y(0)}%"></div>`
      }
      <div class="latest" style="left:${x(count - 1)}%;top:${y(count - 1)}%"></div>
      ${ticks
        .map((i) => {
          const j = Math.round((i * (vals.length - 1)) / (ticks.length - 1 || 1))
          return `<span class="tick" style="left:${x(j)}%">${days[j].name}</span>`
        })
        .join('')}
      <div id="cursor" hidden><div class="latest"></div><div id="graph-tip"></div></div>
    </div>`
    const plot = $('trend-body').querySelector<HTMLElement>('.plot')!
    let index = count - 1
    function highlight(i: number) {
      index = Math.max(0, Math.min(i, count - 1))
      $('cursor').hidden = false
      $('cursor').style.left = x(index) + '%'
      $('cursor').querySelector<HTMLElement>('.latest')!.style.top = y(index) + '%'
      const tip = $('graph-tip')
      tip.style.left = x(index) > 55 ? 'auto' : '10px'
      tip.style.right = x(index) > 55 ? '10px' : 'auto'
      tip.innerHTML = `<strong>${days[index].name}</strong>${providers
        .filter((p) => !graphProvider || graphProvider === p)
        .map(
          (p) =>
            `<div class="between"><span>${esc(label(p))}</span><span class="mono">${num(measure(dailySum(days[index].rows.filter((r) => r.provider === p))))}</span></div>`,
        )
        .join('')}<div class="between"><b>Total</b><span class="mono">${num(vals[index])}</span></div>`
      plot.setAttribute('aria-valuenow', String(index + 1))
      plot.setAttribute('aria-valuetext', days[index].name + ', ' + num(vals[index]))
    }
    plot.onpointermove = (e) =>
      highlight(
        Math.round(((e.clientX - plot.getBoundingClientRect().left) / plot.clientWidth) * (count - 1)),
      )
    plot.onpointerleave = plot.onblur = () => {
      $('cursor').hidden = true
    }
    plot.onfocus = () => highlight(index)
    plot.onkeydown = (e) => {
      if (['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'Home', 'End'].includes(e.key)) {
        e.preventDefault()
        highlight(
          e.key === 'Home'
            ? 0
            : e.key === 'End'
              ? count - 1
              : index + (['ArrowLeft', 'ArrowDown'].includes(e.key) ? -1 : 1),
        )
      } else if (e.key === 'Escape') $('cursor').hidden = true
    }
  }
  $('show-requests').onclick = () => {
    graphMetric = 'requests'
    paint()
  }
  $('show-tokens').onclick = () => {
    graphMetric = 'tokens'
    paint()
  }
  paint()
}
