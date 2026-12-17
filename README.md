# SubsRelay

One local API for your own **Claude Code**, **Codex**, **Antigravity**, **ChatGPT plan**, **local models** and **OpenRouter** accounts.

SubsRelay (`agid`) is a single Go binary that runs on your machine, server or Docker host. It wraps the official `claude`, `codex` and `agy` CLIs, adds your ChatGPT plan, local model servers and OpenRouter for any other model, and serves them all through an **OpenAI-compatible API** with API keys you create for your own programs, such as n8n, scripts, LangChain or the OpenAI SDKs. A built-in dashboard shows usage, cost estimates, latency and errors per key and per model.

- **At least one provider is required**: Claude Code (your Claude plan), Codex (your ChatGPT plan), Antigravity (your Google account; Linux and Windows), ChatGPT (your ChatGPT plan, through Sign in with ChatGPT), OpenRouter (API key) or a local model server. The others are optional.
- **Your sign-ins stay with the CLIs.** SubsRelay runs the unmodified `claude`, `codex` and `agy` binaries, which use their own login. It never reads or stores their tokens. The one exception is the ChatGPT provider, which you turn on yourself with OpenAI's Sign in with ChatGPT (see [ChatGPT plan](#chatgpt-plan)).
- **SubsRelay signs each CLI in separately from you.** It runs Claude Code, Codex and Antigravity with settings folders of its own, so your personal settings, instructions, hooks, MCP servers and history stay out of API runs, and signing out of your own CLI does not break SubsRelay.
- **Single-user by design.** Each person runs their own copy with their own accounts, for their own programs. Do not share keys with other people: Claude and ChatGPT plans are for individual use.
- **Names.** SubsRelay is the product; this repository and its code still use the earlier name, AgenticID. The command stays `agid`, the data folder `~/.agenticid`, settings `AGID_*`, headers `X-Agid-*`, key prefix `agid_sk_` and the background service's name (`agenticid.service`, `dev.agenticid`, the `AgenticID` scheduled task), so existing setups keep working.

## Install

| Platform | Command |
| --- | --- |
| macOS, Linux | `curl -fsSL https://subsrelay.com/install.sh \| sh` |
| Windows (PowerShell) | `irm https://subsrelay.com/install.ps1 \| iex` |
| From source (Go 1.26+) | `go install github.com/lab47x/agenticid/cmd/agid@latest` |
| Docker | see [Docker](#docker) |

The install scripts ask `https://subsrelay.com/download/latest` for the latest release, download its archive and check it against that release's `checksums.txt`, so they work once a `v*` tag has been released (see [Releases](#releases)). `AGID_VERSION=v1.2.3` installs a given release. A build from source does not need a SubsRelay account; release builds do. [docs/self-hosting.md](docs/self-hosting.md) covers running SubsRelay entirely on your own machines, with or without accounts of your own.

### Update

```sh
agid update                    # install the newest release and restart SubsRelay
agid update --version v1.2.3   # install a given release
```

`agid update` replaces the program you run with the newest release, after checking the download against that release's `checksums.txt`, and restarts SubsRelay if it runs in the background, so it runs the new version. Running the install command again does the same. On Windows, where a running `agid.exe` can't be overwritten, both move it aside as `agid.exe.old-…` first and remove that copy at the next update. A SubsRelay running in a terminal (`agid serve`) keeps the old version until you start it again.

SubsRelay looks for a new release once a day: a minute after the server starts if it hasn't looked in the last 24 hours, then every 24 hours (it never installs one by itself). **Update now** and `agid update` always ask for the newest release, whatever the last look found. When one is out, the dashboard shows a notice with the command to run, the `agid` menu offers "Update SubsRelay", and `agid doctor` says so.

The dashboard's notice also has **Update now**, which does the same without a terminal: it installs the newest release over the running program, checked against `checksums.txt`, and restarts SubsRelay on it, and the page reloads once the new version answers. The restart goes through the background service: systemd restarts the unit, launchd starts the agent again once it exits, and on Windows a hidden PowerShell runs the logon task once the old `agid.exe` has exited (switching the task on for that one start if starting at login is off). A SubsRelay running in a terminal is updated on disk and keeps running the old version until you start it again; in Docker, and in builds from source, the notice has no button. The last check is kept in `update.json` in the data folder. Builds from source (version `dev`) don't look.

### Uninstall

```sh
agid uninstall                 # asks what to remove, shows it, and asks again before removing
agid uninstall --all           # everything
agid uninstall --keep-data     # the program only
```

The `agid` menu has the same choice under "Uninstall SubsRelay", and so does the dashboard, at the bottom of Settings: it shows what each choice removes and keeps, asks once more, then SubsRelay stops and deletes its files (a dashboard other devices can reach, on a LAN address or through a proxy or tunnel, doesn't offer it; run `agid uninstall` on the computer). Either way SubsRelay stops running in the background and starting at login, the "SubsRelay dashboard" shortcut goes, and the `agid` program (which serves the dashboard too) is deleted.

- **Remove everything** also unlinks this computer from your SubsRelay account and deletes the data folder (`~/.agenticid`): settings, API keys, usage and logs, the agents' sign-ins for SubsRelay, SubsRelay's own copies of Claude Code and Codex, and the default working folder. If SubsRelay can't reach your account, it unlinks the computer here and asks you to remove it in the portal. On Windows it also takes the program's folder off your PATH when nothing else is in it. A data folder set with `AGID_HOME` loses only SubsRelay's own files, and stays if anything else is in it.
- **Remove the program only** keeps the data folder and the account link. Install SubsRelay again and it carries on with the same keys and settings.

Neither touches a working folder outside the data folder, or your own installs of Claude Code, Codex and other agents and their own sign-ins. On Windows, where a running `agid.exe` can't be deleted, a hidden PowerShell deletes it (and any file still in use) a moment after `agid` exits. If SubsRelay still runs in a terminal (`agid serve`), `agid uninstall` asks you to stop it there first. Add `--yes` to skip the questions, for scripts. In Docker, remove the container instead: `docker compose down` (add `-v` to delete its data too).

**Requirements:** Claude Code v2.1.259 or later, and Codex 0.133.0 or later. If you have neither, or yours is too old, setup installs SubsRelay's own copy (see [CLI installs](#cli-installs)). On Windows, SubsRelay runs only native `.exe` files, never npm's `.cmd` or `.bat` launchers (Windows runs those through `cmd.exe`, which could turn request text into commands). For Claude Code installed with `npm install -g @anthropic-ai/claude-code` and Codex installed with `npm install -g @openai/codex`, SubsRelay finds the native `claude.exe` or `codex.exe` inside the npm package. Otherwise, set `binary` under `[claude]` or `[codex]` in `config.toml` to a `.exe`.

## Set up

Run:

```sh
agid
```

The first run opens a short setup in the terminal, then hands over to the dashboard:

1. Detects Claude Code, Codex and Antigravity and whether each is signed in.
2. Use the arrow keys and Enter to configure one provider at a time. Choose an enabled provider to change it or turn it off. Once at least one provider is on, choose **Save and continue**.
3. Offers to install a CLI that is missing or too old: SubsRelay's **own copy** of the official build, kept apart from yours (see [CLI installs](#cli-installs)).
4. Hands the terminal to each CLI's **own sign-in** (`claude auth login`, `codex login`), which goes to SubsRelay's settings folder for that CLI, not your own. You sign in once more even if you already use the CLI yourself. On a server with no browser it uses the copy-the-link and device-code flows.
5. Signs Antigravity in for SubsRelay, if you picked it (Linux and Windows): `agy login --no-browser` in SubsRelay's own home folder for agy prints a Google sign-in address for you to open and asks for the code. Setup does not install agy; when it is missing, setup links to [Google's install steps](https://antigravity.google/docs/getting-started).
6. Connects OpenRouter through its browser sign-in (OAuth PKCE) or a pasted key, and lets you pick which models to expose.
7. Runs Sign in with ChatGPT, if you picked ChatGPT (see [ChatGPT plan](#chatgpt-plan)).
8. Saves the settings with the defaults (the working folder `workspace` in the data folder, this computer only at `127.0.0.1:8787`, no dashboard password), starts SubsRelay in the background, set to start when you log in (systemd user unit, launchd agent, or Windows logon task), and opens the dashboard with a one-time sign-in link. If it can't run in the background, setup offers to run it in the terminal instead. Over SSH, where no browser opens, setup offers to link the machine and create the first key in the terminal, and `agid dashboard` prints the `ssh -L 8787:127.0.0.1:8787 …` line that opens the dashboard from your own computer.

The dashboard's **Get started** page does the rest: a test prompt for each agent, linking the machine to your SubsRelay account, and your first API key. Its **Settings** page changes the working folder, sets a dashboard password, and turns starting at login off.

If a package manager moves a CLI, SubsRelay searches again when the saved path disappears, including paths saved by older versions or typed into `config.toml`. To switch to another install while the saved one still exists, `agid providers --rediscover` clears saved binary overrides for all providers and searches again. Managed copies and separate sign-ins are kept.

After that, `agid` opens a small menu. Re-run `agid setup` (or `agid providers`) at any time to change providers; it restarts the background SubsRelay with the new settings.

To sign a CLI in again, or for the first time in a container, run `agid login claude-code`, `agid login codex` or `agid login antigravity`. `agid login chatgpt` does the same for ChatGPT.

For scripts and containers, `agid setup --yes` runs without prompts (`AGID_INSTALL=1` installs SubsRelay's own copy of a missing CLI) and reads `AGID_PROVIDERS`, `AGID_INSTALL=1`, `AGID_OPENROUTER_KEY`, `AGID_OPENROUTER_MODELS`, `AGID_SOURCES`, `AGID_LISTEN`, `AGID_WORKSPACE`, `AGID_DASHBOARD_PASSWORD`, `AGID_FIRST_KEY_NAME` and `AGID_FIRST_KEY_PROFILE`. It never starts a sign-in for Antigravity: with `AGID_PROVIDERS=antigravity`, or by default when agy is found, it turns Antigravity on only if it is already signed in for SubsRelay (`agid login antigravity`).

### Your SubsRelay account

SubsRelay needs a free account. Link the machine once:

```sh
agid link
```

It opens the portal in your browser and shows a code; sign in or sign up there, check that the portal shows the same code, and approve. On a machine without a browser, open the printed address anywhere. `agid unlink` removes the machine from your account again, and the portal can remove it too.

- **Free** has no limit on runs or machines, for personal, non-commercial use. Until the machine is linked, requests get `403 account_required`.
- `agid serve` checks in when it starts and every 6 hours. A check-in sends only agid's version and platform, and tells agid if you removed the machine in the portal. A machine that cannot reach SubsRelay keeps working. `agid doctor` and the dashboard show the account, the plan and the last check-in.
- The machine's token is kept in `account/` in the data folder, readable only by you and never by runs. It is not kept in a system keyring.

### CLI installs

When you already have Claude Code or Codex, SubsRelay runs yours. When one is missing or too old, setup offers to install SubsRelay's own copy instead, and leaves any install of yours as it is:

- **Official builds, checked before use.** Claude Code comes from Anthropic's release server: its release manifest must carry Anthropic's signature (key `31DD DE24 DDFA B679 F42D 7BD2 BAA9 29FF 1A7E CACE`, built into `agid`) and the program must match the manifest's checksum. Codex comes from OpenAI's release server, or GitHub when that is down, and the package must match the checksum in its release record and in the release's checksum list, as Codex's own installer checks it. The new program must also run and report the expected version before runs use it.
- **Kept in the data folder**, in `cli/claude-code/<version>` and `cli/codex/<version>`. Each CLI's `current` file names the version runs use. Its sign-in still goes to SubsRelay's settings folder for that CLI.
- **Updated daily.** While the server runs it checks for a new release a minute after it starts and then every day: Claude Code's `stable` channel, Codex's latest release. A new version is unpacked and checked beside the old one and only then made current, so runs in progress finish on the version they started with; the version before it is kept for them. Claude Code's own updater is off for this copy (`DISABLE_AUTOUPDATER`). Set `cli_updates = "off"` in `config.toml` to update only with `agid cli update`.

```sh
agid cli                       # which CLI runs use, and SubsRelay's copies
agid cli install codex         # install SubsRelay's copy and switch runs to it (--version X for a given one;
                               # with cli_updates = "off" it stays on that version)
agid cli update                # update SubsRelay's copies now
agid cli remove claude-code    # delete SubsRelay's copy; runs go back to your own install
```

`managed = true` under `[claude]` or `[codex]` in `config.toml` is what switches runs to the copy; `agid cli install` and `agid cli remove` set and clear it.

## Use it from n8n (or anything OpenAI-compatible)

1. In n8n add a **Custom Model Endpoint** credential (or an OpenAI credential with a custom Base URL):
   - Base URL: `http://127.0.0.1:8787/v1` (`http://host.docker.internal:8787/v1` if n8n runs in Docker on the same machine, or `http://agenticid:8787/v1` in the same Compose project)
   - API key: the `agid_sk_…` key
2. Use the **Custom Endpoint Chat Model** node with a Basic LLM Chain, and pick a model from the list.

```sh
curl http://127.0.0.1:8787/v1/chat/completions \
  -H "Authorization: Bearer $AGID_KEY" -H "Content-Type: application/json" \
  -d '{"model":"claude-code/sonnet","stream":true,"messages":[{"role":"user","content":"Summarise README.md"}]}'
```

### Models

| Model id | Runs on |
| --- | --- |
| `claude-code`, `claude-code/opus`, `claude-code/sonnet`, `claude-code/haiku` | Your Claude Code CLI (an agent with its own tools in the working folder, or with your program's tools) |
| `codex`, `codex/<model>` | Your Codex CLI (an agent with its own tools in the working folder, or with your program's tools) |
| `antigravity`, `antigravity/<model>` | Your Antigravity CLI (`agy`) from Google, with client tools but none of agy's own; Linux and Windows only |
| `chatgpt/<model>`, such as `chatgpt/gpt-5.5` | Your ChatGPT plan through Sign in with ChatGPT, plain chat with function calling |
| `openrouter/<vendor>/<model>` | OpenRouter, plain chat with function calling |
| `<source>/<model>`, such as `ollama/qwen3:8b` | A local model source: Ollama, LM Studio or any OpenAI-compatible server, plain chat with function calling |

`GET /v1/models` lists models allowed by the calling key. For an OpenAI-compatible
Chat Completions client, enter the server's base URL ending in `/v1` and refresh
its model list. Select the full ID, including the provider prefix, or paste it
into clients with a manual model field. A bare provider ID such as `codex`
still selects the CLI default in direct requests. The picker lists that
shortcut only when the key can use it and has no named models for that provider.
To restrict a profile to Codex, use `models = ["codex", "codex/*"]`
in that profile. One key can also cover several providers.

In DeepSeek Harness, choose **Settings → Models → Add model provider → Custom
model API**. Use a provider ID such as `subsrelay`, the OpenAI Chat Completions
protocol, the base URL ending in `/v1` and a SubsRelay key. Choose **Fetch
available models**, check the models you want, then **Update list → Create
provider**.

For an existing custom provider, choose **Edit → Fetch available models**.
Select the named models you want and choose **Update list**. Harness can
retain previously saved rows, even when the server has stopped advertising
them. If the list still includes a standalone `codex` or `claude-code` row
and you want only named models, remove just that row before choosing
**Apply**. Check the model picker in a new session.

**Codex subscription.** SubsRelay checks the sign-in in the settings folder it
uses for runs. That folder is separate from the one used by the Codex desktop
app by default. Run `agid doctor` to check the folder and sign-in. If the
session has expired, run `agid login codex` on the server, then fetch the
models again in your client.

For automatic discovery, SubsRelay asks the same Codex app-server for the
account and its visible models. It checks the result against the CLI's recent
model cache (under five minutes old) and compares it to the bundled list.
If the lists are indistinguishable or these checks fail, SubsRelay lists only
the `codex` shortcut. If the sign-in check itself fails, it omits Codex from the
picker, including its shortcut. It reuses an answer for up to a minute, and
asks again at once after a new sign-in or a Codex update. It never reuses an
earlier sign-in's list. A key with access to Codex receives a warning in
`X-SubsRelay-Codex-Warning` if other models remain available, or HTTP 503
with recovery instructions if none do.

If your Codex CLI lacks these checks, update it or set `models` under
`[codex]` in `config.toml` and restart. Configured names still require a
valid subscription sign-in. With API-key authentication, configure names
yourself or use the default shortcut. Your plan determines which requests
succeed. Use key profiles to enforce access.

For Claude Code and Antigravity, SubsRelay asks Claude Code's SDK and, on
supported systems, `agy models`. It refreshes successful results after five
minutes and keeps the last list if a refresh fails. Set `models` in the
provider's section and restart to choose names yourself. An empty list
enables discovery, as does Claude's default list of `opus`, `sonnet` and
`haiku`.

### Local models

SubsRelay can offer the models of a model server on your machine or network, such as Ollama or LM Studio, under the same keys, limits and request log as everything else. Setup looks for Ollama (port 11434) and LM Studio (port 1234) and offers to add them; you can also manage them yourself:

```sh
agid sources find                                   # look for Ollama and LM Studio and add them
agid sources add lab http://10.0.0.5:8000/v1        # any OpenAI-compatible server, as lab/<model>
agid sources add lab http://10.0.0.5:8000/v1 --models qwen3:32b,llama3.3 --key-stdin < key.txt
agid sources                                        # list them and check they answer
agid sources remove lab
```

- The name you give a source is the prefix of its model ids (`lab/qwen3:32b`). Names are lowercase letters, digits and dashes; provider names such as `codex` are taken.
- Requests pass through unchanged apart from the model name, so `tools`, `temperature` and streaming work as the server supports them. Usage shows the tokens the server reports, at $0.
- Without `--models`, a source offers whatever the server lists (asked again at most every 30 seconds); with it, only those models.
- `--key-stdin` reads an API key for servers that need one (it is kept in `secrets.json`).
- Restart the server after adding or removing a source.
- The default `readonly` and `workspace-write` profiles allow every model. `chat-only` allows only `openrouter/*` and `chatgpt/*`; add `"ollama/*"` (or your source's name) to its `models` to give such keys local models too.
- In Docker, setup also looks on the host at `host.docker.internal` (the included `docker-compose.yml` maps that name on Linux too). Ollama listens only on 127.0.0.1 by default, which a container cannot reach; set `OLLAMA_HOST` to an address the container can reach, such as the Docker bridge (`172.17.0.1`). `0.0.0.0` works too, but also opens Ollama to your network without a password. For scripts, `AGID_PROVIDERS=ollama` (or `lmstudio`) adds a server setup finds, and `AGID_SOURCES=lab=http://10.0.0.5:8000/v1` adds any.

### Antigravity

Antigravity is Google's coding CLI, `agy`. SubsRelay runs it in headless mode as `antigravity` (the CLI's default model) or `antigravity/<model>` (a name from `agy models`). It is not offered on macOS yet. Pick it in `agid setup`, or sign it in directly:

```sh
agid login antigravity   # sign Antigravity in for SubsRelay; turns the provider on
```

- **None of agy's own tools.** Runs use SubsRelay's own Antigravity agent, which has none of agy's file, command or web tools, in a folder of SubsRelay's, so the model reads and changes nothing on your machine. A request with `tools` gets them as [client tools](#client-tools). If agy still reports a step with any other tool, in the run or a subagent, SubsRelay stops agy and the request fails; and it refuses an agy older than 1.5.30, the oldest checked with an agent that has no tools. Usage shows the tokens agy reports, at $0.
- **Its own sign-in.** SubsRelay runs agy with its own home folder, `settings/antigravity` in the data folder, so its sign-in is apart from yours and your own Antigravity settings, agents and MCP servers stay out of API runs. The sign-in is kept in a file there, not in your system keyring. `agid login antigravity` shows a Google sign-in address for you to open in your own browser and asks for the code the page gives you; SubsRelay never lets agy open a browser itself.
- **Signed-out runs never start.** Before every run SubsRelay asks `agy login --status`; a run without a sign-in gets a 503 telling you to run `agid login antigravity`, and no turn starts.
- **macOS.** On a Mac, agy with its own home folder makes macOS ask about a missing login keychain, and a browser it starts inherits that home folder. Until there is a way without either, SubsRelay does not offer Antigravity on macOS.
- **Updates.** SubsRelay's runs turn off agy's self-update; agy updates itself when you use it yourself.

### ChatGPT plan

The ChatGPT provider lets your programs use your ChatGPT Plus or Pro plan as a plain model, `chatgpt/<model>`, through OpenAI's [Sign in with ChatGPT](https://developers.openai.com/siwc). Unlike `codex/…`, no CLI runs: each request goes straight to OpenAI, with your program's own tools.

```sh
agid login chatgpt      # sign in in the browser; turns the provider on
agid logout chatgpt     # revoke the sign-in at OpenAI, delete it here, turn the provider off
```

- **Signing in.** `agid login chatgpt` (or picking ChatGPT in `agid setup`) opens OpenAI's sign-in page. The browser comes back to `http://127.0.0.1:1455` (another port if that one is taken). On a server, over SSH or in Docker, the browser usually runs on another machine and ends on a page that cannot load: copy that page's address and paste it into the terminal. The first sign-in registers SubsRelay with OpenAI for this data folder; signing in again reuses that registration.
- **Where the sign-in lives.** The record, refresh token included, is `chatgpt/credential.json` in the data folder: only you can read it, and runs cannot (it is on their deny list). SubsRelay does not use the system keychain for it, because any program you run could read a keychain entry without asking. Access tokens are refreshed shortly before they run out; a running server picks up a new `agid login chatgpt` by itself.
- **Models.** By default the account's own model list (asked at most every 5 minutes). To offer only some, set `models = ["gpt-5.5"]` under `[chatgpt]` in `config.toml`.
- **What changes in a request.** A ChatGPT plan takes fewer settings than the API, so SubsRelay sends every request streamed and not stored, turns system and developer messages into instructions, and leaves out `temperature`, `top_p`, `max_tokens`, `user` and `metadata`. Function tools work (they go to OpenAI as one group, and come back under their own names); built-in tools such as web search, and audio input, are refused with a 400. Text, images and files work.
- **Limits and cost.** Requests count against your plan's limits. At [chatgpt.com/settings/usage](https://chatgpt.com/settings/usage) you can see SubsRelay's usage, cap its weekly share of your plan, or disconnect it. Past a limit, requests get 429. Usage shows the tokens OpenAI reports, at $0, since the plan pays.
- `agid doctor` and the dashboard show who is signed in and how many models the account offers.

### API

| Endpoint | Purpose |
| --- | --- |
| `GET /v1/models` | Models the key's profile allows |
| `POST /v1/chat/completions` | OpenAI Chat Completions, streaming (`"stream": true`) or not |
| `GET /v1/sessions`, `DELETE /v1/sessions/{id}` | The key's agent sessions |
| `GET /healthz` | Liveness |
| `/dashboard/` | Usage dashboard (admin sign-in, not API keys) |

Optional request headers for Claude Code and Codex models:

| Header | Effect |
| --- | --- |
| `X-Agid-Session: <id>` | Continue a specific agent session (also `metadata.session_id` in the body). An unknown id of up to 128 characters starts a session with that name. The response's `X-Agid-Session` header returns the id. |
| `X-Agid-New-Session: true` | Always start a fresh session |
| `X-Agid-Cwd: <path>` | Run in this folder; it must be an absolute path inside the profile's folders. A resumed session keeps its own folder, so asking it for another one is refused. |
| `X-Agid-Events: summary` | Stream tool activity as `delta.reasoning_content` |

**Sessions.** Chat Completions is stateless, but agent sessions are not. When a client resends the whole conversation (like n8n's memory nodes), SubsRelay recognises the earlier messages and resumes the same Claude Code or Codex session, sending only the new message. Otherwise it starts a new session and folds the history into the prompt. A recognised conversation whose session runs in another folder than `X-Agid-Cwd` asks for, or in a folder the key's profile no longer allows, also starts a new session. A session is saved only after its first turn succeeds, and one session runs one turn at a time: a second turn waits up to 30 seconds, then gets 409 `session_busy`.

**Client tools.** A request to a Claude Code, Codex or Antigravity model that carries `tools` (OpenAI function tools) works like function calling on any other model, so agent frameworks such as OpenCode, Hermes or n8n's AI Agent can use these models with their own tools. For that Run, the CLI's own tools (files, commands, web) are switched off and only the request's tools are offered: Claude Code and Antigravity reach them through an MCP server inside SubsRelay that answers only that Run, Codex through its app-server's dynamic tools. When the model calls a tool, the response ends with `finish_reason: "tool_calls"` and the calls, and the CLI waits. Send the tools' results the usual way (the assistant message with `tool_calls`, then one `tool` message per call) and the same CLI carries on from where it stopped.

- Only the key that started the Run can send its results; any other key gets 404, like an unknown session.
- A Run waits for results for up to 30 minutes, or until its profile's time limit, and counts against the key's limit on Runs at once while it waits. A new user message in the same session ends a Run that is still waiting.
- If the results arrive after the Run has ended (or after SubsRelay restarted), a new session starts with the whole conversation folded into the prompt.
- Several calls in one model message come back together in one response.
- `tool_choice: "none"` offers no tools; other `tool_choice` values act as `"auto"`, because the CLIs cannot force a call.
- Codex starts a new thread for each turn with client tools, with the conversation folded in, because its app-server cannot add tools to an earlier thread. Its dynamic tools are experimental in Codex.
- Antigravity also starts a new conversation for each turn with client tools, with the conversation folded in. Each such Run gets a folder of its own under `settings/antigravity/runs`, holding the MCP server's address and the Run's secret (owner-only), which goes when the Run ends. Besides the request's tools, agy offers the model three of its own that no setting hides: `list_resources` and `read_resource`, which read MCP resources (SubsRelay's server has none), and `manage_task`.
- Needs Claude Code v2.1.322 or later, Codex 0.167.0 or later, or Antigravity 1.5.30 or later.

`temperature` and `max_tokens` are passed to OpenRouter and ignored by the CLIs.

## API keys and profiles

```sh
agid keys create --name n8n --profile readonly [--expires 90d] [--global]
agid keys list
agid keys disable <id>
agid keys enable <id>
agid keys scope <id> local|global
agid keys rotate <id>
agid keys revoke <id>
agid profiles
```

Keys are shown once and stored only as an HMAC. A key's name (1 to 64 characters) says which program uses it. Rotating a key, from the CLI or the dashboard's API keys page, issues a new key with the same name, profile, lifetime, scope and on/off state, and revokes the old one in the same step.

- **Scope.** Keys are **local** by default: they work only on requests that reach this machine directly (its own address, Docker, or your LAN). A **global** key also works through SubsRelay Cloud, from anywhere, once Cloud is set up; until then it works like a local key. Make a key global only for a program that runs outside your network, and change a key's scope at any time with `agid keys scope` or on the dashboard (which offers global keys once your plan includes Cloud, and can always make a global key local). A global key reaches only runs that stay off your disk outside the run folder: chat-only models, requests with client tools (the model then sees only your app's tools), and Claude Code under a profile without a command tool such as `Bash`. Without client tools, Codex, and Claude Code under a profile with a command tool, answer 403 to a global key, on every entrance. `/v1/models` still lists them, since they work with client tools.
- **Disable and enable.** A disabled key is refused (401) until you enable it again, for example while you look into unexpected use. Revoking is final; disabling is not.

Each key has a **profile** that limits it:

| Profile | Claude Code | Codex | Limits |
| --- | --- | --- | --- |
| `readonly` (default) | `dontAsk`; Read, Grep, Glob, WebSearch, WebFetch | `read-only` sandbox | 2 at once, 60/h, 10 min |
| `workspace-write` | `acceptEdits`; adds Edit, Write | `workspace-write` sandbox | 2 at once, 60/h, 20 min |
| `chat-only` | – | – | OpenRouter and ChatGPT models only |

Edit or add profiles in `~/.agenticid/config.toml` (`[profiles.<name>]`): allowed models (with `*` wildcards), folders, permission mode, allowed tools, sandbox, and limits. Folders must be absolute paths; `~` stands for your home folder. Unattended runs never wait for a person: anything a profile does not allow is denied. `agid serve` and `agid doctor` check every profile's folders when they start, and warn about settings that let runs reach SubsRelay's private files.

**Limits.** `max_concurrent` caps how many runs a key has going at once, and `runs_per_hour` caps how many start in any hour; `0` means no limit. Both count across all providers, OpenRouter included. A run counts when it starts, so a request that is refused first (an unknown model, a folder outside the profile, a missing message) never counts. A key over a limit gets 429 `rate_limit_exceeded`; for the hourly limit, a `Retry-After` header says how many seconds until the next run can start. The hourly count is read back from the request log when the server starts.

## Dashboard

Open `http://127.0.0.1:8787/dashboard/` (in a browser, `http://127.0.0.1:8787/` and the API address `/v1` lead there too). Sign in with the password from setup, or run `agid dashboard` on the machine for a one-time link. After 5 password attempts in 15 minutes, password sign-in pauses until the 15 minutes have passed; the one-time link still works. When only this computer can reach the dashboard (a `127.0.0.1` or `localhost` address), a sign-in lasts 30 days and renews while you use it; when other computers can reach it, 12 hours. Starting SubsRelay in the background also adds a "SubsRelay dashboard" shortcut to the Windows Start menu, or to the app list of a Linux desktop, which opens this address (`agid service uninstall` removes it).

- **Get started:** what is left to set up on this machine: a test prompt for each agent, linking the machine to your SubsRelay account (the dashboard shows the code to check in the portal, as `agid link` does), and your first API key. The dashboard opens here until all three are done. A last step, "Connect your first app", links to the setup guides for n8n, the OpenAI SDKs, LangChain, Open WebUI and Continue, and is done once an app has sent a request with one of the keys.
- **Overview:** requests, tokens, estimated cost, error rate and latency, with daily charts per provider
- **Usage:** per API key and per model
- **Logs:** recent requests with filters and error details
- **API keys:** create, revoke, rotate, turn off and on, change scope. A new key is shown once, with copy buttons, the base URL, the models its profile allows and a request to try from a terminal.
- **Providers:** sign-in status, versions, OpenRouter credit, exposed models
- **Settings:** the working folder (only while SubsRelay listens on this computer alone; otherwise set it in `config.toml`) and the dashboard password, saved to `config.toml` and used at once; starting at login, on or off; who can reach the API (shown; set `listen`, `tls_cert` and `tls_key` in `config.toml` to change it)

The sidebar shows the running version, and a notice at the top says when a newer SubsRelay is out (see [Update](#update)).

Costs for Claude Code are Claude's own API-equivalent estimates (plans are not billed per token); OpenRouter costs are what OpenRouter reports; ChatGPT and local models show $0. Prompts and replies are not stored unless you set `log_content = true`. Rows older than `retention_days` (90) are deleted.

## Docker

```sh
docker compose up -d
docker compose exec -it agenticid agid setup   # installs the CLIs into the volume and signs you in
docker compose restart agenticid
```

- The `/data` volume holds SubsRelay's config, keys and usage log, plus SubsRelay's copies of Claude Code and Codex (in `/data/.agenticid/cli`) and their sign-ins (in `/data/.agenticid/settings`). Sign in with `docker compose exec -it agenticid agid login claude-code` (or `codex`, or `chatgpt`: paste the address the browser ends on).
- Mount the folders agents may work in at `/workspaces`.
- The port is published on the host's `127.0.0.1` only. Other containers on the same network can use `http://agenticid:8787/v1`.

## Run as a service

```sh
agid service install     # systemd user unit (Linux, with linger), launchd agent (macOS), logon task (Windows)
agid service status
agid service restart     # for example after changing config.toml
agid service uninstall
```

The service runs as your user, because the CLIs keep their sign-ins in your profile (on macOS, Claude Code keeps SubsRelay's sign-in in your login keychain).

On Windows, the logon task is for your own sign-in only and runs with your normal rights, so installing it needs no administrator terminal. It runs `agid serve --background`, which opens no console window and logs to `logs\agid.log` in the data folder; it keeps running on battery and has no time limit. A task made by SubsRelay 1.0.0 from an administrator terminal can only be replaced from one: run `schtasks /Delete /TN AgenticID /F` there once.

Turn starting at login off or on in the dashboard (Settings). That leaves SubsRelay running either way.

## Security

- Listens on `127.0.0.1:8787` by default. If another program already uses port 8787, the first setup picks the next free port (8788, and so on, up to ten) and says so; later, `agid serve` and setup explain a taken port instead of starting. Other addresses require TLS (`tls_cert`, `tls_key`) or an explicit `--allow-insecure-remote` (used inside Docker, where the host port stays private).
- On a loopback address, requests must use `127.0.0.1`, `localhost`, `[::1]` or `host.docker.internal` with the server's port in the `Host` header; anything else gets 421. This stops web pages from reaching the server through DNS rebinding.
- Claude Code runs in its restricted mode (`--restricted`) with only the profile's tools (`--tools`; a profile with no tools gets none) and no MCP servers from the folder or your user config (`--strict-mcp-config`). Its file tools stay in the run's folder, and the folder's `.claude` settings, hooks and MCP servers are not loaded. Only managed settings apply. A custom profile that adds `Bash` or another command tool gives up the folder limit for that tool; `agid doctor` and `agid serve` warn about such profiles.
- A run folder that is SubsRelay's data folder or contains it (for example `folders = ["~"]`) is refused, so runs cannot reach the secrets kept there. `agid setup`, `agid doctor` and `agid serve` check the workspace and every profile's folders, and the server will not start while one of them is refused. The default workspace inside the data folder is fine.
- Codex runs in its `read-only` or `workspace-write` sandbox, which limits writes and network but lets commands read any file your user can read. SubsRelay adds a Codex permissions profile that denies reads of its private files in the data folder (`config.toml`, `secret`, `secrets.json` and their `.tmp` copies, `state.db` with its WAL and journal files, `logs`, and the CLIs' settings folders in `settings`, apart from the helper folders Codex's own commands use), so API keys, the server secret and SubsRelay's CLI sign-ins and run history stay out of reach. That profile wins over any `sandbox_mode` in your Codex `config.toml` or a folder's `.codex/config.toml`. Other files, such as `~/.ssh` or other tools' sign-ins, are still readable by Codex runs; keep that in mind before giving a key Codex models. A profile with `codex_sandbox = "danger-full-access"` runs without that deny list, and `agid doctor` warns about it.
- A session keeps the folder it started in, and every turn checks that folder against the key's profile as it is now.
- Child processes get a minimal environment; SubsRelay's own secrets are not passed to them.
- Workflow input (emails, web pages) can carry prompt injection. Keep keys used by automations on `readonly` unless they need to write.
- Data lives in `~/.agenticid` (or `$AGID_HOME`): `config.toml`, `secret` and `secrets.json` (owner-only), `state.db`, `cli/` with SubsRelay's own copies of the CLIs, if any, `chatgpt/` with the Sign in with ChatGPT record (owner-only, refresh token included), and `settings/claude-code`, `settings/codex` and `settings/antigravity`, the settings folders SubsRelay runs each CLI with (`CLAUDE_CONFIG_DIR`, `CODEX_HOME`, and the home folder for agy). No run folder may be or hold one of them. To share your own CLI settings with SubsRelay instead, set `settings_dir` under `[claude]` or `[codex]` in `config.toml` (for example `settings_dir = "~/.claude"`); your personal hooks, instructions and MCP servers then apply to API runs too.

## Commands

```
agid                      setup on first run, then a menu
agid setup [--yes]        setup wizard
agid login <cli>          sign claude-code or codex in for SubsRelay
agid login antigravity    sign Antigravity in for SubsRelay and turn it on (Linux, Windows)
agid login chatgpt        Sign in with ChatGPT; agid logout chatgpt to sign out
agid link [--name N]      link this machine to your SubsRelay account
agid unlink               remove this machine from your account
agid doctor               check installs, sign-ins, your plan and the server
agid serve                run the API server
agid dashboard            one-time dashboard sign-in link
agid keys ...             create, list, disable, enable, scope, rotate, revoke keys
agid profiles             list profiles
agid sources ...          local model sources: list, find, add, remove
agid cli ...              SubsRelay's copies of Claude Code and Codex: list, install, update, remove
agid sessions [end <id>]  list or end agent sessions
agid logs [--errors]      recent requests
agid service ...          install, uninstall, status, restart
agid update               install the newest release and restart SubsRelay
agid uninstall            remove everything, or the program only (--all, --keep-data)
```

## Releases

Pushing a `v*` tag runs `.github/workflows/release.yml`:

1. It runs the Go tests on macOS and Windows (`.github/workflows/platforms.yml`); nothing is built or uploaded unless they pass. Pull requests run the tests on Linux only and type-check the macOS and Windows code, to save runner minutes. Run **Actions > Platforms > Run workflow** on `main` before tagging, so a failure does not use up a version number.
2. It refuses to run unless the repository variable `AGID_ACCOUNT_KEYS` holds the machine service's public key (the `PUBLIC_KEY` line that `machine-service keygen` prints; several keys may be separated by commas while rotating). GoReleaser builds every platform with that key and `AGID_ACCOUNT_SERVICE` (default `https://machines.subsrelay.com`), so release builds hold runs to a plan. The workflow checks the key is in the Linux build.
3. It uploads the archives and `checksums.txt` to the R2 bucket the site serves downloads from (`vars.DOWNLOADS_BUCKET`, default `subsrelay-downloads`) as `releases/<tag>/<file>`, then `install.sh` and `install.ps1`, then `latest`, last, so `latest` never names a release that is not all there. It needs `CLOUDFLARE_API_TOKEN` (with R2 edit permission) and `CLOUDFLARE_ACCOUNT_ID` as secrets of the GitHub environment `downloads`, which only `v*` tags may use; never as repository secrets, which every pull request run can read. wrangler comes from `portal/package-lock.json`, installed without install scripts before the token is in reach. A pre-release tag such as `v1.2.3-rc.1` is uploaded but does not become `latest`.
4. It builds the Docker image with the same key.

The site (`portal/server/downloads.ts`) serves `/install.sh`, `/install.ps1`, `/download/latest` and `/download/<tag>/<file>` from that bucket. Each GitHub release also carries `machine-service_linux_<arch>.tar.gz` for the server. [docs/go-live.md](docs/go-live.md) is the runbook for putting the whole local launch online.

## Development

```sh
go test ./...
go build -o agid ./cmd/agid
```

Layout:

- `cmd/agid`: the CLI
- `internal/server`: the HTTP API and dashboard API, and the session turn (`sessions.go`)
- `internal/policy`: the run policy, which decides the run folder and what a run may do
- `internal/provider`: the provider registry, the Claude Code, Codex and OpenRouter adapters, and the CLI check
- `internal/keys`: the keyring, which issues, checks, rotates and revokes API keys
- `internal/limits`: per-key concurrency and hourly limits
- `internal/setup`: the setup wizard
- `internal/store`: SQLite
- `internal/dashboard`: the embedded web UI and its password
- `internal/service`: the background service
- `internal/account`: the machine's link to its SubsRelay account and its check-ins
- `internal/checkin`: what agid and the machine service send each other, and the signed plan
- `cmd/machine-service`, `internal/machines`: the machine service, which links machines and answers check-ins
- `portal/`: the SubsRelay website and customer portal (TypeScript on Cloudflare Workers); see [portal/README.md](portal/README.md)
- `db/`: the Postgres schema the portal and the machine service share; see [db/README.md](db/README.md)
- `brand/`: SubsRelay design tokens, marks, fonts and the design guide, shared by the portal and the agid dashboard; see [brand/design.md](brand/design.md)

[GLOSSARY.md](GLOSSARY.md) defines the words the code and docs use (key, profile, run, session, turn, run folder).

The design document behind this project covers the research into T3 Code and Codenine, the API, and the roadmap (Codex app-server adapter, warm Claude processes, `/v1/runs` with webhooks, `/v1/responses`).

## Licence

Copyright © 2026 Labmise. SubsRelay is open source under the [GNU Affero General Public License, version 3](LICENSE) (AGPL-3.0-only). In short, and not as legal advice:

- You may use, change and run all of it for free, for any purpose, including at work, and self-host every part (see [docs/self-hosting.md](docs/self-hosting.md)).
- If you give other people a changed version, or let them use a changed version over a network (for example as a hosted service), you must offer them its source code under the same licence.
- Using SubsRelay to serve your own programs doesn't make those programs subject to the AGPL: they only call its API.

The licence covers the code, not the SubsRelay name and logo: see [TRADEMARKS.md](TRADEMARKS.md). To contribute, see [CONTRIBUTING.md](CONTRIBUTING.md); to report a security problem, see [SECURITY.md](SECURITY.md).
