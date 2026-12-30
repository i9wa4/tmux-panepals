package cli

import "fmt"

type Handlers struct {
	Skill        func([]string) error
	LaunchAgents func([]string) error
	SaveRoles    func([]string) error
	RestoreRoles func([]string) error

	Pop              func([]string) error
	GetSessionStatus func([]string) error
	GetStatusGraph   func([]string) error
	GetStatusOneline func([]string) error
	RefreshStatus    func([]string) error
	Execute          func([]string) error
	ExecuteHeredoc   func([]string) error
	ApproveExecution func([]string) error
	DeclineExecution func([]string) error
	Send             func([]string) error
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

func Dispatch(command string, args []string, h Handlers) Result {
	var handler func([]string) error
	switch command {
	case "dev":
		handler = runDev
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
		if len(args) == 1 && args[0] == "--refresh" {
			handler = h.RefreshStatus
			args = nil
		} else {
			for i, arg := range args {
				switch arg {
				case "--oneline":
					handler = h.GetStatusOneline
				case "--graph":
					handler = h.GetStatusGraph
				default:
					continue
				}
				args = append(args[:i:i], args[i+1:]...)
				break
			}
		}
	case "execute":
		handler = h.Execute
	case "execute-heredoc":
		handler = h.ExecuteHeredoc
	case "approve":
		handler = h.ApproveExecution
	case "decline":
		handler = h.DeclineExecution
	case "send":
		handler = h.Send
	case "send-heredoc":
		handler = h.SendHeredoc

	case "adapter":
		handler = runAdapter
	case "external":
		handler = h.External
	case "version":
		handler = h.Version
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
	return Result{Label: "panepals " + command, Err: handler(args)}
}
