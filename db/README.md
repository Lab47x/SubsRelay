# Shared Postgres contract

This contract separates the account control plane from the machine service, as [ADR 0011](../docs/adr/0011-the-portal-and-the-machine-service-meet-only-in-postgres.md) records. The SQL files here are the one migration series both sides run against; the portal's `npm run db:migrate` applies them. All references to a user across services use the opaque Better Auth user ID. Keep the Go service, hostnames, certificate issuance, DNS, traffic encryption and device token endpoints in the machine project.

| Owner | Relations | Purpose |
| --- | --- | --- |
| Portal | `"user"`, `account`, `"session"`, `verification` | Authentication on the portal domain |
| Portal | `profiles`, `released_handles`, `mfa_sessions` | Plan, handle reservation and session assurance |
| Portal | `waitlist`, `invitations`, `processed_events` | Cloud eligibility and Stripe deduplication |
| Portal | `commands`, `mail_queue`, `request_limits` | User approvals, notification outbox and abuse limits |
| Go | `relay.machines` | Safe machine summary with online flag, last check-in, link time and optional Cloud label |
| Go | `relay.monthly_usage` | Aggregate monthly runs keyed by user and first UTC day |
| Go | `relay.link_tickets` | Short-lived browser challenge projection with no token material |
| Go | `relay.receipts` | Terminal outcome of a command, including the linked machine ID on approval |

## Install and permissions

Apply the files in order with a migration owner: the portal's `npm run db:migrate` does. `002-relay-contract.sql` creates the relay tables the machine service writes, and `004-machine-service.sql` its private `machine` schema, which holds the hashes of machine tokens and link poll secrets. The Go tests apply the same files through `db.go`. The Worker’s runtime user should have no other grants via memberships, schema ownership or PUBLIC. For example, provision distinct roles and adapt these grants to the deployed database.

```sql
grant usage on schema public,relay to portal_runtime;
grant select,insert,update,delete on "user","session",account,verification,profiles,
  released_handles,mfa_sessions,request_limits,commands,mail_queue,processed_events,waitlist to portal_runtime;
grant select,update on invitations to portal_runtime;
grant select on relay.machines,relay.monthly_usage,relay.link_tickets,relay.receipts to portal_runtime;
grant select on pending_commands,revoked_access,reused_address to portal_runtime;

grant usage on schema public,relay,machine to relay_service;
grant select on account_entitlements,ready_commands,revoked_access to relay_service;
grant select,insert,update,delete on relay.machines,relay.monthly_usage,relay.link_tickets,relay.receipts to relay_service;
grant select,insert,update,delete on machine.link_secrets,machine.tokens,machine.usage to relay_service;
```

The machine service's tests run as a role with exactly these `relay_service` grants.

The Go role owns the relay tables. It has no need for identity emails, auth sessions, billing IDs, OTP ciphertext or portal cookies. Use a separate restricted role for invitation creation. Run the migration CLI with a privileged migration URL only during setup.

## Link and unlink

`cmd/machine-service` implements the Go side below; `internal/checkin` documents its endpoints (`/v1/link`, `/v1/link/poll`, `/v1/checkin`, `/v1/unlink`) and the signed Plan statement a Check-in returns. Until Cloud launches it refuses `assign` and `move` with a failed receipt.

1. agid obtains a challenge through the Go API. Generate independent high-entropy browser and poll secrets. Store only a SHA-256 hex digest of the browser ticket in the projection. Use at least 32 random bytes encoded as base64url. Include machine name, platform, short display code, expiration and an opaque UUID. Give agid the poll secret. Never put it in a URL.
2. agid opens `https://portal.subsrelay.com/device?ticket=...`. The user checks the displayed code against the terminal and approves with a fresh authenticator code when enabled. The portal records an `approve` intent containing the ticket ID. A unique constraint permits only one approval. An unapproved ticket expires. The portal never creates a machine or receives its token.
3. Go consumes `ready_commands`: an approval when agid next polls its ticket, and anything left at an hourly sweep. In a transaction, serialize work per account, re-read entitlement and command eligibility, check expiration and capacity, create the link, consume the ticket and insert one successful receipt including `machine_id`. Return the token directly to agid only when it proves possession of the poll secret. Prevent replay. Record a failed receipt for terminal failures. Retry transient failures without a receipt.
4. Go checks `revoked_access` and `account_entitlements.locked` before serving requests or honoring a device token. A null machine ID means all machines belonging to that account. Apply removals, invalidate tokens, tear down affected routes and write the receipt atomically. A denial must take effect before background cleanup. A replica lag or stale cache must never re-enable a revoked device.
5. Welcome alerts revoke all sessions, lock the account and issue `revoke_all`. A machine-specific alert revokes all sessions, cancels pending changes for that machine and issues `remove`. The link is a 24-hour single-use capability in a fragment. The recovery page immediately exchanges it by POST. Re-enable a locked account only after verifying ownership through a separate support process.

## Cloud assignment and moves

- Read `ready_commands` for work. It excludes canceled requests, and moves or reuses of a freed address whose target was linked less than an hour ago. `pending_commands` is portal-only so the UI can show the requested change. Use command IDs as idempotency keys. Serialize concurrent actions against the same account and recheck cancellation and denials before commit.
- `assign` is for a never-assigned slot and takes effect as soon as Go applies it. A `move` identifies a source and a target owned by the same user, and is also applied at once, but only to a target linked at least an hour (`relay.machines.linked_at`). The portal refuses earlier moves and `ready_commands` hides them; Go must check again inside its transaction. Keep the previous route until the move is applied. Never implement a move as a fresh assignment after unlink, cancellation or plan changes. Go must retain assignment history per address and treat any reuse of an address on a different machine as a move, with the same one-hour rule. The portal and `ready_commands` already apply it to the common case, an `assign` after the account's only address was freed (the `reused_address` view). Return the effective label through `relay.machines.cloud_label`.
- Enforce a single Cloud address on Cloud and at most one per paid person on Business. The first address is the username (`abu-4821`). Further addresses are `<machine>.<username>` (`studio.abu-4821`), as ADR 0005 says; Go picks the machine label and keeps labels unique. On downgrades enforce current entitlements immediately, including one linked machine on Free. Share the configured UTC run allowance with the Go service. The portal does not enforce model calls.
- Go should maintain encrypted tunnels, verify machine ownership and maintain unique labels. The web project never configures DNS or certificates and never receives inference traffic. Publish only the four projections above. Never expose client keys, prompts, model credentials or provider login material.
- The Worker generates link and move alerts from successful receipts. Keep receipts for deduplication while corresponding commands exist. A failed receipt must leave the existing assignment unchanged. Monitor failed receipts and unsent email rows.

## Account and billing invariants

Each full username is unique. Update and deletion triggers reserve a released full handle for six calendar months. The random four-digit suffix is assigned server-side with collision retries. Access on Free is personal and non-commercial. A Cloud invitation grants eligibility only. Live paid entitlements are reconciled from Stripe on a signed webhook. A verified nonprofit can receive a manually approved Business grant by setting `cloud_invited_at`, `plan` and `seats` on an account without a Stripe subscription. Confirm its eligibility through support and record approval in your administrative process.

