import { useState, useEffect, useCallback } from 'react'
import {
  ArrowRight,
  ArrowUpRight,
  Check,
  Cloud,
  CreditCard,
  Laptop,
  LockKeyhole,
  LogOut,
  Monitor,
  Plus,
  RefreshCw,
  Server,
  ShieldCheck,
  Trash2,
  Users,
} from 'lucide-react'
import { Brand, CopyButton, Alert, Modal, ThemeToggle, docUrl, web, setSignedIn, clearSignedIn } from './ui'
import {
  plans,
  planNames,
  hasCloud,
  cloudOpen,
  platformName,
  type Account,
  type Machine,
  type State,
  type Plan,
} from './shared'
import { request, preview } from './client'
import { destination, Entry, Finish, Gate, Otp, Recover, submit, useAction } from './Access'
import { Admin } from './Admin'
import { QrCode, otpauthUri } from './Qr'
import './portal.css'

const routes = [
  ['/machines', 'Machines', Monitor],
  ['/cloud', 'Cloud', Cloud],
  ['/billing', 'Billing', CreditCard],
  ['/security', 'Security', ShieldCheck],
  ['/admin', 'Admin', Users],
] as const
type Props = { a: Account; refresh: () => Promise<void> }
const params = () => new URLSearchParams(location.search)
const date = (iso: string) =>
  new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })
const address = (a: Account, m: Machine) => 'https://' + (m.label || a.handle) + '.' + a.cloudDomain + '/v1'

const pagePath = () => location.pathname.replace(/\/+$/, '') || '/'
// Moves between the portal's own pages without reloading, so the account stays on screen instead
// of "Opening your portal…" while it loads again. Sign-in, recovery and device links still load.
export function PortalApp() {
  const [path, setPath] = useState(pagePath)
  const [, setSearch] = useState(location.search)
  useEffect(() => {
    const sync = () => {
      setPath(pagePath())
      setSearch(location.search)
    }
    const click = (e: MouseEvent) => {
      if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
      const link = (e.target as Element | null)?.closest?.('a')
      if (!link || link.target || link.hasAttribute('download')) return
      const url = new URL(link.href, location.href)
      const next = url.pathname.replace(/\/+$/, '') || '/'
      if (url.origin !== location.origin || !routes.some(([p]) => p === next)) return
      e.preventDefault()
      if (url.href !== location.href) history.pushState(null, '', url.href)
      sync()
      scrollTo(0, 0)
    }
    addEventListener('popstate', sync)
    document.addEventListener('click', click)
    return () => {
      removeEventListener('popstate', sync)
      document.removeEventListener('click', click)
    }
  }, [])
  return <Portal path={path} />
}
export function Portal({ path }: { path: string }) {
  const [state, setState] = useState<State>(),
    [error, setError] = useState('')
  const action = useAction()
  const refresh = useCallback(async () => {
    try {
      const next = await request<State>('/session')
      if (next.stage === 'active') setSignedIn(next.account.handle, next.account.plan)
      else if (next.stage === 'guest') clearSignedIn()
      setState(next)
      setError('')
    } catch (e) {
      setError((e as Error).message)
    }
  }, [])
  useEffect(() => {
    if (path !== '/recover') void refresh()
  }, [refresh, path])
  // Signed-in pages name themselves in the tab; screens drawn by Gate do the same for theirs.
  useEffect(() => {
    const route = routes.find(([p]) => p === path)
    if (state?.stage === 'active' && route) document.title = route[1] + ' · SubsRelay'
  }, [state?.stage, path])
  useEffect(() => {
    if (state?.stage !== 'active') return
    if (['/sign-in', '/sign-up'].includes(path)) location.replace(destination(path))
    const id = setInterval(() => {
      if (!document.hidden) void refresh()
    }, 30000)
    return () => clearInterval(id)
  }, [state?.stage, path, refresh])
  const signOut = () =>
    action.run(async () => {
      await request('/auth/sign-out', {})
      clearSignedIn()
      location.assign('/sign-in')
    })
  if (path === '/recover') return <Recover />
  if (path === '/reset' || path === '/forgot' || state?.stage === 'guest')
    return <Entry path={path} providers={(state?.stage === 'guest' && state.providers) || []} />
  if (state?.stage === 'locked')
    return (
      <Gate
        title="Account locked"
        description="Someone used the “This wasn’t me” link in this account’s welcome email, so we locked the account and blocked its machines. If the account is yours, email support from its address to get it back."
      >
        <div className="stack">
          <a className="button" href="mailto:support@subsrelay.com">
            Email support@subsrelay.com
          </a>
          <button type="button" className="inline-link" disabled={action.busy} onClick={signOut}>
            Sign out
          </button>
        </div>
      </Gate>
    )
  if (!state || error)
    return (
      <Gate title={error ? 'Portal unavailable' : 'Opening your portal…'}>
        {error && (
          <div className="stack">
            <Alert error={error} />
            <button className="button" onClick={refresh}>
              Try again
            </button>
            <button type="button" className="inline-link" disabled={action.busy} onClick={signOut}>
              Sign out
            </button>
          </div>
        )}
      </Gate>
    )
  if (state.stage !== 'active')
    return <Finish path={path} proposed={state.proposed} challenge={state.stage === 'challenge'} />
  const a = state.account,
    props = { a, refresh }
  if (path === '/device') return <Device {...props} />
  // The admin page is listed only for admins; anyone else who opens it sees "Page not available" and
  // a link to their machines. The server's 404 is what guards it.
  const visible = routes.filter(([p]) => p !== '/admin' || a.admin)
  const current = visible.find(([p]) => p === path)
  if (!current)
    return (
      <Gate title={path === '/admin' ? 'Page not available' : 'Opening your portal…'}>
        {path === '/admin' ? (
          <a className="button dark" href="/machines">
            Go to your machines
          </a>
        ) : (
          <span />
        )}
      </Gate>
    )
  return (
    <div className="portal">
      <a className="skip" href="#main">
        Skip to content
      </a>
      <header>
        <div className="wrap">
          <Brand />
          <span className="portal-label">Portal</span>
          <div className="who">
            <span className="avatar">{a.handle.slice(0, 2).toUpperCase()}</span>
            {a.handle}
          </div>
          <ThemeToggle />
          <button
            className="icon"
            title="Sign out"
            aria-label="Sign out"
            disabled={action.busy}
            onClick={signOut}
          >
            <LogOut size={18} />
          </button>
        </div>
      </header>
      <div className="workspace wrap">
        <aside>
          <nav aria-label="Portal">
            {visible.map(([url, title, Icon]) => (
              <a key={url} href={url} aria-current={url === path ? 'page' : undefined}>
                <Icon size={18} />
                {title}
              </a>
            ))}
          </nav>
          <a className="docs-out" href={docUrl()}>
            Documentation <ArrowUpRight size={15} />
          </a>
        </aside>
        <main id="main">
          {preview && (
            <div className="preview-note">
              Local demo · Changes stay in this browser. No payments or email.
            </div>
          )}
          {action.alerts}
          <div className="page-title">
            <h1>{current[1]}</h1>
            <span className="badge">{plans[a.plan].name}</span>
          </div>
          {path === '/machines' ? (
            <Machines {...props} />
          ) : path === '/billing' ? (
            <Billing {...props} />
          ) : path === '/cloud' ? (
            <CloudAccess {...props} />
          ) : path === '/admin' ? (
            <Admin />
          ) : (
            <Security {...props} />
          )}
        </main>
      </div>
    </div>
  )
}

function Device({ a }: Props) {
  const [device, setDevice] = useState<{ name: string; platform: string; code: string }>(),
    [done, setDone] = useState(false)
  const ticket = params().get('ticket') || ''
  const action = useAction()
  useEffect(() => {
    void action.run(async () => setDevice(await request('/device/preview', { ticket })))
  }, [ticket])
  return (
    <Gate
      title={done ? 'Machine approved' : 'Link this machine?'}
      description={
        done
          ? 'Return to SubsRelay on your computer to finish connecting. SubsRelay delivers the token directly to the app there.'
          : 'Check that this code matches the one SubsRelay shows on your computer. Only link a machine you control.'
      }
    >
      {done ? (
        <a className="button dark" href="/machines">
          View machines
        </a>
      ) : (
        <form
          className="stack"
          onSubmit={submit((data) =>
            action.run(async () => {
              await request('/device/approve', { ticket, ...data })
              setDone(true)
            }),
          )}
        >
          {device && (
            <>
              <div className="device-info">
                <Monitor />
                <strong>{device.name}</strong>
                <small>
                  {platformName(device.platform)} · {a.handle}
                </small>
                <code>{device.code}</code>
              </div>
              {a.mfa && <Otp />}
            </>
          )}
          {action.alerts}
          <button className="button primary" disabled={action.busy || !device}>
            <Check size={17} /> Link this machine
          </button>
          <a href="/machines" className="button">
            Cancel
          </a>
        </form>
      )}
    </Gate>
  )
}
function Machines({ a, refresh }: Props) {
  const [modal, setModal] = useState<{ kind: 'remove' | 'move' | 'link'; machine?: Machine }>()
  const action = useAction(),
    dialog = useAction()
  const current = a.machines.filter((m) => m.cloud),
    full = current.length >= a.seats
  const target = modal?.machine
  const close = () => setModal(undefined)
  function open(kind: 'remove' | 'move' | 'link', machine?: Machine) {
    void dialog.run(async () => setModal({ kind, machine }))
  }
  return (
    <div className="stack">
      <div className="row">
        <p>Computers linked to your account.</p>
        <div className="row buttons">
          <button
            type="button"
            title="Refresh machines"
            aria-label="Refresh machines"
            className="icon"
            onClick={() =>
              action.run(async () => {
                await refresh()
                action.setNotice('Machine list refreshed. Each machine checks in every few hours.')
              })
            }
          >
            <RefreshCw size={17} />
          </button>
          <button className="button dark small" onClick={() => open('link')}>
            <Plus size={17} /> Link machine
          </button>
        </div>
      </div>
      {action.alerts}
      {a.moves.map((m) => (
        <div className="alert" key={m.target}>
          Moving the Cloud address to {a.machines.find((t) => t.id === m.target)?.name}. It moves as soon as
          the machine service confirms.
        </div>
      ))}
      <div className="panel machine-list">
        {a.machines.length === 0 ? (
          <div className="empty">
            <Laptop size={42} />
            <h3>No linked machines</h3>
            <p>
              Install the SubsRelay app on your computer, then link it from its dashboard or with{' '}
              <code>agid link</code>.
            </p>
            <a className="button primary" href={docUrl('/install')}>
              Install SubsRelay <ArrowRight size={17} />
            </a>
          </div>
        ) : (
          a.machines.map((m) => {
            const Icon = m.platform.toLowerCase().includes('linux') ? Server : Laptop
            // A Cloud address only moves to a machine linked at least an hour.
            const settles = Date.parse(m.linkedAt) + 3600000
            const waiting = full && settles > Date.now()
            // Linking is not a check-in: a machine is online once SubsRelay runs there and checks in,
            // within a minute of starting.
            const started = m.online || Date.parse(m.lastSeen) > Date.parse(m.linkedAt)
            return (
              <article className="machine" key={m.id}>
                <div className="machine-head">
                  <span className="tile">
                    <Icon />
                  </span>
                  <div>
                    <h3>{m.name}</h3>
                    <small>{platformName(m.platform)}</small>
                  </div>
                </div>
                <div className="last">
                  <span className={'status' + (m.online ? '' : ' off')}>
                    <i className="dot" />
                    {m.online ? 'Online' : started ? 'Offline' : 'Waiting for SubsRelay to start'}
                  </span>
                  {started ? (
                    <small>
                      Last check-in <time dateTime={m.lastSeen}>{date(m.lastSeen)}</time>
                    </small>
                  ) : (
                    <small>
                      Linked <time dateTime={m.linkedAt}>{date(m.linkedAt)}</time>. Shows Online once
                      SubsRelay runs there.
                    </small>
                  )}
                </div>
                <div className="machine-actions">
                  {m.cloud ? (
                    <span className="cloud-label">
                      <Cloud size={16} /> Cloud
                    </span>
                  ) : (
                    hasCloud(a.plan) &&
                    !a.moves.length &&
                    (waiting ? (
                      <small>
                        Cloud can move here after{' '}
                        <time dateTime={new Date(settles).toISOString()}>
                          {date(new Date(settles).toISOString())}
                        </time>
                      </small>
                    ) : (
                      <button className="button small" onClick={() => open('move', m)}>
                        {full ? 'Move Cloud here' : 'Assign Cloud'}
                      </button>
                    ))
                  )}
                  <button
                    className="icon remove"
                    title={'Remove ' + m.name}
                    aria-label={'Remove ' + m.name}
                    onClick={() => open('remove', m)}
                  >
                    <Trash2 size={17} />
                  </button>
                </div>
                {m.cloud && (
                  <div className="address-row">
                    <code>{address(a, m)}</code>
                    <CopyButton label="Copy Cloud address" value={address(a, m)} />
                  </div>
                )}
              </article>
            )
          })
        )}
      </div>
      {!hasCloud(a.plan) && (
        <div className="row panel">
          <div>
            <h3>Connect from anywhere</h3>
            <p>
              {cloudOpen
                ? 'Get an encrypted Cloud address without opening ports.'
                : a.waiting
                  ? 'You’re on the waitlist for an encrypted Cloud address. We’ll email you when it opens.'
                  : 'Coming soon: an encrypted Cloud address without opening ports.'}
            </p>
          </div>
          <a className="button small" href="/cloud">
            {cloudOpen ? 'Cloud access' : a.waiting ? 'About Cloud' : 'Join the waitlist'}{' '}
            <ArrowRight size={16} />
          </a>
        </div>
      )}
      {modal && (
        <Modal
          close={close}
          title={
            modal.kind === 'link'
              ? 'Link a machine'
              : modal.kind === 'move'
                ? full
                  ? 'Move Cloud address?'
                  : 'Assign Cloud address?'
                : 'Remove machine?'
          }
        >
          {modal.kind === 'link' ? (
            <div className="stack">
              <p>
                Install SubsRelay and run <code>agid</code> on the new computer. In the browser it opens,
                confirm the terminal code and approve the link.
              </p>
              <a className="button dark" href={docUrl('/install')}>
                Install instructions <ArrowRight size={16} />
              </a>
              {preview && (
                <a className="inline-link" href="/device?ticket=demo">
                  Simulate a device request
                </a>
              )}
            </div>
          ) : (
            <form
              className="stack"
              onSubmit={submit((data) =>
                dialog.run(async () => {
                  await request('/' + modal.kind, { id: target!.id, ...data })
                  close()
                  await refresh()
                  action.setNotice(
                    modal.kind === 'remove'
                      ? 'Machine removed.'
                      : full
                        ? 'Move requested. We’ll email you when the address has moved.'
                        : 'Cloud assignment requested.',
                  )
                }),
              )}
            >
              {modal.kind === 'remove' ? (
                <p>
                  Remove <strong>{target?.name}</strong> from your account? Its machine token will be revoked
                  {target?.cloud ? ' and its Cloud address will stop working' : ''}. To reconnect it later,
                  run <code>agid link</code> on that machine and approve it again.
                </p>
              ) : (
                <>
                  <p>
                    {full ? 'Move an existing address to' : 'Assign a Cloud address to'}{' '}
                    <strong>{target?.name}</strong>?{' '}
                    {full
                      ? 'It moves as soon as the machine service confirms, and the current machine stops receiving Cloud requests. We’ll email you when it has moved.'
                      : 'The address will be available after the machine service confirms it.'}
                  </p>
                  {full && (
                    <label>
                      Current Cloud machine
                      <select name="from">
                        {current.map((m) => (
                          <option key={m.id} value={m.id}>
                            {m.name}
                          </option>
                        ))}
                      </select>
                    </label>
                  )}
                </>
              )}
              {a.mfa && <Otp />}
              {dialog.alerts}
              <button
                className={'button ' + (modal.kind === 'remove' ? 'danger' : 'primary')}
                disabled={dialog.busy}
              >
                {modal.kind === 'remove' ? 'Remove machine' : full ? 'Move Cloud address' : 'Assign Cloud'}
              </button>
              <button type="button" className="button" onClick={close}>
                Cancel
              </button>
            </form>
          )}
        </Modal>
      )}
    </div>
  )
}

function Billing({ a }: Props) {
  const action = useAction()
  const [seats, setSeats] = useState(a.seats)
  const chosen = params().get('plan')
  const checkout = (plan?: Plan) =>
    action.run(async () => {
      const { url } = await request<{ url: string }>(
        plan ? '/billing/checkout' : '/billing/manage',
        plan ? { plan, seats: plan === 'business' ? seats : 1 } : {},
      )
      location.assign(url)
    })
  return (
    <div className="stack">
      {params().get('checkout') === 'success' && (
        <Alert notice="Checkout complete. Your plan updates after Stripe confirms payment." />
      )}
      {params().get('checkout') === 'cancel' && (
        <Alert notice="Checkout canceled. No change was requested." />
      )}
      {params().has('demo') && preview && <Alert notice="Demo plan updated. You haven’t been charged." />}
      <div className="row panel">
        <div>
          <h3>{plans[a.plan].name}</h3>
          <p>
            {a.plan === 'business' ? a.seats + ' people · ' : ''}
            {plans[a.plan].description}
          </p>
        </div>
        {a.billed && (
          <button className="button small" disabled={action.busy} onClick={() => checkout()}>
            Manage billing <ArrowUpRight size={16} />
          </button>
        )}
      </div>
      <h2>{cloudOpen ? 'Change plan' : 'Plans'}</h2>
      {cloudOpen && <p>Prices below are placeholders. Confirm the final amount on Stripe before paying.</p>}
      {action.alerts}
      <div className="options">
        {planNames.map((id) => {
          const p = plans[id],
            current = a.plan === id,
            soon = hasCloud(id) && !cloudOpen && !current,
            limited = hasCloud(id) && !a.invited
          return (
            <div key={id} className={'panel stack' + (chosen === id ? ' choice' : '')}>
              <div className="row">
                <h3>{p.name}</h3>
                {current && <span className="badge">Current</span>}
              </div>
              {soon ? (
                <strong>Coming soon</strong>
              ) : (
                <strong>
                  {'$'}
                  {p.price}
                  {id === 'business' ? ' / person' : ''} / month
                </strong>
              )}
              <p>{p.description}</p>
              <ul>
                {p.features.map((f) => (
                  <li key={f}>
                    <Check size={15} />
                    {f}
                  </li>
                ))}
              </ul>
              {id === 'business' && !limited && !soon && (
                <label>
                  People
                  <input
                    type="number"
                    min={1}
                    max={500}
                    value={seats || ''}
                    onChange={(e) => setSeats(Number(e.target.value))}
                  />
                </label>
              )}
              {soon ? (
                a.waiting ? (
                  <span className="badge">On the waitlist</span>
                ) : (
                  <a className="button" href="/cloud">
                    Join the waitlist
                  </a>
                )
              ) : limited && !current ? (
                <a className="button" href="/cloud">
                  Get beta access
                </a>
              ) : current && (id !== 'business' || a.seats === seats) ? null : (
                <button
                  className="button dark"
                  disabled={
                    action.busy ||
                    (id === 'business' && (!Number.isInteger(seats) || seats < 1 || seats > 500))
                  }
                  onClick={() => checkout(id)}
                >
                  {id === 'free' ? 'Switch to Free' : current ? 'Change seat count' : 'Choose ' + p.name}{' '}
                  <ArrowUpRight size={16} />
                </button>
              )}
            </div>
          )
        })}
      </div>
      {cloudOpen && (
        <p>
          Verified charities and nonprofits can{' '}
          <a href="mailto:support@subsrelay.com">request free Business access</a>.
        </p>
      )}
    </div>
  )
}
function CloudAccess({ a, refresh }: Props) {
  const action = useAction()
  return (
    <div className="stack">
      <p>Use HTTPS to reach your local API from a remote app.</p>
      <div className="panel stack">
        <Cloud size={30} />
        <h2>
          {hasCloud(a.plan)
            ? 'Cloud access is active'
            : a.invited
              ? 'You’re invited'
              : cloudOpen
                ? 'Cloud is in private beta'
                : 'Cloud is coming soon'}
        </h2>
        {hasCloud(a.plan) ? (
          <>
            <p>
              Assign up to {a.seats} {a.seats === 1 ? 'machine' : 'machines'} on your current plan. An address
              can move only to a machine linked at least an hour ago.
            </p>
            <a className="button dark" href="/machines">
              Manage Cloud machines
            </a>
          </>
        ) : a.invited ? (
          <>
            <p>Choose Cloud or Business to activate your address.</p>
            <a className="button dark" href="/billing?plan=cloud">
              Choose a plan
            </a>
          </>
        ) : (
          <>
            {a.waiting ? (
              <p>
                You’re on the waitlist.{' '}
                {cloudOpen ? 'We’ll send your invitation by email.' : 'We’ll email you when Cloud opens.'}
              </p>
            ) : (
              <>
                <p>Join the waitlist with {a.email}.</p>
                <button
                  className="button dark"
                  disabled={action.busy}
                  onClick={() =>
                    action.run(async () => {
                      await request('/waitlist', { email: a.email })
                      await refresh()
                    })
                  }
                >
                  Join the waitlist
                </button>
              </>
            )}
            {cloudOpen && (
              <form
                className="stack"
                onSubmit={submit((data) =>
                  action.run(async () => {
                    await request('/invite', data)
                    await refresh()
                  }),
                )}
              >
                <label>
                  Have an invitation?
                  <input
                    name="invite"
                    placeholder="Enter invite code"
                    autoComplete="off"
                    required
                    maxLength={96}
                  />
                  {preview && <small>Use DEMO-CLOUD in the demo.</small>}
                </label>
                <button className="button" disabled={action.busy}>
                  Redeem code
                </button>
              </form>
            )}
          </>
        )}
        {action.alerts}
      </div>
      <p>
        <a href={docUrl('/network#cloud')}>{cloudOpen ? 'Read the Cloud setup guide' : 'About Cloud'}</a>
      </p>
    </div>
  )
}
function Security({ a, refresh }: Props) {
  const [secret, setSecret] = useState(''),
    [disable, setDisable] = useState(false)
  const action = useAction()
  const uri = secret && otpauthUri(secret, a.email)
  return (
    <div className="stack">
      <div className="panel stack">
        <h3>Account</h3>
        <div className="row">
          <span>Username</span>
          <strong>{a.handle}</strong>
        </div>
        <div className="row">
          <span>Email</span>
          <strong>{a.email}</strong>
        </div>
      </div>
      <div className="panel stack">
        <div className="row">
          <h3>Authenticator app</h3>
          <span className="badge">{a.mfa ? 'On' : 'Off'}</span>
        </div>
        <p>
          Require a code at sign-in and a fresh code when you link or remove a machine or change its Cloud
          address.
        </p>
        {!secret && !disable ? (
          <button
            className="button"
            disabled={action.busy}
            onClick={() =>
              action.run(async () => {
                if (a.mfa) setDisable(true)
                else setSecret((await request<{ secret: string }>('/mfa/setup', {})).secret)
              })
            }
          >
            <LockKeyhole size={16} />
            {a.mfa ? 'Disable MFA' : 'Set up MFA'}
          </button>
        ) : (
          <form
            className="stack"
            onSubmit={submit((data) =>
              action.run(async () => {
                await request(disable ? '/mfa/disable' : '/mfa/enable', data)
                setSecret('')
                setDisable(false)
                await refresh()
                action.setNotice('Security settings updated.')
              }),
            )}
          >
            {secret && (
              <div className="mfa-setup">
                <QrCode text={uri} label="QR code that adds SubsRelay to your authenticator app" />
                <div className="stack">
                  <p>
                    Scan this code with your authenticator app, such as Google Authenticator, Microsoft
                    Authenticator or 1Password. Then enter the six-digit code the app shows for SubsRelay.
                  </p>
                  <p>
                    On this phone? <a href={uri}>Open it in your authenticator app</a>.
                  </p>
                  <details>
                    <summary>Can’t scan the code?</summary>
                    <p>In your app, choose to enter a setup key, and type this time-based key:</p>
                    <div className="inline-code">
                      <code>{secret.match(/.{1,4}/g)!.join(' ')}</code>
                      <CopyButton value={secret} label="Copy setup key" />
                    </div>
                  </details>
                </div>
              </div>
            )}
            <Otp />
            <button className={'button ' + (disable ? 'danger' : 'primary')} disabled={action.busy}>
              {disable ? 'Disable MFA' : 'Verify and enable'}
            </button>
            <button
              type="button"
              className="button"
              onClick={() => {
                setDisable(false)
                setSecret('')
              }}
            >
              Cancel
            </button>
          </form>
        )}
        {action.alerts}
      </div>
      <div className="panel row">
        <h3>Password</h3>
        <a href="/forgot" className="button small">
          Reset password
        </a>
      </div>
    </div>
  )
}
