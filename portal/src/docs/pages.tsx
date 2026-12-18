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
  FactoryDroid,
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
  'factory-droid': FactoryDroid,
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
  '/': Overview,
  '/quickstart': Quickstart,
  '/install': Install,
  '/account': Account,
  '/providers': Providers,
  '/providers/claude-code': ClaudeCode,
  '/providers/codex': Codex,
  '/providers/chatgpt': ChatGPT,
  '/providers/antigravity': Antigravity,
  '/providers/openrouter': OpenRouter,
  '/providers/local-models': LocalModels,
  '/integrations': Integrations,
  ...(Object.fromEntries(
    Object.entries(guides).map(([slug, page]) => [integrationPath(slug as IntegrationSlug), page]),
  ) as Record<ReturnType<typeof integrationPath>, () => ReactNode>),
  '/models': Models,
  '/sessions': Sessions,
  '/tools': Tools,
  '/keys': Keys,
  '/network': Network,
  '/api': ApiReference,
  '/dashboard': Dashboard,
  '/service': Service,
  '/cli': Cli,
  '/troubleshooting': Troubleshooting,
}
