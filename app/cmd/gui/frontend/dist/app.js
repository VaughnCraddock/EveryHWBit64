// GoSpec front end. Tries the real Wails backend first; if the runtime
// import fails (plain browser), falls back to a fictional demo report so
// the exact UI can be previewed and screenshot-tested anywhere.
let Backend = null;
try {
  Backend = await import("./bindings/gospec/app.js");
  await Backend.Version();
} catch (_) {
  Backend = null; // demo mode
}

const demoReport = {
  app_version: "1.1.0", collected_at: "demo", computer: "DEMO-PC",
  summary: "GoSpec v1.1.0 — DEMO-PC (demo data)\nOS: Windows 11 Pro 24H2 build 26100.1\nCPU: Intel(R) Core(TM) i7-14700F — 20 cores / 28 threads\nMotherboard: PRO B760-VC WIFI (Micro-Star), BIOS 1.60\nRAM: 64 GB installed (32 GB DDR5 + 32 GB DDR5)\nGPU: NVIDIA GeForce RTX 4070",
  sections: [
    {title: "CPU", rows: [
      {field: "Processor", value: "Intel(R) Core(TM) i7-14700F"},
      {field: "Physical cores", value: "20"}, {field: "Logical threads", value: "28"},
      {field: "Cache L3", value: "33 MB"},
      {field: "Instruction sets / features", value: "AVX, AVX2, AVX512, AESNI, SSE42"}]},
    {title: "Motherboard & BIOS", rows: [
      {field: "Motherboard model", value: "PRO B760-VC WIFI"},
      {field: "BIOS version", value: "1.60"}, {field: "Secure Boot", value: "Enabled"}],
      tables: [{title: "Expansion slots (SMBIOS)", rows: [{field: "PCIe x16", value: "Slot type: PCI Express Gen4 x16"}]}]},
    {title: "Memory", rows: [{field: "Total usable RAM", value: "63.8 GB"}],
      tables: [{title: "DIMM 1", rows: [
        {field: "Capacity", value: "32 GB"}, {field: "Type", value: "DDR5"},
        {field: "Configured speed", value: "5600 MT/s"}, {field: "Part number", value: "DEMO-PART-32"}]},
        {title: "DIMM 2", rows: [
        {field: "Capacity", value: "32 GB"}, {field: "Type", value: "DDR5"},
        {field: "Configured speed", value: "5600 MT/s"}, {field: "Part number", value: "DEMO-PART-32"}]}]},
    {title: "GPU & Display", rows: [], tables: [{title: "NVIDIA GeForce RTX 4070", rows: [
      {field: "Driver version", value: "32.0.15.6094"}, {field: "Adapter RAM (as reported)", value: "12.0 GB"},
      {field: "Current mode", value: "1920x1080 @ 60 Hz"}]}]},
    {title: "Storage", rows: [], tables: [
      {title: "ADATA LEGEND 800 GOLD", rows: [{field: "Capacity", value: "1863.0 GB"}, {field: "Bus / type", value: "NVMe / SSD"}]},
      {title: "Volume C:", rows: [{field: "Filesystem", value: "NTFS"}, {field: "Used", value: "41%"}]}]},
    {title: "Network", rows: [], tables: [{title: "Realtek Gaming 2.5GbE", rows: [
      {field: "MAC address", value: "AA:BB:CC:DD:EE:FF"}, {field: "Addresses", value: "192.168.100.40/24"}]}]},
    {title: "Operating System", rows: [
      {field: "OS", value: "Windows 11 Pro"}, {field: "Version", value: "24H2"},
      {field: "Logged-on user", value: "demo"}]}
  ],
  warnings: []
};
const demoBench = {memory_latency_ns: 82.4, memory_bandwidth_gbs: 41.2, cpu_single_score: 412, cpu_multi_score: 6890, disk_seq_read_mbs: 5120, note: "GoSpec scores - not comparable to any other tool"};

let report = null;
let currentPage = "Summary";
const $ = s => document.querySelector(s);

function toast(msg) {
  const t = $("#toast"); t.textContent = msg; t.classList.add("show");
  setTimeout(() => t.classList.remove("show"), 2600);
}
function esc(s) { const d = document.createElement("div"); d.textContent = s ?? ""; return d.innerHTML; }

function tableHTML(rows) {
  return "<table>" + rows.map(r => `<tr><td>${esc(r.field)}</td><td>${esc(r.value)}</td></tr>`).join("") + "</table>";
}

function renderNav() {
  const pages = ["Summary", ...report.sections.map(s => s.title), "Benchmarks"];
  $("#nav").innerHTML = "";
  for (const p of pages) {
    const b = document.createElement("button");
    b.textContent = p;
    if (p === currentPage) b.classList.add("active");
    b.onclick = () => { currentPage = p; renderNav(); renderPage(); };
    $("#nav").appendChild(b);
  }
}

function renderPage() {
  const m = $("#main");
  if (currentPage === "Summary") {
    m.innerHTML = `<h2>Summary</h2><pre>${esc(report.summary)}</pre>` +
      (report.warnings?.length ? report.warnings.map(w => `<p class="warn">⚠ ${esc(w)}</p>`).join("") : "");
    return;
  }
  if (currentPage === "Benchmarks") {
    const b = report.benchmarks;
    m.innerHTML = "<h2>Benchmarks</h2>" + (b ? tableHTML([
      {field: "Memory latency (measured)", value: b.memory_latency_ns.toFixed(1) + " ns"},
      {field: "Memory bandwidth (measured)", value: b.memory_bandwidth_gbs.toFixed(1) + " GB/s"},
      {field: "CPU single-thread", value: Math.round(b.cpu_single_score) + " MB/s hashed"},
      {field: "CPU multi-thread", value: Math.round(b.cpu_multi_score) + " MB/s hashed"},
      ...(b.disk_seq_read_mbs ? [{field: "Disk sequential read", value: Math.round(b.disk_seq_read_mbs) + " MB/s"}] : []),
      {field: "Note", value: b.note}])
      : "<p>No benchmarks yet — press Run Benchmarks.</p>");
    return;
  }
  const sec = report.sections.find(s => s.title === currentPage);
  if (!sec) { m.innerHTML = "<p>Nothing reported.</p>"; return; }
  let h = `<h2>${esc(sec.title)}</h2>`;
  if (sec.rows?.length) h += tableHTML(sec.rows);
  for (const t of (sec.tables || [])) h += `<h3>${esc(t.title)}</h3>` + tableHTML(t.rows);
  m.innerHTML = h;
}

async function load(refresh) {
  $("#main").innerHTML = "<p class='loading'>Collecting this PC's specifications…</p>";
  if (Backend) {
    const json = refresh ? await Backend.RefreshReport() : await Backend.CollectReport();
    report = JSON.parse(json);
  } else {
    report = JSON.parse(JSON.stringify(demoReport));
  }
  renderNav(); renderPage();
}

$("#btn-copy").onclick = async () => {
  try { await navigator.clipboard.writeText(report.summary); toast("Summary copied"); }
  catch (_) { toast("Copy failed in this context"); }
};
$("#btn-bench").onclick = async () => {
  toast("Running benchmarks…");
  const b = Backend ? JSON.parse(await Backend.RunBenchmarks()) : demoBench;
  report.benchmarks = b;
  currentPage = "Benchmarks"; renderNav(); renderPage();
  toast("Benchmarks done");
};
$("#btn-save").onclick = async () => {
  if (!Backend) { toast("Demo mode — reports save in the real app"); return; }
  const dir = await Backend.SaveReports();
  toast("Reports saved to " + dir);
};
$("#btn-refresh").onclick = () => load(true);

if (Backend) {
  try { $("#ver").textContent = "v" + await Backend.Version() + (report ? "" : ""); } catch (_) {}
} else {
  $("#ver").textContent = "v1.1.0 (demo mode)";
}
await load(false);
