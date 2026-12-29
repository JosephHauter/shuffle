//go:build !js

package main

import (
	"fmt"
	"math/rand"
	"testing"
)

// Compare against an independent breadth-first search over all small placements.
// This checks reachability, not the minimum cost (checked in the fixed fixtures).
func reachable(p Layout) bool {
	index := map[string]byte{}
	for i, d := range p.Drives {
		index[d.ID] = byte(i)
	}
	start, goal := make([]byte, len(p.Folders)), make([]byte, len(p.Folders))
	for i, f := range p.Folders {
		start[i] = index[f.From]
		goal[i] = index[f.To]
	}
	q := []string{string(start)}
	seen := map[string]bool{string(start): true}
	for len(q) > 0 {
		state := q[0]
		q = q[1:]
		if state == string(goal) {
			return true
		}
		free := make([]int64, len(p.Drives))
		for i, d := range p.Drives {
			free[i] = d.Free
		}
		for i, f := range p.Folders {
			free[start[i]] += f.Size
			free[state[i]] -= f.Size
		}
		for i, f := range p.Folders {
			if f.Pinned {
				continue
			}
			for d, v := range free {
				if v < f.Size || byte(d) == state[i] {
					continue
				}
				next := []byte(state)
				next[i] = byte(d)
				k := string(next)
				if !seen[k] {
					seen[k] = true
					q = append(q, k)
				}
			}
		}
	}
	return false
}

func TestExperiment(t *testing.T) {
	rng := rand.New(rand.NewSource(2718))
	var impossible, direct, extra, noPath, detour int
	for n := 0; direct+extra+noPath < 400 && n < 50000; n++ {
		p := Layout{}
		for _, d := range []string{"A", "B", "C"} {
			p.Drives = append(p.Drives, Drive{d, int64(10 + rng.Intn(41))})
		}
		for j := 0; j < 6; j++ {
			start := j / 2
			dest := (start + 1 + rng.Intn(2)) % 3
			p.Folders = append(p.Folders, Folder{fmt.Sprintf("f%d", j), int64(10 + rng.Intn(90)), p.Drives[start].ID, p.Drives[dest].ID, false})
		}
		m, err := compileLayout(p)
		if err != nil {
			t.Fatal(err)
		}
		fits := true
		for _, v := range m.space(m.goal) {
			if v < 0 {
				fits = false
			}
		}
		if !fits {
			impossible++
			continue
		}
		_, greedy := m.direct()
		out := m.plan(false, stateLimit)
		if out.Status == "unknown" || reachable(p) != (out.Status == "optimal") {
			t.Fatalf("disagreement at case %d: %+v", n, out)
		}
		if out.Status != "optimal" {
			noPath++
			continue
		}
		replay(t, p, out)
		if greedy {
			direct++
		} else {
			extra++
			if out.Total > m.volume {
				detour++
			}
		}
	}
	if direct+extra+noPath != 400 {
		t.Fatal("insufficient capacity-valid fixtures")
	}
	t.Logf("400 capacity-valid layouts: %d additional layouts skipped for final capacity, %d direct, %d extra (%d detours), %d unreachable", impossible, direct, extra, detour, noPath)
}
