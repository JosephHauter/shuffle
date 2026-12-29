type Drive = { id: string; free: number };
type Folder = {
  id: string;
  size: number;
  from: string;
  to: string;
  pinned?: boolean;
};
type Layout = { drives: Drive[]; folders: Folder[] };
type Move = { folder: string; size: number; from: string; to: string };
type Result = {
  status: string;
  total: number;
  moves: Move[];
  states: number;
  scratch?: number;
  reason?: string;
  error?: string;
};
const $ = <T extends HTMLElement = HTMLElement>(id: string) =>
  document.getElementById(id) as T;
const html = (s: string) =>
  s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
const paths: Record<string, string> = {
  shuffle:
    "M3 6h3c5 0 7 12 12 12h3m-4-4 4 4-4 4M3 18h3q2 0 4-3M14 9q2-3 4-3h3m-4-4 4 4-4 4",
  disk: "M3 12l3-8h12l3 8v7H3zM3 12h18m-5 3.5h.1m-3 0h.1",
  edit: "M4 7h6m4 0h6M4 17h10m4 0h2M10 4v6h4V4zM14 14v6h4v-6z",
  help: "M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M9 9a3 3 0 1 1 4 3q-1 .4-1 2m0 3h.1",
  out: "M3 15v5h18v-5M12 3v12m-5-5 5 5 5-5",
  down: "M5 9l7 7 7-7",
  box: "M3 7l9-5 9 5v10l-9 5-9-5zM3 7l9 5 9-5m-9 5v10M7 4.8l9 5",
  play: "M6 3l14 9-14 9Z",
  pause: "M6 4h4v16H6zM14 4h4v16h-4z",
  next: "M5 5l10 7-10 7zM19 5v14",
  prev: "M19 5 9 12l10 7zM5 5v14",
  reset: "M3 11a9 9 0 1 1 2 7M3 4v7h7",
  lock: "M5 10h14v11H5zM8 10V7a4 4 0 1 1 8 0v3M12 14v3",
  arrow: "M3 12h18m-6-6 6 6-6 6",
  close: "M5 5l14 14M5 19 19 5",
  ok: "M4 12l5 5L20 6",
  tip: "M9 21h6M8 17v-2a7 7 0 1 1 8 0v2zM12 17v-5m-2-2 2 2 2-2",
};
function icon(k: string) {
  return (
    '<svg viewBox="0 0 24 24" aria-hidden="true" fill="' +
    (["play", "pause"].includes(k) ? "currentColor" : "none") +
    '" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="' +
    paths[k] +
    '"/></svg>'
  );
}
document
  .querySelectorAll<HTMLElement>("[data-icon]")
  .forEach((el) => el.insertAdjacentHTML("afterbegin", icon(el.dataset.icon!)));
const colors = [
  "#ffb879",
  "#a4cdff",
  "#c4b0fd",
  "#76dfcc",
  "#ffaaa1",
  "#e7e991",
  "#e4b2d7",
  "#a3dbed",
  "#ebcf9f",
  "#bbdda0",
  "#efbca5",
];
const studio: Layout[] = JSON.parse($("examples").textContent!);
const sample = $<HTMLSelectElement>("samples"),
  seek = $<HTMLInputElement>("seek"),
  modal = $<HTMLDialogElement>("modal");
const scratch = "__scratch__",
  gb = 1e9;
const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v));
const nameOf = (d: string) => (d === scratch ? "Temp" : html(d));
const btn = (id: string) => $<HTMLButtonElement>(id);
let layout = studio[0],
  unit = "GB",
  step = 0,
  timer = 0,
  speed = 1,
  compare = false;
let best: Result | undefined, base: Result, worker: Worker | undefined;
const result = () => (compare ? base : best);
function fmt(n: number) {
  if (unit === "B" && n >= 1000) {
    for (const [v, u] of [
      [1e12, "TB"],
      [1e9, "GB"],
      [1e6, "MB"],
      [1e3, "KB"],
    ] as const)
      if (n >= v)
        return Number((n / v).toPrecision(4)).toLocaleString("en-US") + " " + u;
  }
  return n.toLocaleString("en-US") + " " + unit;
}
function greedy(p: Layout): Result {
  const free = new Map(p.drives.map((d) => [d.id, d.free]));
  const left = p.folders
    .filter((f) => f.from !== f.to)
    .sort((a, b) => b.size - a.size);
  const moves: Move[] = [];
  while (left.length) {
    const j = left.findIndex((f) => f.size <= free.get(f.to)!);
    if (j < 0) break;
    const [f] = left.splice(j, 1);
    free.set(f.to, free.get(f.to)! - f.size);
    free.set(f.from, free.get(f.from)! + f.size);
    moves.push({ folder: f.id, from: f.from, to: f.to, size: f.size });
  }
  return {
    status: left.length ? "stuck" : "optimal",
    total: moves.reduce((v, m) => v + m.size, 0),
    states: 0,
    moves,
  };
}
// Check the solver boundary before displaying or exporting a completed plan.
function verify(r: Result) {
  if (!["optimal", "feasible"].includes(r.status)) return;
  const free = new Map(layout.drives.map((d) => [d.id, d.free]));
  if (r.scratch) free.set(scratch, r.scratch);
  const folders = new Map(layout.folders.map((f) => [f.id, { ...f }]));
  let total = 0;
  for (const m of r.moves) {
    const f = folders.get(m.folder);
    if (
      !f ||
      f.pinned ||
      f.from !== m.from ||
      m.size !== f.size ||
      m.from === m.to ||
      !free.has(m.to) ||
      free.get(m.to)! < m.size
    )
      throw Error("Move validation failed.");
    free.set(m.to, free.get(m.to)! - f.size);
    free.set(m.from, free.get(m.from)! + f.size);
    total += f.size;
    f.from = m.to;
  }
  if (
    total !== r.total ||
    Array.from(folders.values()).some((f) => f.from !== f.to)
  )
    throw Error("Plan does not reach the requested destinations.");
}
function calculate() {
  stop();
  worker?.terminate();
  step = 0;
  compare = false;
  best = undefined;
  base = greedy(layout);
  render();
  const fail = (why: string) => {
    best = { status: "unknown", reason: why, moves: [], total: 0, states: 0 };
    render();
  };
  try {
    const url = URL.createObjectURL(
      new Blob([$("worker").textContent!], { type: "text/javascript" }),
    );
    const w = new Worker(url);
    worker = w;
    URL.revokeObjectURL(url);
    w.onerror = () => {
      if (worker === w)
        fail(
          "Cannot start the local engine. Open the downloaded file in an up-to-date browser with WebAssembly enabled.",
        );
    };
    w.onmessage = ({ data: r }: { data: Result }) => {
      if (worker !== w) return;
      w.terminate();
      if (r.error) {
        fail(r.error);
        return;
      }
      if (!Number.isSafeInteger(r.total)) {
        fail(
          "Use a larger exact size unit. This total exceeds the browser integer limit.",
        );
        return;
      }
      try {
        verify(r);
      } catch (e) {
        fail(String(e));
        return;
      }
      best = r;
      render();
    };
    w.postMessage({ layout, mode: "scratch" });
  } catch {
    fail(
      "This browser blocked local workers. Try the downloaded file in Chrome, Edge or Firefox.",
    );
  }
}
function stop() {
  clearInterval(timer);
  timer = 0;
  playIcon();
}
function playIcon() {
  btn("play").innerHTML = icon(timer ? "pause" : "play");
  btn("play").setAttribute("aria-label", timer ? "Pause" : "Play");
}
function play() {
  if (timer) {
    stop();
    return;
  }
  const n = result()?.moves.length || 0;
  if (!n) return;
  if (step === n) go(0);
  timer = window.setInterval(() => {
    go(step + 1);
    if (step >= n) stop();
  }, 1400 / speed);
  playIcon();
}
function jump(n: number) {
  stop();
  go(n);
}
function go(n: number) {
  const r = result(),
    ms = r?.moves || [];
  step = Math.min(Math.max(0, n), ms.length);
  const loc = new Map(layout.folders.map((f) => [f.id, f.from]));
  ms.slice(0, step).forEach((m) => loc.set(m.folder, m.to));
  const ds = [...layout.drives];
  const colorById = new Map(
    layout.folders.map((f, i) => [f.id, colors[i % colors.length]]),
  );
  if (r?.scratch) ds.push({ id: scratch, free: r.scratch });
  $("drives").innerHTML = ds
    .map((d) => {
      const files = layout.folders.filter((f) => loc.get(f.id) === d.id);
      const cap =
        d.free +
        layout.folders
          .filter((f) => f.from === d.id)
          .reduce((v, f) => v + f.size, 0);
      const spare = cap - files.reduce((v, f) => v + f.size, 0);
      const packed = files.length > 48;
      return (
        '<div><div class="row driveHead"><span class="driveName">' +
        (d.id === scratch ? "Temporary drive" : "Drive " + nameOf(d.id)) +
        '</span><span class="push mono"><strong>' +
        fmt(spare) +
        " free</strong> / " +
        fmt(cap) +
        '</span></div><div class="bar">' +
        (packed
          ? '<div class="segment" style="background:#a4cdff;width:' +
            ((cap - spare) * 100) / cap +
            '%"><b>' +
            files.length +
            " folders</b></div>"
          : files
              .map((f) => {
                const pct = (f.size * 100) / cap;
                return (
                  '<div class="segment ' +
                  (ms[step - 1]?.folder === f.id ? "arrived" : "") +
                  '" style="width:' +
                  pct +
                  "%;background:" +
                  colorById.get(f.id) +
                  '" title="' +
                  html(f.id) +
                  " · " +
                  fmt(f.size) +
                  '" aria-label="' +
                  html(f.id) +
                  " " +
                  fmt(f.size) +
                  '">' +
                  (pct >= 15
                    ? "<b>" +
                      html(f.id) +
                      '</b><span class="mono">' +
                      fmt(f.size) +
                      "</span>"
                    : "") +
                  "</div>"
                );
              })
              .join("")) +
        (!files.length
          ? '<span class="vacant">' +
            (cap ? "Empty" : "No usable space") +
            "</span>"
          : "") +
        "</div></div>"
      );
    })
    .join("");
  $("stepTag").textContent = "Step " + step + " / " + ms.length;
  seek.max = String(ms.length);
  seek.value = String(step);
  seek.style.setProperty(
    "--pos",
    (ms.length ? (step * 100) / ms.length : 0) + "%",
  );
  seek.disabled = btn("play").disabled = btn("speed").disabled = !ms.length;
  btn("prev").disabled = btn("reset").disabled = !step;
  btn("next").disabled = step === ms.length;
  const list = $("sequence");
  Array.from(list.querySelectorAll<HTMLElement>("button.move")).forEach(
    (b, i) => {
      const cls = "move " + (i < step ? "done" : i === step ? "next" : "");
      if (b.className === cls && b.firstElementChild!.innerHTML) return;
      b.className = cls;
      b.setAttribute("aria-current", i === step ? "step" : "false");
      b.firstElementChild!.innerHTML = i < step ? icon("ok") : String(i + 1);
    },
  );
  const focus = list.children[Math.min(step, ms.length - 1)] as HTMLElement;
  if (focus && list.scrollHeight > list.clientHeight) {
    const y =
      focus.getBoundingClientRect().top - list.getBoundingClientRect().top;
    if (y < 0 || y + focus.offsetHeight > list.clientHeight)
      list.scrollTop += y - list.clientHeight / 2;
  }
  const m = ms[step];
  $("summary").innerHTML = m
    ? "<b>Next · " +
      html(m.folder) +
      " from " +
      nameOf(m.from) +
      " to " +
      nameOf(m.to) +
      "</b><p>" +
      fmt(ms.slice(0, step).reduce((v, m) => v + m.size, 0)) +
      " copied so far</p>"
    : !r
      ? "Calculating…"
      : r.status === "optimal" || r.status === "feasible"
        ? "<b>All folders at their destinations</b><p>Simulation complete. Your files are unchanged.</p>"
        : r.status === "stuck"
          ? "<b>No direct move fits.</b><p>Try the optimized plan.</p>"
          : "See the planning notes for details.";
}
function render() {
  const r = result(),
    ms = r?.moves || [],
    solved = r?.status === "optimal" || r?.status === "feasible";
  btn("optimal").setAttribute("aria-pressed", String(!compare));
  btn("baseline").setAttribute("aria-pressed", String(compare));
  btn("export").disabled = !best;
  const title = !r
    ? "Solving"
    : r.status === "feasible"
      ? "Feasible"
      : solved
        ? compare
          ? "Direct fit"
          : r.scratch
            ? "Needs space"
            : "Optimal"
        : r.status === "unknown"
          ? "Unresolved"
          : r.status === "stuck"
            ? "Stuck"
            : "No fit";
  $("status").innerHTML =
    '<span class="badge ' +
    (solved && !r?.scratch ? "" : "warn") +
    '">' +
    title +
    "</span>";
  $("sequence").innerHTML =
    ms
      .map(
        (m, i) =>
          '<button class="move" title="Show step ' +
          (i + 1) +
          " · " +
          html(m.folder) +
          '"><span class="num"></span><span class="swatch" style="background:' +
          colors[
            layout.folders.findIndex((f) => f.id === m.folder) % colors.length
          ] +
          '"></span><span class="fname">' +
          html(m.folder) +
          '</span><span class="path"><span>' +
          nameOf(m.from) +
          "</span>" +
          icon("arrow") +
          "<span>" +
          nameOf(m.to) +
          '</span></span><span class="mono">' +
          fmt(m.size) +
          "</span></button>",
      )
      .join("") ||
    '<div class="empty">' +
      (!r
        ? "Finding a route…"
        : solved
          ? "No moves needed."
          : r.status === "stuck"
            ? "Even the first direct transfer would exceed available space."
            : "No verified plan for this layout.") +
      "</div>";
  $("sequence").scrollTop = 0;
  $("sequence")
    .querySelectorAll("button")
    .forEach((b, i) => (b.onclick = () => jump(i + 1)));
  $("metrics").innerHTML = [
    [
      r?.status === "stuck" ? "Partial moves" : "Total moves",
      solved || ms.length ? String(ms.length) : "—",
    ],
    [
      r?.status === "stuck" ? "Partial copy" : "Total copy",
      solved || ms.length ? fmt(r!.total) : "—",
    ],
    ["Extra space", solved ? fmt(r?.scratch || 0) : "—"],
  ]
    .map(
      ([k, v]) =>
        "<div><label>" +
        k +
        "</label><b>" +
        v.replace(" ", " <small>") +
        (v.includes(" ") ? "</small>" : "") +
        "</b></div>",
    )
    .join("");
  let head = "Planning locally",
    msg = "Looking for a sequence that fits your available space.",
    cta = "";
  if (r) {
    if (r.status === "stuck") {
      head = "Largest first gets stuck";
      msg =
        "This method only moves folders straight to their destinations. A temporary detour may unlock a route.";
    } else if (!solved) {
      head =
        r.status === "unknown" ? "Search incomplete" : "No feasible layout";
      msg = r.reason || "Check your constraints.";
    } else if (r.status === "feasible") {
      head = "Verified route · cost may improve";
      msg =
        "Every move fits. We found a route, but could not prove it uses the least copying. " +
        (r.reason || "");
    } else if (r.scratch) {
      head = "An empty temporary drive is required";
      msg =
        "You need at least " +
        fmt(r.scratch) +
        " of extra usable space with these folder groups. The plan returns it empty.";
      if (sample.value === "1")
        cta = '<button id="split">Try smaller subfolders</button>';
    } else if (sample.value === "4" || sample.value === "5") {
      head =
        layout.folders.length +
        " folders · " +
        r.states.toLocaleString() +
        " placements considered";
      msg =
        "Repeated studio groups share sizes and destinations. Equivalent placements can be searched once, while the replay keeps each folder’s identity.";
    } else if (sample.value === "0") {
      head = "Why the detour?";
      msg =
        "No order of six direct moves works. A temporary move frees the space needed to finish. Try Largest first to see where it stalls.";
    } else if (sample.value === "2") {
      head = "Smaller groups remove the storage bottleneck";
      msg =
        "When each project contains independent 100 GB subfolders, you can trade them one at a time with no third drive.";
      cta = '<button id="split">Compare whole projects</button>';
    } else if (!ms.length) {
      head = "Everything is in place";
      msg = "Edit the destinations to create a new migration.";
    } else if (compare || !r.states) {
      head = "Every folder goes straight to its target";
      msg =
        "Each misplaced folder moves once. That reaches the minimum amount of data that must be copied.";
    } else {
      head = r.states.toLocaleString() + " placements considered";
      msg =
        "A* checked alternative moves and minimized total copying within the available space.";
    }
  }
  $("detail").innerHTML =
    icon("tip") +
    "<div><b>" +
    html(head) +
    "</b><p>" +
    html(msg) +
    "</p>" +
    cta +
    "</div>";
  if ($("split"))
    $("split").onclick = () => loadSample(sample.value === "1" ? 2 : 1);
  go(step);
}
function loadSample(i: number) {
  sample.value = String(i);
  unit = "GB";
  layout = studio[i];
  calculate();
}
sample.onchange = () => loadSample(+sample.value);
btn("play").onclick = play;
btn("next").onclick = () => jump(step + 1);
btn("prev").onclick = () => jump(step - 1);
btn("reset").onclick = () => jump(0);
seek.oninput = () => jump(+seek.value);
btn("speed").onclick = () => {
  speed = speed === 1 ? 2 : speed === 2 ? 0.5 : 1;
  btn("speed").textContent = speed + "×";
  if (timer) {
    stop();
    play();
  }
};
btn("optimal").onclick = () => {
  stop();
  compare = false;
  step = 0;
  render();
};
btn("baseline").onclick = () => {
  stop();
  compare = true;
  step = 0;
  render();
};
function popup(title: string, body: string) {
  stop();
  $("dialogTitle").textContent = title;
  $("modalBody").innerHTML = body;
  modal.showModal();
  $("modalBody").scrollTop = 0;
}
btn("close").onclick = () => modal.close();
btn("guide").onclick = () =>
  popup(
    "Using Shuffle",
    `<div class="prose">
<h3>1. Define your drives</h3><p>Choose an example or use Edit layout. Enter usable free space after reserving headroom. Each drive must represent independent storage. The capacity shown is free space plus tracked folders, excluding other data.</p>
<h3>2. Pick whole folders</h3><p>Use one size unit for every entry. Keep each folder whole or enter its subfolders separately, never both. Pin items that cannot move even temporarily. Use Folder to group a selected directory by its immediate children, or JSON to load CLI scan results. The browser only uses paths and sizes for a folder scan. The browser’s file selection dialog may say Upload. Data stays local. Use bytes for exact logical sizes and avoid overlapping selections. No disk access is required for the examples.</p>
<h3>3. Compare strategies</h3><p>Largest first sends the biggest folder that fits directly to its destination. Optimized also considers temporary moves and, if needed, finds the smallest extra empty drive. Each step requires space for the entire copy before releasing the source. The model runs one move at a time.</p>
<h3>4. Inspect the result</h3><p>Play, drag the slider or select a move to see its result. Export saves the layout or the complete optimized report, including any names you entered. The app does not save session data on reload.</p>
<h3>Limitations</h3><p>For up to 32 movable groups the exact search considers up to 50,000 placements per pass. Larger layouts (up to 1,024 groups) use bounded strategies. Feasible means a verified route with no minimum-copy guarantee. Unresolved means there is no conclusion. Group or pin folders and try again. Actual storage depends on volume boundaries, metadata, compression, links, snapshots and sparse files. Check capacity and backups independently before any real migration. Shuffle never executes the plan.</p></div>`,
  );
btn("about").onclick = () =>
  popup(
    "Shuffle · v0.2.0",
    '<div class="prose"><p>Local Go solver · TypeScript interface · No network calls</p><details><summary>Runtime and typeface licenses</summary><pre>' +
      html(JSON.parse($("licenses").textContent!)) +
      "</pre></details></div>",
  );
function download(name: string, v: unknown) {
  const url = URL.createObjectURL(
      new Blob([JSON.stringify(v, null, 2)], { type: "application/json" }),
    ),
    a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 3000);
}
btn("export").onclick = () => {
  popup(
    "Export JSON",
    '<div class="prose"><p>These files include your drive and folder labels. The layout uses whole ' +
      unit +
      ' units. Select that unit again when importing a plain layout.</p><div class="row"><button id="layoutFile">Layout only</button><button id="report" class="dark">Full report</button></div></div>',
  );
  $("layoutFile").onclick = () =>
    download("shuffle-layout-" + unit + ".json", layout);
  $("report").onclick = () =>
    download("shuffle-report.json", {
      unit,
      layout,
      optimized: best,
      largestFirst: base,
    });
};
let draft: Layout, scale: string;
const units: Record<string, number> = { GB: gb, MB: 1e6, B: 1 };
function editor(message = "") {
  const opts = (id: string) =>
    draft.drives
      .map(
        (d, i) =>
          '<option value="' +
          i +
          '" ' +
          (id === d.id ? "selected" : "") +
          ">" +
          html(d.id) +
          "</option>",
      )
      .join("");
  $("modalBody").innerHTML = `<div id="editor">
 <div class="row tools"><button id="new">Start empty</button><button id="import">Import JSON</button><label class="push" for="unit">Unit</label><select id="unit">${Object.keys(
   units,
 )
   .map(
     (u) =>
       "<option " + (scale === u ? "selected" : "") + ">" + u + "</option>",
   )
   .join("")}</select></div>
 <div class="row"><h3>Drives</h3><button class="push" id="addD">+ Drive</button></div>
 <p class="note">Use independent drives. Enter free space after reserving a safety margin. Changing the unit relabels all numbers.</p>
 <div class="drow"><span>Label</span><span>Free (${scale})</span><span>Import</span></div>
 ${draft.drives.map((d, i) => `<div class="drow drive"><input aria-label="Drive ${i + 1} label" maxlength="48" value="${html(d.id)}"><input aria-label="Drive ${i + 1} free" type="number" min="0" value="${d.free}"><div class="inputs"><button class="load" title="Import CLI scan">JSON</button><button class="folderpick" title="Choose a local folder">Folder</button></div><button class="plain del" aria-label="Remove drive ${i + 1}">${icon("close")}</button></div>`).join("")}
 <div class="row"><h3>Folders</h3><button class="push" id="addF">+ Folder</button></div>
 <div class="frow"><span>Label</span><span>Size (${scale})</span><span>From</span><span>To</span><span>Pin</span></div>
 ${draft.folders.map((f, i) => `<div class="frow folder"><input aria-label="Folder ${i + 1} name" maxlength="100" value="${html(f.id)}"><input aria-label="Folder ${i + 1} size" type="number" min="1" value="${f.size}"><select aria-label="Folder ${i + 1} source">${opts(f.from)}</select><select aria-label="Folder ${i + 1} target" ${f.pinned ? "disabled" : ""}>${opts(f.to)}</select><input aria-label="Pin folder ${i + 1}" type="checkbox" ${f.pinned ? "checked" : ""}><button class="plain del" aria-label="Remove folder ${i + 1}">${icon("close")}</button></div>`).join("")}
 <p class="note">Enter positive whole sizes. A pin keeps a folder on its original drive. Folder reads names and sizes locally. Some browsers call selection an upload. Nothing leaves this page. JSON adds a CLI scan. Each group rounds up, so choose B for exact logical bytes.</p>
 <p class="note error" role="alert" id="err"></p><div class="row save"><button class="push" id="cancel">Cancel</button><button class="dark" id="apply">Calculate plan</button></div></div>`;
  const err = (e: unknown) => {
    $("err").textContent = String(e);
    $("err").scrollIntoView({ block: "nearest" });
  };
  const redo = () => {
    const y = $("modalBody").scrollTop;
    editor();
    $("modalBody").scrollTop = y;
  };
  function picker(handle: (v: any) => void) {
    const input = document.createElement("input");
    input.type = "file";
    input.accept = ".json";
    input.onchange = async () => {
      try {
        const file = input.files?.[0];
        if (!file) return;
        if (file.size > 1048576)
          throw Error("Choose a JSON file smaller than 1 MiB.");
        const v = JSON.parse(await file.text());
        if (!modal.open || !$("editor")) return;
        handle(v);
      } catch (e) {
        err(e);
      }
    };
    input.click();
  }
  $("unit").onchange = () => {
    scale = $<HTMLSelectElement>("unit").value;
    redo();
  };
  $("new").onclick = () => {
    draft = {
      drives: [
        { id: "A", free: 0 },
        { id: "B", free: 0 },
      ],
      folders: [],
    };
    editor();
  };
  $("import").onclick = () =>
    picker((v) => {
      const p = v.layout ?? v;
      validate(p);
      draft = p;
      if (typeof v.unit === "string" && Object.hasOwn(units, v.unit))
        scale = v.unit;
      editor();
    });
  $("addD").onclick = () => {
    if (draft.drives.length >= 16) return err("Maximum 16 drives.");
    const id = Array.from("ABCDEFGHIJKLMNOPQRST").find(
      (x) => !draft.drives.some((d) => d.id === x),
    )!;
    draft.drives.push({ id, free: 0 });
    redo();
  };
  $("addF").onclick = () => {
    if (draft.folders.length >= 1024)
      return err("Maximum 1,024 groups. Combine smaller entries.");
    let i = 1;
    while (draft.folders.some((f) => f.id === "Folder " + i)) i++;
    draft.folders.push({
      id: "Folder " + i,
      size: 1,
      from: draft.drives[0].id,
      to: draft.drives.at(-1)!.id,
    });
    redo();
    $("modalBody").scrollTop = $("modalBody").scrollHeight;
  };
  document.querySelectorAll<HTMLElement>("#editor .drive").forEach((row, i) => {
    const d = draft.drives[i],
      [label, free] = row.querySelectorAll("input");
    label.onchange = () => {
      const id = label.value.trim();
      if (
        !id ||
        id === scratch ||
        draft.drives.some((k) => k !== d && k.id === id)
      ) {
        label.value = d.id;
        err("Choose a unique drive name.");
        return;
      }
      for (const f of draft.folders) {
        if (f.from === d.id) f.from = id;
        if (f.to === d.id) f.to = id;
      }
      d.id = id;
      label.value = id;
      document
        .querySelectorAll<HTMLSelectElement>(".folder select")
        .forEach((s) => (s.options[i].textContent = id));
    };
    free.oninput = () => {
      d.free = free.valueAsNumber;
    };
    row.querySelector<HTMLButtonElement>(".del")!.onclick = () => {
      if (
        draft.drives.length === 1 ||
        draft.folders.some((k) => k.from === d.id || k.to === d.id)
      )
        return err(
          "Keep at least one drive and remove references to it first.",
        );
      draft.drives.splice(i, 1);
      redo();
    };
    function appendScan(v: any) {
      if (!modal.open || !$("editor")) return;
      if (
        !Array.isArray(v.entries) ||
        v.entries.some(
          (e: any) =>
            typeof e.name !== "string" ||
            !Number.isSafeInteger(e.size) ||
            e.size < 0,
        )
      )
        throw Error("Choose the JSON output of shuffle scan.");
      const added: Folder[] = v.entries
        .filter((e: any) => e.size > 0)
        .map((e: any) => ({
          id: d.id + " · " + e.name,
          size: Math.ceil(e.size / units[scale]),
          from: d.id,
          to: d.id,
        }));
      const next = {
        drives: draft.drives,
        folders: [...draft.folders, ...added],
      };
      validate(next);
      draft = next;
      editor(
        "Added " +
          added.length +
          " items. Check duplicates, set destinations and verify space. " +
          String(v.warning || "") +
          (v.skipped !== undefined
            ? " Skipped paths: " +
              (Number(v.skipped) || 0) +
              ". Hard-link paths: " +
              (Number(v.hardLinkPaths) || 0) +
              ". Possibly sparse paths: " +
              (Number(v.possiblySparsePaths) || 0) +
              "."
            : ""),
      );
    }
    row.querySelector<HTMLButtonElement>(".load")!.onclick = () =>
      picker(appendScan);
    row.querySelector<HTMLButtonElement>(".folderpick")!.onclick = () => {
      const pick = document.createElement("input");
      pick.type = "file";
      pick.multiple = true;
      if (!("webkitdirectory" in pick)) {
        err(
          "This browser lacks folder selection. Use a CLI scan or enter sizes manually.",
        );
        return;
      }
      pick.webkitdirectory = true;
      pick.onchange = () => {
        try {
          const groups = new Map<string, number>();
          for (const file of Array.from(pick.files || [])) {
            const parts = file.webkitRelativePath.split("/");
            const id = parts[1] || file.name;
            groups.set(id, (groups.get(id) || 0) + file.size);
          }
          if (!groups.size) throw Error("No files were listed.");
          appendScan({
            entries: Array.from(groups, ([name, size]) => ({ name, size })),
            warning:
              "Logical sizes only. Browser listings can omit files or count links twice. No check for shared storage or snapshots.",
          });
        } catch (e) {
          err(e);
        }
      };
      pick.click();
    };
  });
  document
    .querySelectorAll<HTMLElement>("#editor .folder")
    .forEach((row, i) => {
      const f = draft.folders[i],
        [label, size, pin] = row.querySelectorAll("input"),
        [from, to] = row.querySelectorAll("select");
      label.oninput = () => (f.id = label.value);
      size.oninput = () => (f.size = size.valueAsNumber);
      from.onchange = () => {
        f.from = draft.drives[+from.value].id;
        if (f.pinned) {
          f.to = f.from;
          to.value = from.value;
        }
      };
      to.onchange = () => (f.to = draft.drives[+to.value].id);
      pin.onchange = () => {
        f.pinned = pin.checked;
        to.disabled = pin.checked;
        if (pin.checked) {
          f.to = f.from;
          to.value = from.value;
        }
      };
      row.querySelector<HTMLButtonElement>(".del")!.onclick = () => {
        draft.folders.splice(i, 1);
        redo();
      };
    });
  $("cancel").onclick = () => modal.close();
  $("apply").onclick = () => {
    try {
      validate(draft);
      layout = draft;
      unit = scale;
      sample.value = "6";
      modal.close();
      calculate();
    } catch (e) {
      err(e);
    }
  };
  if (message) err(message);
}
function validate(p: Layout) {
  if (
    !Array.isArray(p.drives) ||
    !Array.isArray(p.folders) ||
    p.drives.length < 1 ||
    p.drives.length > 16 ||
    p.folders.length > 1024
  )
    throw Error(
      "Use 1–16 drives and up to 1,024 groups. Combine smaller folders if needed.",
    );
  const ds = new Set<string>(),
    fs = new Set<string>();
  let total = 0;
  for (const d of p.drives) {
    if (
      typeof d.id !== "string" ||
      !d.id.trim() ||
      ds.has(d.id) ||
      d.id === scratch ||
      !Number.isSafeInteger(d.free) ||
      d.free < 0
    )
      throw Error("Drives need unique names and nonnegative whole free space.");
    ds.add(d.id);
    total += d.free;
  }
  for (const f of p.folders) {
    if (
      typeof f.id !== "string" ||
      !f.id.trim() ||
      fs.has(f.id) ||
      !Number.isSafeInteger(f.size) ||
      f.size < 1 ||
      !ds.has(f.from) ||
      !ds.has(f.to) ||
      ("pinned" in f && typeof f.pinned !== "boolean") ||
      (f.pinned && f.from !== f.to)
    )
      throw Error(
        "Check folder names, sizes, pins and drives. Names must be unique and sizes positive whole numbers.",
      );
    fs.add(f.id);
    total += f.size;
  }
  if (!Number.isSafeInteger(total))
    throw Error("Total capacity too large. Use a larger exact unit.");
}
btn("edit").onclick = () => {
  draft = clone(layout);
  scale = unit;
  popup("Edit layout", "");
  editor();
};
calculate();
