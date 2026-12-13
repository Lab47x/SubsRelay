# Tool bridge spike

A throwaway spike for [ADR 0007](../../docs/adr/0007-client-tools-switch-off-the-agent-clis-own-tools.md) and [ADR 0008](../../docs/adr/0008-agent-clis-use-agenticids-own-settings.md). It answers one question per **Agent CLI**: can agid switch off the CLI's own tools, offer a **Client program**'s tools instead, pause the CLI at each tool call while the client runs the tool, and resume it with the result?

The spike plays every part itself: a fake client program that takes a few seconds (or minutes) to run its `get_weather` tool, agid's side of the bridge, and, in mock mode, a fake model server that stands in for Anthropic and OpenAI.

```sh
go run ./spikes/toolbridge                         # mock mode: no sign-in, both CLIs
go run ./spikes/toolbridge -delay 11m              # how long can a client take?
go run ./spikes/toolbridge -mode login             # sign each CLI in to its own settings folder
go run ./spikes/toolbridge -mode live -claude-model haiku   # real models
```

Each run prints a PASS or FAIL line per check and writes `toolbridge-report.json` with the tool lists, events and the CLIs' stderr. In live mode it also records how each CLI is signed in. The spike never passes `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN` or `OPENAI_API_KEY` from the shell to a CLI, because a key there would win over the sign-in in the CLI's own settings folder.

## What it found (mock mode, 13 December 2026)

### Claude Code 2.1.346: works

agid offers the client's tools through an MCP server of its own and runs:

```sh
claude -p --verbose --input-format stream-json --output-format stream-json \
  --tools "" \
  --restricted \
  --strict-mcp-config --mcp-config <private folder>/mcp.json \
  --allowedTools mcp__agid__get_weather \
  --permission-mode dontAsk --permission-prompts none
# environment: ENABLE_TOOL_SEARCH=false MCP_TOOL_TIMEOUT=3600000 CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1
```

with `mcp.json` (mode 0600, in a folder only agid's user can read):

```json
{"mcpServers":{"agid":{"type":"http","url":"http://127.0.0.1:<port>/mcp",
  "headers":{"Authorization":"Bearer <per-Run secret>"},"timeout":3600000}}}
```

- With `--tools ""` and `ENABLE_TOOL_SEARCH=false`, the model is offered only the client's tool. Without `ENABLE_TOOL_SEARCH=false`, Claude Code adds a `DeferredToolPlaceholder` tool.
- **`--restricted` is needed, and the route still works with it.** `--tools ""` switches off tools, not hooks. The spike plants a `.claude/settings.json` with `SessionStart`, `UserPromptSubmit`, `PreToolUse` and `Stop` hooks in the Run folder. Without `--restricted` all four hooks ran their commands; with it none ran, and the client tool still worked (every check passed). `--strict-mcp-config` keeps the folder's own MCP servers out too.
- **The MCP server answers only its Run.** It refuses (HTTP 401) any request without the per-Run secret in `Authorization`, and refuses everything while no Run is waiting. Claude Code sent the configured header on every request (`initialize`, `tools/list`, `tools/call` and the rest), including a `tools/call` held open for 6 minutes. The config goes in a 0600 file, not on the command line: other processes can read a command line (on Linux, any user can). The spike keeps the secret out of its report.
- The model sees the tool as `mcp__agid__get_weather`. agid must strip that prefix when it returns `tool_calls` to the client.
- agid's MCP server can answer `tools/call` with plain JSON over Streamable HTTP; it does not need an SSE stream. The call simply stays open until the client answers.
- **Timeouts:** Claude Code has two limits on a tool call, and agid must lift both.
  - By default it gives up after 60 seconds ("The operation timed out"). `MCP_TOOL_TIMEOUT=3600000` lifts that; with it, a 3-minute wait finished normally.
  - It also stops a call that sends nothing for 300 seconds ("sent no response or progress for 300s"). A per-server `"timeout"` in the MCP config lifts that (so does `CLAUDE_CODE_MCP_TOOL_IDLE_TIMEOUT=0`); sending MCP progress notifications while the client works would be the other way. With both limits lifted, an 11-minute wait finished normally.
- **Background tasks:** when `CLAUDE_AUTO_BACKGROUND_TASKS` is set, Claude Code moves a tool call that runs past 120 seconds to a background task and tells the model to carry on. Print mode leaves it off by default, and agid's environment allowlist (`SafeEnv`) already leaves the variable out, but agid should also set `CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1` so a user's setting cannot turn it on.
- A Claude Code started from inside another Claude Code session inherits that session's settings variables (this spike first ran that way and hit both problems above). The spike now drops every `CLAUDE*`, `CODEX_*` and `MCP_*` variable before starting a CLI; agid's allowlist already keeps them out, apart from the settings folder and sign-in token.

### Codex 0.177.4: works

agid declares the client's tools as dynamic tools on `codex app-server`:

1. `initialize` with `capabilities.experimentalApi: true`, then `initialized`.
2. `thread/start` with `dynamicTools: [{"type":"function","name":"get_weather","description":"…","inputSchema":{…}}]`, `approvalPolicy: "never"`, `sandbox: "read-only"`, `ephemeral: true`.
3. `turn/start` with the user's message.
4. Codex sends the server request `item/tool/call` with `threadId`, `turnId`, `callId`, `namespace`, `tool` and `arguments`, and waits. agid answers `{"contentItems":[{"type":"inputText","text":"…"}],"success":true}`.

- Codex's own tools are switched off with `codex app-server --disable shell_tool --disable goals --disable multi_agent --disable view_image --disable image_generation --disable apps -c web_search="disabled" -c tools.experimental_request_user_input.enabled=false`. With all of them, the model is offered only `get_weather`, without a prefix. This list was found by reading the tool list Codex sends; a new Codex version can add tools, so agid should check the list in its doctor and in a test against a fake model.
- `apps` matters only when Codex is signed in with ChatGPT, so mock mode (an API key) cannot show it: it starts an MCP server, `codex_apps`, with 114 ChatGPT tools. The spike now asks Codex for its MCP servers (`mcpServerStatus/list`) in both modes and fails if there are any; agid's doctor should do the same.
- Codex waited 11 minutes for the client without complaint, with no settings changed.
- `CODEX_HOME` must not be under the system temporary folder: Codex refuses to set up its helper programs there.
- On Linux without bubblewrap, Codex logs an error and falls back to its bundled sandbox.

### Latest mock run (Claude Code 2.1.346, Codex 0.177.4)

With `--restricted` and the per-Run secret, `go run ./spikes/toolbridge` passed all 15 checks:

```text
== claude
  PASS  built-in tools are off  (tools at start: mcp__agid__get_weather)
  PASS  client tool is offered
  PASS  MCP server refuses a request without the Run's secret  (no secret: HTTP 401, wrong secret: HTTP 401)
  PASS  Claude Code sent the Run's secret on every MCP request  (0 request(s) refused)
  PASS  Run folder's hooks did not run
  PASS  model saw only the client tool
  PASS  tool call reached the client
  PASS  CLI waited for the client's answer
  PASS  tool result reached the model
== codex
  PASS  no MCP servers of Codex's own
  PASS  built-in tools are off  (tools the model saw: get_weather)
  PASS  client tool is offered
  PASS  tool call reached the client
  PASS  CLI waited for the client's answer
  PASS  tool result reached the model
```

`-cli claude -delay 6m` passed every Claude check too. If Codex's `mcpServerStatus/list` call fails, its check prints FAIL and the run exits 1. Without `--restricted`, the hook check failed: `hooks that ran: SessionStart, UserPromptSubmit, PreToolUse, Stop`.

## Live run on macOS (13 December 2026)

On the Owner's Mac (macOS 27.2.1, Apple silicon, Claude Code 2.1.322, Codex 0.167.2, both older than the versions above). These runs used the spike as it was before the Codex MCP server check, `--restricted` and the per-Run secret were added (it had 6 Claude Code and 5 Codex checks); the latest mock run above covers those, and the next live run should confirm them.

- Mock mode passed all 11 checks the spike had then.
- After `-mode login`, `-mode live -claude-model haiku -delay 30s` passed every check. Claude Code (33 s) was offered only `mcp__agid__get_weather`, called it, waited 30 s for the client and answered "18°C, Clear". Codex (37 s) called the tool and waited too. A second Codex run with `--disable apps` also passed.
- **Separate settings folders work on macOS (ADR 0008).** Claude Code made a second keychain entry for the second `CLAUDE_CONFIG_DIR`, named `Claude Code-credentials-` plus the first 8 characters of a hash of the folder (here `Claude Code-credentials-5c5107d0`). The Owner's own entry, settings folder and sign-in were unchanged. Codex keeps its sign-in in `auth.json` inside `CODEX_HOME` and adds no keychain entry; the Owner's own `~/.codex/auth.json` was unchanged.
- Removing the test sign-ins: `rm -rf ~/.agenticid-spike` and `security delete-generic-password -s "Claude Code-credentials-5c5107d0"`. When agid deletes a settings folder of its own, it must delete the matching keychain entry too, or the entry is left behind.

## Still open

- A live run with `--restricted` and the per-Run secret. Claude Code keeps its sign-in in the keychain or `.credentials.json`, not in the settings files that `--restricted` skips, so it should still be signed in, but that is not yet tested.
- Separate settings folders with real sign-ins on Linux and Windows.
- Antigravity. `agy` has an `acp` command (an Agent Client Protocol server over stdio), whose sessions can be given MCP servers, which looks like the way in. Whether its own tools can be switched off is not yet known.
