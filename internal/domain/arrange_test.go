package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// arrangeScenario is folderScenario with one more project: notes works now,
// acme's family a minute ago, tools ten minutes ago.
func arrangeScenario() *scenario {
	s := folderScenario()
	s.workspaces = append(s.workspaces, Workspace{ID: "tools", Label: "tools", Root: "/p/tools"})
	return s.agent("tools", "t1", "p1", 10, DisplayIdle)
}

func arranged(mode SortMode, a Arrangement, folded ...WorkspaceID) SidebarView {
	s := arrangeScenario()
	in := SidebarInput{
		At: at(0), Mode: mode, HostGrouped: true, Policy: spaced(), Workspaces: s.workspaces, Tabs: s.tabs, Agents: s.agents,
		Arrangement: a, Folded: map[WorkspaceID]bool{}, Focused: "notes",
	}
	for _, root := range folded {
		in.Folded[root] = true
	}
	return BuildSidebar(in)
}

func familiesOf(v SidebarView) []WorkspaceID {
	return v.Families(ResolveTree(arrangeScenario().workspaces, true, ""))
}

func pinnedGroups(v SidebarView) []WorkspaceID {
	var out []WorkspaceID
	for _, g := range v.Groups {
		if g.Pinned {
			out = append(out, g.Workspace)
		}
	}
	return out
}

func TestPinnedFamiliesStandOnTopOfTheActiveOrder(t *testing.T) {
	assert.Equal(t, []WorkspaceID{"notes", "acme", "tools"}, familiesOf(arranged(SortActive, Arrangement{})))

	v := arranged(SortActive, Arrangement{Pinned: []string{"/p/tools", "/p/acme"}})
	assert.Equal(t, []WorkspaceID{"tools", "acme", "notes"}, familiesOf(v), "in the order they were pinned, however busy the rest is")
	assert.Equal(t, []WorkspaceID{"tools", "acme", "search", "billing"}, pinnedGroups(v), "a family is pinned whole")

	v = arranged(SortActive, Arrangement{Pinned: []string{"/p/acme"}}, "acme")
	assert.True(t, v.Groups[0].Rows[0].Fold.Pinned, "a folded family is still pinned")
}

func TestPinsRestOutsideTheGroupedOrders(t *testing.T) {
	pins := Arrangement{Pinned: []string{"/p/tools"}}
	for _, mode := range []SortMode{SortRecent, SortOff} {
		v := arranged(mode, pins)
		assert.NotEqual(t, WorkspaceID("tools"), familiesOf(v)[0], mode)
		assert.Empty(t, pinnedGroups(v), "no mark for what does nothing here: %s", mode)
	}
}

func TestManualOrderIgnoresActivity(t *testing.T) {
	order := []string{"/p/tools", "/p/gone", "/p/acme", "/p/notes"}
	v := arranged(SortManual, Arrangement{Manual: order})
	assert.Equal(t, []WorkspaceID{"tools", "acme", "notes"}, familiesOf(v))
	assert.Equal(t, []WorkspaceID{"notes", "acme", "tools"}, familiesOf(arranged(SortActive, Arrangement{Manual: order})),
		"active keeps to activity")

	assert.Equal(t, []WorkspaceID{"tools", "acme", "notes"}, familiesOf(arranged(SortManual, Arrangement{Manual: order[:1]})),
		"families the order does not know come last, in Herdr's order")
	assert.Equal(t, []WorkspaceID{"notes", "tools", "acme"},
		familiesOf(arranged(SortManual, Arrangement{Pinned: []string{"/p/notes"}, Manual: order})), "pinned ones come first here too")
}

func TestHerdrsOrderFollowsTheManualOne(t *testing.T) {
	v := arranged(SortManual, Arrangement{Manual: []string{"/p/tools", "/p/acme", "/p/notes"}})
	assert.Equal(
		t,
		[]WorkspaceID{"tools", "acme", "search", "billing", "notes"},
		WorkspaceOrder(
			[]WorkspaceID{"acme", "search", "billing", "notes", "tools"},
			v,
			ResolveTree(arrangeScenario().workspaces, true, ""),
		),
	)
}

func TestTwoWorkspacesOfOneFolderKeepTheirPlaces(t *testing.T) {
	for _, minutes := range [][2]int{{1, 5}, {5, 1}} {
		s := &scenario{workspaces: []Workspace{{ID: "w1", Label: "a", Root: "/p/a"}, {ID: "w2", Label: "a", Root: "/p/a"}}}
		s.agent("w1", "t1", "p1", minutes[0], DisplayIdle).agent("w2", "t1", "p1", minutes[1], DisplayIdle)
		v := BuildSidebar(SidebarInput{
			At: at(0), Mode: SortManual, Policy: spaced(), Workspaces: s.workspaces, Agents: s.agents,
			Arrangement: Arrangement{Manual: []string{"/p/a"}},
		})
		assert.Equal(t, []WorkspaceID{"w1", "w2"}, v.Families(WorktreeTree{}), "one key, two places: activity does not swap them")
	}
}

func TestTogglePin(t *testing.T) {
	a, pinned := Arrangement{Manual: []string{"x", "y"}}.TogglePin("y")
	assert.True(t, pinned)
	a, _ = a.TogglePin("x")
	assert.Equal(t, []string{"y", "x"}, a.Pinned, "under the ones pinned before")
	before := a
	a, pinned = a.TogglePin("y")
	assert.False(t, pinned)
	assert.Equal(t, []string{"x"}, a.Pinned)
	assert.Equal(t, []string{"y", "x"}, before.Pinned, "the arrangement it came from stands")
	assert.Equal(t, []string{"x", "y"}, a.Manual, "its place in the manual order waited")
}

func TestMove(t *testing.T) {
	shown := []string{"c", "a", "b"}
	open := []string{"a", "b", "c", "idle"}
	tests := map[string]struct {
		from   Arrangement
		family string
		up     bool
		want   Arrangement
		moved  bool
	}{
		"the first move starts from the screen": {
			family: "b", up: true, want: Arrangement{Manual: []string{"c", "b", "a", "idle"}}, moved: true,
		},
		"a later one from the saved order": {
			from: Arrangement{Manual: []string{"a", "b", "c"}}, family: "c", up: true,
			want: Arrangement{Manual: []string{"a", "c", "b", "idle"}}, moved: true,
		},
		"down": {
			from: Arrangement{Manual: []string{"a", "b", "c"}}, family: "a",
			want: Arrangement{Manual: []string{"b", "a", "c", "idle"}}, moved: true,
		},
		"past families the panel does not show": {
			from: Arrangement{Manual: []string{"a", "closed", "idle", "b", "c"}}, family: "a",
			want: Arrangement{Manual: []string{"closed", "idle", "b", "a", "c"}}, moved: true,
		},
		"past the pinned, which stand elsewhere": {
			from: Arrangement{Pinned: []string{"b"}, Manual: []string{"a", "b", "c"}}, family: "a",
			want: Arrangement{Pinned: []string{"b"}, Manual: []string{"b", "c", "a", "idle"}}, moved: true,
		},
		"nothing above the first": {
			family: "c", up: true, want: Arrangement{Manual: []string{"c", "a", "b", "idle"}},
		},
		"nothing shown below the last": {
			family: "b", want: Arrangement{Manual: []string{"c", "a", "b", "idle"}},
		},
		"a pinned one among the pinned": {
			from: Arrangement{Pinned: []string{"a", "closed", "b"}}, family: "b", up: true,
			want: Arrangement{Pinned: []string{"b", "a", "closed"}}, moved: true,
		},
		"a pinned one stays pinned": {
			from: Arrangement{Pinned: []string{"a"}}, family: "a", want: Arrangement{Pinned: []string{"a"}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, moved := tt.from.Move(tt.family, tt.up, shown, open)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.moved, moved)
		})
	}
	assert.Equal(t, []string{"c", "a", "b"}, shown, "the arguments are not written to")
}
