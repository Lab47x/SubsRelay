// Build with the API: models and runs, sessions, tool calling, keys and profiles, reaching SubsRelay
// from elsewhere, the API reference and errors.
import { cloudOpen, dockerImage } from '../shared'
import { web } from '../ui'
import { base } from './getstarted'
import { NetworkMap, RequestPath } from './Diagram'
import { Callout, Code, CodeTabs, H2, Settings, Shot, Step, Steps, Terminal } from './kit'

export function Models() {
  return (
    <>
      <p className="lede">
        Every model has an ID of the form <code>provider/model</code>. What happens when you call one depends
        on whether it’s an agent or a chat model.
      </p>
      <H2 id="list">List the models a key can use</H2>
      <CodeTabs
        tabs={[
          {
            label: 'curl',
            lang: 'sh',
            code: `curl ${base}/models -H "Authorization: Bearer $SUBSRELAY_API_KEY"`,
          },
          {
            label: 'Python',
            lang: 'python',
            code: `for model in client.models.list():\n    print(model.id)`,
          },
          {
            label: 'Node.js',
            lang: 'js',
            code: `for await (const model of client.models.list()) console.log(model.id)`,
          },
        ]}
      />
      <Code
        lang="json"
        title="Response"
        code={`{
  "object": "list",
  "data": [
    { "id": "claude-code/opus", "object": "model", "created": 0, "owned_by": "claude-code" },
    { "id": "claude-code/sonnet", "object": "model", "created": 0, "owned_by": "claude-code" },
    { "id": "ollama/qwen3:8b", "object": "model", "created": 0, "owned_by": "ollama" }
  ]
}`}
      />
      <p>
        The list holds only the models the key’s profile allows. A bare provider name such as{' '}
        <code>claude-code</code> is listed only when the provider has no named models, but it still works
        in requests. Claude Code, Codex, Antigravity and local sources also accept model names that aren’t
        listed, and pass them on.
      </p>
      <H2 id="kinds">Agents and chat models</H2>
      <table>
        <thead>
          <tr>
            <th>Kind</th>
            <th>Models</th>
            <th>What a request does</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>Agent</td>
            <td>
              <code>claude-code</code>, <code>codex</code>
            </td>
            <td>
              Runs the CLI as an agent in a run folder on your computer. It can read files and search the web,
              and edit files only under a profile that allows it.
            </td>
          </tr>
          <tr>
            <td>Chat</td>
            <td>
              <code>chatgpt</code>, <code>antigravity</code>, <code>openrouter</code>, local sources
            </td>
            <td>Answers from the conversation. It touches nothing on your computer.</td>
          </tr>
        </tbody>
      </table>
      <p>
        Both kinds take your app’s own function <code>tools</code>. When a request to an agent carries tools,
        the agent’s built-in tools are switched off for that run. See <a href="/tools">Tool calling</a>.
      </p>
      <H2 id="folders">Run folders</H2>
      <p>
        An agent works in the <strong>workspace</strong> you chose in setup, unless the key’s profile names
        other folders. To pick one of those folders for a request, send <code>X-Agid-Cwd</code> with an
        absolute path inside them:
      </p>
      <Code
        lang="sh"
        code={`curl ${base}/chat/completions \\
  -H "Authorization: Bearer $SUBSRELAY_API_KEY" \\
  -H "Content-Type: application/json" \\
  -H "X-Agid-Cwd: /home/sam/projects/website" \\
  -d '{"model": "claude-code/sonnet", "messages": [{"role": "user", "content": "List the TODOs"}]}'`}
      />
      <p>
        A run folder can never be SubsRelay’s data folder or contain it, so runs can’t reach the keys and
        sign-ins kept there.
      </p>
      <H2 id="params">Parameters</H2>
      <ul>
        <li>
          <code>stream: true</code> works for every model.
        </li>
        <li>
          <code>temperature</code> and <code>max_tokens</code> reach OpenRouter and local sources. The CLIs
          ignore them, and ChatGPT plans don’t take them.
        </li>
        <li>
          <code>response_format</code> with a <code>json_schema</code> asks Claude Code, Codex, Antigravity
          and ChatGPT for output that matches the schema. OpenRouter and local sources get it as sent.
        </li>
        <li>
          Images and files reach ChatGPT, OpenRouter and local sources. Claude Code, Codex and Antigravity
          take text prompts, so other parts become a short placeholder such as{' '}
          <code>[image_url omitted]</code>.
        </li>
      </ul>
      <H2 id="limits">Limits and time</H2>
      <p>
        Each run counts against the key’s limits: runs at once, runs an hour, and a time limit per run (10
        minutes under <code>readonly</code>). See <a href="/keys#limits">Keys and profiles</a>. Your
        provider’s own plan limits apply too.
      </p>
    </>
  )
}

export function Sessions() {
  return (
    <>
      <p className="lede">
        Chat Completions is stateless, but Claude Code and Codex keep sessions. SubsRelay connects the two, so
        a conversation continues in the same agent session instead of starting over each turn.
      </p>
      <H2 id="automatic">Automatic: resend the conversation</H2>
      <p>
        When your app resends the whole conversation, as chat apps and n8n’s memory nodes do, SubsRelay
        recognises the earlier messages and resumes the same session, sending the agent only the new message.
        Otherwise it starts a new session with the history folded into the prompt. A conversation is
        recognised when its session was used in the last 24 hours.
      </p>
      <H2 id="explicit">Explicit: name the session</H2>
      <p>
        Send <code>X-Agid-Session</code> (or <code>metadata.session_id</code> in the body) to continue a given
        session. An unknown ID of up to 128 characters starts a session with that name. Every response returns
        the session’s ID in the <code>X-Agid-Session</code> header and in <code>agid.session_id</code>.
      </p>
      <CodeTabs
        tabs={[
          {
            label: 'curl',
            lang: 'sh',
            code: `curl ${base}/chat/completions \\
  -H "Authorization: Bearer $SUBSRELAY_API_KEY" \\
  -H "Content-Type: application/json" \\
  -H "X-Agid-Session: release-notes" \\
  -d '{"model": "claude-code/sonnet", "messages": [{"role": "user", "content": "Now shorten it"}]}'`,
          },
          {
            label: 'Python',
            lang: 'python',
            code: `response = client.chat.completions.create(
    model="claude-code/sonnet",
    messages=[{"role": "user", "content": "Now shorten it"}],
    extra_headers={"X-Agid-Session": "release-notes"},
)`,
          },
          {
            label: 'Node.js',
            lang: 'js',
            code: `const response = await client.chat.completions.create(
  { model: 'claude-code/sonnet', messages: [{ role: 'user', content: 'Now shorten it' }] },
  { headers: { 'X-Agid-Session': 'release-notes' } },
)`,
          },
        ]}
      />
      <table>
        <thead>
          <tr>
            <th>Header</th>
            <th>Effect</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>
              <code>X-Agid-Session: &lt;id&gt;</code>
            </td>
            <td>Continue this session, or start one with this name</td>
          </tr>
          <tr>
            <td>
              <code>X-Agid-New-Session: true</code>
            </td>
            <td>Always start a fresh session</td>
          </tr>
          <tr>
            <td>
              <code>X-Agid-Cwd: &lt;path&gt;</code>
            </td>
            <td>
              Run in this folder. A resumed session keeps its own folder, so asking it for another is refused.
            </td>
          </tr>
          <tr>
            <td>
              <code>X-Agid-Events: summary</code>
            </td>
            <td>
              Stream the agent’s tool activity as <code>delta.reasoning_content</code>
            </td>
          </tr>
        </tbody>
      </table>
      <H2 id="one-at-a-time">One turn at a time</H2>
      <p>
        A session runs one turn at a time. A second turn waits up to 30 seconds, then gets{' '}
        <code>409 session_busy</code>. A session is saved only after its first turn succeeds. Every turn
        checks the session’s folder against the key’s profile as it is now.
      </p>
      <H2 id="manage">List and end sessions</H2>
      <p>
        <code>GET /v1/sessions</code> lists the calling key’s sessions, newest first, and{' '}
        <code>DELETE /v1/sessions/&lt;id&gt;</code> ends one. On the computer itself:
      </p>
      <Terminal lines={[{ cmd: 'agid sessions' }, { cmd: 'agid sessions end <id>' }]} />
    </>
  )
}

export function Tools() {
  return (
    <>
      <p className="lede">
        Send OpenAI function <code>tools</code> with any model, including Claude Code, Codex and Antigravity.
        That’s how agent frameworks such as OpenCode, Cline or n8n’s AI Agent use your subscriptions with
        their own tools.
      </p>
      <H2 id="flow">How it works</H2>
      <Steps>
        <Step title="Your app sends tools">
          <p>
            For that run, the CLI’s own tools (files, commands, web) are switched off and only your tools are
            offered.
          </p>
        </Step>
        <Step title="The model calls one">
          <p>
            The response ends with <code>finish_reason: "tool_calls"</code> and the calls. Several calls in
            one model message come back together. The CLI waits.
          </p>
        </Step>
        <Step title="Your app sends the results">
          <p>
            Send the assistant message with its <code>tool_calls</code>, then one <code>tool</code> message
            per call, as with OpenAI. The same CLI carries on from where it stopped.
          </p>
        </Step>
      </Steps>
      <CodeTabs
        tabs={[
          {
            label: 'Python',
            lang: 'python',
            title: 'tools.py',
            code: `import json, os
from openai import OpenAI

client = OpenAI(base_url="${base}", api_key=os.environ["SUBSRELAY_API_KEY"])
tools = [{
    "type": "function",
    "function": {
        "name": "get_weather",
        "description": "Get the weather for a city",
        "parameters": {
            "type": "object",
            "properties": {"city": {"type": "string"}},
            "required": ["city"],
        },
    },
}]
messages = [{"role": "user", "content": "What's the weather in Paris?"}]

first = client.chat.completions.create(model="claude-code/sonnet", messages=messages, tools=tools)
call = first.choices[0].message.tool_calls[0]
messages.append(first.choices[0].message)
messages.append({"role": "tool", "tool_call_id": call.id, "content": json.dumps({"temp_c": 18})})

final = client.chat.completions.create(model="claude-code/sonnet", messages=messages, tools=tools)
print(final.choices[0].message.content)`,
          },
          {
            label: 'Node.js',
            lang: 'js',
            title: 'tools.mjs',
            code: `import OpenAI from 'openai'

const client = new OpenAI({ baseURL: '${base}', apiKey: process.env.SUBSRELAY_API_KEY })
const tools = [
  {
    type: 'function',
    function: {
      name: 'get_weather',
      description: 'Get the weather for a city',
      parameters: { type: 'object', properties: { city: { type: 'string' } }, required: ['city'] },
    },
  },
]
const messages = [{ role: 'user', content: "What's the weather in Paris?" }]

const first = await client.chat.completions.create({ model: 'claude-code/sonnet', messages, tools })
const call = first.choices[0].message.tool_calls[0]
messages.push(first.choices[0].message)
messages.push({ role: 'tool', tool_call_id: call.id, content: JSON.stringify({ temp_c: 18 }) })

const final = await client.chat.completions.create({ model: 'claude-code/sonnet', messages, tools })
console.log(final.choices[0].message.content)`,
          },
        ]}
      />
      <H2 id="rules">Good to know</H2>
      <ul>
        <li>Only the key that started a run can send its results; any other key gets 404.</li>
        <li>
          A run waits for results for up to 30 minutes, or until its profile’s time limit, and counts as a run
          in progress while it waits. A new user message in the same session ends a run that’s still waiting.
        </li>
        <li>
          If results arrive after the run ended, or after SubsRelay restarted, a new session starts with the
          whole conversation folded in.
        </li>
        <li>
          <code>tool_choice: "none"</code> offers no tools. Other values act as <code>"auto"</code>, because
          the CLIs can’t be forced to call a tool.
        </li>
        <li>
          Codex and Antigravity start a new thread for each turn with tools, with the conversation folded in.
        </li>
        <li>Needs Claude Code v2.1.322, Codex 0.167.0 or Antigravity 1.5.30, or later.</li>
      </ul>
    </>
  )
}

export function Keys() {
  return (
    <>
      <p className="lede">
        Give each app its own API key. A key’s <strong>profile</strong> decides which models it may use, what
        an agent may do on your computer and how many runs it may start.
      </p>
      <H2 id="create">Create a key</H2>
      <p>
        In the dashboard (<code>agid dashboard</code> prints a sign-in link), open <strong>API keys</strong>,
        or use the command line:
      </p>
      <Terminal
        lines={[
          { cmd: 'agid keys create --name n8n --profile readonly' },
          { out: '✓ API key for n8n (shown once; copy it now)' },
          { out: '' },
          { out: '  agid_sk_…' },
          { out: '' },
          { out: `  Base URL   ${base}` },
          { out: `  Models     GET ${base}/models` },
        ]}
      />
      <ul>
        <li>The name (1 to 64 characters) says which app uses the key.</li>
        <li>
          <code>--expires 90d</code> (or <code>720h</code>) sets a lifetime; without it the key never expires.
        </li>
        <li>Keys are shown once and stored only as an HMAC.</li>
      </ul>
      <H2 id="manage">Manage keys</H2>
      <Terminal
        lines={[
          { cmd: 'agid keys list' },
          { cmd: 'agid keys rotate <id>' },
          { cmd: 'agid keys disable <id>' },
          { cmd: 'agid keys enable <id>' },
          { cmd: 'agid keys revoke <id>' },
        ]}
      />
      <ul>
        <li>
          <strong>Rotate</strong> issues a new key with the same name, profile, lifetime, scope and state, and
          revokes the old one in the same step.
        </li>
        <li>
          <strong>Disable</strong> refuses the key (401) until you enable it, for example while you look into
          unexpected use. <strong>Revoke</strong> is final.
        </li>
      </ul>
      <Shot
        name="dashboard-key-details"
        alt="The dashboard's Key details panel for the key OpenCode: its status, profile, scope, creation date, last use and expiry, with Rotate key, Disable key and Revoke key"
        width={1440}
        height={900}
        address="127.0.0.1:8787/dashboard/#keys"
        caption="The same steps in the dashboard: choose Create key on the API keys page, or choose a key to rotate, disable or revoke it."
      />
      <H2 id="profiles">Profiles</H2>
      <table>
        <thead>
          <tr>
            <th>Profile</th>
            <th>Models</th>
            <th>Claude Code</th>
            <th>Codex</th>
            <th>Limits</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>
              <code>readonly</code> (default)
            </td>
            <td>All</td>
            <td>Read, Grep, Glob, WebSearch, WebFetch</td>
            <td>read-only sandbox</td>
            <td>2 at once, 60 an hour, 10 min</td>
          </tr>
          <tr>
            <td>
              <code>workspace-write</code>
            </td>
            <td>All</td>
            <td>Adds Edit and Write</td>
            <td>workspace-write sandbox</td>
            <td>2 at once, 60 an hour, 20 min</td>
          </tr>
          <tr>
            <td>
              <code>chat-only</code>
            </td>
            <td>OpenRouter and ChatGPT</td>
            <td>–</td>
            <td>–</td>
            <td>4 at once, 300 an hour, 5 min</td>
          </tr>
        </tbody>
      </table>
      <p>
        <code>agid profiles</code> lists them. Edit or add profiles in <code>config.toml</code> in the data
        folder (<code>~/.agenticid</code>):
      </p>
      <Code
        lang="toml"
        title="~/.agenticid/config.toml"
        code={`[profiles.website]
  description = "Edit the website repo"
  models = ["claude-code/*", "ollama/*"]
  folders = ["~/projects/website"]
  claude_permission_mode = "acceptEdits"
  claude_allowed_tools = ["Read", "Edit", "Write", "Grep", "Glob"]
  codex_sandbox = "workspace-write"
  max_concurrent = 1
  runs_per_hour = 30
  timeout_seconds = 900`}
      />
      <ul>
        <li>
          <code>models</code> takes <code>*</code> wildcards. Folders are absolute paths; <code>~</code> is
          your home folder.
        </li>
        <li>
          Runs never wait for a person: anything a profile doesn’t allow is denied. <code>agid serve</code>{' '}
          and <code>agid doctor</code> warn about settings that let runs reach SubsRelay’s private files.
        </li>
        <li>
          Adding <code>Bash</code> or another command tool for Claude Code gives up the folder limit for that
          tool; SubsRelay warns about such profiles.
        </li>
      </ul>
      <Callout kind="warning" title="Automations read untrusted text">
        <p>
          Emails and web pages can carry prompt injection. Keep keys used by automations on{' '}
          <code>readonly</code> unless they need to write.
        </p>
      </Callout>
      <H2 id="limits">Limits</H2>
      <p>
        <code>max_concurrent</code> caps how many runs a key has going at once, and <code>runs_per_hour</code>{' '}
        how many start in any hour; <code>0</code> means no limit. Both count across all providers. A run
        counts when it starts, so a request refused first (an unknown model, a folder outside the profile)
        never counts. Over a limit, a key gets <code>429 rate_limit_exceeded</code>, and for the hourly limit
        a <code>Retry-After</code> header says how many seconds to wait.
      </p>
      <H2 id="scope">Local and global keys</H2>
      <p>
        Keys are <strong>local</strong> by default: they work only on requests that reach this computer
        directly, from itself, Docker or your network. A <strong>global</strong> key also works through
        SubsRelay Cloud{cloudOpen ? '' : ', which is coming soon'}. Change it with{' '}
        <code>agid keys scope &lt;id&gt; global</code>, <code>--global</code> on create, or in the dashboard.
      </p>
      <p>
        A global key reaches only runs that stay off your disk outside the run folder: chat models, requests
        with your app’s tools, and Claude Code under a profile without a command tool. Other agent runs answer
        403 to a global key.
      </p>
    </>
  )
}

export function Network() {
  return (
    <>
      <p className="lede">
        SubsRelay listens on <code>127.0.0.1:8787</code>, so at first only apps on the same computer can reach
        it. This page shows the address to use from everywhere else.
      </p>
      <NetworkMap />
      <table>
        <thead>
          <tr>
            <th>Your app runs…</th>
            <th>Base URL</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>On the same computer</td>
            <td>
              <code>{base}</code>
            </td>
          </tr>
          <tr>
            <td>In Docker Desktop (macOS, Windows) on the same computer</td>
            <td>
              <code>http://host.docker.internal:8787/v1</code>
            </td>
          </tr>
          <tr>
            <td>In Docker on Linux, with host networking</td>
            <td>
              <code>{base}</code>
            </td>
          </tr>
          {dockerImage && (
            <tr>
              <td>In the same Compose project as SubsRelay’s container</td>
              <td>
                <code>http://agenticid:8787/v1</code>
              </td>
            </tr>
          )}
          <tr>
            <td>On another computer on your network</td>
            <td>
              <code>https://&lt;computer name&gt;:8787/v1</code>, with TLS
            </td>
          </tr>
          <tr>
            <td>In the cloud, such as n8n Cloud</td>
            <td>SubsRelay Cloud{cloudOpen ? '' : ' (coming soon)'}</td>
          </tr>
        </tbody>
      </table>
      <H2 id="docker">Apps in Docker</H2>
      <p>
        On Docker Desktop, <code>host.docker.internal</code> reaches SubsRelay on the host, and SubsRelay
        accepts that name. On Linux, a container can’t reach the host’s <code>127.0.0.1</code>.{' '}
        {dockerImage ? 'Either run' : 'Run'} the app with host networking, so it uses <code>{base}</code>:
      </p>
      <Code code="docker run --network host …" />
      {dockerImage && (
        <p>
          or run SubsRelay itself in Docker, in the same Compose project as your app (see{' '}
          <a href="/install#docker">Install with Docker</a>), and use <code>http://agenticid:8787/v1</code>.
        </p>
      )}
      <H2 id="lan">Other computers on your network</H2>
      <Steps>
        <Step title="Get a certificate">
          <p>
            Addresses other than localhost need TLS. Use a certificate and key that your other computers trust
            for this computer’s name.
          </p>
        </Step>
        <Step title="Listen on the network">
          <p>
            Edit <code>config.toml</code> in the data folder. The dashboard’s Settings page shows where it is:
          </p>
          <Code
            lang="toml"
            title="config.toml"
            code={`listen = "0.0.0.0:8787"
tls_cert = "/path/to/cert.pem"
tls_key = "/path/to/key.pem"`}
          />
        </Step>
        <Step title="Connect">
          <p>
            Restart the server and use <code>https://</code> with the computer’s name, such as{' '}
            <code>https://studio.local:8787/v1</code>. Keep the port closed to the internet.
          </p>
        </Step>
      </Steps>
      <H2 id="host-header">Why “Unknown Host header”?</H2>
      <p>
        On its default address, SubsRelay accepts only <code>127.0.0.1</code>, <code>localhost</code>,{' '}
        <code>[::1]</code> and <code>host.docker.internal</code> with its port in the <code>Host</code>{' '}
        header. Anything else gets <code>421</code>. That stops web pages from reaching it through DNS
        rebinding. A proxy or tunnel that rewrites <code>Host</code> needs to send one of those names.
      </p>
      <H2 id="cloud">From anywhere: SubsRelay Cloud</H2>
      <p>
        {cloudOpen
          ? 'Cloud gives a linked computer a public HTTPS address on its own domain, with traffic encrypted end to end. Assign a machine under Machines in the portal and use the address shown there.'
          : 'Cloud will give a linked computer a public HTTPS address, so apps elsewhere can reach it without opening ports. The relay can’t read the traffic. It’s coming soon: join the waitlist to hear when it opens.'}
      </p>
      {!cloudOpen && (
        <div className="actions">
          <a className="button dark" href={web('/waitlist')}>
            Join the waitlist
          </a>
        </div>
      )}
    </>
  )
}

export function ApiReference() {
  return (
    <>
      <p className="lede">
        SubsRelay speaks the OpenAI Chat Completions API at <code>{base}</code>. This page lists what it
        accepts and what it adds.
      </p>
      <H2 id="auth">Authentication</H2>
      <p>
        Send the key as a bearer token. <code>X-Api-Key: agid_sk_…</code> works too.
      </p>
      <Code code={`Authorization: Bearer agid_sk_...`} lang="text" title="Header" />
      <H2 id="endpoints">Endpoints</H2>
      <table>
        <thead>
          <tr>
            <th>Endpoint</th>
            <th>Purpose</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>
              <code>GET /v1/models</code>
            </td>
            <td>Models the key’s profile allows</td>
          </tr>
          <tr>
            <td>
              <code>POST /v1/chat/completions</code>
            </td>
            <td>Chat Completions, streamed or not</td>
          </tr>
          <tr>
            <td>
              <code>GET /v1/sessions</code>
            </td>
            <td>The key’s agent sessions</td>
          </tr>
          <tr>
            <td>
              <code>DELETE /v1/sessions/&#123;id&#125;</code>
            </td>
            <td>End a session</td>
          </tr>
          <tr>
            <td>
              <code>GET /healthz</code>
            </td>
            <td>Liveness, no key needed</td>
          </tr>
        </tbody>
      </table>
      <Callout title="Not supported">
        <p>
          The Responses API (<code>/v1/responses</code>), Anthropic’s Messages API, embeddings, images and
          audio endpoints. Apps that only speak those can’t use SubsRelay yet. SubsRelay sends no CORS
          headers, so call it from a server or desktop app, not from a web page’s script.
        </p>
      </Callout>
      <H2 id="request">Chat request</H2>
      <table>
        <thead>
          <tr>
            <th>Field</th>
            <th>Notes</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>
              <code>model</code>
            </td>
            <td>
              Required. An ID from <code>/v1/models</code>.
            </td>
          </tr>
          <tr>
            <td>
              <code>messages</code>
            </td>
            <td>Required. System, user, assistant and tool messages; text or content parts.</td>
          </tr>
          <tr>
            <td>
              <code>stream</code>
            </td>
            <td>Server-sent events, ending with a usage chunk.</td>
          </tr>
          <tr>
            <td>
              <code>tools</code>, <code>tool_choice</code>
            </td>
            <td>
              Function tools for every model. See <a href="/tools">Tool calling</a>.
            </td>
          </tr>
          <tr>
            <td>
              <code>response_format</code>
            </td>
            <td>
              <code>json_schema</code> for structured output. See <a href="/models#params">Parameters</a>.
            </td>
          </tr>
          <tr>
            <td>
              <code>metadata.session_id</code>
            </td>
            <td>
              Same as the <code>X-Agid-Session</code> header.
            </td>
          </tr>
          <tr>
            <td>Others</td>
            <td>Passed to OpenRouter and local sources as sent.</td>
          </tr>
        </tbody>
      </table>
      <H2 id="headers">SubsRelay headers</H2>
      <Settings
        rows={[
          [
            'Session',
            'X-Agid-Session: <id>',
            'Continue or name an agent session; also returned on responses',
          ],
          ['New session', 'X-Agid-New-Session: true', 'Always start fresh'],
          ['Folder', 'X-Agid-Cwd: /absolute/path', 'Run in this folder; it must be inside the profile’s'],
          ['Events', 'X-Agid-Events: summary', 'Stream tool activity as delta.reasoning_content'],
        ]}
      />
      <H2 id="response">Response</H2>
      <p>
        A standard <code>chat.completion</code>. Responses from Claude Code and Codex models also carry an{' '}
        <code>agid</code> object with the session ID and how many tools the agent used.
      </p>
      <Code
        lang="json"
        title="Response"
        code={`{
  "id": "chatcmpl-…",
  "object": "chat.completion",
  "created": 1797272946,
  "model": "claude-code/sonnet",
  "choices": [
    { "index": 0, "finish_reason": "stop", "message": { "role": "assistant", "content": "…" } }
  ],
  "usage": { "prompt_tokens": 1520, "completion_tokens": 212, "total_tokens": 1732 },
  "agid": { "session_id": "ses_…", "tool_calls": 3 }
}`}
      />
      <H2 id="errors">Errors</H2>
      <p>Errors use OpenAI’s shape:</p>
      <Code
        lang="json"
        code={`{
  "error": {
    "message": "Unknown model \\"claude-code/sonet\\". GET /v1/models lists the models this key can use.",
    "type": "model_not_found",
    "code": "model_not_found"
  }
}`}
      />
      <p>
        <a href="/troubleshooting">Troubleshooting</a> lists every status and what to do.
      </p>
    </>
  )
}

const errors: [status: string, type: string, meaning: string, fix: string][] = [
  [
    '401',
    'invalid_api_key',
    'The key is missing, unknown, revoked, expired or disabled.',
    'Check the Authorization header. Create a new key, or enable a disabled one.',
  ],
  [
    '403',
    'account_required',
    'This computer isn’t linked to a SubsRelay account.',
    'Run agid link on it (Free is fine).',
  ],
  [
    '403',
    'permission_denied',
    'The key’s profile doesn’t allow this model or folder, or a local key came through Cloud.',
    'Use a model from GET /v1/models, change the key’s profile, or make it global.',
  ],
  [
    '400',
    'invalid_request_error',
    'The body isn’t valid, a message is missing, or the folder is outside the profile.',
    'Read the message; it names the problem.',
  ],
  ['404', 'model_not_found', 'No provider offers that model ID.', 'Copy an ID from GET /v1/models.'],
  [
    '409',
    'session_busy',
    'The session is already running a turn.',
    'Retry later, or send X-Agid-New-Session: true.',
  ],
  [
    '421',
    'misdirected_request',
    'The Host header isn’t one SubsRelay accepts on its default address.',
    'Use 127.0.0.1, localhost or host.docker.internal. See Reach SubsRelay.',
  ],
  [
    '429',
    'rate_limit_exceeded',
    'The key started too many runs this hour, or has too many going at once.',
    'Wait for Retry-After, or raise the profile’s limits.',
  ],
  [
    '429',
    'rate_limit',
    'Your provider’s plan limit was reached.',
    'Wait for the plan to reset, or use another provider.',
  ],
  ['502', 'provider_error', 'The CLI or provider failed.', 'Run agid doctor and check agid logs --errors.'],
  [
    '503',
    'auth_error',
    'The provider isn’t signed in for SubsRelay.',
    'Run agid login claude-code (or codex, antigravity).',
  ],
  ['503', 'not_installed', 'The CLI is missing or too old.', 'Run agid setup or agid cli update.'],
  ['504', 'timeout', 'The run passed the profile’s time limit.', 'Raise timeout_seconds or ask for less.'],
  [
    '499',
    'client_closed',
    'Only in logs: your app hung up before the reply finished.',
    'Raise the app’s own timeout; agent runs can take minutes.',
  ],
]

export function Troubleshooting() {
  return (
    <>
      <p className="lede">
        Start with <code>agid doctor</code>: it checks the CLI installs, sign-ins, your settings, the server
        and your plan. Then match the error your app shows below.
      </p>
      <Terminal lines={[{ cmd: 'agid doctor' }, { cmd: 'agid logs --errors' }]} />
      <H2 id="checks">Where a request can stop</H2>
      <p>
        Each request passes these checks in order. The error your app gets tells you which one stopped it.
      </p>
      <RequestPath />
      <H2 id="errors">Errors by status</H2>
      <table>
        <thead>
          <tr>
            <th>Status</th>
            <th>Type</th>
            <th>What it means</th>
            <th>What to do</th>
          </tr>
        </thead>
        <tbody>
          {errors.map(([status, type, meaning, fix]) => (
            <tr key={type}>
              <td>{status}</td>
              <td>
                <code>{type}</code>
              </td>
              <td>{meaning}</td>
              <td>{fix}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <H2 id="connect">My app can’t connect</H2>
      <ul>
        <li>
          Check the server is running: <code>curl {base.replace('/v1', '')}/healthz</code>. If not, run{' '}
          <code>agid service status</code> for the background service, or start it in a terminal with{' '}
          <code>agid serve</code>.
        </li>
        <li>
          An app in Docker or on another computer needs another address. See{' '}
          <a href="/network">Reach SubsRelay</a>.
        </li>
        <li>
          The base URL ends in <code>/v1</code>. Some apps add <code>/chat/completions</code> themselves;
          others want the full path. Each <a href="/integrations">integration guide</a> says which.
        </li>
        <li>
          Apps that call a model from their own servers, such as Cursor or n8n Cloud, can’t reach your
          computer until SubsRelay Cloud opens.
        </li>
      </ul>
      <H2 id="signed-out">A provider says it’s signed out</H2>
      <p>
        SubsRelay signs each CLI in separately from you. Sign it in again for SubsRelay, then check with{' '}
        <code>agid doctor</code>:
      </p>
      <Terminal lines={[{ cmd: 'agid login claude-code' }, { cmd: 'agid doctor' }]} />
      <H2 id="dashboard">The dashboard doesn’t open</H2>
      <p>
        The dashboard is at <code>{base.replace('/v1', '/dashboard/')}</code>. If the browser says the
        connection was refused, SubsRelay isn’t running: see <a href="#connect">My app can’t connect</a>.
        Without a dashboard password, sign in with the link from <code>agid dashboard</code>.
      </p>
      <H2 id="path">“agid: command not found”</H2>
      <p>
        On macOS and Linux the installer puts <code>agid</code> in <code>~/.local/bin</code>. Run it as{' '}
        <code>~/.local/bin/agid</code>, or add the line the installer printed to your shell’s profile and open
        a new terminal.
      </p>
      <H2 id="help">Still stuck?</H2>
      <p>
        Write to <a href="mailto:support@subsrelay.com">support@subsrelay.com</a> with what you ran and what{' '}
        <code>agid doctor</code> says. Leave out your API keys.
      </p>
    </>
  )
}
