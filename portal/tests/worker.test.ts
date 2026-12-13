import { test } from 'node:test'
import { readFile } from 'node:fs/promises'
import assert from 'node:assert/strict'
import Stripe from 'stripe'
import type { Sql } from 'postgres'
import worker from '../server/index'
import { subscriptionPlan, webhook } from '../server/billing'
import { deliver, template } from '../server/mail'
import { cloudDomain, type Env } from '../server/core'
import { nameError, suffix } from '../src/shared'

const env = {
  SITE_ORIGIN: 'https://subsrelay.com',
  PORTAL_ORIGIN: 'https://portal.subsrelay.com',
  CLOUD_DOMAIN: 'relay.example',
  STRIPE_LOCAL_PRICE: 'price_local',
  STRIPE_BUSINESS_PRICE: 'price_business',
  STRIPE_CLOUD_PRICE: 'price_cloud',
  STRIPE_SECRET_KEY: 'sk_test_dummy',
  STRIPE_WEBHOOK_SECRET: 'whsec_localtest',
  ASSETS: { fetch: async (req: Request) => new Response(new URL(req.url).pathname) },
} as Env
const get = (url: string) => worker.fetch(new Request(url), env)
test('host routing isolates portal paths, API and relay domain', async () => {
  assert.equal(await (await get(env.SITE_ORIGIN + '/pricing')).text(), '/pricing.html')
  assert.equal(
    (await get(env.SITE_ORIGIN + '/sign-up?plan=local')).headers.get('location'),
    env.PORTAL_ORIGIN + '/sign-up?plan=local',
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
test('username policy protects DNS labels and official names', () => {
  for (const name of ['abc', 'ali-123', 'z'.repeat(16), 'a-b']) assert.equal(nameError(name), '')
  for (const name of ['xy', 'Uppers', 'subsrelay', 'su-p-port', 'security1', 'admin', '-bad', 'a'.repeat(17)])
    assert.ok(nameError(name))
  for (let i = 0; i < 100; i++) assert.match(suffix(), /^\d{4}$/)
})
test('transactional HTML escapes names and keeps all security links on the portal', () => {
  for (const kind of ['welcome', 'linked', 'moved'] as const) {
    const url = env.PORTAL_ORIGIN + '/recover#opaque'
    const mail = template(kind, url, '<a href="bad">')
    assert.ok(mail.html.includes(url) && mail.text.includes(url))
    assert.match(mail.text, /This wasn’t me/)
    assert.ok(!mail.html.includes('href="bad"') && !mail.text.includes(env.CLOUD_DOMAIN))
  }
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
