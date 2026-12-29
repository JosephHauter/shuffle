# Shuffle command line
Choose the build for your architecture. Packages are unsigned. If your operating system blocks a binary, build from the Go source instead. Only the Linux x86-64 build was executed during packaging.

Run from the extracted folder in a terminal. On Windows replace ./shuffle with .\shuffle.exe.

    ./shuffle --help
    ./shuffle plan examples/01-studio.json
    ./shuffle scratch examples/02-whole.json
    ./shuffle scan examples

Choose a stable directory that you control. Scans use anonymous names unless you use scan --names. Save JSON outside the scanned directory. On older Windows PowerShell, use UTF-8 without a BOM for layout files.

No files are moved. Inspect the status before relying on a result. Optimal minimizes modeled copy size. Feasible can cost more. Unknown means the search did not determine a result. Infeasible rules out a layout under the modeled constraints. Scratch uses a temporary empty volume only when needed.

Inputs use logical sizes. Verify separate physical capacity, safety margins, backups, hard links, sparse files, snapshots and volume boundaries independently. Linux and macOS have extra metadata checks. Do not assume comparable detection on Windows.
