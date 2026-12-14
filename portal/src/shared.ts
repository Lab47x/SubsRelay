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
export const pages = {
  '/': 'One API for your AI subscriptions',
  '/docs': 'Documentation',
  '/pricing': 'Pricing',
  '/terms': 'Terms of use',
  '/privacy': 'Privacy policy',
  '/install': 'Install',
  '/waitlist': 'Cloud waitlist',
  '/faq': 'Frequently asked questions',
}
// What search results and link previews say about each page.
export const descriptions: Record<keyof typeof pages, string> = {
  '/': 'Connect Claude, ChatGPT, Google and local models to your apps with one OpenAI-compatible endpoint on your machine.',
  '/docs':
    'Install SubsRelay, connect your models, create an API key and point n8n, coding agents or scripts at it.',
  '/pricing':
    'Free for personal, non-commercial use, with no limit on runs or machines. Cloud and Business are coming soon.',
  '/terms': 'The terms for using SubsRelay, its portal and the SubsRelay app.',
  '/privacy':
    'What SubsRelay stores about your account and machines, who processes it, and what never leaves your computer.',
  '/install': 'Install the SubsRelay app on macOS, Linux or Windows and link it to your account.',
  '/waitlist': 'Join the waitlist to hear when SubsRelay Cloud and Business open.',
  '/faq': 'Answers about subscriptions, API keys, Cloud, the Free plan and limits.',
}
export const pageTitle = (path: keyof typeof pages) =>
  path === '/' ? 'SubsRelay — ' + pages[path] : pages[path] + ' · SubsRelay'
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
]
export const isPage = (p: string): p is keyof typeof pages => Object.hasOwn(pages, p)
export const sites = { web: 'https://subsrelay.com', portal: 'https://portal.subsrelay.com' }
