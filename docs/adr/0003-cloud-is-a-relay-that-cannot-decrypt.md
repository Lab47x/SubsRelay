# Cloud reaches the Owner's Machine through a relay that cannot decrypt

**Cloud** makes an **Owner**'s **Machine** reachable from anywhere without opening any ports. AgenticID dials out to the **Relay** over port 443 and keeps one multiplexed connection open; the Relay reads only the hostname in each incoming TLS handshake (SNI), finds that Machine's connection, and forwards the raw bytes. AgenticID terminates TLS itself, with a Let's Encrypt certificate whose private key never leaves the Machine, so the Relay stores nothing and cannot read prompts, answers or **Keys**. Keys, **Profiles**, **Limits**, logs and the **Dashboard** all stay on the Machine.

## Considered Options

- **Hosted Instances on the Operator's own machines** (the old ADR 0002: dedicated Hetzner Hosts carrying 25 to 30 Instances each, one Linux account per Owner). Dropped: it needed dedicated servers with nested virtualization, kept every Owner's provider sign-ins on our machines, and left the providers' terms for hosting unclear.
- **A relay that terminates TLS**, with one wildcard certificate or paths such as `/@abu`. Certificates get simpler, but the Relay would see every prompt and Key.
- **A relay container per Owner.** It still sits behind a shared front door that must decrypt to route, and it costs more.
- **frp, ngrok or Cloudflare Tunnel.** They decrypt traffic or put a third party in the path. The relay we need is small (read SNI, copy bytes), so it is built in Go in this repository.

## Consequences

- Each Cloud Machine needs its own certificate. Let's Encrypt allows 50 new certificates per registered domain per week (renewals are exempt), and a rename needs a new certificate too, so Cloud sign-ups and renames beyond about 50 a week wait on a waiting list. Before the paid launch, ask Let's Encrypt to raise the limit for the cloud domain (its rate-limit form takes a few weeks) or put the cloud domain on the Public Suffix List, so each Address counts as its own registered domain.
- Anyone who obtains a certificate for an **Address** can pose as that Machine. Only the machine service may write a Machine's own `_acme-challenge` record. Our DNS server answers each Address with a CAA record that names Let's Encrypt, allows only DNS-01, and binds the Address to its own Machine's ACME account (`accounturi`, RFC 8657), so another account cannot get a certificate for it even with a challenge record. AgenticID watches Certificate Transparency logs for certificates it did not ask for and warns the **Owner**; what else follows (revoking the certificate, pausing the Address) is still to be decided.
- "Cannot decrypt" is about the Relay. The machine service and the DNS server, both run by the **Operator**, can still have a certificate issued for an Address, so they are part of what Cloud's encryption trusts. The CAA binding and the Certificate Transparency watch make that hard to do unnoticed, not impossible.
- Relay traffic enters a separate listener that serves only `/v1/*`; the Dashboard stays on 127.0.0.1.
- When a Machine is offline, the Relay holds a new connection for up to 5 seconds in case it reconnects, then closes it. There is no request queue.
