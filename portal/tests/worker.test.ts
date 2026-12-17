import { test } from 'node:test'
import { createHash } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import assert from 'node:assert/strict'
import Stripe from 'stripe'
import type { Sql } from 'postgres'
import worker from '../server/index'
import { subscriptionPlan, webhook } from '../server/billing'
import { deliver, template, waitlistMail, welcomeMail } from '../server/mail'
import { cloudDomain, type Env } from '../server/core'
import { socialProviders } from '../server/auth'
import { nameError, suffix } from '../src/shared'
import { otpauthUri, qrPath } from '../src/Qr'
import { encode } from 'uqr'

const env = {
  SITE_ORIGIN: 'https://subsrelay.com',
  PORTAL_ORIGIN: 'https://portal.subsrelay.com',
  DOCS_ORIGIN: 'https://docs.subsrelay.com',
  CLOUD_DOMAIN: 'relay.example',
  STRIPE_BUSINESS_PRICE: 'price_business',
  STRIPE_CLOUD_PRICE: 'price_cloud',
  STRIPE_SECRET_KEY: 'sk_test_dummy',
  STRIPE_WEBHOOK_SECRET: 'whsec_localtest',
  ASSETS: { fetch: async (req: Request) => new Response(new URL(req.url).pathname) },
} as Env
const get = (url: string) => worker.fetch(new Request(url), env)
test('host routing isolates portal paths, API and relay domain', async () => {
  assert.equal(await (await get(env.SITE_ORIGIN + '/pricing')).text(), '/pricing.html')
  // The docs host's home is docs.html and its pages are files in a docs/ folder beside it; a trailing
  // slash is the same page, and a page can have pages below it (/providers and /providers/codex).
  const docs = (path: string) => get(env.DOCS_ORIGIN + path)
  assert.equal(await (await docs('/')).text(), '/docs.html')
  assert.equal(await (await docs('/quickstart/')).text(), '/docs/quickstart.html')
  assert.equal(await (await docs('/install')).text(), '/docs/install.html')
  assert.equal(await (await docs('/providers')).text(), '/docs/providers.html')
  assert.equal(await (await docs('/providers/codex')).text(), '/docs/providers/codex.html')
  assert.equal(await (await docs('/integrations/n8n')).text(), '/docs/integrations/n8n.html')
  // The API reference lives at /api, beside the API's own /api/ paths, which stay closed here.
  assert.equal(await (await docs('/api')).text(), '/docs/api.html')
  assert.equal(await (await docs('/api/')).text(), '/docs/api.html')
  assert.equal((await docs('/api/session')).status, 403)
  const missingDoc = await docs('/no-such-page')
  assert.equal(missingDoc.status, 404)
  assert.equal(await missingDoc.text(), '/404.html')
  // The docs host has its own sitemap, and sends the site's and portal's pages to their hosts.
  assert.equal(await (await docs('/sitemap.xml')).text(), '/docs-sitemap.xml')
  assert.match(
    await (await docs('/robots.txt')).text(),
    /Sitemap: https:\/\/docs\.subsrelay\.com\/sitemap\.xml/,
  )
  assert.equal((await docs('/pricing?x=1')).headers.get('location'), env.SITE_ORIGIN + '/pricing?x=1')
  assert.equal((await docs('/sign-in')).headers.get('location'), env.PORTAL_ORIGIN + '/sign-in')
  // The site's old docs addresses, and /install from the welcome email, move there for good.
  for (const [from, to] of [
    ['/docs', '/'],
    ['/docs/', '/'],
    ['/docs/quickstart?ref=1', '/quickstart?ref=1'],
    ['/docs/providers/codex', '/providers/codex'],
    ['/docs/api', '/api'],
    ['/install', '/install'],
  ]) {
    const moved = await get(env.SITE_ORIGIN + from)
    assert.equal(moved.status, 301, from)
    assert.equal(moved.headers.get('location'), env.DOCS_ORIGIN + to, from)
  }
  assert.equal(
    (await get(env.PORTAL_ORIGIN + '/docs/keys')).headers.get('location'),
    env.DOCS_ORIGIN + '/keys',
  )
  // Without its own host, a docs page is not a site page.
  assert.equal((await get(env.SITE_ORIGIN + '/quickstart')).status, 404)
  assert.equal(
    (await get(env.SITE_ORIGIN + '/sign-up?plan=cloud')).headers.get('location'),
    env.PORTAL_ORIGIN + '/sign-up?plan=cloud',
  )
  const portal = await get(env.PORTAL_ORIGIN + '/machines')
  assert.equal(await portal.text(), '/app.html')
  assert.match(portal.headers.get('cache-control')!, /no-store/)
  assert.equal((await get(env.SITE_ORIGIN + '/api/session')).status, 403)
  assert.equal((await get('https://abu-4821.relay.example/')).status, 421)
  assert.throws(() => cloudDomain({ ...env, CLOUD_DOMAIN: 'relay.subsrelay.com' }))
  const attack = await worker.fetch(
    new Request(env.PORTAL_ORIGIN + '/api/remove', {
      method: 'POST',
      headers: { origin: 'https://relay.example', 'content-type': 'application/json' },
      body: '{}',
    }),
    env,
  )
  assert.equal(attack.status, 403)
})
test('www redirects to the site, redirects keep the query, and the site has its own 404 page', async () => {
  const www = await get('https://www.subsrelay.com/pricing?plan=free')
  assert.equal(www.status, 301)
  assert.equal(www.headers.get('location'), env.SITE_ORIGIN + '/pricing?plan=free')
  assert.equal(
    (await get(env.PORTAL_ORIGIN + '/pricing?plan=cloud')).headers.get('location'),
    env.SITE_ORIGIN + '/pricing?plan=cloud',
  )
  assert.equal(
    (await get(env.PORTAL_ORIGIN + '/?plan=cloud')).headers.get('location'),
    '/machines?plan=cloud',
  )
  const page = await get(env.SITE_ORIGIN + '/pricing')
  assert.match(page.headers.get('strict-transport-security')!, /max-age=31536000/)
  const missing = await get(env.SITE_ORIGIN + '/no-such-page')
  assert.equal(missing.status, 404)
  assert.equal(await missing.text(), '/404.html')
  // The docs' screenshots are files, not docs pages.
  const shot = await get(env.SITE_ORIGIN + '/docs/images/dashboard-keys.webp')
  assert.equal(shot.status, 200)
  assert.equal(await shot.text(), '/docs/images/dashboard-keys.webp')
  // /download itself is not a file, so it gets the same page, not a bare "Not found."
  assert.equal(await (await get(env.SITE_ORIGIN + '/download')).text(), '/404.html')
})
test('every host’s pages may run the inline theme script, and no other inline script', async () => {
  const script = await readFile(new URL('../../brand/theme.js', import.meta.url), 'utf8')
  const hash = `'sha256-${createHash('sha256').update(script).digest('base64')}'`
  for (const url of [
    env.SITE_ORIGIN + '/',
    env.DOCS_ORIGIN + '/quickstart',
    env.PORTAL_ORIGIN + '/sign-in',
  ]) {
    const policy = (await get(url)).headers.get('Content-Security-Policy') ?? ''
    assert.match(policy, /(^|; )script-src 'self' 'sha256-[\w+/=]+';/, url)
    assert.ok(policy.includes(`script-src 'self' ${hash};`), 'brand/theme.js changed: update themeScriptHash')
  }
})
test('built files are cached for good on both hosts; portal pages are never cached', async () => {
  for (const origin of [env.SITE_ORIGIN, env.PORTAL_ORIGIN])
    assert.equal(
      (await get(origin + '/assets/index-abc123.js')).headers.get('cache-control'),
      'public, max-age=31536000, immutable',
    )
  for (const path of [
    '/favicon.ico',
    '/apple-touch-icon.png',
    '/brand/social.png',
    '/docs/images/dashboard-keys.webp',
  ]) {
    const icon = await get(env.PORTAL_ORIGIN + path)
    assert.equal(await icon.text(), path)
    assert.doesNotMatch(icon.headers.get('cache-control') ?? '', /no-store/)
  }
  assert.equal((await get(env.PORTAL_ORIGIN + '/sign-in')).headers.get('cache-control'), 'private, no-store')
})
test('only social sign-ins with both a client ID and secret are offered', () => {
  assert.deepEqual(socialProviders(env), [])
  assert.deepEqual(socialProviders({ ...env, GITHUB_CLIENT_ID: 'id' }), [])
  assert.deepEqual(socialProviders({ ...env, GITHUB_CLIENT_ID: 'id', GITHUB_CLIENT_SECRET: 's' }), ['github'])
  assert.deepEqual(
    socialProviders({
      ...env,
      GOOGLE_CLIENT_ID: 'g',
      GOOGLE_CLIENT_SECRET: 's',
      GITHUB_CLIENT_ID: 'id',
      GITHUB_CLIENT_SECRET: 's',
    }),
    ['google', 'github'],
  )
})
test('username policy protects DNS labels and official names', () => {
  for (const name of ['abc', 'ali-123', 'z'.repeat(16), 'a-b']) assert.equal(nameError(name), '')
  for (const name of ['xy', 'Uppers', 'subsrelay', 'su-p-port', 'security1', 'admin', '-bad', 'a'.repeat(17)])
    assert.ok(nameError(name))
  for (let i = 0; i < 100; i++) assert.match(suffix(), /^\d{4}$/)
})
test('transactional HTML escapes names and keeps all security links on the portal', () => {
  const url = env.PORTAL_ORIGIN + '/recover#opaque'
  for (const mail of [
    template('linked', url, '<a href="bad">'),
    template('moved', url, '<a href="bad">'),
    welcomeMail(env, url, '<a href="bad">'),
  ]) {
    assert.ok(mail.html.includes('href="' + url + '"') && mail.text.includes('This wasn’t me: ' + url))
    assert.ok(!mail.html.includes('href="bad"') && !mail.text.includes(env.CLOUD_DOMAIN))
  }
  // Every subject names SubsRelay, like the sender.
  for (const kind of ['verify', 'reset', 'linked', 'moved'] as const)
    assert.match(template(kind, 'https://example.com').subject, /SubsRelay/)
  assert.match(welcomeMail(env, url).subject, /SubsRelay/)
})
test('the welcome email names the username, the setup steps and where to get help', () => {
  const url = env.PORTAL_ORIGIN + '/recover#opaque'
  const mail = welcomeMail(env, url, 'abu-4821')
  assert.match(mail.text, /your username is abu-4821\./)
  assert.doesNotMatch(welcomeMail(env, url).text, /username is/)
  // The three steps, in order, then the links people come back for.
  assert.match(
    mail.text,
    /1\. Install the SubsRelay app: .*\/install\n[^]*2\. Run agid[^]*: .*\/quickstart#connect\n[^]*3\. Finish in the dashboard: .*\/quickstart#dashboard\n/,
  )
  for (const link of [
    env.DOCS_ORIGIN + '/quickstart#install',
    env.DOCS_ORIGIN + '/integrations',
    env.DOCS_ORIGIN + '/troubleshooting',
    env.PORTAL_ORIGIN + '/machines',
    env.PORTAL_ORIGIN + '/cloud',
  ]) {
    assert.ok(mail.html.includes('href="' + link + '"'), link)
    assert.ok(mail.text.includes(link), link)
  }
  assert.match(mail.text, /personal, non-commercial/)
  assert.match(mail.text, /support@subsrelay\.com/)
  // The security link comes last, so it can't be mistaken for a setup step.
  assert.ok(mail.text.lastIndexOf('#') === mail.text.indexOf(url) + url.indexOf('#'))
})
test('the waitlist confirmation points at free ways to start and carries no security link', () => {
  const mail = waitlistMail(env)
  assert.match(mail.subject, /SubsRelay Cloud waitlist/)
  for (const url of [
    env.DOCS_ORIGIN + '/quickstart',
    env.DOCS_ORIGIN + '/install',
    env.DOCS_ORIGIN + '/providers',
    env.DOCS_ORIGIN + '/integrations',
    env.PORTAL_ORIGIN + '/sign-up',
  ]) {
    assert.ok(mail.html.includes('href="' + url + '"'), url)
    assert.ok(mail.text.includes(url), url)
  }
  assert.match(mail.text, /personal, non-commercial/)
  assert.match(mail.text, /support@subsrelay\.com/)
  assert.ok(!mail.html.includes('/recover') && !mail.text.includes('/recover'))
  // Apostrophes and other text are escaped once, not twice.
  assert.ok(mail.html.includes('You’re on the SubsRelay Cloud waitlist') && !mail.html.includes('&amp;amp;'))
})
test('email goes through Cloudflare only when Resend is unreachable or refuses to send', async (t) => {
  const sent: unknown[] = []
  const EMAIL = { send: async (message: unknown) => (sent.push(message), { messageId: 'cf' }) }
  const mail = { ...env, MAIL_FROM: 'SubsRelay <accounts@subsrelay.com>', RESEND_API_KEY: 're_test', EMAIL }
  const content = template('verify', env.PORTAL_ORIGIN + '/verify')
  const to = 'someone@example.com'
  let reply = async (): Promise<Response> => new Response('{}')
  t.mock.method(globalThis, 'fetch', () => reply())
  t.mock.method(console, 'warn', () => {})
  assert.equal(await deliver(mail, to, content), 'resend')
  assert.equal(sent.length, 0)
  // Refused or suspended key, unverified domain, quota or rate limit, outage, or no answer at all.
  for (const status of [401, 403, 429, 500, 503]) {
    reply = async () => new Response('{}', { status })
    assert.equal(await deliver(mail, to, content), 'cloudflare')
  }
  reply = async () => {
    throw new TypeError('fetch failed')
  }
  assert.equal(await deliver(mail, to, content), 'cloudflare')
  assert.equal(sent.length, 6)
  assert.deepEqual(sent[0], {
    from: { email: 'accounts@subsrelay.com', name: 'SubsRelay' },
    to,
    subject: content.subject,
    html: content.html,
    text: content.text,
  })
  // A bad request, or a send with the same key already under way, is not retried elsewhere.
  for (const status of [400, 409, 422]) {
    reply = async () => new Response('{}', { status })
    await assert.rejects(deliver(mail, to, content), new RegExp('Resend ' + status))
  }
  assert.equal(sent.length, 6)
  // Without the binding, an outage is an error that the caller or the mail queue retries.
  reply = async () => new Response('{}', { status: 503 })
  await assert.rejects(deliver({ ...mail, EMAIL: undefined }, to, content), /Resend 503/)
  assert.equal(await deliver({ ...mail, RESEND_API_KEY: '' }, to, content), 'cloudflare')
  await assert.rejects(
    deliver({ ...mail, RESEND_API_KEY: '', EMAIL: undefined }, to, content),
    /not configured/,
  )
})
test('the Cloudflare email binding may send only from the MAIL_FROM address', async () => {
  const jsonc = await readFile('wrangler.jsonc', 'utf8')
  const config = JSON.parse(jsonc.replace(/^\s*\/\/.*$/gm, '').replace(/,(\s*[}\]])/g, '$1'))
  const address = config.vars.MAIL_FROM.match(/<([^>]+)>/)[1]
  assert.deepEqual(config.send_email, [{ name: 'EMAIL', allowed_sender_addresses: [address] }])
})
test('Stripe price allowlist and beta gate are enforced at reconciliation', () => {
  const item = { items: { data: [{ price: { id: 'price_business' }, quantity: 6 }] } } as Stripe.Subscription
  assert.equal(subscriptionPlan(env, item, false), null)
  assert.deepEqual(subscriptionPlan(env, item, true), { plan: 'business', seats: 6 })
  item.items.data[0].price.id = 'other'
  assert.equal(subscriptionPlan(env, item, true), null)
})
test('webhook verifies the raw payload before trusting events', async () => {
  const stripe = new Stripe(env.STRIPE_SECRET_KEY)
  const payload = JSON.stringify({
    id: 'evt_test',
    type: 'customer.created',
    data: { object: { id: 'cus_1' } },
  })
  const signature = stripe.webhooks.generateTestHeaderString({ payload, secret: env.STRIPE_WEBHOOK_SECRET })
  await webhook({} as Sql, env, payload, signature)
  await assert.rejects(webhook({} as Sql, env, payload + ' ', signature), /signature/)
})
test('agid downloads come from the release bucket, with the latest tag resolved first', async () => {
  const files: Record<string, string> = {
    'install.sh': '#!/bin/sh\necho install\n',
    latest: 'v1.2.3\n',
    'releases/v1.2.3/agid_linux_amd64.tar.gz': 'archive',
    'releases/v1.2.3/checksums.txt': 'abc  agid_linux_amd64.tar.gz\n',
  }
  const DOWNLOADS = {
    get: async (key: string) => {
      if (!(key in files)) return null
      return {
        body: new Response(files[key]).body!,
        size: files[key].length,
        httpEtag: '"etag"',
        text: async () => files[key],
      }
    },
  }
  const site = (path: string, bucket: unknown = DOWNLOADS) =>
    worker.fetch(new Request(env.SITE_ORIGIN + path), { ...env, DOWNLOADS: bucket } as Env)

  const script = await site('/install.sh')
  assert.equal(script.status, 200)
  assert.match(script.headers.get('content-type')!, /^text\/plain/)
  assert.equal(await script.text(), files['install.sh'])
  assert.equal((await site('/install.ps1')).status, 503) // not uploaded yet
  assert.equal(await (await site('/download/latest')).text(), 'v1.2.3\n')
  const moved = await site('/download/latest/agid_linux_amd64.tar.gz')
  assert.equal(moved.status, 302)
  assert.equal(moved.headers.get('location'), '/download/v1.2.3/agid_linux_amd64.tar.gz')
  const archive = await site('/download/v1.2.3/agid_linux_amd64.tar.gz')
  assert.equal(archive.status, 200)
  assert.equal(archive.headers.get('content-type'), 'application/gzip')
  assert.match(archive.headers.get('cache-control')!, /immutable/)
  assert.match(archive.headers.get('content-disposition')!, /attachment/)
  assert.equal(await archive.text(), 'archive')
  assert.equal(
    await (await site('/download/v1.2.3/checksums.txt')).text(),
    files['releases/v1.2.3/checksums.txt'],
  )

  // Only release files by their exact names: no other keys in the bucket, no path tricks.
  for (const path of [
    '/download/v1.2.3/agid_linux_amd64.zip',
    '/download/v1.2.3/%2E%2E%2Flatest',
    '/download/latest/latest',
    '/download/v1.2/checksums.txt',
    '/download/v9.9.9/checksums.txt',
    '/download/releases/v1.2.3/checksums.txt',
  ])
    assert.equal((await site(path)).status, 404, path)
  // A well-formed release file that isn't there answers in plain text, for curl.
  assert.equal(await (await site('/download/v9.9.9/checksums.txt')).text(), 'Not found.\n')
  // The docs host serves them too, for the install page; the portal host does not.
  const docs = (path: string) =>
    worker.fetch(new Request(env.DOCS_ORIGIN + path), { ...env, DOWNLOADS } as Env)
  assert.equal(await (await docs('/download/latest')).text(), 'v1.2.3\n')
  assert.equal(await (await docs('/install.sh')).text(), files['install.sh'])
  // Without the bucket they say so.
  assert.equal((await get(env.PORTAL_ORIGIN + '/install.sh')).status, 302)
  assert.equal((await site('/install.sh', null)).status, 503)
  assert.equal((await site('/download/latest', null)).status, 503)
})

test('the authenticator QR code carries the setup key and draws every dark module once', () => {
  const uri = otpauthUri('JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP', 'abu+test@example.com')
  assert.equal(
    uri,
    'otpauth://totp/SubsRelay:abu%2Btest%40example.com?secret=JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP&issuer=SubsRelay&digits=6&period=30',
  )
  const { d, size } = qrPath(uri)
  const drawn = Array.from({ length: size }, () => Array<boolean>(size).fill(false))
  for (const [, x, y, run] of d.matchAll(/M(\d+) (\d+)h(\d+)v1h-\3z/g))
    for (let i = 0; i < Number(run); i++) {
      assert.equal(drawn[+y][+x + i], false, 'module drawn twice')
      drawn[+y][+x + i] = true
    }
  assert.deepEqual(drawn, encode(uri, { ecc: 'M', border: 4 }).data)
  // Scanners need four light modules on every side.
  for (let i = 0; i < size; i++)
    for (const j of [0, 1, 2, 3, size - 4, size - 3, size - 2, size - 1])
      assert.ok(!drawn[i][j] && !drawn[j][i], 'quiet zone')
})
