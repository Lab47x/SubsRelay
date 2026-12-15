import { useEffect, useState, type FormEvent } from 'react'
import {
  ArrowRight,
  BookOpen,
  Check,
  ChevronRight,
  Cloud,
  CodeXml,
  KeyRound,
  Laptop,
  LockKeyhole,
  Menu,
  Plus,
  ShieldCheck,
  X,
} from 'lucide-react'
import { Flow, N8n, OpenCode, Ollama } from './Flow'
import {
  Brand,
  Start,
  Alert,
  CopyButton,
  Installer,
  ThemeToggle,
  docUrl,
  portal,
  web,
  useSignedIn,
} from './ui'
import { planNames, plans, hasCloud, cloudOpen, type PagePath } from './shared'
import { request } from './client'

// path is the site page shown, or "docs" on any page of the documentation, which has its own host.
export function Header({ path }: { path: string }) {
  const [open, set] = useState(false)
  const who = useSignedIn()
  const links = [
    ['How it works', '/#how-it-works', web('/#how-it-works')],
    ['Use cases', '/#use-cases', web('/#use-cases')],
    ['Pricing', '/pricing', web('/pricing')],
    ['Docs', 'docs', docUrl()],
  ]
  return (
    <header className="topbar">
      <div className="wrap">
        <Brand />
        <nav aria-label="Main" className={open ? 'open' : ''} id="main-nav">
          {links.map(([label, page, url]) => (
            <a
              key={url}
              href={url}
              aria-current={path === page ? 'page' : undefined}
              onClick={() => set(false)}
            >
              {label}
            </a>
          ))}
          <a className="mobile-signin" href={portal(who ? '/machines' : '/sign-in')}>
            {who ? 'Open your portal' : 'Sign in'}
          </a>
        </nav>
        <div className="account-links">
          <ThemeToggle />
          {who ? (
            <>
              <a href={portal('/machines')} className="signin-link" title="Signed in">
                {who.handle}
              </a>
              <a href={portal('/machines')} className="button dark small">
                Open portal <ArrowRight size={16} />
              </a>
            </>
          ) : (
            <>
              <a href={portal('/sign-in')} className="signin-link">
                Sign in
              </a>
              <a href={portal()} className="button dark small">
                Get started <ArrowRight size={16} />
              </a>
            </>
          )}
          <button
            type="button"
            aria-controls="main-nav"
            aria-label={open ? 'Close menu' : 'Open menu'}
            aria-expanded={open}
            className="icon menu"
            onClick={() => set(!open)}
          >
            {open ? <X /> : <Menu />}
          </button>
        </div>
      </div>
    </header>
  )
}
export function Footer() {
  // Pages are prerendered with the build's year, and hydration keeps prerendered text even under
  // suppressHydrationWarning. Changing the key after mount makes React build the line again from the
  // browser's clock.
  const [mounted, setMounted] = useState(false)
  useEffect(() => setMounted(true), [])
  const who = useSignedIn()
  return (
    <footer>
      <div className="wrap">
        <div className="footbrand">
          <Brand />
          <p>One API for the models you already use.</p>
        </div>
        {[
          [
            'Product',
            ['How it works', web('/#how-it-works')],
            ['Use cases', web('/#use-cases')],
            ['Pricing', web('/pricing')],
            [cloudOpen ? 'Cloud beta' : 'Cloud waitlist', web('/waitlist')],
          ],
          [
            'Resources',
            ['Documentation', docUrl()],
            ['Install SubsRelay', docUrl('/install')],
            ['FAQ', web('/faq')],
            who ? ['Your portal', portal('/machines')] : ['Sign in', portal('/sign-in')],
          ],
          ['Legal', ['Privacy policy', web('/privacy')], ['Terms of use', web('/terms')]],
        ].map(([label, ...links]) => (
          <div key={String(label)}>
            <strong>{label}</strong>
            {links.map(([name, url]) => (
              <a href={url} key={url}>
                {name}
              </a>
            ))}
          </div>
        ))}
        <div className="copyright" key={mounted ? 'now' : 'build'} suppressHydrationWarning>
          © {new Date().getFullYear()} SubsRelay
        </div>
      </div>
    </footer>
  )
}
const steps = [
  [
    'Install SubsRelay',
    'Run the installer on the machine where you want your models to live. Start the SubsRelay app and approve the machine in your SubsRelay account.',
  ],
  [
    'Connect your models',
    'In the SubsRelay app, sign in to a provider or connect a model server running on your machine.',
  ],
  [
    'Create an API key',
    'Create a key for that app in the SubsRelay dashboard and pick its profile: the models it can use, what an agent may do and how many runs it can start an hour.',
  ],
  [
    'Point your app at SubsRelay',
    'Set the OpenAI base URL in your app and use the key you just created.' +
      (cloudOpen ? ' Turn on Cloud for remote access.' : ' Cloud, for remote access, is coming soon.'),
  ],
]
function How() {
  const [step, set] = useState(0)
  return (
    <section className="band" id="how-it-works">
      <div className="wrap">
        <div className="eyebrow">How it works</div>
        <h2>From install to your first call.</h2>
        <div className="split">
          <div className="steps">
            {steps.map(([title, body], i) => (
              <button key={title} onClick={() => set(i)} aria-expanded={step === i} aria-controls="example">
                <span className="num">0{i + 1}</span>
                <span>
                  {title}
                  {i === step && <small>{body}</small>}
                </span>
                <ChevronRight size={19} />
              </button>
            ))}
          </div>
          <div id="example" className="example">
            {step === 0 ? (
              <Installer />
            ) : step === 1 ? (
              <div className="config">
                <strong>Model sources</strong>
                <dl>
                  <dt>Claude</dt>
                  <dd>Claude Code</dd>
                  <dt>ChatGPT</dt>
                  <dd>Codex or Sign in with ChatGPT</dd>
                  <dt>Google</dt>
                  <dd>Antigravity, on Linux and Windows</dd>
                  <dt>Local</dt>
                  <dd>Ollama or LM Studio</dd>
                </dl>
              </div>
            ) : step === 2 ? (
              <div className="config">
                <strong>
                  <KeyRound size={19} /> Key settings
                </strong>
                <dl>
                  <dt>App</dt>
                  <dd>n8n</dd>
                  <dt>Profile</dt>
                  <dd>readonly</dd>
                  <dt>Models</dt>
                  <dd>All connected</dd>
                  <dt>Runs</dt>
                  <dd>60 per hour</dd>
                </dl>
                <small>Example settings in the SubsRelay dashboard</small>
              </div>
            ) : (
              <div className="config">
                <strong>OpenAI-compatible settings</strong>
                <dl>
                  <dt>Base URL</dt>
                  <dd>
                    <code>http://127.0.0.1:8787/v1</code>
                    <CopyButton label="Copy base URL" value="http://127.0.0.1:8787/v1" />
                  </dd>
                  <dt>Authentication</dt>
                  <dd>Your SubsRelay key</dd>
                  <dt>Tools</dt>
                  <dd>Supported by model</dd>
                </dl>
              </div>
            )}
            <a href={docUrl('/quickstart')} className="textlink">
              Open the setup guide <ArrowRight size={16} />
            </a>
          </div>
        </div>
      </div>
    </section>
  )
}
const cases = [
  {
    name: 'n8n workflows',
    logo: <N8n />,
    copy: cloudOpen
      ? 'Use a subscription model in a local workflow, or reach it from n8n Cloud over HTTPS.'
      : 'Use a subscription model in a local n8n workflow. Reaching it from n8n Cloud comes with SubsRelay Cloud.',
    link: docUrl('/integrations/n8n'),
  },
  {
    name: 'Coding agents',
    logo: <OpenCode />,
    copy: 'Connect OpenCode or Hermes to the same endpoint and keep tool calling on supported models.',
    link: docUrl('/integrations#coding'),
  },
  {
    name: 'Scripts',
    logo: <CodeXml />,
    copy: 'Change the base URL in your OpenAI client and switch models without rewriting your script.',
    link: docUrl('/integrations#sdks'),
  },
  {
    name: 'Local models',
    logo: <Ollama />,
    copy: 'Run Ollama, LM Studio or another OpenAI-compatible server alongside your subscriptions.',
    link: docUrl('/providers/local-models'),
  },
]
function UseCases() {
  return (
    <section className="band muted" id="use-cases">
      <div className="wrap">
        <div className="eyebrow">Use cases</div>
        <h2>The tools you already use.</h2>
        <div className="uses">
          {cases.map((item) => (
            <a key={item.name} href={item.link}>
              <div className="use-icon">{item.logo}</div>
              <h3>{item.name}</h3>
              <p>{item.copy}</p>
              <span className="textlink">
                View setup <ArrowRight size={16} />
              </span>
            </a>
          ))}
        </div>
      </div>
    </section>
  )
}
function Privacy() {
  return (
    <section className="band">
      <div className="wrap split privacy">
        <div>
          <div className="eyebrow">Privacy and security</div>
          <h2>
            Your machine.
            <br />
            Your controls.
          </h2>
          <p className="lede">
            Create keys and manage model access in a dashboard that only opens on your machine.
          </p>
          <a className="textlink" href="/privacy">
            Read the privacy policy <ArrowRight size={16} />
          </a>
        </div>
        <div className="points">
          <div>
            <Laptop />
            <div>
              <h3>Local by default</h3>
              <p>
                Apps on your machine call SubsRelay directly, and so can your home network once you turn on
                TLS. Keys, sign-ins and prompt history stay out of the portal.
              </p>
            </div>
          </div>
          <div>
            <ShieldCheck />
            <div>
              <h3>Only the model you choose</h3>
              <p>
                Local models can process requests on your computer. If you select a hosted model, SubsRelay
                sends the request to that provider.
              </p>
            </div>
          </div>
          <div>
            <LockKeyhole />
            <div>
              <h3>End-to-end encrypted Cloud{cloudOpen ? '' : ' (coming soon)'}</h3>
              <p>
                Your machine connects out. Reach it over HTTPS without opening ports, managing certificates or
                setting up dynamic DNS. The relay can’t read the traffic.
              </p>
            </div>
          </div>
        </div>
      </div>
    </section>
  )
}
const questions = [
  [
    'Do I need to pay for a separate model API?',
    'SubsRelay connects to the subscriptions you already use through Claude Code, Codex, Sign in with ChatGPT or Antigravity. You need an eligible provider account and must follow its terms and usage limits. Local models can run without a subscription.',
  ],
  [
    'What does “OpenAI-compatible” mean?',
    'Apps that accept a custom OpenAI base URL can talk to SubsRelay with a locally created key. Tool calling depends on the model and provider.',
  ],
  [
    'Where do I create my API keys?',
    'Open the SubsRelay dashboard on the computer running the SubsRelay app. The portal manages your account, plan and machines. It cannot read your API keys or model credentials.',
  ],
  [
    'What changes when I enable Cloud?',
    'Your machine makes an outbound connection and gets a public HTTPS address on a separate domain. The relay cannot read the encrypted content. Your machine must stay online. Cloud is coming soon: join the waitlist to hear when it opens.',
  ],
  [
    'Can I use the Free plan for work?',
    'Free is for personal, non-commercial use only. It has no limit on runs or machines. Freelance work needs Cloud and company use needs Business, both coming soon. Verified charities and nonprofits will be able to request free Business access.',
  ],
  [
    'Does SubsRelay limit how much I can run?',
    'No. SubsRelay has no run cap on any plan. You choose a per-hour limit for each key in its profile, to protect your subscription. Each provider still applies its own limits and rules, and SubsRelay does not get around them.',
  ],
  [
    'Why can’t I move a Cloud address to a new machine right away?',
    'A Cloud address can move only to a machine linked to your account for at least an hour. We email you whenever a machine is linked, so the hour gives you time to remove one you don’t recognize before it can take your address.',
  ],
]
function FAQ({ standalone = false }: { standalone?: boolean }) {
  return (
    <section className="band" id="faq">
      <div className="wrap faq">
        <div>
          <div className="eyebrow">FAQ</div>
          {standalone ? <h1>Frequently asked questions</h1> : <h2>Frequently asked questions</h2>}
        </div>
        <div>
          {questions.map(([q, a]) => (
            <details key={q}>
              <summary>
                {q}
                <Plus size={20} />
              </summary>
              <p>{a}</p>
            </details>
          ))}
        </div>
      </div>
    </section>
  )
}
function CTA() {
  return (
    <section className="band cta">
      <div className="wrap">
        <h2>Connect your first app.</h2>
        <p>Get started locally for free. Join the waitlist to connect from anywhere when Cloud opens.</p>
        <div className="actions">
          <Start />
          <a className="button" href="/waitlist">
            Join the waitlist
          </a>
        </div>
      </div>
    </section>
  )
}
function Home() {
  return (
    <>
      <section className="hero">
        <div className="wrap">
          <a href="/waitlist" className="beta">
            <span>
              <Cloud size={15} /> {cloudOpen ? 'Cloud beta' : 'Cloud coming soon'}
            </span>
            <span>
              Join the waitlist <ArrowRight size={14} />
            </span>
          </a>
          <h1>
            Use your Claude, ChatGPT and local
            <br className="wide" /> models from any app, <em>through one API.</em>
          </h1>
          <p className="lede">
            SubsRelay turns your existing AI subscriptions and local models into a single OpenAI-compatible
            API that runs on your machine.
          </p>
          <div className="actions">
            <Start />
            <a href={docUrl()} className="button">
              <BookOpen size={18} /> Read the docs
            </a>
          </div>
          <Flow />
        </div>
      </section>
      <How />
      <UseCases />
      <Privacy />
      <FAQ />
      <CTA />
    </>
  )
}
function Pricing() {
  const who = useSignedIn()
  return (
    <>
      <section className="wrap page prices">
        <div className="eyebrow">Pricing</div>
        <h1>
          Start local. <em>Connect anywhere.</em>
        </h1>
        <p className="lede">
          Every plan includes a local API and dashboard.{' '}
          {cloudOpen
            ? 'Paid prices are placeholders until launch.'
            : 'Free is available now, with no limit on runs or machines. Cloud and Business are coming soon.'}
        </p>
        <h2 className="visually-hidden">Plans</h2>
        <div className="plans">
          {planNames.map((id) => {
            const plan = plans[id]
            return (
              <article key={id} className={id === (cloudOpen ? 'cloud' : 'free') ? 'highlight' : ''}>
                <h3>
                  {plan.name}
                  {cloudOpen && id === 'cloud' && <span className="badge">Beta</span>}
                  {who?.plan === id && <span className="badge">Your plan</span>}
                </h3>
                <p>{plan.description}</p>
                {hasCloud(id) && !cloudOpen ? (
                  <div className="price soon">Coming soon</div>
                ) : (
                  <div className="price">
                    {'$'}
                    {plan.price}
                    <small>{id === 'business' ? ' / person / month' : ' / month'}</small>
                  </div>
                )}
                {hasCloud(id) ? (
                  <a href="/waitlist" className={cloudOpen && id === 'cloud' ? 'button primary' : 'button'}>
                    Join the waitlist <ArrowRight size={16} />
                  </a>
                ) : (
                  <Start />
                )}
                <ul>
                  {plan.features.map((s) => (
                    <li key={s}>
                      <Check size={16} />
                      {s}
                    </li>
                  ))}
                </ul>
              </article>
            )
          })}
        </div>
        {cloudOpen ? (
          <p>
            Have a Cloud invitation? <a href={portal('/cloud')}>Redeem your code</a>. Verified charities and
            nonprofits can <a href="mailto:support@subsrelay.com">request free Business access</a>.
          </p>
        ) : (
          <p>
            Join the <a href="/waitlist">waitlist</a> to hear first when Cloud and Business open. Questions?{' '}
            <a href="mailto:support@subsrelay.com">Contact support</a>.
          </p>
        )}
      </section>
      <FAQ />
    </>
  )
}
function Waitlist() {
  const [done, setDone] = useState(false),
    [error, setError] = useState(''),
    [busy, setBusy] = useState(false),
    [ready, setReady] = useState(false)
  // The prerendered form can't send anything until the script has loaded: until then the button is
  // off, so pressing Enter early can't put the address in the URL.
  useEffect(() => setReady(true), [])
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await request('/waitlist', { email: new FormData(e.currentTarget).get('email') })
      setDone(true)
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }
  return (
    <section className="page narrow centered">
      <div className="stamp">
        <Cloud size={32} />
      </div>
      <h1>{cloudOpen ? 'Join the Cloud beta.' : 'Cloud and Business are coming soon.'}</h1>
      <p className="lede">
        Reach your SubsRelay machine from anywhere with a public HTTPS address.{' '}
        {cloudOpen
          ? 'We’re inviting people in batches.'
          : 'Business adds company use. Join the waitlist and we’ll email you when they open.'}
      </p>
      {done ? (
        <div className="panel" role="status">
          <h2>You’re on the list.</h2>
          <p>
            {import.meta.env?.DEV
              ? 'Saved in this demo only. No email was sent.'
              : cloudOpen
                ? 'New sign-ups get a confirmation email, and we’ll email you when an invitation is available.'
                : 'New sign-ups get a confirmation email, and we’ll email you when Cloud and Business open.'}{' '}
            You can use SubsRelay free on your own computer today.
          </p>
          <div className="actions">
            <a className="button primary" href={docUrl('/quickstart')}>
              Start free <ArrowRight size={16} />
            </a>
            <a className="button" href="/">
              Back to home
            </a>
          </div>
        </div>
      ) : (
        <form className="panel stack" method="post" onSubmit={submit}>
          <label>
            Email address
            <input
              required
              name="email"
              type="email"
              placeholder="you@example.com"
              autoComplete="email"
              maxLength={254}
            />
          </label>
          <Alert error={error} />
          <button className="button primary" disabled={busy || !ready}>
            {busy ? 'Joining…' : 'Join the waitlist'} <ArrowRight size={16} />
          </button>
          <small>
            {import.meta.env?.DEV
              ? 'Local preview. This form only saves to this browser.'
              : 'We’ll send a confirmation, then use this address only to tell you about Cloud and Business.'}
          </small>
        </form>
      )}
      {cloudOpen && (
        <p>
          Already have a code? <a href={portal('/cloud')}>Redeem invitation</a>
        </p>
      )}
    </section>
  )
}

const legal = {
  terms: [
    [
      'Your account',
      'You need a SubsRelay account on every plan. Keep your sign-in methods secure, link only machines you control and tell us about unauthorized access. You are responsible for activity on your account.',
    ],
    [
      'Personal and commercial use',
      'Free is limited to personal, non-commercial use. It has no limit on runs or linked machines. Cloud includes individual work such as freelancing and one Cloud machine. Company use requires Business, billed per person with one Cloud machine per person. Verified charities and nonprofits can request free Business access.',
    ],
    [
      'Model access',
      'Use only subscriptions, accounts, content and machines you are entitled to use. Your provider’s terms and usage limits apply. Do not use SubsRelay to evade those limits or give others unauthorized access. Provider compatibility and availability may change.',
    ],
    [
      'Billing and beta access',
      'The amount and billing interval shown in Stripe Checkout apply to paid subscriptions. Subscriptions renew until canceled. You can manage billing or cancel in the portal. Beta access requires an invitation and may change or be interrupted.',
    ],
    [
      'Availability and termination',
      'Keep your machine online for remote access. We may suspend access for abuse, legal requirements or unpaid invoices. Contact us to close your account. Released usernames remain reserved for six months. Nothing here limits your mandatory legal rights.',
    ],
  ],
  privacy: [
    [
      'Account information',
      'We process your email address, assigned username, authentication records (including the IP address and browser of each sign-in), plan and billing references to provide the service and secure your account. Google and GitHub can authenticate you to the portal. These logins are independent of model provider sign-ins.',
    ],
    [
      'Machine information',
      'The machine service tracks linked devices (each one’s name and operating system), last check-in times and Cloud assignments. We use these records to apply your plan, show device status and alert you about changes.',
    ],
    [
      'Your model traffic',
      'API keys and provider credentials stay under the SubsRelay app’s control on your computer. The portal never receives your prompts, model responses or API keys. Requests to a hosted model are sent to your selected provider under its own terms. When Cloud opens, its traffic is encrypted end to end. The relay domain receives no portal cookie or account email.',
    ],
    [
      'Service providers and cookies',
      'Cloudflare serves the website, Neon stores account records, Stripe processes payments, and Resend delivers transactional emails with Cloudflare as a backup sender. Essential host-only cookies support authentication. When you are signed in, one more cookie, shared with subsrelay.com, holds only your username and plan so the website can link you to your portal; it cannot sign you in. If you pick the light or dark theme, a cookie shared the same way holds only that choice, for up to a year. We use waitlist addresses only to confirm that you joined and to tell you when Cloud and Business open. We do not sell personal information.',
    ],
    [
      'Retention and choices',
      'We keep account data while needed to operate and protect the service, and billing records as required by law. We reserve released usernames for six months. Contact us for access, correction, deletion, a copy of your data or removal from the waitlist.',
    ],
  ],
}
function Legal({ terms }: { terms: boolean }) {
  return (
    <article className="page wrap prose">
      <div className="eyebrow">Legal · Draft for review</div>
      <h1>{terms ? 'Terms of use' : 'Privacy policy'}</h1>
      {legal[terms ? 'terms' : 'privacy'].map(([h, p]) => (
        <section key={h}>
          <h2>{h}</h2>
          <p>{p}</p>
        </section>
      ))}
      <h2>Contact</h2>
      <p>
        Write to <a href="mailto:support@subsrelay.com">support@subsrelay.com</a>.
      </p>
    </article>
  )
}
export function NotFound() {
  return (
    <>
      <a className="skip" href="#main">
        Skip to content
      </a>
      <Header path="" />
      <main id="main">
        <section className="page narrow centered not-found">
          <h1>Page not found</h1>
          <p className="lede">The page you asked for isn’t here. It may have moved.</p>
          <div className="actions">
            <a className="button dark" href={web('/')}>
              Back to SubsRelay
            </a>
            <a className="button" href={docUrl()}>
              Read the docs
            </a>
          </div>
        </section>
      </main>
      <Footer />
    </>
  )
}
export function Marketing({ path }: { path: PagePath }) {
  return (
    <>
      <a className="skip" href="#main">
        Skip to content
      </a>
      <Header path={path} />
      <main id="main">
        {path === '/' ? (
          <Home />
        ) : path === '/pricing' ? (
          <Pricing />
        ) : path === '/waitlist' ? (
          <Waitlist />
        ) : path === '/faq' ? (
          <FAQ standalone />
        ) : (
          <Legal terms={path === '/terms'} />
        )}
      </main>
      <Footer />
    </>
  )
}
