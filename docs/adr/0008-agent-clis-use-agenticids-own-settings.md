# Agent CLIs run on the Machine with AgenticID's own settings and sign-ins

Each **Agent CLI** runs as a child process on the **Owner**'s **Machine**, with its own settings folder inside AgenticID's (through `CLAUDE_CONFIG_DIR` and `CODEX_HOME`), so the Owner signs in to each CLI once more for AgenticID. This keeps the Owner's personal instructions, hooks and MCP servers out of API **Runs**, stops a personal sign-out or account switch from breaking AgenticID, and keeps API history apart from personal history. When a CLI is missing, setup installs the publisher's official build into AgenticID's own folder and keeps it updated as a **Managed CLI**; a CLI the Owner installed themselves is still used. Before each install or update, AgenticID verifies the publisher's signature, with a key AgenticID ships, wherever the publisher signs its releases: Claude Code's release manifest is signed with Anthropic's release key, and the program must match the manifest's checksum. Codex has no signed manifest (its builds are signed per operating system), so AgenticID makes the checks OpenAI's own install script makes: the package must match the digest in the release record and the release's checksum list. Either way the new program must run and report the expected version before Runs use it.

## Considered Options

- **Each Agent CLI in its own Docker Sandbox** (the old ADR 0001). Left out of the beta: sandboxes need hardware virtualization, and `sbx` is pre-1.0 with breaking releases most weeks. It may return as a setup choice ("set up locally or in Docker Sandboxes"), which is why `scripts/sandbox-check.sh` stays.
- **Sharing the Owner's own CLI settings**, as AgenticID did until now. No extra sign-in, but all the problems above.

## Consequences

- How each CLI behaves with a second settings folder on macOS (keychain entries in particular), Linux and Windows is checked in the spike before the build.
- A Managed CLI is updated daily while the server runs (Claude Code's `stable` channel, Codex's latest release), unless the Owner turns updates off. A new version is checked beside the old one before it becomes current, and the version before it is kept for Runs still using it.
- Without sandboxes, an **Agent mode** Run is bounded only by the CLI's own restrictions (permission mode, allowed tools, Codex's sandbox and deny list) and its **Run folder**. Runs that arrive through **Cloud** with a **Global key** get exactly the same boundary, so a leaked Global key or a prompt injection in such a Run can reach what the Owner's user can read outside AgenticID's own files. Which **Profiles** a Global key may use is still to be decided.
