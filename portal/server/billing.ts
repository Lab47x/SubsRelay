import Stripe from 'stripe'
import { z } from 'zod'
import type { Sql } from 'postgres'
import { type Plan, hasCloud, cloudOpen } from '../src/shared'
import { reject, type Env, type Identity, type Profile, type DB } from './core'

function stripeClient(env: Env) {
  if (!env.STRIPE_SECRET_KEY) reject('Stripe is not configured.', 503)
  return new Stripe(env.STRIPE_SECRET_KEY, {
    httpClient: Stripe.createFetchHttpClient(),
    timeout: 10000,
    maxNetworkRetries: 1,
  })
}
function priceMap(env: Env) {
  return { local: env.STRIPE_LOCAL_PRICE, cloud: env.STRIPE_CLOUD_PRICE, business: env.STRIPE_BUSINESS_PRICE }
}
export function subscriptionPlan(env: Env, sub: Stripe.Subscription, invited: boolean) {
  const item = sub.items.data[0]
  const prices = priceMap(env)
  const plan = (Object.keys(prices) as (keyof typeof prices)[]).find(
    (k) => prices[k] && prices[k] === item?.price.id,
  )
  if (!plan || sub.items.data.length !== 1 || (hasCloud(plan) && !invited)) return null
  const seats = plan === 'business' ? item.quantity || 1 : 1
  if (seats < 1 || seats > 500) return null
  return { plan, seats }
}
// All billing mutations for a customer run under the profile row lock.
export async function billing(
  sql: DB,
  env: Env,
  id: Identity,
  p: Profile,
  input: Record<string, unknown>,
  manage: boolean,
) {
  const stripe = stripeClient(env)
  const back = env.PORTAL_ORIGIN + '/billing'
  const configuration = p.cloud_invited_at ? env.STRIPE_BETA_PORTAL_CONFIG : env.STRIPE_PORTAL_CONFIG
  const plan = manage ? null : z.enum(['free', 'local', 'cloud', 'business']).parse(input.plan)
  const seats = plan === 'business' ? z.number().int().min(1).max(500).parse(input.seats) : 1
  if (plan && hasCloud(plan) && !cloudOpen) reject('Cloud and Business are coming soon.', 403)
  if (plan && hasCloud(plan) && !p.cloud_invited_at) reject('Redeem your Cloud invitation first.', 403)
  if (plan === p.plan && p.seats === seats) reject('That is already your plan.', 409)
  if (!configuration) reject('Billing portal configuration is missing.', 503)
  let customer = p.stripe_customer
  if (!customer) {
    if (manage || plan === 'free') reject('No billing account is linked.', 409)
    customer = (
      await stripe.customers.create(
        { email: id.email, metadata: { account: id.id } },
        { idempotencyKey: 'customer-' + id.id },
      )
    ).id
    await sql`update profiles set stripe_customer=${customer} where user_id=${id.id}`
  }
  const portal = { customer, configuration, return_url: back }
  if (!plan) {
    const session = await stripe.billingPortal.sessions.create(portal)
    return { url: session.url }
  }
  const price = plan === 'free' ? null : priceMap(env)[plan]
  if (!price && plan !== 'free') reject('Price not configured.', 503)
  if (p.stripe_subscription) {
    // An existing subscription is changed in place, avoiding a second recurring charge.
    const sub = await stripe.subscriptions.retrieve(p.stripe_subscription)
    if (sub.customer !== customer) reject('Subscription ownership mismatch.', 409)
    const flow =
      plan === 'free'
        ? { type: 'subscription_cancel' as const, subscription_cancel: { subscription: sub.id } }
        : {
            type: 'subscription_update_confirm' as const,
            subscription_update_confirm: {
              subscription: sub.id,
              items: [{ id: sub.items.data[0].id, price: price!, quantity: seats }],
            },
          }
    const session = await stripe.billingPortal.sessions.create({ ...portal, flow_data: flow })
    return { url: session.url }
  }
  if (!price) reject('No subscription to cancel.', 409)
  const existing = await stripe.subscriptions.list({ customer, status: 'all', limit: 10 })
  if (existing.data.some((s) => !['canceled', 'incomplete_expired'].includes(s.status)))
    reject('Your subscription is syncing. Check billing again shortly.', 409)
  const open = await stripe.checkout.sessions.list({ customer, status: 'open', limit: 10 })
  for (const item of open.data) {
    if (item.mode !== 'subscription' || item.client_reference_id !== id.id) continue
    if (item.metadata?.price === price && item.metadata?.seats === String(seats) && item.url)
      return { url: item.url }
    await stripe.checkout.sessions.expire(item.id)
  }
  const session = await stripe.checkout.sessions.create({
    mode: 'subscription',
    customer,
    client_reference_id: id.id,
    success_url: back + '?checkout=success',
    cancel_url: back + '?checkout=cancel',
    line_items: [{ price, quantity: seats }],
    metadata: { price, seats: String(seats) },
    subscription_data: { metadata: { account: id.id } },
  })
  if (!session.url) reject('Stripe could not open Checkout.', 503)
  return { url: session.url }
}

const watched = new Set([
  'customer.subscription.created',
  'customer.subscription.updated',
  'customer.subscription.deleted',
  'customer.subscription.paused',
  'customer.subscription.resumed',
  'checkout.session.completed',
  'invoice.paid',
  'invoice.payment_failed',
])
export async function webhook(sql: Sql, env: Env, body: string, signature: string) {
  const stripe = stripeClient(env)
  if (!env.STRIPE_WEBHOOK_SECRET) reject('Webhook secret missing.', 503)
  let event: Stripe.Event
  try {
    event = await stripe.webhooks.constructEventAsync(
      body,
      signature,
      env.STRIPE_WEBHOOK_SECRET,
      undefined,
      Stripe.createSubtleCryptoProvider(),
    )
  } catch {
    reject('Invalid Stripe signature.')
  }
  if (!watched.has(event.type)) return
  const { customer } = event.data.object as { customer?: unknown }
  if (typeof customer !== 'string') return
  await sql.begin(async (tx) => {
    const saved =
      await tx`insert into processed_events(id) values(${event.id}) on conflict do nothing returning id`
    if (!saved.length) return
    const [p] = await tx<Profile[]>`select * from profiles where stripe_customer=${customer} for update`
    if (!p) return
    // Reconcile the latest Stripe state even when webhooks arrive out of order.
    const subs = (await stripe.subscriptions.list({ customer, status: 'all', limit: 100 })).data.filter(
      (s) => s.metadata.account === p.user_id && !['canceled', 'incomplete_expired'].includes(s.status),
    )
    const live = subs.find((s) => s.status === 'active' || s.status === 'trialing')
    const entitlement = live && subscriptionPlan(env, live, !!p.cloud_invited_at)
    if (live && !entitlement) reject('Unexpected subscription price or Cloud eligibility.', 409)
    const plan: Plan = entitlement?.plan || 'free'
    const sub = live || subs[0]
    await tx`update profiles set plan=${plan},seats=${entitlement?.seats || 1},
      stripe_subscription=${sub?.id || null},stripe_status=${sub?.status || 'canceled'}
      where user_id=${p.user_id}`
    if (!hasCloud(plan) || p.seats > (entitlement?.seats || 1))
      await tx`update commands set canceled_at=now()
      where user_id=${p.user_id} and id in (select id from pending_commands where kind in ('move','assign'))`
  })
}
