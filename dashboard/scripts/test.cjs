// Run after building preview/ and dist/. No agid process or network required.
// Every production request below is intercepted, including the sign-in form.
const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { pathToFileURL } = require('node:url')
const { chromium } = require('playwright')
const root = path.resolve(__dirname, '..')
const preview = pathToFileURL(path.join(root, 'preview/index.html')).href
const dist = path.join(root, 'dist')
const problems = []
const pages = {
  overview: 'Overview',
  usage: 'Usage',
  logs: 'Logs',
  providers: 'Providers',
  keys: 'API keys',
  settings: 'Settings',
  start: 'Get started',
}

async function newPage(browser) {
  const page = await browser.newPage({
    viewport: { width: 1440, height: 960 },
    reducedMotion: 'reduce',
    colorScheme: 'light',
    locale: 'en-GB',
    serviceWorkers: 'block',
  })
  page.setDefaultTimeout(5000)
  page.on('pageerror', (error) => problems.push(error.stack || error.message))
  return page
}

async function ready(page, id) {
  await page.locator('[data-page="' + id + '"][aria-current=page]').waitFor({ state: 'attached' })
  await page.locator('#content:not([aria-busy]):not(:has(.pending))').waitFor()
  assert.equal(await page.textContent('#page-title'), pages[id])
  assert.equal(await page.locator('#retry').count(), 0, 'Unable to load ' + id)
  await page.evaluate(() => document.fonts.ready)
  const width = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)
  assert.ok(width <= 1, id + ' overflows the viewport by ' + width + 'px')
}

async function open(page, id) {
  if (await page.isVisible('#show-nav')) await page.click('#show-nav')
  await page.click('#navigation [data-page="' + id + '"]')
  await ready(page, id)
}

async function dismiss(page) {
  await page.keyboard.press('Escape')
  await page.locator('#sheet').waitFor({ state: 'hidden' })
}

async function navigation(page) {
  await ready(page, 'overview')
  assert.ok(await page.isVisible('#preview-tag'))
  assert.match(await page.textContent('#endpoint'), /127\.0\.0\.1:8787\/v1/)
  assert.match(await page.textContent('#content'), /24,794/)
  await page.click('#theme')
  assert.equal(await page.getAttribute('html', 'data-theme'), 'dark')
  await page.click('#theme')
  assert.equal(await page.getAttribute('html', 'data-theme'), 'light')
  for (const days of [1, 7, 90, 30]) {
    await page.click('[data-days="' + days + '"]')
    await ready(page, 'overview')
    assert.equal(await page.getAttribute('#range .active', 'data-days'), String(days))
    assert.equal((await page.textContent('#content')).includes('24,794'), days === 30)
  }
  await page.click('#show-tokens')
  assert.equal(await page.getAttribute('#show-tokens', 'aria-pressed'), 'true')
  await page.click('[data-share="1"]')
  assert.equal(await page.getAttribute('[data-share="1"]', 'aria-pressed'), 'true')
  await page.press('#trend-body [role=slider]', 'Home')
  assert.equal(await page.getAttribute('#trend-body [role=slider]', 'aria-valuenow'), '1')
  await page.press('#trend-body [role=slider]', 'ArrowRight')
  assert.equal(await page.getAttribute('#trend-body [role=slider]', 'aria-valuenow'), '2')
  await page.click('[data-share="1"]')
  await page.click('#show-requests')
  await page.click('[data-recent="0"]')
  await page.locator('#log-view-model').waitFor()
  await dismiss(page)
  await page.click('#service')
  await page.click('#service-settings')
  await ready(page, 'settings')
  await page.goBack()
  await ready(page, 'overview')
  await page.keyboard.press('Control+k')
  await page.fill('#command', 'show failed')
  await page.press('#command', 'Enter')
  await ready(page, 'logs')
  assert.ok(await page.isChecked('[name=errors]'))
  console.log('✓ Navigation, history, date ranges, themes and keyboard commands')
}

async function reports(page) {
  const rows = page.locator('#logs-results tbody tr')
  assert.equal(await rows.count(), 10)
  for (const status of await rows.locator('.logs-status').allTextContents()) assert.match(status, /[45]\d\d/)
  await page.click('#logs-next')
  assert.match(await page.textContent('#logs-position'), /Page 2/)
  await page.click('#logs-prev')
  await page.click('#logs-reset')
  await rows.nth(3).click()
  assert.match(await page.textContent('#sheet'), /429/)
  await page.click('#log-view-model')
  assert.equal(await page.inputValue('[name=model]'), 'claude-opus-4-6')
  await page.selectOption('[name=provider]', 'codex')
  await page.locator('#logs-results .empty-state').waitFor()
  await page.click('#logs-reset')
  await page.selectOption('[name=key]', { label: 'Hermes' })
  assert.ok((await rows.allTextContents()).every((line) => line.includes('Hermes')))
  await page.click('#logs-follow')
  assert.equal(await page.getAttribute('#logs-follow', 'aria-pressed'), 'true')
  await page.click('#logs-follow')
  await open(page, 'usage')
  await page.click('#usage-key')
  assert.equal(await page.locator('#usage-table tbody tr').count(), 4)
  await page.click('#usage-model')
  await page.click('[data-sort=requests]')
  await page.fill('#usage-query', 'sonnet')
  assert.equal(await page.locator('#usage-table tbody tr').count(), 1)
  const [download] = await Promise.all([page.waitForEvent('download'), page.click('#usage-export')])
  const csv = fs.readFileSync(await download.path(), 'utf8')
  assert.equal(csv.trim().split(/\r?\n/).length, 2)
  assert.match(csv, /claude-sonnet-4-6/)
  await page.click('.usage-open')
  await ready(page, 'logs')
  assert.equal(await page.inputValue('[name=model]'), 'claude-sonnet-4-6')
  assert.equal(await page.inputValue('[name=key]'), '')
  console.log('✓ Error drilldown, filtering, pagination, live updates, usage and CSV')
}

async function keys(page) {
  await open(page, 'keys')
  const name = 'Sample <widget> & client'
  const entries = page.locator('[data-key-index]').filter({ hasText: name })
  await page.click('#key-create')
  await page.fill('#key-name', name)
  await page.selectOption('[name=expiry]', '30')
  await page.click('#key-submit')
  const issued = await page.textContent('#key-value')
  await page.click('.key-receipt summary')
  for (const shell of ['ps', 'curl']) {
    await page.click('#key-' + shell)
    assert.ok(!(await page.textContent('#key-example')).includes(issued))
  }
  await dismiss(page)
  await page.locator('#key-value').waitFor({ state: 'detached' })
  assert.ok(!(await page.content()).includes(issued))
  assert.equal(await entries.count(), 1)
  for (const [act, expected] of [
    ['disable', 'Disabled'],
    ['enable', 'Active'],
    ['scope', 'Global'],
    ['rotate', 'Active'],
    ['revoke', 'Revoked'],
  ]) {
    await entries.first().click()
    await page.click('#key-' + act)
    await page.click('#key-submit')
    if (act === 'rotate') {
      assert.notEqual(await page.textContent('#key-value'), issued)
      await dismiss(page)
    }
    await entries.first().getByText(expected, { exact: true }).waitFor()
  }
  await page.fill('#key-query', name)
  await page.click('[data-key-group="2"]')
  assert.equal(await entries.count(), 2)
  await page.click('[data-key-group="1"]')
  assert.equal(await entries.count(), 0)
  console.log('✓ Key issuance, escaped labels, secret dismissal, scopes, rotation and revocation')
}

async function setup(page) {
  await open(page, 'start')
  assert.equal(await page.getAttribute('[role=progressbar]', 'aria-valuenow'), '4')
  await page.click('[data-agent=codex] [data-setup-test]')
  assert.match(await page.textContent('[data-agent=codex] .setup-test-result'), /ready/)
  await page.click('#setup-key')
  await page.locator('#key-name').waitFor()
  await dismiss(page)
  await open(page, 'providers')
  await page.selectOption('#provider-filter', 'codex')
  assert.equal(await page.textContent('#provider-count'), '2')
  await page.fill('#provider-query', '5.4')
  assert.equal(await page.textContent('#provider-count'), '1')
  await page.click('[data-provider-detail]')
  await page.click('#provider-test-btn')
  assert.match(await page.textContent('#provider-test [role=status]'), /ready/)
  await page.click('#provider-connect')
  assert.match(await page.textContent('#sheet'), /agid providers/)
  await page.click('#provider-check')
  console.log('✓ Setup checklist, test prompts, catalog filters and provider controls')
}

async function settings(page) {
  await open(page, 'settings')
  await page.fill('#settings-path', 'sample-folder')
  await page.click('#settings-save')
  await page.click('#settings-start-toggle')
  await page.click('#refresh')
  await ready(page, 'settings')
  assert.equal(await page.inputValue('#settings-path'), 'sample-folder')
  assert.equal(await page.getAttribute('#settings-start-toggle', 'aria-checked'), 'false')
  await page.click('#settings-password')
  await page.fill('[name=password]', 'sample-value')
  await page.click('#settings-credentials [type=submit]')
  await page.click('#settings-remove')
  await page.fill('[name=current]', 'sample-value')
  await page.click('#settings-credentials [type=submit]')
  await page.locator('#settings-remove').waitFor({ state: 'detached' })
  await page.click('#settings-uninstall')
  assert.ok(await page.isDisabled('#settings-review'))
  await page.check('[name=settings-mode][value=program]')
  await page.click('#settings-review')
  assert.match(await page.textContent('#sheet'), /simulates/)
  await dismiss(page)
  await page.click('#identity')
  await page.click('#logout')
  await page.locator('#signin').waitFor()
  assert.ok(await page.isHidden('#app'))
  await page.click('#signin [type=submit]')
  await ready(page, 'settings')
  console.log('✓ Settings, password simulation, uninstall review and sign-out')
}

// Serve the production files directly to Playwright, never to a listening port.
// The browser cannot reach a real local server during this test.
async function production(browser) {
  const page = await newPage(browser)
  const base = 'http://127.0.0.1:8787/dashboard/'
  const app = fs.readFileSync(path.join(dist, 'app.js'), 'utf8')
  assert.doesNotMatch(app, /demoApi\s*=|Demo account|_example_only/)
  let loggedIn = false,
    failOnce = true
  await page.route('**/*', async (route) => {
    const request = route.request()
    const url = request.url()
    if (url.startsWith(base)) {
      const file = url.slice(base.length) || 'index.html'
      if (file.startsWith('api/')) {
        if (request.headers()['x-agid-dashboard'] !== '1')
          problems.push('Missing dashboard header on ' + file)
        if (
          file === 'api/login' &&
          request.method() === 'POST' &&
          request.postDataJSON().password === 'sample-value'
        ) {
          loggedIn = true
          return route.fulfill({ json: { ok: true } })
        }
        if (!loggedIn)
          return route.fulfill({ status: 401, json: { error: 'login required', password_set: true } })
        if (file === 'api/version')
          return route.fulfill({
            json: { version: '1.0', update: '1.1', command: 'agid update', can_update: false },
          })
        if (file === 'api/start')
          return route.fulfill({
            json: { agents: [], keys: 0, used: false, base_url: 'http://127.0.0.1:8787/v1', link: {} },
          })
        if (file === 'api/keys' && request.method() === 'POST')
          return route.fulfill({ status: 400, json: { error: 'unknown profile "x" (known: readonly)' } })
        if (file.startsWith('api/overview?')) {
          // Small counts from agid's own provider names, including the ones it gives local sources.
          const days = Number(new URL(url).searchParams.get('days'))
          const day = (ago) => {
            const t = new Date()
            t.setDate(t.getDate() - ago)
            return [t.getFullYear(), t.getMonth() + 1, t.getDate()]
              .map((x) => String(x).padStart(2, '0'))
              .join('-')
          }
          const point = (ago, provider, requests) => ({
            day: day(ago),
            provider,
            requests,
            errors: 0,
            input_tokens: 10 * requests,
            output_tokens: requests,
            cost_usd: 0,
          })
          const series = ['claude-code', 'codex', 'antigravity', 'openrouter', 'chatgpt', 'ollama']
            .map((p) => point(1, p, 1))
            .concat([point(0, 'lmstudio', 5), point(0, 'unknown', 1)])
          const sum = (k) => series.reduce((n, p) => n + p[k], 0)
          return route.fulfill({
            json: {
              since: day(days - 1),
              series,
              summary: {
                requests: sum('requests'),
                errors: 0,
                input_tokens: sum('input_tokens'),
                output_tokens: sum('output_tokens'),
                cost_usd: 0,
                p50_latency_ms: 0,
                p95_latency_ms: 0,
                p50_ttft_ms: 0,
              },
            },
          })
        }
        if (file.startsWith('api/logs?')) return route.fulfill({ json: { rows: [] } })
        if (file === 'api/keys') {
          if (failOnce) {
            failOnce = false
            return route.fulfill({ status: 503, json: { error: 'Fixture temporarily offline' } })
          }
          return route.fulfill({ json: { keys: [], profiles: [{ name: 'readonly' }], cloud: false } })
        }
      } else if (!file.includes('..') && fs.existsSync(path.join(dist, file))) {
        return route.fulfill({
          path: path.join(dist, file),
          headers: {
            'Content-Security-Policy':
              "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'",
          },
        })
      }
    }
    problems.push('Unexpected production request ' + url)
    await route.abort()
  })
  await page.goto(base + '#keys')
  await page.locator('#password').waitFor()
  assert.ok(await page.isHidden('#app'))
  await page.fill('#password', 'incorrect-sample')
  await page.click('#signin [type=submit]')
  await page.locator('#signin-error:not(:empty)').waitFor()
  await page.fill('#password', 'sample-value')
  await page.click('#signin [type=submit]')
  await page.click('#retry')
  await ready(page, 'keys')
  assert.ok(await page.isHidden('#preview-tag'))
  await page.click('#later')
  assert.ok(await page.isHidden('#update'))
  await page.locator('#content .empty-state').waitFor()
  await page.click('#key-create')
  assert.ok(await page.isDisabled('[name=scope]'))
  // agid's errors start in lower case; the dashboard shows them as sentences.
  await page.fill('#key-name', 'Sample app')
  await page.click('#key-submit')
  await page.locator('#key-error:not(:empty)').waitFor()
  assert.match(await page.textContent('#key-error'), /^Unknown profile/)
  await dismiss(page)
  await page.click('#navigation [data-page=overview]')
  await ready(page, 'overview')
  const share = page.locator('.share-list')
  const names = await share.locator('.provider-share span:nth-child(3)').allTextContents()
  assert.ok(names.includes('LM Studio') && names.includes('Other'), 'provider names: ' + names)
  assert.equal(names.length, 8)
  assert.ok(await share.evaluate((el) => el.scrollHeight <= el.clientHeight), 'every provider is in view')
  for (const tick of await page.locator('.gridline span').allTextContents())
    assert.match(tick, /^\d+$/, 'whole-number axis step, not ' + tick)
  loggedIn = false
  await page.click('#refresh')
  await page.locator('#password').waitFor()
  assert.equal(await page.textContent('#content'), '')
  await page.close()
  console.log(
    '✓ Production bundle, intercepted login, CSP, retry, update dismissal, empty state, errors, provider names, axis and expiry',
  )
}

async function run() {
  const browser = await chromium.launch({
    executablePath: process.env.CHROMIUM_PATH || chromium.executablePath(),
  })
  try {
    const page = await newPage(browser)
    await page.route(/^https?:/, (route) => {
      problems.push('Unexpected network request by preview ' + route.request().url())
      return route.abort()
    })
    await page.goto(preview)
    await navigation(page)
    await reports(page)
    await keys(page)
    await setup(page)
    await settings(page)
    for (const width of [768, 360]) {
      await page.setViewportSize({ width, height: 800 })
      for (const id of Object.keys(pages)) await open(page, id)
      console.log('✓ All sections at ' + width + 'px')
    }
    await page.close()
    await production(browser)
    assert.deepEqual(problems, [])
  } finally {
    await browser.close()
  }
}

run().catch((error) => {
  console.error(error, ...problems)
  process.exitCode = 1
})
