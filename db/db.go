// Package db carries the shared Postgres migration series (the SQL files beside it) inside Go
// binaries, so the machine service's tests build the same schema the portal's migration applies.
package db

import (
	"context"
	"embed"
	"fmt"
)

// Files holds the migrations, named NNN-name.sql.
//
//go:embed *.sql
var Files embed.FS

// Order is the order the migrations apply in: the relay projections (002) before the bridge views
// (003) that read them, and the machine service's private schema (004) last.
var Order = []string{"001-portal.sql", "002-relay-contract.sql", "003-bridge.sql", "004-machine-service.sql"}

// Execer runs a script of several statements, such as pgx's Conn.Exec with no arguments.
type Execer interface {
	Exec(ctx context.Context, sql string) error
}

// Apply runs each named migration in order.
func Apply(ctx context.Context, db Execer, names ...string) error {
	for _, name := range names {
		script, err := Files.ReadFile(name)
		if err != nil {
			return err
		}
		if err := db.Exec(ctx, string(script)); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}
