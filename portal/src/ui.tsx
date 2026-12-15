import { useState, useRef, useEffect, type ReactNode } from 'react'
import { ArrowRight, Check, Copy, Moon, Sun, Terminal, X } from 'lucide-react'
import { planNames, sites, type Plan } from './shared'

// Local development serves the site and the portal on one origin, and the docs on docs.<that host>.
// Browsers send every *.localhost name to this computer, so the docs of 127.0.0.1:5173 are at
// docs.localhost:5173. Prerendering has no window, so it writes the real addresses.
const here = typeof window === 'undefined' ? null : location
const local = here !== null && !/(^|\.)subsrelay\.com$/.test(here.hostname)
const onDocs = here?.hostname.startsWith('docs.') ?? false
const main = () => (onDocs ? here!.protocol + '//' + here!.host.slice('docs.'.length) : '')
export const portal = (path = '/sign-up') => (local ? main() : sites.portal) + path
export const web = (path = '/') => (local ? main() : sites.web) + path
export const docUrl = (path = '/') =>
  (local
    ? onDocs
      ? ''
      : here!.protocol + '//docs.' + here!.host.replace(/^(127\.0\.0\.1|\[::1\])(?=:|$)/, 'localhost')
    : sites.docs) + path
// A hint, shared with the website, that this browser is signed in to the portal, so the site can
// offer the portal instead of "Sign in". It holds only the username and plan, never the session:
// the sign-in cookie stays host-only on the portal. The portal sets it when it loads an account and
// clears it on sign-out or when it finds no session.
const hint = 'subsrelay_account'
function hintAttributes(age: number) {
  const host = location.hostname
  return (
    `; Path=/; Max-Age=${age}; SameSite=Lax` +
    (host.startsWith('portal.') ? '; Domain=' + host.slice('portal.'.length) : '') +
    (location.protocol === 'https:' ? '; Secure' : '')
  )
}
export function setSignedIn(handle: string, plan: Plan) {
  // 7 days, the session's own lifetime (session.expiresIn in portal/server/auth.ts). Each /session
  // load rewrites it, so a signed-in user keeps it.
  document.cookie = hint + '=' + encodeURIComponent(handle + ':' + plan) + hintAttributes(7 * 86400)
}
export function clearSignedIn() {
  document.cookie = hint + '=' + hintAttributes(0)
}
// Read after the first render, so static pages hydrate as built and then switch.
export function useSignedIn() {
  const [who, set] = useState<{ handle: string; plan: Plan }>()
  useEffect(() => {
    const raw = document.cookie
      .split('; ')
      .find((c) => c.startsWith(hint + '='))
      ?.slice(hint.length + 1)
    if (!raw) return
    const [handle, plan] = decodeURIComponent(raw).split(':')
    if (/^[a-z0-9][a-z0-9-]{2,15}-\d{4}$/.test(handle) && planNames.includes(plan as Plan))
      set({ handle, plan: plan as Plan })
  }, [])
  return who
}
declare global {
  interface Window {
    // Set by brand/theme.js, which index.html runs before the page paints.
    subsrelayTheme?: { pick(theme: 'light' | 'dark'): void }
  }
}
// Switches between the light and dark themes. Which icon shows comes from CSS, so the prerendered
// button is right before it hydrates; aria-pressed follows data-theme once the page runs. The
// browser bar's colour (theme-color, which index.html sets from the system setting) follows it too.
export function ThemeToggle() {
  const [dark, setDark] = useState<boolean>()
  useEffect(() => {
    const root = document.documentElement
    const read = () => {
      setDark(root.dataset.theme === 'dark')
      const paper = getComputedStyle(root).getPropertyValue('--paper').trim()
      for (const meta of document.querySelectorAll('meta[name="theme-color"]'))
        meta.setAttribute('content', paper)
    }
    read()
    const watch = new MutationObserver(read)
    watch.observe(root, { attributes: true, attributeFilter: ['data-theme'] })
    return () => watch.disconnect()
  }, [])
  return (
    <button
      type="button"
      className="icon theme-toggle"
      aria-label="Dark theme"
      title="Dark theme"
      aria-pressed={dark}
      onClick={() => window.subsrelayTheme?.pick(dark ? 'light' : 'dark')}
    >
      <Moon className="moon" size={19} />
      <Sun className="sun" size={19} />
    </button>
  )
}
export function Brand() {
  return (
    <a className="brand" href={web()}>
      <img src="/brand/mark.svg" width="34" height="34" alt="" />
      SubsRelay
    </a>
  )
}
export function Start({ label = 'Get started free', plan = 'free' }: { label?: string; plan?: string }) {
  const who = useSignedIn()
  if (who)
    return (
      <a className="button primary" href={portal('/machines')}>
        Open your portal <ArrowRight size={18} />
      </a>
    )
  return (
    <a className="button primary" href={portal('/sign-up' + (plan === 'free' ? '' : '?plan=' + plan))}>
      {label} <ArrowRight size={18} />
    </a>
  )
}
export function CopyButton({ value, label = 'Copy command' }: { value: string; label?: string }) {
  const [status, set] = useState('')
  useEffect(() => {
    if (status) {
      const id = setTimeout(() => set(''), 2300)
      return () => clearTimeout(id)
    }
  }, [status])
  return (
    <button
      className="copy"
      type="button"
      title={label}
      aria-label={label}
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(value)
          set('Copied')
        } catch {
          set('Select and copy manually')
        }
      }}
    >
      {status === 'Copied' ? <Check size={17} /> : <Copy size={17} />}
      <span role="status">{status}</span>
    </button>
  )
}
export function Modal({ title, children, close }: { title: string; children: ReactNode; close: () => void }) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const node = ref.current!
    node.showModal()
    return () => node.close()
  }, [])
  return (
    <dialog
      ref={ref}
      aria-labelledby="dialogtitle"
      onCancel={close}
      onClick={(e) => {
        if (e.target === ref.current) close()
      }}
    >
      <div className="dialog-body">
        <button aria-label="Close" type="button" className="icon dismiss" onClick={close}>
          <X />
        </button>
        <h2 id="dialogtitle">{title}</h2>
        {children}
      </div>
    </dialog>
  )
}
export function Alert({ error = '', notice = '' }: { error?: string; notice?: string }) {
  return (
    <>
      {error && (
        <div className="alert bad" role="alert">
          {error}
        </div>
      )}
      {notice && (
        <div className="alert" role="status">
          {notice}
        </div>
      )}
    </>
  )
}

// The install commands for macOS and Linux or Windows, then the first run. Used on the homepage and in the docs.
export function Installer() {
  const [win, set] = useState(false)
  // Until the first release is uploaded the installers answer 503, so say so instead of offering a
  // command that fails. /download/latest is a small file the Worker serves from the downloads bucket.
  const [unpublished, setUnpublished] = useState(false)
  useEffect(() => {
    fetch('/download/latest', { cache: 'no-store' })
      .then((res) => setUnpublished(!res.ok))
      .catch(() => {})
  }, [])
  const command = win
    ? 'irm https://subsrelay.com/install.ps1 | iex'
    : 'curl -fsSL https://subsrelay.com/install.sh | sh'
  // install.sh runs in its own shell, so it can't put ~/.local/bin on this terminal's PATH. The full
  // path works straight away; install.ps1 runs in the PowerShell session itself, so plain agid works.
  const start = win ? 'agid' : '~/.local/bin/agid'
  return (
    <div className="console">
      {unpublished && (
        <Alert notice="The installers are not published yet. They go live with the first release." />
      )}
      <div className="console-top">
        <Terminal size={18} />
        <button type="button" aria-pressed={!win} onClick={() => set(false)}>
          macOS / Linux
        </button>
        <button type="button" aria-pressed={win} onClick={() => set(true)}>
          Windows
        </button>
      </div>
      <div className="codeblock">
        <code>
          <span>{win ? 'PS> ' : '$ '}</span>
          {command}
        </code>
        <CopyButton value={command} />
      </div>
      <div className="codeblock">
        <code>
          <span>{win ? 'PS> ' : '$ '}</span>
          {start}
        </code>
        <CopyButton value={start} />
      </div>
    </div>
  )
}
