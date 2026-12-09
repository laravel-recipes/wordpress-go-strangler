package commands

import (
	"context"
	"os"
	"os/exec"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/schedule"
)

var All = []laravel.Command{&WP{}}

// Schedule is the site's whole schedule. wp-config.php sets DISABLE_WP_CRON,
// so page loads no longer fire wp-cron; this runs WordPress's due events
// every minute instead, until each one moves to Go.
func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Command("wp cron event run --due-now").EveryMinute().WithoutOverlapping().Name("wp-cron")
}

// WP runs a WP-CLI command with the embedded PHP, as in `app wp plugin list`.
// main.go hands `app wp …` to PHP before Laravel for Go starts; this command
// exists so the scheduler can schedule WP-CLI commands (each runs in a child
// process of the app) and so `app list` shows it.
type WP struct{}

func (*WP) Name() string        { return "wp" }
func (*WP) Description() string { return "Run a WP-CLI command against the WordPress site" }

func (*WP) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "COMMAND", Description: "The WP-CLI command and its arguments", Many: true}}
}

func (*WP) Run(ctx context.Context, c *console.Console) error {
	program, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, program, append([]string{"wp"}, c.Args...)...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return &console.ExitError{Code: exit.ExitCode()}
		}
		return err
	}
	return nil
}
