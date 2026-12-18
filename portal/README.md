# SubsRelay

A single TypeScript project for the public website and customer portal. Vite and React prerender public pages, including documentation, pricing and legal drafts. A Hono Worker serves the appropriate host, handles authentication and Stripe events, and sends queued email. Postgres.js connects to Neon over TLS. The Go machine service will live in this same repository (ADR 0010) and meets the portal only in the shared Postgres database described in [the database contract](../db/README.md).

## Try the interface

Use Node 22.18 or newer. Run these commands inside `portal/`.

```sh
npm install
npm run dev
```

Open [the marketing site](http://localhost:5173/), [the docs](http://docs.localhost:5173/) or [the sign-in page](http://localhost:5173/sign-in). The docs have their own host, so locally they answer on `docs.localhost`, which browsers send to this computer. Select **Explore demo** to try a Cloud subscription with three machines. Use **Link machine** and **Simulate a device request** for approval. Switch to Free under Billing to see the account a new user gets. Use `123456` for demo MFA and `DEMO-CLOUD` for an invitation. Demo data stays in the browser. It cannot send mail, authenticate users or bill anyone. Use only sample information.

`npm run preview:file` builds `preview/SubsRelay.html`, a self-contained review file with embedded fonts and a memory-only demo. Open it directly in a browser. Reload to reset. Colours, marks and fonts come from the shared [`brand/`](../brand/design.md) folder at the repository root, which the agid dashboard also uses. Write colours only as tokens from `brand/tokens.css`: `npm test` fails on a raw colour anywhere in the portal. After changing a token run `npm run brand`, which regenerates `brand/tokens.json` (read by the emails) and `brand/brand-kit.html`. See [design.md](../brand/design.md) for the layout and interaction rules.

| Command | Purpose |
| --- | --- |
| `npm test` | Run account, auth, mail, routing, Stripe, Postgres contract and brand token tests using PGlite and mocked external services |
| `npm run typecheck` | Check frontend, Worker, scripts and tests |
| `npm run build` | Check types and build the prerendered site and portal shell in `dist/` |
| `npm run worker:check` | Bundle the Worker and assets using Wrangler’s deployment dry run after the build |
| `npx playwright install chromium` then `npm run test:e2e` | Run desktop and mobile browser tests against a local Vite server |
| `npm run worker:dev` | Start a Worker using real test integrations at [localhost on port 8788](http://localhost:8788/) |
| `npm run deploy` | Build and deploy the Worker and its custom domains on the configured Cloudflare account. Pushes to `main` deploy automatically through the Portal workflow (docs/go-live.md step 8) |

## End-to-end development

1. Copy `.dev.vars.example` to `.dev.vars`. Keep it untracked. Set the site and portal origins to `http://localhost:8788` for one local server. `DOCS_ORIGIN` points at the docs on the Vite dev server, since `wrangler dev` answers as one host. The default `8787` is reserved for agid. Use a separate Neon development branch with `sslmode=require`. Use the Neon pooled endpoint for the runtime and a migration owner for setup. The scripts read exported environment variables directly. Wrangler reads `.dev.vars`.
2. Export the migration `DATABASE_URL` in your terminal and run `npm run db:migrate`. It applies the whole series in `db/`, including the relay tables and the machine service's private schema. See [the database contract](../db/README.md) for ownership, grants and the exact handoff. The relay tables start empty: machines appear only once the machine service (`cmd/machine-service`) links them.
3. Set independent `BETTER_AUTH_SECRET` and `MFA_SECRET` values. Generate each with `openssl rand -base64 48`. Keep them stable across deployments. Configure `RESEND_API_KEY` and a verified `MAIL_FROM`. Cloudflare Email Service is the fallback sender: when Resend is unreachable, or answers 401, 403, 429 or 5xx (a refused or suspended key, an unverified domain, a quota, or an outage), the Worker sends the same email through the `EMAIL` binding in `wrangler.jsonc`. It needs the Workers Paid plan and `subsrelay.com` onboarded for sending (`npx wrangler email sending enable subsrelay.com`, or Email Service in the dashboard), which adds its DNS records next to Resend's. The binding may send only from the `MAIL_FROM` address; a test checks the two match. Under `wrangler dev` the binding only logs the email; add `"remote": true` to it to send real mail. Accounts require email verification. The Security page shows the authenticator setup key as a QR code drawn in the browser and as an `otpauth://` link for setting up on the same phone (SHA-1, six digits, 30 seconds), with the key itself under "Can’t scan the code?". Setup has a ten-minute enrollment window. The portal needs a fresh code for each link, removal or Cloud change. A consumed code cannot be used again in the same time step.
4. Register Google and GitHub OAuth clients for the portal origin. Set the IDs and secrets in the example file. Register `/api/auth/callback/google` and `/api/auth/callback/github` on that exact origin. Production sign-in and cookie issuance are restricted to `https://portal.subsrelay.com`. Sign-in to a model provider happens exclusively inside agid.
5. Stripe is needed only once Cloud opens (see below). Set `CLOUD_DOMAIN` to a separately registered domain that is unrelated to subsrelay.com: `subsrelay.app` once Cloud opens. Only use labels from Go to build display addresses. This domain must never route to this Worker.
6. Create the R2 bucket for agid downloads once: `npx wrangler r2 bucket create subsrelay-downloads`. The Worker reads it through the `DOWNLOADS` binding and serves `/install.sh`, `/install.ps1`, `/download/latest` (the latest tag) and `/download/<tag>/<file>` (archives and `checksums.txt`) on the site. The release workflow fills it when a `v*` tag is pushed (see [the release section in the main README](../README.md#releases)). Until the first release, these routes answer 503. Under `wrangler dev` the binding is a local, empty bucket; add `"remote": true` to it to read the real one.
7. Run `npm run worker:dev`. The Worker build excludes the demo code. Use Stripe test cards, a test mailbox and the development Go service. Disable any email-provider click tracking on transactional security links. If using the local scheduler, enable Wrangler’s scheduled event testing mode and trigger `/__scheduled` to process the queue.

## Stripe products and invitations

Free has no Stripe product and no run or machine limit. The paid plans are Cloud at $20 a month and Business at a placeholder $39 per person, both recurring USD monthly prices, and both coming soon. The plan copy and amounts live in `src/shared.ts`.

```sh
# Once cloudOpen is true, export a Stripe test key in STRIPE_SECRET_KEY before setup.
npm run stripe:setup
# Add a hosted webhook when the configured portal URL is reachable.
npm run stripe:setup -- --webhook
# Use the Stripe CLI for local forwarding.
stripe listen --forward-to http://localhost:8788/api/stripe/webhook
```

Save the returned price IDs, both billing portal configuration IDs and the webhook signing secret in the corresponding environment settings. Keep the webhook signing secret private. Use the CLI signing secret for forwarded local events. To provision final live amounts, supply `AMOUNT_CLOUD_CENTS` and `AMOUNT_BUSINESS_CENTS`, review the displayed prices and explicitly pass `--live`. While `cloudOpen` in `src/shared.ts` is false there is nothing to sell: the script refuses to run, the site and portal show Cloud and Business as coming soon, and the server refuses Cloud invitations and Cloud or Business checkout. The script does not run during builds.

Initial subscriptions use hosted Checkout. Changes to an existing subscription open Stripe’s hosted update confirmation flow. Selecting Free schedules cancellation through Stripe. This keeps a single subscription per account. Separate configurations keep invite-only upgrades out of the standard billing portal. Stripe webhooks use raw-body signatures, event deduplication, a price allowlist and reconciliation of current subscriptions. Active and trialing subscriptions receive paid entitlements. The initial policy falls back to Free on past-due or unpaid status. Decide on any grace period before launch.

## Admin page

`/admin` in the portal shows how many accounts, machines and waitlist sign-ups there are, then lists every account (username, email, status, sign-up date, sign-in method, plan, machine count, last check-in, last portal sign-in) and the waitlist, with a search box. It opens only for Better Auth user IDs listed, comma-separated, in `ADMIN_USERS` in `wrangler.jsonc`, and only once that account has an authenticator app and has entered its code this session. For anyone else `/api/admin` answers 404 and the page isn't listed. To add an admin, find the user ID with `select id from "user" where email='…'`, add it to `ADMIN_USERS`, and deploy. It is read-only and uses the runtime role's existing grants.

Users join the waitlist at `/waitlist` or from the portal. To issue an invitation, export a database URL with invitation privileges and run `npm run invite -- user@example.com`. Deliver the printed code privately to the intended recipient. Only its digest is saved. The code expires after 14 days and can be redeemed once by that verified account. Beta eligibility does not start a paid subscription.

## Operations and release checks

- `server/mail.ts` contains HTML and plain-text versions of welcome, new-machine, Cloud moved, password-reset and verification emails. Each email is sent as soon as it is queued, after the response (`sendNow`); a link alert waits up to about 16 seconds for the machine service to confirm the link. The scheduled Worker runs hourly at :00 to retry anything that failed and to queue alerts it missed. Monitor delivery failures and the age of pending commands. A `Resend could not send` warning in the Worker logs means the Cloudflare fallback sent that email; if it repeats, check the Resend account. If Resend times out after accepting an email, the fallback can send a second copy. A security link immediately posts a one-time action to the portal. The Go service must enforce the denial view for instant revocation.
- Review the proposed [database permissions](../db/README.md), integrate the real Go projections and check that Go applies the one-hour rule for Cloud moves. Run actual link, remove, move, cancellation, email recovery and checkout tests in staging. Keep machine tokens and key material out of portal storage and logs.
- Set nonsecret configuration in `wrangler.jsonc` and provide secrets with `npx wrangler secret put NAME` or your CI secret store. Keep credentials out of `VITE_*` variables. Use separate OAuth apps and Stripe endpoints per environment. Custom domains are `subsrelay.com`, `docs.subsrelay.com` and `portal.subsrelay.com` (and `www.subsrelay.com`, which redirects). Update the matching origins in `src/shared.ts` and prerendered canonical URLs if those names change.
- Resend Free is enough at launch: past its 100 emails a day (about 30 signups) Resend refuses with 429 and the Cloudflare fallback sends the rest. Move to Resend Pro when signups regularly pass that. Before rollout, finalize price and usage policies, verify the support address, replace example domains, validate installer URLs, review the legal drafts and confirm provider terms and Cloud encryption guarantees with the relevant teams. Finalize monitoring, backup, support recovery and retention practices. The portal cannot enforce network encryption or provider permissions on behalf of agid.

