package workspace

import (
	"cmp"
	"slices"
	"strings"
)

// Links refer to indices in Nodes. Parent links run from parent to child.
// Verified means observed in this frame, never a grant to deliver mail.
type StatusGraph struct {
	Header    string      `json:"header,omitempty"`
	Nodes     []GraphNode `json:"nodes"`
	Links     []GraphLink `json:"links"`
	ClassDefs []string    `json:"class_defs,omitempty"`
}
type GraphNode struct {
	Session    string   `json:"session"`
	Workspace  string   `json:"workspace"`
	Role       string   `json:"role"`
	Pane       string   `json:"pane,omitempty"`
	Configured bool     `json:"configured"`
	Verified   bool     `json:"verified"`
	Reason     string   `json:"reason,omitempty"`
	Classes    []string `json:"classes,omitempty"`
}
type GraphLink struct {
	From     int    `json:"from"`
	To       int    `json:"to"`
	Kind     string `json:"kind"`
	Verified bool   `json:"verified"`
	Reason   string `json:"reason,omitempty"`
}

func (g *StatusGraph) link(a, b int, kind, reason string) {
	reason = cmp.Or(reason, g.Nodes[a].Reason, g.Nodes[b].Reason)
	g.Links = append(g.Links, GraphLink{a, b, kind, reason == "", reason})
}

type graphInterface struct {
	node  int
	scope *StatusScope
}

// Use the same attributed pane bindings as status. Mail count failures do
// not revoke an independently attested binding.
func (g *StatusGraph) addGroup(session, root string, panes []StatusPane, scope *StatusScope, roles []string) int {
	observed := map[string]StatusPane{}
	configured := roles
	roles = slices.Clone(roles)
	for _, p := range panes {
		role := p.RoleOption
		if p.Status != nil {
			role = p.Status.Node
		}
		if role == "" {
			continue
		}
		if old, ok := observed[role]; !ok || old.Scope == nil && p.Scope != nil {
			observed[role] = p
		}
		if !slices.Contains(roles, role) {
			roles = append(roles, role)
		}
	}
	ids := map[string]int{}
	iface := -1
	for _, role := range roles {
		p, seen := observed[role]
		node := GraphNode{Session: session, Workspace: root, Role: role, Pane: p.ID, Verified: p.Scope != nil}
		if !node.Verified {
			node.Reason = "no attested pane"
			if seen {
				node.Reason = cmp.Or(p.Reason, "unverified binding")
				if p.Status != nil {
					node.Reason = cmp.Or(p.Status.Reason, node.Reason)
				}
			}
		}
		if scope != nil {
			node.Configured = slices.Contains(configured, role)
			node.Classes = scope.classes[role]
			if role == scope.Interface {
				iface = len(g.Nodes)
			}
		}
		ids[role] = len(g.Nodes)
		g.Nodes = append(g.Nodes, node)
	}
	if scope == nil {
		return -1
	}
	if scope.header != "" {
		if g.Header == "" {
			g.Header = scope.header
		} else if g.Header != scope.header {
			g.Header = "graph LR"
		}
	}
	for _, def := range scope.defs {
		if !slices.Contains(g.ClassDefs, def) {
			g.ClassDefs = append(g.ClassDefs, def)
		}
	}
	for _, role := range roles {
		for _, other := range scope.Edges[role] {
			if j, ok := ids[other]; ok && role < other {
				g.link(ids[role], j, "configured", "")
			}
		}
	}
	if scope.external != "" && iface >= 0 {
		g.Nodes = append(g.Nodes, GraphNode{Session: session, Workspace: root, Role: scope.external, Configured: true, Classes: scope.classes[scope.external], Reason: "external endpoint not assessed"})
		g.link(len(g.Nodes)-1, iface, "configured", "")
	}
	return iface
}

func (g *StatusGraph) connect(interfaces []graphInterface) {
	// A pane with the same interface role but missing provenance may
	// block a route. Include it as an unknown, never as a verified peer.
	roles := map[string]bool{}
	roots := map[string]int{}
	for _, it := range interfaces {
		n := g.Nodes[it.node]
		roles[n.Role] = true
		roots[n.Workspace]++
	}
	for i, n := range g.Nodes {
		if !n.Configured && roles[n.Role] {
			interfaces = append(interfaces, graphInterface{i, nil})
			roots[n.Workspace]++
		}
	}
	// An unattested intermediate interface must not be silently bypassed.
	directories := make([]DirectoryInterface, len(interfaces))
	for i, candidate := range interfaces {
		n := g.Nodes[candidate.node]
		directories[i] = DirectoryInterface{Session: n.Session, Root: n.Workspace, InterfaceRole: n.Role}
	}
	for _, child := range interfaces {
		c := g.Nodes[child.node]
		nearest := nearestDirectoryParents(directories, c.Workspace)
		for _, index := range nearest {
			parent := interfaces[index]
			p := g.Nodes[parent.node]
			a, b := parent.scope, child.scope
			reason := ""
			switch {
			case len(nearest) != 1 || roots[c.Workspace] != 1 || p.Session == c.Session:
				reason = "ambiguous directory interfaces"
			case a == nil || b == nil:
				reason = cmp.Or(p.Reason, c.Reason, "interface configuration unavailable")
			case a.Fingerprint == "" || a.Fingerprint != b.Fingerprint || a.Config != b.Config || a.Builtin != b.Builtin || p.Role != c.Role:
				reason = "interface configurations differ"
			}
			g.link(parent.node, child.node, "parent", reason)
		}
	}
}

func (s *StatusScope) graphStyle(statements []string) {
	s.classes = map[string][]string{}
	for _, line := range statements {
		fields := strings.Fields(line)
		if len(fields) == 2 && (fields[0] == "graph" || fields[0] == "flowchart") {
			s.header = line
		}
		if len(fields) < 3 {
			continue
		}
		switch fields[0] {
		case "classDef":
			s.defs = append(s.defs, line)
		case "class":
			for _, role := range strings.Split(fields[1], ",") {
				s.classes[role] = append(s.classes[role], strings.Split(fields[2], ",")...)
			}
		}
	}
}
