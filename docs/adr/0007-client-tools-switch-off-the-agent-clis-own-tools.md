# Client tools switch off the Agent CLI's own tools

**Client programs** such as OpenCode, Hermes and n8n's AI Agent send their own `tools` and expect `tool_calls` back, as they would from any model on OpenRouter. So when a request carries **Client tools**, AgenticID turns off the **Agent CLI**'s own tools and offers the client's tools instead (Codex through its app-server's dynamic tools, Claude Code through an MCP server inside AgenticID). At each tool call it pauses the CLI and returns `tool_calls`, and it resumes the paused CLI when the client sends the result. Requests without `tools` keep **Agent mode**, where the CLI works with its own tools in the **Run folder**.

## Considered Options

- **Refuse `tools` for Agent CLIs**, as AgenticID did until now. Simple, but it locks out every agent framework.
- **Describe the client's tools in the prompt and parse calls out of the text.** Works with any CLI, but it is unreliable and easy to inject.

## Consequences

- Codex's dynamic tools are experimental, so a spike on each CLI (Claude Code, Codex, Antigravity) comes before the build, and the Codex side may need changes when OpenAI changes it.
- A paused CLI waits while the client runs the tool, so the client's next request, carrying the result, must be matched to that paused CLI. It resumes the CLI only when it comes with the same **Key** that started the Run; any other Key gets the same refusal as an unknown **Session**, as Sessions do today.
- The MCP server inside AgenticID that carries Claude Code's client tools answers only the Run it was started for, checked with a secret made for that Run, and never other processes on the **Machine**.
