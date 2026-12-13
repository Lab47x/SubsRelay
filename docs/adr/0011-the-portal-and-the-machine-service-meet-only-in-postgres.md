# The Portal and the machine service meet only in Postgres

The **Portal** (TypeScript on Cloudflare Workers) and the machine service (Go, beside the **Relay**) never call each other. The Portal records what an **Owner** asked for as commands (approve a link, remove a **Machine**, assign or move an **Address**, revoke everything) next to its own tables for **Accounts** and **Plans**. The machine service reads the commands that are ready, applies them, and writes a receipt plus its own summaries of Machines, link tickets and monthly **Run** counts, which the Portal only reads. Each side has a database role that can write only its own tables, so the Portal never holds a Machine token and the machine service never holds a password, an email address or a billing id. The schema and grants live in `db/`.

## Considered Options

- **An HTTP API between them.** It adds an authenticated endpoint on each side, retries, and a second copy of the same rules, while ADR 0010 already gives both sides one database.
- **A message queue.** One more service to run for a few commands a minute.

## Consequences

- The machine service polls `ready_commands`, or listens on a direct, unpooled connection, so a link or a move lands within that interval rather than at the instant the Owner clicks.
- Denials come first: before it honours a Machine token or applies any other command, the machine service checks `revoked_access`, which takes effect the moment the Portal records a removal.
- Safety rules are checked twice, by the Portal when it records a command and by the machine service when it applies it. An Address moves only to a Machine linked at least an hour, and moves at once when it does; reusing an Address on a different Machine counts as a move; the first assignment of a never-used Address has no wait.
- A schema change touches both sides, so it lands in one pull request with tests for both.
