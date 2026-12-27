package cli

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func RunSaveRoles(args []string) error {
	return runRoles(args, false)
}

func RunRestoreRoles(args []string) error {
	return runRoles(args, true)
}

func runRoles(args []string, restore bool) error {
	if len(args) != 1 {
		return errors.New("expected one tmux-resurrect snapshot path")
	}
	server, err := workspace.ParseServerContext(os.Getenv("TMUX"))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return workspace.ResurrectRoles(ctx, server, args[0], restore)
}
