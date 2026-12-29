package main

import (
	"math"
	"math/rand"
)

// Large layouts bypass the exponential graph. Each successful direct order
// still reaches the lower bound. A failed order says nothing about feasibility.
func (m *problem) large(limit int) Result {
	out := m.orderedOrBatched(limit)
	if out.Status != "unknown" {
		return out
	}
	// Retry with stable permutations only when the normal orders and batching
	// failed. Recompile each permutation to keep folder IDs and indices aligned.
	rng := rand.New(rand.NewSource(773))
	p := Layout{Drives: m.Drives, Folders: append([]Folder(nil), m.Folders...)}
	for attempt := 0; attempt < 8; attempt++ {
		rng.Shuffle(len(p.Folders), func(i, j int) { p.Folders[i], p.Folders[j] = p.Folders[j], p.Folders[i] })
		trial, err := compileLayout(p)
		if err != nil {
			return out
		}
		if r, ok := trial.directOrder(earliest); ok {
			return r
		}
	}
	return out
}

func (m *problem) orderedOrBatched(limit int) Result {
	for _, order := range []ordering{smallest, earliest, latest} {
		if result, ok := m.directOrder(order); ok {
			return result
		}
	}
	unresolved := stopped("unknown", "More than 32 movable groups. Direct orders and bounded batching found no route. Group or pin more folders.", 0)
	type key struct {
		size     int64
		from, to string
	}
	var buckets [][]Folder
	classes := map[key]int{}
	for _, f := range m.Folders {
		if f.From == f.To {
			continue
		}
		k := key{f.Size, f.From, f.To}
		idx, ok := classes[k]
		if !ok {
			idx = len(buckets)
			classes[k] = idx
			buckets = append(buckets, nil)
		}
		buckets[idx] = append(buckets[idx], f)
	}
	// Divide repeated transfers into identical batches using the greatest
	// common divisor of class counts. For example 120 X and 180 Y yield
	// 60 batches, each with 2 X and 3 Y. Solve just one template.
	repeats := 0
	for _, items := range buckets {
		for n := len(items); n != 0; {
			repeats, n = n, repeats%n
		}
	}
	if repeats == 0 {
		return unresolved
	}
	// Pair templates if possible: a staging detour in one batch may
	// unlock direct moves in the next. Limit paired solves to 12 groups.
	active := 0
	for _, bucket := range buckets {
		active += len(bucket)
	}
	if repeats%2 == 0 && 2*(active/repeats) <= 12 {
		repeats /= 2
	}
	one := Layout{Drives: append([]Drive(nil), m.Drives...)}
	// The same transfer class has different IDs on successive batches.
	ids := map[string][]Folder{}
	for _, items := range buckets {
		width := len(items) / repeats
		for i := 0; i < width; i++ {
			f := items[i*repeats]
			one.Folders = append(one.Folders, f)
			ids[f.ID] = items[i*repeats : (i+1)*repeats]
		}
	}
	if len(one.Folders) > exactLimit {
		return unresolved
	}
	// Space changes linearly from batch to batch. Use the least starting
	// space of any batch on each drive. This bound can be conservative.
	final := m.space(m.goal)
	for i, d := range one.Drives {
		if final[i] < d.Free {
			one.Drives[i].Free = final[i] + (d.Free-final[i])/int64(repeats)
		}
	}
	batch, err := compileLayout(one)
	if err != nil {
		return unresolved
	}
	plan := batch.plan(false, limit)
	unresolved.States = plan.States
	if (plan.Status != "optimal" && plan.Status != "feasible") || plan.Total > math.MaxInt64/int64(repeats) {
		return unresolved
	}
	// Keep the size of generated reports bounded, even if a template
	// needs a long detour repeated many times.
	if len(plan.Moves) > stateLimit/repeats {
		return unresolved
	}
	out := Result{Status: "feasible", Reason: "A bounded group plan fits. A cheaper interleaving may exist.", States: plan.States, Total: plan.Total * int64(repeats)}
	for i := 0; i < repeats; i++ {
		for _, step := range plan.Moves {
			step.Folder = ids[step.Folder][i].ID
			out.Moves = append(out.Moves, step)
		}
	}
	if len(out.Moves) == len(one.Folders)*repeats {
		out.Status = "optimal"
		out.Reason = ""
	}
	return out
}
