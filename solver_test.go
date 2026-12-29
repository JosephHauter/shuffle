//go:build !js

package main

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
)

// Replay using IDs and the original manifest, independently of graph internals.
func replay(t *testing.T, p Layout, r Result) {
	t.Helper()
	where := map[string]Folder{}
	space := map[string]int64{}
	for _, f := range p.Folders {
		where[f.ID] = f
	}
	for _, d := range p.Drives {
		space[d.ID] = d.Free
	}
	if r.Scratch != nil {
		space[scratchID] = *r.Scratch
	}
	var copied int64
	for i, m := range r.Moves {
		f, ok := where[m.Folder]
		if !ok || f.Pinned || f.From != m.From || f.Size != m.Size || m.From == m.To || space[m.To] < m.Size {
			t.Fatalf("invalid transfer at move %d: %+v", i, m)
		}
		space[m.To] -= m.Size
		space[m.From] += m.Size
		f.From = m.To
		where[m.Folder] = f
		copied += m.Size
	}
	if copied != r.Total {
		t.Fatalf("copied %d, reported %d", copied, r.Total)
	}
	for _, f := range where {
		if f.From != f.To {
			t.Fatalf("wrong final position: %+v", f)
		}
	}
}

func fixture(t *testing.T, name string) *problem {
	t.Helper()
	data, err := os.ReadFile("examples/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	p, err := readLayout(strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	m, err := compileLayout(p)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestScratchAndReplay(t *testing.T) {
	for _, tc := range []struct {
		name           string
		total, scratch int64
		steps          int
	}{
		{"01-studio", 1000, 0, 8},
		{"02-whole", 1600, 500, 3},
		{"03-parts", 1100, 0, 11},
		{"04-retire", 900, 0, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := fixture(t, tc.name)
			plan := m.plan(true, stateLimit)
			if plan.Status != "optimal" || plan.Total != tc.total || len(plan.Moves) != tc.steps || plan.Scratch == nil || *plan.Scratch != tc.scratch {
				t.Fatalf("unexpected result: %+v", plan)
			}
			replay(t, m.Layout, plan)
			if !reflect.DeepEqual(plan, m.plan(true, stateLimit)) {
				t.Fatal("plan changed on repeat")
			}
		})
	}
}

func TestGreedyDeadEndAndBudget(t *testing.T) {
	m := fixture(t, "01-studio")
	if _, success := m.direct(); success {
		t.Fatal("expected failed direct ordering")
	}
	if result := m.plan(false, 1); result.Status != "unknown" || len(result.Moves) > 0 {
		t.Fatalf("budget exhaustion: %+v", result)
	}
	result := m.plan(false, stateLimit)
	n := 0
	for _, move := range result.Moves {
		if move.Folder == "Audio" {
			n++
		}
	}
	if n != 3 {
		t.Fatal("expected temporary return of Audio")
	}
	replay(t, m.Layout, result)
}

func TestTemporarySpaceBoundary(t *testing.T) {
	original := fixture(t, "02-whole")
	if r := original.plan(false, stateLimit); r.Status != "infeasible" {
		t.Fatalf("unexpected: %+v", r)
	}
	for _, size := range []int64{499, 500} {
		p := original.Layout
		p.Drives = append(p.Drives, Drive{"C", size})
		m, err := compileLayout(p)
		if err != nil {
			t.Fatal(err)
		}
		r := m.plan(false, stateLimit)
		if size == 499 && r.Status != "infeasible" {
			t.Errorf("499 unexpectedly worked: %+v", r)
		}
		if size == 500 {
			if r.Status != "optimal" || r.Total != 1600 {
				t.Fatalf("unexpected plan: %+v", r)
			}
			replay(t, p, r)
		}
	}
}

func TestInvalidLayout(t *testing.T) {
	for _, input := range []string{
		`{}`, `{"drives":[{"id":"A"}],"folders":[]}`,
		`{"drives":[{"id":"A","free":0}],"folders":null}`,
		`{"drives":[{"id":"A","free":-1}],"folders":[]}`,
		`{"drives":[{"id":"__scratch__","free":0}],"folders":[]}`,
		`{"drives":[{"id":"A","free":0},{"id":"A","free":1}],"folders":[]}`,
		`{"drives":[{"id":"A","free":0}],"folders":[{"id":"x","size":1,"from":"A","to":"B"}]}`,
		`{"drives":[{"id":"A","free":0}],"folders":[{"id":"x","size":0,"from":"A","to":"A"}]}`,
		`{"drives":[{"id":"A","free":0}],"folders":[],"noise":1}`,
		`{"drives":[{"id":"A","free":0}],"folders":[]}{}`,
	} {
		if _, err := solve(strings.NewReader(input), "plan"); err == nil {
			t.Errorf("accepted %s", input)
		}
	}
	p := fixture(t, "01-studio").Layout
	p.Folders[0].Pinned = true
	if _, err := compileLayout(p); err == nil {
		t.Fatal("invalid pinned destination")
	}
	p.Folders[0].Pinned = false
	p.Folders[0].Size = math.MaxInt64
	if _, err := compileLayout(p); err == nil {
		t.Fatal("capacity overflow")
	}
}

func TestImpossibleTarget(t *testing.T) {
	p := fixture(t, "02-whole").Layout
	p.Drives[0].Free = 90
	m, err := compileLayout(p)
	if err != nil {
		t.Fatal(err)
	}
	r := m.plan(true, stateLimit)
	if r.Status != "infeasible" || r.Scratch != nil || !strings.Contains(r.Reason, "10 more") {
		t.Fatalf("unexpected result: %+v", r)
	}
}

func TestCLI(t *testing.T) {
	var output strings.Builder
	input := `{"drives":[{"id":"A","free":0}],"folders":[]}`
	if err := run([]string{"plan", "-"}, strings.NewReader(input), &output); err != nil {
		t.Fatal(err)
	}
	var r Result
	if err := json.Unmarshal([]byte(output.String()), &r); err != nil || r.Status != "optimal" || r.Moves == nil || len(r.Moves) != 0 {
		t.Fatalf("invalid no-op result: %v %s", err, output.String())
	}
	if err := run([]string{"move", "."}, nil, &output); err == nil {
		t.Fatal("unexpected mutation command")
	}
}

func BenchmarkStudio(b *testing.B) {
	data, err := os.ReadFile("examples/01-studio.json")
	if err != nil {
		b.Fatal(err)
	}
	p, err := readLayout(strings.NewReader(string(data)))
	if err != nil {
		b.Fatal(err)
	}
	m, err := compileLayout(p)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if r := m.plan(false, stateLimit); r.Total != 1000 {
			b.Fatal("unexpected cost")
		}
	}
}

func TestPinnedFolderForbidsStaging(t *testing.T) {
	// C could stage a 4-unit folder only by evacuating its resident
	// 1-unit folder. A and B each have one spare unit.
	p := Layout{
		Drives: []Drive{{"A", 1}, {"B", 1}, {"C", 3}},
		Folders: []Folder{
			{"a", 4, "A", "B", false},
			{"b", 4, "B", "A", false},
			{"c", 1, "C", "C", true},
		},
	}
	m, err := compileLayout(p)
	if err != nil {
		t.Fatal(err)
	}
	if result := m.plan(false, stateLimit); result.Status != "infeasible" {
		t.Fatalf("moved pinned folder: %+v", result)
	}
	p.Folders[2].Pinned = false
	m, err = compileLayout(p)
	if err != nil {
		t.Fatal(err)
	}
	result := m.plan(false, stateLimit)
	if result.Status != "optimal" || result.Total != 14 {
		t.Fatalf("unexpected plan: %+v", result)
	}
	replay(t, p, result)
}
