package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/service"
	"github.com/lab47x/agenticid/internal/setup"
	"github.com/lab47x/agenticid/internal/update"
)

// updateCmd is `agid update`: install the newest release over this program,
// then restart the background SubsRelay so it runs the new one.
func updateCmd(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("update", flag.ExitOnError)
	want := fs.String("version", "", "install this release, such as v1.0.1, instead of the newest")
	fs.Parse(args)
	client := &http.Client{Timeout: 5 * time.Minute}
	base := update.Base()
	tag := strings.TrimSpace(*want)
	if tag == "" {
		latest, err := update.Latest(ctx, client, base)
		if err != nil {
			return err
		}
		if !update.Newer(latest, version) && version != "dev" {
			fmt.Printf("SubsRelay %s is the newest release.\n", version)
			return nil
		}
		tag = latest
	} else if !strings.HasPrefix(tag, "v") {
		tag = "v" + tag
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	fmt.Printf("Updating SubsRelay %s to %s…\n", version, strings.TrimPrefix(tag, "v"))
	if err := update.Install(ctx, client, base, tag, runtime.GOOS, runtime.GOARCH, exe); err != nil {
		return err
	}
	fmt.Printf("✓ Installed SubsRelay %s at %s\n", strings.TrimPrefix(tag, "v"), exe)
	return restartRunning(ctx)
}

// restartRunning restarts the background SubsRelay, if one is running, so it
// runs the program now on disk.
func restartRunning(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil || !setup.Running(ctx, cfg) {
		return nil // not set up, or not running: it starts on the new program next time
	}
	restarted, err := service.Restart()
	if err != nil {
		return fmt.Errorf("couldn't restart SubsRelay: %w. Restart it with `agid service restart`", err)
	}
	if !restarted {
		fmt.Println("SubsRelay is running in a terminal: stop it there and run `agid serve` again to use the new version.")
		return nil
	}
	if !setup.WaitReady(ctx, cfg, 30*time.Second) {
		return fmt.Errorf("SubsRelay hasn't answered at %s since the restart; see `agid service status`", setup.BaseURL(cfg))
	}
	fmt.Println("✓ Restarted SubsRelay in the background with the new version.")
	return nil
}
