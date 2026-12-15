import postgres, { type Sql, type TransactionSql } from 'postgres'
import { HTTPException } from 'hono/http-exception'
import type { Plan } from '../src/shared'
import type { Bucket } from './downloads'

export type Env = {
  ASSETS: { fetch: (request: Request) => Promise<Response> }
  DATABASE_URL: string
  SITE_ORIGIN: string
  PORTAL_ORIGIN: string
  // The documentation's host. Local development uses docs.localhost with the site's port.
  DOCS_ORIGIN: string
  CLOUD_DOMAIN: string
  BETTER_AUTH_SECRET: string
  MFA_SECRET: string
  GITHUB_CLIENT_ID?: string
  GITHUB_CLIENT_SECRET?: string
  GOOGLE_CLIENT_ID?: string
  GOOGLE_CLIENT_SECRET?: string
  STRIPE_SECRET_KEY: string
  STRIPE_WEBHOOK_SECRET: string
  STRIPE_CLOUD_PRICE: string
  STRIPE_BUSINESS_PRICE: string
  STRIPE_PORTAL_CONFIG: string
  STRIPE_BETA_PORTAL_CONFIG: string
  MAIL_FROM: string
  RESEND_API_KEY: string
  // The Better Auth user IDs, comma-separated, that may open the portal's admin page.
  ADMIN_USERS?: string
  EMAIL?: SendEmail
  // The R2 bucket the release workflow publishes agid to; downloads answer 503 without it.
  DOWNLOADS?: Bucket
}
// The Cloudflare Email Service binding, used when Resend cannot send.
export type SendEmail = {
  send(message: {
    from: string | { email: string; name: string }
    to: string
    subject: string
    html: string
    text: string
  }): Promise<{ messageId: string }>
}
export type DB = Sql | TransactionSql
export type Profile = {
  user_id: string
  handle: string
  plan: Plan
  seats: number
  cloud_invited_at: Date | null
  locked_at: Date | null
  stripe_customer: string | null
  stripe_subscription: string | null
  mfa_cipher: string | null
  mfa_pending: string | null
  pending_until: Date | null
  last_counter: string | null
}
export type Identity = { id: string; email: string; sessionId: string }
export function connect(env: Env) {
  if (!env.DATABASE_URL) throw new HTTPException(503, { message: 'Database connection is not configured.' })
  return postgres(env.DATABASE_URL, { max: 2, prepare: false, connect_timeout: 8, fetch_types: false })
}
export function reject(message: string, status: 400 | 401 | 403 | 404 | 409 | 429 | 503 = 400): never {
  throw new HTTPException(status, { message })
}
export async function hash(input: string) {
  const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(input))
  return Array.from(new Uint8Array(digest), (x) => x.toString(16).padStart(2, '0')).join('')
}
// Counts one use of a key and says whether it is still within max uses in the window.
export async function withinLimit(sql: DB, key: string, max: number, seconds = 300) {
  const bucket = await hash(key)
  const [row] = await sql`insert into request_limits values (${bucket},1,now()+${seconds}*interval '1 second')
    on conflict(bucket) do update set
      hits=case when request_limits.expires_at<=now() then 1 else request_limits.hits+1 end,
      expires_at=case when request_limits.expires_at<=now() then excluded.expires_at else request_limits.expires_at end
    returning hits`
  return row.hits <= max
}
export async function limit(sql: DB, key: string, max: number, seconds = 300) {
  if (!(await withinLimit(sql, key, max, seconds)))
    reject('Too many attempts. Please wait a few minutes.', 429)
}
export function cloudDomain(env: Env) {
  const domain = env.CLOUD_DOMAIN?.toLowerCase()
  if (
    !domain ||
    !/^(?:[a-z0-9][a-z0-9-]*\.)+[a-z]{2,}$/.test(domain) ||
    domain === 'subsrelay.com' ||
    domain.endsWith('.subsrelay.com') ||
    [env.SITE_ORIGIN, env.PORTAL_ORIGIN].some(
      (origin) =>
        new URL(origin).hostname.split('.').slice(-2).join('.') === domain.split('.').slice(-2).join('.'),
    )
  )
    reject('Set a separate domain for Cloud.', 503)
  return domain
}
// brand/theme.js runs inline in every page's <head> (vite.config.ts puts it there) so the light or dark
// theme is set before the page paints. The policy allows that one script by its hash; tests check it.
export const themeScriptHash = "'sha256-vLtv1jo++14MKK7poJqNIk5CROhqxtoNHD7hGAomVwo='"
