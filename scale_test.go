//go:build !js

package main

import (
	"bytes"
	"fmt"
	"os"
	"testing"
)

func BenchmarkRepeated(b *testing.B) {
	for _, n := range []int{1, 3, 5, 170} {
		b.Run(fmt.Sprint(n*6), func(b *testing.B) {
			f, err := os.ReadFile("examples/01-studio.json")
			if err != nil {
				b.Fatal(err)
			}
			p, err := readLayout(bytes.NewReader(f))
			if err != nil {
				b.Fatal(err)
			}
			source := p.Folders
			p.Folders = nil
			for j := 0; j < n; j++ {
				for _, folder := range source {
					folder.ID += fmt.Sprint(j)
					p.Folders = append(p.Folders, folder)
				}
			}
			m, err := compileLayout(p)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				result := m.plan(true, stateLimit)
				if result.Status != "optimal" && result.Status != "feasible" {
					b.Fatalf("No plan for %d: %v", n*6, result.Reason)
				}
			}
		})
	}
}

func TestLargeDiverseRetry(t *testing.T) {
	data, err := os.ReadFile("test/fixtures/mixed96.json")
	if err != nil {
		t.Fatal(err)
	}
	p, err := readLayout(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	m, err := compileLayout(p)
	if err != nil {
		t.Fatal(err)
	}
	if m.orderedOrBatched(stateLimit).Status != "unknown" {
		t.Fatal("fixture no longer exercises retries")
	}
	r := m.plan(true, stateLimit)
	if r.Status != "optimal" || len(r.Moves) != 96 || r.Total != m.volume {
		t.Fatal(r.Status, r.Reason)
	}
	replay(t, p, r)
	// Every group must move but neither drive has space for even one copy.
	p = Layout{Drives: []Drive{{"A", 0}, {"B", 0}}}
	for i := 1; i <= 20; i++ {
		p.Folders = append(p.Folders, Folder{fmt.Sprint("x", i), int64(i), "A", "B", false}, Folder{fmt.Sprint("y", i), int64(i), "B", "A", false})
	}
	m, err = compileLayout(p)
	if err != nil {
		t.Fatal(err)
	}
	r = m.plan(true, stateLimit)
	if r.Status != "unknown" || r.Scratch != nil || len(r.Moves) != 0 {
		t.Fatal("no staging claim permitted", r)
	}
}
