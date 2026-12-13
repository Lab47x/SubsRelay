# One repository: Go for what machines talk to, TypeScript for what people click

AgenticID, the **Relay**, the DNS server and the machine service are written in Go under `cmd/`; the website and **Portal** are written in TypeScript under `portal/`, because they must look modern and polished. The Go machine service handles everything a **Machine** talks to (linking, **Check-ins**, signed **Plans**, certificate records, **Address** ownership), and the TypeScript side handles everything a person clicks (sign-up, multi-factor sign-in, Stripe, the waiting list, emails). Both use one Postgres database: TypeScript writes **Accounts** and Plans, and Go owns Machine records. Everything stays in one repository so the protocol between AgenticID, the Relay and the machine service changes in one pull request; it splits only if AgenticID itself becomes public.

## Considered Options

- **Go for everything, with server-rendered pages.** One language, but much harder to build the polished website and Portal the product needs.
- **Separate repositories** for AgenticID, the Relay and the Portal. Tighter access control, but every protocol change needs releases coordinated across repositories.
