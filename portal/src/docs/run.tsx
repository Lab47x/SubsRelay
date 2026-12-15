// Run SubsRelay: the local dashboard, the background service and the command reference.
import { Gauge, KeyRound, Server } from 'lucide-react'
import type { ReactNode } from 'react'
import { dockerImage } from '../shared'
import { Callout, Card, Cards, Code, H2, ShotTabs, Step, Steps, Terminal } from './kit'

export function Dashboard() {
  return (
    <>
      <p className="lede">
        The dashboard runs inside SubsRelay on your computer. It shows what your apps sent, what failed and
        how long it took, and it manages your API keys. Nothing in it leaves your computer.
      </p>
      <H2 id="open">Open it</H2>
      <p>
        Setup opens it for you the first time. After that, with the server running, ask for a sign-in link. It
        opens your browser and works once, within 10 minutes:
      </p>
      <Terminal
        lines={[
          { cmd: 'agid dashboard' },
          { out: 'Open this link within 10 minutes to sign in to the dashboard (it works once):' },
          { out: '  http://127.0.0.1:8787/dashboard/login?token=…' },
        ]}
      />
      <p>
        If you set a dashboard password in <a href="#settings">Settings</a>, you can also go to{' '}
        <code>http://127.0.0.1:8787/dashboard/</code> and sign in with it. When only this computer can reach
        the dashboard, a sign-in lasts 30 days and is renewed as you use it. When other devices can reach it,
        or it’s behind a proxy, a sign-in lasts 12 hours.
      </p>
      <Callout kind="note" title="Too many wrong passwords">
        <p>
          After 5 wrong passwords in 15 minutes, password sign-in pauses. A link from{' '}
          <code>agid dashboard</code> always works, so you can’t lock yourself out.
        </p>
      </Callout>
      <H2 id="pages">What’s in it</H2>
      <ShotTabs
        label="Dashboard pages"
        shots={[
          {
            tab: 'Get started',
            name: 'dashboard-get-started',
            alt: 'The dashboard Get started page: Claude Code and Codex ready with Send a test prompt buttons, the code KQ7M-4TZP to check in the portal, a Create a key button, and guides to connect your first app',
            width: 1440,
            height: 965,
            address: '127.0.0.1:8787/dashboard/#start',
            caption: 'Get started, while this computer waits to be linked.',
          },
          {
            tab: 'Overview',
            name: 'dashboard-overview',
            alt: 'The dashboard Overview: tiles for requests, tokens, estimated cost, error rate, latency and first token, and a bar chart of requests per day by provider',
            width: 1440,
            height: 820,
            address: '127.0.0.1:8787/dashboard/',
            caption: 'Overview for the last 30 days, with requests per day split by provider.',
          },
          {
            tab: 'Usage',
            name: 'dashboard-usage',
            alt: 'The dashboard Usage page: tables of requests, errors, tokens, estimated cost and latency by API key and by model',
            width: 1440,
            height: 645,
            address: '127.0.0.1:8787/dashboard/#usage',
            caption: 'Usage shows which app used what: one row per API key, then one per model.',
          },
          {
            tab: 'Logs',
            name: 'dashboard-logs',
            alt: 'The dashboard Logs page: one row per request with time, key, model, status, latency, tokens, cost, tool calls and error',
            width: 1440,
            height: 820,
            address: '127.0.0.1:8787/dashboard/#logs',
            caption:
              'Logs lists each request. Errors show their code and message, here a client that hung up.',
          },
          {
            tab: 'API keys',
            name: 'dashboard-keys',
            alt: 'The dashboard API keys page: a form to create a key with name, profile, expiry and scope, and a table of keys with Rotate, Disable and Make global buttons',
            width: 1410,
            height: 560,
            address: '127.0.0.1:8787/dashboard/#keys',
            caption: 'API keys: create a key at the top, manage the ones you have below.',
          },
          {
            tab: 'Settings',
            name: 'dashboard-settings',
            alt: 'The dashboard Settings page: the working folder with a Save button, Start at login turned on, who can reach the API, a form to set a dashboard password, and Uninstall SubsRelay',
            width: 1440,
            height: 1108,
            address: '127.0.0.1:8787/dashboard/#settings',
            caption: 'Settings: the working folder, starting at login, the dashboard password and uninstalling.',
          },
        ]}
      />
      <table>
        <thead>
          <tr>
            <th>Page</th>
            <th>What it shows</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>
              <strong>Get started</strong>
            </td>
            <td>
              What’s left to set up: a test prompt for each agent, linking this computer to your account, your
              first API key, and connecting your first app. The dashboard opens here while this computer isn’t
              linked, has no API key, or has no agent ready.
            </td>
          </tr>
          <tr>
            <td>
              <strong>Overview</strong>
            </td>
            <td>
              Requests, tokens, estimated cost, error rate, latency and time to first token, with requests and
              tokens per day. Pick Today, 7, 30 or 90 days at the top. When the computer is linked, the first
              tile shows your plan.
            </td>
          </tr>
          <tr>
            <td>
              <strong>Usage</strong>
            </td>
            <td>The same numbers split by API key and by model.</td>
          </tr>
          <tr>
            <td>
              <strong>Logs</strong>
            </td>
            <td>
              Each request with its key, model, status, time and tokens. Filter by provider, model or errors.
            </td>
          </tr>
          <tr>
            <td>
              <strong>API keys</strong>
            </td>
            <td>
              Create keys, and rotate, disable, enable, revoke or change the scope of the ones you have.
            </td>
          </tr>
          <tr>
            <td>
              <strong>Providers</strong>
            </td>
            <td>Whether each provider is installed and signed in, and every model your keys can call.</td>
          </tr>
          <tr>
            <td>
              <strong>Settings</strong>
            </td>
            <td>
              The working folder, starting at login, a dashboard password, and uninstalling SubsRelay. Also
              shows who can reach the API.
            </td>
          </tr>
        </tbody>
      </table>
      <p>
        When a newer SubsRelay is out, a notice at the top of every page offers <strong>Update now</strong>.
        See <a href="/install#update">Update</a>.
      </p>
      <p>
        <strong>Estimated cost</strong> is what the same tokens would cost on each provider’s pay-as-you-go
        API. Your plans aren’t billed per token, so it’s a guide to the value you get, not a bill.
      </p>
      <H2 id="create-key">Create a key in the dashboard</H2>
      <Steps>
        <Step title="Open API keys">
          <p>Pick a name you’ll recognise later, such as the app that will use it.</p>
        </Step>
        <Step title="Choose a profile, an expiry and a scope">
          <p>
            The profile decides which models and tools the key gets. <strong>Local</strong> keys work only on
            this computer. See <a href="/keys">Keys and profiles</a>.
          </p>
        </Step>
        <Step title="Copy the key">
          <p>It’s shown once. If you lose it, rotate the key to get a new one.</p>
        </Step>
      </Steps>
      <H2 id="settings">Settings</H2>
      <p>Changes here take effect at once, without a restart.</p>
      <ul>
        <li>
          <strong>Working folder</strong>: where agents run, unless a key’s profile names other folders.
          Sessions started in the old folder can’t be continued after a change. When other computers can reach
          SubsRelay, the folder is only shown: change <code>workspace</code> in <code>config.toml</code> on
          this computer and restart SubsRelay.
        </li>
        <li>
          <strong>Start at login</strong>: turn starting SubsRelay when you log in off or on. SubsRelay keeps
          running either way. See <a href="/service">Run in the background</a>.
        </li>
        <li>
          <strong>Dashboard password</strong>: set one to sign in from the browser without{' '}
          <code>agid dashboard</code>. It must be 8 to 72 characters. Changing or removing it asks for the
          current one, and saving signs the dashboard out everywhere else.
        </li>
        <li>
          <strong>Who can reach the API</strong> is shown here. To change it, edit <code>listen</code>,{' '}
          <code>tls_cert</code> and <code>tls_key</code> in <code>config.toml</code> and restart SubsRelay.
          See <a href="/network#lan">Reach SubsRelay</a>.
        </li>
        <li>
          <strong>Uninstall SubsRelay</strong>: remove everything, or the program only. See{' '}
          <a href="/install#uninstall">Uninstall</a>. When other devices can reach the dashboard, uninstall
          on this computer itself with <code>agid uninstall</code>.
        </li>
      </ul>
      <H2 id="cli">Things you do from the terminal</H2>
      <p>The dashboard doesn’t add providers or change profiles. Use the command line for those:</p>
      <ul>
        <li>
          <code>agid providers</code> adds, signs in to or removes providers.
        </li>
        <li>
          <code>agid sources find</code> and <code>agid sources add</code> add local model sources.
        </li>
        <li>
          Profiles live in <code>config.toml</code> in the data folder.
        </li>
      </ul>
      <Callout kind="warning" title="Requests are refused">
        <p>
          If the Overview shows this notice, the computer isn’t linked to your account any more. The notice
          says why. Link it again on the Get started page or with <code>agid link</code>, or see{' '}
          <a href="/account">Link your computer</a>.
        </p>
      </Callout>
    </>
  )
}

const restart: Record<string, string> = {
  macOS: 'launchctl kickstart -k gui/$(id -u)/dev.agenticid',
  Linux: 'systemctl --user restart agenticid',
  Windows: 'schtasks /End /TN AgenticID\nschtasks /Run /TN AgenticID',
}

export function Service() {
  return (
    <>
      <p className="lede">
        Run SubsRelay in the background so your apps can reach it whenever you’re logged in, without a
        terminal window open.
      </p>
      <H2 id="install">Turn it on</H2>
      <p>
        Setup turns this on and starts SubsRelay. Turn starting at login off or on in the dashboard’s{' '}
        <a href="/dashboard#settings">Settings</a>; that leaves SubsRelay running either way. To set it up
        again, for example after moving <code>agid</code>:
      </p>
      <Terminal
        lines={[
          { cmd: 'agid service install' },
          { out: 'SubsRelay will now run in the background and start when you log in.' },
        ]}
      />
      <p>
        It runs as you, not as an administrator, so it needs no administrator terminal and uses the same
        Claude Code and Codex sign-ins you do. Installing it again restarts the copy that’s running. If{' '}
        <code>agid serve</code> is running in a terminal, stop it first: both want the same port. That’s
        8787, unless another program already had it at your first setup: then setup picked the next free
        port and said so, and <code>listen</code> in <code>config.toml</code> shows it.
      </p>
      <H2 id="how">How it runs on each system</H2>
      <table>
        <thead>
          <tr>
            <th>System</th>
            <th>What SubsRelay sets up</th>
            <th>Logs</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>macOS</td>
            <td>
              A launch agent, <code className="nowrap">~/Library/LaunchAgents/dev.agenticid.plist</code>,
              restarted if it stops
            </td>
            <td>
              <code className="nowrap">~/.agenticid/logs/agid.log</code>
            </td>
          </tr>
          <tr>
            <td>Linux</td>
            <td>
              A systemd user service, <code>agenticid</code>, kept running after you log out
            </td>
            <td>
              <code className="nowrap">journalctl --user -u agenticid</code>
            </td>
          </tr>
          <tr>
            <td>Windows</td>
            <td>
              A scheduled task, <code>AgenticID</code>, that starts when you sign in to Windows, with no
              window, on battery too
            </td>
            <td>
              <code className="nowrap">~\.agenticid\logs\agid.log</code>
            </td>
          </tr>
        </tbody>
      </table>
      <p>
        Request logs are in <code>agid logs</code> and the dashboard on every system. The logs above are the
        server’s own messages, useful when it won’t start.
      </p>
      <Callout kind="note" title="Set up with SubsRelay 1.0.0 on Windows?">
        <p>
          A task made by 1.0.0 from an administrator terminal can only be replaced from one. Run{' '}
          <code>schtasks /Delete /TN AgenticID /F</code> in an administrator terminal once, then{' '}
          <code>agid service install</code> in a normal one.
        </p>
      </Callout>
      <H2 id="status">Check it</H2>
      <Code code="agid service status" />
      <p>
        This prints what your system says about the service. <code>agid doctor</code> checks the rest:
        installs, sign-ins, settings and your plan.
      </p>
      <H2 id="restart">Restart after a change</H2>
      <p>
        Adding or removing a provider or a local model source, and editing <code>config.toml</code>, take
        effect when the server restarts. New keys and linking your computer don’t need a restart.
      </p>
      {Object.entries(restart).map(([os, code]) => (
        <Code key={os} title={os} lang={os === 'Windows' ? 'powershell' : 'sh'} code={code} />
      ))}
      <H2 id="uninstall">Remove it</H2>
      <p>
        To stop SubsRelay starting at login but keep it set up, use the dashboard’s{' '}
        <a href="/dashboard#settings">Settings</a>. To remove it:
      </p>
      <Terminal lines={[{ cmd: 'agid service uninstall' }, { out: 'Background service removed.' }]} />
      <p>
        This stops the server and removes what install set up. Your keys and settings stay. To remove
        SubsRelay itself, see <a href="/install#uninstall">Uninstall</a>.
      </p>
      {dockerImage && (
        <Callout kind="note" title="In Docker">
          <p>
            The container runs <code>agid serve</code> as its main process, so setup skips the service. Use
            your container’s restart policy instead. See <a href="/install#docker">Install</a>.
          </p>
        </Callout>
      )}
    </>
  )
}

// A command that wraps only between words, so an option such as --expires never splits.
function Command({ text }: { text: string }) {
  const words = text.split(' ')
  return (
    <code className="command">
      {words.map((word, i) => (
        <span key={i}>
          <span className="nowrap">{word}</span>
          {i < words.length - 1 && ' '}
        </span>
      ))}
    </code>
  )
}

type Row = [command: string, what: ReactNode]
const commands: { id: string; title: string; rows: Row[] }[] = [
  {
    id: 'setup',
    title: 'Set up and providers',
    rows: [
      ['agid', 'Setup on first run. Afterwards, a menu of common tasks.'],
      [
        'agid setup [--yes]',
        <>
          Run the setup wizard again. <code>--yes</code> runs without questions and reads the{' '}
          <a href="#environment">environment variables</a> below.
        </>,
      ],
      ['agid providers', 'Add, sign in to or remove providers. The same wizard as setup.'],
      ['agid login claude-code | codex', 'Sign the CLI in for SubsRelay, in its own settings folder.'],
      ['agid login antigravity', 'Sign Antigravity in for SubsRelay and turn it on (Linux and Windows).'],
      ['agid login chatgpt', 'Sign in with ChatGPT to use your ChatGPT plan as chatgpt/<model>.'],
      ['agid logout chatgpt', 'Sign out of ChatGPT and turn it off.'],
      ['agid doctor', 'Check installs, sign-ins, settings and your plan.'],
    ],
  },
  {
    id: 'account',
    title: 'Account',
    rows: [
      [
        'agid link [--name N]',
        'Link this computer to your SubsRelay account. Opens the browser. The name defaults to the computer’s.',
      ],
      ['agid unlink', 'Remove this computer from your account.'],
    ],
  },
  {
    id: 'server',
    title: 'Server and dashboard',
    rows: [
      [
        'agid serve',
        'Start the API server in this terminal, on 127.0.0.1:8787 unless config.toml sets another address.',
      ],
      [
        'agid serve --listen host:port',
        'Listen on another address. Addresses other than localhost need TLS.',
      ],
      ['agid serve --json-logs', 'Write the server’s log lines as JSON.'],
      ['agid dashboard', 'Print a one-time sign-in link for the dashboard and open it.'],
      [
        'agid service install | status | restart | uninstall',
        'Run the server in the background. See Background service.',
      ],
      [
        'agid update [--version vX.Y.Z]',
        <>
          Install the newest release, or the one given, and restart SubsRelay. See{' '}
          <a href="/install#update">Update</a>.
        </>,
      ],
      [
        'agid uninstall [--all | --keep-data] [--yes]',
        <>
          Remove SubsRelay from this computer: everything, or the program only. See{' '}
          <a href="/install#uninstall">Uninstall</a>.
        </>,
      ],
    ],
  },
  {
    id: 'keys',
    title: 'Keys and profiles',
    rows: [
      [
        'agid keys create --name N [--profile P] [--expires 90d] [--global]',
        'Create a key. The profile defaults to readonly; keys never expire unless you say.',
      ],
      ['agid keys list', 'List keys with their profile, scope, last use and status.'],
      ['agid keys rotate <id>', 'Issue a new key with the same settings and revoke the old one.'],
      ['agid keys disable <id> | enable <id>', 'Refuse a key for a while, then allow it again.'],
      ['agid keys revoke <id>', 'Revoke a key for good.'],
      ['agid keys scope <id> local | global', 'Choose whether a key also works through Cloud.'],
      ['agid profiles', 'List profiles with their models, permissions and limits.'],
    ],
  },
  {
    id: 'sources',
    title: 'Local models and CLIs',
    rows: [
      ['agid sources', 'List local model sources such as Ollama or LM Studio.'],
      [
        'agid sources find [--yes]',
        'Look for Ollama and LM Studio on this computer and add the ones you pick (--yes adds all).',
      ],
      [
        'agid sources add <name> <url> [--models a,b] [--key-stdin]',
        'Add a source by URL. --key-stdin reads its API key from standard input.',
      ],
      ['agid sources remove <name>', 'Remove a source.'],
      ['agid cli', 'Show which Claude Code and Codex each provider runs.'],
      [
        'agid cli install claude-code | codex [--version X]',
        'Install SubsRelay’s own copy, kept apart from yours and updated daily while the server runs.',
      ],
      ['agid cli update [name] | remove <name>', 'Update or remove SubsRelay’s copies.'],
    ],
  },
  {
    id: 'activity',
    title: 'Sessions and logs',
    rows: [
      ['agid sessions', 'List conversations SubsRelay is keeping, with their key, model and folder.'],
      ['agid sessions end <id>', 'End a session so its next request starts fresh.'],
      ['agid logs [--limit 50] [--errors]', 'Show recent requests, or only the ones that failed.'],
      ['agid version', 'Print the version.'],
    ],
  },
]

const environment: [name: string, what: string][] = [
  ['AGID_HOME', 'Data folder. Default ~/.agenticid. Works with every command.'],
  [
    'AGID_PROVIDERS',
    'Comma-separated: claude-code, codex, antigravity, chatgpt, openrouter, ollama, lmstudio. Default: Claude Code and Codex, plus OpenRouter and ChatGPT when set up.',
  ],
  ['AGID_INSTALL', 'Set to 1 to install SubsRelay’s own Claude Code or Codex when missing or too old.'],
  ['AGID_WORKSPACE', 'Folder agents run in by default.'],
  ['AGID_OPENROUTER_KEY', 'OpenRouter API key.'],
  ['AGID_OPENROUTER_MODELS', 'Comma-separated OpenRouter model IDs to offer.'],
  ['AGID_SOURCES', 'Comma-separated name=url local model sources.'],
  ['AGID_LISTEN', 'Listen address, such as 0.0.0.0:8787 in Docker.'],
  ['AGID_DASHBOARD_PASSWORD', 'Dashboard password.'],
  ['AGID_FIRST_KEY_NAME', 'Create a first key with this name and print it.'],
  ['AGID_FIRST_KEY_PROFILE', 'Profile for that key. Default readonly.'],
]

export function Cli() {
  return (
    <>
      <p className="lede">
        Every command the SubsRelay app has. Run <code>agid --help</code> for the same list in your terminal.
      </p>
      <Cards columns={3}>
        <Card href="#keys" title="Keys" icon={<KeyRound />}>
          Create, rotate and revoke API keys.
        </Card>
        <Card href="#server" title="Server" icon={<Server />}>
          Start it, open the dashboard, run it in the background.
        </Card>
        <Card href="#activity" title="Activity" icon={<Gauge />}>
          Sessions and request logs.
        </Card>
      </Cards>
      {commands.map((group) => (
        <section key={group.id}>
          <H2 id={group.id}>{group.title}</H2>
          <table className="commands">
            <thead>
              <tr>
                <th>Command</th>
                <th>What it does</th>
              </tr>
            </thead>
            <tbody>
              {group.rows.map(([command, what]) => (
                <tr key={command}>
                  <td>
                    <Command text={command} />
                  </td>
                  <td>{what}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      ))}
      <H2 id="environment">Setup without questions</H2>
      <p>
        <code>agid setup --yes</code> reads these environment variables, for Docker and scripts. Providers
        that need a browser sign-in must be signed in first with <code>agid login</code>.
      </p>
      <Code
        title="Example"
        code={`AGID_PROVIDERS=claude-code,ollama \\
AGID_FIRST_KEY_NAME=n8n \\
agid setup --yes`}
      />
      <table className="commands">
        <thead>
          <tr>
            <th>Variable</th>
            <th>What it sets</th>
          </tr>
        </thead>
        <tbody>
          {environment.map(([name, what]) => (
            <tr key={name}>
              <td>
                <code className="nowrap">{name}</code>
              </td>
              <td>{what}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <H2 id="data">The data folder</H2>
      <p>
        SubsRelay keeps everything in <code>~/.agenticid</code>, or the folder in <code>AGID_HOME</code>.
        Agent runs can’t read its private files.
      </p>
      <table>
        <thead>
          <tr>
            <th>File or folder</th>
            <th>What it holds</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>
              <code>config.toml</code>
            </td>
            <td>Providers, sources, profiles and the listen address.</td>
          </tr>
          <tr>
            <td>
              <code>secrets.json</code>, <code>secret</code>
            </td>
            <td>API keys for OpenRouter and sources, and the secret that protects your SubsRelay keys.</td>
          </tr>
          <tr>
            <td>
              <code>state.db</code>
            </td>
            <td>Keys (stored hashed), sessions and request logs.</td>
          </tr>
          <tr>
            <td>
              <code>settings/</code>
            </td>
            <td>The Claude Code, Codex and Antigravity sign-ins made with agid login.</td>
          </tr>
          <tr>
            <td>
              <code>chatgpt/</code>
            </td>
            <td>Your ChatGPT sign-in.</td>
          </tr>
          <tr>
            <td>
              <code>account/</code>
            </td>
            <td>This computer’s link to your SubsRelay account.</td>
          </tr>
          <tr>
            <td>
              <code>workspace/</code>
            </td>
            <td>The default folder agents run in.</td>
          </tr>
        </tbody>
      </table>
    </>
  )
}
