import { betterAuth } from 'better-auth'
import { drizzleAdapter } from 'better-auth/adapters/drizzle'
import { drizzle } from 'drizzle-orm/postgres-js'
import type { Sql } from 'postgres'
import { base32 } from '@better-auth/utils/base32'
import { createOTP } from '@better-auth/utils/otp'
import { constantTimeEqual, symmetricEncrypt, symmetricDecrypt } from 'better-auth/crypto'
import * as schema from './schema'
import { reject, type Env, type DB, type Identity, type Profile } from './core'
import { deliver, template } from './mail'
import { passwordLength, type Provider } from '../src/shared'

// The social sign-ins with both a client ID and secret set. The sign-in page shows only these, and
// the API refuses the others, so an unset provider never shows a button that fails.
export function socialProviders(env: Env): Provider[] {
  const set: Provider[] = []
  if (env.GOOGLE_CLIENT_ID && env.GOOGLE_CLIENT_SECRET) set.push('google')
  if (env.GITHUB_CLIENT_ID && env.GITHUB_CLIENT_SECRET) set.push('github')
  return set
}

export function auth(env: Env, sql: Sql) {
  return createAuth(env, drizzle(sql, { schema }))
}
export function createAuth(env: Env, database: Parameters<typeof drizzleAdapter>[0]) {
  if (!env.BETTER_AUTH_SECRET || env.BETTER_AUTH_SECRET.length < 32)
    reject('Account access is not configured.', 503)
  const secure = env.PORTAL_ORIGIN.startsWith('https:')
  return betterAuth({
    appName: 'SubsRelay',
    secret: env.BETTER_AUTH_SECRET,
    baseURL: env.PORTAL_ORIGIN,
    telemetry: { enabled: false },
    database: drizzleAdapter(database, { provider: 'pg', schema, transaction: true }),
    trustedOrigins: [env.PORTAL_ORIGIN],
    advanced: {
      useSecureCookies: secure,
      cookiePrefix: 'subsrelay',
      crossSubDomainCookies: { enabled: false },
      defaultCookieAttributes: { httpOnly: true, secure, sameSite: 'lax', path: '/' },
    },
    onAPIError: { errorURL: env.PORTAL_ORIGIN + '/sign-in' },
    account: { updateAccountOnSignIn: false, accountLinking: { enabled: false }, encryptOAuthTokens: true },
    emailAndPassword: {
      enabled: true,
      requireEmailVerification: true,
      minPasswordLength: passwordLength.min,
      maxPasswordLength: passwordLength.max,
      revokeSessionsOnPasswordReset: true,
      sendResetPassword: async ({ user, url }) => {
        await deliver(env, user.email, template('reset', url))
      },
    },
    emailVerification: {
      sendOnSignUp: true,
      sendOnSignIn: true,
      autoSignInAfterVerification: true,
      sendVerificationEmail: async ({ user, url }) => {
        await deliver(env, user.email, template('verify', url))
      },
    },
    socialProviders: {
      ...(socialProviders(env).includes('google')
        ? { google: { clientId: env.GOOGLE_CLIENT_ID!, clientSecret: env.GOOGLE_CLIENT_SECRET! } }
        : {}),
      ...(socialProviders(env).includes('github')
        ? { github: { clientId: env.GITHUB_CLIENT_ID!, clientSecret: env.GITHUB_CLIENT_SECRET! } }
        : {}),
    },
    // The portal needs only the identity of its own OAuth login, never model credentials.
    databaseHooks: {
      account: {
        create: {
          before: async (account) => ({
            data: { ...account, accessToken: null, refreshToken: null, idToken: null },
          }),
        },
      },
    },
    session: { expiresIn: 604800, updateAge: 86400, cookieCache: { enabled: false } },
  })
}
function mfaKey(env: Env) {
  if (!env.MFA_SECRET || env.MFA_SECRET.length < 32) reject('MFA encryption is not configured.', 503)
  return env.MFA_SECRET
}
export async function startMfa(sql: DB, env: Env, id: Identity) {
  const secret = base32.encode(crypto.getRandomValues(new Uint8Array(20)), { padding: false })
  const cipher = await symmetricEncrypt({ key: mfaKey(env), data: secret })
  const updated =
    await sql`update profiles set mfa_pending=${cipher},pending_until=now()+interval '10 minutes'
    where user_id=${id.id} and mfa_cipher is null and locked_at is null returning user_id`
  if (!updated.length) reject('MFA is already enabled.', 409)
  return { secret }
}
export async function verifyOtp(sql: DB, env: Env, p: Profile, code: unknown, enroll = false) {
  const cipher = enroll ? p.mfa_pending : p.mfa_cipher
  if (!cipher || (enroll && (!p.pending_until || +new Date(p.pending_until) <= Date.now())))
    reject('Start MFA setup again.', 409)
  if (typeof code !== 'string' || !/^\d{6}$/.test(code)) reject('Enter your current authenticator code.', 403)
  const otp = createOTP(base32.decode(await symmetricDecrypt({ key: mfaKey(env), data: cipher })))
  const counter = Math.floor(Date.now() / 30000)
  let matched = -1
  for (const tick of [counter - 1, counter, counter + 1]) {
    if (constantTimeEqual(await otp.hotp(tick), code)) matched = tick
  }
  if (matched < 0 || (!enroll && matched <= Number(p.last_counter)))
    reject('Invalid or already used code. Wait for the next code and retry.', 403)
  const result = await sql`update profiles set last_counter=${matched} where user_id=${p.user_id}
    and (last_counter is null or last_counter<${matched}) returning user_id`
  if (!result.length) reject('Use the next authenticator code.', 403)
}
export async function verified(sql: DB, id: Identity) {
  const [row] = await sql`select 1 from mfa_sessions where session_id=${id.sessionId} and user_id=${id.id}`
  return !!row
}
export async function mfaAction(sql: DB, env: Env, id: Identity, p: Profile, action: string, code: unknown) {
  if (action === 'enable' && p.mfa_cipher) reject('MFA is already enabled.', 409)
  await verifyOtp(sql, env, p, code, action === 'enable')
  if (action === 'disable') {
    await sql`update profiles set mfa_cipher=null,mfa_pending=null,pending_until=null,last_counter=null where user_id=${id.id}`
    await sql`delete from mfa_sessions where user_id=${id.id}`
  } else {
    if (action === 'enable') {
      await sql`update profiles set mfa_cipher=mfa_pending,mfa_pending=null,pending_until=null where user_id=${id.id}`
      await sql`delete from "session" where "userId"=${id.id} and id<>${id.sessionId}`
    }
    await sql`insert into mfa_sessions(session_id,user_id) values (${id.sessionId},${id.id}) on conflict do nothing`
  }
}
