import { adminRows, type AdminOverview } from '../src/shared'
import { reject, type DB, type Env, type Identity, type Profile } from './core'
import { verified } from './auth'

// Whether this account may open the admin page. Admins are listed by user ID in ADMIN_USERS, so an
// email address or username alone never grants it.
export function isAdmin(env: Pick<Env, 'ADMIN_USERS'>, userId: string) {
  return (env.ADMIN_USERS ?? '')
    .split(',')
    .map((id) => id.trim())
    .filter(Boolean)
    .includes(userId)
}
// The admin page's figures and lists: every account with its plan, sign-in methods and machine
// activity, and the waitlist. Read-only. The page lists email addresses, so it needs an admin with
// an authenticator app whose code this session has entered. It checks all of that itself, so it
// stays safe wherever it is called from.
export async function adminOverview(sql: DB, env: Env, id: Identity, p: Profile): Promise<AdminOverview> {
  if (!isAdmin(env, id.id)) reject('Unknown action.', 404)
  if (!p.mfa_cipher) reject('Add an authenticator app under Security to open the admin page.', 403)
  if (!(await verified(sql, id))) reject('Verify your sign-in first.', 403)
  // Machines whose removal was requested are gone, as on the Machines page: live_machines leaves
  // out the ones in revoked_access.
  const [totals] =
    await sql`with live_machines as (select m.* from relay.machines m where not exists(select 1 from revoked_access r
      where r.user_id=m.user_id and (r.machine_id is null or r.machine_id=m.id)))
    select
    (select count(*) from "user")::int as users,
    (select count(*) from "user" where "emailVerified")::int as verified,
    (select count(*) from "user" where "createdAt">now()-interval '7 days')::int as new_users,
    (select count(distinct user_id) from live_machines where last_seen>now()-interval '7 days')::int as active,
    (select count(*) from live_machines)::int as machines,
    (select count(*) from live_machines where online)::int as online,
    (select count(*) from waitlist)::int as waitlist,
    (select count(*) from waitlist where joined_at>now()-interval '7 days')::int as new_waitlist`
  const users =
    await sql`with live_machines as (select m.* from relay.machines m where not exists(select 1 from revoked_access r
      where r.user_id=m.user_id and (r.machine_id is null or r.machine_id=m.id)))
    select u.email, u."emailVerified" as verified, u."createdAt" as signed_up,
      p.handle, p.plan, p.locked_at is not null as locked, p.mfa_cipher is not null as mfa,
      (select coalesce(array_agg(distinct a."providerId"), '{}') from account a where a."userId"=u.id) as methods,
      (select count(*) from live_machines m where m.user_id=u.id)::int as machines,
      (select max(m.last_seen) from live_machines m where m.user_id=u.id) as last_check_in,
      (select max(s."createdAt") from "session" s where s."userId"=u.id) as last_sign_in
    from "user" u left join profiles p on p.user_id=u.id
    order by u."createdAt" desc limit ${adminRows}`
  const waitlist = await sql`select email, joined_at from waitlist order by joined_at desc limit ${adminRows}`
  return {
    totals: {
      users: totals.users,
      verified: totals.verified,
      newUsers: totals.new_users,
      active: totals.active,
      machines: totals.machines,
      online: totals.online,
      waitlist: totals.waitlist,
      newWaitlist: totals.new_waitlist,
    },
    users: users.map((u) => ({
      email: u.email,
      handle: u.handle ?? null,
      plan: u.plan ?? null,
      verified: u.verified,
      locked: !!u.locked,
      mfa: !!u.mfa,
      methods: u.methods,
      machines: u.machines,
      signedUp: new Date(u.signed_up).toISOString(),
      lastCheckIn: u.last_check_in ? new Date(u.last_check_in).toISOString() : null,
      lastSignIn: u.last_sign_in ? new Date(u.last_sign_in).toISOString() : null,
    })),
    waitlist: waitlist.map((w) => ({ email: w.email, joined: new Date(w.joined_at).toISOString() })),
  }
}
