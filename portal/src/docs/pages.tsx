// Which component renders each documentation page.
import type { ReactNode } from 'react'
import type { DocContent } from './Docs'
import { Account, Install, Overview, Quickstart } from './getstarted'
import { ApiReference, Keys, Models, Network, Sessions, Tools, Troubleshooting } from './guides'
import { Integrations } from './gallery'
import { integrationPath, type IntegrationSlug } from './integrationList'
import { AnythingLLM, LibreChat, N8n, OpenWebUI } from './integrations/apps'
import {
  Aider,
  Cline,
  Continue,
  Cursor,
  Goose,
  Hermes,
  JetBrains,
  OpenCode,
  RooCode,
  VSCode,
  Zed,
} from './integrations/coding'
import {
  LangChainJS,
  LangChainPython,
  LiteLLM,
  LlamaIndex,
  OpenAINode,
  OpenAIPython,
  PydanticAI,
  VercelAISDK,
} from './integrations/sdks'
import { Antigravity, ChatGPT, ClaudeCode, Codex, LocalModels, OpenRouter, Providers } from './providers'
import { Cli, Dashboard, Service } from './run'

const guides: Record<IntegrationSlug, () => ReactNode> = {
  'openai-python': OpenAIPython,
  'openai-node': OpenAINode,
  'vercel-ai-sdk': VercelAISDK,
  'langchain-python': LangChainPython,
  'langchain-js': LangChainJS,
  llamaindex: LlamaIndex,
  litellm: LiteLLM,
  'pydantic-ai': PydanticAI,
  cline: Cline,
  'roo-code': RooCode,
  continue: Continue,
  zed: Zed,
  opencode: OpenCode,
  aider: Aider,
  goose: Goose,
  hermes: Hermes,
  jetbrains: JetBrains,
  vscode: VSCode,
  cursor: Cursor,
  'open-webui': OpenWebUI,
  librechat: LibreChat,
  anythingllm: AnythingLLM,
  n8n: N8n,
}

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
  ...(Object.fromEntries(
    Object.entries(guides).map(([slug, page]) => [integrationPath(slug as IntegrationSlug), page]),
  ) as Record<ReturnType<typeof integrationPath>, () => ReactNode>),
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
