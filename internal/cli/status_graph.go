package cli

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

// Identifiers are generated. Never interpret saved labels as Mermaid syntax.
var (
	graphHeader     = regexp.MustCompile(`^(graph|flowchart) (LR|RL|TD|TB|BT)$`)
	graphClass      = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9]*$`)
	graphDefinition = regexp.MustCompile(`^classDef [a-zA-Z_][a-zA-Z_0-9,]* [a-zA-Z0-9#,:. %_()-]+$`)
)

func graphText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < ' ':
			b.WriteByte(' ')
		case strings.ContainsRune("\"#<>[]{}|&\x60%\\", r):
			fmt.Fprintf(&b, "#%d;", r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func writeStatusGraph(out io.Writer, s workspace.ServerStatus, now time.Time) error {
	g := s.Graph
	if g == nil {
		return errors.New("snapshot predates graph collection; run get-status --refresh --graph")
	}
	var b strings.Builder
	header := g.Header
	if !graphHeader.MatchString(header) {
		header = "graph LR"
	}
	b.WriteString(header + "\n")
	coverage := "complete"
	if !s.Coverage.Complete {
		coverage = "partial " + s.Coverage.Reason
	}
	fmt.Fprintf(&b, "    %%%% as_of %s / coverage %s\n", graphText(s.AsOf), graphText(coverage))
	for _, def := range g.ClassDefs {
		def = strings.TrimSpace(def)
		if graphDefinition.MatchString(def) {
			fmt.Fprintf(&b, "    %s\n", def)
		}
	}
	type key struct{ session, pane string }
	nodes := make(map[key]int)
	for id, n := range g.Nodes {
		if n.Pane != "" {
			nodes[key{n.Session, n.Pane}] = id
		}
	}
	visible := make(map[int]string)
	for _, session := range s.Sessions {
		started := false
		for _, window := range session.Windows {
			for _, p := range window.Panes {
				if p.RoleOption == "" || p.Dead {
					continue
				}
				if !started {
					fmt.Fprintf(&b, "    subgraph s%s [\"%s %s\"]\n", strings.TrimPrefix(session.ID, "$"), session.ID, graphText(session.Name))
					started = true
				}
				var status workspace.NodeStatus
				if p.Status != nil && p.Status.Node == p.RoleOption {
					status = *p.Status
				}
				glyph, _ := statusGlyph(status, now)
				label := "?"
				if age, reason := screenChangeAge(status, now); reason == "" {
					label = graphAge(age)
				}
				id := "p" + strings.TrimPrefix(p.ID, "%")
				if p.Linked {
					id = "s" + strings.TrimPrefix(session.ID, "$") + "_" + id
				}
				fmt.Fprintf(&b, "        %s[\"%s %s %s %s\"]\n", id, glyph, p.ID, graphText(p.RoleOption), label)
				idx, ok := nodes[key{session.ID, p.ID}]
				if !ok || g.Nodes[idx].Role != p.RoleOption {
					continue
				}
				visible[idx] = id
				for _, class := range g.Nodes[idx].Classes {
					if graphClass.MatchString(class) {
						fmt.Fprintf(&b, "        class %s %s\n", id, class)
					}
				}
			}
		}
		if started {
			b.WriteString("    end\n")
		}
	}
	for _, link := range g.Links {
		if link.From < 0 || link.To < 0 || link.From >= len(g.Nodes) || link.To >= len(g.Nodes) {
			return errors.New("invalid saved graph link")
		}
		from, to := visible[link.From], visible[link.To]
		if from == "" || to == "" {
			continue
		}
		arrow := "---"
		if !link.Verified {
			arrow = "-.-"
		}
		if link.Kind == "parent" {
			arrow = arrow[:2] + ">"
		}
		fmt.Fprintf(&b, "    %s %s %s\n", from, arrow, to)
	}
	_, err := io.WriteString(out, b.String())
	return err
}

func graphAge(age time.Duration) string {
	if age < time.Minute {
		return fmt.Sprintf("%ds", age/time.Second)
	}
	h, m := age/time.Hour, age/time.Minute%60
	if h == 0 {
		return fmt.Sprintf("%dm", m)
	}
	if m == 0 {
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dh%dm", h, m)
}
