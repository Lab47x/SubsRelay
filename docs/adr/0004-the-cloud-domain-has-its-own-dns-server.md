# The cloud domain is served by our own DNS server

Every **Address** needs a DNS-01 challenge record each time its certificate is issued or renewed. With a plain wildcard record at an ordinary DNS host, a TXT record at `_acme-challenge.abu-4821` turns `abu-4821` into an empty non-terminal that the wildcard no longer covers (RFC 4592), so the Address stops resolving while the challenge record exists. So the cloud domain gets its own small authoritative DNS server, run in two copies on different machines, which answers every Address by rule and serves challenge records from memory. The website, **Portal** and email live on a second, ordinary domain on Cloudflare DNS.

## Considered Options

- **A wildcard record at Cloudflare or another DNS host.** Breaks every Address during its own challenges, as above.
- **One record per Address through a DNS host's API.** Works, but every sign-up, rename and challenge writes to a third party, and the zone grows to one record per Owner.

## The domain

The cloud domain is `subsrelay.app` (chosen 2026-12-14), beside `subsrelay.com` for the website, **Portal** and email. Cloudflare Registrar keeps its domains on Cloudflare's nameservers, so if `subsrelay.app` stays registered there, our DNS servers can only take a delegated subdomain, such as `on.subsrelay.app`, and every **Address** gets one label longer. Settle this before Cloud opens ([go-live runbook](../go-live.md#before-cloud-opens-the-cloud-domain)).
