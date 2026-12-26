package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/config"
	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func RunSkill(args []string) error { return WriteSkill(os.Stdout, args) }

func WriteSkill(out io.Writer, args []string) error {
	f := newWorkspaceFlags("skill")
	source, err := f.source(args)
	if err != nil {
		return err
	}
	args = f.fs.Args()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if len(args) == 2 && args[0] == "load" {
		c, err := openWorkspaceCommand(ctx, source)
		if err != nil {
			return err
		}
		path, next, err := c.advanceSkills(ctx, args[1], out)
		if err != nil {
			return err
		}
		if next != "" {
			_, err = fmt.Fprintln(out, c.loadInstruction(args[1]))
		} else {
			_, err = fmt.Fprintln(out, popReadInstruction(path, os.Getenv))
		}
		return err
	}
	t, err := source.Load(ctx)
	if err != nil {
		return err
	}
	policy, err := t.Skills(source.Path)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		catalog, err := policy.Catalog()
		if err != nil {
			return err
		}
		_, err = io.WriteString(out, catalog)
		return err
	}
	if len(args) > 2 {
		return fmt.Errorf("usage: panepals skill [<name> [reference] | load <message-id>]")
	}
	data, err := policy.Read(args[0], args[1:]...)
	if err != nil {
		return err
	}
	_, err = out.Write(data)
	return err
}

func (c workspaceCommand) loadInstruction(id string) string {
	prefix := "panepals"
	if !c.source.Builtin {
		prefix += " --config '" + strings.ReplaceAll(c.source.Path, "'", "'\\''") + "'"
	}
	return "Run `" + prefix + " skill load " + id + "` directly. Read the complete output and follow its next instruction."
}

func (c workspaceCommand) advanceSkills(ctx context.Context, id string, out io.Writer) (path, next string, err error) {
	policy, err := c.topology.Skills(c.topologyPath)
	if err != nil {
		return "", "", err
	}
	err = c.mail.WithSkillClaim(ctx, c.boundRuntime(), id, func(dir *os.Root, b workspace.Binding, claim workspace.Claimed) error {
		path = claim.Path
		names, err := requiredSkills(policy, claim.Message)
		if err != nil {
			return err
		}
		next, err = workspace.AdvanceSkills(dir, b, id, names, policy.Interval, time.Now(), func(name string) ([]byte, error) { return policy.Read(name) }, out)
		return err
	})
	return
}

func (c workspaceCommand) previewSkills(ctx context.Context, msg workspace.Message, policy config.SkillPolicy) (string, error) {
	names, err := requiredSkills(policy, msg)
	if err != nil {
		return "", err
	}
	return c.mail.NextRequiredSkill(ctx, c.boundRuntime(), msg.ID, names, policy.Interval, time.Now(), func(name string) ([]byte, error) {
		return policy.Read(name)
	})
}

func addSkill(names *[]string, name string) error {
	if err := config.CheckSkill(name); err != nil {
		return err
	}
	if len(*names) >= 32 {
		return fmt.Errorf("at most 32 sender skills")
	}
	*names = append(*names, name)
	return nil
}

func requiredSkills(policy config.SkillPolicy, msg workspace.Message) ([]string, error) {
	var extra []string
	if a := msg.Context; a != nil && a.Skills != "" {
		extra = strings.Split(a.Skills, ",")
	}
	return policy.Required(msg.To, extra)
}
