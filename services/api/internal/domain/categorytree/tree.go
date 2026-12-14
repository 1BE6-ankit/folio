// Package categorytree implements Folio's unlimited-depth category hierarchy
// rules: ltree path labels, cycle-safe moves with path / depth / umbrella
// propagation, nested tree assembly and effective (inherited) colors.
//
// Storage mirrors PostgreSQL: every node stores its ltree `path` (one label per
// ancestor, `c_<uuid hex>`), `depth` (= levels - 1) and `root_umbrella_id`.
package categorytree

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits.
const (
	MaxNameLength = 80
	// MaxDepth is a sanity bound (ltree supports 65535 levels); deep enough to be
	// "unlimited" for any human hierarchy while keeping paths well under limits.
	MaxDepth = 64
)

// Errors.
var (
	ErrNotFound       = errors.New("categorytree: category not found")
	ErrSelfParent     = errors.New("categorytree: a category cannot be its own parent")
	ErrCycle          = errors.New("categorytree: cannot move a category under its own descendant")
	ErrArchivedParent = errors.New("categorytree: parent category is archived")
	ErrInvalidName    = errors.New("categorytree: name must be 1-80 characters")
	ErrInvalidColor   = errors.New("categorytree: color must be #RRGGBB")
	ErrRootNeedsColor = errors.New("categorytree: root umbrellas require a color")
	ErrTooDeep        = errors.New("categorytree: maximum depth exceeded")
	ErrInvalidPath    = errors.New("categorytree: invalid path")
	ErrCorruptTree    = errors.New("categorytree: corrupt tree")
)

// Node is a category as stored.
type Node struct {
	ID                uuid.UUID
	ParentID          *uuid.UUID
	RootUmbrellaID    uuid.UUID
	Path              string
	Depth             int
	Name              string
	ColorHex          *string
	Icon              *string
	IncludeInBaseline bool
	SortOrder         int
	Archived          bool
}

// IsRoot reports whether n is an umbrella.
func (n Node) IsRoot() bool { return n.ParentID == nil }

// Label returns the ltree label for a category id: "c_" + 32 hex chars.
func Label(id uuid.UUID) string {
	return "c_" + strings.ReplaceAll(id.String(), "-", "")
}

// PathFor returns the path of a node with the given parent path ("" for roots).
func PathFor(parentPath string, id uuid.UUID) string {
	if parentPath == "" {
		return Label(id)
	}
	return parentPath + "." + Label(id)
}

var labelRe = regexp.MustCompile(`^c_[0-9a-f]{32}$`)

// ParsePath returns the ids encoded in an ltree path, root first.
func ParsePath(path string) ([]uuid.UUID, error) {
	if path == "" {
		return nil, ErrInvalidPath
	}
	labels := strings.Split(path, ".")
	ids := make([]uuid.UUID, len(labels))
	for i, l := range labels {
		if !labelRe.MatchString(l) {
			return nil, fmt.Errorf("%w: label %q", ErrInvalidPath, l)
		}
		id, err := uuid.Parse(l[2:])
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidPath, err)
		}
		ids[i] = id
	}
	return ids, nil
}

// IsDescendantPath reports whether path lies in the subtree rooted at ancestor
// (inclusive) — the Go equivalent of `path <@ ancestor`.
func IsDescendantPath(path, ancestor string) bool {
	return path == ancestor || strings.HasPrefix(path, ancestor+".")
}

var colorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// NormalizeColor validates "#rrggbb" and upper-cases it. nil stays nil.
func NormalizeColor(c *string) (*string, error) {
	if c == nil {
		return nil, nil
	}
	if !colorRe.MatchString(*c) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidColor, *c)
	}
	up := strings.ToUpper(*c)
	return &up, nil
}

// NormalizeName trims and validates a category name.
func NormalizeName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || utf8.RuneCountInString(name) > MaxNameLength {
		return "", ErrInvalidName
	}
	return name, nil
}

// Index is an in-memory view of one workspace's categories.
type Index struct {
	byID     map[uuid.UUID]*Node
	children map[uuid.UUID][]uuid.UUID
}

// NewIndex indexes nodes (all from one workspace).
func NewIndex(nodes []Node) *Index {
	idx := &Index{byID: make(map[uuid.UUID]*Node, len(nodes)), children: map[uuid.UUID][]uuid.UUID{}}
	for i := range nodes {
		n := nodes[i]
		idx.byID[n.ID] = &n
		if n.ParentID != nil {
			idx.children[*n.ParentID] = append(idx.children[*n.ParentID], n.ID)
		}
	}
	return idx
}

// Get returns a node by id.
func (x *Index) Get(id uuid.UUID) (Node, bool) {
	n, ok := x.byID[id]
	if !ok {
		return Node{}, false
	}
	return *n, true
}

// Subtree returns id and all of its descendants (pre-order).
func (x *Index) Subtree(id uuid.UUID) []uuid.UUID {
	var out []uuid.UUID
	seen := map[uuid.UUID]bool{}
	var walk func(uuid.UUID)
	walk = func(cur uuid.UUID) {
		if seen[cur] {
			return
		}
		seen[cur] = true
		out = append(out, cur)
		for _, c := range x.children[cur] {
			walk(c)
		}
	}
	if _, ok := x.byID[id]; ok {
		walk(id)
	}
	return out
}

// IsAncestor walks parent pointers from node upwards (cycle-safe) and reports
// whether ancestor is node itself or one of its ancestors.
func (x *Index) IsAncestor(ancestor, node uuid.UUID) bool {
	seen := map[uuid.UUID]bool{}
	for cur, ok := node, true; ok; {
		if cur == ancestor {
			return true
		}
		if seen[cur] {
			return false
		}
		seen[cur] = true
		n, found := x.byID[cur]
		if !found || n.ParentID == nil {
			return false
		}
		cur, ok = *n.ParentID, true
	}
	return false
}

// EffectiveColor returns the node's own color or the nearest ancestor's.
func (x *Index) EffectiveColor(id uuid.UUID) string {
	seen := map[uuid.UUID]bool{}
	for cur := id; !seen[cur]; {
		seen[cur] = true
		n, ok := x.byID[cur]
		if !ok {
			return ""
		}
		if n.ColorHex != nil {
			return *n.ColorHex
		}
		if n.ParentID == nil {
			return ""
		}
		cur = *n.ParentID
	}
	return ""
}

// NewChild validates and derives the stored tree fields for a new category.
// parent is nil for a new root umbrella.
func NewChild(id uuid.UUID, parent *Node, name string, color *string) (Node, error) {
	name, err := NormalizeName(name)
	if err != nil {
		return Node{}, err
	}
	color, err = NormalizeColor(color)
	if err != nil {
		return Node{}, err
	}
	n := Node{ID: id, Name: name, ColorHex: color, IncludeInBaseline: true}
	if parent == nil {
		if color == nil {
			return Node{}, ErrRootNeedsColor
		}
		n.RootUmbrellaID, n.Path, n.Depth = id, Label(id), 0
		return n, nil
	}
	if parent.Archived {
		return Node{}, ErrArchivedParent
	}
	if parent.Depth+1 > MaxDepth {
		return Node{}, ErrTooDeep
	}
	pid := parent.ID
	n.ParentID = &pid
	n.RootUmbrellaID = parent.RootUmbrellaID
	n.Path = PathFor(parent.Path, id)
	n.Depth = parent.Depth + 1
	return n, nil
}

// NodeUpdate is the new tree position of one node after a move.
type NodeUpdate struct {
	ID             uuid.UUID
	ParentID       *uuid.UUID
	Path           string
	Depth          int
	RootUmbrellaID uuid.UUID
}

// MovePlan is the full effect of moving a subtree.
type MovePlan struct {
	Noop bool
	// BecomesRoot is true when the moved node turns into an umbrella; it then
	// needs a color (the caller passes its former effective color by default).
	BecomesRoot bool
	Updates     []NodeUpdate
}

// PlanMove validates moving nodeID under newParentID (nil = make it a root) and
// computes the new path / depth / root umbrella for every node in its subtree.
// It rejects self-parenting and cycles using both path containment and a
// parent-pointer walk, so a corrupt path alone can never smuggle in a cycle.
func (x *Index) PlanMove(nodeID uuid.UUID, newParentID *uuid.UUID) (MovePlan, error) {
	node, ok := x.byID[nodeID]
	if !ok {
		return MovePlan{}, ErrNotFound
	}
	if (node.ParentID == nil && newParentID == nil) ||
		(node.ParentID != nil && newParentID != nil && *node.ParentID == *newParentID) {
		return MovePlan{Noop: true}, nil
	}
	var newPrefix string
	newRoot := nodeID
	newDepth := 0
	if newParentID != nil {
		if *newParentID == nodeID {
			return MovePlan{}, ErrSelfParent
		}
		parent, ok := x.byID[*newParentID]
		if !ok {
			return MovePlan{}, ErrNotFound
		}
		if IsDescendantPath(parent.Path, node.Path) || x.IsAncestor(nodeID, *newParentID) {
			return MovePlan{}, ErrCycle
		}
		if parent.Archived {
			return MovePlan{}, ErrArchivedParent
		}
		newPrefix, newRoot, newDepth = parent.Path, parent.RootUmbrellaID, parent.Depth+1
	}
	oldLevels := len(strings.Split(node.Path, "."))
	plan := MovePlan{BecomesRoot: newParentID == nil}
	subtree := x.Subtree(nodeID)
	for _, id := range subtree {
		n := x.byID[id]
		labels := strings.Split(n.Path, ".")
		if len(labels) < oldLevels || !IsDescendantPath(n.Path, node.Path) {
			return MovePlan{}, fmt.Errorf("%w: %s is not under %s", ErrCorruptTree, n.Path, node.Path)
		}
		rel := strings.Join(labels[oldLevels-1:], ".")
		path := rel
		if newPrefix != "" {
			path = newPrefix + "." + rel
		}
		depth := newDepth + (n.Depth - node.Depth)
		if depth > MaxDepth {
			return MovePlan{}, ErrTooDeep
		}
		parentID := n.ParentID
		if id == nodeID {
			parentID = newParentID
		}
		plan.Updates = append(plan.Updates, NodeUpdate{ID: id, ParentID: parentID, Path: path, Depth: depth, RootUmbrellaID: newRoot})
	}
	return plan, nil
}

// Apply returns nodes with the plan's updates applied (for previews and tests).
func Apply(nodes []Node, plan MovePlan) []Node {
	upd := make(map[uuid.UUID]NodeUpdate, len(plan.Updates))
	for _, u := range plan.Updates {
		upd[u.ID] = u
	}
	out := make([]Node, len(nodes))
	for i, n := range nodes {
		if u, ok := upd[n.ID]; ok {
			n.ParentID, n.Path, n.Depth, n.RootUmbrellaID = u.ParentID, u.Path, u.Depth, u.RootUmbrellaID
		}
		out[i] = n
	}
	return out
}

// Verify checks every stored invariant (path, depth, root umbrella, parent
// existence, acyclicity) and returns the first violation found.
func Verify(nodes []Node) error {
	idx := NewIndex(nodes)
	for _, n := range nodes {
		if n.ParentID == nil {
			if n.Path != Label(n.ID) || n.Depth != 0 || n.RootUmbrellaID != n.ID {
				return fmt.Errorf("%w: root %s has path=%q depth=%d root=%s", ErrCorruptTree, n.ID, n.Path, n.Depth, n.RootUmbrellaID)
			}
			continue
		}
		p, ok := idx.byID[*n.ParentID]
		if !ok {
			return fmt.Errorf("%w: %s has missing parent %s", ErrCorruptTree, n.ID, *n.ParentID)
		}
		if n.Path != PathFor(p.Path, n.ID) || n.Depth != p.Depth+1 || n.RootUmbrellaID != p.RootUmbrellaID {
			return fmt.Errorf("%w: %s inconsistent with parent %s", ErrCorruptTree, n.ID, p.ID)
		}
		if idx.IsAncestor(n.ID, p.ID) {
			return fmt.Errorf("%w: cycle at %s", ErrCycle, n.ID)
		}
	}
	return nil
}

// TreeNode is a category with its children, for nested API responses.
type TreeNode struct {
	Node
	EffectiveColor string
	Children       []*TreeNode
}

// BuildTree assembles roots with nested children, ordered by (sort_order, name).
// Archived nodes are included only when includeArchived is set; children of an
// excluded node are excluded with it.
func BuildTree(nodes []Node, includeArchived bool) ([]*TreeNode, error) {
	idx := NewIndex(nodes)
	tn := make(map[uuid.UUID]*TreeNode, len(nodes))
	for _, n := range nodes {
		tn[n.ID] = &TreeNode{Node: n, EffectiveColor: idx.EffectiveColor(n.ID)}
	}
	var roots []*TreeNode
	for _, n := range nodes {
		t := tn[n.ID]
		if n.ParentID == nil {
			roots = append(roots, t)
			continue
		}
		p, ok := tn[*n.ParentID]
		if !ok {
			return nil, fmt.Errorf("%w: orphan %s", ErrCorruptTree, n.ID)
		}
		p.Children = append(p.Children, t)
	}
	// Every node must be reachable from a root exactly once (detects cycles).
	reached := 0
	var walk func([]*TreeNode, int) []*TreeNode
	walk = func(list []*TreeNode, depth int) []*TreeNode {
		if depth > MaxDepth+1 {
			return nil
		}
		sortNodes(list)
		kept := list[:0]
		for _, t := range list {
			reached++
			t.Children = walk(t.Children, depth+1)
			if includeArchived || !t.Archived {
				kept = append(kept, t)
			}
		}
		return kept
	}
	roots = walk(roots, 0)
	if reached != len(nodes) {
		return nil, fmt.Errorf("%w: %d of %d nodes unreachable from a root (cycle?)", ErrCorruptTree, len(nodes)-reached, len(nodes))
	}
	return roots, nil
}

func sortNodes(list []*TreeNode) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.SortOrder != b.SortOrder {
			return a.SortOrder < b.SortOrder
		}
		if an, bn := strings.ToLower(a.Name), strings.ToLower(b.Name); an != bn {
			return an < bn
		}
		return a.ID.String() < b.ID.String()
	})
}
