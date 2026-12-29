# Shuffle engine and validation

## Why a final arrangement can fit but still be unreachable

Two drives each have 100 GB free. A contains 20, 180 and 200 GB groups and B contains 100, 140 and 160 GB groups. Swap all six. Largest-first initially makes room for a big transfer but eventually has just 60 GB on A and 140 GB on B, with the 140 GB and 180 GB groups still waiting on the opposite sides. A cheaper-looking partial route can dead-end. The optimal complete solution copies 1,000 GB, including two extra transfers of the 100 GB folder. Each step requires space for the full copy before its source can be released.

## Architecture

```mermaid
flowchart LR
    UI[TypeScript editor] --> Worker[Local worker]
    Worker --> WASM[Go WebAssembly]
    CLI[Go CLI] --> Core
    WASM --> Core[Shared planner]
    Core --> Replay[Independent move replay]
    Replay --> Report[JSON result]
    Report --> Check[Browser replay check]
    Check --> UI
```

- **Direct path.** Every misplaced folder must move at least once. A complete direct plan attains this lower bound. Pins reserve capacity outside the movable search space.
- **A\*.** A state maps each folder to a drive. Each edge copies one whole folder. The cost is total copied size. The heuristic sums the sizes of misplaced folders. A move can reduce that sum by at most the edge cost. This makes the bound consistent. A secondary step-count bound breaks ties. Swapping the identities of equally sized folders with the same target leaves costs and legal moves unchanged. The visited key collapses those permutations. The concrete path retains IDs for replay.
- **Staging.** After proving the original space insufficient for a route, a minimax pass minimizes peak occupancy on a temporary volume. The solver then fixes that capacity and optimizes copy cost separately. This prevents a prefix with a lower peak but a higher cost from discarding a better overall solution.
- **Limits.** For up to 32 movable groups each exact pass has a 50,000-placement budget. If cost search runs out of room, bounded best-first search can still find a feasible path. Over 32, the solver tries alternative direct orders, repeated batches by size/source/destination, and up to eight seeded permutations when needed. It can leave cases unresolved, including some that need a temporary volume. A complete plan meeting the direct lower bound still proves optimality. The grouping approach can miss cheaper transfers between batches.
- **Replay.** An independent check starts at the user-supplied layout and rejects invalid IDs, pins, sizes, source locations, capacity, final positions and totals. A second check runs in TypeScript. An unresolved result is never permission to act.

## Repeated-folder stress test

Each case repeats the six-folder example with unique names and unchanged initial free space. The two releases were run using the same JSON inputs. Counts are distinct search keys recorded by the solver, including symmetric reductions in v0.2. They are not times.

| Folders | v0.1 keys and outcome | v0.2 keys and outcome | Moves | GB copied |
| ---: | --- | --- | ---: | ---: |
| 6 | 30 optimal | 29 optimal | 8 | 1,000 |
| 12 | 1,328 optimal | 163 optimal | 16 | 1,680 |
| 18 | 50,000 unresolved | 704 optimal | 24 | 2,520 |
| 24 | 50,000 unresolved | 2,179 optimal | 32 | 3,360 |
| 30 | 50,000 unresolved | 5,471 optimal | 40 | 4,200 |
| 60 | outside input limit | 163 template keys, feasible | 80 | 8,400 |
| 300 | outside input limit | 163 template keys, feasible | 400 | 42,000 |
| 1,020 | outside input limit | 163 template keys, feasible | 1,360 | 142,800 |

No row needed extra storage. Repeated batches reuse a small template. The last three results are upper bounds on copy cost and do not show performance on arbitrary large inputs.

## Separate checks

- **400 small final-capacity-valid layouts.** Direct largest-first solved 87 and the planner solved 112 more. A separate breadth-first search agreed on all outcomes, including 201 unreachable goals. The experiment excludes 2,848 draws with insufficient final capacity.
- **300 independent cost checks.** A separate named-folder solver checked minimum scratch and cost on small generated inputs. 121 needed no extra space, 6 needed staging and 173 were impossible.
- **192 mixed layouts.** Two simulated drives, 36, 96, 256 or 1,024 groups, 48 seeds per size. The generator constructs a valid one-move-per-folder route before shuffling the input. The original large-input strategy missed seed 15 at 96 groups. The final version solved 96 initial and 96 held-out layouts at the direct lower bound. This set is intentionally solvable and excludes necessary detours.
- **Browser.** Headless Chromium on Linux with networking disabled, 360–1,440 px viewport checks, manual input, metadata-only example scan, import, export, pinning, and playback. Native and WebAssembly JSON outputs matched across 11 cases. Browser widths are simulations. No live user migrations or physical device testing.

## Local profiling

Go 1.27.5 on Linux amd64, AMD EPYC 9V74, one Go execution thread, CPU and memory profiling enabled. One local benchmark run. Timings exclude directory scans, frontend rendering, process startup and actual transfers. Bytes per operation are cumulative allocations, not peak memory.

| Folders | Mean per plan | Allocated per plan |
| ---: | ---: | ---: |
| 6 | 37.4 µs | 8,056 B |
| 18 | 1.24 ms | 202,560 B |
| 30 | 18.85 ms | 1,844,071 B |
| 1,020 repeated | 4.88 ms | 909,112 B |

The larger repeated case uses batching, explaining the lower time. Profile samples across the suite attributed 13.8% of CPU directly to direct-order selection and 56.4% of allocation volume directly to graph search. The next optimization to measure is an ordered candidate index for moves. Results vary with the machine and layout.

## Reproduce from the project root

```sh
go build -o shuffle .
python3 test/stress.py ./shuffle
python3 test/mixed.py ./shuffle
go test -race -cover ./...
go test -run '^$' -bench Repeated -cpu=1 -benchtime=400ms -benchmem -cpuprofile=cpu.prof -memprofile=mem.prof
go tool pprof -top cpu.prof
go tool pprof -alloc_space -top mem.prof
python3 test/browser.py
python3 test/crosscheck.py
```

To run the comparison, supply the previous executable as an additional first argument to test/stress.py. The final argument must be the new build.
