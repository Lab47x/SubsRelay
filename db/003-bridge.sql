-- Grant the Go role SELECT on only the views below in the public schema.
create view account_entitlements as
  select user_id, handle, plan, seats, locked_at is not null as locked from profiles;
create view pending_commands as
  select c.* from commands c left join relay.receipts r on r.command_id=c.id
  where r.command_id is null and c.canceled_at is null;
-- A move only goes to a machine linked at least an hour. Go checks this again when it applies one.
create view ready_commands as
  select c.* from pending_commands c join profiles p on p.user_id=c.user_id
  where c.kind in ('remove','revoke_all') or (p.locked_at is null and
    (c.kind='approve' or (p.plan in ('cloud','business') and (c.kind<>'move' or exists(
      select 1 from relay.machines m where m.id=c.machine_id and m.user_id=c.user_id
        and m.linked_at<=now()-interval '1 hour')))));
-- Effective immediately. Go must consult these denials even before draining commands.
create view revoked_access as
  select user_id, machine_id from pending_commands where kind in ('remove','revoke_all');

