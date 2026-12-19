import { test, before, after } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { PGlite } from '@electric-sql/pglite'
import { drizzle } from 'drizzle-orm/pglite'
import type { Sql } from 'postgres'
import {
  createProfile,
  device,
  joinWaitlist,
  sessionState,
  profile,
  redeem,
  redeemInvite,
  waitlistMailPerHour,
} from '../server/accounts'
import { createAuth, startMfa, mfaAction, verifyOtp, verified } from '../server/auth'
import { type Env, hash, limit } from '../server/core'
import { adminOverview, isAdmin } from '../server/admin'
import { processMail, recover, sendNow } from '../server/mail'
import { createOTP } from '@better-auth/utils/otp'
import { base32 } from '@better-auth/utils/base32'
import * as schema from '../server/schema'

const db = new PGlite()
const env = {
  PORTAL_ORIGIN: 'https://portal.subsrelay.com',
  SITE_ORIGIN: 'https://subsrelay.com',
  DOCS_ORIGIN: 'https://docs.subsrelay.com',
  CLOUD_DOMAIN: 'relay.example',
  BETTER_AUTH_SECRET: crypto.randomUUID(),
  MFA_SECRET: crypto.randomUUID(),
  MAIL_FROM: 'SubsRelay <test@example.com>',
  RESEND_API_KEY: 'test',
} as Env
const id = { id: 'alice', sessionId: 's1', email: 'alice@example.com' }
const one = crypto.randomUUID(),
  two = crypto.randomUUID(),
  other = crypto.randomUUID()
function tag(executor: Pick<PGlite, 'query'>) {
  return async (parts: TemplateStringsArray, ...values: unknown[]) => {
    const text = parts.reduce((s, part, i) => s + (i ? '$' + i : '') + part, '')
    return (await executor.query(text, values)).rows
  }
}
const sql = Object.assign(tag(db), {
  begin: (fn: (t: unknown) => Promise<unknown>) => db.transaction((t) => fn(tag(t))),
}) as unknown as Sql
async function count(source: string) {
  return (await db.query('select count(*)::int n from ' + source)).rows[0] as { n: number }
}
before(async () => {
  for (const name of ['001-portal', '002-relay-contract', '003-bridge', '004-machine-service'])
    await db.exec(await readFile('../db/' + name + '.sql', 'utf8'))
  await db.exec(`insert into "user"(id,email,name) values ('alice','alice@example.com','Alice'),('bob','bob@example.com','Bob');
    insert into "session"(id,"userId",token,"expiresAt") values('s1','alice','x',now()+interval '1 day');
    insert into relay.machines(id,user_id,name,platform,online,last_seen,linked_at,cloud_label) values
    ('${one}','alice','Work','Linux',true,now(),now()-interval '30 days','alice-0101'),
    ('${two}','alice','Home','Linux',true,now(),now()-interval '2 days',null),
    ('${other}','bob','Other','Linux',true,now(),now()-interval '2 days',null);`)
})
after(() => db.close())

test('email sign-up sends verification and returns a verified host-only session', async (t) => {
  const messages: string[] = []
  t.mock.method(globalThis, 'fetch', async (_url: unknown, opts: { body: string }) => {
    messages.push(JSON.parse(opts.body).text)
    return new Response('{}')
  })
  const auth = createAuth(env, drizzle(db, { schema }))
  const base = env.PORTAL_ORIGIN
  const response = await auth.handler(
    new Request(base + '/api/auth/sign-up/email', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Origin: base },
      body: JSON.stringify({
        email: 'test@example.com',
        password: 'Aa7!'.repeat(3), // The shortest valid password, including symbols.
        name: 'tester',
        callbackURL: base + '/machines',
      }),
    }),
  )
  assert.equal(response.status, 200, await response.text())
  assert.equal(messages.length, 1)
  const url = messages[0].match(/https:\/\/portal\.subsrelay\.com\/api\/auth\/verify-email\S+/)?.[0]
  assert.ok(url)
  const verified = await auth.handler(new Request(url))
  assert.equal(verified.status, 302)
  const cookie = verified.headers.get('set-cookie')!
  assert.match(cookie, /HttpOnly/i)
  assert.match(cookie, /Secure/i)
  assert.doesNotMatch(cookie, /Domain=/i)
  const session = await auth.api.getSession({ headers: new Headers({ cookie }) })
  assert.equal(session?.user.emailVerified, true)
  assert.equal(session?.user.name, 'tester')
})
test('release protection, reserved names and transactional onboarding', async () => {
  assert.equal((await sessionState(sql, env, id)).stage, 'setup')
  await assert.rejects(createProfile(sql, id, 'sup-port'), /reserved/)
  const result = await createProfile(sql, id, 'alice')
  assert.match(result.handle, /^alice-\d{4}$/)
  await assert.rejects(createProfile(sql, id, 'again'), /already/)
  await db.exec(`update profiles set handle='alice-0101' where user_id='alice'`)
  if (result.handle !== 'alice-0101') {
    const res = await db.query(
      `select 1 from released_handles where locked_until>now()+interval '5 months 29 days'`,
    )
    assert.equal(res.rows.length, 1)
    await assert.rejects(sql`insert into profiles(user_id,handle) values('bob',${result.handle})`, /reserved/)
  }
  await sql`insert into profiles(user_id,handle) values('bob','bob-1111')`
  assert.equal((await sessionState(sql, env, id)).account?.machines.length, 2)
})
test('invite is email-bound, unexpired and single use', async () => {
  const code = 'example-code'
  await sql`insert into invitations(email,code_hash,expires_at) values(${id.email},${await hash(code)},now()+interval '1 day')`
  await assert.rejects(redeem(sql, { ...id, email: 'bob@example.com' }, code))
  await redeem(sql, id, code)
  await assert.rejects(redeem(sql, id, code))
  await sql`update profiles set plan='cloud' where user_id='alice'`
})
test('device approval consumes one ticket and leaves the Go rows untouched', async () => {
  const key = crypto.randomUUID(),
    ticket = crypto.randomUUID()
  await sql`insert into relay.link_tickets values(${key},${await hash(ticket)},'123 456','Laptop','Windows',now()+interval '4 minutes',null)`
  const p = await profile(sql, id)
  assert.equal((await device(sql, env, p, '/device/preview', { ticket })).code, '123 456')
  await device(sql, env, p, '/device/approve', { ticket })
  await assert.rejects(device(sql, env, p, '/device/approve', { ticket }), /already/)
  assert.equal((await count('relay.machines')).n, 3)
  assert.equal((await count("ready_commands where kind='approve'")).n, 1)
})
test('a move cannot target another account or a machine linked less than an hour ago', async () => {
  const p = await profile(sql, id)
  await assert.rejects(device(sql, env, p, '/move', { id: other, from: one }), /unavailable/)
  await assert.rejects(device(sql, env, p, '/move', { id: two }), /Choose/)
  await sql`update relay.machines set linked_at=now()-interval '59 minutes' where id=${two}`
  await assert.rejects(device(sql, env, p, '/move', { id: two, from: one }), /less than an hour/)
  await sql`update relay.machines set linked_at=now()-interval '2 days' where id=${two}`
  await device(sql, env, p, '/move', { id: two, from: one })
  assert.equal((await count("ready_commands where kind='move'")).n, 1)
  // Go only sees a move once its target has been linked for an hour, even if a command slips through.
  await sql`update relay.machines set linked_at=now() where id=${two}`
  assert.equal((await count("ready_commands where kind='move'")).n, 0)
  await sql`update relay.machines set linked_at=now()-interval '2 days' where id=${two}`
  await assert.rejects(device(sql, env, p, '/move', { id: two, from: one }), /Wait/)
  await assert.rejects(sql`update commands set source_id=machine_id where kind='move'`, /check constraint/)
})
test('Cloud labels are a username or machine.username, as ADR 0005 says', async () => {
  for (const label of ['studio.alice-0101', 'a1.alice-0101'])
    await sql`update relay.machines set cloud_label=${label} where id=${other}`
  for (const label of [
    'a.b.alice-0101',
    '.alice-0101',
    'studio..alice-0101',
    '-x.alice-0101',
    'Studio.alice-0101',
  ])
    await assert.rejects(
      sql`update relay.machines set cloud_label=${label} where id=${other}`,
      /check constraint/,
    )
  await sql`update relay.machines set cloud_label=null where id=${other}`
})
test('assigning a freed Cloud address to a new machine waits an hour, like a move', async () => {
  const [old, first, next] = [crypto.randomUUID(), crypto.randomUUID(), crypto.randomUUID()]
  await db.exec(`insert into "user"(id,email,name) values ('carol','carol@example.com','Carol');
    insert into profiles(user_id,handle,plan,cloud_invited_at) values('carol','carol-2222','cloud',now());
    insert into relay.machines(id,user_id,name,platform,online,last_seen,linked_at,cloud_label) values
    ('${old}','carol','Old','Linux',true,now(),now()-interval '30 days',null),
    ('${first}','carol','First','Linux',true,now(),now()-interval '59 minutes',null);`)
  const p = await profile(sql, { id: 'carol', sessionId: 's3', email: 'carol@example.com' })
  const ready = async () => (await count("ready_commands where user_id='carol' and kind='assign'")).n
  // An account's first address goes to a new machine at once.
  await device(sql, env, p, '/move', { id: first })
  assert.equal(await ready(), 1)
  const [assign] = await sql`select id from commands where user_id='carol' and kind='assign'`
  await sql`insert into relay.receipts(command_id,successful,machine_id) values(${assign.id},true,${first})`
  await sql`update relay.machines set cloud_label='carol-2222' where id=${first}`
  // Removing that machine frees the address.
  await device(sql, env, p, '/remove', { id: first })
  const [remove] = await sql`select id from commands where user_id='carol' and kind='remove'`
  await sql`insert into relay.receipts(command_id,successful,machine_id) values(${remove.id},true,${first})`
  await sql`delete from relay.machines where id=${first}`
  await sql`insert into relay.machines(id,user_id,name,platform,online,last_seen,linked_at,cloud_label)
    values(${next},'carol','Next','Linux',true,now(),now()-interval '59 minutes',null)`
  await assert.rejects(device(sql, env, p, '/move', { id: next }), /less than an hour/)
  // Go does not see such an assign until the machine has been linked for an hour.
  await sql`insert into commands(user_id,kind,machine_id) values('carol','assign',${next})`
  assert.equal(await ready(), 0)
  await sql`update relay.machines set linked_at=now()-interval '61 minutes' where id=${next}`
  assert.equal(await ready(), 1)
  await sql`update commands set canceled_at=now() where user_id='carol' and kind='assign' and machine_id=${next}`
  // A machine linked long ago can take the freed address at once.
  await device(sql, env, p, '/move', { id: old })
  assert.equal(await ready(), 1)
})
test('authenticator enrollment, session binding and replay prevention', async () => {
  const { secret } = await startMfa(sql, env, id)
  const code = await createOTP(base32.decode(secret)).totp()
  const p = await profile(sql, id)
  assert.notEqual(p.mfa_pending, secret)
  await mfaAction(sql, env, id, p, 'enable', code)
  assert.equal(await verified(sql, id), true)
  const active = await profile(sql, id)
  assert.equal((await sessionState(sql, env, { ...id, sessionId: 'other' })).stage, 'challenge')
  await assert.rejects(verifyOtp(sql, env, active, code), /already used/)
  await assert.rejects(device(sql, env, active, '/remove', { id: two }), /authenticator/)
  await assert.rejects(device(sql, env, active, '/move', { id: two, from: one }), /authenticator/)
})
test('security links revoke sessions, issue a denial, cancel pending moves and cannot be replayed', async (t) => {
  const outbox: { subject: string; text: string }[] = []
  t.mock.method(globalThis, 'fetch', async (_url: unknown, opts: { body: string }) => {
    outbox.push(JSON.parse(opts.body))
    return new Response('{}')
  })
  // Go confirms the earlier link approval as machine two, which also has a move pending.
  const [approve] = await sql`select id from commands where kind='approve'`
  await sql`insert into relay.receipts(command_id,successful,machine_id) values(${approve.id},true,${two})`
  await processMail(sql, env)
  await processMail(sql, env)
  const notices = outbox.filter((m) => m.subject === 'New machine linked to your SubsRelay account')
  assert.equal(notices.length, 1)
  const token = notices[0].text.split('#').at(-1)!
  assert.match(notices[0].text, /Review machines: https:\/\/portal\.subsrelay\.com\/machines/)
  assert.deepEqual(await recover(sql, token), { locked: false })
  assert.equal((await count('revoked_access')).n, 1)
  assert.equal((await count("ready_commands where kind='move'")).n, 0)
  assert.equal((await count('"session" where id=\'s1\'')).n, 0)
  await assert.rejects(recover(sql, token), /already/)
})
test('a welcome security link locks the account, and the portal then says so instead of failing', async (t) => {
  const outbox: { subject: string; text: string }[] = []
  t.mock.method(globalThis, 'fetch', async (_url: unknown, opts: { body: string }) => {
    outbox.push(JSON.parse(opts.body))
    return new Response('{}')
  })
  const lena = { id: 'lena', sessionId: 's8', email: 'lena@example.com' }
  await sql`insert into "user"(id,email,name) values ('lena','lena@example.com','Lena')`
  await createProfile(sql, lena, 'lena')
  await sendNow(sql, env, 'lena')
  const welcome = outbox.find((m) => m.subject === 'Welcome to SubsRelay')!
  assert.match(welcome.text, /Install the SubsRelay app: https:\/\/docs\.subsrelay\.com\/install/)
  assert.match(welcome.text, /your username is lena-\d{4}\./)
  assert.deepEqual(await recover(sql, welcome.text.match(/\/recover#(\S+)/)![1]), { locked: true })
  assert.deepEqual(await sessionState(sql, env, lena), { stage: 'locked' })
  await assert.rejects(profile(sql, lena), /locked/)
})
test('only a new waitlist address gets a confirmation, and at most a capped number an hour', async () => {
  assert.equal(await joinWaitlist(sql, 'first@example.com'), true)
  assert.equal(await joinWaitlist(sql, 'first@example.com'), false)
  for (let i = 1; i < waitlistMailPerHour; i++)
    assert.equal(await joinWaitlist(sql, 'person' + i + '@example.com'), true)
  // Past the cap the address still joins, without an email.
  assert.equal(await joinWaitlist(sql, 'late@example.com'), false)
  assert.equal((await count("waitlist where email='late@example.com'")).n, 1)
  await db.exec('delete from waitlist')
})
test('database-backed request limits persist between calls', async () => {
  await limit(sql, 'test', 1)
  await assert.rejects(limit(sql, 'test', 1), /Too many/)
})

test('Stripe reconciliation is idempotent and uses current subscription state', async (t) => {
  const { default: Stripe } = await import('stripe')
  const { webhook } = await import('../server/billing')
  const cfg = {
    ...env,
    STRIPE_SECRET_KEY: 'sk_test_fake',
    STRIPE_CLOUD_PRICE: 'price_a',
    STRIPE_WEBHOOK_SECRET: 'whsec_test',
  }
  const stripe = new Stripe(cfg.STRIPE_SECRET_KEY)
  const send = async (id: string) => {
    const payload = JSON.stringify({
      id,
      type: 'customer.subscription.updated',
      data: { object: { customer: 'cus_1' } },
    })
    const sig = stripe.webhooks.generateTestHeaderString({ payload, secret: cfg.STRIPE_WEBHOOK_SECRET })
    await webhook(sql, cfg, payload, sig)
  }
  await sql`update profiles set stripe_customer='cus_1',cloud_invited_at=now() where user_id='bob'`
  let reads = 0
  t.mock.method(globalThis, 'fetch', async () => {
    reads++
    const sub = {
      status: reads === 1 ? 'active' : 'canceled',
      id: 'sub_1',
      metadata: { account: 'bob' },
      items: { data: [{ price: { id: 'price_a' }, quantity: 1 }] },
    }
    return new Response(JSON.stringify({ object: 'list', data: [sub] }), {
      headers: { 'content-type': 'application/json' },
    })
  })
  await send('evt_1')
  await send('evt_1')
  assert.equal(reads, 1)
  assert.equal((await profile(sql, { ...id, id: 'bob' })).plan, 'cloud')
  await send('evt_2')
  assert.equal((await profile(sql, { ...id, id: 'bob' })).plan, 'free')
})
test('new email goes out at once, and a removed machine disappears straight away', async (t) => {
  const outbox: { to: string[]; subject: string }[] = []
  t.mock.method(globalThis, 'fetch', async (_url: unknown, opts: { body: string }) => {
    outbox.push(JSON.parse(opts.body))
    return new Response('{}')
  })
  const dave = { id: 'dave', sessionId: 's4', email: 'dave@example.com' }
  await sql`insert into "user"(id,email,name) values ('dave','dave@example.com','Dave')`
  await createProfile(sql, dave, 'dave')
  await sendNow(sql, env, 'dave')
  await sendNow(sql, env, 'dave')
  assert.deepEqual(
    outbox.map((m) => [m.to[0], m.subject]),
    [['dave@example.com', 'Welcome to SubsRelay']],
  )
  // A machine is gone from the account page as soon as its removal is requested, and Free links any number.
  const [old, laptop] = [crypto.randomUUID(), crypto.randomUUID()]
  await sql`insert into relay.machines(id,user_id,name,platform,online,last_seen,linked_at)
    values(${old},'dave','Old','Linux',true,now(),now()-interval '3 days')`
  const p = await profile(sql, dave)
  const key = crypto.randomUUID(),
    ticket = crypto.randomUUID()
  await sql`insert into relay.link_tickets values(${key},${await hash(ticket)},'654 321','Laptop','macOS',now()+interval '4 minutes',null)`
  await device(sql, env, p, '/remove', { id: old })
  assert.deepEqual((await sessionState(sql, env, dave)).account?.machines, [])
  await device(sql, env, p, '/device/approve', { ticket })
  // The machine service confirms the link a moment later, when agid asks; the alert follows at once.
  setTimeout(async () => {
    const [approve] = await sql`select id from commands where user_id='dave' and kind='approve'`
    await sql`insert into relay.machines(id,user_id,name,platform,online,last_seen,linked_at)
      values(${laptop},'dave','Laptop','macOS',true,now(),now())`
    await sql`insert into relay.receipts(command_id,successful,machine_id) values(${approve.id},true,${laptop})`
  }, 30)
  await sendNow(sql, env, 'dave', { waitForGo: true, every: 10, tries: 100 })
  assert.deepEqual(
    outbox.map((m) => m.subject),
    ['Welcome to SubsRelay', 'New machine linked to your SubsRelay account'],
  )
})
test('one hourly run sends a backlog bigger than a batch, and stops after a batch that all fails', async (t) => {
  let status = 200,
    calls = 0
  t.mock.method(globalThis, 'fetch', async () => {
    calls++
    return new Response('{}', { status })
  })
  t.mock.method(console, 'error', () => {})
  // Earlier tests may have left email due; send it first so the counts below are this test's own.
  await processMail(sql, env)
  await db.exec(`insert into "user"(id,email,name) select 'bulk-'||i,'bulk-'||i||'@example.com','Bulk' from generate_series(1000,1024) i;
    insert into profiles(user_id,handle) select 'bulk-'||i,'bulk-'||i from generate_series(1000,1024) i;
    insert into mail_queue(event_key,user_id,kind) select 'welcome:bulk-'||i,'bulk-'||i,'welcome' from generate_series(1000,1024) i;`)
  const unsent = async () => (await count(`mail_queue where user_id like 'bulk-%' and sent_at is null`)).n
  calls = 0
  await processMail(sql, env)
  assert.equal(calls, 25)
  assert.equal(await unsent(), 0)
  // With Resend down and no Cloudflare binding, the run gives up after one batch and leaves the rest due.
  await db.exec(`update mail_queue set sent_at=null,next_attempt=now() where user_id like 'bulk-%'`)
  status = 500
  calls = 0
  await processMail(sql, env)
  assert.equal(calls, 10)
  assert.equal(await unsent(), 25)
})
test('Cloud and Business cannot be bought while Cloud is coming soon', async () => {
  const { billing } = await import('../server/billing')
  const cfg = {
    ...env,
    STRIPE_SECRET_KEY: 'sk_test_fake',
    STRIPE_PORTAL_CONFIG: 'bpc_test',
    STRIPE_BETA_PORTAL_CONFIG: 'bpc_test',
    STRIPE_CLOUD_PRICE: 'price_c',
    STRIPE_BUSINESS_PRICE: 'price_b',
  }
  // Even an account holding a Cloud invitation is refused before Stripe is called.
  await sql`update profiles set cloud_invited_at=now() where user_id='bob'`
  const bob = await profile(sql, { ...id, id: 'bob' })
  for (const input of [{ plan: 'cloud' }, { plan: 'business', seats: 2 }])
    await assert.rejects(billing(sql, cfg, { ...id, id: 'bob' }, bob, input, false), /coming soon/)
})
test('the portal refuses Cloud invitations while Cloud is closed', async () => {
  const code = 'closed-cloud-code'
  await sql`insert into invitations(email,code_hash,expires_at) values(${id.email},${await hash(code)},now()+interval '1 day')`
  await assert.rejects(redeemInvite(sql, id, code), /coming soon/)
  const [row] = await sql`select redeemed_at from invitations where code_hash=${await hash(code)}`
  assert.equal(row.redeemed_at, null)
})
test('Free links any number of machines', async () => {
  const erin = { id: 'erin', sessionId: 's5', email: 'erin@example.com' }
  await sql`insert into "user"(id,email,name) values ('erin','erin@example.com','Erin')`
  await createProfile(sql, erin, 'erin')
  for (const name of ['Desk', 'Laptop'])
    await sql`insert into relay.machines(id,user_id,name,platform,online,last_seen,linked_at)
      values(${crypto.randomUUID()},'erin',${name},'Linux',true,now(),now()-interval '3 days')`
  const p = await profile(sql, erin)
  assert.equal(p.plan, 'free')
  const ticket = crypto.randomUUID()
  await sql`insert into relay.link_tickets values(${crypto.randomUUID()},${await hash(ticket)},'111 222','Studio','macOS',now()+interval '4 minutes',null)`
  await device(sql, env, p, '/device/approve', { ticket })
  assert.equal((await count(`commands where user_id='erin' and kind='approve'`)).n, 1)
})
test('only a listed admin with an authenticator gets the admin overview, and it counts live machines', async () => {
  const olga = { id: 'olga', sessionId: 's9', email: 'olga@example.com' }
  await sql`insert into "user"(id,email,name,"emailVerified") values ('olga','olga@example.com','Olga',true)`
  await sql`insert into "session"(id,"userId",token,"expiresAt") values ('s9','olga','olga-token',now()+interval '1 day')`
  await createProfile(sql, olga, 'olga')
  const admins = { ...env, ADMIN_USERS: ' someone-else , olga ' }
  assert.equal(isAdmin(admins, 'olga'), true)
  assert.equal(isAdmin({ ADMIN_USERS: '' }, ''), false)
  assert.equal((await sessionState(sql, admins, olga)).account?.admin, true)
  assert.equal((await sessionState(sql, env, olga)).account?.admin, false)
  // Not listed: the action doesn't exist. Listed without an authenticator: set one up first.
  await assert.rejects(adminOverview(sql, env, olga, await profile(sql, olga)), /Unknown action/)
  await assert.rejects(adminOverview(sql, admins, olga, await profile(sql, olga)), /authenticator/)
  // With an authenticator, this session must also have entered its code.
  await sql`update profiles set mfa_cipher='cipher' where user_id='olga'`
  await assert.rejects(adminOverview(sql, admins, olga, await profile(sql, olga)), /Verify your sign-in/)
  await sql`insert into mfa_sessions(session_id,user_id) values ('s9','olga')`
  await sql`insert into waitlist(email,joined_at) values ('newest@example.com',now()+interval '1 minute')`
  const view = await adminOverview(sql, admins, olga, await profile(sql, olga))
  assert.equal(view.totals.users, (await count('"user"')).n)
  assert.equal(view.users.length, view.totals.users)
  const live = `relay.machines m where not exists(select 1 from revoked_access r
    where r.user_id=m.user_id and (r.machine_id is null or r.machine_id=m.id))`
  assert.equal(view.totals.machines, (await count(live)).n)
  for (const u of view.users) {
    const [row] = (await db.query('select id from "user" where email=$1', [u.email])).rows as { id: string }[]
    assert.equal(u.machines, (await count(live + " and m.user_id='" + row.id + "'")).n, u.email)
  }
  const me = view.users.find((u) => u.email === 'olga@example.com')!
  assert.match(me.handle!, /^olga-\d{4}$/)
  assert.deepEqual([me.plan, me.mfa, me.locked, me.verified, me.machines], ['free', true, false, true, 0])
  assert.equal(view.waitlist[0].email, 'newest@example.com')
  // Newest accounts first.
  const times = view.users.map((u) => Date.parse(u.signedUp))
  assert.deepEqual(
    times,
    [...times].sort((x, y) => y - x),
  )
  await db.exec("delete from waitlist where email='newest@example.com'")
})
