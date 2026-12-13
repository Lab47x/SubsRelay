import { createHmac } from 'node:crypto'
import type { Sql } from 'postgres'
import tokens from '../../brand/tokens.json'
import { type Env, hash, reject } from './core'

const color = tokens.light

const subjects = {
  verify: 'Verify your SubsRelay email',
  reset: 'Reset your password',
  welcome: 'Welcome to SubsRelay',
  linked: 'New machine linked',
  moved: 'Cloud address moved',
}
type Kind = keyof typeof subjects
function escape(text: string) {
  return text
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
}
export function template(kind: Kind, url: string, name = '', portal = 'https://portal.subsrelay.com') {
  const subject = subjects[kind]
  const detail = {
    verify: 'Confirm your email address to finish creating your SubsRelay account.',
    reset: 'Use this link to choose a new password. If you didn’t request a reset, ignore this email.',
    welcome:
      'Your account is ready. Install agid on your computer to link your first machine. If someone else signed you up, the security link below locks the account and revokes all linked machines.',
    linked: `${name} has been linked to your account. If this was unexpected, use the security link to unlink it immediately.`,
    moved: `Your Cloud address is now assigned to ${name}. If this was unexpected, use the security link to unlink it immediately.`,
  }[kind]
  const security = kind !== 'verify' && kind !== 'reset'
  const label = kind === 'verify' ? 'Verify my email' : kind === 'reset' ? 'Reset password' : 'This wasn’t me'
  const extra = security ? ' The security link expires in 24 hours and signs out all sessions.' : ''
  const html = `<!doctype html><html lang="en"><body style="margin:0;background:${color.paper};color:${color.ink};font:16px/1.6 Arial,sans-serif"><div style="max-width:500px;margin:auto;padding:40px 24px">
    <strong style="color:${color.action};font-size:21px">SubsRelay</strong><h1 style="font-size:27px;line-height:1.2">${subject}</h1>
    <p>${escape(detail + extra)}</p>${security ? '<p><a href="' + escape(portal) + '/machines">Review machines</a></p>' : ''}
    <p style="margin:28px 0"><a style="background:${color.ink};color:white;text-decoration:none;padding:14px 20px;border-radius:9px" href="${escape(url)}">${label}</a></p>
    <p style="font-size:13px;color:${color.quiet}">SubsRelay account notifications</p></div></body></html>`
  return {
    subject,
    html,
    text:
      subject +
      '\n\n' +
      detail +
      extra +
      '\n\n' +
      (security ? portal + '/machines\n\n' : '') +
      label +
      '\n' +
      url,
  }
}
// Resend statuses that mean Resend cannot send for us right now: a refused or suspended key, an
// unverified domain, a quota or rate limit, or a fault on its side. Anything else is a problem with
// the message itself, or (409) a send with the same key already under way, so trying again
// elsewhere would not help or could send the email twice.
const failover = (status: number) => status === 401 || status === 403 || status === 429 || status >= 500

// Sends through Resend, and through Cloudflare Email Service (the EMAIL binding) when Resend is
// unreachable or refuses as above. Returns the service that accepted the email.
export async function deliver(env: Env, to: string, content: ReturnType<typeof template>, key?: string) {
  if (!env.MAIL_FROM || (!env.RESEND_API_KEY && !env.EMAIL)) reject('Email is not configured.', 503)
  let problem = 'not configured'
  if (env.RESEND_API_KEY) {
    let result: Response | undefined
    try {
      result = await fetch('https://api.resend.com/emails', {
        method: 'POST',
        headers: {
          Authorization: 'Bearer ' + env.RESEND_API_KEY,
          'Content-Type': 'application/json',
          ...(key ? { 'Idempotency-Key': key } : {}),
        },
        body: JSON.stringify({ from: env.MAIL_FROM, to: [to], ...content }),
        signal: AbortSignal.timeout(10_000),
      })
    } catch (error) {
      problem = error instanceof Error ? error.name : 'unreachable'
    }
    if (result?.ok) return 'resend'
    if (result) problem = String(result.status)
    if (result && !failover(result.status))
      throw new Error('Transactional email delivery failed (Resend ' + problem + ')')
  }
  if (!env.EMAIL) throw new Error('Transactional email delivery failed (Resend ' + problem + ')')
  const [, name, email] = env.MAIL_FROM.match(/^\s*(.*?)\s*<([^>]+)>\s*$/) ?? []
  await env.EMAIL.send({
    from: email ? (name ? { email, name } : email) : env.MAIL_FROM,
    to,
    subject: content.subject,
    html: content.html,
    text: content.text,
  })
  if (env.RESEND_API_KEY) console.warn('Resend could not send (' + problem + '). Sent through Cloudflare.')
  return 'cloudflare'
}
// The Go service writes receipts. Only confirmed links and transfers produce completion notices.
export async function processMail(sql: Sql, env: Env) {
  await sql`insert into mail_queue(event_key,user_id,kind,machine_id,machine_name)
    select 'receipt:'||c.id,c.user_id,case when c.kind='approve' then 'linked' else 'moved' end,m.id,m.name
    from commands c join relay.receipts r on r.command_id=c.id and r.successful
    join relay.machines m on m.id=coalesce(r.machine_id,c.machine_id) and m.user_id=c.user_id
    where c.kind in ('approve','move','assign') and not exists(select 1 from mail_queue q where q.event_key='receipt:'||c.id)
    on conflict do nothing`
  await sql`delete from request_limits where expires_at<now()`
  await sql`delete from released_handles where locked_until<=now()`
  if (!env.BETTER_AUTH_SECRET || (!env.RESEND_API_KEY && !env.EMAIL)) return
  const batch = await sql`with jobs as (
    select id from mail_queue where sent_at is null and next_attempt<=now() order by next_attempt limit 10 for update skip locked
  ) update mail_queue q set next_attempt=now()+interval '2 minutes' from jobs j,"user" u
    where j.id=q.id and u.id=q.user_id returning q.id,q.kind,q.machine_name,u.email`
  for (const row of batch) {
    const token = createHmac('sha256', env.BETTER_AUTH_SECRET)
      .update('alert:' + row.id)
      .digest('base64url')
    await sql`update mail_queue set token_hash=${await hash(token)},expires_at=now()+interval '24 hours' where id=${row.id}`
    const url = env.PORTAL_ORIGIN + '/recover#' + token
    try {
      await deliver(
        env,
        row.email,
        template(row.kind, url, row.machine_name, env.PORTAL_ORIGIN),
        'alert/' + row.id,
      )
      await sql`update mail_queue set sent_at=now() where id=${row.id}`
    } catch {
      console.error('Transactional delivery failed. The queue will retry.')
    }
  }
}
export async function recover(sql: Sql, token: string) {
  const digest = await hash(token)
  await sql.begin(async (tx) => {
    const [row] = await tx`update mail_queue set consumed_at=now() where token_hash=${digest}
      and consumed_at is null and expires_at>now() returning user_id,machine_id`
    if (!row) reject('This link has expired or has already been used.', 400)
    const { user_id: id, machine_id: mid } = row
    await tx`select user_id from profiles where user_id=${id} for update`
    await tx`delete from "session" where "userId"=${id}`
    if (!mid) await tx`update profiles set locked_at=now() where user_id=${id}`
    await tx`update commands set canceled_at=now() where user_id=${id} and canceled_at is null and kind in ('approve','move','assign')
      and (${mid}::uuid is null or machine_id=${mid} or source_id=${mid} or kind='approve')
      and not exists (select 1 from relay.receipts r where r.command_id=commands.id)`
    await tx`insert into commands(user_id,kind,machine_id) values(${id},${mid ? 'remove' : 'revoke_all'},${mid})`
  })
}
