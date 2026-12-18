// The apps and libraries with a setup guide, in the order the gallery and the sidebar show them. This
// file holds no React, so registry.ts (and through it the Worker) can read it. Each guide's content is
// in src/docs/integrations/.
export const integrationCategories = [
  { id: 'sdks', label: 'SDKs and frameworks' },
  { id: 'coding', label: 'Coding tools' },
  { id: 'chat', label: 'Chat apps' },
  { id: 'automation', label: 'Automation' },
] as const
export type IntegrationCategory = (typeof integrationCategories)[number]['id']
export type Integration = {
  slug: string
  name: string
  category: IntegrationCategory
  // Two letters for the gallery tile. The docs show no third-party logos.
  mark: string
  // One line for the tile.
  blurb: string
  // What search results and link previews say about the guide.
  description: string
  // Shown on the tile when the app can't reach this computer, so it needs Cloud.
  needsCloud?: true
}
export const integrations = [
  {
    slug: 'openai-python',
    name: 'OpenAI Python',
    category: 'sdks',
    mark: 'Py',
    blurb: 'The official openai library for Python.',
    description: 'Use the OpenAI Python library with SubsRelay: chat, streaming, tool calling and models.',
  },
  {
    slug: 'openai-node',
    name: 'OpenAI Node.js',
    category: 'sdks',
    mark: 'JS',
    blurb: 'The official openai library for Node.js and TypeScript.',
    description: 'Use the OpenAI Node.js library with SubsRelay: chat, streaming, tool calling and models.',
  },
  {
    slug: 'vercel-ai-sdk',
    name: 'Vercel AI SDK',
    category: 'sdks',
    mark: 'AI',
    blurb: 'generateText and streamText through the OpenAI-compatible provider.',
    description: 'Use SubsRelay models in the Vercel AI SDK with the @ai-sdk/openai-compatible provider.',
  },
  {
    slug: 'langchain-python',
    name: 'LangChain (Python)',
    category: 'sdks',
    mark: 'LC',
    blurb: 'ChatOpenAI pointed at SubsRelay.',
    description: 'Use SubsRelay models in LangChain for Python with ChatOpenAI and a base URL.',
  },
  {
    slug: 'langchain-js',
    name: 'LangChain.js',
    category: 'sdks',
    mark: 'LJ',
    blurb: 'ChatOpenAI for JavaScript and TypeScript.',
    description: 'Use SubsRelay models in LangChain.js with ChatOpenAI and a base URL.',
  },
  {
    slug: 'llamaindex',
    name: 'LlamaIndex',
    category: 'sdks',
    mark: 'LI',
    blurb: 'OpenAILike for chat and function calling.',
    description: 'Use SubsRelay models in LlamaIndex with the OpenAILike LLM.',
  },
  {
    slug: 'litellm',
    name: 'LiteLLM',
    category: 'sdks',
    mark: 'LL',
    blurb: 'Call SubsRelay models through completion().',
    description: 'Call SubsRelay models from LiteLLM with an openai/ model prefix and a base URL.',
  },
  {
    slug: 'pydantic-ai',
    name: 'Pydantic AI',
    category: 'sdks',
    mark: 'PA',
    blurb: 'Agents on an OpenAIChatModel.',
    description: 'Build Pydantic AI agents on SubsRelay models with OpenAIChatModel and OpenAIProvider.',
  },
  {
    slug: 'cline',
    name: 'Cline',
    category: 'coding',
    mark: 'Cl',
    blurb: 'The coding agent for VS Code, through OpenAI Compatible.',
    description: 'Use your subscriptions as the model in Cline with the OpenAI Compatible provider.',
  },
  {
    slug: 'roo-code',
    name: 'Roo Code',
    category: 'coding',
    mark: 'Ro',
    blurb: 'Roo Code’s modes on your own subscriptions.',
    description: 'Use your subscriptions as the model in Roo Code with the OpenAI Compatible provider.',
  },
  {
    slug: 'continue',
    name: 'Continue',
    category: 'coding',
    mark: 'Co',
    blurb: 'Chat, edit and agent mode in VS Code and JetBrains.',
    description: 'Add SubsRelay models to Continue’s config.yaml for chat, edit and agent mode.',
  },
  {
    slug: 'zed',
    name: 'Zed',
    category: 'coding',
    mark: 'Ze',
    blurb: 'Zed’s agent panel with an OpenAI-compatible provider.',
    description: 'Add SubsRelay to Zed as an OpenAI-compatible language model provider.',
  },
  {
    slug: 'opencode',
    name: 'OpenCode',
    category: 'coding',
    mark: 'OC',
    blurb: 'The terminal coding agent, with a custom provider.',
    description: 'Add SubsRelay to OpenCode as a custom provider in opencode.json.',
  },
  {
    slug: 'factory-droid',
    name: 'Factory Droid',
    category: 'coding',
    mark: 'FD',
    blurb: 'Droid’s CLI and desktop app with custom models.',
    description: 'Add SubsRelay models to Factory’s Droid, in the desktop app or in ~/.factory/settings.json.',
  },
  {
    slug: 'aider',
    name: 'Aider',
    category: 'coding',
    mark: 'Ad',
    blurb: 'Pair programming in the terminal.',
    description: 'Run Aider on SubsRelay models with an OpenAI base URL and an openai/ model name.',
  },
  {
    slug: 'goose',
    name: 'Goose',
    category: 'coding',
    mark: 'Go',
    blurb: 'Goose Desktop and CLI with the OpenAI provider.',
    description: 'Point Goose’s OpenAI provider at SubsRelay, in Goose Desktop or with goose configure.',
  },
  {
    slug: 'hermes',
    name: 'Hermes Agent',
    category: 'coding',
    mark: 'He',
    blurb: 'Hermes with a custom endpoint.',
    description: 'Run Hermes Agent on SubsRelay models with a custom endpoint.',
  },
  {
    slug: 'jetbrains',
    name: 'JetBrains AI Assistant',
    category: 'coding',
    mark: 'JB',
    blurb: 'IntelliJ IDEA, PyCharm and the other JetBrains IDEs.',
    description: 'Add SubsRelay to JetBrains AI Assistant as an OpenAI-compatible provider.',
  },
  {
    slug: 'vscode',
    name: 'VS Code',
    category: 'coding',
    mark: 'VS',
    blurb: 'Chat in VS Code with a Custom Endpoint model.',
    description: 'Add SubsRelay models to VS Code chat as a Custom Endpoint, with or without a Copilot plan.',
  },
  {
    slug: 'cursor',
    name: 'Cursor',
    category: 'coding',
    mark: 'Cu',
    blurb: 'Needs an address on the internet, so it waits for Cloud.',
    description:
      'Why Cursor can’t reach SubsRelay on your computer, and how it will work with SubsRelay Cloud.',
    needsCloud: true,
  },
  {
    slug: 'open-webui',
    name: 'Open WebUI',
    category: 'chat',
    mark: 'OW',
    blurb: 'A self-hosted chat app, often in Docker.',
    description:
      'Add SubsRelay to Open WebUI as an OpenAI connection, including when Open WebUI runs in Docker.',
  },
  {
    slug: 'librechat',
    name: 'LibreChat',
    category: 'chat',
    mark: 'LC',
    blurb: 'A custom endpoint in librechat.yaml.',
    description: 'Add SubsRelay to LibreChat as a custom endpoint in librechat.yaml.',
  },
  {
    slug: 'anythingllm',
    name: 'AnythingLLM',
    category: 'chat',
    mark: 'AL',
    blurb: 'Chat with your documents through Generic OpenAI.',
    description: 'Use SubsRelay models in AnythingLLM with the Generic OpenAI provider.',
  },
  {
    slug: 'n8n',
    name: 'n8n',
    category: 'automation',
    mark: 'n8',
    blurb: 'AI Agent and LLM Chain nodes in your workflows.',
    description:
      'Use your subscriptions in n8n workflows with the Custom Model Endpoint credential and chat model node.',
  },
] as const satisfies readonly Integration[]
export type IntegrationSlug = (typeof integrations)[number]['slug']
export const integrationPath = (slug: IntegrationSlug) => `/integrations/${slug}` as const
