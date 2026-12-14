// Command machine-service is the Operator's machine service: agid links to an Account and checks
// in through it, and it applies the link and removal commands the portal records.
//
// Usage:
//
//	machine-service            serve (the default)
//	machine-service keygen     print a new signing key and its public key
//
// Settings come from the environment:
//
//	DATABASE_URL      Postgres, as the machine service's own role (required)
//	SIGNING_KEY       base64 Ed25519 seed from keygen (required)
//	FREE_RUNS         the Free Run allowance a month; the portal's FREE_RUNS must match (required)
//	PORTAL_ORIGIN     default https://portal.subsrelay.com
//	LISTEN            default :8080
//	CLIENT_IP_HEADER  the header a trusted proxy puts the caller's address in, such as CF-Connecting-IP
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lab47x/agenticid/internal/checkin"
	"github.com/lab47x/agenticid/internal/machines"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "keygen" {
		keygen()
		return
	}
	if len(os.Args) > 1 && os.Args[1] != "serve" {
		fmt.Fprintln(os.Stderr, "usage: machine-service [serve|keygen]")
		os.Exit(2)
	}
	if err := serve(); err != nil {
		slog.Error("machine service stopped", "err", err)
		os.Exit(1)
	}
}

func keygen() {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	fmt.Println("SIGNING_KEY=" + base64.StdEncoding.EncodeToString(priv.Seed()))
	fmt.Println("# Public key for agid (key id " + checkin.KeyID(pub) + "):")
	fmt.Println("PUBLIC_KEY=" + base64.StdEncoding.EncodeToString(pub))
}

func serve() error {
	env := func(name, fallback string) string {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v
		}
		return fallback
	}
	dbURL := env("DATABASE_URL", "")
	if dbURL == "" {
		return errors.New("set DATABASE_URL")
	}
	seed, err := base64.StdEncoding.DecodeString(env("SIGNING_KEY", ""))
	if err != nil || len(seed) != ed25519.SeedSize {
		return errors.New("set SIGNING_KEY to the base64 seed that `machine-service keygen` prints")
	}
	freeRuns, err := strconv.ParseInt(env("FREE_RUNS", ""), 10, 64)
	if err != nil || freeRuns < 1 {
		return errors.New("set FREE_RUNS to the Free Run allowance a month, the same number as the portal's")
	}
	portal := strings.TrimRight(env("PORTAL_ORIGIN", "https://portal.subsrelay.com"), "/")
	if !strings.HasPrefix(portal, "https://") && !strings.HasPrefix(portal, "http://localhost") &&
		!strings.HasPrefix(portal, "http://127.0.0.1") {
		return errors.New("PORTAL_ORIGIN must be an https:// address")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("database: %w", err)
	}
	key := ed25519.NewKeyFromSeed(seed)
	svc := machines.New(pool, key, portal, freeRuns)
	svc.ClientIPHeader = env("CLIENT_IP_HEADER", "")
	go svc.Run(ctx, machines.SweepEvery)

	srv := &http.Server{
		Addr:              env("LISTEN", ":8080"),
		Handler:           svc.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	slog.Info("machine service listening", "addr", srv.Addr, "portal", portal,
		"key", checkin.KeyID(key.Public().(ed25519.PublicKey)))
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
