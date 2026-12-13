# Addresses are a chosen name plus four random digits

An **Address** is `<name>-<4 random digits>.<cloud domain>`, such as `abu-4821.yourbrand.app`. The digits let every **Owner** use the name they want without a race for short names, make lookalike squatting harder, and keep each Address a single DNS label under the cloud domain. Names are 3 to 16 characters of `[a-z0-9-]` with official and brand words blocked; a rename gives new digits, and a released name and digit pair stays locked for 6 months so nobody inherits another Owner's clients.

## Considered Options

- **Plain unique names** (`abu.yourbrand.app`): first come, first served, which invites squatting and lookalikes.
- **`@name` paths on one hostname**: the **Relay** would have to decrypt to read the path (see ADR 0003).

## Consequences

- Several **Machines** per **Account**, when they come, will use `<machine>.<user>.<cloud domain>`, each Machine with its own-key certificate for the same names.
