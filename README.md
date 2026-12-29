# Shuffle · 0.2.0

Plan whole-folder moves across nearly full drives. Shuffle checks free space before every copy and shows when a temporary move can unlock a swap. It never moves or deletes your files.

**[Try the interactive demo](https://josephhauter.vercel.app/shuffle.html)** · [Download for offline use](https://raw.githubusercontent.com/JosephHauter/shuffle/main/dist/Shuffle.html) · [Read the case study](https://josephhauter.vercel.app/projects/shuffle)

![Shuffle showing the studio swap and its eight-step route](docs/preview.png)

**The six-folder puzzle** · Two drives are 80% full. Their contents should trade places. No ordering of six direct moves works. Shuffle finds an eight-move route with zero extra storage.

[Algorithm and benchmarks](docs/ENGINEERING.md) · [Command-line guide](docs/CLI.md) · [MIT license](LICENSE)

## Try it

Open **dist/Shuffle.html** as a file in a current desktop browser with JavaScript and WebAssembly. No server is needed. The distribution includes the Go engine, interface, fonts and notices. The web demo was tested offline in Chromium on Linux.

1. Try **Studio swap**. Pick **Largest first** and click its final move. The remaining two folders cannot go straight to their destinations.
2. Pick **Optimized** and press Play. During the sequence Audio temporarily returns to drive B. This lets Renders leave B and creates enough room for Exports. Click any row for its resulting layout.
3. Pick **Whole projects**. Compare the cost of treating 500 GB and 600 GB as indivisible folders with **Split projects**, where each contains independent 100 GB groups.
4. Open **Edit layout** and **Start empty**. Use unique labels, integer sizes and free space after setting aside headroom. Enter a destination for each folder. A pin prohibits even a temporary relocation.
5. **Export → Full report** saves a local JSON copy with both strategies, labels, unit and input. **Edit layout → Import JSON** recomputes a saved plan. A layout-only file uses the selected unit. Session state is lost when you reload.

| Example | Minimum extra space | Amount copied | Moves |
| --- | ---: | ---: | ---: |
| Studio swap | 0 GB | 1,000 GB | 8 |
| Whole projects | 500 GB | 1,600 GB | 3 |
| Split projects | 0 GB | 1,100 GB | 11 |
| Retire a drive | 0 GB | 900 GB | 2 |

## Use your own sizes

Each drive represents an independent storage pool. The bar shows tracked contents plus usable free space, excluding unrelated data. Never treat two partitions with shared capacity as independent storage. Only include non-overlapping folders. Unlisted files remain fixed. Use a separate backup before any manual move.

- For the browser, choose **B** before entering values for exact logical bytes. **Folder** selects one directory on your device. The browser may say “Upload” in its chooser. The app groups the browser's file list by the first child under that directory, using paths and sizes in memory. It sends no network requests. Browser listings may miss entries and empty folders. On systems without folder selection, enter values or use a CLI scan.
- **JSON** beside a drive appends an inventory from the command below. The two import methods initially leave items on their original drive. Set destinations before calculating. Start over to replace a scan. Never import the same folder twice.
- The unit selector relabels the input. It does not convert existing numbers. MB and GB are decimal. Scan sizes round up per group in those units. Rounding may overstate space released at the source. Bytes avoid this. The display may abbreviate large byte counts. Export preserves integers.
- Names in exports can be sensitive. Only use fictional or anonymized layouts for sharing. No scan infers a backup, drive identity, physical allocation, snapshot usage, or usable free space. Verify those independently.

## Command line

From the source folder with Go installed (tested with Go 1.27.5):

```sh
go build -buildvcs=false -o shuffle .
./shuffle plan examples/01-studio.json
./shuffle scratch examples/02-whole.json
./shuffle scan examples
```

On Windows build with -o shuffle.exe and use .\shuffle.exe instead. Use **scan** only on directories you own and choose. Save the output outside the directory being scanned. By default labels are anonymous. Use **scan --names DIR** to include actual child names. The scanner reads metadata and reports immediate children, counting nested logical bytes. It skips symbolic links and special files. Linux and macOS report potential sparse paths, hard links and skip detectable changes of device ID. Other platforms cannot make those additional checks. Use a stable tree and check skipped paths and warnings.

**plan** uses only listed drives. **scratch** first attempts that plan, then searches for the minimum capacity of one extra, initially empty drive and minimizes copying at that capacity. Its reserved ID is `__scratch__` (shown as Temp). Use - for JSON on standard input. All sizes use the same integer unit. Input example:

```json
{"drives":[{"id":"A","free":100},{"id":"B","free":100}],
 "folders":[{"id":"Photos","size":50,"from":"A","to":"B"}]}
```

The optional pinned flag requires matching source and target. Inspect status in the JSON output. Invalid input fails the process. A valid request can return optimal, feasible (verified but potentially costlier), infeasible or unknown. Unknown is inconclusive. The comparison strategy can also report stuck.

## How it works

The TypeScript interface runs a Go WebAssembly worker in the browser. No backend, database or installation is required. Both the CLI and browser use the same solver.

Each state encodes one drive index per folder. An edge moves one complete folder after the destination has room for it. The model then releases its source space. No parallel transfers, partial files, deleting duplicates or automatic splitting. The objective is copied size. Elapsed time is outside the model.

A largest-first direct solution attains the lower bound. When that strategy stalls, A* searches placements with a lower bound on remaining copy cost and groups interchangeable states. Larger layouts use alternative move orders and repeated batches. Scratch mode first minimizes peak temporary occupancy, then runs a separate shortest path search under that capacity. If the final contents alone exceed a drive's capacity, staging cannot help.

Input limits are 16 drives, 1,024 groups and 1 MiB of layout JSON. Browser values must also fit safe integer arithmetic. Exact search has a 50,000-placement cap per pass and applies to at most 32 movable groups. Above that threshold, bounded planning can return unknown even when a route exists. Group or pin items if the result is unknown. A feasible simulation is not a guarantee of a safe physical transfer. The program has no command to move or delete files.

## Verify and rebuild

```sh
go test -buildvcs=false -count=1 -cover ./...
go vet -buildvcs=false ./...
go test -buildvcs=false -run TestExperiment -v
go test -buildvcs=false -bench Studio -benchmem
python3 build.py
python3 test/browser.py
```

The browser build uses Python 3.9+, Go 1.24+ with lib/wasm/wasm_exec.js and TypeScript tsc 5.9.3 on PATH. The optional browser test uses Python Playwright with installed Chromium, or BROWSER_BIN pointing to its executable. No npm packages are used at runtime.

The reproducible experiment (seed 2718) samples six whole folders on three simulated drives. Of the first 400 generated cases with sufficient final capacity, largest-first completed 87, the optimizer found another 112 and 201 had no path. An independent breadth-first search checked reachability. Another 2,848 cases with impossible final capacities were excluded. These are constructed stress cases, not estimates of real-user benefit. Separate fixture tests verify costs, minimum scratch, pins, limits, and valid replay.

## Distribution

Run `python3 release.py` to build unsigned CLI archives for Apple Silicon, Intel Mac, Windows x64 and Linux x64. Local runtime tests covered Linux. Cross-compilation alone does not verify runtime behavior on macOS or Windows.

Shuffle is an AI-assisted project released under the MIT license. Fonts and the Go runtime retain their notices under About & licenses. The application collects no telemetry.
