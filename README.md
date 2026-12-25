# EveryHWBit64

**Every bit of your hardware. Free, open source, no paywalls.**

EveryHWBit64 is a deep hardware information, monitoring, and
benchmarking app for Windows. It aims to combine the depth of tools
like HWiNFO, AIDA64, and CrystalDiskInfo in one free app:

- Full static inventory: CPU, motherboard, BIOS, per-DIMM memory
  (SPD timings, JEDEC + XMP/EXPO profiles), GPU, storage, network, OS
- Live sensors: temperatures, voltages, fan speeds, loads
- Full SMART data for HDDs and SSDs - every raw attribute, not a
  summary
- Benchmarks: CPU, memory latency and bandwidth, storage, GPU
- A built-in web view: the app serves its data on your local network
  so you (or your AI assistant) can read your machine from a browser

License: **AGPLv3** for our code. Anyone may use it and contribute.
Anyone who shares a modified version - or runs one as a network
service - must publish their source under the same license. The
**EveryHWBit64 name is our trademark**: forks are welcome to the
code, not to the name.

## Design principles

- **Middle-ground UI.** Not a utilitarian spreadsheet, not a gamer
  light show. Clean, organized, collapsible sections: Summary, CPU,
  Motherboard, Memory, GPU, Storage, Sensors, Benchmarks, Network,
  OS - with search.
- **Graceful on unknown hardware.** If the app cannot read something
  on your machine yet, the basics still work, and one click produces
  a plain-text report of exactly the missing data. Send it to us as
  a GitHub issue and support for your hardware gets built from your
  real data.
- **Your data stays yours.** The app runs on your machine, with your
  permission. Nothing leaves it unless you choose to send a report.

## Building blocks (all free / open source)

- GoSpec (our existing app) - static info, SPD reader, first
  benchmarks
- LibreHardwareMonitor engine - live sensors (MPL-2.0)
- smartmontools - full SMART tables (GPL)
- fio - storage benchmarking (GPLv2)
- GPU benchmarking - open-source options under evaluation
  (LuxMark / Blender-class render tests)

## Status

Design phase - December 2026. See DESIGN.md (in the GoSpec project
folder, `~/workspace/go-sysinfo/DEEP-MONITOR-DESIGN.md`) and PLAN.md.
