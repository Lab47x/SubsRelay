import { test } from 'node:test'
import assert from 'node:assert/strict'
import Stripe from 'stripe'
import type { Sql } from 'postgres'
import worker from '../server/index'
import { subscriptionPlan, webhook } from '../server/billing'
import { template } from '../server/mail'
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
  for (const kind of ['welcome', 'linked', 'moving', 'moved'] as const) {
    const url = env.PORTAL_ORIGIN + '/recover#opaque'
    const mail = template(kind, url, '<a href="bad">')
    assert.ok(mail.html.includes(url) && mail.text.includes(url))
    assert.match(mail.text, /This wasn’t me/)
    assert.ok(!mail.html.includes('href="bad"') && !mail.text.includes(env.CLOUD_DOMAIN))
  }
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
