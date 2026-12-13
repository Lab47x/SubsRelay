package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/huh"

	"github.com/lab47x/agenticid/internal/account"
	"github.com/lab47x/agenticid/internal/checkin"
	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/setup"
)

func openAccount() (*account.Account, error) {
	return account.Open(config.Path("account"), version)
}

// linkCmd links this Machine to the Owner's SubsRelay Account through the
// browser: agid shows a code, the Owner signs in to the portal and approves
// the same code there.
func linkCmd(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("link", flag.ExitOnError)
	host, _ := os.Hostname()
	name := fs.String("name", host, "the name this machine has in your account")
	service := fs.String("service", account.DefaultService(), "the SubsRelay machine service")
	fs.Parse(args)
	acct, err := openAccount()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(config.Home(), 0o700); err != nil {
		return err
	}
	s, err := acct.Link(ctx, *service, strings.TrimSpace(*name), func(l checkin.Link) {
		fmt.Println("To link this machine to your SubsRelay account, open")
		fmt.Println()
		fmt.Println("  " + l.URL)
		fmt.Println()
		fmt.Println("sign in or sign up (Free is fine), and check that the portal shows this code:")
		fmt.Println()
		fmt.Println("  " + l.Code)
		fmt.Println()
		if setup.OpenBrowser(l.URL) {
			fmt.Println("Opened it in your browser.")
		}
		fmt.Printf("Waiting for you to approve it (until %s)…\n", l.Expires.Local().Format("15:04"))
	})
	if errors.Is(err, account.ErrLinked) {
		fmt.Println(accountSummary(acct.Status()))
		return err
	}
	if err != nil {
		return err
	}
	fmt.Println("✓ Linked.", accountSummary(s))
	fmt.Println("A running server picks this up within a minute; no restart is needed.")
	return nil
}

// offerLink ends setup: a build that needs an Account and a Machine not
// linked yet offers to link it now, or says how.
func offerLink(ctx context.Context, interactive bool) error {
	acct, err := openAccount()
	if err != nil || !acct.Enforced() || acct.Status().Linked {
		return err
	}
	fmt.Println()
	if !interactive {
		fmt.Println("Next: run `agid link` to link this machine to your SubsRelay account. Requests are refused until then.")
		return nil
	}
	now := true
	if err := huh.NewConfirm().Title("Link this machine to your SubsRelay account now?").
		Description("SubsRelay needs a free account. Requests are refused until the machine is linked.").
		Value(&now).Run(); err != nil {
		return err
	}
	if !now {
		fmt.Println("Run `agid link` when you're ready.")
		return nil
	}
	return linkCmd(ctx, nil)
}

func unlinkCmd(ctx context.Context) error {
	acct, err := openAccount()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	told, err := acct.Unlink(ctx)
	if err != nil {
		return err
	}
	if !told {
		fmt.Println("Unlinked here, but SubsRelay could not be reached: remove this machine in the portal too.")
		return nil
	}
	fmt.Println("✓ This machine is no longer linked to your SubsRelay account.")
	if acct.Enforced() {
		fmt.Println("Requests are refused until you run `agid link` again.")
	}
	return nil
}

var planNames = map[string]string{checkin.Free: "Free", checkin.Local: "Unlimited Local",
	checkin.Cloud: "Cloud", checkin.Business: "Business"}

// accountSummary is one line: the Account, the Plan and what is left of it.
func accountSummary(s account.Status) string {
	if !s.Linked {
		return "Not linked to a SubsRelay account."
	}
	plan := planNames[s.Plan]
	if plan == "" {
		plan = "no plan yet"
	}
	line := fmt.Sprintf("Account %s, plan %s", s.Account, plan)
	if s.Account == "" {
		line = "Plan: " + plan
	}
	if s.Plan == checkin.Free {
		line += fmt.Sprintf(": %d of %d runs left this month", s.RunsLeft, s.Allowance)
	}
	return line + "."
}

// accountDoctor is the account part of `agid doctor`.
func accountDoctor(ok, bad string) {
	acct, err := openAccount()
	if err != nil {
		fmt.Printf("  %s %-12s %s\n", bad, "Account", err.Error())
		return
	}
	s := acct.Status()
	switch {
	case !s.Enforced && !s.Linked:
		fmt.Printf("  %s %-12s %s\n", ok, "Account", "not needed by this build")
		return
	case s.Problem != "":
		fmt.Printf("  %s %-12s %s\n", bad, "Account", s.Problem)
	default:
		fmt.Printf("  %s %-12s %s\n", ok, "Account", accountSummary(s))
	}
	if s.Linked {
		if s.Name != "" {
			fmt.Printf("      this machine is %q\n", s.Name)
		}
		if !s.CheckedIn.IsZero() {
			fmt.Println("      last check-in " + s.CheckedIn.Local().Format("2 Jan 15:04"))
		}
		if s.CheckinError != "" {
			fmt.Println("      last check-in failed: " + s.CheckinError)
		}
	}
	if s.Warning != "" {
		fmt.Println("      " + s.Warning)
	}
}
