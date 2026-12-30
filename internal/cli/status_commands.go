package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/displaytime"
	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func statusContext(command string, args []string) (workspace.Store, workspace.ServerContext, string, error) {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := ValidateFlagDuplicates(fs, args); err != nil {
		return workspace.Store{}, workspace.ServerContext{}, "", err
	}
	if err := fs.Parse(args); err != nil {
		return workspace.Store{}, workspace.ServerContext{}, "", err
	}
	if fs.NArg() != 0 {
		return workspace.Store{}, workspace.ServerContext{}, "", errors.New(command + " takes no positional arguments")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return workspace.Store{}, workspace.ServerContext{}, "", err
	}
	root, err := workspace.DefaultStateRoot(home, os.Getenv("XDG_STATE_HOME"))
	if err != nil {
		return workspace.Store{}, workspace.ServerContext{}, "", err
	}
	server, err := workspace.ParseServerContext(os.Getenv("TMUX"))
	return workspace.Store{StateRoot: root, Home: home}, server, home, err
}

func RunWorkspaceGetStatus(args []string) error {
	store, server, _, err := statusContext("get-status", args)
	var raw []byte
	if err == nil {
		raw, _, err = store.ReadServerStatus(server)
	}
	if err != nil {
		if writeErr := json.NewEncoder(os.Stdout).Encode(map[string]any{"status": "unavailable", "reason": err.Error()}); writeErr != nil {
			return writeErr
		}
		return err
	}
	_, err = os.Stdout.Write(raw)
	return err
}

func RunWorkspaceGetStatusOneline(args []string) error {
	return renderSavedStatus(args, false)
}

func RunWorkspaceGetStatusGraph(args []string) error {
	return renderSavedStatus(args, true)
}

func renderSavedStatus(args []string, graph bool) error {
	refresh := len(args) == 1 && args[0] == "--refresh"
	if len(args) > 0 && !refresh {
		return errors.New("expected [--refresh] [--oneline | --graph]")
	}
	store, server, home, err := statusContext("get-status", nil)
	var refreshErr error
	if err == nil && refresh {
		result, e := (workspace.Mail{Store: store}).RefreshServerStatus(context.Background(), server, home, workspace.RefreshOptions{})
		refreshErr = e
		if e == nil && result.Status == "skipped_busy" {
			fmt.Fprintln(os.Stderr, "refresh busy; reading saved snapshot", result.Reason)
		}
	}
	var snapshot workspace.ServerStatus
	if err == nil {
		_, snapshot, err = store.ReadServerStatus(server)
	}
	if err != nil {
		if !graph {
			_, _ = fmt.Fprintln(os.Stdout, "?")
		}
		return errors.Join(refreshErr, err)
	}
	now := time.Now().UTC()
	if graph {
		return errors.Join(refreshErr, writeStatusGraph(os.Stdout, snapshot, now))
	}
	return errors.Join(refreshErr, writeStatusOneline(os.Stdout, os.Stderr, snapshot, now))
}

func writeStatusOneline(out, diagnosticsOut io.Writer, snapshot workspace.ServerStatus, now time.Time) error {
	// Session IDs are native, never ordinal positions or digits from names.
	var output []string
	for _, session := range snapshot.Sessions {
		number, _ := strconv.Atoi(strings.TrimPrefix(session.ID, "$"))
		rows := []workspace.OperatorNode{}
		for _, window := range session.Windows {
			for _, pane := range window.Panes {
				if pane.Status != nil {
					rows = append(rows, workspace.OperatorNode{Session: number, Window: window.Index, Top: pane.Top, Left: pane.Left, Pane: pane.ID, Status: *pane.Status})
				}
			}
		}
		line, diagnostics := renderStatusOneline(rows, now)
		if line == "" {
			line = fmt.Sprintf("[%d]", number)
		}
		output = append(output, line)
		for _, reason := range diagnostics {
			_, _ = fmt.Fprintln(diagnosticsOut, reason)
		}
	}
	if len(output) == 0 {
		_, _ = fmt.Fprintln(out, "?")
		return errors.New("saved server has no sessions")
	}
	_, err := fmt.Fprintln(out, strings.Join(output, " "))
	if !snapshot.Coverage.Complete {
		_, _ = fmt.Fprintln(diagnosticsOut, "saved status has partial coverage: "+snapshot.Coverage.Reason)
	}
	return err
}

func RunWorkspaceRefreshStatus(args []string) error {
	store, server, home, err := statusContext("get-status --refresh", args)
	result := workspace.RefreshResult{Status: "error"}
	if err == nil {
		result, err = (workspace.Mail{Store: store}).RefreshServerStatus(context.Background(), server, home, workspace.RefreshOptions{})
	}
	if err != nil {
		result.Reason = err.Error()
	}
	output := struct {
		workspace.RefreshResult
		DisplayAsOf string `json:"display_as_of,omitempty"`
	}{RefreshResult: result}
	if result.AsOf != "" {
		output.DisplayAsOf, _ = displaytime.FromRFC3339(result.AsOf, time.Local)
	}
	if writeErr := json.NewEncoder(os.Stdout).Encode(output); writeErr != nil {
		return writeErr
	}
	if err == nil && result.Reason != "" {
		_, _ = fmt.Fprintln(os.Stderr, result.Reason)
	}
	return err
}

func warnSupplementalRefresh(reason string) {
	_, _ = fmt.Fprintf(os.Stderr, "panepals: supplemental status refresh: %s. The operation result is unchanged. Check success, message_id, markdown_absolute_path or executed. Do not retry because of this warning.\n", reason)
}

func (c workspaceCommand) refreshStatusAfterOperation() (result workspace.RefreshResult) {
	span := c.trace.Start("server_refresh")
	defer func() { span.End(result.Status) }()
	server, err := workspace.ParseServerContext(os.Getenv("TMUX"))
	if err != nil {
		warnSupplementalRefresh(err.Error())
		return workspace.RefreshResult{Status: "error", Reason: err.Error()}
	}
	result, err = c.mail.RefreshServerStatus(context.Background(), server, c.runtime.Home, workspace.RefreshOptions{})
	if result.Coverage != nil {
		c.trace.Add("panes_discovered", int64(result.Coverage.Enumerated), 0)
		c.trace.Add("panes_captured", int64(result.Coverage.Captured), 0)
		c.trace.Add("panes_reused", int64(result.Coverage.Reused), 0)
		c.trace.Add("panes_failed", int64(result.Coverage.Unavailable), 0)
	}
	if err != nil {
		warnSupplementalRefresh(err.Error())
	} else if result.Reason != "" {
		warnSupplementalRefresh(result.Reason)
	}
	return result
}
