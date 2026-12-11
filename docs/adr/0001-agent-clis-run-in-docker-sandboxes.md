# Agent CLIs run in Docker Sandboxes

Until now the only thing between a prompt-injected run and the machine was each agent CLI's own flags and Codex's deny list. So each **Agent CLI** now runs in its own long-lived Docker Sandbox (`sbx`, one microVM per sandbox) instead of as a child process of AgenticID. A sandbox has its own kernel, mounts only **Run folders** (never the **Data folder**), keeps provider sign-ins outside the VM behind a host proxy, and filters outbound network. Sandboxes need hardware virtualization (KVM on Ubuntu 24.04+, Apple silicon, Windows 11), so they are optional when self-hosting and always used for hosted **Instances**. `sbx` is pre-1.0 and ships breaking changes most weeks, so AgenticID installs and checks one tested version and moves to a new one on purpose.

## Considered Options

- **Plain containers per agent CLI.** These run on any Docker host, cheap VPSes included, but the boundary is the shared kernel, and we would have to build the network filter and the sign-in isolation ourselves.
- **Hosted sandboxes** (Docker's cloud sandboxes, E2B and similar). These are billed by the hour, stop after an hour by default, and would move the Owner's sign-ins off the machine AgenticID runs on.
