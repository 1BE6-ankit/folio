package categorytree

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func color(c string) *string { return &c }

// fixture builds: Essentials > Food > Fruits > W-Melon, Essentials > Drinks,
// Fixed > Subscriptions > Urban, Misc > Clothes.
type fixture struct {
	nodes []Node
	ids   map[string]uuid.UUID
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{ids: map[string]uuid.UUID{}}
	add := func(name, parent string, c *string) {
		id := uuid.New()
		var p *Node
		if parent != "" {
			for i := range f.nodes {
				if f.nodes[i].ID == f.ids[parent] {
					p = &f.nodes[i]
				}
			}
		}
		n, err := NewChild(id, p, name, c)
		if err != nil {
			t.Fatalf("NewChild(%s): %v", name, err)
		}
		f.ids[name] = id
		f.nodes = append(f.nodes, n)
	}
	add("Essentials", "", color("#10b981"))
	add("Food", "Essentials", nil)
	add("Fruits", "Food", nil)
	add("W-Melon", "Fruits", nil)
	add("Drinks", "Essentials", color("#22D3EE"))
	add("Fixed", "", color("#6366F1"))
	add("Subscriptions", "Fixed", nil)
	add("Urban", "Subscriptions", nil)
	add("Misc", "", color("#F59E0B"))
	add("Clothes", "Misc", nil)
	if err := Verify(f.nodes); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) node(name string) Node {
	for _, n := range f.nodes {
		if n.ID == f.ids[name] {
			return n
		}
	}
	panic(name)
}

func TestLabelAndPath(t *testing.T) {
	id := uuid.MustParse("0f8fad5b-d9cb-469f-a165-70867728950e")
	if got := Label(id); got != "c_0f8fad5bd9cb469fa16570867728950e" {
		t.Fatalf("Label = %s", got)
	}
	child := uuid.MustParse("7c9e6679-7425-40de-944b-e07fc1f90ae7")
	p := PathFor(Label(id), child)
	ids, err := ParsePath(p)
	if err != nil || len(ids) != 2 || ids[0] != id || ids[1] != child {
		t.Fatalf("ParsePath(%s) = %v %v", p, ids, err)
	}
	for _, bad := range []string{"", "c_xyz", "a.b", "c_0f8fad5bd9cb469fa16570867728950e..c_1"} {
		if _, err := ParsePath(bad); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("ParsePath(%q) = %v", bad, err)
		}
	}
	if !IsDescendantPath("c_a.c_b", "c_a") || IsDescendantPath("c_ab", "c_a") || !IsDescendantPath("c_a", "c_a") {
		t.Fatal("IsDescendantPath must respect label boundaries")
	}
}

func TestNewChildDerivesTreeFields(t *testing.T) {
	f := newFixture(t)
	wm := f.node("W-Melon")
	if wm.Depth != 3 || wm.RootUmbrellaID != f.ids["Essentials"] {
		t.Fatalf("W-Melon depth=%d root=%s", wm.Depth, wm.RootUmbrellaID)
	}
	want := strings.Join([]string{Label(f.ids["Essentials"]), Label(f.ids["Food"]), Label(f.ids["Fruits"]), Label(f.ids["W-Melon"])}, ".")
	if wm.Path != want {
		t.Fatalf("path = %s want %s", wm.Path, want)
	}
	if *f.node("Essentials").ColorHex != "#10B981" {
		t.Fatal("colors must be upper-cased")
	}
}

func TestNewChildValidation(t *testing.T) {
	if _, err := NewChild(uuid.New(), nil, "Travel", nil); !errors.Is(err, ErrRootNeedsColor) {
		t.Fatalf("got %v", err)
	}
	if _, err := NewChild(uuid.New(), nil, "   ", color("#000000")); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("got %v", err)
	}
	if _, err := NewChild(uuid.New(), nil, strings.Repeat("x", 81), color("#000000")); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("got %v", err)
	}
	if _, err := NewChild(uuid.New(), nil, "X", color("red")); !errors.Is(err, ErrInvalidColor) {
		t.Fatalf("got %v", err)
	}
	if n, _ := NewChild(uuid.New(), nil, "  Health   & Wellness ", color("#f43f5e")); n.Name != "Health & Wellness" {
		t.Fatalf("name not normalized: %q", n.Name)
	}
	archived := Node{ID: uuid.New(), Path: "c_00000000000000000000000000000001", Archived: true}
	if _, err := NewChild(uuid.New(), &archived, "x", nil); !errors.Is(err, ErrArchivedParent) {
		t.Fatalf("got %v", err)
	}
	deep := Node{ID: uuid.New(), Depth: MaxDepth}
	if _, err := NewChild(uuid.New(), &deep, "x", nil); !errors.Is(err, ErrTooDeep) {
		t.Fatalf("got %v", err)
	}
}

func TestPlanMoveReparentsSubtree(t *testing.T) {
	f := newFixture(t)
	idx := NewIndex(f.nodes)
	misc := f.ids["Misc"]
	// Move Food (with Fruits > W-Melon) under Misc.
	plan, err := idx.PlanMove(f.ids["Food"], &misc)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Updates) != 3 || plan.BecomesRoot || plan.Noop {
		t.Fatalf("plan = %+v", plan)
	}
	moved := Apply(f.nodes, plan)
	if err := Verify(moved); err != nil {
		t.Fatalf("tree invalid after move: %v", err)
	}
	idx2 := NewIndex(moved)
	wm, _ := idx2.Get(f.ids["W-Melon"])
	if wm.RootUmbrellaID != misc || wm.Depth != 3 || !strings.HasPrefix(wm.Path, Label(misc)+".") {
		t.Fatalf("W-Melon after move: %+v", wm)
	}
	if idx2.EffectiveColor(f.ids["W-Melon"]) != "#F59E0B" {
		t.Fatalf("color should now inherit from Misc, got %s", idx2.EffectiveColor(f.ids["W-Melon"]))
	}
	// Untouched nodes keep their fields.
	if d, _ := idx2.Get(f.ids["Drinks"]); d.RootUmbrellaID != f.ids["Essentials"] {
		t.Fatal("sibling subtree must not change")
	}
}

func TestPlanMoveToRootAndBack(t *testing.T) {
	f := newFixture(t)
	idx := NewIndex(f.nodes)
	plan, err := idx.PlanMove(f.ids["Subscriptions"], nil)
	if err != nil || !plan.BecomesRoot {
		t.Fatalf("plan=%+v err=%v", plan, err)
	}
	moved := Apply(f.nodes, plan)
	if err := Verify(moved); err != nil {
		t.Fatal(err)
	}
	urban, _ := NewIndex(moved).Get(f.ids["Urban"])
	if urban.RootUmbrellaID != f.ids["Subscriptions"] || urban.Depth != 1 {
		t.Fatalf("Urban = %+v", urban)
	}
	fixed := f.ids["Fixed"]
	plan, err = NewIndex(moved).PlanMove(f.ids["Subscriptions"], &fixed)
	if err != nil {
		t.Fatal(err)
	}
	back := Apply(moved, plan)
	for i := range back {
		if back[i].Path != f.nodes[i].Path || back[i].Depth != f.nodes[i].Depth || back[i].RootUmbrellaID != f.nodes[i].RootUmbrellaID {
			t.Fatalf("round trip changed %s", back[i].Name)
		}
	}
}

func TestPlanMoveRejectsCyclesAndInvalidTargets(t *testing.T) {
	f := newFixture(t)
	idx := NewIndex(f.nodes)
	ess, wm, food := f.ids["Essentials"], f.ids["W-Melon"], f.ids["Food"]
	if _, err := idx.PlanMove(ess, &wm); !errors.Is(err, ErrCycle) {
		t.Fatalf("move under descendant: %v", err)
	}
	if _, err := idx.PlanMove(food, &food); !errors.Is(err, ErrSelfParent) {
		t.Fatalf("self parent: %v", err)
	}
	missing := uuid.New()
	if _, err := idx.PlanMove(food, &missing); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing parent: %v", err)
	}
	if _, err := idx.PlanMove(missing, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing node: %v", err)
	}
	if p, err := idx.PlanMove(f.ids["Fruits"], &food); err != nil || !p.Noop {
		t.Fatalf("same parent must be a no-op: %+v %v", p, err)
	}
	// Archived target.
	nodes := append([]Node(nil), f.nodes...)
	for i := range nodes {
		if nodes[i].ID == f.ids["Clothes"] {
			nodes[i].Archived = true
		}
	}
	clothes := f.ids["Clothes"]
	if _, err := NewIndex(nodes).PlanMove(food, &clothes); !errors.Is(err, ErrArchivedParent) {
		t.Fatalf("archived parent: %v", err)
	}
}

func TestParentWalkCatchesCycleEvenWithStalePaths(t *testing.T) {
	// Paths claim siblings, but parent pointers form A -> B -> A.
	a, b := uuid.New(), uuid.New()
	nodes := []Node{
		{ID: a, ParentID: &b, Path: Label(a), RootUmbrellaID: a},
		{ID: b, ParentID: &a, Path: Label(b), RootUmbrellaID: b},
	}
	if err := Verify(nodes); err == nil {
		t.Fatal("Verify must reject the corrupt tree")
	}
	idx := NewIndex(nodes)
	if !idx.IsAncestor(a, b) || !idx.IsAncestor(b, a) {
		t.Fatal("IsAncestor must follow parent pointers")
	}
	if _, err := BuildTree(nodes, true); !errors.Is(err, ErrCorruptTree) {
		t.Fatalf("BuildTree: %v", err)
	}
}

func TestBuildTreeOrderingAndArchived(t *testing.T) {
	f := newFixture(t)
	nodes := append([]Node(nil), f.nodes...)
	for i := range nodes {
		switch nodes[i].Name {
		case "Misc":
			nodes[i].SortOrder = -1
		case "Food":
			nodes[i].Archived = true
		}
	}
	roots, err := BuildTree(nodes, false)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range roots {
		names = append(names, r.Name)
	}
	if strings.Join(names, ",") != "Misc,Essentials,Fixed" {
		t.Fatalf("root order = %v", names)
	}
	ess := roots[1]
	if len(ess.Children) != 1 || ess.Children[0].Name != "Drinks" {
		t.Fatalf("archived Food (and its subtree) must be hidden: %+v", ess.Children)
	}
	if ess.Children[0].EffectiveColor != "#22D3EE" {
		t.Fatal("own color overrides umbrella color")
	}
	all, _ := BuildTree(nodes, true)
	if len(all[1].Children) != 2 || all[1].Children[1].Children[0].Children[0].Name != "W-Melon" {
		t.Fatal("includeArchived must return the full tree")
	}
}

func TestRandomMovesPreserveInvariants(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 5))
	var nodes []Node
	for i := 0; i < 60; i++ {
		id := uuid.New()
		var parent *Node
		if len(nodes) > 0 && r.IntN(5) != 0 {
			parent = &nodes[r.IntN(len(nodes))]
		}
		n, err := NewChild(id, parent, fmt.Sprintf("n%d", i), color("#123456"))
		if err != nil {
			t.Fatal(err)
		}
		nodes = append(nodes, n)
	}
	for step := 0; step < 2000; step++ {
		idx := NewIndex(nodes)
		mv := nodes[r.IntN(len(nodes))].ID
		var target *uuid.UUID
		if r.IntN(6) != 0 {
			tid := nodes[r.IntN(len(nodes))].ID
			target = &tid
		}
		plan, err := idx.PlanMove(mv, target)
		wouldCycle := target != nil && idx.IsAncestor(mv, *target)
		switch {
		case wouldCycle && !(errors.Is(err, ErrCycle) || errors.Is(err, ErrSelfParent)):
			t.Fatalf("step %d: expected cycle rejection, got %v", step, err)
		case !wouldCycle && err != nil:
			t.Fatalf("step %d: unexpected error %v", step, err)
		case err == nil:
			nodes = Apply(nodes, plan)
			if err := Verify(nodes); err != nil {
				t.Fatalf("step %d: %v", step, err)
			}
		}
	}
	if _, err := BuildTree(nodes, true); err != nil {
		t.Fatal(err)
	}
}
