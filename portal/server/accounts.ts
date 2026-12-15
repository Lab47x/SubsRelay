import type { Sql } from 'postgres'
import { z } from 'zod'
import { type Account, cloudOpen, hasCloud, nameError, suffix } from '../src/shared'
import {
  cloudDomain,
  hash,
  reject,
  withinLimit,
  type DB,
  type Env,
  type Identity,
  type Profile,
} from './core'
import { verifyOtp, verified } from './auth'
import { isAdmin } from './admin'

async function find(sql: DB, id: Identity, lock = false) {
  const [p] = lock
    ? await sql<Profile[]>`select * from profiles where user_id=${id.id} for update`
    : await sql<Profile[]>`select * from profiles where user_id=${id.id}`
  return p
}
export async function profile(sql: DB, id: Identity, lock = false) {
  const p = await find(sql, id, lock)
  if (p?.locked_at) reject('This account is locked. Email support@subsrelay.com to restore it.', 403)
  return p
}
export async function createProfile(sql: Sql, user: Identity, name: string) {
  const error = nameError(name)
  if (error) reject(error)
  for (let attempt = 0; attempt < 12; attempt++) {
    try {
      return await sql.begin(async (tx) => {
        const handle = name + '-' + suffix()
        const [created] = await tx`insert into profiles(user_id,handle) values(${user.id},${handle})
          on conflict(user_id) do nothing returning handle`
        if (!created) reject('Your account already has a username.', 409)
        await tx`insert into mail_queue(event_key,user_id,kind) values(${'welcome:' + user.id},${user.id},'welcome')`
        return { handle }
      })
    } catch (e) {
      if ((e as { code?: string }).code !== '23505') throw e
    }
  }
  reject('Please choose a different name.', 409)
}
// Most waitlist confirmations sent in an hour. Each address gets one confirmation at most, but anyone
// can enter any address, so this keeps a flood of made-up ones from spending the email quota or the
// domain's reputation. Addresses past the cap still join; they just aren't sent a confirmation.
export const waitlistMailPerHour = 100
// Adds an address to the waitlist. Says whether to send it the confirmation: only a new address
// gets one, so nobody can send the same person a stream of them.
export async function joinWaitlist(sql: DB, email: string) {
  const [added] =
    await sql`insert into waitlist(email) values(${email}) on conflict do nothing returning email`
  return !!added && (await withinLimit(sql, 'waitlist-mail', waitlistMailPerHour, 3600))
}
export async function sessionState(sql: DB, env: Env, id: Identity) {
  const p = await find(sql, id)
  // A locked account can still sign in, so the portal can say it is locked and offer to sign out.
  if (p?.locked_at) return { stage: 'locked' }
  if (!p) {
    const [user] =
      await sql`select u.name from "user" u join account a on a."userId"=u.id where u.id=${id.id} and a."providerId"='credential'`
    return { stage: 'setup', proposed: user?.name || '' }
  }
  if (p.mfa_cipher && !(await verified(sql, id))) return { stage: 'challenge' }
  const [meta] =
    await sql`select exists(select 1 from waitlist where email=${id.email.toLowerCase()}) as waiting`
  // A machine is gone from the moment its removal is requested: the machine service refuses it
  // from then on and deletes it at its next hourly sweep.
  const machines = await sql`select m.id,m.platform,m.name,m.online,m.last_seen,m.linked_at,m.cloud_label
    from relay.machines m where m.user_id=${id.id}
    and not exists(select 1 from revoked_access r where r.user_id=m.user_id and (r.machine_id is null or r.machine_id=m.id))
    order by m.last_seen desc`
  const moves = await sql`select machine_id,source_id,created_at from pending_commands
    where user_id=${id.id} and kind in ('assign','move')`
  const account: Account = {
    handle: p.handle,
    email: id.email,
    plan: p.plan,
    seats: p.seats,
    invited: !!p.cloud_invited_at,
    billed: !!p.stripe_customer,
    mfa: !!p.mfa_cipher,
    waiting: meta.waiting,
    machines: machines.map((m) => ({
      id: m.id,
      platform: m.platform,
      name: m.name,
      online: m.online,
      lastSeen: m.last_seen,
      linkedAt: m.linked_at,
      cloud: !!m.cloud_label && hasCloud(p.plan),
      label: m.cloud_label,
    })),
    cloudDomain: cloudDomain(env),
    admin: isAdmin(env, id.id),
    moves: moves.map((m) => ({ target: m.machine_id, from: m.source_id, requested: m.created_at })),
  }
  return { stage: 'active', account }
}
// Redeems a Cloud invitation for the portal's /invite. Refused while Cloud is closed, so no account
// can collect one before Cloud opens.
export async function redeemInvite(sql: DB, id: Identity, invite: string) {
  if (!cloudOpen) reject('Cloud is coming soon. Join the waitlist to hear when it opens.', 403)
  await redeem(sql, id, invite)
}
export async function redeem(sql: DB, id: Identity, invite: string) {
  const [row] = await sql`update invitations set redeemed_at=now(),redeemed_by=${id.id}
    where code_hash=${await hash(invite.trim())} and redeemed_at is null and expires_at>now()
    and (email is null or email=${id.email.toLowerCase()}) returning code_hash`
  if (!row) reject('This invitation is invalid, expired or assigned to another account.', 400)
  await sql`update profiles set cloud_invited_at=now() where user_id=${id.id}`
  await sql`delete from waitlist where email=${id.email.toLowerCase()}`
}

export async function device(sql: DB, env: Env, p: Profile, action: string, data: Record<string, unknown>) {
  const id = p.user_id
  if (action === '/device/preview' || action === '/device/approve') {
    // A cut-off or mistyped link is the same to the person as an expired one.
    const parsed = z.string().min(32).max(128).safeParse(data.ticket)
    if (!parsed.success)
      reject('Link expired or already approved. Start linking again from the SubsRelay app.', 409)
    const ticket = parsed.data
    const [t] = await sql`select id,name,platform,display_code from relay.link_tickets t
      where ticket_hash=${await hash(ticket)} and expires_at>now() and consumed_at is null
      and not exists(select 1 from commands c where c.ticket=t.id)`
    if (!t) reject('Link expired or already approved. Start linking again from the SubsRelay app.', 409)
    if (action === '/device/preview') return { name: t.name, platform: t.platform, code: t.display_code }
    if (p.mfa_cipher) await verifyOtp(sql, env, p, data.code)
    const [approved] = await sql`insert into commands(user_id,kind,ticket) values (${id},'approve',${t.id})
        on conflict(ticket) do nothing returning id`
    if (!approved) reject('This request has already been approved.', 409)
    return { accepted: true }
  }
  const mid = z.uuid().parse(data.id)
  const machines = await sql`select id,name,cloud_label,linked_at<=now()-interval '1 hour' as settled
    from relay.machines m where user_id=${id}
    and not exists(select 1 from revoked_access r where r.user_id=m.user_id and (r.machine_id is null or r.machine_id=m.id))`
  const target = machines.find((m) => m.id === mid)
  if (!target) reject('Machine unavailable.', 404)
  // Checked before the authenticator code so a refused move does not use up the code. Assigning a
  // freed address to another machine counts as a move.
  const reuses = async () => (await sql`select 1 from reused_address where user_id=${id}`).length > 0
  if (action === '/move' && !target.settled && (data.from !== undefined || (await reuses())))
    reject(
      'This machine was linked less than an hour ago. A Cloud address can move to it an hour after linking.',
      409,
    )
  if (p.mfa_cipher) await verifyOtp(sql, env, p, data.code)
  if (action === '/remove') {
    await sql`update commands set canceled_at=now() where user_id=${id} and kind in ('assign','move')
      and (machine_id=${mid} or source_id=${mid}) and not exists(select 1 from relay.receipts r where r.command_id=commands.id)`
    await sql`insert into commands(user_id,kind,machine_id) values(${id},'remove',${mid})`
    return { accepted: true }
  }
  if (action !== '/move') reject('Unknown action.', 404)
  if (!hasCloud(p.plan) || !p.cloud_invited_at) reject('An invited Cloud or Business plan is required.', 403)
  if (target.cloud_label) reject('This machine already holds an address.', 409)
  const [pending] =
    await sql`select 1 from pending_commands where user_id=${id} and kind in ('move','assign','remove') limit 1`
  if (pending) reject('Wait for your current machine change to finish.', 409)
  const active = machines.filter((m) => m.cloud_label)
  const from = data.from === undefined ? null : z.uuid().parse(data.from)
  if (from && !active.some((m) => m.id === from)) reject('Select an existing Cloud machine.')
  if (!from && active.length >= p.seats) reject('Choose a Cloud address to move.', 409)
  // A move is applied as soon as Go confirms it; the email for it is sent from Go's receipt.
  await sql`insert into commands(user_id,kind,machine_id,source_id)
    values(${id},${from ? 'move' : 'assign'},${mid},${from})`
  return { accepted: true }
}
