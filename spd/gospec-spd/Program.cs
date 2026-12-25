// gospec-spd: GoSpec's SPD reader sidecar (v1.1 add-on).
//
// Reads each DIMM's SPD EEPROM over the SMBus using RAMSPDToolkit
// (MPL-2.0, Blacktempel) on the separately installed, digitally signed
// PawnIO driver, and prints ONE JSON document to stdout for GoSpec:
//
//   {"status":"ok","driver":"PawnIO","dimms":[{...}, ...]}
//   {"status":"driver_unavailable","detail":"..."}   (exit 3)
//   {"status":"no_smbus","detail":"..."}             (exit 4)
//   {"status":"error","detail":"..."}                (exit 5)
//
// READ-ONLY by design: this program never writes to the SMBus or SPD.
// SPD access needs administrator rights (the driver requires it), so
// GoSpec runs this from an elevated shell and caches the JSON.
using System;
using System.Collections.Generic;
using System.Text;
using LibreHardwareMonitor;
using RAMSPDToolkit.I2CSMBus;
using RAMSPDToolkit.SPD;
using RAMSPDToolkit.SPD.Interfaces;
using RAMSPDToolkit.SPD.Interop.Shared;
using RAMSPDToolkit.Windows.Driver;

namespace GoSpecSpd
{
    internal static class Program
    {
        private static int Main()
        {
            var root = new Dictionary<string, object>();
            try
            {
                bool loaded;
                try
                {
                    // RAMSPDToolkit 1.6 pattern: the host app supplies the
                    // PawnIO driver implementation, then LoadDriver opens it.
                    if (DriverManager.Driver == null)
                        DriverManager.Driver = new RAMSPDToolkitDriver();
                    SMBusManager.UseWMI = false;
                    loaded = DriverManager.LoadDriver();
                }
                catch (Exception ex)
                {
                    root["status"] = "driver_unavailable";
                    root["detail"] = "PawnIO load threw: " + ex.Message;
                    Console.WriteLine(ToJson(root));
                    return 3;
                }
                if (!loaded)
                {
                    root["status"] = "driver_unavailable";
                    root["detail"] = "PawnIO driver is not installed or could not be opened (administrator rights required). Install PawnIO, then run from an elevated shell.";
                    Console.WriteLine(ToJson(root));
                    return 3;
                }
                root["driver"] = "PawnIO";

                SMBusManager.DetectSMBuses();
                var buses = SMBusManager.RegisteredSMBuses;
                if (buses == null || buses.Count == 0)
                {
                    root["status"] = "no_smbus";
                    root["detail"] = "No supported SMBus controller was detected.";
                    Console.WriteLine(ToJson(root));
                    try { DriverManager.UnloadDriver(); } catch { }
                    return 4;
                }

                var dimms = new List<object>();
                int slot = 0;
                foreach (var bus in buses)
                {
                    for (byte addr = SPDConstants.SPD_BEGIN; addr <= SPDConstants.SPD_END; addr++)
                    {
                        SPDDetector detector = null;
                        foreach (var mt in new[] { SPDMemoryType.SPD_DDR5_SDRAM, SPDMemoryType.SPD_DDR4_SDRAM, SPDMemoryType.SPD_DDR3_SDRAM })
                        {
                            try
                            {
                                var cand = new SPDDetector(bus, addr, mt);
                                if (cand != null && cand.IsValid && cand.Accessor != null)
                                {
                                    detector = cand;
                                    break;
                                }
                            }
                            catch { }
                        }
                        if (detector == null)
                            continue;

                        var acc = detector.Accessor;
                        var d = new Dictionary<string, object>();
                        d["slot_index"] = slot++;
                        d["smbus_address"] = "0x" + addr.ToString("X2");
                        try { d["memory_type"] = acc.MemoryType().ToString(); } catch { }
                        try { d["module_manufacturer"] = acc.GetModuleManufacturerString(); } catch { }
                        try { d["dram_manufacturer"] = acc.GetDRAMManufacturerString(); } catch { }
                        try { d["part_number"] = (acc.ModulePartNumber() ?? "").Trim(); } catch { }
                        try { d["serial_number"] = (acc.ModuleSerialNumber() ?? "").Trim(); } catch { }
                        try { d["capacity_gb"] = acc.GetCapacity(); } catch { }
                        try
                        {
                            var dt = acc.ModuleManufacturingDate();
                            if (dt.HasValue) d["manufacturing_date"] = dt.Value.ToString("yyyy-MM-dd");
                        }
                        catch { }

                        if (acc is DDR5Accessor d5)
                        {
                            var t = d5.SDRAMTimings;
                            if (t != null)
                            {
                                var td = new Dictionary<string, object>();
                                td["minimum_cycle_time"] = t.MinimumCycleTime;
                                td["maximum_cycle_time"] = t.MaximumCycleTime;
                                td["cas_latencies_supported"] = t.CASLatenciesSupported;
                                td["minimum_cas_latency_time"] = t.MinimumCASLatencyTime;
                                td["minimum_ras_to_cas_delay_time"] = t.MinimumRASToCASDelayTime;
                                td["minimum_row_precharge_delay_time"] = t.MinimumRowPrechargeDelayTime;
                                td["minimum_active_to_precharge_delay_time"] = t.MinimumActiveToPrechargeDelayTime;
                                td["minimum_active_to_active_refresh_delay_time"] = t.MinimumActiveToActiveRefreshDelayTime;
                                td["minimum_write_recovery_time"] = t.MinimumWriteRecoveryTime;
                                td["normal_refresh_recovery_time"] = t.NormalRefreshRecoveryTime;
                                d["timings"] = td;
                            }
                            // DDR5 SPD hubs carry a temperature sensor.
                            try
                            {
                                if (acc is IThermalSensor ts && ts.HasThermalSensor && ts.UpdateTemperature())
                                    d["temperature_c"] = Math.Round(ts.Temperature, 1);
                            }
                            catch { }
                        }
                        else if (acc is DDR4Accessor d4)
                        {
                            var t = d4.SDRAMTimings;
                            if (t != null)
                            {
                                var td = new Dictionary<string, object>();
                                td["minimum_cycle_time"] = t.MinimumCycleTime;
                                td["maximum_cycle_time"] = t.MaximumCycleTime;
                                td["cas_latencies_supported"] = t.CASLatenciesSupported;
                                td["minimum_cas_latency_time"] = t.MinimumCASLatencyTime;
                                td["minimum_ras_to_cas_delay_time"] = t.MinimumRASToCASDelayTime;
                                td["minimum_row_precharge_delay_time"] = t.MinimumRowPrechargeDelayTime;
                                td["minimum_active_to_precharge_delay_time"] = t.MinimumActiveToPrechargeDelayTime;
                                d["timings"] = td;
                            }
                        }

                        // Full raw SPD dump (DDR5: 1024 bytes) so GoSpec can
                        // parse vendor profile blocks (XMP/EXPO) itself.
                        try
                        {
                            int total = (acc is DDR5Accessor) ? 1024 : 512;
                            var raw = new byte[total];
                            int read = 0;
                            for (int off = 0; off < total; off++)
                            {
                                try { raw[off] = acc.At((ushort)off); read++; }
                                catch { break; }
                            }
                            if (read > 0)
                            {
                                if (read < total) Array.Resize(ref raw, read);
                                d["raw_spd_hex"] = BitConverter.ToString(raw).Replace("-", "");
                            }
                        }
                        catch { }

                        dimms.Add(d);
                    }
                }

                root["status"] = "ok";
                root["dimms"] = dimms;
                Console.WriteLine(ToJson(root));
                try { DriverManager.UnloadDriver(); } catch { }
                return 0;
            }
            catch (Exception ex)
            {
                var err = new Dictionary<string, object>
                {
                    ["status"] = "error",
                    ["detail"] = ex.GetType().Name + ": " + ex.Message
                };
                Console.WriteLine(ToJson(err));
                return 5;
            }
        }

        // Minimal JSON writer (values here are strings, numbers, decimals,
        // lists of numbers/objects, and nested dictionaries).
        private static string ToJson(object v)
        {
            var sb = new StringBuilder();
            WriteJson(sb, v);
            return sb.ToString();
        }

        private static void WriteJson(StringBuilder sb, object v)
        {
            if (v == null) { sb.Append("null"); return; }
            if (v is string s)
            {
                sb.Append('"');
                foreach (char c in s)
                {
                    switch (c)
                    {
                        case '"': sb.Append("\\\""); break;
                        case '\\': sb.Append("\\\\"); break;
                        case '\n': sb.Append("\\n"); break;
                        case '\r': sb.Append("\\r"); break;
                        case '\t': sb.Append("\\t"); break;
                        default:
                            if (c < 0x20) sb.Append("\\u").Append(((int)c).ToString("x4"));
                            else sb.Append(c);
                            break;
                    }
                }
                sb.Append('"');
                return;
            }
            if (v is bool b) { sb.Append(b ? "true" : "false"); return; }
            if (v is IDictionary<string, object> dict)
            {
                sb.Append('{');
                bool first = true;
                foreach (var kv in dict)
                {
                    if (!first) sb.Append(',');
                    first = false;
                    WriteJson(sb, kv.Key);
                    sb.Append(':');
                    WriteJson(sb, kv.Value);
                }
                sb.Append('}');
                return;
            }
            if (v is System.Collections.IEnumerable en)
            {
                sb.Append('[');
                bool first = true;
                foreach (var item in en)
                {
                    if (!first) sb.Append(',');
                    first = false;
                    WriteJson(sb, item);
                }
                sb.Append(']');
                return;
            }
            if (v is decimal dec) { sb.Append(dec.ToString(System.Globalization.CultureInfo.InvariantCulture)); return; }
            if (v is float f) { sb.Append(f.ToString("R", System.Globalization.CultureInfo.InvariantCulture)); return; }
            if (v is double dbl) { sb.Append(dbl.ToString("R", System.Globalization.CultureInfo.InvariantCulture)); return; }
            sb.Append(Convert.ToString(v, System.Globalization.CultureInfo.InvariantCulture));
        }
    }
}
