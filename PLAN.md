# EveryHWBit64 - Build Plan

Decided with Vaughn, Dec 24, 2026. Repo created by Vaughn on GitHub:
https://github.com/VaughnCraddock/EveryHWBit64 (URL given by Vaughn
Dec 24, 21:46 EST). Local scaffold:
~/workspace/everyhwbit64/ - README.md, PLAN.md, and LICENSE written
Dec 24 (LICENSE = full AGPL-3.0 text, fetched from GitHub's
choosealicense source after gnu.org fetches failed through the
egress proxy).

## UI direction (Vaughn, Dec 24)

Middle ground between HWiNFO (too utilitarian) and AIDA64 (too
gamer-flashy). Cool and informational. All information in organized,
navigable sections - collapsible panels that open on demand:
Summary, CPU, Motherboard, Memory, GPU, Storage, Sensors,
Benchmarks, Network, OS. Search across sections. (Wails frontend -
HTML/CSS - inherited from the GoSpec stack.)

## Benchmarks (Vaughn asked Dec 24: CPU, RAM, motherboard, drives, GPU)

Already built in GoSpec v1.1.0 (Nov 2026, field-verified on Vaughn's
workstation): CPU quick bench, memory latency (~91 ns pointer-chase)
and bandwidth, disk read. These carry over as the Phase 1 bench set.

- CPU: our own benches (GoSpec) - single + multi-thread.
- RAM: our own latency/bandwidth (GoSpec) + SPD timings display.
- Motherboard: no one benchmarks a board directly; board-level
  performance shows up as memory latency/bandwidth and storage
  throughput. Covered by the RAM and storage benches - say so
  plainly in the UI rather than faking a "motherboard score".
- Storage: fio (GPLv2, open source, the industry-standard disk
  benchmark engine, Windows builds exist) for sequential/random
  read/write on HDDs and SSDs.
- GPU: the thin spot in open source. Proprietary: 3DMark, Unigine,
  FurMark, Geekbench - none includable. Real open options: LuxMark
  (OpenCL compute benchmark, open source) and Blender-benchmark
  style render tests (GPL). Evaluate in Phase 5; a small own
  compute-shader test is the fallback.

## Phases

1. Base merge: GoSpec core (static info, SPD, existing benches) into
   the EveryHWBit64 shell; new collapsible-section UI skeleton.
   BASE LANDED Dec 24, 2026: GoSpec v1.1.0 source pushed to this
   repo - app/ (Go app, complete), spd/gospec-spd + spd/apidump
   (sidecar source), spd/pc-scripts. NOT in the repo (binary or
   third-party, restorable at build time): PawnIO driver .bin
   resources and installer, NuGet package caches (spd/localnuget),
   the .NET SDK tarball (spd/tools), RAMSPDToolkit research libs
   (spd/research), and all bin/obj/publish build outputs.
2. Live sensors: LibreHardwareMonitor sidecar on the signed PawnIO
   driver (same driver story as GoSpec's SPD add-on).
3. Full SMART: bundle smartmontools, parse smartctl JSON output,
   full attribute tables incl. USB bridges via SAT where the bridge
   allows.
4. Web service: local page + JSON feed (the Libre-style data.json
   pattern Quill read live on Dec 24), tailnet/LAN only by default.
5. Benchmark expansion: fio integration; GPU bench evaluation
   (LuxMark-class OpenCL / render test).
6. Interrogator: one-click missing-data report (plain text, preview,
   serial scrubbing for public posts) + GitHub issue template.
   Intake channel: GitHub issues (Vaughn's choice - no email spam).

## Standing rules that apply

- App Launch Checklist (public project: public/legal section applies).
- Version number + release notes every build.
- Best-practice check + adversarial review before calling it live.
- Component licenses respected: LHM MPL-2.0, RAMSPDToolkit MPL-2.0,
  smartmontools GPL, fio GPLv2; our code AGPLv3; name = trademark.
