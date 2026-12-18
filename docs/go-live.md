# Go live: the local launch

This runbook puts SubsRelay's local product in front of real users: the site and portal on Cloudflare, the database on Neon, email through Resend, the machine service on one small server, and agid downloads on subsrelay.com. The second domain, subsrelay.app, is kept for Cloud addresses and stays parked until Cloud opens. Free is the only plan: no limit on runs or machines, with an account. Cloud and Business stay "coming soon" (`cloudOpen = false` in `portal/src/shared.ts`), so nothing is sold yet and Stripe waits until Cloud opens.

Work through it in order. Each step ends with a check. Steps marked **(owner)** need the owner's own accounts, cards or decisions. Everything else is commands.

What runs where:

| Piece | Where | Address |
| --- | --- | --- |
| Site, docs and portal (`portal/`) | Cloudflare Workers, one Worker | `subsrelay.com`, `docs.subsrelay.com`, `portal.subsrelay.com` (`www.subsrelay.com` redirects to the site) |
| agid downloads | R2 bucket `subsrelay-downloads`, served by the same Worker | `subsrelay.com/install.sh`, `/download/…` |
| Database (`db/`) | Neon Postgres | none (connection strings only) |
| Machine service (`cmd/machine-service`) | One small Linux server, behind Cloudflare Tunnel | `machines.subsrelay.com` |
| Email | Resend, with Cloudflare Email Service as failover | from `accounts@subsrelay.com` |
| Payments | Stripe hosted Checkout and Customer Portal, once Cloud opens | |
| Cloud addresses | Parked on Cloudflare until Cloud opens (see "Before Cloud opens") | `subsrelay.app`, such as `abu-4821.subsrelay.app` |

Expected running cost at launch is about $19 a month: Workers Paid $5, the server about $12 and Neon about $2, with Resend on its free plan. The database sleeps whenever nobody is using it, because the portal and the machine service only wake it for real work and once an hour (see step 2). Resend Pro adds $20 once signups pass about 30 a day (step 5).

## 0. Decisions first (owner)

These change what gets deployed, so settle them before step 1:

- [x] **Work use on Free:** decided 2026-12-13. Free is for personal, non-commercial use only, even while Cloud and Business are "coming soon". The pricing page, FAQ and terms already say so.
- [ ] **Terms and privacy pages** reviewed by a lawyer.
- [ ] **Support address** `support@subsrelay.com` receives mail.

## 1. Cloudflare account and domain (owner)

1. Confirm both domains are on this Cloudflare account with Cloudflare's nameservers active: `subsrelay.com` for everything in this runbook, and `subsrelay.app` for Cloud later.
   - Park `subsrelay.app` so nobody can send email in its name. Add these DNS records to it and nothing else:

     | Type | Name | Content |
     | --- | --- | --- |
     | `MX` | `@` | `.`, priority `0` (a null MX: this domain receives no mail) |
     | `TXT` | `@` | `v=spf1 -all` |
     | `TXT` | `_dmarc` | `v=DMARC1; p=reject;` |

   - Never point `subsrelay.app` or any name under it at the Worker or the tunnel. The portal refuses requests for the cloud domain, and Cloud addresses must never share a site with the portal's sign-in.
2. Buy **Workers Paid** ($5 a month). Email Service needs it to send to any address, and password sign-in needs more CPU time than the free plan allows.
3. Create the downloads bucket. From `portal/`:
   ```sh
   npx wrangler login
   npx wrangler r2 bucket create subsrelay-downloads
   ```
4. Turn on Email Service sending for the domain, which adds its DNS records:
   ```sh
   npx wrangler email sending enable subsrelay.com
   ```

**Check:** `npx wrangler r2 bucket list` shows `subsrelay-downloads`, `npx wrangler email sending list` shows `subsrelay.com`, and `dig +short TXT _dmarc.subsrelay.app` prints the reject policy.

## 2. Neon database (owner, then commands)

1. **(owner)** Create a Neon project close to most users (for example AWS Frankfurt or US East), on the **Launch** plan. Launch has no monthly minimum and bills compute only while the database is awake, so at launch it costs about $2 a month. Keep scale to zero on (suspend after 5 minutes).
   - The database wakes once an hour at :00, when the portal's cron and the machine service's sweep run together: about 15 CU-hours a month.
   - Each linked machine wakes it for up to four check-ins a day: at most about 2.5 CU-hours a month each, at $0.106 per CU-hour.
   - Sign-ups, portal visits and links wake it too, only while people use them.
   - Avoid Free for real users: it stops the database for the rest of the month after 100 CU-hours, which takes the portal and check-ins down. With about 30 linked machines that could happen before the month ends.
2. In the Neon SQL editor, as the project owner, create the two runtime roles. Use different long random passwords, each at least 12 characters with a mix of character types:
   ```sql
   create role portal_runtime with login password '…';
   create role relay_service with login password '…';
   ```
3. Apply the schema with the **owner's** connection string, from `portal/`:
   ```sh
   export DATABASE_URL='postgresql://neondb_owner:…@ep-…/neondb?sslmode=require'
   npm ci && npm run db:migrate
   unset DATABASE_URL
   ```
4. Run the grants in the "Install and permissions" section of [db/README.md](../db/README.md) in the SQL editor.

**Check:** connected as `relay_service`, `select count(*) from ready_commands;` works, and `select count(*) from profiles;` is refused.

Keep three connection strings for later:
- owner: for migrations only;
- `portal_runtime`: the **pooled** endpoint (`-pooler` in the host) for the Worker;
- `relay_service`: the **direct** endpoint for the machine service.

## 3. The signing key (owner)

The machine service signs every machine's plan, and agid release builds trust only its public key. On a computer you trust, with the repository checked out:

```sh
go run ./cmd/machine-service keygen
```

- `SIGNING_KEY=…` is the secret. It goes only into the server's env file (step 4) and your password manager. Anyone holding it can sign any plan. Never commit it or paste it into chat.
- `PUBLIC_KEY=…` is public. In GitHub, go to **Settings > Secrets and variables > Actions > Variables** and set the repository variable `AGID_ACCOUNT_KEYS` to that value.

To rotate the key later:
1. Release agid with both public keys, comma-separated.
2. Switch the server to the new `SIGNING_KEY`.
3. Drop the old public key in a later release.

## 4. The machine service server

1. **(owner)** Rent the smallest Linux server (1 vCPU, 1 GB, Ubuntu 24.04) at Hetzner, DigitalOcean or Vultr, about $5 to $12 a month. It needs no open inbound ports: only SSH for you.
2. Get the binary. Each release attaches `machine-service_linux_amd64.tar.gz` (or `_arm64`) to its GitHub release. The archive also holds the two files in [deploy/machine-service](../deploy/machine-service). Before the first release, build it yourself with `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o machine-service ./cmd/machine-service` and copy it over with the files in `deploy/machine-service/`.
3. On the server:
   ```sh
   sudo install -m 0755 machine-service /usr/local/bin/machine-service
   sudo install -d -m 0700 /etc/subsrelay
   sudo install -m 0600 machine-service.env.example /etc/subsrelay/machine-service.env
   sudoedit /etc/subsrelay/machine-service.env     # DATABASE_URL (relay_service, direct), SIGNING_KEY
   sudo install -m 0644 machine-service.service /etc/systemd/system/
   sudo systemctl daemon-reload && sudo systemctl enable --now machine-service
   curl -s http://127.0.0.1:8080/healthz
   ```
   If it does not start, `journalctl -u machine-service -e` says why.
4. **(owner)** Put it on the internet with Cloudflare Tunnel. Tunnels are outbound-only: there are no ports to open and no certificate to renew.
   1. In the Cloudflare dashboard, go to **Networking > Tunnels > Create a tunnel** and name it `machines`.
   2. Choose Debian. Run the install command the dashboard shows on the server; it installs `cloudflared` as a service with the tunnel's token.
   3. Under **Routes > Add route > Published application**, set the subdomain to `machines`, the domain to `subsrelay.com`, and the service URL to `http://localhost:8080`.

   The service listens on 127.0.0.1 only, so `CF-Connecting-IP` (set in the env file) is the caller's real address for its rate limits.

**Check:** `curl -s https://machines.subsrelay.com/healthz` answers `ok`, from anywhere.

## 5. Resend (owner)

1. Create the Resend account, add `subsrelay.com`, and add the DNS records it lists in Cloudflare. Wait until the domain shows as verified.
2. Create an API key with sending access only.
3. Start on **Free**: 3,000 emails a month, at most 100 a day. Each signup sends about three emails, so Free covers about 30 signups a day. Past that, Resend refuses the rest of the day's emails and the portal sends them through Cloudflare Email Service instead (step 1), which Workers Paid includes up to 3,000 a month. Nobody misses an email.
   Move to **Pro** ($20 a month, 50,000 emails) when signups pass about 30 a day, or when the Worker logs show "Resend could not send (429)" on most days. Upgrading needs no change here.
4. Turn off click and open tracking: the security links in the emails must reach the portal unchanged.

**Check:** the domain is verified in Resend.

## 6. Sign in with Google and GitHub (owner, optional at launch)

Email and password works without these. To offer them, create an OAuth app at Google and at GitHub for `https://portal.subsrelay.com`, with these callbacks:
- `https://portal.subsrelay.com/api/auth/callback/google`
- `https://portal.subsrelay.com/api/auth/callback/github`

Keep each client ID and secret for step 8.

## 7. Stripe: skip until Cloud opens

Nothing is sold at the local launch, so Stripe is not needed yet. `npm run stripe:setup` refuses to run while `cloudOpen` is false. When Cloud opens: finish Stripe's business verification **(owner)**, run `AMOUNT_CLOUD_CENTS=2000 AMOUNT_BUSINESS_CENTS=… npm run stripe:setup -- --live` from `portal/`, then `npm run stripe:setup -- --live --webhook` once the portal is deployed, and set the `STRIPE_*` secrets that `portal/README.md` lists.

## 8. Deploy the site and portal

From `portal/`:

1. Check the non-secret settings in `wrangler.jsonc`:
   - `MAIL_FROM` is the verified sender.
   - `CLOUD_DOMAIN` stays `relay.example` while Cloud is closed. It becomes `subsrelay.app` when Cloud opens; the portal refuses any name under `subsrelay.com`.
2. Set the secrets, one prompt each:
   ```sh
   for name in DATABASE_URL BETTER_AUTH_SECRET MFA_SECRET RESEND_API_KEY; do npx wrangler secret put "$name"; done
   # Optional: GOOGLE_CLIENT_ID GOOGLE_CLIENT_SECRET GITHUB_CLIENT_ID GITHUB_CLIENT_SECRET
   ```
   - `DATABASE_URL` is the `portal_runtime` **pooled** string.
   - Generate `BETTER_AUTH_SECRET` and `MFA_SECRET` with `openssl rand -base64 48` each, and keep them stable.
   - Leave the `STRIPE_*` secrets unset until Cloud opens (step 7). Free needs no billing.
3. Deploy:
   ```sh
   npm run deploy
   ```
4. Turn on automatic deploys. After this, every push to `main` that changes `portal/`, `db/` or `brand/` deploys by itself once the Portal checks pass. Actions > Portal > **Run workflow** on `main` redeploys without a new commit. Standard runners are free for a public repository, so this costs nothing.
   - In Cloudflare, go to **Account API tokens** > **Create Token** and pick the **Edit Cloudflare Workers** template. Under Account Resources choose the SubsRelay account only; under Zone Resources choose `subsrelay.com` only. Copy the token once.
   - In GitHub, go to **Settings** > **Environments** > **New environment** and name it `production`. Under **Deployment branches and tags**, choose **Selected branches and tags** and add `main`. Do this before the automatic-deploy change is merged: a run that names a missing environment creates it with no rules, as step 9.1 says for `downloads`.
   - Optional: under **Deployment protection rules**, tick **Required reviewers** and add yourself. Each deploy then waits in the Actions tab until you press **Approve and deploy**, so nothing goes live without your click.
   - Add two **environment secrets** to `production`: `CLOUDFLARE_API_TOKEN` (the token) and `CLOUDFLARE_ACCOUNT_ID` (the account ID from the dashboard's Workers overview).
   - The Worker's own secrets (step 2) stay in Cloudflare and are not needed here. The token lives only in `production`, so pull request runs, from forks too, never see it. Keep it separate from the `downloads` environment's R2 token in step 9.
   - If `production` already exists because a deploy run created it, open it and add the `main` rule under **Deployment branches and tags** before adding the secrets. Until the secrets are set, the deploy job fails on `main` with a message saying so; the checks still run.

**Check:**
- `https://subsrelay.com` shows the site, with Cloud and Business as "Coming soon".
- `https://portal.subsrelay.com/sign-up` creates an account, and the verification email arrives.
- `https://www.subsrelay.com/pricing` redirects to `https://subsrelay.com/pricing`. Deploying adds the `www` DNS record, since `www.subsrelay.com` is one of the Worker's custom domains; if a `www` record already exists, delete it first.
- `https://docs.subsrelay.com/quickstart` shows the quickstart, and `https://subsrelay.com/docs/quickstart` redirects there. Deploying adds the `docs` DNS record the same way; if a `docs` record already exists, delete it first.
- `https://subsrelay.com/install.sh` answers 503 "not published yet" until step 9.

## 9. First agid release

1. **(owner)** In GitHub, in this order. The Cloudflare token can replace the public installer, so it must never be a repository secret: every pull request run can read those.
   1. **Settings > Environments > New environment**, named `downloads`. Under **Deployment branches and tags**, choose **Selected branches and tags** and add a tag rule `v*`. Do this before adding any secret: a release run that names a missing environment creates it with no rules.
   2. In that environment, under **Environment secrets**, add `CLOUDFLARE_API_TOKEN` (an API token with **Workers R2 Storage: Edit** on the account) and `CLOUDFLARE_ACCOUNT_ID`.
   3. **Settings > Rules > Rulesets > New ruleset > New tag ruleset**: target tags matching `v*`, restrict creations, updates and deletions, and put only yourself in the bypass list. Then only you can start a release.
   4. **Settings > Secrets and variables > Actions > Variables**: add the repository variable `AGID_ACCOUNT_KEYS`, from step 3. It is public, so a variable is right.

   The repository is public, so environments, their secrets, tag rulesets and the standard runners all work on GitHub's Free plan.
2. Check that CI is green on `main`: every pull request and push to `main` runs the macOS and Windows tests too. The release runs them again and stops if they fail, but by then the tag is used up. Then tag and push from `main`:
   ```sh
   git tag v1.0.0 && git push origin v1.0.0
   ```
   Releases v1.0.0 to v1.1.4 were built and uploaded from a PC while Actions minutes were short. Their tags exist only on that PC: never push them, because a pushed tag runs the release again and replaces the live files. Tag the next release, v1.1.5 or later, on GitHub.
   The workflow runs the macOS and Windows tests, refuses to run without the key, builds every platform with it, uploads the downloads, and attaches the machine service archives to the GitHub release. To try the pipeline first, push `v1.0.0-rc.1`: a pre-release uploads its files but does not become `latest`.

**Check:**
- **Settings > Secrets and variables > Actions** lists no `CLOUDFLARE_*` repository secret; both are under the `downloads` environment.
- `curl -fsSL https://subsrelay.com/download/latest` prints the tag.
- `curl -fsSL https://subsrelay.com/install.sh | sh` installs agid on a clean Mac or Linux machine.
- `irm https://subsrelay.com/install.ps1 | iex` installs it on Windows.

## 10. End-to-end test with a real account

On a computer that has never run agid:

1. Sign up on the portal (Free).
2. Install agid with the one-line command. Run `agid`: setup, then **Link this machine**. Check that the code matches in the browser and approve it.
3. `agid doctor` shows `Account <name>, plan Free.` The portal's machines page lists the computer.
4. Send one request through the API. It succeeds, with no run count in the response.
5. Link a second computer to the same account: Free has no machine limit.
6. Remove the first machine in the portal. The next check-in unlinks it, and requests get 403 `account_required`.

## 11. Keep it running

- **Uptime:** watch `https://machines.subsrelay.com/healthz` and `https://subsrelay.com/` with an uptime checker, such as Cloudflare Health Checks or UptimeRobot.
- **Logs:**
  - the Worker: `npx wrangler tail` or the dashboard's Workers Logs. "Resend could not send" means the Cloudflare fallback sent that email.
  - the machine service: `journalctl -u machine-service`.
- **Backups:** Neon Launch keeps 7 days of history for point-in-time restore. Copy `/etc/subsrelay/machine-service.env` and the signing key to your password manager. A new server needs only them and the binary.
- **Watch for:** failed receipts (`select * from relay.receipts where not successful order by finished_at desc`), old unsent email (`select count(*) from mail_queue where sent_at is null and next_attempt < now() - interval '2 hours'`), and the Neon compute hours. Email normally goes out the moment it is created; the hourly cron only retries what failed.
- **Updates:**
  - The site and portal: merge to `main`; the Portal workflow deploys after its checks pass (step 8.4).
  - agid: push a new tag.
  - The machine service: replace the binary and run `sudo systemctl restart machine-service`. agid machines keep working through a restart, because a machine keeps working while it cannot reach the service.

## Before Cloud opens: the cloud domain

None of this is needed for the local launch. It is here because some of it takes weeks.

- **Nameservers.** Cloud addresses need our own DNS server for `subsrelay.app` ([ADR 0004](adr/0004-the-cloud-domain-has-its-own-dns-server.md)). A domain registered with Cloudflare Registrar must use Cloudflare's nameservers ([Registrar FAQ](https://developers.cloudflare.com/registrar/faq/)). If `subsrelay.app` is registered there, either move it to a registrar that allows other nameservers (a domain cannot change registrar within 60 days of being registered or of a change of owner), or delegate one subdomain to our DNS servers, which makes addresses one label longer, such as `abu-4821.on.subsrelay.app`.
- **Certificate limits.** Ask Let's Encrypt for a higher limit for the cloud domain, or add it to the Public Suffix List ([ADR 0003](adr/0003-cloud-is-a-relay-that-cannot-decrypt.md)). Both take weeks.
- **HTTPS only.** Every `.app` name is on the browsers' HSTS preload list, so browsers only reach Cloud addresses over HTTPS. That already holds, because every address has its own certificate.
- Set `CLOUD_DOMAIN` to `subsrelay.app` (or the delegated subdomain) in `portal/wrangler.jsonc`.
