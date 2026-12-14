// Which component renders each documentation page.
import type { DocContent } from './Docs'
import { Account, Install, Overview, Quickstart } from './getstarted'
import { ApiReference, Keys, Models, Network, Sessions, Tools, Troubleshooting } from './guides'
import { Integrations } from './integrations'
import { Antigravity, ChatGPT, ClaudeCode, Codex, LocalModels, OpenRouter, Providers } from './providers'
import { Cli, Dashboard, Service } from './run'

export const content: DocContent = {
  '/docs': Overview,
  '/docs/quickstart': Quickstart,
  '/install': Install,
  '/docs/account': Account,
  '/docs/providers': Providers,
  '/docs/providers/claude-code': ClaudeCode,
  '/docs/providers/codex': Codex,
  '/docs/providers/chatgpt': ChatGPT,
  '/docs/providers/antigravity': Antigravity,
  '/docs/providers/openrouter': OpenRouter,
  '/docs/providers/local-models': LocalModels,
  '/docs/integrations': Integrations,
  '/docs/models': Models,
  '/docs/sessions': Sessions,
  '/docs/tools': Tools,
  '/docs/keys': Keys,
  '/docs/network': Network,
  '/docs/api': ApiReference,
  '/docs/dashboard': Dashboard,
  '/docs/service': Service,
  '/docs/cli': Cli,
  '/docs/troubleshooting': Troubleshooting,
}
