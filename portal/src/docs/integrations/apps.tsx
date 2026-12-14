// Guides for chat apps and automation: Open WebUI, LibreChat, AnythingLLM and n8n.
import { cloudOpen, dockerImage } from '../../shared'
import { base, composeFile } from '../getstarted'
import { Callout, Code, H2, Step, Steps, Terminal } from '../kit'
import { AppSettings, Before, CheckLogs, model } from './common'

const dockerDesktop = 'http://host.docker.internal:8787/v1'
const compose = 'http://agenticid:8787/v1'

// Which base URL an app needs depends on where it runs.
function WhereItRuns({ app, rows }: { app: string; rows: [where: string, url: string][] }) {
  return (
    <>
      <H2 id="address">Pick the address</H2>
      <p>The base URL depends on where {app} runs:</p>
      <table>
        <thead>
          <tr>
            <th>{app} runs…</th>
            <th>Base URL</th>
          </tr>
        </thead>
        <tbody>
          {rows.map(([where, url]) => (
            <tr key={where}>
              <td>{where}</td>
              <td>
                <code>{url}</code>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <p>
        On Linux, a container can’t reach SubsRelay on the host’s <code>127.0.0.1</code>; run it with host
        networking. See <a href="/network#docker">Apps in Docker</a>.
      </p>
    </>
  )
}

export function OpenWebUI() {
  return (
    <>
      <p className="lede">
        Chat with your subscriptions in Open WebUI by adding SubsRelay as an OpenAI connection. Its models
        appear in Open WebUI’s model picker.
      </p>
      <Before keyName="open-webui" />
      <WhereItRuns
        app="Open WebUI"
        rows={[
          ['On this computer, installed with pip or uv', base],
          ['In Docker Desktop on this computer', dockerDesktop],
          ['In Docker on Linux, with --network=host', base],
        ]}
      />
      <p>On Linux, start Open WebUI with host networking. It then listens on port 8080:</p>
      <Code
        code={`docker run -d --network=host -v open-webui:/app/backend/data \\
  --name open-webui --restart always ghcr.io/open-webui/open-webui:main`}
      />
      <H2 id="connect">Add the connection</H2>
      <Steps>
        <Step title="Open the connections">
          <p>
            As an admin, open the <strong>Admin Panel</strong>, then <strong>Settings</strong>, then{' '}
            <strong>Connections</strong>.
          </p>
        </Step>
        <Step title="Add an OpenAI connection">
          <p>
            Under <strong>OpenAI API</strong>, add a connection with the base URL for your setup and your key,
            then save.
          </p>
        </Step>
        <Step title="Choose a model">
          <p>
            Open WebUI reads the model list from SubsRelay. Pick a model such as <code>{model}</code> in a new
            chat.
          </p>
        </Step>
      </Steps>
      <H2 id="check">Check it works</H2>
      <CheckLogs app="Open WebUI" />
      <H2 id="notes">Good to know</H2>
      <ul>
        <li>
          Open WebUI also asks the chat model for titles and tags, and each of those requests counts as a run.
          To save runs, set a different task model in Open WebUI’s admin settings.
        </li>
        <li>
          Claude Code, Codex and Antigravity receive text only: an attached image reaches them as a note that
          it was left out.
        </li>
        <li>
          Open WebUI’s embeddings for documents don’t go through SubsRelay, which has no embeddings endpoint.
        </li>
      </ul>
    </>
  )
}

export function LibreChat() {
  return (
    <>
      <p className="lede">
        Add SubsRelay to LibreChat as a custom endpoint. LibreChat lists its models next to your other
        endpoints.
      </p>
      <Before keyName="librechat" />
      <WhereItRuns
        app="LibreChat"
        rows={[
          ['In Docker Desktop on this computer', dockerDesktop],
          ['On this computer, without Docker', base],
        ]}
      />
      <H2 id="config">Add the endpoint</H2>
      <Steps>
        <Step title="Put the key in .env">
          <p>
            In LibreChat’s <code>.env</code> file, add your key:
          </p>
          <Code title=".env" code="SUBSRELAY_API_KEY=agid_sk_..." />
        </Step>
        <Step title="Add SubsRelay to librechat.yaml">
          <Code
            lang="yaml"
            title="librechat.yaml"
            code={`endpoints:
  custom:
    - name: 'SubsRelay'
      apiKey: '\${SUBSRELAY_API_KEY}'
      baseURL: '${dockerDesktop}'
      models:
        default: ['${model}', 'codex']
        fetch: true`}
          />
          <ul>
            <li>
              <code>fetch: true</code> loads every model your key can use from SubsRelay; <code>default</code>{' '}
              is the list LibreChat shows if that fails.
            </li>
            <li>Use the base URL from the table above for your setup.</li>
          </ul>
        </Step>
        <Step title="Restart LibreChat">
          <p>
            LibreChat reads <code>librechat.yaml</code> when it starts. With Docker, make sure the file is
            mounted into the container, then restart:
          </p>
          <Terminal lines={[{ cmd: 'docker compose down' }, { cmd: 'docker compose up -d' }]} />
        </Step>
      </Steps>
      <H2 id="check">Check it works</H2>
      <CheckLogs app="LibreChat" />
    </>
  )
}

export function AnythingLLM() {
  return (
    <>
      <p className="lede">
        Chat with your documents in AnythingLLM using your subscriptions, through its Generic OpenAI provider.
      </p>
      <Before keyName="anythingllm" />
      <WhereItRuns
        app="AnythingLLM"
        rows={[
          ['As the desktop app on this computer', base],
          ['In Docker Desktop on this computer', dockerDesktop],
        ]}
      />
      <H2 id="setup">Set up</H2>
      <Steps>
        <Step title="Open the LLM settings">
          <p>
            Open AnythingLLM’s settings, then <strong>AI Providers</strong> and <strong>LLM</strong>.
          </p>
        </Step>
        <Step title="Choose Generic OpenAI">
          <p>
            Select <strong>Generic OpenAI</strong> and fill in:
          </p>
          <AppSettings modelNote="Enter it as the chat model name" />
          <p>
            Set <strong>Token context window</strong> to the model’s context size, such as 200000 for Claude,
            and <strong>Max Tokens</strong> to the longest reply you want.
          </p>
        </Step>
        <Step title="Save">
          <p>Save, then start a chat in a workspace.</p>
        </Step>
      </Steps>
      <H2 id="notes">Good to know</H2>
      <ul>
        <li>Keep AnythingLLM’s own embedder for your documents: SubsRelay has no embeddings endpoint.</li>
        <li>A workspace can use its own LLM setting if you want SubsRelay only in some of them.</li>
      </ul>
    </>
  )
}

// n8n's service for the Compose file on the n8n page, indented like SubsRelay's own service.
const n8nService = `  n8n:
    image: n8nio/n8n
    restart: unless-stopped
    ports:
      - '127.0.0.1:5678:5678' # n8n's editor, this computer only
    volumes:
      - n8n-data:/home/node/.n8n`

export function N8n() {
  return (
    <>
      <p className="lede">
        Use your Claude and ChatGPT plans in n8n workflows: in an AI Agent, a Basic LLM Chain or any node that
        takes a chat model.
      </p>
      <Before keyName="n8n" />
      <WhereItRuns
        app="n8n"
        rows={[
          ['On this computer, with npx n8n or the desktop app', base],
          ['In Docker Desktop on this computer', dockerDesktop],
          ...(dockerImage ? [['In the same Compose project as SubsRelay', compose] as [string, string]] : []),
          ['In Docker on Linux, with --network=host', base],
        ]}
      />
      <H2 id="setup">Set up</H2>
      <Steps>
        <Step title="Create a credential">
          <p>
            In n8n, create a <strong>Custom Model Endpoint</strong> credential. Enter the base URL for your
            setup, and your SubsRelay key as the API key.
          </p>
        </Step>
        <Step title="Add the chat model">
          <p>
            Add a <strong>Custom Endpoint Chat Model</strong> node under your AI Agent or Basic LLM Chain.
            Select the credential, keep the API format on Chat Completions, and pick a model from the list.
          </p>
        </Step>
        <Step title="Run the workflow">
          <p>Run it once by hand to see the reply, then check the request log:</p>
          <Terminal lines={[{ cmd: 'agid logs --limit 5' }]} />
        </Step>
      </Steps>
      <p>
        The <strong>OpenAI Chat Model</strong> node also works, with an OpenAI credential whose base URL is
        SubsRelay. Leave its <strong>Use Responses API</strong> option off.
      </p>
      {dockerImage && (
        <>
          <H2 id="compose">Run n8n next to SubsRelay in Docker</H2>
          <p>
            To run both in Docker, add n8n to SubsRelay’s Compose file from{' '}
            <a href="/install#docker">Install with Docker</a>. In the same project, n8n reaches SubsRelay at{' '}
            <code>{compose}</code> with no extra port:
          </p>
          <Code
            lang="yaml"
            title="docker-compose.yml"
            code={composeFile({
              service: n8nService,
              volume: 'n8n-data',
            })}
          />
          <p>
            Start both with <code>docker compose up -d</code>, run <code>agid setup</code> in the SubsRelay
            container as the install page shows, then open n8n at <code>http://127.0.0.1:5678</code>.
          </p>
        </>
      )}
      <H2 id="cloud">n8n Cloud</H2>
      <p>
        {cloudOpen
          ? 'n8n Cloud runs on n8n’s servers, so it needs your SubsRelay Cloud address and a global key instead of the local base URL.'
          : 'n8n Cloud runs on n8n’s servers, which can’t reach your computer. It will work through SubsRelay Cloud, which is coming soon.'}{' '}
        See <a href="/network#cloud">Reach SubsRelay</a>.
      </p>
      <Callout kind="warning" title="Workflows read untrusted text">
        <p>
          Emails, web pages and form posts can carry instructions aimed at the model. Keep n8n’s key on the{' '}
          <code>readonly</code> profile, or <code>chat-only</code> if it only needs chat models.
        </p>
      </Callout>
    </>
  )
}
