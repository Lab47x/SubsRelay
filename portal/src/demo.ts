import {
  hasCloud,
  nameError,
  suffix,
  type Account,
  type AdminOverview,
  type State,
  type Plan,
} from './shared'
import type { Input } from './client'

// Browser-only tutorial, excluded by Vite in production. Never store a password.
const store = 'subsrelay.preview.v2'
const later = (ms: number) => new Date(Date.now() + ms).toISOString()
const day = 86400000
function example(): Account {
  return {
    handle: 'abu-4821',
    email: 'abu@example.com',
    plan: 'cloud',
    seats: 1,
    invited: true,
    mfa: false,
    billed: true,
    waiting: false,
    cloudDomain: 'relay.example',
    admin: true,
    moves: [],
    machines: [
      {
        id: '1',
        name: 'Studio Mac',
        platform: 'darwin/arm64',
        online: true,
        lastSeen: later(-28000),
        linkedAt: later(-30 * day),
        cloud: true,
      },
      {
        id: '2',
        name: 'Home server',
        platform: 'linux/amd64',
        online: true,
        lastSeen: later(-93000),
        linkedAt: later(-12 * day),
        cloud: false,
      },
      {
        id: '3',
        name: 'Travel laptop',
        platform: 'windows/amd64',
        online: false,
        lastSeen: later(-day),
        linkedAt: later(-20 * day),
        cloud: false,
      },
    ],
  }
}
// Made-up accounts for the admin page in the local demo.
function overview(): AdminOverview {
  const user = (
    email: string,
    handle: string | null,
    days: number,
    more: Partial<AdminOverview['users'][0]>,
  ) => ({
    email,
    handle,
    plan: handle ? ('free' as Plan) : null,
    verified: true,
    locked: false,
    mfa: false,
    methods: ['credential'],
    machines: 0,
    signedUp: later(-days * day),
    lastCheckIn: null,
    lastSignIn: null,
    ...more,
  })
  return {
    totals: {
      users: 5,
      verified: 4,
      newUsers: 3,
      active: 2,
      machines: 5,
      online: 3,
      waitlist: 3,
      newWaitlist: 2,
    },
    users: [
      user('sam@example.com', null, 0.2, { verified: false }),
      user('lee@example.com', 'lee-2210', 1, {
        methods: ['github'],
        machines: 1,
        lastCheckIn: later(-3600000),
      }),
      user('ana@example.com', 'ana-7314', 4, { methods: ['google'], lastSignIn: later(-2 * day) }),
      user('kai@example.com', 'kai-0577', 12, { machines: 1, lastCheckIn: later(-20 * day) }),
      user('abu@example.com', 'abu-4821', 30, {
        plan: 'cloud',
        mfa: true,
        machines: 3,
        lastCheckIn: later(-28000),
        lastSignIn: later(0),
      }),
    ],
    waitlist: [
      { email: 'mia@example.com', joined: later(-day) },
      { email: 'ola@example.com', joined: later(-3 * day) },
      { email: 'raj@example.com', joined: later(-9 * day) },
    ],
  }
}
export async function demo(path: string, body: Input = {}) {
  // The demo shows every sign-in button, as a portal with all of them set up would.
  const guest: State = { stage: 'guest', providers: ['google', 'github'] }
  let state: State = JSON.parse(localStorage.getItem(store) || JSON.stringify(guest))
  if (state.stage === 'guest') state = guest
  const save = (s: State) => {
    localStorage.setItem(store, JSON.stringify(s))
    return s
  }
  const otp = () => {
    if (body.code !== '123456') throw Error('Use 123456 in the local demo.')
  }
  if (path === '/waitlist') {
    localStorage.setItem('preview.waiting', 'yes')
    if (state.stage === 'active') {
      state.account.waiting = true
      save(state)
    }
    return {}
  }
  if (path === '/recover') {
    // In the local demo, /recover#used stands for a link that was already used or has expired.
    if (body.token === 'used')
      throw Object.assign(Error('This link has expired or has already been used.'), { status: 400 })
    return { ok: true, locked: false }
  }
  if (path === '/auth/sign-out') return save(guest)
  if (path === '/auth/sign-in/email' || path === '/auth/sign-in/social' || path === '/demo')
    return save({ stage: 'active', account: example() })
  if (path === '/auth/sign-up/email') return save({ stage: 'setup' })
  if (path.startsWith('/auth/')) return {}
  if (path === '/profile' && state.stage === 'setup') {
    const name = String(body.name),
      error = nameError(name)
    if (error) throw Error(error)
    return save({
      stage: 'active',
      account: {
        ...example(),
        handle: name + '-' + suffix(),
        email: 'you@example.com',
        machines: [],
        invited: false,
        billed: false,
        plan: 'free',
        admin: false,
      },
    })
  }
  if (state.stage !== 'active') return state
  const a = state.account
  // Pretend the machine service confirms a move a few seconds after the request.
  for (const m of a.moves.filter((m) => Date.parse(m.requested) + 3000 <= Date.now())) {
    for (const item of a.machines)
      if (item.id === m.target || item.id === m.from) item.cloud = item.id === m.target
    a.moves = a.moves.filter((o) => o !== m)
  }
  if (path === '/session') return save(state)
  if (path === '/device/preview') return { name: 'New laptop', platform: 'darwin/arm64', code: 'K7QM-3XPD' }
  if (path === '/device/approve') {
    if (a.mfa) otp()
    a.machines.push({
      id: crypto.randomUUID(),
      name: 'New laptop',
      platform: 'darwin/arm64',
      lastSeen: later(0),
      linkedAt: later(0),
      online: false, // until SubsRelay starts there and checks in
      cloud: false,
    })
  }
  if (path === '/remove') {
    if (a.mfa) otp()
    a.machines = a.machines.filter((m) => m.id !== body.id)
    a.moves = a.moves.filter((m) => m.target !== body.id && m.from !== body.id)
  }
  if (path === '/move') {
    if (a.mfa) otp()
    const target = a.machines.find((m) => m.id === body.id)!
    if (body.from && Date.parse(target.linkedAt) + 3600000 > Date.now())
      throw Error(
        'This machine was linked less than an hour ago. A Cloud address can move to it an hour after linking.',
      )
    if (body.from) a.moves.push({ target: target.id, from: String(body.from), requested: later(0) })
    else a.machines.find((m) => m.id === body.id)!.cloud = true
  }
  if (path === '/admin') {
    if (!a.mfa) throw Error('Add an authenticator app under Security to open the admin page.')
    return overview()
  }
  // A key apps accept, so the QR code scans; the demo checks only for 123456.
  if (path === '/mfa/setup') return { secret: 'DEMODEMODEMODEMODEMODEMODEMODEMO' }
  if (path === '/mfa/enable' || path === '/mfa/disable') {
    otp()
    a.mfa = path === '/mfa/enable'
  }
  if (path === '/invite') {
    if (body.invite !== 'DEMO-CLOUD') throw Error('Use DEMO-CLOUD for the local preview.')
    a.invited = true
  }
  if (path === '/billing/checkout') {
    a.plan = body.plan as Plan
    a.billed = a.plan !== 'free'
    a.seats = Number(body.seats || 1)
    if (!hasCloud(a.plan)) {
      a.machines.forEach((m) => (m.cloud = false))
      a.moves = []
    }
    save(state)
    return { url: '/billing?demo=1' }
  }
  if (path === '/billing/manage')
    throw Error('Stripe is disabled in this browser demo. Choose a plan below to simulate a change.')
  return save(state)
}
