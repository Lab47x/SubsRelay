export const plans = {
  free: {
    name: 'Free',
    price: 0,
    description: 'For personal, non-commercial projects.',
    features: ['1 linked machine', 'Monthly run allowance', 'Local dashboard and API keys'],
  },
  local: {
    name: 'Unlimited Local',
    price: 9,
    description: 'For individuals running more locally.',
    features: ['Everything in Free', 'Unlimited runs', 'Unlimited linked machines'],
  },
  cloud: {
    name: 'Cloud',
    price: 19,
    description: 'For individuals and freelance work.',
    features: ['Everything in Unlimited Local', '1 public HTTPS address', 'End-to-end encrypted relay'],
  },
  business: {
    name: 'Business',
    price: 39,
    description: 'For teams and company use.',
    features: ['Everything in Cloud', '1 Cloud machine per person', 'Free for charities and nonprofits'],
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
  removing?: boolean
}
export type Move = { target: string; from: string | null; requested: string }
export type Account = {
  handle: string
  email: string
  plan: Plan
  seats: number
  runs: number
  allowance: number
  mfa: boolean
  invited: boolean
  waiting: boolean
  billed: boolean
  cloudDomain: string
  machines: Machine[]
  moves: Move[]
}
export type State =
  | { stage: 'guest' | 'setup' | 'challenge'; proposed?: string }
  | { stage: 'active'; account: Account }
export const pages = {
  '/': 'One API for your AI subscriptions',
  '/docs': 'Documentation',
  '/pricing': 'Pricing',
  '/terms': 'Terms of use',
  '/privacy': 'Privacy policy',
  '/install': 'Install agid',
  '/waitlist': 'Cloud waitlist',
  '/faq': 'Frequently asked questions',
}
export const accountPaths = [
  '/sign-up',
  '/sign-in',
  '/forgot',
  '/reset',
  '/machines',
  '/usage',
  '/billing',
  '/security',
  '/cloud',
  '/device',
  '/recover',
]
export const isPage = (p: string): p is keyof typeof pages => Object.hasOwn(pages, p)
export const sites = { web: 'https://subsrelay.com', portal: 'https://portal.subsrelay.com' }
