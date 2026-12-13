-- Apply as the migration owner. The runtime role must not own the relay schema.
create table "user" (
  id text primary key, name text not null, email text not null unique, "emailVerified" boolean not null default false,
  image text, "createdAt" timestamptz not null default now(), "updatedAt" timestamptz not null default now()
);
create table "session" (
  id text primary key, "userId" text not null references "user" on delete cascade,
  token text unique not null, "expiresAt" timestamptz not null, "ipAddress" text, "userAgent" text,
  "createdAt" timestamptz not null default now(), "updatedAt" timestamptz not null default now()
);
create index auth_session_owner on "session" ("userId");
create table account (
  id text primary key, "userId" text not null references "user" on delete cascade,
  "accountId" text not null, "providerId" text not null, "accessToken" text, "refreshToken" text,
  "idToken" text, "accessTokenExpiresAt" timestamptz, "refreshTokenExpiresAt" timestamptz,
  scope text, password text, "createdAt" timestamptz not null default now(), "updatedAt" timestamptz not null default now(),
  unique("providerId","accountId")
);
create index account_user on account ("userId");
create table verification (
  id text primary key, identifier text not null, value text not null, "expiresAt" timestamptz not null,
  "createdAt" timestamptz not null default now(), "updatedAt" timestamptz not null default now()
);
create index verification_identifier on verification (identifier);

create type plan_id as enum ('free','local','cloud','business');
create table profiles (
  user_id text primary key references "user" on delete cascade,
  handle text unique not null check (handle ~ '^[a-z0-9][a-z0-9-]{2,15}-[0-9]{4}$'
    and replace(handle,'-','') !~ '(admin|support|security|subsrelay)'),
  plan plan_id not null default 'free', seats integer default 1 not null check(seats between 1 and 500),
  cloud_invited_at timestamptz, locked_at timestamptz,
  stripe_customer text unique, stripe_subscription text unique, stripe_status text,
  mfa_cipher text, mfa_pending text, pending_until timestamptz, last_counter bigint,
  created_at timestamptz not null default now(),
  check (plan='business' or seats=1)
);
create table released_handles (handle text primary key, locked_until timestamptz not null);
create function enforce_handle() returns trigger language plpgsql as $$
begin
  if tg_op <> 'INSERT' then
    if tg_op='UPDATE' and old.handle=new.handle then return new; end if;
    perform pg_advisory_xact_lock(hashtext(old.handle));
    insert into released_handles values(old.handle, now()+interval '6 months')
      on conflict(handle) do update set locked_until=excluded.locked_until;
  end if;
  if tg_op='DELETE' then return old; end if;
  perform pg_advisory_xact_lock(hashtext(new.handle));
  if exists(select 1 from released_handles where handle=new.handle and locked_until>now()) then
    raise exception 'Handle temporarily reserved' using errcode='23505';
  end if;
  return new;
end $$;
create trigger protect_handle before insert or update of handle or delete on profiles
  for each row execute function enforce_handle();
create table mfa_sessions (
  session_id text primary key references "session"(id) on delete cascade,
  user_id text not null references profiles on delete cascade,
  verified_at timestamptz not null default now()
);
create table waitlist (email text primary key, joined_at timestamptz not null default now());
create table invitations (
  code_hash text primary key, email text, expires_at timestamptz not null, redeemed_at timestamptz,
  redeemed_by text references profiles on delete set null
);
create table request_limits (bucket text primary key, hits int not null, expires_at timestamptz not null);
create table processed_events (id text primary key, processed_at timestamptz default now() not null);

-- User intent only. No machine credentials, prompts, keys or model identities.
create table commands (
  id uuid primary key default gen_random_uuid(), user_id text not null references profiles on delete cascade,
  kind text not null check(kind in ('approve','remove','assign','move','revoke_all')),
  machine_id uuid, source_id uuid, ticket uuid unique, created_at timestamptz not null default now(),
  not_before timestamptz not null default now(), canceled_at timestamptz,
  check ((kind='approve')=(ticket is not null)),
  check ((kind in ('remove','assign','move'))=(machine_id is not null)),
  check ((kind='move')=(source_id is not null)),
  check (kind<>'move' or (machine_id<>source_id and not_before>=created_at+interval '1 hour'))
);
create index commands_user on commands (user_id,kind,created_at);
create index commands_ready on commands (not_before) where canceled_at is null;
create table mail_queue (
  id uuid primary key default gen_random_uuid(), event_key text unique not null,
  user_id text not null references profiles on delete cascade,
  kind text not null check(kind in ('welcome','linked','moving','moved')),
  machine_id uuid, machine_name text, token_hash text unique, expires_at timestamptz,
  next_attempt timestamptz not null default now(), sent_at timestamptz, consumed_at timestamptz,
  check ((kind='welcome')=(machine_id is null))
);
create index unsent_mail on mail_queue(next_attempt) where sent_at is null;

