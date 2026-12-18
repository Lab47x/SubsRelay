// Render only the isolated, fictional preview. Never capture a user's dashboard.
const fs = require('node:fs')
const path = require('node:path')
const { pathToFileURL } = require('node:url')
const { chromium } = require('playwright')
const base = path.resolve(__dirname, '..')
const preview = pathToFileURL(path.join(base, 'preview/index.html')).href
const target = path.join(base, 'screenshots')
const pages = {
  overview: 'Overview',
  usage: 'Usage',
  logs: 'Logs',
  providers: 'Providers',
  keys: 'API keys',
  settings: 'Settings',
  start: 'Get started',
}
const details = [
  ['usage', 'models', 'Usage by model', '#usage-model'],
  ['logs', 'request', 'Request details', '.logs-open button'],
  ['logs', 'error', 'Failed request', '.logs-open button', 3],
  ['providers', 'provider', 'Provider details', '[data-provider-index="0"]'],
  ['providers', 'manage', 'Manage providers', '#provider-manage'],
  ['keys', 'create', 'Create an API key', '#key-create'],
  ['keys', 'permissions', 'Key details', '.key-name'],
  ['settings', 'password', 'Set a password', '#settings-password'],
  ['settings', 'uninstall', 'Review uninstall options', '#settings-uninstall'],
  ['overview', 'actions', 'Quick actions', '#commands'],
]
async function run() {
  const browser = await chromium.launch({
    executablePath: process.env.CHROMIUM_PATH || chromium.executablePath(),
  })
  const entries = []
  try {
    async function render(group, page, name, title, selector, index = 0) {
      const phone = group === 'mobile'
      const width = phone ? 390 : 1440
      const height = phone ? 844 : 960
      const p = await browser.newPage({
        viewport: { width, height },
        deviceScaleFactor: 2,
        locale: 'en-GB',
        timezoneId: 'Europe/London',
        colorScheme: group === 'dark' ? 'dark' : 'light',
        reducedMotion: 'reduce',
      })
      p.setDefaultTimeout(7000)
      await p.route(/^https?:/, (r) => r.abort())
      await p.goto(preview + '#' + page)
      await p.waitForSelector('#preview-tag:visible')
      await p.waitForSelector('#content:not([aria-busy]):not(:has(.pending))')
      await p.evaluate(() => document.fonts.ready)
      if (selector) {
        await p.locator(selector).nth(index).click()
        if (name === 'uninstall') await p.locator('[name=settings-mode][value=program]').check()
        if (name !== 'models') await p.locator('#sheet').waitFor()
      }
      if (!phone && !(await p.locator('dialog[open]').count())) {
        const full = await p.evaluate(() => document.documentElement.scrollHeight)
        if (full > height) await p.setViewportSize({ width, height: full })
      }
      await p.mouse.move(width - 1, 0)
      await p.evaluate(() => document.fonts.ready)
      await p.waitForTimeout(230)
      const dir = path.join(target, group)
      fs.mkdirSync(dir, { recursive: true })
      const file = group + '/' + name + '.png'
      if (await p.locator('#retry').count()) throw Error(file + ' has no data')
      await p.screenshot({ fullPage: true, animations: 'disabled', path: path.join(target, file) })
      await p.close()
      entries.push({ group, name, title, page, file })
      console.log(file)
    }
    for (const group of ['desktop', 'dark', 'mobile'])
      for (const [page, title] of Object.entries(pages)) await render(group, page, page, title)
    for (const [page, name, title, selector, n] of details)
      await render('details', page, name, title, selector, n)
    fs.writeFileSync(path.join(target, 'manifest.json'), JSON.stringify(entries, null, 2) + '\n')
  } finally {
    await browser.close()
  }
}
run().catch((err) => {
  console.error(err)
  process.exitCode = 1
})
