// Get started: the docs home, the quickstart, installing and linking a computer.
import {
  BookOpen,
  Boxes,
  Code2,
  Download,
  KeyRound,
  Laptop,
  LifeBuoy,
  Link2,
  Mail,
  Network,
  Plug,
  Rocket,
  SquareTerminal,
  Wrench,
} from 'lucide-react'
import { dockerImage } from '../shared'
import { Installer, portal, web } from '../ui'
import { integrations } from './integrationList'
import { Architecture } from './Diagram'
import {
  Callout,
  Card,
  Cards,
  Code,
  CodeTabs,
  H2,
  Settings,
  Shot,
  Step,
  Steps,
  Terminal,
  type Tab,
} from './kit'

export const base = 'http://127.0.0.1:8787/v1'

export const setKey: Tab[] = [
  { label: 'macOS / Linux', lang: 'sh', code: 'export SUBSRELAY_API_KEY="agid_sk_..."' },
  { label: 'Windows', lang: 'powershell', code: '$env:SUBSRELAY_API_KEY = "agid_sk_..."' },
]
const listModels: Tab[] = [
  {
    label: 'curl',
    lang: 'sh',
    code: `curl ${base}/models \\\n  -H "Authorization: Bearer $SUBSRELAY_API_KEY"`,
  },
  {
    label: 'PowerShell',
    lang: 'powershell',
    code: `$headers = @{ Authorization = "Bearer $env:SUBSRELAY_API_KEY" }
(Invoke-RestMethod ${base}/models -Headers $headers).data.id`,
  },
]
export const firstRequest: Tab[] = [
  {
    label: 'curl',
    lang: 'sh',
    code: `curl ${base}/chat/completions \\
  -H "Authorization: Bearer $SUBSRELAY_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "claude-code/sonnet",
    "messages": [{"role": "user", "content": "Say hello in five words."}]
  }'`,
  },
  {
    label: 'Python',
    lang: 'python',
    title: 'hello.py',
    code: `import os
from openai import OpenAI

client = OpenAI(
    base_url="${base}",
    api_key=os.environ["SUBSRELAY_API_KEY"],
)

response = client.chat.completions.create(
    model="claude-code/sonnet",
    messages=[{"role": "user", "content": "Say hello in five words."}],
)
print(response.choices[0].message.content)`,
  },
  {
    label: 'Node.js',
    lang: 'js',
    title: 'hello.mjs',
    code: `import OpenAI from 'openai'

const client = new OpenAI({
  baseURL: '${base}',
  apiKey: process.env.SUBSRELAY_API_KEY,
})

const response = await client.chat.completions.create({
  model: 'claude-code/sonnet',
  messages: [{ role: 'user', content: 'Say hello in five words.' }],
})
console.log(response.choices[0].message.content)`,
  },
  {
    label: 'PowerShell',
    lang: 'powershell',
    code: `$headers = @{ Authorization = "Bearer $env:SUBSRELAY_API_KEY" }
$body = @{
  model    = "claude-code/sonnet"
  messages = @(@{ role = "user"; content = "Say hello in five words." })
} | ConvertTo-Json -Depth 5
$response = Invoke-RestMethod ${base}/chat/completions -Method Post \`
  -Headers $headers -ContentType "application/json" -Body $body
$response.choices[0].message.content`,
  },
]

export function Overview() {
  return (
    <>
      <p className="lede">
        SubsRelay runs on your computer and turns the AI subscriptions you already pay for, Claude, ChatGPT
        and Google, plus your local models, into one OpenAI-compatible API. Any app that lets you set an
        OpenAI base URL can use them.
      </p>
      <Architecture />
      <H2 id="start">Start here</H2>
      <Cards>
        <Card href="/quickstart" title="Quickstart" icon={<Rocket />}>
          Install, connect a model and make your first request.
        </Card>
        <Card href="/install" title="Install SubsRelay" icon={<Download />}>
          macOS, Linux and Windows installers{dockerImage ? ', and Docker' : ''}.
        </Card>
        <Card href="/account" title="Link your computer" icon={<Link2 />}>
          Connect the app to your free SubsRelay account.
        </Card>
        <Card href="/integrations" title="Integrations" icon={<Boxes />}>
          Guides for {integrations.length} apps and libraries, from n8n and Cline to LangChain.
        </Card>
      </Cards>
      <H2 id="essentials">The essentials</H2>
      <p>
        Every app connects the same way. These are the values you’ll paste into its settings once SubsRelay is
        running.
      </p>
      <Settings
        rows={[
          ['Base URL', base, 'On the computer running SubsRelay'],
          ['API key', 'agid_sk_...', 'Create one for each app in the dashboard or with agid keys create'],
          ['Model', 'claude-code/sonnet', 'Any ID from GET /v1/models'],
        ]}
      />
      <H2 id="how">How it works</H2>
      <Cards columns={3}>
        <Card href="/providers" title="Your subscriptions" icon={<Laptop />}>
          SubsRelay runs the official Claude Code, Codex and Antigravity CLIs, signed in with your own
          accounts.
        </Card>
        <Card href="/keys" title="One key per app" icon={<KeyRound />}>
          Each key has a profile: which models it may use, what an agent may do, and how many runs an hour.
        </Card>
        <Card href="/api" title="One API" icon={<Code2 />}>
          OpenAI Chat Completions with streaming and tool calls, so existing clients work unchanged.
        </Card>
      </Cards>
      <H2 id="guides">Guides</H2>
      <Cards columns={3}>
        <Card href="/providers" title="Providers" icon={<Plug />}>
          Claude Code, Codex, ChatGPT, Antigravity, OpenRouter and local models.
        </Card>
        <Card href="/tools" title="Tool calling" icon={<Wrench />}>
          Give any model your own functions.
        </Card>
        <Card href="/network" title="Reach SubsRelay" icon={<Network />}>
          Base URLs for Docker and other computers.
        </Card>
        <Card href="/keys" title="Keys and profiles" icon={<KeyRound />}>
          What each key may use and do, and its limits.
        </Card>
        <Card href="/api" title="API reference" icon={<Code2 />}>
          Endpoints, fields, headers and errors.
        </Card>
        <Card href="/cli" title="Commands" icon={<SquareTerminal />}>
          Every agid command in one place.
        </Card>
      </Cards>
      <H2 id="help">Get help</H2>
      <Cards columns={3}>
        <Card href="/troubleshooting" title="Troubleshooting" icon={<LifeBuoy />}>
          Errors and what to do about them.
        </Card>
        <Card href={web('/faq')} title="Frequently asked questions" icon={<BookOpen />}>
          Plans, keys, limits and Cloud.
        </Card>
        <Card href="mailto:support@subsrelay.com" title="Contact support" icon={<Mail />}>
          Write to support@subsrelay.com.
        </Card>
      </Cards>
    </>
  )
}

export function Quickstart() {
  return (
    <>
      <p className="lede">
        Install SubsRelay, connect one of your subscriptions or a local model, and make your first API call.
        You need a computer running macOS, Linux or Windows.
      </p>
      <Callout title="What you need">
        <p>At least one of these. You can add the others later.</p>
        <ul>
          <li>A Claude plan, used through Claude Code</li>
          <li>A ChatGPT plan, used through Codex or Sign in with ChatGPT</li>
          <li>A Google account, used through Antigravity (Linux and Windows)</li>
          <li>An OpenRouter API key, for any hosted model</li>
          <li>A local model server such as Ollama or LM Studio</li>
        </ul>
      </Callout>
      <Steps>
        <Step title="Create your free account" id="account">
          <p>
            SubsRelay needs an account, even on Free. Free has no limit on runs or computers, for personal,
            non-commercial use.
          </p>
          <div className="actions">
            <a className="button dark" href={portal()}>
              Create an account
            </a>
            <a className="button" href={portal('/sign-in')}>
              Sign in
            </a>
          </div>
        </Step>
        <Step title="Install the SubsRelay app" id="install">
          <p>
            Run the installer for your system. Review the <a href="/install.sh">shell installer</a> or{' '}
            <a href="/install.ps1">PowerShell installer</a> first if you like. The second line starts
            SubsRelay.
          </p>
          <Installer />
          <p>
            On macOS and Linux the app goes in <code>~/.local/bin</code>. Use the full path,{' '}
            <code>~/.local/bin/agid</code>, until that folder is on your PATH; the installer prints the line
            that adds it.
            {dockerImage && (
              <>
                {' '}
                Docker is on the <a href="/install">install page</a>.
              </>
            )}
          </p>
        </Step>
        <Step title="Run setup and connect your models" id="connect">
          <p>
            The first time you run <code>agid</code> it opens a guided setup in the terminal. It finds Claude
            Code, Codex and Antigravity, lets you pick providers, and hands you to each one’s own sign-in.
            SubsRelay signs each CLI in separately from you, so your own settings and history stay out of API
            runs.
          </p>
          <p>
            Setup then starts SubsRelay in the background, set to start whenever you log in, and opens its
            dashboard in your browser:
          </p>
          <Terminal
            lines={[
              { cmd: 'agid' },
              { out: '…' },
              { out: '✓ Saved settings to ~/.agenticid/config.toml' },
              { out: '' },
              { out: 'Starting SubsRelay in the background. It starts again when you log in;' },
              { out: 'turn that off in the dashboard’s Settings.' },
              { out: `  ✓ SubsRelay is running at ${base}` },
              { out: '' },
              { out: 'Next, in the dashboard: link this computer to your SubsRelay account' },
              { out: 'and create an API key for each program.' },
            ]}
          />
          <p>
            Run <code>agid providers</code> at any time to add or remove providers, and{' '}
            <code>agid sources find</code> to add Ollama or LM Studio. See <a href="/providers">Providers</a>{' '}
            for each one’s details.
          </p>
        </Step>
        <Step title="Finish in the dashboard" id="dashboard">
          <p>
            The dashboard opens on <strong>Get started</strong>. Do its steps in any order. It opens there
            while this computer isn’t linked, has no API key, or has no agent ready.
          </p>
          <Shot
            name="dashboard-get-started"
            alt="The dashboard's Get started page: the code KQ7M-4TZP with an Open portal button while it waits for approval, Claude Code, Codex, Antigravity and OpenRouter ready with Test prompt buttons, a Create key button, and the base URL with integration guides"
            width={1440}
            height={1090}
            address="127.0.0.1:8787/dashboard/#start"
            caption="Get started: link this computer, test your agents, create your first key and connect an app."
          />
          <ul>
            <li>
              <strong>Link this computer</strong>: choose <strong>Link computer</strong>. The dashboard shows a
              code. Choose <strong>Open portal</strong>, sign in, check that the portal shows the same code, and
              choose <strong>Link this machine</strong>. Until a computer is linked, requests get{' '}
              <code>403 account_required</code>. See <a href="/account">Link your computer</a>.
            </li>
            <li>
              <strong>Set up an agent</strong>: <strong>Test prompt</strong> checks that each agent answers.
            </li>
            <li>
              <strong>Create an API key</strong> for the first app that will call SubsRelay.
            </li>
            <li>
              <strong>Send your first request</strong> is done once an app has used one of your keys.{' '}
              <strong>Connect an app</strong> shows the base URL and links to a guide for each popular app and
              library.
            </li>
          </ul>
          <Callout kind="warning" title="Copy the key now">
            <p>
              SubsRelay keeps only a hash of each key, so it can’t show it again. If you lose it, create a new
              one.
            </p>
          </Callout>
          <p>
            To open the dashboard later, run <code>agid dashboard</code>. It prints a sign-in link that works
            once. See <a href="/dashboard">Dashboard</a>.
          </p>
        </Step>
        <Step title="Make your first request" id="request">
          <p>Put the key in an environment variable, so it stays out of your code:</p>
          <CodeTabs tabs={setKey} />
          <p>List the models this key can use:</p>
          <CodeTabs tabs={listModels} />
          <p>
            Then send a chat request. This example uses <code>claude-code/sonnet</code>; swap in any model ID
            from the list.
          </p>
          <CodeTabs tabs={firstRequest} />
          <p>The reply is a standard Chat Completions response:</p>
          <Code
            lang="json"
            title="Response"
            code={`{
  "id": "chatcmpl-…",
  "object": "chat.completion",
  "model": "claude-code/sonnet",
  "choices": [
    {
      "index": 0,
      "finish_reason": "stop",
      "message": { "role": "assistant", "content": "Hello there, nice to meet!" }
    }
  ],
  "usage": { "prompt_tokens": 14, "completion_tokens": 8, "total_tokens": 22 },
  "agid": { "session_id": "ses_…", "tool_calls": 0 }
}`}
          />
          <p>
            Add <code>"stream": true</code> to get the reply as server-sent events, as with OpenAI. The{' '}
            <a href="/api">API reference</a> lists every field, header and error.
          </p>
        </Step>
        <Step title="Give each app its own key" id="key">
          <p>
            Create a key for every app that connects, so you can see its usage and revoke it alone. Open the
            dashboard with <code>agid dashboard</code>, or use the command line:
          </p>
          <Terminal lines={[{ cmd: 'agid keys create --name n8n --profile readonly' }]} />
          <p>
            A key’s <strong>profile</strong> sets which models it may use, what an agent may do on your
            computer and how many runs it can start an hour (60 by default). See{' '}
            <a href="/keys">Keys and profiles</a>.
          </p>
        </Step>
        <Step title="Connect your app" id="app">
          <p>
            Paste the base URL, key and a model ID into any app with an OpenAI-compatible setting.
            Step-by-step guides:
          </p>
          <Cards>
            <Card href="/integrations/n8n" title="n8n" />
            <Card href="/integrations/cline" title="Cline" />
            <Card href="/integrations/open-webui" title="Open WebUI" />
            <Card href="/integrations/openai-python" title="OpenAI Python" />
          </Cards>
          <p>
            <a href="/integrations">All {integrations.length} integrations</a>
          </p>
        </Step>
      </Steps>
    </>
  )
}

// The Compose file for Docker readers: the image release.yml publishes, with the same settings as the
// repository's docker-compose.yml. A guide can add its app's service and that service's volume.
const agidService = `  agenticid:
    image: ghcr.io/lab47x/agenticid:latest
    restart: unless-stopped
    ports:
      - '127.0.0.1:8787:8787' # this computer only
    volumes:
      - agid-data:/data # settings, keys, usage log, CLI installs and sign-ins
      - ./projects:/workspaces # folders the agents may work in
    extra_hosts:
      - 'host.docker.internal:host-gateway' # Ollama or LM Studio on the host`
export const composeFile = (app?: { service: string; volume: string }) =>
  `services:\n${agidService}${app ? '\n' + app.service : ''}\n\nvolumes:\n  agid-data:` +
  (app ? `\n  ${app.volume}:` : '')

export function Install() {
  return (
    <>
      <p className="lede">
        Install the SubsRelay app on the computer where your subscriptions and models should run. The command
        is <code>agid</code>.
      </p>
      <Callout>
        <p>
          You need a SubsRelay account to link the computer, even on Free.{' '}
          <a href={portal()}>Create an account</a> or <a href={portal('/sign-in')}>sign in</a>.
        </p>
      </Callout>
      <H2 id="installer">Run the installer</H2>
      <p>
        Choose your system. Review the <a href="/install.sh">shell installer</a> or{' '}
        <a href="/install.ps1">PowerShell installer</a> before running it if you like. Each one downloads the
        latest release and checks it against the release’s published checksums.
      </p>
      <Installer />
      <p>
        On macOS and Linux, <code>agid</code> goes in <code>~/.local/bin</code>. Use its full path,{' '}
        <code>~/.local/bin/agid</code>, until that folder is on your PATH; the installer prints the line that
        adds it for your shell. On Windows the installer updates PATH for the open PowerShell window, so{' '}
        <code>agid</code> works straight away. To install a particular release, set <code>AGID_VERSION</code>,
        for example <code>AGID_VERSION=v1.2.3</code>.
      </p>
      <H2 id="first-run">Start SubsRelay</H2>
      <p>
        Run <code>agid</code>. The first run opens a guided setup in the terminal: pick providers and sign
        each one in. Setup then starts SubsRelay <a href="/service">in the background</a>, set to start when
        you log in, and opens the <a href="/dashboard">dashboard</a>. Its <strong>Get started</strong> page
        links this computer to your account and creates your first API key. See the{' '}
        <a href="/quickstart#dashboard">quickstart</a>.
      </p>
      <p>
        On a computer with no browser, such as a server you reach over SSH, setup instead offers to link the
        computer and create your first key right in the terminal, or to finish in the dashboard through an SSH
        tunnel, and prints the command for the tunnel.
      </p>
      <p>
        If SubsRelay can’t start in the background, setup offers to run it in the terminal window instead.
        Afterwards, <code>agid</code> opens a small menu, and <code>agid setup</code> runs setup again.
      </p>
      <Terminal lines={[{ cmd: 'agid doctor' }]} title="Check everything" />
      <p>
        <code>agid doctor</code> checks the CLI installs, sign-ins, your settings, the server and your plan.
      </p>
      <H2 id="requirements">Requirements</H2>
      <ul>
        <li>
          Claude Code v2.1.259 or later, and Codex 0.133.0 or later. If you have neither, or yours is too old,
          setup offers to install SubsRelay’s own copy of the official build, kept apart from yours.
        </li>
        <li>
          On Windows, SubsRelay runs only native <code>.exe</code> files. For Claude Code and Codex installed
          with npm, it finds the native <code>claude.exe</code> or <code>codex.exe</code> inside the package.
        </li>
        <li>Antigravity works on Linux and Windows. It isn’t offered on macOS yet.</li>
      </ul>
      <H2 id="docker">Docker</H2>
      {dockerImage ? (
        <>
          <p>
            Save this as <code>docker-compose.yml</code> in a new folder. It runs SubsRelay’s image and keeps
            everything it needs in a volume:
          </p>
          <Code lang="yaml" title="docker-compose.yml" code={composeFile()} />
          <p>
            Start it, then run setup inside the container. Setup installs Claude Code and Codex into the
            volume, signs them in and links the container to your account. Restart once it’s done:
          </p>
          <Terminal
            lines={[
              { cmd: 'docker compose up -d' },
              { cmd: 'docker compose exec -it agenticid agid setup' },
              { cmd: 'docker compose restart agenticid' },
            ]}
          />
          <ul>
            <li>
              The <code>/data</code> volume holds SubsRelay’s settings, keys, usage log, its copies of Claude
              Code and Codex, and their sign-ins.
            </li>
            <li>
              Mount the folders agents may work in at <code>/workspaces</code>.
            </li>
            <li>
              The port is published on the host’s <code>127.0.0.1</code> only. Other containers in the same
              Compose project use <code>http://agenticid:8787/v1</code>.
            </li>
            <li>
              <code>extra_hosts</code> lets SubsRelay reach Ollama or LM Studio on the host, on Linux too.
            </li>
          </ul>
        </>
      ) : (
        <Callout kind="note" title="Coming soon">
          <p>
            SubsRelay’s Docker image isn’t published yet. Install SubsRelay with the installer above; apps
            that run in Docker can still use it. See <a href="/network#docker">Apps in Docker</a>.
          </p>
        </Callout>
      )}
      <H2 id="update">Update</H2>
      <p>
        SubsRelay looks for a new release once a day: a minute after it starts if it hasn’t looked in the last
        24 hours, then every 24 hours. It never installs one by itself. When one is out, the{' '}
        <a href="/dashboard">dashboard</a> shows a notice at the top, the <code>agid</code> menu offers to
        update, and <code>agid doctor</code> says so. To look right away, run <code>agid doctor</code>, which
        always asks, and the dashboard’s notice follows. <code>agid update</code> looks and installs the newest
        release in one go.
      </p>
      <p>
        Choose <strong>Update now</strong> in the dashboard’s notice. SubsRelay downloads the release, checks
        it against the release’s checksums, restarts with it and reloads the page, which takes a few seconds.
        Your keys, settings and sign-ins stay as they are. Or update from a terminal:
      </p>
      <Terminal
        lines={[
          { cmd: 'agid update' },
          { out: 'Updating SubsRelay 1.1.0 to 1.1.1…' },
          { out: '✓ Installed SubsRelay 1.1.1 at /Users/sam/.local/bin/agid' },
          { out: '✓ Restarted SubsRelay in the background with the new version.' },
        ]}
      />
      <p>
        Running the install command again does the same. To install a particular release, use{' '}
        <code>agid update --version v1.2.3</code>. If SubsRelay runs in a terminal (<code>agid serve</code>),
        the update is installed and the running copy keeps the old version until you start it again.
        {dockerImage && (
          <>
            {' '}
            In Docker, pull the new image: <code>docker compose pull && docker compose up -d</code>.
          </>
        )}
      </p>
      <H2 id="uninstall">Uninstall</H2>
      <p>
        Run <code>agid uninstall</code>, choose <strong>Uninstall SubsRelay</strong> in the <code>agid</code>{' '}
        menu, or choose <strong>Review uninstall options</strong> in the dashboard’s Settings. Each asks what
        to remove, shows what goes and what stays, and asks once more:
      </p>
      <ul>
        <li>
          <strong>Remove everything</strong> deletes the program, stops SubsRelay running in the background,
          unlinks this computer from your account, and deletes the data folder (<code>~/.agenticid</code>)
          with your settings, API keys, usage, the agents’ sign-ins for SubsRelay and its own copies of Claude
          Code and Codex.
        </li>
        <li>
          <strong>Remove the program only</strong> deletes the program and stops SubsRelay running in the
          background, but keeps the data folder and the account link. Install SubsRelay again and it carries
          on with the same keys and settings.
        </li>
      </ul>
      <Terminal
        lines={[{ cmd: 'agid uninstall --all' }, { cmd: 'agid uninstall --keep-data' }]}
        title="Skip the first question"
      />
      <p>
        Neither touches your own installs of Claude Code, Codex and other agents, or a working folder outside
        the data folder. On Windows, the running <code>agid.exe</code> is deleted a moment after it exits. If
        SubsRelay can’t reach your account, remove the computer in the <a href={portal()}>portal</a> too.
      </p>
      <H2 id="next">Next steps</H2>
      <Cards>
        <Card href="/quickstart#request" title="Make your first request" icon={<Rocket />} />
        <Card href="/integrations" title="Connect an app" icon={<Boxes />} />
        <Card href="/providers" title="Add more providers" icon={<Plug />} />
        <Card href="/troubleshooting" title="Fix a problem" icon={<LifeBuoy />} />
      </Cards>
    </>
  )
}

export function Account() {
  return (
    <>
      <p className="lede">
        Each computer running SubsRelay is linked to your SubsRelay account. Linking is free and takes one
        approval in your browser.
      </p>
      <H2 id="link">Link a computer</H2>
      <p>
        After setup, the dashboard’s <strong>Get started</strong> page links the computer: choose{' '}
        <strong>Link computer</strong> and follow the same steps as below, with the code shown in the
        dashboard. From the terminal, or to link again after unlinking, run <code>agid link</code>:
      </p>
      <Terminal
        lines={[
          { cmd: 'agid link --name "New laptop"' },
          { out: 'To link this machine to your SubsRelay account, open' },
          { out: '' },
          { out: '  https://portal.subsrelay.com/device?ticket=…' },
          { out: '' },
          { out: 'sign in or sign up (Free is fine), and check that the portal shows this code:' },
          { out: '' },
          { out: '  K7QM-3XPD' },
          { out: '' },
          { out: 'Opened it in your browser.' },
          { out: 'Waiting for you to approve it (until 14:05)…' },
          { out: '✓ Linked. Account sam-4821, plan Free.' },
          { out: 'A running server picks this up within a minute; no restart is needed.' },
        ]}
      />
      <Steps>
        <Step title="Open the address">
          <p>
            <code>agid link</code> opens the portal in your browser. On a server without a browser, open the
            printed address on any device.
          </p>
        </Step>
        <Step title="Check the code">
          <p>
            Sign in or sign up, and check that the portal shows the same code as your terminal or dashboard.
            If it doesn’t, close the page: someone else may have sent you the link.
          </p>
          <Shot
            narrow
            name="portal-link"
            alt="The portal asks Link this machine? and shows the computer's name, platform, account and the code K7QM-3XPD, with Link this machine and Cancel buttons"
            width={540}
            height={602}
            address="portal.subsrelay.com/device"
            caption="The code matches the terminal above."
          />
        </Step>
        <Step title="Approve">
          <p>
            Choose <strong>Link this machine</strong>. The terminal or dashboard confirms once you approve,
            and a running server picks the link up within a minute. We email you whenever a computer is
            linked.
          </p>
        </Step>
      </Steps>
      <Callout kind="note">
        <p>
          <code>--name</code> sets the name shown in the portal. Without it, SubsRelay uses the computer’s
          name.
        </p>
      </Callout>
      <H2 id="checkins">What SubsRelay sends</H2>
      <p>
        <code>agid serve</code> checks in when it starts and every 6 hours. A check-in sends only the app’s
        version and your platform, and learns whether you removed the computer in the portal. Your prompts,
        replies, API keys and provider sign-ins never go to SubsRelay. A computer that can’t reach SubsRelay
        keeps working.
      </p>
      <p>
        <code>agid doctor</code> and the dashboard show the account, the plan and the last check-in. The
        computer’s token is kept in <code>account/</code> in the data folder, readable only by you and never
        by runs.
      </p>
      <H2 id="unlink">Remove a computer</H2>
      <p>
        Run <code>agid unlink</code> on the computer, or remove it under <strong>Machines</strong> in the{' '}
        <a href={portal('/machines')}>portal</a>. After that, its requests get{' '}
        <code>403 account_required</code> until you link it again.
      </p>
      <Terminal lines={[{ cmd: 'agid unlink' }]} />
    </>
  )
}
