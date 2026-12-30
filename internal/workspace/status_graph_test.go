package workspace

import (
	"os"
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

// Session IDs can have gaps, the home session may be the newest, and
// a team can sit several directories below its nearest active ancestor.
func TestStatusGraphSparseSessions(t *testing.T) {
	roles := []string{"coordinator", "builder", "builder-alt", "approver", "review-lead", "review-peer"}
	scope := &StatusScope{Interface: "coordinator", Fingerprint: "shared"}
	var g StatusGraph
	var interfaces []graphInterface
	for _, team := range []struct{ session, root string }{
		{"$2", "~/ghq/host/org-b"},
		{"$3", "~/ghq/host/org-a"},
		{"$4", "~/ghq/host/org-a/one"},
		{"$5", "~/ghq/host/org-a/two"},
		{"$6", "~/ghq/host/org-a/three"},
		{"$7", "~/ghq/host/org-a/four"},
		{"$10", "~/backlog"},
		{"$11", "~"},
	} {
		panes := []StatusPane{{Title: "shell"}}
		for _, role := range roles {
			panes = append(panes, StatusPane{RoleOption: role, Scope: scope})
		}
		if team.session == "$4" {
			panes[1], panes[2] = panes[2], panes[1]
		}
		id := g.addGroup(team.session, team.root, panes, scope, roles)
		interfaces = append(interfaces, graphInterface{id, scope})
	}
	g.connect(interfaces)
	want := map[string]string{"$2": "$11", "$3": "$11", "$10": "$11", "$4": "$3", "$5": "$3", "$6": "$3", "$7": "$3"}
	for _, link := range g.Links {
		a, b := g.Nodes[link.From], g.Nodes[link.To]
		if !link.Verified || a.Role != "coordinator" || b.Role != "coordinator" || want[b.Session] != a.Session {
			t.Fatal(a, b, link)
		}
		delete(want, b.Session)
	}
	if len(g.Nodes) != 48 || len(want) != 0 {
		t.Fatal(len(g.Nodes), want)
	}
}

func TestStatusPendingMailFromExistingScan(t *testing.T) {
	m := mailFixture(t)
	first := sendMail(t, m)
	second := sendMail(t, m)
	inspect := func(role string) []PendingMail {
		t.Helper()
		var rows []PendingMail
		err := m.Store.withView(t.Context(), mailRuntime(role), func(ws *os.Root, _ Snapshot) error {
			idx := pendingIndex{}
			n := collectNodeSummary(t.Context(), ws, role, idx)
			if n.Reason != "" {
				t.Fatal(n.Reason)
			}
			rows = idx.rows(n)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	rows := inspect("worker")
	firstAt, _ := time.Parse(time.RFC3339Nano, first.CreatedAt)
	if len(rows) != 1 || rows[0].Kind != "outbound" || rows[0].Role != "peer" || rows[0].Count != 2 || !rows[0].OldestAt.Equal(firstAt) {
		t.Fatal(rows)
	}
	if got := inspect("peer"); len(got) != 2 || got[0].Kind != "inbound" || got[1].Kind != "unread" {
		t.Fatal(got)
	}
	if _, err := m.Claim(t.Context(), mailRuntime("peer"), first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SendWithReply(t.Context(), mailRuntime("peer"), "worker", "done", first.ID, first.InputRequestID, false); err != nil {
		t.Fatal(err)
	}
	secondAt, _ := time.Parse(time.RFC3339Nano, second.CreatedAt)
	for _, row := range inspect("worker") {
		if row.Kind == "outbound" && row.Count == 1 && row.OldestAt.Equal(secondAt) {
			return
		}
	}
	t.Fatal("remaining request was not retained")
}
