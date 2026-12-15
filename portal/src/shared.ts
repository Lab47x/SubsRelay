import { docs, type DocPath } from './docs/registry'
export const plans = {
  free: {
    name: 'Free',
    price: 0,
    description: 'For personal, non-commercial projects.',
    features: ['Unlimited local runs', 'Any number of machines', 'Local dashboard and API keys'],
  },
  cloud: {
    name: 'Cloud',
    price: 20,
    description: 'For individuals and freelance work.',
    features: ['Everything in Free', '1 public HTTPS address', 'End-to-end encrypted relay'],
  },
  business: {
    name: 'Business',
    price: 39,
    description: 'For teams and company use.',
    features: [
      'Everything in Cloud',
      '1 Cloud machine per person',
      'Free for verified charities and nonprofits',
    ],
  },
} as const
export type Plan = keyof typeof plans
// Cloud and Business are not sold yet. While this is false the site and portal show them as coming soon
// with the waitlist, and the server refuses Cloud invitations and Cloud or Business checkout.
export const cloudOpen = false
// SubsRelay's Docker image (ghcr.io/lab47x/agenticid) isn't published yet. While this is false the docs
// leave out running SubsRelay in Docker and point Docker users at the installer instead. Set it once the
// image is published and public.
export const dockerImage = false
export const planNames = Object.keys(plans) as Plan[]
export const hasCloud = (plan: Plan) => plan === 'cloud' || plan === 'business'
export const nameError = (name: string) => {
  if (!/^[a-z0-9-]{3,16}$/.test(name)) return 'Use 3–16 lowercase letters, digits or hyphens.'
  if (name.startsWith('-')) return 'Start with a letter or digit so your address works in DNS.'
  if (/support|admin|security|subsrelay/.test(name.replaceAll('-', '')))
    return 'That name is reserved. Choose another.'
  return ''
}
export function suffix() {
  const random = new Uint16Array(1)
  do crypto.getRandomValues(random)
  while (random[0] >= 60000)
  return String(random[0] % 10000).padStart(4, '0')
}
export type Machine = {
  id: string
  name: string
  platform: string
  online: boolean
  lastSeen: string
  linkedAt: string
  cloud: boolean
  label?: string | null
}
export type Move = { target: string; from: string | null; requested: string }
export type Account = {
  handle: string
  email: string
  plan: Plan
  seats: number
  mfa: boolean
  invited: boolean
  waiting: boolean
  billed: boolean
  cloudDomain: string
  machines: Machine[]
  moves: Move[]
  // Whether this account may open the admin page.
  admin?: boolean
}
// Most rows each admin list returns. The totals count everything.
export const adminRows = 1000
// What the admin page shows. Times are ISO strings. A user with no handle hasn't chosen a username.
export type AdminUser = {
  email: string
  handle: string | null
  plan: Plan | null
  verified: boolean
  locked: boolean
  mfa: boolean
  // How the account signs in: credential (email and password), github or google.
  methods: string[]
  machines: number
  signedUp: string
  lastCheckIn: string | null
  lastSignIn: string | null
}
export type AdminOverview = {
  totals: {
    users: number
    verified: number
    newUsers: number
    active: number
    machines: number
    online: number
    waitlist: number
    newWaitlist: number
  }
  users: AdminUser[]
  waitlist: { email: string; joined: string }[]
}
// The address an authenticator app reads from the setup QR code (Google's Key Uri Format, the same
// one Better Auth's createOTP().url() builds). The portal checks SHA-1 codes of six digits that
// change every 30 seconds, which is what apps assume, so the URI says only digits and period.
export function otpauthUri(secret: string, account: string) {
  const query = new URLSearchParams({ secret, issuer: 'SubsRelay', digits: '6', period: '30' })
  return `otpauth://totp/SubsRelay:${encodeURIComponent(account)}?${query}`
}
export type Provider = 'google' | 'github'
export type State =
  // providers: the social sign-ins the portal has credentials for; only those get a button.
  | { stage: 'guest'; providers?: Provider[] }
  | { stage: 'setup' | 'challenge'; proposed?: string }
  | { stage: 'locked' }
  | { stage: 'active'; account: Account }
// The SubsRelay app reports its system as Go's GOOS/GOARCH, such as darwin/arm64.
export function platformName(platform: string) {
  const [os, arch] = platform.split('/')
  const name = ({ darwin: 'macOS', linux: 'Linux', windows: 'Windows' } as Record<string, string>)[os]
  if (!name) return platform
  const chip =
    os === 'darwin'
      ? ({ arm64: 'Apple silicon', amd64: 'Intel' } as Record<string, string>)[arch]
      : ({ arm64: 'Arm', amd64: 'x64' } as Record<string, string>)[arch]
  return chip ? `${name} (${chip})` : name
}
const site = {
  '/': 'One API for your AI subscriptions',
  '/pricing': 'Pricing',
  '/terms': 'Terms of use',
  '/privacy': 'Privacy policy',
  '/waitlist': 'Cloud waitlist',
  '/faq': 'Frequently asked questions',
}
// What search results and link previews say about each page.
const siteDescriptions: Record<keyof typeof site, string> = {
  '/': 'Connect Claude, ChatGPT, Google and local models to your apps with one OpenAI-compatible endpoint on your machine.',
  '/pricing':
    'Free for personal, non-commercial use, with no limit on runs or machines. Cloud and Business are coming soon.',
  '/terms': 'The terms for using SubsRelay, its portal and the SubsRelay app.',
  '/privacy':
    'What SubsRelay stores about your account and machines, who processes it, and what never leaves your computer.',
  '/waitlist': 'Join the waitlist to hear when SubsRelay Cloud and Business open.',
  '/faq': 'Answers about subscriptions, API keys, Cloud, the Free plan and limits.',
}
// The site's own pages. The documentation has a host of its own, with its pages in docs/registry.ts.
export type PagePath = keyof typeof site
export const pages: Record<PagePath, string> = site
export const descriptions = siteDescriptions
export const pageTitle = (path: PagePath) =>
  path === '/' ? 'SubsRelay — ' + pages[path] : pages[path] + ' · SubsRelay'
export const docTitle = (path: DocPath) =>
  path === '/' ? 'SubsRelay documentation' : docs[path].title + ' · SubsRelay docs'
// The addresses the site used for the docs before they moved: /docs/<page>, and /install, which the
// welcome email linked. Returns the page's path on the docs host, or null for other paths.
export function movedDoc(path: string) {
  if (path === '/install') return path
  if (path === '/docs' || path.startsWith('/docs/')) return path.slice('/docs'.length) || '/'
  return null
}
export const notFoundTitle = 'Page not found · SubsRelay'
export const portalTitle = 'Customer portal · SubsRelay'
export const accountPaths = [
  '/sign-up',
  '/sign-in',
  '/forgot',
  '/reset',
  '/machines',
  '/billing',
  '/security',
  '/cloud',
  '/device',
  '/recover',
  '/admin',
]
export const isPage = (p: string): p is PagePath => Object.hasOwn(pages, p)
export const sites = {
  web: 'https://subsrelay.com',
  portal: 'https://portal.subsrelay.com',
  docs: 'https://docs.subsrelay.com',
}
