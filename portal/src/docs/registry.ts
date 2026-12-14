// The documentation's pages in reading order, each with its sidebar group. This file holds no React,
// so the Worker can import it (through shared.ts) to know which paths are pages. The content of each
// page lives in pages.tsx.
import { integrationPath, integrations, type IntegrationCategory } from './integrationList'

export const docGroups = [
  'Get started',
  'Connect your models',
  'Integrations',
  'Build with the API',
  'Run SubsRelay',
] as const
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
  // An integration guide's category. The sidebar lists these guides only while one is open.
  category?: IntegrationCategory
}
type IntegrationPath = ReturnType<typeof integrationPath>
const integrationDocs = Object.fromEntries(
  integrations.map((i) => [
    integrationPath(i.slug),
    {
      title: i.name + ' integration',
      heading: i.name,
      nav: i.name,
      group: 'Integrations',
      category: i.category,
      description: i.description,
    },
  ]),
) as Record<IntegrationPath, DocPage>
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
  '/docs/providers': {
    title: 'Providers',
    nav: 'All providers',
    group: 'Connect your models',
    description:
      'The models SubsRelay can serve: Claude Code, Codex, ChatGPT, Antigravity, OpenRouter and local models, and how to add or remove them.',
  },
  '/docs/providers/claude-code': {
    title: 'Claude Code',
    group: 'Connect your models',
    description: 'Use your Claude plan through SubsRelay: install Claude Code, sign it in and pick models.',
  },
  '/docs/providers/codex': {
    title: 'Codex',
    group: 'Connect your models',
    description:
      'Use your ChatGPT plan’s Codex through SubsRelay: install Codex, sign it in and pick models.',
  },
  '/docs/providers/chatgpt': {
    title: 'ChatGPT',
    group: 'Connect your models',
    description: 'Sign in with ChatGPT to use your ChatGPT plan’s models as plain chat models.',
  },
  '/docs/providers/antigravity': {
    title: 'Antigravity',
    group: 'Connect your models',
    description: 'Use Google’s Antigravity CLI through SubsRelay on Linux and Windows.',
  },
  '/docs/providers/openrouter': {
    title: 'OpenRouter',
    group: 'Connect your models',
    description: 'Add an OpenRouter API key to offer hundreds of pay-as-you-go models next to your plans.',
  },
  '/docs/providers/local-models': {
    title: 'Local models',
    group: 'Connect your models',
    description: 'Serve models from Ollama, LM Studio or any OpenAI-compatible server on your computer.',
  },
  '/docs/integrations': {
    title: 'Integrations',
    nav: 'All integrations',
    group: 'Integrations',
    description:
      'Set up SubsRelay with OpenAI SDKs, LangChain, coding tools such as Cline and Zed, chat apps and n8n.',
  },
  ...integrationDocs,
  '/docs/models': {
    title: 'Models and runs',
    group: 'Build with the API',
    description: 'Model IDs, agents and chat models, run folders, supported parameters and time limits.',
  },
  '/docs/sessions': {
    title: 'Sessions',
    group: 'Build with the API',
    description: 'How SubsRelay keeps an agent conversation going between requests, and how to control it.',
  },
  '/docs/tools': {
    title: 'Tool calling',
    group: 'Build with the API',
    description:
      'Give models your own functions with OpenAI-style tool calling, through agents and chat models.',
  },
  '/docs/keys': {
    title: 'Keys and profiles',
    group: 'Build with the API',
    description: 'Create an API key for each app, choose what it may do with profiles, and set limits.',
  },
  '/docs/network': {
    title: 'Reach SubsRelay',
    group: 'Build with the API',
    description: 'The base URL to use from the same computer, Docker containers, other computers and Cloud.',
  },
  '/docs/api': {
    title: 'API reference',
    group: 'Build with the API',
    description: 'Endpoints, request fields, headers, responses and error codes of the SubsRelay API.',
  },
  '/docs/dashboard': {
    title: 'Dashboard',
    group: 'Run SubsRelay',
    description: 'Open the local dashboard to see requests, usage and logs, and to manage API keys.',
  },
  '/docs/service': {
    title: 'Background service',
    group: 'Run SubsRelay',
    description: 'Run SubsRelay in the background on macOS, Linux or Windows so it starts when you log in.',
  },
  '/docs/cli': {
    title: 'Command reference',
    nav: 'Commands',
    group: 'Run SubsRelay',
    description:
      'Every agid command, the environment variables for setup without questions, and the data folder.',
  },
  '/docs/troubleshooting': {
    title: 'Troubleshooting',
    group: 'Run SubsRelay',
    description: 'Fix common errors: can’t connect, signed out, rate limited, command not found and more.',
  },
} satisfies Record<string, DocPage>
export type DocPath = keyof typeof docs
export const docPaths = Object.keys(docs) as DocPath[]
export const isDoc = (path: string): path is DocPath => Object.hasOwn(docs, path)
// The page's entry, its sidebar label and its <h1>.
export const doc = (path: DocPath): DocPage => docs[path]
export const navLabel = (path: DocPath) => doc(path).nav ?? doc(path).title
export const heading = (path: DocPath) => doc(path).heading ?? doc(path).title
