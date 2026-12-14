// Integrations: how to point other apps at SubsRelay.
import { cloudOpen } from '../shared'
import { portal } from '../ui'
import { base } from './getstarted'
import { Callout, Code, CodeTabs, H2, Settings, Step, Steps, Terminal } from './kit'

export function Integrations() {
  return (
    <>
      <p className="lede">
        Anything that accepts an OpenAI base URL can use SubsRelay. Every app needs the same three values:
      </p>
      <Settings
        rows={[
          ['Base URL', base],
          ['API key', 'agid_sk_...', 'A key of its own, from the dashboard or agid keys create'],
          ['Model', 'claude-code/sonnet', 'Any ID from GET /v1/models'],
        ]}
      />
      <Callout>
        <p>
          SubsRelay accepts connections from its own computer at first. An app in a container or on another
          computer needs a different address; each guide says which.
        </p>
      </Callout>
      <H2 id="n8n">n8n workflows</H2>
      <Steps>
        <Step title="Add a credential">
          <p>
            In n8n, create a <strong>Custom Model Endpoint</strong> credential (or an OpenAI credential) with
            your SubsRelay key and this base URL:
          </p>
          <ul>
            <li>
              n8n on the same computer: <code>{base}</code>
            </li>
            <li>
              n8n in Docker Desktop on the same computer: <code>http://host.docker.internal:8787/v1</code>
            </li>
            <li>
              n8n in the same Compose project as SubsRelay: <code>http://agenticid:8787/v1</code>
            </li>
          </ul>
        </Step>
        <Step title="Add the model to your workflow">
          <p>
            Use the <strong>Custom Endpoint Chat Model</strong> node, for example under an AI Agent or a Basic
            LLM Chain, select the credential and pick a model from the list.
          </p>
        </Step>
      </Steps>
      <p>
        {cloudOpen
          ? 'For n8n Cloud, use your SubsRelay Cloud address instead.'
          : 'n8n Cloud will reach your computer through SubsRelay Cloud, which is coming soon.'}
      </p>
      <H2 id="agents">Coding agents</H2>
      <p>
        In OpenCode, Hermes and similar agents, add a custom OpenAI-compatible provider. Set the base URL and
        a model ID, and give the agent your SubsRelay key through its secure settings. When an agent sends its
        own tools, SubsRelay turns off the CLI’s built-in tools for that run and offers only the agent’s, so
        tool calling works as with any other model.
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
        "claude-code/sonnet": { "name": "Claude Sonnet (Claude Code)" },
        "codex": { "name": "Codex" }
      }
    }
  }
}`}
      />
      <H2 id="scripts">Scripts</H2>
      <p>
        Set <code>SUBSRELAY_API_KEY</code> in your environment and point any OpenAI client at SubsRelay. To
        test the connection, list the models:
      </p>
      <CodeTabs
        tabs={[
          {
            label: 'Python',
            lang: 'python',
            code: `import os
from openai import OpenAI

client = OpenAI(base_url="${base}", api_key=os.environ["SUBSRELAY_API_KEY"])
for model in client.models.list():
    print(model.id)`,
          },
          {
            label: 'Node.js',
            lang: 'js',
            code: `import OpenAI from 'openai'

const client = new OpenAI({ baseURL: '${base}', apiKey: process.env.SUBSRELAY_API_KEY })
for await (const model of client.models.list()) console.log(model.id)`,
          },
        ]}
      />
      <H2 id="local">Local models</H2>
      <p>
        Start Ollama or the LM Studio server and load a model. On the computer running SubsRelay, add it as a
        source; its models then appear under the same keys, limits and request log as everything else.
      </p>
      <Terminal
        lines={[
          { cmd: 'agid sources find' },
          { cmd: 'agid sources add lab http://10.0.0.5:8000/v1' },
          { cmd: 'agid sources' },
        ]}
      />
      <p>
        <code>agid sources find</code> looks for Ollama (port 11434) and LM Studio (port 1234).{' '}
        <code>agid sources add</code> adds any other OpenAI-compatible server, whose models are then named{' '}
        <code>lab/&lt;model&gt;</code>. Restart the server after adding or removing a source, and keep the
        model server private.
      </p>
      <H2 id="cloud">Remote access with Cloud</H2>
      {cloudOpen ? (
        <p>
          Use your <a href={portal('/cloud')}>invite code</a> and choose Cloud or Business. Assign a linked
          machine under Machines, then replace the local base URL in your remote app with the HTTPS address
          shown there. Keep the machine awake.
        </p>
      ) : (
        <p>
          Cloud is coming soon. It will give a linked computer a public HTTPS address, so an app elsewhere,
          such as n8n Cloud, can reach it without opening ports. <a href="/waitlist">Join the waitlist</a> to
          hear when it opens.
        </p>
      )}
    </>
  )
}
