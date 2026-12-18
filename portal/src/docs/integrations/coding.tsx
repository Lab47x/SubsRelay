// Guides for coding tools: editors, extensions and terminal agents.
import { cloudOpen } from '../../shared'
import { portal, web } from '../../ui'
import { base, setKey } from '../getstarted'
import { Callout, Code, CodeTabs, H2, Step, Steps, Terminal } from '../kit'
import { AgentNotes, AppSettings, Before, CheckLogs, model } from './common'

// Cline and Roo Code share a settings form.
function OpenAICompatibleForm({ app }: { app: string }) {
  return (
    <Steps>
      <Step title={`Open ${app}’s settings`}>
        <p>Open the {app} panel and its settings (the gear icon), then go to the API provider settings.</p>
      </Step>
      <Step title="Choose OpenAI Compatible">
        <p>
          Set <strong>API Provider</strong> to <strong>OpenAI Compatible</strong> and fill in:
        </p>
        <AppSettings />
      </Step>
      <Step title="Save and start a task">
        <p>
          Save, then give {app} a small task. Pick another model at any time by changing the{' '}
          <strong>Model ID</strong>.
        </p>
      </Step>
    </Steps>
  )
}

export function Cline() {
  return (
    <>
      <p className="lede">
        Run Cline, the coding agent for VS Code, on your Claude or ChatGPT plan through its OpenAI Compatible
        provider.
      </p>
      <Before keyName="cline" />
      <H2 id="setup">Set up</H2>
      <OpenAICompatibleForm app="Cline" />
      <H2 id="check">Check it works</H2>
      <CheckLogs app="Cline" />
      <H2 id="notes">Good to know</H2>
      <AgentNotes app="Cline" />
    </>
  )
}

export function RooCode() {
  return (
    <>
      <p className="lede">
        Run Roo Code’s modes on your Claude or ChatGPT plan through its OpenAI Compatible provider.
      </p>
      <Before keyName="roo-code" />
      <H2 id="setup">Set up</H2>
      <OpenAICompatibleForm app="Roo Code" />
      <H2 id="check">Check it works</H2>
      <CheckLogs app="Roo Code" />
      <H2 id="notes">Good to know</H2>
      <AgentNotes app="Roo Code" />
      <p>
        Roo Code calls its tools through the model’s native tool calling, which SubsRelay supports on every
        model.
      </p>
    </>
  )
}

export function Continue() {
  return (
    <>
      <p className="lede">
        Add SubsRelay models to Continue, in VS Code or JetBrains, for chat, edit and agent mode.
      </p>
      <Before keyName="continue" />
      <H2 id="config">Add a model to config.yaml</H2>
      <p>
        Open Continue’s config: <code>~/.continue/config.yaml</code> (on Windows,{' '}
        <code>%USERPROFILE%\.continue\config.yaml</code>). Add a model under <code>models</code>:
      </p>
      <Code
        lang="yaml"
        title="~/.continue/config.yaml"
        code={`name: My Config
version: 0.0.1
schema: v1

models:
  - name: Claude Sonnet (SubsRelay)
    provider: openai
    model: ${model}
    apiBase: ${base}
    apiKey: agid_sk_...
    useResponsesApi: false
    capabilities:
      - tool_use
    roles:
      - chat
      - edit
      - apply`}
      />
      <ul>
        <li>
          <code>provider: openai</code> with <code>apiBase</code> is how Continue talks to OpenAI-compatible
          servers.
        </li>
        <li>
          <code>useResponsesApi: false</code> keeps Continue on Chat Completions, the only API SubsRelay has.
        </li>
        <li>
          <code>capabilities: [tool_use]</code> tells Continue the model can call tools, so agent mode offers
          them.
        </li>
        <li>
          Leave out the <code>autocomplete</code> role: an agent run takes seconds, too slow for completions
          as you type.
        </li>
      </ul>
      <Callout kind="note" title="The key is in this file">
        <p>
          Keep <code>config.yaml</code> private. The key works only on this computer, and you can revoke it
          with <code>agid keys revoke</code>.
        </p>
      </Callout>
      <H2 id="check">Check it works</H2>
      <CheckLogs app="Continue" />
      <H2 id="notes">Good to know</H2>
      <AgentNotes app="Continue" />
    </>
  )
}

export function Zed() {
  return (
    <>
      <p className="lede">
        Add SubsRelay to Zed as an OpenAI-compatible provider and use its models in the agent panel.
      </p>
      <Before keyName="zed" />
      <H2 id="settings">Add the provider</H2>
      <p>
        Open your Zed settings (<code>zed: open settings</code> in the command palette) and add SubsRelay
        under <code>language_models.openai_compatible</code>:
      </p>
      <Code
        lang="json"
        title="settings.json"
        code={`{
  "language_models": {
    "openai_compatible": {
      "SubsRelay": {
        "api_url": "${base}",
        "available_models": [
          {
            "name": "${model}",
            "display_name": "Claude Sonnet (SubsRelay)",
            "max_tokens": 200000,
            "capabilities": {
              "tools": true,
              "images": false,
              "parallel_tool_calls": false,
              "prompt_cache_key": false
            }
          }
        ]
      }
    }
  }
}`}
      />
      <ul>
        <li>
          <code>name</code> is the SubsRelay model ID. Add an entry for each model you want in Zed’s model
          picker.
        </li>
        <li>
          <code>max_tokens</code> is the model’s context size.
        </li>
        <li>
          <code>images: false</code>: Claude Code, Codex and Antigravity receive text only.
        </li>
      </ul>
      <H2 id="key">Add the key</H2>
      <p>
        Enter your SubsRelay key for the <strong>SubsRelay</strong> provider in the agent panel’s settings, so
        it stays out of <code>settings.json</code>.
      </p>
      <H2 id="check">Check it works</H2>
      <CheckLogs app="Zed" />
      <H2 id="notes">Good to know</H2>
      <AgentNotes app="Zed" />
    </>
  )
}

export function OpenCode() {
  return (
    <>
      <p className="lede">
        Add SubsRelay to OpenCode, the terminal coding agent, as a custom provider. Your Claude and ChatGPT
        plans then appear in its model list.
      </p>
      <Before keyName="opencode" />
      <H2 id="config">Add the provider</H2>
      <p>
        Put this in <code>opencode.json</code> in your project, or in OpenCode’s global config:
      </p>
      <Code
        lang="json"
        title="opencode.json"
        code={`{
  "$schema": "https://opencode.ai/config.json",
  "provider": {
    "subsrelay": {
      "npm": "@ai-sdk/openai-compatible",
      "name": "SubsRelay",
      "options": {
        "baseURL": "${base}",
        "apiKey": "{env:SUBSRELAY_API_KEY}"
      },
      "models": {
        "${model}": { "name": "Claude Sonnet (Claude Code)" },
        "codex": { "name": "Codex" }
      }
    }
  }
}`}
      />
      <ul>
        <li>
          <code>{'{env:SUBSRELAY_API_KEY}'}</code> reads the key from your environment, so it stays out of the
          file.
        </li>
        <li>
          Each key under <code>models</code> is a SubsRelay model ID; <code>name</code> is what OpenCode
          shows.
        </li>
      </ul>
      <H2 id="run">Set the key and start OpenCode</H2>
      <CodeTabs tabs={setKey} />
      <Terminal lines={[{ cmd: 'opencode' }]} />
      <p>
        Choose a SubsRelay model with <code>/models</code>.
      </p>
      <H2 id="notes">Good to know</H2>
      <AgentNotes app="OpenCode" />
    </>
  )
}

export function FactoryDroid() {
  return (
    <>
      <p className="lede">
        Add SubsRelay models to Factory’s Droid as custom models, in the desktop app or in the CLI’s settings
        file. Droid then runs on your Claude and ChatGPT plans.
      </p>
      <Before keyName="droid">
        <li>
          SubsRelay is up to date (<code>agid update</code>). Older versions stop after Droid’s first tool call
          with <code>429 rate_limit_exceeded</code>.
        </li>
      </Before>
      <H2 id="desktop">In the desktop app</H2>
      <Steps>
        <Step title="Add a custom endpoint">
          <p>
            Open <strong>Settings</strong>, then <strong>Custom Models</strong>, and add a model with an
            OpenAI-compatible endpoint. Fill in:
          </p>
          <AppSettings />
        </Step>
        <Step title="Press Enter after the model ID">
          <p>
            Droid adds a model ID to the list only when you press <strong>Enter</strong>. Until a model is in
            the list, <strong>Connect</strong> stays grey. Add more IDs the same way.
          </p>
        </Step>
        <Step title="Connect">
          <p>
            Droid sends one test request to SubsRelay and saves the models. They appear under Custom models in
            the model picker.
          </p>
        </Step>
      </Steps>
      <H2 id="cli">In the CLI</H2>
      <p>
        The CLI and the desktop app read the same file. Add your models to{' '}
        <code>~/.factory/settings.json</code>:
      </p>
      <Code
        lang="json"
        title="~/.factory/settings.json"
        code={`{
  "customModels": [
    {
      "id": "custom:subsrelay-sonnet",
      "model": "${model}",
      "displayName": "Claude Sonnet (SubsRelay)",
      "baseUrl": "${base}",
      "apiKey": "\${SUBSRELAY_API_KEY}",
      "provider": "generic-chat-completion-api",
      "maxOutputTokens": 16384
    }
  ]
}`}
      />
      <ul>
        <li>
          <code>model</code> is a SubsRelay model ID; add one entry for each model you want.
        </li>
        <li>
          <code>{'${SUBSRELAY_API_KEY}'}</code> reads the key from your environment, so it stays out of the
          file.
        </li>
        <li>
          Keep <code>provider</code> as <code>generic-chat-completion-api</code>. SubsRelay serves the Chat
          Completions API, not Anthropic’s Messages API or OpenAI’s Responses API, so Droid’s{' '}
          <code>anthropic</code> and <code>openai</code> providers don’t work with it.
        </li>
      </ul>
      <H2 id="run">Set the key and start Droid</H2>
      <CodeTabs tabs={setKey} />
      <Terminal lines={[{ cmd: 'droid' }]} />
      <p>
        Choose the model with <code>/model</code>, under Custom models. In scripts, name it by its{' '}
        <code>id</code>:
      </p>
      <Terminal lines={[{ cmd: 'droid exec -m custom:subsrelay-sonnet "Summarize this repository"' }]} />
      <H2 id="notes">Good to know</H2>
      <ul>
        <li>
          Droid warns that a SubsRelay model looks like a Claude or OpenAI model and suggests another
          provider. Keep <code>generic-chat-completion-api</code>; the warning is expected.
        </li>
      </ul>
      <AgentNotes app="Droid" />
    </>
  )
}

export function Aider() {
  return (
    <>
      <p className="lede">
        Run Aider, the pair programmer for your terminal, on SubsRelay models through its OpenAI-compatible
        settings.
      </p>
      <Before keyName="aider" />
      <H2 id="env">Point Aider at SubsRelay</H2>
      <CodeTabs
        tabs={[
          {
            label: 'macOS / Linux',
            lang: 'sh',
            code: `export OPENAI_API_BASE=${base}
export OPENAI_API_KEY=agid_sk_...`,
          },
          {
            label: 'Windows',
            lang: 'powershell',
            code: `setx OPENAI_API_BASE ${base}
setx OPENAI_API_KEY agid_sk_...
# setx applies to new terminals: open one before the next step`,
          },
        ]}
      />
      <H2 id="run">Start Aider with a SubsRelay model</H2>
      <Terminal lines={[{ cmd: `aider --model openai/${model}` }]} />
      <p>
        The <code>openai/</code> prefix tells Aider to use the OpenAI-compatible base URL. The rest,{' '}
        <code>{model}</code>, is the SubsRelay model ID.
      </p>
      <H2 id="notes">Good to know</H2>
      <ul>
        <li>
          Aider may warn that it doesn’t know the model’s context size or price. That’s expected for model
          names it hasn’t seen, and harmless.
        </li>
        <li>
          Aider edits files itself, from the model’s replies. The SubsRelay key can stay on the{' '}
          <code>readonly</code> profile.
        </li>
        <li>
          These variables also point other OpenAI tools in the same terminal at SubsRelay. Set them in a
          separate terminal if that’s a problem.
        </li>
      </ul>
    </>
  )
}

export function Goose() {
  return (
    <>
      <p className="lede">
        Point Goose’s OpenAI provider at SubsRelay, in Goose Desktop or from the command line.
      </p>
      <Before keyName="goose" />
      <H2 id="desktop">Goose Desktop</H2>
      <Steps>
        <Step title="Open the providers">
          <p>
            Open <strong>Settings</strong> from the sidebar, then the model settings, and configure providers.
          </p>
        </Step>
        <Step title="Set up OpenAI">
          <p>Configure the OpenAI provider with:</p>
          <AppSettings url="http://127.0.0.1:8787" urlNote="The host only: Goose adds the API path itself" />
        </Step>
        <Step title="Pick the model">
          <p>
            Choose OpenAI as the provider and enter the model ID, such as <code>{model}</code>.
          </p>
        </Step>
      </Steps>
      <H2 id="cli">Goose CLI</H2>
      <Terminal lines={[{ cmd: 'goose configure' }]} />
      <p>
        Choose <strong>Configure Providers</strong>, then <strong>OpenAI</strong>. Enter your SubsRelay key,
        the host <code>http://127.0.0.1:8787</code>, and a model ID. Or set it up with environment variables:
      </p>
      <Code
        code={`export GOOSE_PROVIDER=openai
export GOOSE_MODEL=${model}
export OPENAI_HOST=http://127.0.0.1:8787
export OPENAI_API_KEY=agid_sk_...`}
      />
      <H2 id="notes">Good to know</H2>
      <AgentNotes app="Goose" />
    </>
  )
}

export function Hermes() {
  return (
    <>
      <p className="lede">
        Run Hermes Agent on your subscriptions by giving it SubsRelay as a custom endpoint.
      </p>
      <Before keyName="hermes" />
      <H2 id="setup">Set up</H2>
      <Terminal lines={[{ cmd: 'hermes model' }]} />
      <p>
        Choose <strong>Custom endpoint</strong>, then enter the base URL, your key and a model ID:
      </p>
      <AppSettings />
      <p>
        Or write it in <code>~/.hermes/config.yaml</code>:
      </p>
      <Code
        lang="yaml"
        title="~/.hermes/config.yaml"
        code={`model:
  default: ${model}
  provider: custom
  base_url: ${base}
  api_key: agid_sk_...`}
      />
      <p>Keep this file private: it holds your key.</p>
      <H2 id="notes">Good to know</H2>
      <AgentNotes app="Hermes" />
    </>
  )
}

export function JetBrains() {
  return (
    <>
      <p className="lede">
        Add SubsRelay to JetBrains AI Assistant as an OpenAI-compatible provider, in IntelliJ IDEA, PyCharm,
        WebStorm and the other JetBrains IDEs.
      </p>
      <Before keyName="jetbrains" />
      <H2 id="setup">Set up</H2>
      <Steps>
        <Step title="Open the provider settings">
          <p>
            Go to <strong>Settings | Tools | AI Assistant | Providers &amp; API keys</strong>.
          </p>
        </Step>
        <Step title="Add an OpenAI-compatible provider">
          <p>Choose OpenAI-compatible and fill in:</p>
          <AppSettings />
          <p>
            Turn on <strong>Tool calling</strong>, then select <strong>Test Connection</strong>.
          </p>
        </Step>
        <Step title="Assign the models">
          <p>
            Under <strong>Models Assignment</strong>, choose which SubsRelay models AI Assistant uses for its
            features.
          </p>
        </Step>
      </Steps>
      <H2 id="notes">Good to know</H2>
      <AgentNotes app="AI Assistant" />
    </>
  )
}

export function VSCode() {
  return (
    <>
      <p className="lede">
        Add SubsRelay models to chat in VS Code as a Custom Endpoint. You don’t need a Copilot plan for models
        you bring yourself.
      </p>
      <Before keyName="vscode" />
      <H2 id="setup">Set up</H2>
      <Steps>
        <Step title="Open Manage Language Models">
          <p>
            Run <strong>Chat: Manage Language Models</strong> from the Command Palette, or open it from the
            model picker in chat.
          </p>
        </Step>
        <Step title="Add a Custom Endpoint">
          <p>
            Choose <strong>Add Models</strong>, then <strong>Custom Endpoint</strong>. Give the group a name,
            such as SubsRelay, enter your key, and choose the <strong>Chat Completions</strong> API type.
          </p>
        </Step>
        <Step title="Describe each model">
          <p>
            VS Code opens <code>chatLanguageModels.json</code>. Each model needs the full address of the chat
            endpoint:
          </p>
          <Code
            lang="json"
            title="A model entry"
            code={`{
  "id": "${model}",
  "name": "Claude Sonnet (SubsRelay)",
  "url": "${base}/chat/completions",
  "toolCalling": true,
  "vision": false,
  "maxInputTokens": 200000,
  "maxOutputTokens": 32000
}`}
          />
        </Step>
        <Step title="Pick the model">
          <p>
            Save the file, then choose the model in the chat model picker. Restart VS Code if it’s missing.
          </p>
        </Step>
      </Steps>
      <Callout kind="note" title="Copilot Business and Enterprise">
        <p>
          If your organization manages Copilot, an administrator must allow bringing your own model keys in
          the Copilot policies before Custom Endpoint models work.
        </p>
      </Callout>
      <H2 id="notes">Good to know</H2>
      <AgentNotes app="VS Code" />
    </>
  )
}

export function Cursor() {
  return (
    <>
      <p className="lede">
        Cursor sends model requests from its own servers, not from your computer, so it can’t reach SubsRelay
        at <code>127.0.0.1</code>. It needs an address on the internet: SubsRelay Cloud.
      </p>
      {cloudOpen ? (
        <>
          <H2 id="setup">Set up with Cloud</H2>
          <Steps>
            <Step title="Give your computer a Cloud address">
              <p>
                Assign the computer under <a href={portal('/machines')}>Machines</a> in the portal and copy
                its HTTPS address.
              </p>
            </Step>
            <Step title="Create a global key">
              <Terminal lines={[{ cmd: 'agid keys create --name cursor --global' }]} />
              <p>Only global keys work through Cloud.</p>
            </Step>
            <Step title="Add it to Cursor">
              <p>
                In Cursor’s model settings, enter the key as your OpenAI API key, override the OpenAI base URL
                with your Cloud address, and add the SubsRelay model IDs you want.
              </p>
            </Step>
          </Steps>
        </>
      ) : (
        <>
          <H2 id="cloud">Coming with Cloud</H2>
          <p>
            SubsRelay Cloud will give a linked computer a public HTTPS address without opening ports, which
            Cursor can call. It’s coming soon.
          </p>
          <div className="actions">
            <a className="button dark" href={web('/waitlist')}>
              Join the waitlist
            </a>
          </div>
        </>
      )}
      <H2 id="meanwhile">Meanwhile</H2>
      <p>
        Editors that call the model from your computer work today: <a href="/integrations/cline">Cline</a>,{' '}
        <a href="/integrations/continue">Continue</a>, <a href="/integrations/zed">Zed</a> and{' '}
        <a href="/integrations/vscode">VS Code</a>.
      </p>
    </>
  )
}
