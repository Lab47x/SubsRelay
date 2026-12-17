# Self-hosting SubsRelay

Everything in this repository can run on your own machines. SubsRelay sells a hosted Cloud; it doesn't lock the software. Self-hosting for yourself or inside your organisation is free; the README's [Licence](../README.md#licence) section says what the licence allows.

There are three pieces, and most people need only the first:

| Piece | What it does | Needed for |
| --- | --- | --- |
| **`agid`** (`cmd/agid`) | The local API over your Claude Code, Codex, Antigravity, ChatGPT plan, local models and OpenRouter, with keys, profiles and the dashboard | Everything. On its own it's the whole local product |
| **Accounts** (`portal/`, `cmd/machine-service`, `db/`) | Sign-up, linking machines to an account, signed plans, the machine list | Only if you want machines linked to accounts that you run, for example for a team |
| **Cloud relay** | Reaching your machine from anywhere, end-to-end encrypted ([ADR 0003](adr/0003-cloud-is-a-relay-that-cannot-decrypt.md)) | Not in this repository yet |

## 1. agid on its own

A build from source has no SubsRelay account and no limits: no sign-up, no `agid link`, no check-ins. Only release builds, which carry SubsRelay's public key, ask for an account.

### From source

With Go 1.26 or newer:

```sh
go install github.com/lab47x/agenticid/cmd/agid@latest
agid
```

Or from a checkout:

```sh
git clone https://github.com/Lab47x/SubsRelay.git
cd SubsRelay
go build -o agid ./cmd/agid
./agid
```

`agid` runs setup the first time: it finds or installs the CLIs, signs them in, and creates your first key. The README covers everything after that, from [Set up](../README.md#set-up) to [Run as a service](../README.md#run-as-a-service).

A build from source reports its version as `dev`, so it never looks for updates and the dashboard doesn't offer **Update now**. Don't run `agid update` on it: that installs SubsRelay's newest release in its place, which asks for a subsrelay.com account. To update, pull and build again (or run `go install …@latest` again), then restart SubsRelay.

### In Docker

`docker-compose.yml` builds the image from this checkout, so it needs no account either:

```sh
docker compose up -d
docker compose exec -it agenticid agid setup
docker compose restart agenticid
```

See [Docker](../README.md#docker) in the README for volumes, sign-in and networking.

## 2. Your own accounts

Run this only if you want your machines to link to an account system you control, the way release builds link to subsrelay.com. It has three parts, and they meet only in Postgres ([ADR 0011](adr/0011-the-portal-and-the-machine-service-meet-only-in-postgres.md)):

- **Postgres** holds accounts, machines and the commands between the two services. The schema and the grants for each service's role are in [db/README.md](../db/README.md).
- **The machine service** (`cmd/machine-service`) links machines and answers their check-ins with a plan it signs with its private key. It's one small Go binary behind a reverse proxy or tunnel.
- **The portal** (`portal/`) is the website, docs and account portal: sign-up, email verification, two-factor sign-in, approving a machine link, and the machine list. It runs as one Cloudflare Worker.

[go-live.md](go-live.md) is the runbook SubsRelay follows to run these. Follow it with your own names, and with these differences:

1. **Database** (go-live step 2). Use Postgres 16 or newer (CI tests on 16; SubsRelay runs on Neon). Create the `portal_runtime` and `relay_service` roles, run `npm run db:migrate` from `portal/` as the owner, then apply the grants from [db/README.md](../db/README.md).
2. **Signing key** (step 3). Run `go run ./cmd/machine-service keygen`. Keep `SIGNING_KEY` secret: anyone who has it can sign any plan for your machines.
3. **Machine service** (step 4). Build it with `CGO_ENABLED=0 go build -o machine-service ./cmd/machine-service`, install it with the files in [deploy/machine-service](../deploy/machine-service), and set `DATABASE_URL`, `SIGNING_KEY` and `PORTAL_ORIGIN` (your portal's address) in its env file. Keep `LISTEN=127.0.0.1:8080` from the example file (without it, the service listens on every interface), put it behind a tunnel or a TLS proxy, and set `CLIENT_IP_HEADER` to the header your proxy puts the caller's address in.
4. **Portal** (steps 5, 6 and 8). The portal is written for subsrelay.com. Before you deploy it, change:
   - in `portal/wrangler.jsonc`: the Worker name, `routes`, the `*_ORIGIN` variables, `MAIL_FROM` and the `send_email` sender, `ADMIN_USERS`, and the R2 bucket (or remove it if you don't serve downloads);
   - `sites` in `portal/src/shared.ts`, and the canonical addresses in the prerendered pages;
   - the SubsRelay name, logo and wording, which aren't yours to use for your own service.

   Then set its secrets (`DATABASE_URL`, `BETTER_AUTH_SECRET`, `MFA_SECRET`, `RESEND_API_KEY`, and the optional Google and GitHub sign-in ones) and run `npm run deploy`. [portal/README.md](../portal/README.md) lists every setting.
5. **agid builds that trust your key.** Build agid with your public key and your machine service's address:
   ```sh
   go build -o agid -ldflags "-X main.version=v1.0.0-yourorg \
     -X github.com/lab47x/agenticid/internal/account.publicKeys=<PUBLIC_KEY> \
     -X github.com/lab47x/agenticid/internal/account.serviceURL=https://machines.example.com" \
     ./cmd/agid
   ```
   Such a build refuses runs until the machine is linked with `agid link`, and checks in with your machine service. Several public keys, separated by commas, let you rotate the signing key without breaking machines. `.goreleaser.yaml` and the `ACCOUNT_KEYS` and `ACCOUNT_SERVICE` build arguments of the `Dockerfile` do the same for release archives and images.

Leave `main.version` out of a build that trusts your key. The build is then `dev`: it never looks for updates, the dashboard has no **Update now**, and you update it by building again. Don't run `agid update` on it: that installs SubsRelay's newest release in its place, which trusts SubsRelay's key instead of yours, so your linked machines stop running.

Only if you publish your own releases, in the same layout (`<base>/latest` holding the tag, `<base>/<tag>/` holding the archives and `checksums.txt`), set `AGID_DOWNLOAD_BASE` to `<base>` everywhere agid runs. The background service doesn't inherit your shell's variables: `agid service install` gives it only `AGID_HOME` and `PATH`. Without the variable there, its daily check and the dashboard's **Update now** still install SubsRelay's release.

- **Linux:** run `systemctl --user edit agenticid.service`, add `[Service]` and `Environment=AGID_DOWNLOAD_BASE=<base>`, then `agid service restart`. This drop-in file survives reinstalling the service.
- **macOS:** add `AGID_DOWNLOAD_BASE` under `EnvironmentVariables` in `~/Library/LaunchAgents/dev.agenticid.plist`, then reload it: `launchctl bootout gui/$(id -u)/dev.agenticid` and `launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/dev.agenticid.plist` (`agid service restart` restarts the process but doesn't reread the file). `agid service install` rewrites that file, so add it again after each reinstall.
- **Windows:** set it as a user environment variable (`setx AGID_DOWNLOAD_BASE <base>`), then sign out and in again so the logon task sees it.
- **Docker:** add it to the container's `environment`.

Stripe, Cloud invitations and the waiting list are only for SubsRelay's paid plans, which stay off while `cloudOpen` in `portal/src/shared.ts` is false. A self-hosted portal doesn't need them.

## 3. Cloud relay

The relay that reaches your machine from anywhere isn't in this repository yet. Its design is in [ADR 0003](adr/0003-cloud-is-a-relay-that-cannot-decrypt.md), [ADR 0004](adr/0004-the-cloud-domain-has-its-own-dns-server.md) and [ADR 0005](adr/0005-addresses-are-a-name-plus-four-digits.md). Until it ships, you can reach a self-hosted agid from elsewhere through your own tunnel or VPN, with TLS, as [Security](../README.md#security) in the README describes.

## Getting help

Self-hosted setups are supported by the community: open an issue. SubsRelay's own support covers subsrelay.com accounts and Cloud.
