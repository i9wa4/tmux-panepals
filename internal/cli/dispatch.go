package cli

import "fmt"

type Config struct {
	ConfigPath     string
	ConfigProvided bool
}

type Handlers struct {
	Skill        func([]string) error
	LaunchAgents func([]string) error
	SaveRoles    func([]string) error
	RestoreRoles func([]string) error

	Pop              func([]string) error
	GetSessionStatus func([]string) error
	GetStatusOneline func([]string) error
	RefreshStatus    func([]string) error
	ExecuteHeredoc   func([]string) error
	ApproveExecution func([]string) error
	DeclineExecution func([]string) error
	SendHeredoc      func([]string) error

	External func([]string) error
	Version  func([]string) error
	Help     func([]string)
}

type Result struct {
	Label     string
	Err       error
	ShowUsage bool
}

func Dispatch(command string, args []string, cfg Config, h Handlers) Result {
	var handler func([]string) error
	workspaceCommand := true
	switch command {
	case "skill":
		handler = h.Skill
	case "launch-agents":
		handler = h.LaunchAgents
	case "save-roles":
		handler = h.SaveRoles
	case "restore-roles":
		handler = h.RestoreRoles
	case "pop":
		handler = h.Pop
	case "get-status":
		handler = h.GetSessionStatus
		for i, arg := range args {
			if arg == "--config" || arg == "-config" {
				continue
			}
			if i > 0 && (args[i-1] == "--config" || args[i-1] == "-config") {
				continue
			}
			switch arg {
			case "--oneline":
				handler = h.GetStatusOneline
			case "--refresh":
				handler = h.RefreshStatus
			default:
				continue
			}
			args = append(args[:i:i], args[i+1:]...)
			break
		}
	case "execute-heredoc":
		handler = h.ExecuteHeredoc
	case "approve":
		handler = h.ApproveExecution
	case "decline":
		handler = h.DeclineExecution
	case "send-heredoc":
		handler = h.SendHeredoc

	case "external":
		handler = h.External
	case "version":
		handler = h.Version
		workspaceCommand = false
	case "help":
		h.Help(args)
		return Result{}
	default:
		return Result{Label: "panepals", Err: fmt.Errorf("unknown command %q", command), ShowUsage: true}
	}
	if isSubcommandHelpRequest(args) && hasCommandHelpTopic(command) {
		h.Help([]string{command})
		return Result{}
	}
	if workspaceCommand && (cfg.ConfigProvided || cfg.ConfigPath != "") {
		args = append([]string{"--config", cfg.ConfigPath}, args...)
	}
	return Result{Label: "panepals " + command, Err: handler(args)}
}
