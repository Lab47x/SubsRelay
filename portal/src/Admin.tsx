import { useEffect, useState } from 'react'
import { RefreshCw, Search } from 'lucide-react'
import { adminRows, plans, type AdminOverview, type AdminUser } from './shared'
import { request } from './client'
import { useAction } from './Access'

// A machine that checked in within this many days makes its account active.
const activeDays = 7
const day = 86400000
// Short dates keep the table narrow: the year shows only when it isn't this year.
function when(iso: string | null) {
  if (!iso) return '—'
  const date = new Date(iso)
  return date.toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    year: date.getFullYear() === new Date().getFullYear() ? undefined : 'numeric',
    hour: 'numeric',
    minute: '2-digit',
  })
}
const methodNames: Record<string, string> = { credential: 'Email', github: 'GitHub', google: 'Google' }
// One word for where an account stands, worst first, so a locked or unfinished account stands out.
function status(u: AdminUser) {
  if (u.locked) return { text: 'Locked', tone: 'bad' }
  if (!u.verified) return { text: 'Unverified', tone: 'idle' }
  if (!u.handle) return { text: 'No username', tone: 'idle' }
  if (u.lastCheckIn && Date.parse(u.lastCheckIn) > Date.now() - activeDays * day)
    return { text: 'Active', tone: 'good' }
  if (u.machines) return { text: 'Quiet', tone: 'idle' }
  return { text: 'Not linked', tone: 'idle' }
}
function Stat({ label, value, detail }: { label: string; value: number; detail: string }) {
  return (
    <div className="stat">
      <span>{label}</span>
      <strong>{value.toLocaleString()}</strong>
      <small>{detail}</small>
    </div>
  )
}
// The owner's view of every account and the waitlist. The server sends it only to admins listed in
// ADMIN_USERS who have an authenticator app, so nothing here is a secret from the person viewing it.
export function Admin() {
  const [data, setData] = useState<AdminOverview>(),
    [tab, setTab] = useState<'users' | 'waitlist'>('users'),
    [find, setFind] = useState('')
  const action = useAction()
  const load = () => action.run(async () => setData(await request<AdminOverview>('/admin', {})))
  useEffect(() => {
    void load()
  }, [])
  const match = (...texts: (string | null)[]) =>
    texts.some((t) => t?.toLowerCase().includes(find.trim().toLowerCase()))
  const users = data?.users.filter((u) => match(u.email, u.handle)) ?? []
  const waitlist = data?.waitlist.filter((w) => match(w.email)) ?? []
  const t = data?.totals
  return (
    <div className="stack admin">
      <div className="row">
        <p>Everyone who has signed up, their machines, and the Cloud waitlist.</p>
        <button
          type="button"
          title="Refresh"
          aria-label="Refresh"
          className="icon"
          disabled={action.busy}
          onClick={() => load()}
        >
          <RefreshCw size={17} />
        </button>
      </div>
      {action.alerts}
      {t && data && (
        <>
          <div className="stats">
            <Stat label="Accounts" value={t.users} detail={t.verified + ' verified'} />
            <Stat label="New this week" value={t.newUsers} detail="accounts in the last 7 days" />
            <Stat label="Active this week" value={t.active} detail="with a machine checking in" />
            <Stat label="Machines" value={t.machines} detail={t.online + ' online now'} />
            <Stat label="Waitlist" value={t.waitlist} detail={'+' + t.newWaitlist + ' this week'} />
          </div>
          <div className="row admin-tools">
            <div className="tabs" role="tablist" aria-label="Lists">
              {(['users', 'waitlist'] as const).map((id) => (
                <button
                  key={id}
                  type="button"
                  role="tab"
                  aria-selected={tab === id}
                  className={tab === id ? 'active' : ''}
                  onClick={() => setTab(id)}
                >
                  {id === 'users' ? 'Accounts' : 'Waitlist'}
                </button>
              ))}
            </div>
            <label className="find">
              <Search size={16} aria-hidden />
              <input
                type="search"
                aria-label="Find by email or username"
                placeholder="Find by email or username"
                value={find}
                onChange={(e) => setFind(e.target.value)}
              />
            </label>
          </div>
          <div className="panel table-wrap">
            {tab === 'users' ? (
              <table>
                <thead>
                  <tr>
                    <th scope="col">Account</th>
                    <th scope="col">Status</th>
                    <th scope="col">Signed up</th>
                    <th scope="col">Sign-in</th>
                    <th scope="col">Plan</th>
                    <th scope="col" className="number">
                      Machines
                    </th>
                    <th scope="col">Last check-in</th>
                    <th scope="col">Last portal sign-in</th>
                  </tr>
                </thead>
                <tbody>
                  {users.map((u) => {
                    const s = status(u)
                    return (
                      <tr key={u.email}>
                        <td>
                          <strong>{u.handle ?? '—'}</strong>
                          <small>{u.email}</small>
                        </td>
                        <td>
                          <span className={'tag ' + s.tone}>{s.text}</span>
                        </td>
                        <td>{when(u.signedUp)}</td>
                        <td>
                          {u.methods.map((m) => methodNames[m] ?? m).join(', ') || '—'}
                          {u.mfa && <small>Authenticator on</small>}
                        </td>
                        <td>{u.plan ? plans[u.plan].name : '—'}</td>
                        <td className="number">{u.machines}</td>
                        <td>{when(u.lastCheckIn)}</td>
                        <td>{when(u.lastSignIn)}</td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            ) : (
              <table>
                <thead>
                  <tr>
                    <th scope="col">Email</th>
                    <th scope="col">Joined</th>
                  </tr>
                </thead>
                <tbody>
                  {waitlist.map((w) => (
                    <tr key={w.email}>
                      <td>{w.email}</td>
                      <td>{when(w.joined)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            {(tab === 'users' ? users : waitlist).length === 0 && (
              <p className="none">{find ? 'Nothing matches.' : 'Nobody yet.'}</p>
            )}
          </div>
          <small className="quiet">
            Active means a machine checked in within {activeDays} days. A portal sign-in shows while its
            session lasts and clears when the person signs out. Each list shows the newest{' '}
            {adminRows.toLocaleString()}; the totals count everyone.
          </small>
        </>
      )}
    </div>
  )
}
