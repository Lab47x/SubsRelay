import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { ArrowRight, LockKeyhole } from 'lucide-react'
import { GithubMark, GoogleMark } from './Flow'
import { request, preview, type Input } from './client'
import { nameError, passwordLength, planNames, type Plan, type Provider } from './shared'
import { Alert, Brand, ThemeToggle, clearSignedIn, docUrl, web } from './ui'

export function useAction() {
  const [busy, setBusy] = useState(false),
    [error, setError] = useState(''),
    [notice, setNotice] = useState('')
  async function run(f: () => Promise<void>) {
    if (busy) return
    setBusy(true)
    setError('')
    setNotice('')
    try {
      await f()
    } catch (e) {
      setError((e instanceof Error && e.message.trim()) || 'Something went wrong. Please try again.')
    } finally {
      setBusy(false)
    }
  }
  return { busy, error, notice, setNotice, run, alerts: <Alert error={error} notice={notice} /> }
}
export function submit(fn: (data: Input) => void) {
  return (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    fn(Object.fromEntries(new FormData(e.currentTarget)))
  }
}
export function Otp() {
  return (
    <label>
      Authenticator code
      <input
        required
        inputMode="numeric"
        pattern="[0-9]{6}"
        maxLength={6}
        name="code"
        autoComplete="one-time-code"
        placeholder="000000"
      />
      <small>
        {preview ? 'Demo code is 123456.' : 'Enter a fresh six-digit code from your authenticator app.'}
      </small>
    </label>
  )
}
export function Gate({
  title,
  description,
  children,
}: {
  title: string
  description?: string
  children: ReactNode
}) {
  // The tab says what the screen says; "Opening your portal…" keeps the portal's own title.
  useEffect(() => {
    if (!title.endsWith('…')) document.title = title + ' · SubsRelay'
  }, [title])
  return (
    <>
      <a className="skip" href="#main">
        Skip to content
      </a>
      <main className="gate" id="main">
        <ThemeToggle />
        <Brand />
        <div className="panel">
          <h1>{title}</h1>
          {description && <p>{description}</p>}
          {children}
        </div>
        <div className="gate-foot">
          <a href={web('/terms')}>Terms of use</a>
          <a href={web('/privacy')}>Privacy policy</a>
          <a href={docUrl()}>Documentation</a>
        </div>
      </main>
    </>
  )
}
const query = () => new URLSearchParams(location.search)
export function destination(path: string) {
  const p = query().get('plan') as Plan
  if (planNames.includes(p) && p !== 'free') return '/billing?plan=' + p
  if (['/device', '/machines', '/billing', '/security', '/cloud', '/admin'].includes(path))
    return path + location.search
  const next = query().get('next')
  return next && /^\/(machines|device|billing|security|cloud|admin)(\?[^#]*)?$/.test(next)
    ? next
    : '/machines'
}
export function Entry({ path, providers }: { path: string; providers: Provider[] }) {
  const [signup, setSignup] = useState(path === '/sign-up')
  const [sent, setSent] = useState(false)
  const username = useUsername()
  const email = useRef<HTMLInputElement>(null)
  const password = useRef<HTMLInputElement>(null)
  const [invalid, setInvalid] = useState<'email' | 'password'>()
  const action = useAction()
  const forgot = path === '/forgot',
    reset = path === '/reset'
  const dest = destination(path)
  const callbackURL = location.origin + dest
  const auth = (provider: string) =>
    action.run(async () => {
      const res = await request<{ url?: string }>('/auth/sign-in/social', {
        provider,
        callbackURL,
        disableRedirect: true,
      })
      location.assign(res.url || dest)
    })
  const send = submit((data) =>
    action.run(async () => {
      if (forgot) {
        await request('/auth/request-password-reset', {
          email: data.email,
          redirectTo: location.origin + '/reset',
        })
        setSent(true)
      } else if (reset) {
        const token = query().get('token')
        if (!token) throw Error('This reset link is invalid. Request a new link.')
        await request('/auth/reset-password', { token, newPassword: data.password })
        location.assign('/sign-in?reset=1')
      } else if (signup) {
        setInvalid(undefined)
        const name = username.read(data.name)
        if (!name) return
        if (!email.current?.validity.valid) {
          setInvalid('email')
          email.current?.focus()
          return
        }
        const length = String(data.password ?? '').length
        if (length < passwordLength.min || length > passwordLength.max) {
          setInvalid('password')
          password.current?.focus()
          return
        }
        await request('/auth/sign-up/email', { ...data, name, callbackURL })
        if (preview) sessionStorage.setItem('proposedName', name)
        if (preview) location.assign(dest)
        else setSent(true)
      } else {
        await request('/auth/sign-in/email', { ...data, callbackURL })
        location.assign(dest)
      }
    }),
  )
  if (reset && (query().has('error') || !query().get('token')))
    return (
      <Gate
        title="This reset link has expired"
        description="Reset links work once and expire after an hour. Request a new one to choose your password."
      >
        <div className="stack">
          <a href="/forgot" className="button primary">
            Request a new link <ArrowRight size={17} />
          </a>
          <a href="/sign-in" className="inline-link">
            Back to sign in
          </a>
        </div>
      </Gate>
    )
  if (sent)
    return (
      <Gate
        title="Check your inbox"
        description={
          forgot
            ? 'If this address has an account, we’ve sent a password reset link.'
            : 'Open the verification link in your email to finish signing up.'
        }
      >
        <a href="/sign-in" className="button">
          Back to sign in
        </a>
      </Gate>
    )
  return (
    <Gate
      title={
        forgot
          ? 'Reset your password'
          : reset
            ? 'Choose a new password'
            : signup
              ? 'Create your account'
              : path === '/device'
                ? 'Sign in to link a machine'
                : 'Welcome back'
      }
      description={
        forgot
          ? 'Enter your email to request a reset link.'
          : reset
            ? `Choose a unique password with at least ${passwordLength.min} characters.`
            : signup
              ? 'Free for personal, non-commercial use, with no run limits.'
              : 'Sign in to your SubsRelay account.'
      }
    >
      {preview && (
        <div className="preview-note">
          Local preview · Use sample details only.{' '}
          <button
            className="inline-link"
            onClick={() =>
              action.run(async () => {
                await request('/demo', {})
                location.assign(dest)
              })
            }
          >
            Explore demo
          </button>
        </div>
      )}
      {!forgot && !reset && providers.length > 0 && (
        <>
          <div className="social">
            {providers.includes('google') && (
              <button type="button" disabled={action.busy} className="button" onClick={() => auth('google')}>
                <GoogleMark /> Google
              </button>
            )}
            {providers.includes('github') && (
              <button type="button" disabled={action.busy} className="button" onClick={() => auth('github')}>
                <GithubMark /> GitHub
              </button>
            )}
          </div>
          <div className="divider">or continue with email</div>
        </>
      )}
      <form className="stack" onSubmit={send} noValidate={signup}>
        {signup && username.field}
        {!reset && (
          <label>
            <span id="email-label">Email address</span>
            <input
              ref={email}
              type="email"
              name="email"
              maxLength={254}
              required
              autoComplete="email"
              placeholder="you@example.com"
              aria-labelledby="email-label"
              aria-invalid={invalid === 'email'}
              aria-describedby={invalid === 'email' ? 'email-error' : undefined}
              onInput={() => invalid === 'email' && setInvalid(undefined)}
            />
            {invalid === 'email' && (
              <small id="email-error" role="alert">
                Enter a valid email address.
              </small>
            )}
          </label>
        )}
        {!forgot && (
          <label>
            <span id="password-label">{reset ? 'New password' : 'Password'}</span>
            <input
              ref={password}
              type="password"
              name="password"
              minLength={signup || reset ? passwordLength.min : 1}
              maxLength={signup ? undefined : passwordLength.max}
              required
              autoComplete={signup || reset ? 'new-password' : 'current-password'}
              placeholder={signup || reset ? 'Choose a password' : 'Enter your password'}
              aria-labelledby="password-label"
              aria-invalid={invalid === 'password'}
              aria-describedby={signup ? 'password-hint' : undefined}
              onInput={() => invalid === 'password' && setInvalid(undefined)}
            />
            {signup && (
              <small id="password-hint" role={invalid === 'password' ? 'alert' : undefined}>
                {invalid === 'password' && 'Use a password with '}
                {passwordLength.min}–{passwordLength.max} characters.
              </small>
            )}
          </label>
        )}
        {!signup && !forgot && !reset && (
          <a href="/forgot" className="forgot">
            Forgot password?
          </a>
        )}
        {query().has('error') && <Alert error="This link or sign-in expired. Please try again." />}
        {query().has('reset') && <Alert notice="Password updated. Sign in to continue." />}
        {action.alerts}
        <button disabled={action.busy} className="button primary">
          {action.busy
            ? 'Please wait…'
            : forgot
              ? 'Send reset link'
              : reset
                ? 'Update password'
                : signup
                  ? 'Create account'
                  : 'Sign in'}
          <ArrowRight size={17} />
        </button>
      </form>
      {forgot || reset ? (
        <p>
          <a href="/sign-in">Back to sign in</a>
        </p>
      ) : (
        <p>
          {signup ? 'Already have an account?' : 'New to SubsRelay?'}{' '}
          <button
            type="button"
            className="inline-link"
            onClick={() => {
              if (path === '/sign-in' || path === '/sign-up')
                history.replaceState(null, '', (signup ? '/sign-in' : '/sign-up') + location.search)
              setInvalid(undefined)
              setSignup(!signup)
            }}
          >
            {signup ? 'Sign in' : 'Create account'}
          </button>
        </p>
      )}
    </Gate>
  )
}
const normalizeUsername = (value: string) => value.trim().toLowerCase()

function useUsername(initial = '') {
  const input = useRef<HTMLInputElement>(null)
  const [value, setValue] = useState(() => normalizeUsername(initial))
  const [touched, setTouched] = useState(false)
  const error = touched || value.length >= 3 ? nameError(value) : ''

  // Password managers can fill the DOM without firing an input event. Read the submitted value.
  function read(raw: unknown) {
    const name = normalizeUsername(String(raw ?? ''))
    setValue(name)
    setTouched(true)
    if (nameError(name)) {
      input.current?.focus()
      return
    }
    return name
  }

  const field = (
    <label>
      <span id="username-label">Username</span>
      <input
        ref={input}
        type="text"
        name="name"
        required
        autoComplete="username"
        autoCapitalize="none"
        autoCorrect="off"
        spellCheck={false}
        minLength={3}
        value={value}
        onChange={(e) => {
          const field = e.currentTarget,
            raw = field.value,
            name = normalizeUsername(raw)
          // Write the normalized value ourselves and keep the caret where it was: if React wrote
          // it, the caret would jump to the end and the next key would land in the wrong place.
          if (name !== raw) {
            const caret = (field.selectionStart ?? raw.length) - (raw.length - raw.trimStart().length)
            field.value = name
            field.setSelectionRange(Math.max(0, caret), Math.max(0, caret))
          }
          setValue(name)
        }}
        onBlur={(e) => {
          setValue(normalizeUsername(e.currentTarget.value))
          setTouched(true)
        }}
        aria-labelledby="username-label"
        aria-invalid={!!error}
        aria-describedby="username-hint"
        placeholder="abu"
      />
      <small id="username-hint" role={error ? 'alert' : undefined}>
        {error ||
          `3–16 lowercase letters, digits or hyphens. We add four random digits, like ${value || 'abu'}-4821.`}
      </small>
    </label>
  )
  return { field, read }
}
export function Finish({
  challenge,
  path,
  proposed,
}: {
  challenge: boolean
  path: string
  proposed?: string
}) {
  const username = useUsername(proposed || sessionStorage.getItem('proposedName') || '')
  const action = useAction()
  return (
    <Gate
      title={challenge ? 'Verify your sign-in' : proposed ? 'Confirm your username' : 'Choose your username'}
      description={
        challenge
          ? 'Open your authenticator app to continue.'
          : 'Your username identifies your account and your future Cloud address.'
      }
    >
      <form
        className="stack"
        noValidate={!challenge}
        onSubmit={submit((data) =>
          action.run(async () => {
            if (challenge) await request('/mfa/challenge', data)
            else {
              const name = username.read(data.name)
              if (!name) return
              await request('/profile', { name })
            }
            sessionStorage.removeItem('proposedName')
            location.assign(destination(path))
          }),
        )}
      >
        {challenge ? <Otp /> : username.field}
        {action.alerts}
        <button className="button primary" disabled={action.busy}>
          Continue <ArrowRight size={17} />
        </button>
        <button
          type="button"
          className="inline-link"
          onClick={() =>
            action.run(async () => {
              await request('/auth/sign-out', {})
              clearSignedIn()
              location.assign('/sign-in')
            })
          }
        >
          Use another account
        </button>
      </form>
    </Gate>
  )
}
export function Recover() {
  const action = useAction()
  const [done, setDone] = useState<{ locked: boolean } | 'used'>()
  const token = useRef(location.hash.slice(1))
  const started = useRef(false)
  const apply = () =>
    action.run(async () => {
      try {
        setDone(await request<{ locked: boolean }>('/recover', { token: token.current }))
      } catch (e) {
        // The service refuses a used or expired link with 400, and trying again can't change that.
        // Anything else (no connection, too many tries) keeps Try again.
        if ((e as { status?: number }).status !== 400) throw e
        setDone('used')
      }
      history.replaceState(null, '', '/recover')
    })
  useEffect(() => {
    if (!started.current && token.current) {
      started.current = true
      void apply()
    }
  }, [])
  if (!token.current)
    return (
      <Gate
        title="This security link is incomplete"
        description="Open the “This wasn’t me” link from your SubsRelay email again. If you copied it, copy the whole address."
      >
        <div className="stack">
          <a href="/sign-in" className="button">
            Sign in
          </a>
          <a href="/forgot" className="inline-link">
            Reset your password
          </a>
        </div>
      </Gate>
    )
  if (done === 'used')
    return (
      <Gate
        title="This security link can’t be used"
        description="Each security link works once and expires after 24 hours. If you opened it before, what it asked for was already done. Sign in to check your account, or reset your password."
      >
        <div className="stack">
          <a href="/sign-in" className="button">
            Sign in
          </a>
          <a href="/forgot" className="inline-link">
            Reset your password
          </a>
        </div>
      </Gate>
    )
  if (done?.locked)
    return (
      <Gate
        title="Account locked"
        description="We’ve signed out every session, locked this account and blocked all of its machines. If the account is yours and you want it back, email support from the account’s address."
      >
        <a className="button" href="mailto:support@subsrelay.com">
          Email support@subsrelay.com
        </a>
      </Gate>
    )
  if (done)
    return (
      <Gate
        title="Machine removed"
        description="We’ve signed out every session and removed the machine from your account. If someone else may know your password, reset it now."
      >
        <div className="stack">
          <a href="/forgot" className="button">
            Reset password
          </a>
          <a href="/sign-in" className="inline-link">
            Sign in
          </a>
        </div>
      </Gate>
    )
  return (
    <Gate
      title="Securing your account"
      description={
        action.error
          ? 'The security link from your email hasn’t been applied yet.'
          : 'We’re applying the security link from your email.'
      }
    >
      <div className="stack">
        {action.alerts}
        {action.error && (
          <>
            <button className="button dark" disabled={action.busy} onClick={apply}>
              <LockKeyhole size={17} /> Try again
            </button>
            <a href="/sign-in" className="inline-link">
              Sign in
            </a>
          </>
        )}
      </div>
    </Gate>
  )
}
