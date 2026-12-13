# Addresses are a chosen name plus four random digits

An **Address** is `<name>-<4 random digits>.<cloud domain>`, such as `abu-4821.yourbrand.app`. The digits let every **Owner** use the name they want without a race for short names, make lookalike squatting harder, and keep each Address a single DNS label under the cloud domain. Names are 3 to 16 characters of `[a-z0-9-]` with official and brand words blocked; a rename gives new digits, and a released name and digit pair stays locked for 6 months so nobody inherits another Owner's clients.

## Considered Options

- **Plain unique names** (`abu.yourbrand.app`): first come, first served, which invites squatting and lookalikes.
- **`@name` paths on one hostname**: the **Relay** would have to decrypt to read the path (see ADR 0003).

## Consequences

- Several **Machines** per **Account** (one per person on Business) use `<machine>.<user>.<cloud domain>`, such as `studio.abu-4821`, each Machine with its own-key certificate for the same names.
- Because those certificates share one exact set of names, Let's Encrypt counts a new Machine's first certificate as a renewal, so it does not use up the 50 new certificates a week for the cloud domain. The same rules allow only 5 certificates a week for one exact set of names across all accounts, so an Account can bring at most 5 new Cloud Machines online a week; renewals through ARI are exempt from both limits ([rate limits](https://letsencrypt.org/docs/rate-limits/), checked 2026-12-13).
