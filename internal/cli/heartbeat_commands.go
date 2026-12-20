package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/i9wa4/tmux-panepals/internal/binding"
	"github.com/i9wa4/tmux-panepals/internal/config"
	"github.com/i9wa4/tmux-panepals/internal/diagnostic"
	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

const (
	heartbeatRole      = "heartbeat"
	heartbeatCallerEnv = "PANEPALS_DAEMON_HEARTBEAT_CALLER"
)

var errHeartbeatRouteRequired = errors.New("heartbeat requires --from SOURCE --to RECIPIENT; --from heartbeat is forbidden")

type heartbeatRoute struct{ from, to string }

func heartbeatRouteArgs(args []string) (heartbeatRoute, error) {
	return parseHeartbeatRouteArgs(args, false)
}

// parseHeartbeatRouteArgs is shared by direct heartbeat, daemon and
// schedule-next. Only the direct command accepts its common --config option.
func parseHeartbeatRouteArgs(args []string, allowConfig bool) (heartbeatRoute, error) {
	fs := flag.NewFlagSet("heartbeat", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	from := fs.String("from", "", "logical heartbeat sender")
	to := fs.String("to", "", "configured interface role")
	if allowConfig {
		fs.String("config", "", "selected panepals.md")
	}
	if err := ValidateFlagDuplicates(fs, args); err != nil {
		return heartbeatRoute{}, err
	}
	if err := fs.Parse(args); err != nil {
		return heartbeatRoute{}, err
	}
	if fs.NArg() != 0 || *from == "" || *from == heartbeatRole || !binding.ValidateNodeName(*from) ||
		!binding.ValidateNodeName(*to) || strings.HasPrefix(*to, "-") {
		return heartbeatRoute{}, errHeartbeatRouteRequired
	}
	return heartbeatRoute{from: *from, to: *to}, nil
}

func validateHeartbeatTarget(topology config.WorkspaceTopology, builtin bool, route heartbeatRoute) error {
	if route.from == "remote" {
		if route.to == topology.InterfaceNode && (builtin || topology.ExternalRoot != "") {
			return nil
		}
		return errors.New("heartbeat remote sender requires the reserved remote to interface route")
	}
	if route.to == heartbeatRole || !slices.Contains(topology.Edges[route.from], route.to) {
		return errors.New("heartbeat requires a configured directed edge from --from to --to")
	}
	return nil
}

// RunWorkspaceHeartbeat sends one durable, reply-optional reminder through the
// ordinary verified local route. The current CLI owns config and mail; daemon
// never calls this function in-process.
func RunWorkspaceHeartbeat(args []string) (retErr error) {
	trace := invocationDiagnostic("heartbeat")
	var c *workspaceCommand
	out := mailOutput{trace: trace, facts: diagnostic.Facts{Mail: "not_attempted", Capture: "not_attempted", Notification: "not_attempted"}}
	defer func() { retErr = finishMail(c, &out, retErr) }()
	route, err := parseHeartbeatRouteArgs(args, true)
	if err != nil {
		return err
	}
	f := newWorkspaceFlags("heartbeat")
	f.fs.String("from", "", "logical heartbeat sender")
	f.fs.String("to", "", "configured interface role")
	source, err := f.source(args)
	if err != nil {
		return err
	}
	var body string
	if !defaultStdinIsTerminal(os.Stdin) {
		raw, err := io.ReadAll(io.LimitReader(os.Stdin, 60*1024+1))
		if err != nil {
			return err
		}
		if len(raw) > 60*1024 || !utf8.Valid(raw) {
			return errors.New("heartbeat body exceeds 61440 UTF-8 bytes")
		}
		body = string(raw)
	}
	ctx, cancel := context.WithTimeout(diagnostic.With(context.Background(), trace), 10*time.Second)
	defer cancel()
	var expected workspace.CallerIdentity
	if raw := os.Getenv(heartbeatCallerEnv); raw != "" {
		if err := json.Unmarshal([]byte(raw), &expected); err != nil || expected.Root == "" ||
			expected.Binding.PanePID == "" || expected.Binding.Role != "" {
			return errors.New("invalid daemon heartbeat caller identity")
		}
	}
	opened, err := openWorkspaceCommandWithPlainCaller(ctx, source, route, expected)
	if err != nil {
		return err
	}
	c = &opened
	c.attachDiagnostic(ctx, trace)
	if body == "" {
		body = c.topology.HeartbeatBody
	}
	if body == "" {
		return errors.New("heartbeat default body is absent from selected panepals.md")
	}

	if err := c.prepareRecipientContext(ctx, route.to, false); err != nil {
		return err
	}
	out.RefreshEligible = true
	var msg workspace.Message
	err = retryWorkspaceAdmission(ctx, func() (bool, error) {
		var sendErr error
		msg, sendErr = c.mail.SendHeartbeat(ctx, c.boundRuntime(), route.from, route.to, body)
		return msg.ID == "", sendErr
	})
	if err == nil {
		notice := c.mail.Store.NotifyCommittedAfterCommit(ctx, c.boundRuntime(), c.runtime, msg)
		out.facts.Notification = notice.Status
		if notice.Status != "accepted" {
			out.Notification = &notice
		}
	}
	noteMessage(trace, msg, route.from)
	if err == nil {
		out.facts.Mail = "committed"
	} else {
		out.facts.Mail = "unknown"
	}
	if err != nil && msg.ID != "" {
		out.RecoveryMessageID = msg.ID
	}
	return err
}

type scheduleResult struct {
	Command   string `json:"command"`
	Every     string `json:"every"`
	NextDueAt string `json:"next_due_at"`
}

// RunScheduleNext is the small, versioned query an older daemon asks of the
// current CLI. It does not require a tmux session or send mail.
func RunScheduleNext(args []string) error {
	f := newWorkspaceFlags("schedule-next")
	source, err := f.source(args)
	if err != nil {
		return err
	}
	task := f.fs.Arg(0)
	// The daemon passes the child's whole argv; only the task selects a default.
	heartbeat := task == heartbeatRole
	var route heartbeatRoute
	if heartbeat {
		route, err = heartbeatRouteArgs(f.fs.Args()[1:])
		if err != nil {
			return err
		}
	}
	githubSync := f.fs.NArg() == 2 && task == "sync-gh-issue" && f.fs.Arg(1) != ""
	if !heartbeat && !githubSync {
		return errors.New("schedule-next requires heartbeat --from SOURCE --to RECIPIENT or sync-gh-issue ISSUE_URL")
	}
	topology, err := source.Load(context.Background())
	if err != nil {
		return err
	}
	if heartbeat {
		if err := validateHeartbeatTarget(topology, source.Builtin, route); err != nil {
			return err
		}
	}
	configured := topology.HeartbeatEvery
	if task == "sync-gh-issue" {
		configured = topology.GithubSyncEvery
	}
	if configured == "" {
		return fmt.Errorf("%s interval is absent from selected panepals.md", task)
	}
	every, err := time.ParseDuration(configured)
	if err != nil || every < minimumDaemonInterval {
		return fmt.Errorf("invalid %s interval %q", task, configured)
	}
	return json.NewEncoder(os.Stdout).Encode(scheduleResult{
		Command: task, Every: configured,
		NextDueAt: time.Now().UTC().Add(every).Format(time.RFC3339Nano),
	})
}
