package domain

import (
	"cmp"
	"fmt"
	"slices"
)

// Arrangement is where the user put the families of the Agents panel, by
// FamilyKey: what is pinned on top of Scope's grouped orders, and the manual
// order of the rest.
type Arrangement struct {
	// Pinned are the families on top, first to last.
	Pinned []string
	// Manual is SortManual's order. A pinned family keeps its place in it for
	// when it is unpinned, and a closed one for when it opens again.
	Manual []string
}

// FamilyKey names a family in what the user chose for it — a fold, a pin, a
// place: its root's folder, which outlives a server restart that renumbers
// workspaces, or the id when the folder is unknown.
func FamilyKey(ws Workspace) string {
	if dir := folderOf(ws); dir != "" {
		return dir
	}
	return string(ws.ID)
}

// TogglePin pins a family under the ones already pinned, or unpins it, and
// reports whether it is pinned now.
func (a Arrangement) TogglePin(family string) (Arrangement, bool) {
	if i := slices.Index(a.Pinned, family); i >= 0 {
		a.Pinned = slices.Delete(slices.Clone(a.Pinned), i, i+1)
		return a, false
	}
	a.Pinned = append(slices.Clone(a.Pinned), family)
	return a, true
}

// IsPinned reports whether a family is pinned.
func (a Arrangement) IsPinned(family string) bool { return slices.Contains(a.Pinned, family) }

// Move puts a family above its neighbour in the panel, or below it, and
// reports whether it had one to pass. A pinned family moves among the pinned,
// any other in the manual order. The first move takes that order from the
// screen: shown is the panel's families, top down. open is every open family
// in Herdr's order; the ones the manual order has no place for come last.
func (a Arrangement) Move(family string, up bool, shown, open []string) (Arrangement, bool) {
	visible := func(key string) bool { return slices.Contains(shown, key) }
	if a.IsPinned(family) {
		pinned, moved := pass(a.Pinned, family, up, visible)
		a.Pinned = pinned
		return a, moved
	}
	order := slices.Clone(a.Manual)
	if len(order) == 0 {
		order = slices.Clone(shown)
	}
	for _, key := range open {
		if !slices.Contains(order, key) {
			order = append(order, key)
		}
	}
	order, moved := pass(order, family, up, func(key string) bool { return visible(key) && !a.IsPinned(key) })
	a.Manual = order
	return a, moved
}

// pass moves key past the nearest neighbour that counts.
func pass(order []string, key string, up bool, counts func(string) bool) ([]string, bool) {
	order = slices.Clone(order)
	from := slices.Index(order, key)
	if from < 0 {
		return order, false
	}
	step := 1
	if up {
		step = -1
	}
	for to := from + step; to >= 0 && to < len(order); to += step {
		if counts(order[to]) {
			return slices.Insert(slices.Delete(order, from, from+1), to, key), true
		}
	}
	return order, false
}

// Prefixes of a family's place in its sort key. The panel sorts descending
// and an activity stamp starts with a digit: pinned before arranged before
// ranked by activity.
const (
	placePinned   = "p"
	placeArranged = "m"
	lastPlace     = 9999
)

// places are the sort-key prefixes that put families where the arrangement
// says; a family without one ranks by activity. roots are the families in
// Herdr's order, which is where those the manual order does not know stand,
// after the ones it does. No two families share a place.
func (a Arrangement) places(roots []WorkspaceID, keys map[WorkspaceID]string, mode SortMode) map[WorkspaceID]string {
	var pinned, arranged []WorkspaceID
	for _, root := range roots {
		switch {
		case a.IsPinned(keys[root]):
			pinned = append(pinned, root)
		case mode == SortManual:
			arranged = append(arranged, root)
		}
	}
	out := make(map[WorkspaceID]string, len(pinned)+len(arranged))
	put := func(prefix string, families []WorkspaceID, order []string) {
		index := func(root WorkspaceID) int {
			if i := slices.Index(order, keys[root]); i >= 0 {
				return i
			}
			return len(order)
		}
		slices.SortStableFunc(families, func(x, y WorkspaceID) int { return cmp.Compare(index(x), index(y)) })
		for i, root := range families {
			out[root] = fmt.Sprintf("%s%04d-", prefix, max(0, lastPlace-i))
		}
	}
	put(placePinned, pinned, a.Pinned)
	put(placeArranged, arranged, a.Manual)
	return out
}

// Families are the roots of the families the panel shows, top down.
func (v SidebarView) Families(tree WorktreeTree) []WorkspaceID {
	var out []WorkspaceID
	for _, g := range v.Groups {
		for _, row := range g.Rows {
			if root := tree.Root(row.Workspace); root != "" && !slices.Contains(out, root) {
				out = append(out, root)
			}
		}
	}
	return out
}
