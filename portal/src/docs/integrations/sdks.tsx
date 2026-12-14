// Guides for SDKs and frameworks. Every sample was run against a real `agid serve`.
import type { ReactNode } from 'react'
import { base, setKey } from '../getstarted'
import { Code, CodeTabs, H2 } from '../kit'
import { Before, model } from './common'

function Key() {
  return (
    <>
      <H2 id="key">Set your key</H2>
      <p>Keep the key out of your code in an environment variable:</p>
      <CodeTabs tabs={setKey} />
    </>
  )
}

function Next({ children }: { children?: ReactNode }) {
  return (
    <>
      <H2 id="next">Good to know</H2>
      <ul>
        <li>
          Model IDs come from <code>GET /v1/models</code>. Agents such as <code>claude-code/sonnet</code> run
          in a folder on your computer; chat models such as <code>openrouter/…</code> only answer. See{' '}
          <a href="/docs/models">Models and runs</a>.
        </li>
        {children}
        <li>
          Errors use OpenAI’s shape, so the library raises its usual exceptions. See{' '}
          <a href="/docs/troubleshooting">Troubleshooting</a>.
        </li>
      </ul>
    </>
  )
}

export function OpenAIPython() {
  return (
    <>
      <p className="lede">
        The official <code>openai</code> library works with SubsRelay unchanged: set the base URL and your
        key, and call Chat Completions.
      </p>
      <Before keyName="my-script" />
      <H2 id="install">Install</H2>
      <Code code="pip install openai" />
      <Key />
      <H2 id="request">Send a request</H2>
      <Code
        lang="python"
        title="chat.py"
        code={`import os
from openai import OpenAI

client = OpenAI(
    base_url="${base}",
    api_key=os.environ["SUBSRELAY_API_KEY"],
)

response = client.chat.completions.create(
    model="${model}",
    messages=[{"role": "user", "content": "Say hello in five words."}],
)
print(response.choices[0].message.content)`}
      />
      <H2 id="stream">Stream the reply</H2>
      <Code
        lang="python"
        code={`stream = client.chat.completions.create(
    model="${model}",
    messages=[{"role": "user", "content": "Count to five."}],
    stream=True,
)
for chunk in stream:
    if chunk.choices and chunk.choices[0].delta.content:
        print(chunk.choices[0].delta.content, end="", flush=True)`}
      />
      <H2 id="models">List models</H2>
      <Code
        lang="python"
        code={`for m in client.models.list():
    print(m.id)`}
      />
      <Next>
        <li>
          Tool calling works as with OpenAI: see the round trip in <a href="/docs/tools">Tool calling</a>.
        </li>
        <li>
          Send SubsRelay’s headers with <code>extra_headers</code>, for example{' '}
          <code>{'extra_headers={"X-Agid-New-Session": "true"}'}</code> to start a fresh conversation. See{' '}
          <a href="/docs/sessions">Sessions</a>.
        </li>
        <li>
          The library retries some errors on its own. A <code>429</code> from SubsRelay comes with{' '}
          <code>Retry-After</code>.
        </li>
      </Next>
    </>
  )
}

export function OpenAINode() {
  return (
    <>
      <p className="lede">
        The official <code>openai</code> package for Node.js and TypeScript works with SubsRelay unchanged:
        set the base URL and your key, and call Chat Completions.
      </p>
      <Before keyName="my-app" />
      <H2 id="install">Install</H2>
      <Code code="npm install openai" />
      <Key />
      <H2 id="request">Send a request</H2>
      <Code
        lang="js"
        title="chat.mjs"
        code={`import OpenAI from 'openai'

const client = new OpenAI({
  baseURL: '${base}',
  apiKey: process.env.SUBSRELAY_API_KEY,
})

const response = await client.chat.completions.create({
  model: '${model}',
  messages: [{ role: 'user', content: 'Say hello in five words.' }],
})
console.log(response.choices[0].message.content)`}
      />
      <H2 id="stream">Stream the reply</H2>
      <Code
        lang="js"
        code={`const stream = await client.chat.completions.create({
  model: '${model}',
  messages: [{ role: 'user', content: 'Count to five.' }],
  stream: true,
})
for await (const chunk of stream) process.stdout.write(chunk.choices[0]?.delta?.content ?? '')`}
      />
      <H2 id="models">List models</H2>
      <Code lang="js" code={`for await (const m of client.models.list()) console.log(m.id)`} />
      <Next>
        <li>
          Tool calling works as with OpenAI: see the round trip in <a href="/docs/tools">Tool calling</a>.
        </li>
        <li>
          Send SubsRelay’s headers as request options, for example{' '}
          <code>{"{ headers: { 'X-Agid-New-Session': 'true' } }"}</code> as the second argument of{' '}
          <code>create</code>. See <a href="/docs/sessions">Sessions</a>.
        </li>
        <li>
          Call SubsRelay from a server or script, not from a browser page: it sends no CORS headers, and the
          key would be visible.
        </li>
      </Next>
    </>
  )
}

export function VercelAISDK() {
  return (
    <>
      <p className="lede">
        Use SubsRelay models in the AI SDK through its OpenAI-compatible provider, with{' '}
        <code>generateText</code>, <code>streamText</code> and the rest of the SDK.
      </p>
      <Before keyName="ai-sdk" />
      <H2 id="install">Install</H2>
      <Code code="npm install ai @ai-sdk/openai-compatible" />
      <Key />
      <H2 id="provider">Create the provider</H2>
      <Code
        lang="js"
        title="subsrelay.mjs"
        code={`import { createOpenAICompatible } from '@ai-sdk/openai-compatible'

export const subsrelay = createOpenAICompatible({
  name: 'subsrelay',
  baseURL: '${base}',
  apiKey: process.env.SUBSRELAY_API_KEY,
  includeUsage: true,
})`}
      />
      <p>
        <code>includeUsage</code> asks for token counts on streamed replies too.
      </p>
      <H2 id="generate">Generate and stream text</H2>
      <Code
        lang="js"
        code={`import { generateText, streamText } from 'ai'
import { subsrelay } from './subsrelay.mjs'

const { text } = await generateText({
  model: subsrelay('${model}'),
  prompt: 'Write a haiku about relays.',
})
console.log(text)

const result = streamText({ model: subsrelay('${model}'), prompt: 'Count to five.' })
for await (const part of result.textStream) process.stdout.write(part)`}
      />
      <Next>
        <li>
          Use <code>createOpenAICompatible</code>, not <code>@ai-sdk/openai</code>: the OpenAI provider calls
          the Responses API by default, which SubsRelay doesn’t have.
        </li>
        <li>
          AI SDK tools work: SubsRelay passes them to the model and returns its tool calls. See{' '}
          <a href="/docs/tools">Tool calling</a>.
        </li>
      </Next>
    </>
  )
}

export function LangChainPython() {
  return (
    <>
      <p className="lede">
        Use SubsRelay models in LangChain with <code>ChatOpenAI</code> and a base URL. Chains, agents and
        tools work as with OpenAI.
      </p>
      <Before keyName="langchain" />
      <H2 id="install">Install</H2>
      <Code code="pip install langchain-openai" />
      <Key />
      <H2 id="request">Create the model</H2>
      <Code
        lang="python"
        title="chain.py"
        code={`import os
from langchain_openai import ChatOpenAI

llm = ChatOpenAI(
    model="${model}",
    base_url="${base}",
    api_key=os.environ["SUBSRELAY_API_KEY"],
)
print(llm.invoke("Write a haiku about relays.").content)

for chunk in llm.stream("Count to five."):
    print(chunk.content, end="", flush=True)`}
      />
      <Next>
        <li>
          <code>llm.bind_tools([...])</code> works: SubsRelay passes the tools to the model. See{' '}
          <a href="/docs/tools">Tool calling</a>.
        </li>
        <li>
          Leave <code>use_responses_api</code> off: SubsRelay speaks Chat Completions only.
        </li>
      </Next>
    </>
  )
}

export function LangChainJS() {
  return (
    <>
      <p className="lede">
        Use SubsRelay models in LangChain.js with <code>ChatOpenAI</code>, giving the base URL in{' '}
        <code>configuration</code>.
      </p>
      <Before keyName="langchain" />
      <H2 id="install">Install</H2>
      <Code code="npm install @langchain/openai @langchain/core" />
      <Key />
      <H2 id="request">Create the model</H2>
      <Code
        lang="js"
        title="chain.mjs"
        code={`import { ChatOpenAI } from '@langchain/openai'

const llm = new ChatOpenAI({
  model: '${model}',
  apiKey: process.env.SUBSRELAY_API_KEY,
  configuration: { baseURL: '${base}' },
})
const reply = await llm.invoke('Write a haiku about relays.')
console.log(reply.content)`}
      />
      <Next>
        <li>
          <code>llm.bindTools([...])</code> works: SubsRelay passes the tools to the model. See{' '}
          <a href="/docs/tools">Tool calling</a>.
        </li>
      </Next>
    </>
  )
}

export function LlamaIndex() {
  return (
    <>
      <p className="lede">
        Use SubsRelay models in LlamaIndex with <code>OpenAILike</code>, the LLM for OpenAI-compatible
        servers.
      </p>
      <Before keyName="llamaindex" />
      <H2 id="install">Install</H2>
      <Code code="pip install llama-index-llms-openai-like" />
      <Key />
      <H2 id="request">Create the LLM</H2>
      <Code
        lang="python"
        title="llm.py"
        code={`import os
from llama_index.llms.openai_like import OpenAILike

llm = OpenAILike(
    model="${model}",
    api_base="${base}",
    api_key=os.environ["SUBSRELAY_API_KEY"],
    is_chat_model=True,
    is_function_calling_model=True,
    context_window=200000,
)
print(llm.complete("Write a haiku about relays."))`}
      />
      <ul>
        <li>
          <code>is_chat_model=True</code> sends Chat Completions requests; SubsRelay has no legacy completions
          endpoint.
        </li>
        <li>
          <code>is_function_calling_model=True</code> lets LlamaIndex agents pass tools to the model.
        </li>
        <li>
          <code>context_window</code> tells LlamaIndex how much text fits. Use the model’s own figure.
        </li>
      </ul>
      <H2 id="settings">Use it everywhere</H2>
      <Code
        lang="python"
        code={`from llama_index.core import Settings

Settings.llm = llm`}
      />
      <Next>
        <li>SubsRelay has no embeddings endpoint. Keep your current embedding model for indexes.</li>
      </Next>
    </>
  )
}

export function LiteLLM() {
  return (
    <>
      <p className="lede">
        Call SubsRelay models from LiteLLM by putting <code>openai/</code> in front of the model ID and giving
        the base URL.
      </p>
      <Before keyName="litellm" />
      <H2 id="install">Install</H2>
      <Code code="pip install litellm" />
      <Key />
      <H2 id="request">Send a request</H2>
      <Code
        lang="python"
        title="chat.py"
        code={`import os
from litellm import completion

response = completion(
    model="openai/${model}",
    api_base="${base}",
    api_key=os.environ["SUBSRELAY_API_KEY"],
    messages=[{"role": "user", "content": "Say hello."}],
)
print(response.choices[0].message.content)`}
      />
      <p>
        The <code>openai/</code> prefix tells LiteLLM to use its OpenAI-compatible client. It sends the rest,{' '}
        <code>{model}</code>, to SubsRelay as the model ID.
      </p>
      <H2 id="proxy">In the LiteLLM proxy</H2>
      <p>The same three values go in a model entry of the proxy’s config:</p>
      <Code
        lang="yaml"
        title="config.yaml"
        code={`model_list:
  - model_name: claude-sonnet
    litellm_params:
      model: openai/${model}
      api_base: ${base}
      api_key: os.environ/SUBSRELAY_API_KEY`}
      />
      <Next />
    </>
  )
}

export function PydanticAI() {
  return (
    <>
      <p className="lede">
        Build Pydantic AI agents on SubsRelay models with <code>OpenAIChatModel</code> and an{' '}
        <code>OpenAIProvider</code> pointed at SubsRelay.
      </p>
      <Before keyName="pydantic-ai" />
      <H2 id="install">Install</H2>
      <Code code={'pip install "pydantic-ai-slim[openai]"'} />
      <Key />
      <H2 id="agent">Create an agent</H2>
      <Code
        lang="python"
        title="agent.py"
        code={`import os
from pydantic_ai import Agent
from pydantic_ai.models.openai import OpenAIChatModel
from pydantic_ai.providers.openai import OpenAIProvider

model = OpenAIChatModel(
    "${model}",
    provider=OpenAIProvider(
        base_url="${base}",
        api_key=os.environ["SUBSRELAY_API_KEY"],
    ),
)
agent = Agent(model, instructions="Answer in one sentence.")
result = agent.run_sync("What does SubsRelay do?")
print(result.output)`}
      />
      <Next>
        <li>
          Use <code>OpenAIChatModel</code>: it calls Chat Completions. The Responses model doesn’t work with
          SubsRelay.
        </li>
        <li>
          Agent tools and structured output work; SubsRelay passes tools and <code>response_format</code>{' '}
          through. See <a href="/docs/tools">Tool calling</a> and <a href="/docs/models#params">Parameters</a>
          .
        </li>
      </Next>
    </>
  )
}
