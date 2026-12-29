package main

import (
	"container/heap"
	"fmt"
	"io"
	"math"
)

// The number of possible placements grows exponentially. Reaching this
// budget is inconclusive even if no route has been found so far.
const (
	stateLimit    = 50000
	fallbackLimit = 5000
	exactLimit    = 32
)

func solve(r io.Reader, mode string) (Result, error) {
	p, err := readLayout(r)
	if err != nil {
		return Result{}, err
	}
	m, err := compileLayout(p)
	if err != nil {
		return Result{}, err
	}
	switch mode {
	case "plan":
		return m.plan(false, stateLimit), nil
	case "scratch":
		return m.plan(true, stateLimit), nil
	default:
		return Result{}, fmt.Errorf("unknown planner mode %q", mode)
	}
}

func stopped(status, why string, states int) Result {
	return Result{Status: status, Reason: why, Moves: []Move{}, States: states}
}

func (m *problem) space(state string) []int64 {
	free := append([]int64(nil), m.capacity...)
	for i, f := range m.Folders {
		free[state[i]] -= f.Size
	}
	return free
}

func (m *problem) move(i int, src, dst byte) Move {
	f := m.Folders[i]
	return Move{f.ID, f.Size, m.Drives[src].ID, m.Drives[dst].ID}
}

// A direct plan moves each misplaced folder exactly once. If it works,
// it attains a lower bound on both copied units and number of moves.
func (m *problem) direct() (Result, bool) {
	return m.directOrder(largest)
}

type ordering int

const (
	largest ordering = iota
	smallest
	earliest
	latest
)

func (m *problem) directOrder(order ordering) (Result, bool) {
	state := []byte(m.initial)
	free := m.space(m.initial)
	out := Result{Status: "optimal", Moves: []Move{}}
	for {
		best := -1
		for i, f := range m.Folders {
			if state[i] == m.goal[i] || f.Size > free[m.goal[i]] {
				continue
			}
			if best < 0 || order == latest || order == largest && f.Size > m.Folders[best].Size || order == smallest && f.Size < m.Folders[best].Size {
				best = i
			}
		}
		if best < 0 {
			return out, string(state) == m.goal
		}
		from, to := state[best], m.goal[best]
		step := m.move(best, from, to)
		free[to] -= step.Size
		free[from] += step.Size
		state[best] = to
		out.Total += step.Size
		out.Moves = append(out.Moves, step)
	}
}

func (m *problem) plan(scratch bool, limit int) Result {
	for i, remaining := range m.space(m.goal) {
		if remaining < 0 {
			return stopped("infeasible", fmt.Sprintf("Drive %q needs %d more units for its final contents. Temporary space cannot fix this.", m.Drives[i].ID, -remaining), 0)
		}
	}
	// Exclude immovable entries from state keys. The input free amounts
	// already reserve their storage, so no space is released by doing this.
	active := m
	for _, f := range m.Folders {
		if f.Pinned {
			subset := Layout{Drives: m.Drives, Folders: []Folder{}}
			for _, item := range m.Folders {
				if !item.Pinned {
					subset.Folders = append(subset.Folders, item)
				}
			}
			var err error
			active, err = compileLayout(subset)
			if err != nil {
				return stopped("unknown", "Cannot reserve pinned folders.", 0)
			}
			break
		}
	}
	out := active.solveActive(scratch, limit)
	if out.Status == "optimal" || out.Status == "feasible" {
		if !m.verify(out) {
			return stopped("unknown", "Plan did not pass independent replay.", out.States)
		}
	}
	return out
}

// Recheck source labels, pins, space at every step, integer totals and
// final destinations against the original (uncompressed) manifest.
func (m *problem) verify(out Result) bool {
	free := make(map[string]int64, len(m.Drives)+1)
	for _, d := range m.Drives {
		free[d.ID] = d.Free
	}
	if out.Scratch != nil {
		if *out.Scratch < 0 {
			return false
		}
		free[scratchID] = *out.Scratch
	}
	folders := make(map[string]Folder, len(m.Folders))
	for _, f := range m.Folders {
		folders[f.ID] = f
	}
	var total int64
	for _, step := range out.Moves {
		f, ok := folders[step.Folder]
		if !ok || f.Pinned || f.From != step.From || step.From == step.To || f.Size != step.Size ||
			free[step.To] < step.Size || step.Size > math.MaxInt64-total {
			return false
		}
		free[step.To] -= step.Size
		free[step.From] += step.Size
		f.From = step.To
		folders[f.ID] = f
		total += step.Size
	}
	for _, f := range folders {
		if f.From != f.To {
			return false
		}
	}
	return total == out.Total
}

func (m *problem) solveActive(scratch bool, limit int) Result {
	out, ok := m.direct()
	if !ok {
		if len(m.Folders) > exactLimit {
			out = m.large(limit)
		} else {
			out = m.route(limit)
		}
	}
	if !scratch || out.Status == "unknown" {
		return out
	}
	if out.Status == "optimal" || out.Status == "feasible" {
		out.Scratch = new(int64)
		return out
	}

	// First minimize peak temporary occupancy. Then, fixing that capacity,
	// minimize copied bytes. A single lexicographic (peak, bytes) label
	// per state could discard a cheaper prefix before a later higher peak.
	tmp := *m
	tmp.Drives = append(append([]Drive(nil), m.Drives...), Drive{scratchID, m.volume})
	tmp.capacity = append(append([]int64(nil), m.capacity...), m.volume)
	first := tmp.search(peak, limit)
	first.States += out.States
	if first.Status != "optimal" {
		return first
	}
	minimum := *first.Scratch
	tmp.capacity[len(tmp.capacity)-1] = minimum
	tmp.Drives[len(tmp.Drives)-1].Free = minimum
	second := tmp.route(limit)
	second.States += first.States
	second.Scratch = &minimum
	// The minimax search already established one path. If the cost pass
	// hits its limit, that path is still a valid upper bound on copy cost.
	if second.Status == "unknown" && first.Moves != nil {
		first.Status = "feasible"
		first.Reason = "Minimum temporary capacity proved. Copy cost is an upper bound."
		first.States = second.States
		return first
	}
	return second
}

// Try one bounded closest-to-goal search after A* exhausts its budget.
// This search can produce a route but never certifies its optimality.
func (m *problem) route(limit int) Result {
	exact := m.search(astar, limit)
	if exact.Status != "unknown" {
		return exact
	}
	budget := fallbackLimit
	if limit < budget {
		budget = limit
	}
	attempt := m.search(greedy, budget)
	if attempt.Status == "feasible" {
		attempt.States += exact.States
		return attempt
	}
	exact.States += attempt.States
	return exact
}

type searchMode int

const (
	astar searchMode = iota
	peak
	greedy
)

type node struct {
	state          string // concrete arrangement, retaining original folder identity
	cost           int64
	steps, index   int
	rank           uint64
	estimatedSteps int
	prev           *node
	moved          int
}

type queue []*node

func (q queue) Len() int { return len(q) }
func (q queue) Less(i, j int) bool {
	a, b := q[i], q[j]
	if a.rank != b.rank {
		return a.rank < b.rank
	}
	if a.estimatedSteps != b.estimatedSteps {
		return a.estimatedSteps < b.estimatedSteps
	}
	if a.cost != b.cost {
		return a.cost > b.cost
	}
	return a.state < b.state
}
func (q queue) Swap(i, j int) {
	q[i], q[j] = q[j], q[i]
	q[i].index, q[j].index = i, j
}
func (q *queue) Push(v any) {
	n := v.(*node)
	n.index = len(*q)
	*q = append(*q, n)
}
func (q *queue) Pop() any {
	l := len(*q) - 1
	n := (*q)[l]
	(*q)[l] = nil
	*q = (*q)[:l]
	n.index = -1
	return n
}

// Every misplaced folder must be copied at least once. One edge removes
// at most its own size and one step from this bound, so the A* heuristic
// is consistent for both copied bytes and the secondary move count.
// rank fits uint64 because both cost and the volume are at most MaxInt64.
func (m *problem) priority(n *node, mode searchMode) {
	n.rank = uint64(n.cost)
	n.estimatedSteps = n.steps
	if mode == peak {
		return
	}
	if mode == greedy {
		n.rank = 0
	}
	for i, f := range m.Folders {
		if n.state[i] != m.goal[i] {
			n.rank += uint64(f.Size)
			n.estimatedSteps++
		}
	}
}

// Unpinned folders of equal size headed to the same drive are interchangeable
// regardless of their starting locations. Only keys collapse these permutations.
// The winning concrete path is reconstructed using actual ID-bearing positions.
type symmetry struct {
	classes [][]int
	classOf [exactLimit]int
}

func (m *problem) groups() symmetry {
	var g symmetry
	type signature struct {
		size int64
		to   byte
	}
	seen := map[signature]int{}
	for i, f := range m.Folders {
		k := signature{f.Size, m.goal[i]}
		id, exists := seen[k]
		if !exists {
			id = len(g.classes)
			seen[k] = id
			g.classes = append(g.classes, nil)
		}
		g.classes[id] = append(g.classes[id], i)
		g.classOf[i] = id
	}
	return g
}

func (g symmetry) key(state []byte) string {
	var buf [exactLimit]byte
	copy(buf[:], state)
	for _, group := range g.classes {
		for i := 1; i < len(group); i++ {
			v := buf[group[i]]
			j := i
			for j > 0 && buf[group[j-1]] > v {
				buf[group[j]] = buf[group[j-1]]
				j--
			}
			buf[group[j]] = v
		}
	}
	return string(buf[:len(state)])
}

func (m *problem) result(n *node, mode searchMode, count int) Result {
	out := Result{Status: "optimal", States: count, Moves: make([]Move, n.steps)}
	if mode == peak {
		used := n.cost
		out.Scratch = &used
	}
	if mode == greedy {
		out.Status = "feasible"
		out.Reason = "Search limit reached. This replayed route fits, but a cheaper sequence may exist."
	}
	for n.prev != nil {
		i := n.moved
		step := m.move(i, n.prev.state[i], n.state[i])
		if step.Size > math.MaxInt64-out.Total {
			// Peak occupancy is still valid if this particular staging
			// path exceeds the supported range for total bytes.
			out.Moves = nil
			out.Total = 0
			return out
		}
		out.Moves[n.steps-1] = step
		out.Total += step.Size
		n = n.prev
	}
	return out
}

func (m *problem) search(mode searchMode, limit int) Result {
	groups := m.groups()
	root := &node{state: m.initial}
	m.priority(root, mode)
	seen := map[string]*node{groups.key([]byte(root.state)): root}
	q := queue{root}
	overflow := false
	for len(q) > 0 {
		u := heap.Pop(&q).(*node)
		if u.state == m.goal {
			return m.result(u, mode, len(seen))
		}
		free := m.space(u.state)
		state := []byte(u.state)
		var usedSources [exactLimit]uint32
		for i, f := range m.Folders {
			src := state[i]
			class := groups.classOf[i]
			bit := uint32(1) << src
			if usedSources[class]&bit != 0 {
				continue
			}
			usedSources[class] |= bit
			for d, available := range free {
				if byte(d) == src || available < f.Size {
					continue
				}
				cost := u.cost
				if mode == peak {
					if d == len(free)-1 {
						used := m.capacity[d] - available + f.Size
						if used > cost {
							cost = used
						}
					}
				} else {
					if f.Size > math.MaxInt64-cost {
						overflow = true
						continue
					}
					cost += f.Size
				}
				state[i] = byte(d)
				key := groups.key(state)
				v := seen[key]
				if v == nil {
					if len(seen) >= limit {
						return stopped("unknown", fmt.Sprintf("Search reached %d distinct placements. Group folders or pin more of them to reduce the search.", limit), len(seen))
					}
					v = &node{state: string(state), cost: cost, steps: u.steps + 1, prev: u, moved: i}
					m.priority(v, mode)
					seen[key] = v
					heap.Push(&q, v)
				} else if v.index >= 0 && (cost < v.cost || cost == v.cost && u.steps+1 < v.steps) {
					// Only open nodes may be relabeled. They have no
					// descendants yet, so replacing IDs is safe.
					v.cost, v.steps, v.prev, v.moved = cost, u.steps+1, u, i
					v.state = string(state)
					m.priority(v, mode)
					heap.Fix(&q, v.index)
				}
				state[i] = src
			}
		}
	}
	if overflow {
		return stopped("unknown", "Copy cost exceeds the signed 64-bit range. Use larger exact units.", len(seen))
	}
	return stopped("infeasible", "No sequence of whole-folder copies fits the available space and pinned folders. Try scratch mode or smaller groups.", len(seen))
}
