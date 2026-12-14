package machines

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// command is a row of the portal's ready_commands view.
type command struct {
	ID        string
	UserID    string
	Kind      string
	MachineID *string
	Ticket    *string
}

// ApplyCommands applies every command that is ready, oldest first, and returns how many it applied.
// Each runs in its own transaction under the Account's lock, rechecks that it is still ready and
// ends with a receipt, so two copies of the service never apply a command twice.
func (s *Service) ApplyCommands(ctx context.Context) (int, error) {
	return s.applyReady(ctx, "")
}

// applyBatch is how many ready commands applyReady reads at a time.
const applyBatch = 100

// applyReady applies the ready commands of one Account, or of every Account when userID is empty,
// oldest first, until none is left.
func (s *Service) applyReady(ctx context.Context, userID string) (int, error) {
	applied := 0
	for {
		rows, err := s.DB.Query(ctx, `select id::text, user_id, kind, machine_id::text, ticket::text
			from ready_commands where $1 = '' or user_id = $1 order by created_at limit $2`, userID, applyBatch)
		if err != nil {
			return applied, err
		}
		cmds, err := pgx.CollectRows(rows, pgx.RowToStructByPos[command])
		if err != nil {
			return applied, err
		}
		for _, c := range cmds {
			done, err := s.apply(ctx, c)
			if err != nil {
				return applied, fmt.Errorf("command %s (%s): %w", c.ID, c.Kind, err)
			}
			if done {
				applied++
			}
		}
		// Every command read has a receipt now, or stopped being ready, so the next read moves on.
		if len(cmds) < applyBatch {
			return applied, nil
		}
	}
}

func (s *Service) apply(ctx context.Context, c command) (bool, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if err := lockAccount(ctx, tx, c.UserID); err != nil {
		return false, err
	}
	// Another copy may have applied it, or the Owner canceled it, while this one waited.
	var ready bool
	if err := tx.QueryRow(ctx, `select exists(select 1 from ready_commands where id=$1)`, c.ID).Scan(&ready); err != nil {
		return false, err
	}
	if !ready {
		return false, nil
	}
	var machineID *string
	ok := true
	switch c.Kind {
	case "approve":
		machineID, err = s.approve(ctx, tx, c)
		ok = machineID != nil
	case "remove":
		if c.MachineID == nil {
			return false, errors.New("remove without a machine")
		}
		machineID = c.MachineID
		err = removeMachines(ctx, tx, c.UserID, c.MachineID)
	case "revoke_all":
		err = removeMachines(ctx, tx, c.UserID, nil)
	default:
		// assign and move are Cloud commands. Cloud has not launched, so they fail and leave
		// every Machine as it is.
		s.Log.Warn("refusing a Cloud command before Cloud launches", "command", c.ID, "kind", c.Kind)
		ok = false
	}
	if err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `insert into relay.receipts(command_id, successful, machine_id) values($1,$2,$3)
		on conflict (command_id) do nothing`, c.ID, ok, machineID); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// approve links the Machine that started the ticket, if the link is still valid and the Plan has
// room for it. It returns the new Machine's id, or nil when the link is refused; agid learns why
// from its next poll.
func (s *Service) approve(ctx context.Context, tx pgx.Tx, c command) (*string, error) {
	refuse := func(reason string) (*string, error) {
		if c.Ticket != nil {
			if _, err := tx.Exec(ctx, `update machine.link_secrets set refusal=$2 where ticket_id=$1 and machine_id is null`,
				*c.Ticket, reason); err != nil {
				return nil, err
			}
		}
		return nil, nil
	}
	if c.Ticket == nil {
		return refuse("")
	}
	var name, platform string
	err := tx.QueryRow(ctx, `select name, platform from relay.link_tickets
		where id=$1 and consumed_at is null and expires_at>$2 for update`, *c.Ticket, s.now()).Scan(&name, &platform)
	if errors.Is(err, pgx.ErrNoRows) {
		return refuse("The link expired before it was approved. Run the link command again.")
	}
	if err != nil {
		return nil, err
	}
	e, err := readEntitlement(ctx, tx, c.UserID)
	if errors.Is(err, errNoAccount) {
		return refuse("The account no longer exists.")
	}
	if err != nil {
		return nil, err
	}
	if e.Locked {
		return refuse("The account is locked. Contact support@subsrelay.com.")
	}
	if e.Plan == "free" {
		var linked int
		if err := tx.QueryRow(ctx, `select count(*) from relay.machines where user_id=$1`, c.UserID).Scan(&linked); err != nil {
			return nil, err
		}
		if linked > 0 {
			return refuse("Free includes one machine. Remove the other machine in the portal, or change plans, then link again.")
		}
	}
	var id string
	if err := tx.QueryRow(ctx, `insert into relay.machines(id, user_id, name, platform, online, last_seen, linked_at)
		values (gen_random_uuid(), $1, $2, $3, false, $4, $4) returning id::text`,
		c.UserID, name, platform, s.now()).Scan(&id); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `update relay.link_tickets set consumed_at=$2 where id=$1`, *c.Ticket, s.now()); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `update machine.link_secrets set machine_id=$2 where ticket_id=$1`, *c.Ticket, id); err != nil {
		return nil, err
	}
	return &id, nil
}

// removeMachines unlinks one Machine, or every Machine of the Account when machineID is nil, and
// deletes their tokens so their next Check-in is refused.
func removeMachines(ctx context.Context, tx pgx.Tx, userID string, machineID *string) error {
	if _, err := tx.Exec(ctx, `delete from machine.tokens where user_id=$1 and ($2::uuid is null or machine_id=$2)`,
		userID, machineID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `delete from relay.machines where user_id=$1 and ($2::uuid is null or id=$2)`, userID, machineID)
	return err
}
