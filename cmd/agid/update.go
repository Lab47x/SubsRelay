package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/server"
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
	exe, err := program()
	if err != nil {
		return err
	}
	fmt.Printf("Updating SubsRelay %s to %s…\n", version, strings.TrimPrefix(tag, "v"))
	if err := update.Install(ctx, client, base, tag, runtime.GOOS, runtime.GOARCH, exe); err != nil {
		return err
	}
	fmt.Printf("✓ Installed SubsRelay %s at %s\n", strings.TrimPrefix(tag, "v"), exe)
	return restartRunning(ctx)
}

// program is this program's file, which an update replaces.
func program() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// What the dashboard's Update now uses: the newest release, installing it,
// and having the background service start SubsRelay again. Tests replace them.
var (
	latestRelease  = update.Latest
	installRelease = update.Install
	restartSelf    = service.RestartSelf
)

// dashboardUpdate is the dashboard's Update now for `agid serve`: it installs
// the newest release over this program and has the background service start
// SubsRelay again on it once stop has stopped this one. It is nil where
// SubsRelay can't update itself: in Docker, where the image is updated, and
// in a development build.
func dashboardUpdate(cfg *config.Config, background bool, stop func()) func(context.Context) (server.Updated, error) {
	if serviceInstaller() == nil || !update.Release(version) {
		return nil
	}
	return func(ctx context.Context) (server.Updated, error) { return updateNow(ctx, cfg, background, stop) }
}

// updateNow is dashboardUpdate's work.
func updateNow(ctx context.Context, cfg *config.Config, background bool, stop func()) (server.Updated, error) {
	client := &http.Client{Timeout: 5 * time.Minute}
	base := update.Base()
	tag, err := latestRelease(ctx, client, base)
	if err != nil {
		return server.Updated{}, err
	}
	// What the dashboard, the menu and doctor show from now on.
	_ = update.SaveCheck(config.Home(), update.Check{Latest: tag, Checked: time.Now().UTC()})
	if !update.Newer(tag, version) {
		return server.Updated{}, fmt.Errorf("SubsRelay %s is the newest release", version)
	}
	exe, err := program()
	if err != nil {
		return server.Updated{}, err
	}
	v := strings.TrimPrefix(tag, "v")
	if err := installRelease(ctx, client, base, tag, runtime.GOOS, runtime.GOARCH, exe); err != nil {
		return server.Updated{}, err
	}
	// Where the new SubsRelay will answer, as host:port.
	u, err := url.Parse(cfg.BaseURL())
	if err != nil {
		return server.Updated{}, err
	}
	restarting, err := restartSelf(background, u.Host)
	if err != nil {
		return server.Updated{}, fmt.Errorf("SubsRelay %s is installed, but couldn't restart on it: %w. Run `agid service restart`", v, err)
	}
	if !restarting {
		return server.Updated{Version: v}, nil
	}
	return server.Updated{Version: v, Restart: stop}, nil
}

// restartRunning restarts the background SubsRelay, if one is running, so it
// runs the program now on disk.
func restartRunning(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil || !setup.Running(ctx, cfg) {
		return nil // not set up, or not running: it starts on the new program next time
	}
	restarted, err := restartAndWait(ctx, cfg)
	if err != nil {
		return err
	}
	if !restarted {
		fmt.Println("SubsRelay is running in a terminal: stop it there and run `agid serve` again to use the new version.")
		return nil
	}
	fmt.Println("✓ Restarted SubsRelay in the background with the new version.")
	return nil
}

// How long a restart waits for the new SubsRelay to answer; and the
// service restart it uses. Tests replace both.
var (
	restartWait    = 30 * time.Second
	serviceRestart = service.Restart
)

// restartAndWait restarts the background SubsRelay and waits until the new
// one answers, not the one it replaces, which can still answer for a few
// seconds. It reports false, and does nothing, when there is no background
// service.
func restartAndWait(ctx context.Context, cfg *config.Config) (bool, error) {
	old, up := setup.Instance(ctx, cfg)
	restarted, err := serviceRestart()
	if err != nil {
		return restarted, fmt.Errorf("couldn't restart SubsRelay: %w. Restart it with `agid service restart`", err)
	}
	if !restarted {
		return false, nil
	}
	if setup.WaitRestarted(ctx, cfg, old, up, restartWait) {
		return true, nil
	}
	// Nothing new answers. If nothing answers at all, the start may have
	// been asked for while the old one was still stopping and been dropped
	// (Windows runs one copy of the task at a time): ask once more.
	if !setup.Running(ctx, cfg) {
		if _, err := serviceRestart(); err == nil && setup.WaitRestarted(ctx, cfg, old, false, restartWait) {
			return true, nil
		}
	}
	return true, fmt.Errorf("SubsRelay hasn't answered at %s since the restart; see `agid service status`", setup.BaseURL(cfg))
}

// newerRelease is the newer SubsRelay release than this one, as a version
// such as "1.0.1", or "" when there is none or this is a development build.
// It asks subsrelay.com only when the last check is a day old, and waits at
// most wait for the answer.
func newerRelease(ctx context.Context, wait time.Duration) string {
	if !update.Release(version) {
		return ""
	}
	c := update.LoadCheck(config.Home())
	if c.Due(time.Now()) {
		ctx, cancel := context.WithTimeout(ctx, wait)
		defer cancel()
		c, _ = update.Refresh(ctx, http.DefaultClient, update.Base(), config.Home())
	}
	return c.Available(version)
}

// updateCommand is what updates SubsRelay here, for the dashboard's notice.
func updateCommand() string {
	if serviceInstaller() == nil { // in Docker
		return "docker compose pull && docker compose up -d"
	}
	return "agid update"
}

// watchForUpdates looks for a newer SubsRelay release once a day: a minute
// after the server starts if the last look is a day old, then whenever it is
// again. It saves what it finds for the dashboard, the menu and `agid
// doctor`, and logs a newer one. It never installs one.
func watchForUpdates(ctx context.Context, log *slog.Logger) {
	if !update.Release(version) {
		return
	}
	client := &http.Client{Timeout: time.Minute}
	wait := time.Minute
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		c := update.LoadCheck(config.Home())
		if c.Due(time.Now()) {
			var err error
			if c, err = update.Refresh(ctx, client, update.Base(), config.Home()); err != nil {
				log.Warn("could not check for a newer SubsRelay; will try again tomorrow", "err", err)
			}
		}
		if v := c.Available(version); v != "" {
			log.Info("a newer SubsRelay is out: run `"+updateCommand()+"`", "version", v, "running", version)
		}
		// Ask again once this check is a day old (the menu or doctor may have asked since).
		wait = max(time.Until(c.Checked.Add(update.CheckEvery)), time.Minute)
	}
}
