# Codex is also offered through Sign in with ChatGPT

AgenticID otherwise never touches a **Provider**'s tokens: it runs the official CLIs, and they keep their own sign-ins. Codex is the exception. Besides `codex/...` through the CLI, AgenticID offers `chatgpt/...` through OpenAI's Sign in with ChatGPT, which lets an app use the Owner's ChatGPT Plus or Pro plan directly, as a plain model with native tools. AgenticID keeps the refresh token in an owner-only file in its data folder, which Runs may not read, and adapts each request to the plan's rules: streaming on, nothing stored, no system messages, and no temperature or output limit.

## Considered Options

- **Codex through the CLI only.** Keeps the no-tokens rule, but every Codex request then starts the CLI, and **Client tools** depend on the experimental tool path in ADR 0007.
- **The same token route for Claude Code and Antigravity.** Ruled out: in February 2026 Anthropic limited subscription sign-ins to Claude Code and Claude.ai, and Google cut off Antigravity access for apps that reused its tokens. Both stay CLI-only.

## Consequences

- OpenAI sends paid products to an interest form, so that application is made before the paid launch. The free beta builds and tests the route first.
- The refresh token is not kept in the system keychain or keyring: on macOS and Linux desktops any program of the Owner's user, an **Agent mode** Run included, may read such an entry without a prompt, while the data folder's `chatgpt/` is on every Run's deny list. The data folder is already where AgenticID keeps its other secrets.
- Sign in with ChatGPT has no device-code flow. On a machine without a browser, the Owner signs in on another device and pastes the address the browser ended on.
- Each data folder registers with OpenAI once, under a host id kept in that folder; signing in again reuses the registration.
- The plan takes function tools only inside a namespace, so the client's tools go to OpenAI as one group and their calls come back under the client's own names.
