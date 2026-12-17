# Security policy

SubsRelay runs Claude Code, Codex and other agent CLIs on your computer and hands them requests from your own programs. A security bug here can expose someone's files, sign-ins or API keys, so we want to hear about it.

## Report a vulnerability

Please don't open a public issue, discussion or pull request for a security problem.

Report it privately through GitHub instead: on this repository's **Security** tab, choose **Report a vulnerability** ([direct link](https://github.com/Lab47x/SubsRelay/security/advisories/new)). Only the maintainers can see the report.

Please include:

- what an attacker can do, and what they need first (a key, a local account, a web page the victim opens, and so on);
- steps to reproduce, or a proof of concept;
- the SubsRelay version (`agid version`), your operating system, and how SubsRelay runs (terminal, background service or Docker);
- for agent CLI issues, the CLI and its version (`claude --version`, `codex --version`).

Remove API keys, `agid_sk_` keys, sign-in tokens and personal data from anything you send.

## What happens next

- We aim to reply within three working days, and to tell you whether we can reproduce the problem within ten.
- We fix confirmed problems in a new release. `agid update` and the dashboard's **Update now** install it.
- We publish a GitHub security advisory once a fix is out, and credit you in it unless you ask us not to.
- Please give us 90 days, or until a fix is released if that comes first, before you publish details. Tell us if you need a different timeline and we will work something out.

## Supported versions

Only the latest release gets security fixes. Builds from source get them from the latest `main`.

## Scope

In scope:

- `agid`: the API server, keys and profiles, the run policy and run folders, the dashboard and its password, setup, updates and uninstall, and the background service on macOS, Linux and Windows;
- the install scripts (`scripts/install.sh`, `scripts/install.ps1`) and the release pipeline (`.github/workflows/release.yml`);
- the machine service (`cmd/machine-service`) and the signed plans it issues;
- the website, docs and customer portal (`portal/`) and the database contract (`db/`).

Out of scope:

- bugs in Claude Code, Codex, Antigravity or the model providers themselves: report those to Anthropic, OpenAI or Google;
- what a run can do once you give its profile more power yourself, such as a `Bash` tool, extra folders or Codex's `danger-full-access` (`agid doctor` warns about the first and the last);
- attacks that need an attacker who already controls your user account on the computer running `agid`;
- prompt injection that only does what the key's profile already allows (see [Security](README.md#security) in the README for what each profile limits);
- denial of service by sheer volume, spam, social engineering, and missing hardening headers with no attack behind them.

## Testing safely

- Test against your own installation. The README's [Development](README.md#development) section and [portal/README.md](portal/README.md) show how to run `agid`, the machine service and the portal locally.
- On the hosted service (`subsrelay.com`, `portal.subsrelay.com`, `machines.subsrelay.com`), use only accounts you own, don't touch other people's data, and don't run automated scanners or load tests.
- If you reach someone else's data by accident, stop, don't keep a copy, and tell us in your report.

We won't take legal action against good-faith research that follows this policy.
