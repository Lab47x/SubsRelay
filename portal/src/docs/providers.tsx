// Connect your models: one page per provider, and an overview to choose between them.
import { Bot, Cpu, Globe, MessageSquare } from 'lucide-react'
import { Claude, Gemini, OpenAI, Ollama } from '../Flow'
import { Callout, Card, Cards, Code, H2, Step, Steps, Terminal } from './kit'

export function Providers() {
  return (
    <>
      <p className="lede">
        A provider is where a model runs: one of your subscriptions, OpenRouter, or a model server on your own
        network. You need at least one. Add or remove them at any time with <code>agid providers</code>.
      </p>
      <table>
        <thead>
          <tr>
            <th>Provider</th>
            <th>You need</th>
            <th>Model IDs</th>
            <th>Runs as</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>
              <a href="/providers/claude-code">Claude Code</a>
            </td>
            <td>A Claude plan</td>
            <td>
              <code>claude-code</code>, <code>claude-code/sonnet</code>
            </td>
            <td>An agent</td>
          </tr>
          <tr>
            <td>
              <a href="/providers/codex">Codex</a>
            </td>
            <td>A ChatGPT plan</td>
            <td>
              <code>codex</code>, <code>codex/&lt;model&gt;</code>
            </td>
            <td>An agent</td>
          </tr>
          <tr>
            <td>
              <a href="/providers/chatgpt">ChatGPT plan</a>
            </td>
            <td>ChatGPT Plus or Pro</td>
            <td>
              <code>chatgpt/&lt;model&gt;</code>
            </td>
            <td>A chat model</td>
          </tr>
          <tr>
            <td>
              <a href="/providers/antigravity">Antigravity</a>
            </td>
            <td>A Google account; Linux or Windows</td>
            <td>
              <code>antigravity</code>, <code>antigravity/&lt;model&gt;</code>
            </td>
            <td>A chat model</td>
          </tr>
          <tr>
            <td>
              <a href="/providers/openrouter">OpenRouter</a>
            </td>
            <td>An OpenRouter account</td>
            <td>
              <code>openrouter/&lt;vendor&gt;/&lt;model&gt;</code>
            </td>
            <td>A chat model</td>
          </tr>
          <tr>
            <td>
              <a href="/providers/local-models">Local models</a>
            </td>
            <td>Ollama, LM Studio or another server</td>
            <td>
              <code>&lt;source&gt;/&lt;model&gt;</code>
            </td>
            <td>A chat model</td>
          </tr>
        </tbody>
      </table>
      <p>
        <code>GET /v1/models</code> lists the IDs a key may use. An <strong>agent</strong> model can read
        files and search the web in its run folder, within the limits of the key’s profile; a{' '}
        <strong>chat model</strong> only answers. Both take your app’s own tools. See{' '}
        <a href="/models">Models and runs</a>.
      </p>
      <H2 id="add">Add or remove a provider</H2>
      <Terminal lines={[{ cmd: 'agid providers' }]} />
      <p>
        This opens the same guided steps as setup: it detects Claude Code, Codex and Antigravity, offers to
        install a missing CLI, hands you to each one’s own sign-in and sends a test prompt. If the server is
        running, restart it to pick up the change.
      </p>
      <H2 id="signins">Sign-ins stay apart from yours</H2>
      <p>
        SubsRelay runs the unmodified <code>claude</code>, <code>codex</code> and <code>agy</code> programs
        with settings folders of its own, inside its data folder. You sign each one in once for SubsRelay,
        even if you already use it yourself. Your personal settings, instructions, hooks, MCP servers and
        history stay out of API runs, and signing out of your own CLI doesn’t break SubsRelay. SubsRelay never
        reads or stores the CLIs’ tokens.
      </p>
      <Terminal
        title="Sign a provider in again"
        lines={[
          { cmd: 'agid login claude-code' },
          { cmd: 'agid login codex' },
          { cmd: 'agid login antigravity' },
          { cmd: 'agid login chatgpt' },
        ]}
      />
      <Cards>
        <Card href="/providers/claude-code" title="Claude Code" icon={<Claude />} />
        <Card href="/providers/codex" title="Codex" icon={<OpenAI />} />
        <Card href="/providers/chatgpt" title="ChatGPT plan" icon={<MessageSquare />} />
        <Card href="/providers/antigravity" title="Antigravity" icon={<Gemini />} />
        <Card href="/providers/openrouter" title="OpenRouter" icon={<Globe />} />
        <Card href="/providers/local-models" title="Local models" icon={<Ollama />} />
      </Cards>
    </>
  )
}

export function ClaudeCode() {
  return (
    <>
      <p className="lede">
        Use your Claude plan through Claude Code, Anthropic’s coding agent. SubsRelay runs the official{' '}
        <code>claude</code> CLI for each request.
      </p>
      <H2 id="setup">Set up</H2>
      <Steps>
        <Step title="Install Claude Code, or let SubsRelay do it">
          <p>
            SubsRelay needs Claude Code v2.1.259 or later (v2.1.322 or later for your app’s own tools). If
            yours is missing or too old, setup offers to install SubsRelay’s own copy of the official build,
            checked against Anthropic’s signature, and keeps it up to date. Your own install is left alone. On
            Windows, a Claude Code installed with npm works: SubsRelay finds the native{' '}
            <code>claude.exe</code> inside the package.
          </p>
        </Step>
        <Step title="Pick Claude Code and sign in">
          <p>
            Run <code>agid providers</code> and pick Claude Code. Setup hands the terminal to Claude Code’s
            own sign-in, which saves to SubsRelay’s settings folder, not yours. On a server without a browser
            it prints a link to open elsewhere.
          </p>
          <Terminal lines={[{ cmd: 'agid login claude-code' }]} />
        </Step>
        <Step title="Call it">
          <Code
            lang="sh"
            code={`curl http://127.0.0.1:8787/v1/chat/completions \\
  -H "Authorization: Bearer $SUBSRELAY_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"model": "claude-code/sonnet", "messages": [{"role": "user", "content": "Summarise README.md"}]}'`}
          />
        </Step>
      </Steps>
      <H2 id="models">Models</H2>
      <table>
        <tbody>
          <tr>
            <td>
              <code>claude-code</code>
            </td>
            <td>Claude Code’s default model</td>
          </tr>
          <tr>
            <td>
              <code>claude-code/opus</code>, <code>claude-code/sonnet</code>, <code>claude-code/haiku</code>
            </td>
            <td>
              Listed by default (<code>models</code> under <code>[claude]</code> in <code>config.toml</code>).
              Other names are passed to Claude Code as they are.
            </td>
          </tr>
        </tbody>
      </table>
      <H2 id="runs">What a run can do</H2>
      <p>
        Without tools in the request, Claude Code works as an agent in the run folder, with only the tools the
        key’s profile allows. With the default <code>readonly</code> profile that is Read, Grep, Glob,
        WebSearch and WebFetch; <code>workspace-write</code> adds Edit and Write. Anything a profile doesn’t
        allow is denied; runs never wait for a person.
      </p>
      <p>
        When your app sends its own <code>tools</code>, Claude Code’s built-in tools are switched off for that
        run and it calls your app’s tools instead. See <a href="/tools">Tool calling</a>.
      </p>
      <Callout kind="note" title="Locked down by default">
        <p>
          Claude Code runs in its restricted mode with only the profile’s tools and no MCP servers from the
          folder or your user settings. The folder’s <code>.claude</code> settings and hooks aren’t loaded.
        </p>
      </Callout>
      <H2 id="cost">Usage and cost</H2>
      <p>
        Requests count against your Claude plan’s limits. The dashboard shows Claude’s own API-equivalent cost
        estimates, which your plan doesn’t bill per token.
      </p>
      <H2 id="own-settings">Use your own Claude Code settings</H2>
      <p>
        To share your personal settings folder with SubsRelay instead, set <code>settings_dir</code>. Your
        hooks, instructions and MCP servers then apply to API runs too.
      </p>
      <Code
        lang="toml"
        title="config.toml"
        code={`[claude]
  enabled = true
  settings_dir = "~/.claude"`}
      />
      <p>
        On macOS, Claude Code keeps SubsRelay’s sign-in in your login keychain, so the background service runs
        as your user.
      </p>
    </>
  )
}

export function Codex() {
  return (
    <>
      <p className="lede">
        Use your ChatGPT plan through Codex, OpenAI’s coding agent. SubsRelay runs the official{' '}
        <code>codex</code> CLI for each request.
      </p>
      <H2 id="setup">Set up</H2>
      <Steps>
        <Step title="Install Codex, or let SubsRelay do it">
          <p>
            SubsRelay needs Codex 0.133.0 or later (0.167.0 or later for your app’s own tools). If yours is
            missing or too old, setup offers to install SubsRelay’s own copy of the official release, checked
            against its published checksums. On Windows, a Codex installed with npm works: SubsRelay finds the
            native <code>codex.exe</code> inside the package.
          </p>
        </Step>
        <Step title="Pick Codex and sign in">
          <p>
            Run <code>agid providers</code> and pick Codex. Setup hands the terminal to Codex’s own sign-in,
            saved to SubsRelay’s settings folder. On a server it uses the device-code flow.
          </p>
          <Terminal lines={[{ cmd: 'agid login codex' }]} />
        </Step>
        <Step title="Call it">
          <Code
            lang="sh"
            code={`curl http://127.0.0.1:8787/v1/chat/completions \\
  -H "Authorization: Bearer $SUBSRELAY_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"model": "codex", "messages": [{"role": "user", "content": "What does this project do?"}]}'`}
          />
        </Step>
      </Steps>
      <H2 id="models">Models</H2>
      <p>
        <code>codex</code> uses Codex’s default model. <code>codex/&lt;model&gt;</code> passes any model name
        to Codex. For subscriptions, SubsRelay checks the Codex sign-in used for runs before
        listing models under <code>/v1/models</code>. Run <code>agid doctor</code> to check that
        sign-in. If it has expired, run <code>agid login codex</code> on the server and refresh
        your client’s model list.
      </p>
      <p>
        Automatic discovery requires a recent Codex model cache that agrees with the CLI and
        differs from its bundled list. If SubsRelay cannot confirm the list, it offers only{' '}
        <code>codex</code>: update Codex or configure the names yourself. With an API key, use the default shortcut or configure
        names. Your plan determines which models work. To choose the names shown in pickers,
        set <code>models</code> in <code>config.toml</code> and restart SubsRelay.
      </p>
      <Code
        lang="toml"
        title="config.toml"
        code={`[codex]
  enabled = true
  models = ["gpt-5.5"]`}
      />
      <H2 id="sandbox">What a run can do</H2>
      <p>
        Codex runs in its <code>read-only</code> sandbox under the <code>readonly</code> profile, or{' '}
        <code>workspace-write</code> under the profile of that name. SubsRelay adds a rule that stops Codex
        reading its private files: settings, keys, secrets, the request log and its CLI sign-ins.
      </p>
      <Callout kind="warning" title="Codex can read your other files">
        <p>
          The sandbox limits writes and network, but commands can still read any file your user can read, such
          as <code>~/.ssh</code>. Keep that in mind before giving a key Codex models.
        </p>
      </Callout>
      <p>
        With your app’s own <code>tools</code>, Codex starts a fresh thread for each turn, with the
        conversation folded in, and calls your tools through its app-server. Codex marks that feature
        experimental. See <a href="/tools">Tool calling</a>.
      </p>
      <H2 id="usage">Usage</H2>
      <p>Requests count against your ChatGPT plan’s Codex limits.</p>
    </>
  )
}

export function ChatGPT() {
  return (
    <>
      <p className="lede">
        Use your ChatGPT Plus or Pro plan as a plain chat model through OpenAI’s{' '}
        <a href="https://developers.openai.com/siwc">Sign in with ChatGPT</a>. No CLI runs: each request goes
        straight to OpenAI, with your app’s own tools.
      </p>
      <H2 id="setup">Set up</H2>
      <Steps>
        <Step title="Sign in">
          <Terminal lines={[{ cmd: 'agid login chatgpt' }]} />
          <p>
            Your browser opens OpenAI’s sign-in page and comes back to <code>http://127.0.0.1:1455</code>{' '}
            (another port if that one is taken). The provider turns on when you finish. Picking ChatGPT in{' '}
            <code>agid providers</code> does the same.
          </p>
          <Callout kind="tip" title="On a server, over SSH or in Docker">
            <p>
              The browser usually runs on another computer and ends on a page that can’t load. Copy that
              page’s address and paste it into the terminal.
            </p>
          </Callout>
        </Step>
        <Step title="Call it">
          <Code
            lang="sh"
            code={`curl http://127.0.0.1:8787/v1/chat/completions \\
  -H "Authorization: Bearer $SUBSRELAY_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"model": "chatgpt/gpt-5.5", "messages": [{"role": "user", "content": "Hello"}]}'`}
          />
        </Step>
      </Steps>
      <H2 id="models">Models</H2>
      <p>
        By default, the models your account offers. To offer only some, list them in <code>config.toml</code>:
      </p>
      <Code lang="toml" title="config.toml" code={`[chatgpt]\n  enabled = true\n  models = ["gpt-5.5"]`} />
      <H2 id="requests">What changes in a request</H2>
      <ul>
        <li>Every request is streamed to OpenAI and not stored there.</li>
        <li>System and developer messages become instructions.</li>
        <li>
          <code>temperature</code>, <code>top_p</code>, <code>max_tokens</code>, <code>user</code> and{' '}
          <code>metadata</code> are left out, since a ChatGPT plan doesn’t take them.
        </li>
        <li>Function tools work. Built-in tools such as web search, and audio input, get a 400.</li>
        <li>Text, images and files work.</li>
      </ul>
      <H2 id="limits">Limits</H2>
      <p>
        Requests count against your plan’s limits; past one, they get 429. At{' '}
        <a href="https://chatgpt.com/settings/usage">chatgpt.com/settings/usage</a> you can see SubsRelay’s
        usage, cap its weekly share of your plan, or disconnect it. The dashboard shows ChatGPT usage at $0.
      </p>
      <H2 id="signout">Sign out</H2>
      <Terminal lines={[{ cmd: 'agid logout chatgpt' }]} />
      <p>
        This revokes the sign-in at OpenAI, deletes it here and turns the provider off. The sign-in is kept in{' '}
        <code>chatgpt/credential.json</code> in the data folder, readable only by you and never by runs.
      </p>
    </>
  )
}

export function Antigravity() {
  return (
    <>
      <p className="lede">
        Use your Google account through Antigravity, Google’s coding CLI (<code>agy</code>). Available on
        Linux and Windows.
      </p>
      <Callout kind="warning" title="Not on macOS yet">
        <p>
          On a Mac, running agy with a home folder of its own makes macOS ask about a missing login keychain,
          so SubsRelay doesn’t offer Antigravity there yet.
        </p>
      </Callout>
      <H2 id="setup">Set up</H2>
      <Steps>
        <Step title="Install Antigravity">
          <p>
            Follow <a href="https://antigravity.google/docs/getting-started">Google’s install steps</a>.
            SubsRelay needs agy 1.5.30 or later. Setup doesn’t install it for you.
          </p>
        </Step>
        <Step title="Sign it in for SubsRelay">
          <Terminal lines={[{ cmd: 'agid login antigravity' }]} />
          <p>
            SubsRelay shows a Google sign-in address. Open it in your own browser, then paste the code the
            page gives you. This turns the provider on.
          </p>
        </Step>
        <Step title="Call it">
          <Code
            lang="sh"
            code={`curl http://127.0.0.1:8787/v1/chat/completions \\
  -H "Authorization: Bearer $SUBSRELAY_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"model": "antigravity", "messages": [{"role": "user", "content": "Hello"}]}'`}
          />
        </Step>
      </Steps>
      <H2 id="models">Models</H2>
      <p>
        <code>antigravity</code> uses agy’s default model; <code>antigravity/&lt;model&gt;</code> takes a name
        from <code>agy models</code>. SubsRelay uses that list for model pickers when you leave
        <code> models</code> empty.
      </p>
      <H2 id="runs">What a run can do</H2>
      <ul>
        <li>
          None of agy’s own file, command or web tools: runs use an agent with no tools, in a folder of
          SubsRelay’s, so the model reads and changes nothing on your computer. If agy still reports a step
          with another tool, SubsRelay stops it and the request fails.
        </li>
        <li>
          Your app’s own <code>tools</code> work. Each such turn starts a new conversation with the history
          folded in.
        </li>
        <li>
          Before every run SubsRelay checks the sign-in. A run without one gets a 503 asking you to run{' '}
          <code>agid login antigravity</code>, and nothing starts.
        </li>
        <li>SubsRelay’s runs turn off agy’s self-update; agy updates itself when you use it yourself.</li>
        <li>Usage shows the tokens agy reports, at $0.</li>
      </ul>
    </>
  )
}

export function OpenRouter() {
  return (
    <>
      <p className="lede">
        Reach any model on OpenRouter, such as Gemini, Llama or Mistral, under the same keys, limits and
        request log as your subscriptions.
      </p>
      <H2 id="setup">Set up</H2>
      <Steps>
        <Step title="Connect your account">
          <p>
            Run <code>agid providers</code> and pick OpenRouter. Sign in through OpenRouter in your browser,
            or paste an API key.
          </p>
        </Step>
        <Step title="Choose models">
          <p>
            Pick the models to offer. They’re saved in <code>config.toml</code>:
          </p>
          <Code
            lang="toml"
            title="config.toml"
            code={`[openrouter]
  enabled = true
  base_url = "https://openrouter.ai/api/v1"
  models = ["google/gemini-2.5-pro"]`}
          />
        </Step>
        <Step title="Call it">
          <Code
            lang="sh"
            code={`curl http://127.0.0.1:8787/v1/chat/completions \\
  -H "Authorization: Bearer $SUBSRELAY_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"model": "openrouter/google/gemini-2.5-pro", "messages": [{"role": "user", "content": "Hello"}]}'`}
          />
        </Step>
      </Steps>
      <H2 id="requests">Requests</H2>
      <p>
        Requests go to OpenRouter as your app sent them, with only the model name changed, so{' '}
        <code>temperature</code>, <code>max_tokens</code>, <code>tools</code> and streaming work as the model
        supports them. The dashboard shows OpenRouter’s reported cost and your remaining credit.
      </p>
      <p>
        The <code>chat-only</code> profile allows only OpenRouter and ChatGPT models, for keys that should
        never reach an agent.
      </p>
      <H2 id="scripts">Set up without prompts</H2>
      <p>
        For scripts and containers, <code>agid setup --yes</code> reads <code>AGID_OPENROUTER_KEY</code> and{' '}
        <code>AGID_OPENROUTER_MODELS</code>.
      </p>
    </>
  )
}

export function LocalModels() {
  return (
    <>
      <p className="lede">
        Offer the models of a server on your computer or network, such as Ollama or LM Studio, under the same
        keys, limits and request log as everything else. Usage shows the tokens the server reports, at $0.
      </p>
      <H2 id="find">Add Ollama or LM Studio</H2>
      <p>
        Start the server and load a model. Setup looks for Ollama (port 11434) and LM Studio (port 1234) and
        offers to add them. To look again:
      </p>
      <Terminal lines={[{ cmd: 'agid sources find' }]} />
      <H2 id="add">Add any OpenAI-compatible server</H2>
      <Terminal
        lines={[
          { cmd: 'agid sources add lab http://10.0.0.5:8000/v1' },
          {
            cmd: 'agid sources add lab http://10.0.0.5:8000/v1 --models qwen3:32b,llama3.3 --key-stdin < key.txt',
          },
        ]}
      />
      <ul>
        <li>
          The name is the prefix of its model IDs, here <code>lab/qwen3:32b</code>. Use lowercase letters,
          digits and dashes; provider names such as <code>codex</code> are taken.
        </li>
        <li>
          Without <code>--models</code>, a source offers whatever the server lists, asked again at most every
          30 seconds. With it, only those models.
        </li>
        <li>
          <code>--key-stdin</code> reads an API key for servers that need one. It’s kept in{' '}
          <code>secrets.json</code>.
        </li>
        <li>Restart the server after adding or removing a source.</li>
      </ul>
      <H2 id="manage">List and remove sources</H2>
      <Terminal lines={[{ cmd: 'agid sources' }, { cmd: 'agid sources remove lab' }]} />
      <p>
        <code>agid sources</code> lists them and checks each one answers.
      </p>
      <H2 id="requests">Requests</H2>
      <p>
        Requests pass through unchanged apart from the model name, so <code>tools</code>,{' '}
        <code>temperature</code> and streaming work as the server supports them.
      </p>
      <Callout kind="note" title="Profiles">
        <p>
          The <code>readonly</code> and <code>workspace-write</code> profiles allow every model.{' '}
          <code>chat-only</code> allows only <code>openrouter/*</code> and <code>chatgpt/*</code>; add{' '}
          <code>"ollama/*"</code> (or your source’s name) to its <code>models</code> to give those keys local
          models too.
        </p>
      </Callout>
      <H2 id="docker">SubsRelay in Docker</H2>
      <p>
        Setup also looks on the host at <code>host.docker.internal</code>. Ollama listens only on 127.0.0.1 by
        default, which a container can’t reach: set <code>OLLAMA_HOST</code> to an address the container can
        reach, such as the Docker bridge (<code>172.17.0.1</code>). <code>0.0.0.0</code> works too, but also
        opens Ollama to your network without a password.
      </p>
      <p>
        For scripts, <code>AGID_PROVIDERS=ollama</code> (or <code>lmstudio</code>) adds a server setup finds,
        and <code>AGID_SOURCES=lab=http://10.0.0.5:8000/v1</code> adds any.
      </p>
      <Cards>
        <Card href="/keys#profiles" title="Profiles" icon={<Cpu />}>
          Decide which keys may use local models.
        </Card>
        <Card href="/models" title="Models and runs" icon={<Bot />}>
          How chat models and agents differ.
        </Card>
      </Cards>
    </>
  )
}
