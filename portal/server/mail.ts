import { createHmac } from 'node:crypto'
import type { Sql } from 'postgres'
import tokens from '../../brand/tokens.json'
import { cloudOpen } from '../src/shared'
import { type Env, hash, reject } from './core'

const color = tokens.light

const subjects = {
  verify: 'Verify your SubsRelay email',
  reset: 'Reset your SubsRelay password',
  welcome: 'Welcome to SubsRelay',
  linked: 'New machine linked to your SubsRelay account',
  moved: 'Your SubsRelay Cloud address moved',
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
      'Your account is ready. Install the SubsRelay app on your computer to link your first machine. If someone else signed you up, the security link below locks the account and blocks all of its machines. Only support can unlock it.',
    linked: `${name} has been linked to your account. If this was unexpected, use the security link to remove it at once.`,
    moved: `Your Cloud address is now assigned to ${name}. If this was unexpected, use the security link to remove that machine at once.`,
  }[kind]
  const security = kind !== 'verify' && kind !== 'reset'
  const label = kind === 'verify' ? 'Verify my email' : kind === 'reset' ? 'Reset password' : 'This wasn’t me'
  const extra = security ? ' The security link expires in 24 hours and signs out all sessions.' : ''
  // The welcome email points at the install guide; machine notices at the machine list.
  const next =
    kind === 'welcome'
      ? { text: 'Install the SubsRelay app', url: portal.replace('://portal.', '://docs.') + '/install' }
      : security
        ? { text: 'Review machines', url: portal + '/machines' }
        : null
  const html = `<!doctype html><html lang="en"><body style="margin:0;background:${color.paper};color:${color.ink};font:16px/1.6 Arial,sans-serif"><div style="max-width:500px;margin:auto;padding:40px 24px">
    <strong style="color:${color.action};font-size:21px">SubsRelay</strong><h1 style="font-size:27px;line-height:1.2">${subject}</h1>
    <p>${escape(detail + extra)}</p>${next ? '<p><a href="' + escape(next.url) + '">' + next.text + '</a></p>' : ''}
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
      (next ? next.text + ': ' + next.url + '\n\n' : '') +
      label +
      ': ' +
      url,
  }
}
type Link = { text: string; url: string }
type Item = Link & { about: string }
// The layout of the longer, friendlier emails: paragraphs, one button, a short list of links with a
// line about each, and small print. Every piece is plain text, escaped here.
function letter(
  subject: string,
  {
    intro,
    button,
    heading,
    items,
    small,
  }: { intro: string[]; button: Link; heading: string; items: Item[]; small: string[] },
) {
  const link = `color:${color.action};font-weight:bold`
  const html = `<!doctype html><html lang="en"><body style="margin:0;background:${color.paper};color:${color.ink};font:16px/1.6 Arial,sans-serif"><div style="max-width:500px;margin:auto;padding:40px 24px">
    <strong style="color:${color.action};font-size:21px">SubsRelay</strong><h1 style="font-size:27px;line-height:1.2">${escape(subject)}</h1>
    ${intro.map((p) => `<p>${escape(p)}</p>`).join('')}
    <p style="margin:28px 0"><a style="background:${color.ink};color:white;text-decoration:none;padding:14px 20px;border-radius:9px" href="${escape(button.url)}">${escape(button.text)}</a></p>
    <h2 style="font-size:19px;margin-top:32px">${escape(heading)}</h2>
    ${items.map((i) => `<p><a style="${link}" href="${escape(i.url)}">${escape(i.text)}</a><br>${escape(i.about)}</p>`).join('')}
    ${small.map((p) => `<p style="font-size:13px;color:${color.quiet}">${escape(p)}</p>`).join('')}</div></body></html>`
  const text = [
    subject,
    ...intro,
    button.text + ': ' + button.url,
    heading + '\n\n' + items.map((i) => '- ' + i.text + ': ' + i.url + '\n  ' + i.about).join('\n'),
    ...small,
  ].join('\n\n')
  return { subject, html, text }
}
// What anyone can use for free today, with no waiting.
function freeToday(env: Pick<Env, 'PORTAL_ORIGIN' | 'DOCS_ORIGIN'>): Item[] {
  return [
    {
      text: 'Install SubsRelay',
      url: env.DOCS_ORIGIN + '/install',
      about: 'One command on macOS, Linux or Windows.',
    },
    {
      text: 'Create a free account',
      url: env.PORTAL_ORIGIN + '/sign-up',
      about: 'Link your computers. Free has no limit on runs or machines, for personal, non-commercial use.',
    },
    {
      text: 'Connect your models',
      url: env.DOCS_ORIGIN + '/providers',
      about: 'Use Claude, ChatGPT, Antigravity, OpenRouter or models on your own computer.',
    },
    {
      text: 'Browse integrations',
      url: env.DOCS_ORIGIN + '/integrations',
      about: 'Step-by-step setup for OpenAI SDKs, LangChain, Cline, Zed, n8n and more.',
    },
  ]
}
// The confirmation a new waitlist address gets. Nothing in it comes from the visitor, so the form
// can't be used to send anyone a message of someone else's choosing.
export function waitlistMail(env: Pick<Env, 'PORTAL_ORIGIN' | 'DOCS_ORIGIN'>) {
  return letter(
    cloudOpen ? 'You’re on the list for SubsRelay Cloud' : 'You’re on the SubsRelay Cloud waitlist',
    {
      intro: [
        cloudOpen
          ? 'Thanks for joining. We’re inviting people to Cloud in batches, and we’ll email you when your invitation is ready.'
          : 'Thanks for joining. We’ll email you when SubsRelay Cloud and Business open. Cloud gives your computer a public HTTPS address, so your apps can reach SubsRelay from anywhere.',
        'You don’t have to wait to get started. SubsRelay runs free on your own computer today: it turns your AI subscriptions and local models into one OpenAI-compatible API.',
      ],
      button: { text: 'Start with the quickstart', url: env.DOCS_ORIGIN + '/quickstart' },
      heading: 'Free today',
      items: freeToday(env),
      small: [
        'This address was added to the SubsRelay Cloud waitlist. If that wasn’t you, email support@subsrelay.com and we’ll remove it.',
        'SubsRelay Cloud waitlist',
      ],
    },
  )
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
// Queues one alert for each link or move that Go has confirmed in a receipt. Only confirmed links
// and moves produce these notices. With a user, it looks at that account alone.
async function queueReceipts(sql: Sql, user: string | null = null) {
  await sql`insert into mail_queue(event_key,user_id,kind,machine_id,machine_name)
    select 'receipt:'||c.id,c.user_id,case when c.kind='approve' then 'linked' else 'moved' end,m.id,m.name
    from commands c join relay.receipts r on r.command_id=c.id and r.successful
    join relay.machines m on m.id=coalesce(r.machine_id,c.machine_id) and m.user_id=c.user_id
    where c.kind in ('approve','move','assign') and (${user}::text is null or c.user_id=${user})
    and not exists(select 1 from mail_queue q where q.event_key='receipt:'||c.id)
    on conflict do nothing`
}
// Sends queued email that is due, ten at a time, until none is left or a whole batch fails. A
// claimed row waits two minutes before another run may try it, so two runs never send it twice.
// With a user, it sends that account's email alone.
async function sendDue(sql: Sql, env: Env, user: string | null = null) {
  if (!env.BETTER_AUTH_SECRET || (!env.RESEND_API_KEY && !env.EMAIL)) return
  for (let round = 0; round < 20; round++) {
    const batch = await sql`with jobs as (
      select id from mail_queue where sent_at is null and next_attempt<=now()
        and (${user}::text is null or user_id=${user})
        order by next_attempt limit 10 for update skip locked
    ) update mail_queue q set next_attempt=now()+interval '2 minutes' from jobs j,"user" u
      where j.id=q.id and u.id=q.user_id returning q.id,q.kind,q.machine_name,u.email`
    let sent = 0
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
        sent++
      } catch {
        console.error('Transactional delivery failed. The hourly run will retry.')
      }
    }
    if (batch.length < 10 || !sent) return
  }
}
// The hourly run: queues alerts for receipts, clears expired rate limits and released usernames,
// and sends or retries whatever email is due. Most email has gone out already through sendNow.
export async function processMail(sql: Sql, env: Env) {
  await queueReceipts(sql)
  await sql`delete from request_limits where expires_at<now()`
  await sql`delete from released_handles where locked_until<=now()`
  await sendDue(sql, env)
}
// Sends an account's new email straight away, so it does not wait for the hourly run. After a
// link approval, set waitForGo: agid collects an approved link within a few seconds, so this waits
// up to about 16 seconds for the machine service to confirm it and then sends the new-machine
// alert. Anything not sent here stays queued for the hourly run.
export async function sendNow(
  sql: Sql,
  env: Env,
  user: string,
  { waitForGo = false, every = 2000, tries = 8 } = {},
) {
  for (let i = 0; waitForGo && i < tries; i++) {
    const [pending] = await sql`select 1 from pending_commands c join relay.link_tickets t on t.id=c.ticket
      where c.user_id=${user} and c.kind='approve' and t.expires_at>now() limit 1`
    if (!pending) break
    await new Promise((done) => setTimeout(done, every))
  }
  await queueReceipts(sql, user)
  await sendDue(sql, env, user)
}
// Applies a security link. A welcome email's link locks the whole account; a machine's removes it.
export async function recover(sql: Sql, token: string): Promise<{ locked: boolean }> {
  const digest = await hash(token)
  return await sql.begin(async (tx) => {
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
    return { locked: !mid }
  })
}
