import { Hono } from 'hono'
import { HTTPException } from 'hono/http-exception'
import { bodyLimit } from 'hono/body-limit'
import { z } from 'zod'
import { auth, mfaAction, startMfa, verified } from './auth'
import { connect, limit, reject, type Env, type Identity } from './core'
import { createProfile, device, profile, redeem, sessionState } from './accounts'
import { processMail, recover } from './mail'
import { billing, webhook } from './billing'
import { accountPaths, cloudOpen, isPage, nameError } from '../src/shared'

const app = new Hono<{ Bindings: Env }>()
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
]

app.onError((error, c) => {
  if (error instanceof HTTPException) return c.json({ message: error.message }, error.status)
  if (error instanceof z.ZodError || error instanceof SyntaxError)
    return c.json({ message: 'Check your input and try again.' }, 400)
  // Avoid logging provider errors, raw requests, cookies or payment data.
  console.error('Request failed', error.name)
  return c.json({ message: 'Could not complete this request. Please try again.' }, 500)
})
app.use('*', async (c, next) => {
  const { origin } = new URL(c.req.url)
  if (origin !== c.env.SITE_ORIGIN && origin !== c.env.PORTAL_ORIGIN) return c.text('Unknown host', 421)
  await next()
  c.header('X-Content-Type-Options', 'nosniff')
  c.header('X-Frame-Options', 'DENY')
  c.header('Referrer-Policy', 'no-referrer')
  c.header('Permissions-Policy', 'camera=(), microphone=(), geolocation=()')
  c.header(
    'Content-Security-Policy',
    "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; form-action 'self'",
  )
  if (origin === c.env.PORTAL_ORIGIN || c.req.path.startsWith('/api/'))
    c.header('Cache-Control', 'private, no-store')
})
app.use('/api/*', bodyLimit({ maxSize: 1024 * 1024 }))
app.all('/api/*', async (c) => {
  const env = c.env,
    req = c.req.raw,
    path = c.req.path.slice(4),
    origin = new URL(req.url).origin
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
        if (!['github', 'google'].includes(input.provider)) reject('Choose a supported provider.')
      }
      return await auth(env, sql).handler(req)
    }
    const data = post ? z.record(z.string(), z.unknown()).parse(await req.json()) : {}
    if (path === '/waitlist') {
      await limit(sql, 'waitlist:' + ip, 8)
      const email = z.email().max(254).parse(data.email).toLowerCase()
      await sql`insert into waitlist(email) values(${email}) on conflict do nothing`
      return c.json({ ok: true })
    }
    if (path === '/recover') {
      await limit(sql, 'recovery:' + ip, 20)
      await recover(sql, z.string().length(43).parse(data.token))
      return c.json({ ok: true })
    }
    const login = await auth(env, sql).api.getSession({ headers: req.headers })
    if (!login || !login.user.emailVerified) {
      if (path === '/session') return c.json({ stage: 'guest' })
      reject('Sign in and verify your email first.', 401)
    }
    const id: Identity = { id: login.user.id, email: login.user.email, sessionId: login.session.id }
    if (path === '/session') return c.json(await sessionState(sql, env, id))
    if (path === '/profile') return c.json(await createProfile(sql, id, z.string().parse(data.name)))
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
        if (!cloudOpen) reject('Cloud is coming soon. Join the waitlist to hear when it opens.', 403)
        await redeem(tx, id, z.string().min(8).max(96).parse(data.invite))
        return { ok: true }
      }
      if (path === '/mfa/setup') return startMfa(tx, env, id)
      if (path.startsWith('/mfa/')) {
        await mfaAction(tx, env, id, p, path.slice(5), data.code)
        return { ok: true }
      }
      if (path.startsWith('/billing/')) return billing(tx, env, id, p, data, path === '/billing/manage')
      return device(tx, env, p, path, data)
    })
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
  const path = url.pathname.replace(/\/+$/, '') || '/'
  const asset = (file: string) => env.ASSETS.fetch(new Request(url.origin + file))
  if (path === '/robots.txt')
    return c.text(
      portal
        ? 'User-agent: *\nDisallow: /'
        : 'User-agent: *\nAllow: /\nSitemap: ' + env.SITE_ORIGIN + '/sitemap.xml',
    )
  if (
    path === '/font-licenses.txt' ||
    path.startsWith('/assets/') ||
    path.startsWith('/brand/') ||
    (path === '/sitemap.xml' && !portal)
  )
    return asset(path)
  if (portal && path === '/') return c.redirect('/machines')
  if (accountPaths.includes(path)) {
    if (!portal && !both) return c.redirect(env.PORTAL_ORIGIN + path + url.search)
    return asset('/app.html')
  }
  if (portal) return c.redirect(env.SITE_ORIGIN + path)
  if (path === '/install.sh' || path === '/install.ps1') {
    const link = path.endsWith('.sh') ? env.INSTALL_SH_URL : env.INSTALL_PS1_URL
    if (!link || !link.startsWith('https://'))
      return c.text('The agid installer has not been published yet.', 503)
    return c.redirect(link, 302)
  }
  if (!isPage(path)) return c.html(await (await asset('/app.html')).text(), 404)
  const page = await asset((path === '/' ? '/index' : path) + '.html')
  if (both)
    return c.html(
      (await page.text())
        .replaceAll('https://portal.subsrelay.com/', '/')
        .replaceAll('href="https://subsrelay.com/', 'href="/'),
    )
  return page
})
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
