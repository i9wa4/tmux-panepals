package cli

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

// Identifiers are generated. Never interpret saved labels as Mermaid syntax.
var (
	graphClass      = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9]*$`)
	graphDefinition = regexp.MustCompile(`^classDef [a-zA-Z_][a-zA-Z_0-9,]* [a-zA-Z0-9#,:. %_-]+$`)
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

func writeStatusGraph(out io.Writer, s workspace.ServerStatus) error {
	g := s.Graph
	if g == nil {
		return errors.New("snapshot predates graph collection; run get-status --refresh --graph")
	}
	var b strings.Builder
	b.WriteString("graph LR\n")
	coverage := "complete"
	if !s.Coverage.Complete {
		coverage = "partial " + s.Coverage.Reason
	}
	fmt.Fprintf(&b, "    observation[\"as_of %s / coverage %s\"]\n", graphText(s.AsOf), graphText(coverage))
	for _, def := range g.ClassDefs {
		def = strings.TrimSpace(def)
		if graphDefinition.MatchString(def) {
			fmt.Fprintf(&b, "    %s\n", def)
		}
	}
	for i, session := range s.Sessions {
		fmt.Fprintf(&b, "    subgraph s%d [\"%s %s\"]\n", i, graphText(session.ID), graphText(session.Name))
		count := 0
		for id, n := range g.Nodes {
			if n.Session != session.ID {
				continue
			}
			count++
			label := n.Role + " / " + n.Workspace
			if !n.Verified {
				label += " / unverified: " + n.Reason
			}
			fmt.Fprintf(&b, "        n%d[\"%s\"]\n", id, graphText(label))
			for _, class := range n.Classes {
				if graphClass.MatchString(class) {
					fmt.Fprintf(&b, "        class n%d %s\n", id, class)
				}
			}
		}
		if count == 0 {
			fmt.Fprintf(&b, "        empty%d[\"No identified nodes\"]\n", i)
		}
		b.WriteString("    end\n")
	}
	for _, link := range g.Links {
		if link.From < 0 || link.To < 0 || link.From >= len(g.Nodes) || link.To >= len(g.Nodes) {
			return errors.New("invalid saved graph link")
		}
		arrow := "---"
		if link.Kind == "parent" {
			arrow = "-->|parent|"
		}
		if !link.Verified {
			arrow = `-.-|"` + graphText(link.Kind+" unverified: "+link.Reason) + `"|`
		}
		fmt.Fprintf(&b, "    n%d %s n%d\n", link.From, arrow, link.To)
	}
	_, err := io.WriteString(out, b.String())
	return err
}
