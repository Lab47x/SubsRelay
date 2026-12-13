-- The machine service's private records. Only its own role reads or writes this schema: it holds the
-- hashes of machine tokens and link poll secrets, which the portal never sees. Apply after 002, or
-- after the machine service has supplied its own relay projections.
create schema if not exists machine;
-- One per link ticket. agid proves it started the link with the poll secret, and collects its
-- machine token once the portal approves the link.
create table if not exists machine.link_secrets (
  ticket_id uuid primary key references relay.link_tickets(id) on delete cascade,
  poll_hash text not null,
  machine_id uuid,
  refusal text,
  delivered_at timestamptz,
  check (machine_id is null or refusal is null)
);
-- One token per linked machine. Removing the machine deletes its tokens.
create table if not exists machine.tokens (
  token_hash text primary key,
  machine_id uuid not null,
  user_id text not null,
  created_at timestamptz not null default now()
);
create index if not exists tokens_machine on machine.tokens(machine_id);
-- Runs each machine reported for a calendar month (UTC). relay.monthly_usage is their sum per account.
create table if not exists machine.usage (
  machine_id uuid not null,
  user_id text not null,
  month_start date not null,
  runs bigint not null check (runs >= 0),
  primary key (machine_id, month_start)
);
create index if not exists usage_account on machine.usage(user_id, month_start);
