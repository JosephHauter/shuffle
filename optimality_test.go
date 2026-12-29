//go:build !js

package main

import (
	"fmt"
	"math/rand"
	"testing"
)

// Independent label-correcting search on named folders. No heap, A*
// estimate, exchangeability rule, greedy shortcut or optimized state encoding.
func referenceCost(p Layout, scratch int64) (int64, bool) {
	const side = "side"
	capacity := map[string]int64{side: scratch}
	for _, d := range p.Drives {
		capacity[d.ID] = d.Free
	}
	var start, goal [4]string
	for i, f := range p.Folders {
		start[i] = f.From
		goal[i] = f.To
		capacity[f.From] += f.Size
	}
	distance := map[[4]string]int64{start: 0}
	todo := [][4]string{start}
	for len(todo) > 0 {
		current := todo[0]
		todo = todo[1:]
		for i, f := range p.Folders {
			if f.Pinned {
				continue
			}
			for dest, room := range capacity {
				if dest == current[i] {
					continue
				}
				for j, g := range p.Folders {
					if current[j] == dest {
						room -= g.Size
					}
				}
				if room < f.Size {
					continue
				}
				next := current
				next[i] = dest
				amount := distance[current] + f.Size
				if prev, known := distance[next]; !known || amount < prev {
					distance[next] = amount
					todo = append(todo, next)
				}
			}
		}
	}
	cost, ok := distance[goal]
	return cost, ok
}

func TestIndependentCosts(t *testing.T) {
	rng := rand.New(rand.NewSource(2026))
	var direct, staged, impossible int
	for n := 0; n < 300; n++ {
		p := Layout{}
		for d := 0; d < 2+n%2; d++ {
			p.Drives = append(p.Drives, Drive{fmt.Sprint(d), int64(rng.Intn(5))})
		}
		drive := func() string { return p.Drives[rng.Intn(len(p.Drives))].ID }
		var volume int64
		for i := 0; i < 4; i++ {
			f := Folder{fmt.Sprint(i), int64(1 + rng.Intn(4)), drive(), drive(), false}
			if rng.Intn(10) == 0 {
				f.Pinned = true
				f.To = f.From
			}
			volume += f.Size
			p.Folders = append(p.Folders, f)
		}
		m, err := compileLayout(p)
		if err != nil {
			t.Fatal(err)
		}
		var cost, minimum int64
		var ok bool
		// Linear scan of *every* scratch size, independently recomputing
		// the true minimum cost under each candidate capacity.
		for minimum = 0; minimum <= volume; minimum++ {
			cost, ok = referenceCost(p, minimum)
			if ok {
				break
			}
		}
		plain, staging := m.plan(false, stateLimit), m.plan(true, stateLimit)
		if !ok {
			impossible++
			if plain.Status != "infeasible" || staging.Status != "infeasible" {
				t.Fatalf("case %d expected infeasible: %+v", n, p)
			}
			continue
		}
		if minimum == 0 {
			direct++
			if plain.Status != "optimal" || plain.Total != cost {
				t.Fatalf("case %d plain cost: %+v want %d", n, plain, cost)
			}
			replay(t, p, plain)
		} else {
			staged++
			if plain.Status != "infeasible" {
				t.Fatalf("case %d missing scratch: %+v", n, p)
			}
		}
		if staging.Status != "optimal" || staging.Total != cost || staging.Scratch == nil || *staging.Scratch != minimum {
			t.Fatalf("case %d %+v: %+v want scratch %d, cost %d", n, p, staging, minimum, cost)
		}
		replay(t, p, staging)
	}
	if direct*staged*impossible == 0 {
		t.Fatal("expected all outcome types")
	}
	t.Logf("300 generated cases: %d no scratch, %d require staging, %d impossible", direct, staged, impossible)
}

func TestRepeatedTransfers(t *testing.T) {
	studio := fixture(t, "01-studio")
	for _, tc := range []struct {
		times  int
		total  int64
		status string
	}{
		{1, 1000, "optimal"}, {2, 1680, "optimal"}, {3, 2520, "optimal"}, {4, 3360, "optimal"}, {5, 4200, "optimal"}, {170, 142800, "feasible"},
	} {
		p := Layout{Drives: studio.Drives}
		for i := 0; i < tc.times; i++ {
			for _, f := range studio.Folders {
				f.ID += fmt.Sprint(i)
				p.Folders = append(p.Folders, f)
			}
		}
		m, err := compileLayout(p)
		if err != nil {
			t.Fatal(err)
		}
		out := m.plan(true, stateLimit)
		if out.Status != tc.status || out.Total != tc.total || out.Scratch == nil || *out.Scratch != 0 {
			t.Fatalf("repeat %d: %s, cost %d", tc.times, out.Status, out.Total)
		}
		replay(t, p, out)
		out.Moves[0].Size++
		if m.verify(out) {
			t.Fatal("accepted a corrupted plan")
		}
	}
}

func TestLargeLayoutCap(t *testing.T) {
	p := Layout{Drives: []Drive{{"a", 0}, {"b", 1024}}}
	for i := 0; i < 1024; i++ {
		p.Folders = append(p.Folders, Folder{fmt.Sprint(i), 1, "a", "b", false})
	}
	m, err := compileLayout(p)
	if err != nil {
		t.Fatal(err)
	}
	r := m.plan(false, stateLimit)
	if r.Status != "optimal" || r.Total != 1024 || r.States != 0 {
		t.Fatal("large direct lower bound")
	}
	replay(t, p, r)
	p.Folders = append(p.Folders, Folder{"too many", 1, "a", "b", false})
	if _, err := compileLayout(p); err == nil {
		t.Fatal("expected size rejection")
	}
}

func TestBudgetFallback(t *testing.T) {
	m := fixture(t, "01-studio")
	for limit := 1; limit < 29; limit++ {
		out := m.plan(true, limit)
		if out.Status == "feasible" {
			if out.Scratch == nil || *out.Scratch != 0 || out.Reason == "" {
				t.Fatalf("unexplained fallback %+v", out)
			}
			replay(t, m.Layout, out)
			return
		}
		if out.Status != "unknown" || out.Scratch != nil {
			t.Fatalf("inconclusive scratch claim: %+v", out)
		}
	}
	t.Fatal("expected a feasible fallback for at least one budget")
}
