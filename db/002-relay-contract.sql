-- Proposed contract. The Go service owns these projections and may implement
-- them as views. Use these empty tables only on a fresh local/integration DB.
create schema if not exists relay;
create table if not exists relay.machines (
  id uuid primary key, user_id text not null, name text not null, platform text not null,
  online boolean not null, last_seen timestamptz not null, linked_at timestamptz not null,
  -- The first Address is the username (abu-4821); further ones are <machine>.<username>.
  cloud_label text unique,
  check (cloud_label ~ '^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)?[a-z0-9][a-z0-9-]{0,61}[a-z0-9]$')
);
create index if not exists machines_user on relay.machines(user_id);
create table if not exists relay.monthly_usage (
  user_id text not null, month_start date not null, runs bigint not null check(runs>=0), primary key(user_id,month_start)
);
create table if not exists relay.link_tickets (
  id uuid primary key, ticket_hash text unique not null, display_code text not null,
  name text not null, platform text not null, expires_at timestamptz not null, consumed_at timestamptz
);
create table if not exists relay.receipts (
  command_id uuid primary key, successful boolean not null, machine_id uuid, finished_at timestamptz not null default now()
);

