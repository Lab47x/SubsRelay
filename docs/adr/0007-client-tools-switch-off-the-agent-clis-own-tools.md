# Client tools switch off the Agent CLI's own tools

**Client programs** such as OpenCode, Hermes and n8n's AI Agent send their own `tools` and expect `tool_calls` back, as they would from any model on OpenRouter. So when a request carries **Client tools**, AgenticID turns off the **Agent CLI**'s own tools and offers the client's tools instead (Codex through its app-server's dynamic tools, Claude Code and Antigravity through an MCP server inside AgenticID). At each tool call it pauses the CLI and returns `tool_calls`, and it resumes the paused CLI when the client sends the result. Requests without `tools` keep **Agent mode**, where the CLI works with its own tools in the **Run folder**.

## Considered Options

- **Refuse `tools` for Agent CLIs**, as AgenticID did until now. Simple, but it locks out every agent framework.
- **Describe the client's tools in the prompt and parse calls out of the text.** Works with any CLI, but it is unreliable and easy to inject.

## Consequences

- Codex's dynamic tools are experimental, so a spike on each CLI (Claude Code, Codex, Antigravity) comes before the build, and the Codex side may need changes when OpenAI changes it.
- A paused CLI waits while the client runs the tool, so the client's next request, carrying the result, must be matched to that paused CLI. It resumes the CLI only when it comes with the same **Key** that started the Run; any other Key gets the same refusal as an unknown **Session**, as Sessions do today. Most clients send the results under the call ids AgenticID gave them, but some, such as Factory's Droid, use ids of their own. A result whose id matches no paused Run is matched instead by the calls in the client's assistant message (the same tools with the same arguments, in order) from a Run of the same Key whose conversation the request continues. Calls are easy to guess and often repeat, so without the conversation another client on the Key could take the Run.
- The MCP server inside AgenticID that carries Claude Code's and Antigravity's client tools answers only the Run it was started for, checked with a secret made for that Run, and never other processes on the **Machine**.
- Codex's app-server takes dynamic tools only when a thread starts, so each turn with client tools starts a new Codex thread with the conversation folded into its prompt, instead of resuming the earlier one.
- Antigravity reads MCP servers from its settings or from the workspace it starts in, so each Antigravity Run with client tools starts in a folder of its own whose workspace config names AgenticID's MCP server and the Run's secret. A conversation started in one folder may not resume in another, so these turns, like Codex's, start a new conversation with the history folded in. agy still offers three tools of its own that no setting hides (`list_resources`, `read_resource`, `manage_task`); the live check on Linux and Windows has to confirm that none of them reaches the Owner's files.
- A paused Run keeps its CLI process and its place in the Key's limit on Runs at once until the client answers, the Run's time limit passes, or 30 minutes go by.
