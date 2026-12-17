# Contributing to SubsRelay

Thanks for helping. This page covers how to report a problem, how to set up a development copy, and what a pull request needs.

Found a security problem? Don't open an issue. Follow [SECURITY.md](SECURITY.md) instead.

## Report a bug or ask for a feature

Open an issue. For a bug, include:

- `agid version` and your operating system;
- how SubsRelay runs: in a terminal (`agid serve`), as a background service, or in Docker;
- the output of `agid doctor`;
- what you sent (the request, without keys) and what came back.

Remove API keys, `agid_sk_` keys and sign-in tokens first.

For a bigger change, such as a new provider or a change to the API, open an issue to agree on the approach before you write the code.

## Names

SubsRelay is the product. The repository, the Go module and the code still use the earlier name, AgenticID: the `agid` command, `~/.agenticid`, `AGID_*` settings and `X-Agid-*` headers. Use "SubsRelay" in anything people read, and leave internal names as they are so existing setups keep working. [GLOSSARY.md](GLOSSARY.md) defines the words the code and docs use, such as key, profile, run, session and turn.

## Set up

The repository holds three parts:

| Part | Where | Needs |
| --- | --- | --- |
| `agid`, the local program | `cmd/agid`, `internal/` | Go 1.26 or newer |
| The machine service, which links machines to accounts | `cmd/machine-service`, `internal/machines`, `db/` | Go, and Postgres for its tests |
| The website, docs and customer portal | `portal/` | Node 22.18 or newer |

The README's [Development](README.md#development) section maps the Go packages, and [portal/README.md](portal/README.md) covers the portal.

### Go

```sh
go vet ./...
go test -short ./...
go build -o agid ./cmd/agid
```

- `-short` skips the tests that run the real `claude`, `codex` and `agy` CLIs. Without it, those tests run against whichever CLIs you have installed, in temporary home folders. On macOS that can make the system ask about a missing login keychain, so run the full suite in CI, a VM or a spare user account.
- `AGID_REAL_CLI=1` makes those tests fail, instead of skip, when a CLI is missing.
- The machine service's tests need Postgres. Point `MACHINES_TEST_DATABASE_URL` at a throwaway database, as CI does:
  ```sh
  docker run --rm -d -e POSTGRES_PASSWORD=postgres -p 5432:5432 postgres:16
  MACHINES_TEST_DATABASE_URL='postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable' \
    go test -count=1 ./internal/machines/ ./internal/checkin/ ./db/
  ```
- A build from source doesn't need a SubsRelay account. Only release builds, which carry the machine service's public key, require one.

### Portal

```sh
cd portal
npm ci
npm run typecheck
npm test
npm run build
```

`npm run dev` serves the site, docs and a demo portal that needs no database or accounts. Browser tests need Chromium once: `npx playwright install chromium`, then `npm run test:e2e`.

## Pull requests

- Keep each pull request to one change, with tests for any change in behaviour.
- Update the README, the docs in `portal/src/docs` or `GLOSSARY.md` in the same pull request when behaviour or wording changes.
- CI runs `go vet` and the Go tests on Linux, type-checks the macOS and Windows code, builds the Docker image, tests the machine service against Postgres and, when `portal/`, `db/` or `brand/` change, builds and tests the portal. The macOS and Windows test suites run before each release. If you change code for one of those systems, say how you tested it there.
- Format Go code with `gofmt`. In the portal, write colours only as tokens from `brand/tokens.css`: `npm test` fails on a raw colour.
- Never commit secrets, `.dev.vars`, filled-in env files or real account data. Tests use made-up values.
- Code that decides what a run may touch (`internal/policy`, `internal/keys`, `internal/provider`, `internal/server`) gets extra review. Explain in the pull request what a request can do before and after your change.

## Licence

By opening a pull request, you agree that your contribution is licensed under this repository's licence (see [LICENSE](LICENSE)).
