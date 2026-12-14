import Stripe from 'stripe'
import { plans, cloudOpen } from '../src/shared'

const key = process.env.STRIPE_SECRET_KEY
if (!key) throw Error('Set STRIPE_SECRET_KEY to your Stripe test key.')
if (!key.startsWith('sk_test_') && !process.argv.includes('--live'))
  throw Error('Use --live only after finalizing the plan amounts.')
// Free is the only plan until Cloud and Business open (cloudOpen in src/shared.ts), so there is
// nothing to sell before then.
if (!cloudOpen) throw Error('Nothing to sell yet: Stripe is set up when Cloud opens.')
const stripe = new Stripe(key)
const products = []
for (const id of ['cloud', 'business'] as const) {
  const plan = plans[id],
    slug = 'subsrelay_' + id
  const override = process.env['AMOUNT_' + id.toUpperCase() + '_CENTS']
  if (!key.startsWith('sk_test_') && !override) throw Error('Provide final amounts in cents for live mode.')
  const cents = override ? Number(override) : plan.price * 100
  if (!Number.isSafeInteger(cents) || cents < 1) throw Error('Invalid monthly price for ' + id)
  const existing = await stripe.products.retrieve(slug).catch((err) => {
    if (err.statusCode !== 404) throw err
  })
  const product =
    existing ||
    (await stripe.products.create({ id: slug, name: 'SubsRelay ' + plan.name, metadata: { plan: id } }))
  const lookup = slug + '_usd_monthly_' + cents
  const price =
    (await stripe.prices.list({ lookup_keys: [lookup], active: true })).data[0] ||
    (await stripe.prices.create({
      product: product.id,
      currency: 'usd',
      recurring: { interval: 'month' },
      unit_amount: cents,
      lookup_key: lookup,
    }))
  products.push({
    product: product.id,
    prices: [price.id],
    adjustable_quantity: id === 'business' ? { enabled: true, minimum: 1, maximum: 500 } : { enabled: false },
  })
  console.log('STRIPE_' + id.toUpperCase() + '_PRICE=' + price.id)
}
const configs = await stripe.billingPortal.configurations.list({ limit: 100 })
for (const beta of [false, true]) {
  const tag = beta ? 'invited' : 'standard'
  const params: Stripe.BillingPortal.ConfigurationCreateParams = {
    metadata: { subsrelay: tag },
    business_profile: { headline: 'Manage your SubsRelay subscription' },
    features: {
      invoice_history: { enabled: true },
      payment_method_update: { enabled: true },
      subscription_cancel: { enabled: true, mode: 'at_period_end' },
      subscription_update: beta
        ? {
            enabled: true,
            default_allowed_updates: ['price', 'quantity'],
            products,
            proration_behavior: 'create_prorations',
          }
        : { enabled: false },
    },
  }
  const old = configs.data.find((c) => c.metadata?.subsrelay === tag)
  const config = old
    ? await stripe.billingPortal.configurations.update(old.id, params)
    : await stripe.billingPortal.configurations.create(params)
  console.log('STRIPE_' + (beta ? 'BETA_' : '') + 'PORTAL_CONFIG=' + config.id)
}
if (process.argv.includes('--webhook')) {
  const url = (process.env.PORTAL_ORIGIN || 'https://portal.subsrelay.com') + '/api/stripe/webhook'
  const existing = (await stripe.webhookEndpoints.list({ limit: 100 })).data.find((w) => w.url === url)
  if (existing) console.log('Webhook already exists. Retain the current signing secret.')
  else {
    const hook = await stripe.webhookEndpoints.create({
      url,
      enabled_events: [
        'customer.subscription.created',
        'customer.subscription.updated',
        'customer.subscription.deleted',
        'customer.subscription.paused',
        'customer.subscription.resumed',
        'checkout.session.completed',
        'invoice.paid',
        'invoice.payment_failed',
      ],
    })
    console.log('Store this once in your secret manager. STRIPE_WEBHOOK_SECRET=' + hook.secret)
  }
}
