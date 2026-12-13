# Agent CLIs run on the Machine with AgenticID's own settings and sign-ins

Each **Agent CLI** runs as a child process on the **Owner**'s **Machine**, with its own settings folder inside AgenticID's (through `CLAUDE_CONFIG_DIR` and `CODEX_HOME`), so the Owner signs in to each CLI once more for AgenticID. This keeps the Owner's personal instructions, hooks and MCP servers out of API **Runs**, stops a personal sign-out or account switch from breaking AgenticID, and keeps API history apart from personal history. When a CLI is missing, setup installs the publisher's official build, checked against the publisher's checksum, into AgenticID's own folder and keeps it updated as a **Managed CLI**; a CLI the Owner installed themselves is still used.

## Considered Options

- **Each Agent CLI in its own Docker Sandbox** (the old ADR 0001). Left out of the beta: sandboxes need hardware virtualization, and `sbx` is pre-1.0 with breaking releases most weeks. It may return as a setup choice ("set up locally or in Docker Sandboxes"), which is why `scripts/sandbox-check.sh` stays.
- **Sharing the Owner's own CLI settings**, as AgenticID did until now. No extra sign-in, but all the problems above.

## Consequences

- How each CLI behaves with a second settings folder on macOS (keychain entries in particular), Linux and Windows is checked in the spike before the build.
