import { type Context, Hono } from 'hono'
import { HTTPException } from 'hono/http-exception'
import { bodyLimit } from 'hono/body-limit'
import { z } from 'zod'
import { auth, mfaAction, socialProviders, startMfa, verified } from './auth'
import { connect, limit, reject, themeScriptHash, type Env, type Identity } from './core'
import { createProfile, device, joinWaitlist, profile, redeemInvite, sessionState } from './accounts'
import { deliver, processMail, recover, sendNow, waitlistMail } from './mail'
import { billing, webhook } from './billing'
import { adminOverview } from './admin'
import { download } from './downloads'
import { isDoc } from '../src/docs/registry'
import { accountPaths, isPage, movedDoc, nameError } from '../src/shared'

const app = new Hono<{ Bindings: Env }>()

// Sends the account's new email once the response is on its way, so nobody waits for Resend. It
// has its own connection because the request's closes when the response is sent. Email that cannot
// go out now stays queued for the hourly run.
function sendSoon(c: Context<{ Bindings: Env }>, user: string, waitForGo = false) {
  const work = (async () => {
    const sql = connect(c.env)
    try {
      await sendNow(sql, c.env, user, { waitForGo })
    } catch {
      console.error('Sending new email failed. The hourly run will retry.')
    } finally {
      await sql.end({ timeout: 1 })
    }
  })()
  try {
    c.executionCtx.waitUntil(work)
  } catch {
    // Only Workers give an execution context; elsewhere the work just runs.
  }
}
// Sends a new waitlist address its confirmation once the response is on its way. It goes out once,
// with no retry: if it fails, the address is still on the waitlist.
function confirmSoon(c: Context<{ Bindings: Env }>, email: string) {
  const work = deliver(c.env, email, waitlistMail(c.env)).catch(() =>
    console.error('Sending a waitlist confirmation failed.'),
  )
  try {
    c.executionCtx.waitUntil(work)
  } catch {
    // Only Workers give an execution context; elsewhere the work just runs.
  }
}
const authPaths =
  /^\/auth\/(sign-in\/(email|social)|sign-up\/email|sign-out|request-password-reset|reset-password(\/[\w-]+)?|verify-email|callback\/(github|google))$/
const actions = [
  '/invite',
  '/device/approve',
  '/device/preview',
  '/move',
  '/remove',
  '/mfa/setup',
  '/mfa/enable',
  '/mfa/disable',
  '/mfa/challenge',
  '/billing/checkout',
  '/billing/manage',
  '/admin',
]

app.onError((error, c) => {
  if (error instanceof HTTPException) return c.json({ message: error.message }, error.status)
  if (error instanceof z.ZodError || error instanceof SyntaxError)
    return c.json({ message: 'Check your input and try again.' }, 400)
  // Avoid logging provider errors, raw requests, cookies or payment data.
  console.error('Request failed', error.name)
  return c.json({ message: 'Could not complete this request. Please try again.' }, 500)
})
// Files that are the same for everyone, so the portal's no-store rule doesn't apply to them.
const shared = (path: string) =>
  path.startsWith('/assets/') ||
  path.startsWith('/brand/') ||
  path.startsWith('/docs/images/') ||
  ['/font-licenses.txt', '/favicon.ico', '/apple-touch-icon.png'].includes(path)
app.use('*', async (c, next) => {
  const url = new URL(c.req.url),
    { origin } = url
  // www.subsrelay.com is only another way to type the site's address.
  if (origin === c.env.SITE_ORIGIN.replace('://', '://www.'))
    return c.redirect(c.env.SITE_ORIGIN + url.pathname + url.search, 301)
  if (![c.env.SITE_ORIGIN, c.env.PORTAL_ORIGIN, c.env.DOCS_ORIGIN].includes(origin))
    return c.text('Unknown host', 421)
  await next()
  if (url.protocol === 'https:') c.header('Strict-Transport-Security', 'max-age=31536000; includeSubDomains')
  c.header('X-Content-Type-Options', 'nosniff')
  c.header('X-Frame-Options', 'DENY')
  c.header('Referrer-Policy', 'no-referrer')
  c.header('Permissions-Policy', 'camera=(), microphone=(), geolocation=()')
  c.header(
    'Content-Security-Policy',
    `default-src 'self'; script-src 'self' ${themeScriptHash}; style-src 'self' 'unsafe-inline'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; form-action 'self'`,
  )
  // Built files have a content hash in their name, so they never change.
  if (c.req.path.startsWith('/assets/') && c.res.ok)
    c.header('Cache-Control', 'public, max-age=31536000, immutable')
  else if ((origin === c.env.PORTAL_ORIGIN && !shared(c.req.path)) || c.req.path.startsWith('/api/'))
    c.header('Cache-Control', 'private, no-store')
})
app.use('/api/*', bodyLimit({ maxSize: 1024 * 1024 }))
app.all('/api/*', async (c, next) => {
  const env = c.env,
    req = c.req.raw,
    path = c.req.path.slice(4),
    origin = new URL(req.url).origin
  // On the docs host, /api is the API reference page; the API itself answers only below /api/.
  if (origin === env.DOCS_ORIGIN && (path === '' || path === '/')) return next()
  const post = req.method === 'POST',
    stripe = path === '/stripe/webhook'
  if (origin !== env.PORTAL_ORIGIN && path !== '/waitlist') reject('Portal host required.', 403)
  if (!post && req.method !== 'GET') reject('Unsupported method.')
  if (
    post &&
    !stripe &&
    (req.headers.get('Origin') !== origin ||
      !req.headers.get('Content-Type')?.toLowerCase().startsWith('application/json'))
  )
    reject('Invalid request origin.', 403)
  if (!post && path !== '/session' && !authPaths.test(path)) reject('POST required.')
  const sql = connect(env)
  try {
    if (stripe) {
      await webhook(sql, env, await req.text(), req.headers.get('stripe-signature') || '')
      return c.json({ received: true })
    }
    const ip = req.headers.get('cf-connecting-ip') || 'local'
    if (authPaths.test(path)) {
      if (post) await limit(sql, 'login:' + ip, 30)
      if (path === '/auth/sign-up/email') {
        const { name } = z.object({ name: z.string() }).parse(await req.clone().json())
        if (nameError(name)) reject(nameError(name))
      }
      if (path === '/auth/sign-in/social') {
        const input = (await req.clone().json()) as { provider: string }
        if (!(socialProviders(env) as string[]).includes(input.provider))
          reject('Choose a supported provider.')
      }
      return await auth(env, sql).handler(req)
    }
    const data = post ? z.record(z.string(), z.unknown()).parse(await req.json()) : {}
    if (path === '/waitlist') {
      await limit(sql, 'waitlist:' + ip, 8)
      const email = z.email().max(254).parse(data.email).toLowerCase()
      if (await joinWaitlist(sql, email)) confirmSoon(c, email)
      return c.json({ ok: true })
    }
    if (path === '/recover') {
      await limit(sql, 'recovery:' + ip, 20)
      const token = z.string().length(43).safeParse(data.token)
      if (!token.success) reject('This link has expired or has already been used.', 400)
      return c.json({ ok: true, ...(await recover(sql, token.data)) })
    }
    const login = await auth(env, sql).api.getSession({ headers: req.headers })
    if (!login || !login.user.emailVerified) {
      if (path === '/session') return c.json({ stage: 'guest', providers: socialProviders(env) })
      reject('Sign in and verify your email first.', 401)
    }
    const id: Identity = { id: login.user.id, email: login.user.email, sessionId: login.session.id }
    if (path === '/session') return c.json(await sessionState(sql, env, id))
    if (path === '/profile') {
      const made = await createProfile(sql, id, z.string().parse(data.name))
      sendSoon(c, id.id)
      return c.json(made)
    }
    if (!actions.includes(path)) reject('Unknown action.', 404)
    await limit(sql, 'account:' + id.id, 60)
    if (
      path === '/invite' ||
      path.startsWith('/mfa/') ||
      ['/move', '/remove', '/device/approve'].includes(path)
    )
      await limit(sql, 'sensitive:' + id.id, 10)
    const result = await sql.begin(async (tx) => {
      const p = await profile(tx, id, true)
      if (!p) reject('Choose a username first.', 409)
      const [valid] =
        await tx`select id from "session" where id=${id.sessionId} and "userId"=${id.id} and "expiresAt">now()`
      if (!valid) reject('Your session ended. Sign in again.', 401)
      if (p.mfa_cipher && path !== '/mfa/challenge' && !(await verified(tx, id)))
        reject('Verify your sign-in first.', 403)
      if (path === '/invite') {
        await redeemInvite(tx, id, z.string().min(8).max(96).parse(data.invite))
        return { ok: true }
      }
      if (path === '/mfa/setup') return startMfa(tx, env, id)
      if (path.startsWith('/mfa/')) {
        await mfaAction(tx, env, id, p, path.slice(5), data.code)
        return { ok: true }
      }
      if (path === '/admin') return adminOverview(tx, env, id, p)
      if (path.startsWith('/billing/')) return billing(tx, env, id, p, data, path === '/billing/manage')
      return device(tx, env, p, path, data)
    })
    // The machine service confirms an approved link when agid next asks, within seconds.
    if (path === '/device/approve') sendSoon(c, id.id, true)
    return c.json(result)
  } finally {
    await sql.end({ timeout: 1 })
  }
})

app.get('*', async (c) => {
  const env = c.env,
    url = new URL(c.req.url),
    both = env.SITE_ORIGIN === env.PORTAL_ORIGIN
  const portal = url.origin === env.PORTAL_ORIGIN && !both
  const docs = url.origin === env.DOCS_ORIGIN
  const path = url.pathname.replace(/\/+$/, '') || '/'
  const asset = (file: string) => env.ASSETS.fetch(new Request(url.origin + file))
  if (path === '/robots.txt')
    return c.text(
      portal
        ? 'User-agent: *\nDisallow: /'
        : 'User-agent: *\nAllow: /\nSitemap: ' + url.origin + '/sitemap.xml',
    )
  if (shared(path)) return asset(path)
  if (docs) return docsPage(c, env, path, url, asset)
  if (path === '/sitemap.xml' && !portal) return asset(path)
  // The docs moved to their own host; old links, including the welcome email's /install, follow them.
  const moved = movedDoc(path)
  if (moved) return c.redirect(env.DOCS_ORIGIN + moved + url.search, 301)
  if (portal && path === '/') return c.redirect('/machines' + url.search)
  // Each address belongs to one host, and the other host sends it there with its query. These stay
  // temporary (302), so a browser doesn't keep an old answer when a page is added to either host.
  if (accountPaths.includes(path)) {
    if (!portal && !both) return c.redirect(env.PORTAL_ORIGIN + path + url.search)
    return asset('/app.html')
  }
  if (portal) return c.redirect(env.SITE_ORIGIN + path + url.search)
  const file = await download(env.DOWNLOADS, path)
  if (file) return file
  const found = isPage(path)
  const page = await asset(found ? (path === '/' ? '/index' : path) + '.html' : '/404.html')
  if (both || !found) {
    let text = await page.text()
    // In local development one host serves both, so the prerendered links stay on it, and docs links
    // go to DOCS_ORIGIN.
    if (both)
      text = text
        .replaceAll('https://portal.subsrelay.com/', '/')
        .replaceAll('href="https://subsrelay.com/', 'href="/')
        .replaceAll('href="https://docs.subsrelay.com/', 'href="' + env.DOCS_ORIGIN + '/')
    return c.html(text, found ? 200 : 404)
  }
  return page
})
// The docs host: its pages, its sitemap, and the site's and portal's addresses sent to their hosts.
async function docsPage(
  c: Context<{ Bindings: Env }>,
  env: Env,
  path: string,
  url: URL,
  asset: (file: string) => Promise<Response>,
) {
  if (path === '/sitemap.xml') return asset('/docs-sitemap.xml')
  // Downloads answer here too, so the install page's installer links and its check of
  // /download/latest stay on the page's own origin.
  const file = await download(env.DOWNLOADS, path)
  if (file) return file
  if (accountPaths.includes(path)) return c.redirect(env.PORTAL_ORIGIN + path + url.search)
  if (path !== '/' && isPage(path)) return c.redirect(env.SITE_ORIGIN + path + url.search)
  if (isDoc(path)) return asset('/docs' + (path === '/' ? '' : path) + '.html')
  return c.html(await (await asset('/404.html')).text(), 404)
}
export default {
  fetch: app.fetch,
  async scheduled(_controller: unknown, env: Env) {
    const sql = connect(env)
    try {
      await processMail(sql, env)
    } finally {
      await sql.end({ timeout: 1 })
    }
  },
}
