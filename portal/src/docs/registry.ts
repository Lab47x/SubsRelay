// The documentation's pages in reading order, each with its sidebar group. This file holds no React,
// so the Worker can import it (through shared.ts) to know which paths are pages. The content of each
// page lives in pages.tsx.
export const docGroups = ['Get started', 'Integrations'] as const
export type DocGroup = (typeof docGroups)[number]
export type DocPage = {
  // The page's browser title, and its <h1> unless it has a heading.
  title: string
  // A shorter label for the sidebar, when the title is long.
  nav?: string
  // The page's <h1>, when it differs from the title.
  heading?: string
  group: DocGroup
  // What search results and link previews say about the page.
  description: string
}
export const docs = {
  '/docs': {
    title: 'Documentation',
    heading: 'SubsRelay documentation',
    nav: 'Overview',
    group: 'Get started',
    description:
      'Guides for installing SubsRelay, connecting Claude, ChatGPT, Google and local models, and calling them from your apps.',
  },
  '/docs/quickstart': {
    title: 'Quickstart',
    group: 'Get started',
    description:
      'Install SubsRelay, link your computer, connect a model and make your first API request from curl, Python or Node.js.',
  },
  '/install': {
    title: 'Install SubsRelay',
    group: 'Get started',
    description: 'Install the SubsRelay app on macOS, Linux or Windows and link it to your account.',
  },
  '/docs/account': {
    title: 'Link your computer',
    group: 'Get started',
    description:
      'Link a computer to your SubsRelay account with agid link, what a check-in sends, and how to remove a computer.',
  },
  '/docs/integrations': {
    title: 'Integrations',
    nav: 'All integrations',
    group: 'Integrations',
    description: 'Connect n8n, coding agents, scripts and local models to SubsRelay.',
  },
} satisfies Record<string, DocPage>
export type DocPath = keyof typeof docs
export const docPaths = Object.keys(docs) as DocPath[]
export const isDoc = (path: string): path is DocPath => Object.hasOwn(docs, path)
// The page's entry, its sidebar label and its <h1>.
export const doc = (path: DocPath): DocPage => docs[path]
export const navLabel = (path: DocPath) => doc(path).nav ?? doc(path).title
export const heading = (path: DocPath) => doc(path).heading ?? doc(path).title
