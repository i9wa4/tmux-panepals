package workspace

import (
	"slices"
	"testing"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/config"
)

func TestStatusGraphBuiltinAndNearestInterfaces(t *testing.T) {
	topology, err := (config.Source{Builtin: true, Path: t.TempDir() + "/absent"}).Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	scope := &StatusScope{Fingerprint: StatusConfigFingerprint(topology), Edges: topology.Edges, Interface: topology.InterfaceNode, external: topology.ExternalNode}
	scope.graphStyle(topology.GraphStyles)
	var graph StatusGraph
	var interfaces []graphInterface
	for i, root := range []string{"~", "~/repo", "~/repo/sub"} {
		panes := []StatusPane{{RoleOption: "coordinator", Scope: scope}, {RoleOption: "builder", Status: &NodeStatus{Node: "builder", Reason: "binding changed"}}}
		id := graph.addGroup([]string{"$0", "$3", "$9"}[i], root, panes, scope, topology.Nodes)
		if id < 0 || !slices.Contains(graph.Nodes[id].Classes, "interface_node") {
			t.Fatal(graph.Nodes)
		}
		interfaces = append(interfaces, graphInterface{id, scope})
	}
	graph.connect(interfaces)
	parents, unverified := 0, 0
	for _, link := range graph.Links {
		a, b := graph.Nodes[link.From], graph.Nodes[link.To]
		if link.Kind == "parent" {
			parents++
			if !link.Verified || a.Session == "$0" && b.Session == "$9" {
				t.Fatal(link)
			}
		} else if a.Role == "builder" && b.Role == "coordinator" {
			unverified++
			if link.Verified || link.Reason != "binding changed" {
				t.Fatal(link)
			}
		}
	}
	if parents != 2 || unverified != 3 {
		t.Fatal(graph)
	}
}

func TestGraphUnknownIntermediateBlocksAncestor(t *testing.T) {
	scope := &StatusScope{Interface: "lead", Fingerprint: "same"}
	var graph StatusGraph
	var interfaces []graphInterface
	for i, root := range []string{"~", "~/a", "~/a/b"} {
		current := scope
		roles := []string{"lead"}
		if i == 1 {
			current = nil
			roles = nil
		}
		id := graph.addGroup([]string{"$1", "$2", "$3"}[i], root, []StatusPane{{RoleOption: "lead", Scope: current, Reason: "owner liveness unknown"}}, current, roles)
		if id >= 0 {
			interfaces = append(interfaces, graphInterface{id, current})
		}
	}
	graph.connect(interfaces)
	if len(graph.Links) != 2 {
		t.Fatal(graph)
	}
	for _, link := range graph.Links {
		if link.Verified || link.Reason != "owner liveness unknown" || link.From == 0 && link.To == 2 {
			t.Fatal(link)
		}
	}
}

func TestStatusGraphPublishedWithRegisteredScope(t *testing.T) {
	f := newTmuxFixture(t)
	m := mailFixture(t)
	configuredStatusFixture(t, f, m)
	s := refreshFixture(t, m, f, time.Now().UTC())
	if s.Graph == nil || len(s.Graph.Links) != 1 || s.Graph.Links[0].Kind != "configured" {
		t.Fatal(s.Graph)
	}
}
