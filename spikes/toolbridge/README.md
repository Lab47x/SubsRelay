# Tool bridge spike

A throwaway spike for [ADR 0007](../../docs/adr/0007-client-tools-switch-off-the-agent-clis-own-tools.md) and [ADR 0008](../../docs/adr/0008-agent-clis-use-agenticids-own-settings.md). It answers one question per **Agent CLI**: can agid switch off the CLI's own tools, offer a **Client program**'s tools instead, pause the CLI at each tool call while the client runs the tool, and resume it with the result?

The spike plays every part itself: a fake client program that takes a few seconds (or minutes) to run its `get_weather` tool, agid's side of the bridge, and, in mock mode, a fake model server that stands in for Anthropic and OpenAI.

```sh
go run ./spikes/toolbridge                         # mock mode: no sign-in, both CLIs
go run ./spikes/toolbridge -delay 11m              # how long can a client take?
go run ./spikes/toolbridge -mode login             # sign each CLI in to its own settings folder
go run ./spikes/toolbridge -mode live -claude-model haiku   # real models
```

Each run prints a PASS or FAIL line per check and writes `toolbridge-report.json` with the tool lists, events and the CLIs' stderr.

## What it found (mock mode, 13 December 2026)

### Claude Code 2.1.346: works

agid offers the client's tools through an MCP server of its own and runs:

```sh
claude -p --verbose --input-format stream-json --output-format stream-json \
  --tools "" \
  --strict-mcp-config --mcp-config '{"mcpServers":{"agid":{"type":"http","url":"http://127.0.0.1:<port>/mcp","timeout":3600000}}}' \
  --allowedTools mcp__agid__get_weather \
  --permission-mode dontAsk --permission-prompts none
# environment: ENABLE_TOOL_SEARCH=false MCP_TOOL_TIMEOUT=3600000
```

- With `--tools ""` and `ENABLE_TOOL_SEARCH=false`, the model is offered only the client's tool. Without `ENABLE_TOOL_SEARCH=false`, Claude Code adds a `DeferredToolPlaceholder` tool.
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

- Codex's own tools are switched off with `codex app-server --disable shell_tool --disable goals --disable multi_agent --disable view_image --disable image_generation -c web_search="disabled" -c tools.experimental_request_user_input.enabled=false`. With all of them, the model is offered only `get_weather`, without a prefix. This list was found by reading the tool list Codex sends; a new Codex version can add tools, so agid should check the list in its doctor and in a test against a fake model.
- Codex waited 11 minutes for the client without complaint, with no settings changed.
- `CODEX_HOME` must not be under the system temporary folder: Codex refuses to set up its helper programs there.
- On Linux without bubblewrap, Codex logs an error and falls back to its bundled sandbox.

## Still open (needs the Owner's machine)

- The same checks against the real models (`-mode live`), so the model itself decides to call the tool.
- Separate settings folders with real sign-ins on macOS, Linux and Windows (`-mode login`, then `-mode live`): in particular, whether Claude Code on macOS keeps a second keychain entry for a second `CLAUDE_CONFIG_DIR`, and whether signing in there leaves the Owner's own sign-in alone.
- Antigravity. `agy` has an `acp` command (an Agent Client Protocol server over stdio), whose sessions can be given MCP servers, which looks like the way in. Whether its own tools can be switched off is not yet known.
