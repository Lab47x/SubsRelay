import { existsSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { test, expect, type Page } from '@playwright/test'
import { docPaths } from '../src/docs/registry'
import { dockerImage, pages } from '../src/shared'
import { themeScriptHash } from '../server/core'

// The docs have a host of their own; in development that is docs.localhost on the dev server's port.
const docs = (path: string) => 'http://docs.localhost:5173' + path
// The docs are a bundle of their own that the page loads after the main one, so wait for the page to
// render before looking at it.
async function openDoc(page: Page, path: string) {
  await page.goto(docs(path))
  await expect(page.locator('.docs-article h1')).toBeVisible()
}

test('every site page has a heading and fits the screen', async ({ page }) => {
  for (const path of Object.keys(pages)) {
    await page.goto(path)
    await expect(page.locator('h1')).toBeVisible()
    await page.evaluate(() => document.fonts.ready)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), path).toBeTruthy()
  }
})
test('marketing navigation, copy choices and waitlist', async ({ page }) => {
  await page.goto('/waitlist')
  await page.getByLabel('Email address').fill('beta@example.com')
  await page.getByRole('button', { name: 'Join the waitlist' }).click()
  await expect(page.getByRole('status')).toContainText('on the list')
  // On a wide screen the four use cases and the three plans each sit in one row.
  const oneRow = (selector: string) =>
    page
      .locator(selector)
      .evaluateAll((cards) => new Set(cards.map((c) => (c as HTMLElement).offsetTop)).size)
  const wide = (page.viewportSize()?.width ?? 0) > 1040
  await page.goto('/pricing')
  await expect(page.locator('.plans article')).toHaveCount(3)
  if (wide) expect(await oneRow('.plans article')).toBe(1)
  await page.goto('/')
  await expect(page.locator('.uses > a')).toHaveCount(4)
  if (wide) expect(await oneRow('.uses > a')).toBe(1)
  await expect(page.locator('.port')).toHaveCount(8)
  expect(await page.locator('.circuit').evaluate((el) => el.scrollWidth <= el.clientWidth + 1)).toBeTruthy()
  await page.getByLabel('Pause animation').click()
  await expect(page.getByLabel('Play animation')).toBeVisible()
  // The installer can't change the terminal's PATH on macOS and Linux, so the first run uses the full path.
  await expect(page.locator('.console')).toContainText('~/.local/bin/agid')
  await page.getByText('Windows', { exact: true }).click()
  await expect(page.locator('.console')).toContainText('install.ps1')
  await expect(page.locator('.console')).not.toContainText('~/.local/bin')
  // The key example matches the app: a key gets a profile, whose limit is per hour.
  await page.getByRole('button', { name: /Create an API key/ }).click()
  await expect(page.locator('#example')).toContainText('60 per hour')
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await expect(page.locator('.pause')).toBeHidden()
})
test('unknown pages look like the site', async ({ page }) => {
  await page.goto('/no-such-page')
  await expect(page.getByRole('heading', { name: 'Page not found' })).toBeVisible()
  await expect(page).toHaveTitle('Page not found · SubsRelay')
  await expect(page.locator('footer')).toBeVisible()
  // The button keeps its own size instead of stretching to fill the page.
  const back = await page.getByRole('link', { name: 'Back to SubsRelay' }).boundingBox()
  expect(back!.height).toBeLessThan(80)
})
test('docs: every page renders on the docs host, and the site’s old addresses move there', async ({
  page,
}) => {
  // One visit per docs page, on a dev server that builds each page on first request.
  test.setTimeout(120_000)
  for (const path of docPaths) {
    await openDoc(page, path)
    await expect(page.locator('h1')).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), path).toBeTruthy()
    // Until SubsRelay's Docker image is published, no page may tell readers to pull or reach it.
    if (!dockerImage)
      expect(await page.locator('main').textContent(), path).not.toMatch(/ghcr\.io\/lab47x|agenticid:8787/)
  }
  await page.goto('/docs/keys?from=site#create')
  await expect(page).toHaveURL(docs('/keys?from=site#create'))
  await expect(page).toHaveTitle('Keys and profiles · SubsRelay docs')
  // The header leads back to the site, and the site's header leads to the docs.
  await openDoc(page, '/')
  await expect(page).toHaveTitle('SubsRelay documentation')
  const header = page.locator('header')
  if (await page.getByRole('button', { name: 'Open menu' }).isVisible())
    await page.getByRole('button', { name: 'Open menu' }).click()
  await expect(header.getByRole('link', { name: 'Docs' })).toHaveAttribute('aria-current', 'page')
  await header.getByRole('link', { name: 'Pricing' }).click()
  await expect(page).toHaveURL('http://localhost:5173/pricing')
  await expect(page.locator('#main-nav a', { hasText: /^Docs$/ })).toHaveAttribute('href', docs('/'))
})
test('docs: the menu opens on a phone, lists the pages, filters and marks the page', async ({ page }) => {
  await openDoc(page, '/quickstart')
  const nav = page.getByRole('navigation', { name: 'Documentation' })
  const menu = page.getByRole('button', { name: /Docs menu/ })
  if (await menu.isVisible()) {
    await expect(nav).toBeHidden()
    await menu.click()
  }
  await expect(nav).toBeVisible()
  await expect(nav.getByRole('link', { name: 'Quickstart' })).toHaveAttribute('aria-current', 'page')
  // Integration guides are listed only while one is open, or while filtering.
  const guides = docPaths.filter((p) => p.startsWith('/integrations/'))
  await expect(nav.getByRole('link')).toHaveCount(docPaths.length - guides.length)
  await page.getByLabel('Filter documentation pages').fill('check-in')
  await expect(nav.getByRole('link')).toHaveCount(1)
  await expect(nav.getByRole('link', { name: 'Link your computer' })).toBeVisible()
  await page.getByLabel('Filter documentation pages').fill('zzz')
  await expect(nav).toContainText('No page matches')
  // Wide code scrolls inside its box; the article never runs off the screen.
  const right = await page.locator('.docs-article').evaluate((el) => el.getBoundingClientRect().right)
  expect(right).toBeLessThanOrEqual(page.viewportSize()!.width)
})
test('docs: the sidebar shows the page you are on, and wide tables stay inside the page', async ({
  page,
}) => {
  await openDoc(page, '/troubleshooting')
  const nav = page.getByRole('navigation', { name: 'Documentation' })
  const current = nav.getByRole('link', { name: 'Troubleshooting' })
  const menu = page.getByRole('button', { name: /Docs menu/ })
  // On a desktop the sidebar scrolls on its own, so the last page must be scrolled into view.
  if (!(await menu.isVisible())) await expect(current).toBeInViewport()
  await expect(page.locator('#docs-nav a[aria-current="page"]')).toHaveText('Troubleshooting')
  await openDoc(page, '/cli')
  const width = page.viewportSize()!.width
  const right = await page.locator('.docs-article').evaluate((el) => el.getBoundingClientRect().right)
  expect(right).toBeLessThanOrEqual(width)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
})
test('docs: a browser that blocks site data still gets the page and its code tabs', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  await page.addInitScript(() =>
    Object.defineProperty(window, 'localStorage', {
      get() {
        throw new DOMException('denied', 'SecurityError')
      },
    }),
  )
  await openDoc(page, '/quickstart')
  await page.waitForFunction(() => document.readyState === 'complete')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Quickstart')
  const python = page.getByRole('tab', { name: 'Python' }).first()
  await expect(page.getByRole('tab', { name: 'curl' }).first()).toBeVisible()
  await python.click()
  await expect(python).toHaveAttribute('aria-selected', 'true')
  expect(errors).toEqual([])
})
test('docs: code tabs remember the choice across the page, and old links still land', async ({ page }) => {
  await openDoc(page, '/quickstart')
  await page.getByRole('tab', { name: 'Python' }).first().click()
  await expect(page.getByRole('tabpanel', { name: 'Python' }).first()).toContainText(
    'from openai import OpenAI',
  )
  await page.reload()
  await expect(page.getByRole('tab', { name: 'Python' }).first()).toHaveAttribute('aria-selected', 'true')
  // Groups without that choice keep their own first tab.
  await expect(page.getByRole('tab', { name: 'macOS / Linux' }).first()).toHaveAttribute(
    'aria-selected',
    'true',
  )
  await openDoc(page, '/#n8n')
  await expect(page).toHaveURL(docs('/integrations/n8n'))
  await openDoc(page, '/integrations#local')
  await expect(page).toHaveURL(docs('/providers/local-models'))
})
test('docs: the overview diagram lines up, and every line meets a card', async ({ page }) => {
  await openDoc(page, '/')
  const figure = page.locator('figure.arch')
  const layout = await figure.evaluate((f) => {
    const mid = (e: Element) => {
      const r = e.getBoundingClientRect()
      return Math.round(r.top + r.height / 2)
    }
    const cards = (i: number) => [...f.querySelectorAll('.dg-col')[i].querySelectorAll('li')].map(mid)
    const stubs = (side: string) => [...f.querySelectorAll(`.dg-wire.${side} i`)].map(mid)
    return {
      wide: getComputedStyle(f.querySelector('.dg-wire i')!).display !== 'none',
      heads: [...f.querySelectorAll('.overline')]
        .filter((e) => getComputedStyle(e).display !== 'none')
        .map((e) => Math.round(e.getBoundingClientRect().top)),
      // Each card's text stays on its lines and inside the card, and each card stays inside its column.
      spill: [...f.querySelectorAll('.dg-col li, .dg-features li')]
        .filter((e) => {
          const r = e.getBoundingClientRect()
          const col = e.closest('.dg-col')?.getBoundingClientRect()
          return (
            e.scrollWidth > e.clientWidth + 1 ||
            [...e.querySelectorAll('small')].some((s) => s.getClientRects().length > 1) ||
            (col !== undefined && (r.left < col.left - 1 || r.right > col.right + 1))
          )
        })
        .map((e) => e.textContent),
      models: cards(0),
      apps: cards(1),
      into: stubs('in'),
      out: stubs('out'),
    }
  })
  expect(layout.spill).toEqual([])
  if (layout.wide) {
    // The three headings share a row, and each stub meets the middle of its card.
    expect(new Set(layout.heads).size).toBe(1)
    expect(layout.into).toEqual(layout.models)
    expect(layout.out).toEqual(layout.apps)
  }
})
test('docs: the integrations gallery filters by category, and a guide lists its neighbours', async ({
  page,
}) => {
  await openDoc(page, '/integrations')
  const tiles = page.locator('.tile')
  const all = await tiles.count()
  expect(all).toBeGreaterThan(20)
  await page.getByRole('button', { name: 'Chat apps' }).click()
  await expect(page.getByRole('button', { name: 'Chat apps' })).toHaveAttribute('aria-pressed', 'true')
  await expect(tiles).toHaveCount(3)
  await page.getByRole('button', { name: 'All' }).click()
  await expect(tiles).toHaveCount(all)
  await page.getByRole('link', { name: /^Zed/ }).click()
  await expect(page).toHaveURL(docs('/integrations/zed'))
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Zed')
  await expect(page.locator('.crumbs')).toContainText('Integrations/Coding tools')
  const menu = page.getByRole('button', { name: /Docs menu/ })
  if (await menu.isVisible()) await menu.click()
  const nav = page.getByRole('navigation', { name: 'Documentation' })
  await expect(nav.getByRole('link', { name: 'Zed' })).toHaveAttribute('aria-current', 'page')
  await expect(nav.getByRole('link', { name: 'n8n' })).toBeVisible()
})
test('docs: screenshots load and their tabs switch pages', async ({ page }) => {
  await openDoc(page, '/dashboard')
  const figure = page.locator('figure.shot')
  const shot = figure.locator('img')
  await shot.scrollIntoViewIfNeeded()
  await expect(shot).toHaveAttribute('src', '/docs/images/dashboard-get-started.webp')
  await page.getByRole('tab', { name: 'Logs' }).click()
  await expect(page.getByRole('tab', { name: 'Logs' })).toHaveAttribute('aria-selected', 'true')
  await expect(shot).toHaveAttribute('src', '/docs/images/dashboard-logs.webp')
  await expect(figure.locator('figcaption')).toContainText('Logs lists each request')
  await expect.poll(() => shot.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(2880)
  await openDoc(page, '/troubleshooting')
  await expect(page.locator('.rp > li')).toHaveCount(8)
})
test('the theme follows the system until you pick one, and the pick outlasts a reload', async ({ page }) => {
  const theme = () => page.evaluate(() => document.documentElement.dataset.theme)
  const picked = async () => (await page.context().cookies()).find((c) => c.name === 'subsrelay_theme')?.value
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto('/')
  // The theme script runs first in <head>, inline, so the page never paints in the wrong theme.
  expect(await page.evaluate(() => document.head.firstElementChild?.outerHTML.slice(0, 8))).toBe('<script>')
  expect(await theme()).toBe('dark')
  const toggle = page.getByRole('button', { name: 'Dark theme' })
  await expect(toggle).toHaveAttribute('aria-pressed', 'true')
  const background = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor)
  const darkBackground = await background()
  // The browser bar's colour follows the theme in use, not only the system setting.
  const bars = () =>
    page.evaluate(() =>
      [...document.querySelectorAll('meta[name="theme-color"]')].map((m) => m.getAttribute('content')),
    )
  const paper = () =>
    page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--paper').trim())
  const darkPaper = await paper()
  expect(await bars()).toEqual([darkPaper, darkPaper])
  await toggle.click()
  expect(await theme()).toBe('light')
  expect(await background()).not.toBe(darkBackground)
  const lightPaper = await paper()
  expect(lightPaper).not.toBe(darkPaper)
  expect(await bars()).toEqual([lightPaper, lightPaper])
  await expect(toggle).toHaveAttribute('aria-pressed', 'false')
  expect(await picked()).toBe('light')
  // The pick holds over a reload, on other pages, and when the system setting changes.
  await page.goto('/pricing')
  expect(await theme()).toBe('light')
  await page.emulateMedia({ colorScheme: 'light' })
  await page.emulateMedia({ colorScheme: 'dark' })
  expect(await theme()).toBe('light')
  // Picking the system's own theme forgets the pick, so the page follows the system again.
  await toggle.click()
  expect(await theme()).toBe('dark')
  expect(await picked()).toBeUndefined()
  await page.emulateMedia({ colorScheme: 'light' })
  await expect.poll(theme).toBe('light')
  await expect(toggle).toHaveAttribute('aria-pressed', 'false')
  // The docs have the same switch.
  await openDoc(page, '/quickstart')
  await expect(page.getByRole('button', { name: 'Dark theme' })).toHaveAttribute('aria-pressed', 'false')
})
test('the portal’s sign-in screens and its header have the theme switch too', async ({ page }) => {
  const theme = () => page.evaluate(() => document.documentElement.dataset.theme)
  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto('/sign-in')
  const toggle = page.getByRole('button', { name: 'Dark theme' })
  await expect(toggle).toBeInViewport()
  await toggle.click()
  expect(await theme()).toBe('dark')
  await page.getByText('Explore demo').click()
  await expect(page.getByRole('heading', { name: 'Machines' })).toBeVisible()
  await expect(toggle).toHaveAttribute('aria-pressed', 'true')
  await toggle.click()
  expect(await theme()).toBe('light')
  // The header still fits a phone with the switch in it.
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBeTruthy()
  await expect(page.getByRole('button', { name: 'Sign out' })).toBeInViewport({ ratio: 1 })
})
test('a prerendered page shows the current year after it hydrates, and its theme script may run', async ({
  page,
}) => {
  // The dev server renders pages from scratch, so serve the built home page and its bundles, as the
  // Worker does, with the Worker's script policy: it allows the inline theme script only by its hash.
  // `npm run build` runs before this in CI.
  const dist = fileURLToPath(new URL('../dist/', import.meta.url))
  expect(existsSync(dist + 'index.html'), 'run npm run build first').toBeTruthy()
  await page.route(
    (url) => url.pathname === '/' || url.pathname.startsWith('/assets/'),
    (route) => {
      const path = new URL(route.request().url()).pathname
      return route.fulfill({
        path: dist + (path === '/' ? 'index.html' : path.slice(1)),
        headers: { 'Content-Security-Policy': `script-src 'self' ${themeScriptHash}` },
      })
    },
  )
  await page.emulateMedia({ colorScheme: 'dark' })
  const errors: string[] = []
  page.on('console', (msg) => {
    if (msg.type() === 'error' && /hydrat|Minified React error/i.test(msg.text())) errors.push(msg.text())
  })
  await page.clock.setFixedTime(new Date('2031-01-02T12:00:00'))
  await page.goto('/')
  await expect(page.locator('footer .copyright')).toHaveText('© 2031 SubsRelay')
  expect(errors).toEqual([])
  // If the build changed the inline script's text, the policy would block it: no theme, no switch.
  expect(await page.evaluate(() => document.documentElement.dataset.theme)).toBe('dark')
  expect(await page.evaluate(() => typeof window.subsrelayTheme?.pick)).toBe('function')
})
test('docs: only the docs host loads the docs bundle, and a prerendered docs page hydrates', async ({
  page,
}) => {
  // Serve the built pages and bundles, as the Worker does. `npm run build` runs before this in CI.
  const dist = fileURLToPath(new URL('../dist/', import.meta.url))
  expect(existsSync(dist + 'docs/quickstart.html'), 'run npm run build first').toBeTruthy()
  const built: Record<string, string> = {
    '127.0.0.1/': 'index.html',
    'docs.localhost/quickstart': 'docs/quickstart.html',
  }
  await page.route(
    (url) => url.pathname.startsWith('/assets/') || Object.hasOwn(built, url.hostname + url.pathname),
    (route) => {
      const url = new URL(route.request().url())
      return route.fulfill({ path: dist + (built[url.hostname + url.pathname] ?? url.pathname.slice(1)) })
    },
  )
  const docsBundle: string[] = []
  page.on('request', (r) => {
    if (/\/assets\/DocsSite-/.test(r.url())) docsBundle.push(new URL(r.url()).hostname)
  })
  const errors: string[] = []
  page.on('console', (msg) => {
    if (msg.type() === 'error' && /hydrat|Minified React error/i.test(msg.text())) errors.push(msg.text())
  })
  // The footer shows the browser's year only once React has taken over the prerendered page.
  await page.clock.setFixedTime(new Date('2031-01-02T12:00:00'))
  await page.goto('/')
  await expect(page.locator('footer .copyright')).toHaveText('© 2031 SubsRelay')
  await page.goto(docs('/quickstart'))
  await expect(page.locator('footer .copyright')).toHaveText('© 2031 SubsRelay')
  expect(docsBundle).toEqual(['docs.localhost'])
  const python = page.getByRole('tab', { name: 'Python' }).first()
  await python.click()
  await expect(python).toHaveAttribute('aria-selected', 'true')
  expect(errors).toEqual([])
})
test('portal links that cannot work say so, and every screen names itself', async ({ page }) => {
  await page.goto('/reset?error=INVALID_TOKEN')
  await expect(page.getByRole('heading', { name: 'This reset link has expired' })).toBeVisible()
  await expect(page.getByRole('link', { name: /Request a new link/ })).toHaveAttribute('href', '/forgot')
  await expect(page.locator('input[type=password]')).toHaveCount(0)
  // A used or expired link says so, without a Try again that cannot work.
  await page.goto('/recover#used')
  await expect(page.getByRole('heading', { name: 'This security link can’t be used' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Try again' })).toHaveCount(0)
  await expect(page.getByRole('link', { name: 'Reset your password' })).toHaveAttribute('href', '/forgot')
  await expect(page).toHaveURL(/\/recover$/)
  await page.goto('/recover')
  await expect(page.getByRole('heading', { name: 'This security link is incomplete' })).toBeVisible()
  // Switching between the two forms switches the address too, so a reload shows the same form.
  await page.goto('/sign-in')
  await expect(page).toHaveTitle('Welcome back · SubsRelay')
  await page.getByRole('button', { name: 'Create account' }).click()
  await expect(page).toHaveURL(/\/sign-up$/)
  await expect(page).toHaveTitle('Create your account · SubsRelay')
  await page.getByText('Explore demo').click()
  await expect(page).toHaveTitle('Machines · SubsRelay')
  await expect(page.getByText('macOS (Apple silicon)')).toBeVisible()
  // On a phone every portal tab is whole, and the documentation link is still there.
  for (const tab of await page.getByRole('navigation', { name: 'Portal' }).getByRole('link').all())
    await expect(tab).toBeInViewport({ ratio: 1 })
  await expect(page.getByRole('link', { name: 'Documentation' })).toBeVisible()
})
test('approval, Cloud move and MFA challenge', async ({ page }) => {
  await page.goto('/sign-in')
  await page.getByText('Explore demo').click()
  await expect(page.getByRole('heading', { name: 'Machines' })).toBeVisible()
  await page.getByText('Link machine', { exact: true }).click()
  await page.getByText('Simulate a device request').click()
  await page.getByRole('button', { name: 'Link this machine' }).click()
  await page.getByText('View machines').click()
  // Linking is not a check-in: the new machine waits for SubsRelay to start there.
  await expect(page.getByText('Waiting for SubsRelay to start')).toHaveCount(1)
  await expect(page.getByText(/Shows Online once SubsRelay runs there/)).toBeVisible()
  // The machine just linked cannot take the Cloud address for an hour.
  await expect(page.getByText(/Cloud can move here after/)).toHaveCount(1)
  await page.getByText('Move Cloud here').first().click()
  await page.getByRole('button', { name: 'Move Cloud address' }).click()
  await expect(page.getByText(/Moving the Cloud address to Home server/)).toBeVisible()
  await page.getByRole('link', { name: 'Security' }).click()
  await page.getByText('Set up MFA').click()
  // The setup key comes as a QR code and an app link, with the key itself one click away.
  await expect(page.getByRole('img', { name: /QR code that adds SubsRelay/ })).toBeVisible()
  await expect(page.getByRole('link', { name: /Open it in your authenticator app/ })).toHaveAttribute(
    'href',
    /^otpauth:\/\/totp\/SubsRelay:[^?]+\?secret=DEMODEMODEMODEMODEMODEMODEMODEMO&issuer=SubsRelay/,
  )
  await expect(page.getByText('DEMO DEMO DEMO')).toBeHidden()
  await page.getByText('Can’t scan the code?').click()
  await expect(page.getByText('DEMO DEMO DEMO DEMO DEMO DEMO DEMO DEMO')).toBeVisible()
  await page.locator('[name=code]').fill('123456')
  await page.getByText('Verify and enable').click()
  await expect(page.locator('.badge', { hasText: /^On$/ })).toBeVisible()
  await page.goto('/device?ticket=demo')
  await page.locator('[name=code]').fill('999999')
  await page.getByRole('button', { name: 'Link this machine' }).click()
  await expect(page.getByRole('alert')).toBeVisible()
})
test('the admin page needs an authenticator, then lists accounts and the waitlist', async ({ page }) => {
  await page.goto('/sign-in')
  await page.getByText('Explore demo').click()
  await page.getByRole('link', { name: 'Admin' }).click()
  await expect(page).toHaveURL(/\/admin$/)
  await expect(page.getByRole('alert')).toContainText('authenticator')
  await page.getByRole('link', { name: 'Security' }).click()
  await page.getByText('Set up MFA').click()
  await page.locator('[name=code]').fill('123456')
  await page.getByText('Verify and enable').click()
  await expect(page.locator('.badge', { hasText: /^On$/ })).toBeVisible()
  await page.getByRole('link', { name: 'Admin' }).click()
  await expect(page.locator('.stat')).toHaveCount(5)
  await expect(page.locator('.stat').first()).toContainText('Accounts')
  const rows = page.locator('.table-wrap tbody tr')
  await expect(rows).toHaveCount(5)
  await expect(rows.first()).toContainText('Unverified')
  await expect(page.locator('tr', { hasText: 'lee-2210' })).toContainText('Active')
  await expect(page.locator('tr', { hasText: 'lee-2210' })).toContainText('GitHub')
  await page.getByRole('searchbox').fill('kai')
  await expect(rows).toHaveCount(1)
  await expect(rows.first()).toContainText('Quiet')
  await page.getByRole('searchbox').fill('')
  await page.getByRole('tab', { name: 'Waitlist' }).click()
  await expect(rows).toHaveCount(3)
  await expect(rows.first()).toContainText('mia@example.com')
  // The page fits a phone: only the table scrolls sideways.
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBeTruthy()
})
test('an account that is not an admin has no admin page', async ({ page }) => {
  await page.goto('/sign-in')
  await page.getByText('Explore demo').click()
  await expect(page.getByRole('heading', { name: 'Machines' })).toBeVisible()
  await page.evaluate(() => {
    const key = 'subsrelay.preview.v2'
    const state = JSON.parse(localStorage.getItem(key)!)
    state.account.admin = false
    localStorage.setItem(key, JSON.stringify(state))
  })
  await page.goto('/machines')
  await expect(page.getByRole('heading', { name: 'Machines' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Admin' })).toHaveCount(0)
  await page.goto('/admin')
  await expect(page.getByRole('heading', { name: 'Page not available' })).toBeVisible()
})
test('portal pages switch without reloading, and the site knows you are signed in', async ({ page }) => {
  await page.goto('/sign-in')
  await page.getByText('Explore demo').click()
  await expect(page.getByRole('heading', { name: 'Machines' })).toBeVisible()
  // The hint lasts no longer than the 7-day session it stands for.
  const [hint] = (await page.context().cookies()).filter((c) => c.name === 'subsrelay_account')
  expect(hint.expires).toBeLessThanOrEqual(Date.now() / 1000 + 7 * 86400 + 60)
  await page.evaluate(() => ((window as unknown as { kept: boolean }).kept = true))
  await page.getByRole('link', { name: 'Cloud', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Cloud', exact: true })).toBeVisible()
  await expect(page).toHaveURL(/\/cloud$/)
  expect(await page.evaluate(() => (window as unknown as { kept?: boolean }).kept)).toBe(true)
  await page.goBack()
  await expect(page.getByRole('heading', { name: 'Machines' })).toBeVisible()
  await page.goto('/pricing')
  await expect(page.locator('.account-links')).toContainText('Open portal')
  await expect(page.locator('.plans')).toContainText('Your plan')
  await expect(page.locator('footer')).toContainText('Your portal')
  await page.goto('/machines')
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/\/sign-in/)
  await page.goto('/')
  await expect(page.locator('.account-links')).toContainText('Sign in')
})
test('the installer says when downloads are not published yet', async ({ page }) => {
  await page.route('**/download/latest', (route) => route.fulfill({ status: 503, body: 'not yet' }))
  await openDoc(page, '/install')
  await expect(page.locator('.console')).toContainText('not published yet')
  await page.unroute('**/download/latest')
  await page.route('**/download/latest', (route) => route.fulfill({ status: 200, body: 'v1.0.0\n' }))
  await page.reload()
  await expect(page.locator('.console .codeblock').first()).toBeVisible()
  await expect(page.locator('.console')).not.toContainText('not published yet')
})
