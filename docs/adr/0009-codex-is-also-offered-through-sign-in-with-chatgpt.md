# Codex is also offered through Sign in with ChatGPT

AgenticID otherwise never touches a **Provider**'s tokens: it runs the official CLIs, and they keep their own sign-ins. Codex is the exception. Besides `codex/...` through the CLI, AgenticID offers `chatgpt/...` through OpenAI's Sign in with ChatGPT, which lets an app use the Owner's ChatGPT Plus or Pro plan directly, as a plain model with native tools. AgenticID keeps the refresh token in the operating system's keychain and adapts each request to the plan's rules: streaming on, nothing stored, no system messages, and no temperature or output limit.

## Considered Options

- **Codex through the CLI only.** Keeps the no-tokens rule, but every Codex request then starts the CLI, and **Client tools** depend on the experimental tool path in ADR 0007.
- **The same token route for Claude Code and Antigravity.** Ruled out: in February 2026 Anthropic limited subscription sign-ins to Claude Code and Claude.ai, and Google cut off Antigravity access for apps that reused its tokens. Both stay CLI-only.

## Consequences

- OpenAI sends paid products to an interest form, so that application is made before the paid launch. The free beta builds and tests the route first.
