// Hand-written Wails v3 bindings in the generator's name-based format
// (same approach as the AD User Tool): each export forwards to
// $Call.ByName("main.App.<Method>"). The runtime is served by Wails at
// /wails/runtime.js inside the real app; in a plain browser this import
// fails and app.js falls back to demo mode.
import { Call as $Call } from "/wails/runtime.js";

export function Version() { return $Call.ByName("main.App.Version"); }
export function CollectReport() { return $Call.ByName("main.App.CollectReport"); }
export function RefreshReport() { return $Call.ByName("main.App.RefreshReport"); }
export function RunBenchmarks() { return $Call.ByName("main.App.RunBenchmarks"); }
export function SaveReports() { return $Call.ByName("main.App.SaveReports"); }
