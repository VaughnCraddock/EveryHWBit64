package collect

import (
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/jaypipes/ghw"
	"github.com/klauspost/cpuid/v2"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
)

var AppVersion = "1.1.0"

func gb(b uint64) string {
	if b == 0 {
		return NR
	}
	return fmt.Sprintf("%.1f GB", float64(b)/(1024*1024*1024))
}
func gbF(b float64) string {
	if b == 0 {
		return NR
	}
	return fmt.Sprintf("%.1f GB", b/(1024*1024*1024))
}

// Collect gathers the full inventory. It never fails outright: a collector
// that errors contributes a warning and its fields degrade to NR.
func Collect() *Report {
	r := &Report{AppVersion: AppVersion, CollectedAt: time.Now().Format("2006-01-02 15:04:05")}
	warn := func(format string, a ...any) {
		r.Warnings = append(r.Warnings, fmt.Sprintf(format, a...))
	}

	hi, hostErr := host.Info()
	if hostErr != nil {
		warn("host info: %v", hostErr)
	}
	r.Computer = hostname(hi)

	smb, smbErr := RawSMBIOS()
	if smbErr != nil {
		warn("SMBIOS: %v", smbErr)
		smb = &SMBIOS{}
	}
	gh, ghErr := ghw.Host()
	if ghErr != nil {
		warn("ghw: %v", ghErr)
	}
	extras := PlatformExtras()

	r.Sections = append(r.Sections,
		sectionCPU(hi, smb),
		sectionBoard(hi, smb, gh, extras),
		sectionMemory(smb, gh, warn),
		sectionGPU(gh),
		sectionStorage(gh, warn),
		sectionNetwork(gh),
		sectionOS(hi, smb, extras),
	)
	// SPD timings (v1.1): fold in a cached gospec-spd capture when one
	// sits next to the executable. Live reads need elevation, so the
	// CLI's `spd` command produces the cache; see spd.go.
	if spd := LoadSPDCache(); spd != nil {
		MergeSPD(&r.Sections[2], smb, spd)
	}
	if gh != nil && gh.PCI != nil && len(gh.PCI.Devices) > 0 {
		r.Sections = append(r.Sections, sectionPCI(gh))
	}
	r.Summary = buildSummary(r, hi, smb, gh, extras)
	return r
}

func hostname(hi *host.InfoStat) string {
	if hi != nil && hi.Hostname != "" {
		return hi.Hostname
	}
	h, _ := os.Hostname()
	return h
}

func sectionCPU(hi *host.InfoStat, smb *SMBIOS) Section {
	s := Section{Title: "CPU"}
	infos, _ := cpu.Info()
	name := cpuid.CPU.BrandName
	if name == "" && len(infos) > 0 {
		name = infos[0].ModelName
	}
	if name == "" {
		name = smb.CPUNameSMB
	}
	s.Rows = append(s.Rows, KV{"Processor", Clean(name)})
	if len(infos) > 0 {
		i := infos[0]
		s.Rows = append(s.Rows,
			KV{"Vendor", Clean(i.VendorID)},
			KV{"Family / Model / Stepping", fmt.Sprintf("%d / %d / %d", cpuid.CPU.Family, cpuid.CPU.Model, i.Stepping)},
			KV{"Microcode", Clean(i.Microcode)},
		)
	}
	phys, _ := cpu.Counts(false)
	logi, _ := cpu.Counts(true)
	if phys == 0 {
		phys = cpuid.CPU.PhysicalCores
	}
	if logi == 0 {
		logi = cpuid.CPU.LogicalCores
	}
	s.Rows = append(s.Rows,
		KV{"Physical cores", itoa(phys)},
		KV{"Logical threads", itoa(logi)},
		KV{"Threads per core", itoa(cpuid.CPU.ThreadsPerCore)},
	)
	if smb.CPUCurMHz > 0 {
		s.Rows = append(s.Rows, KV{"SMBIOS current speed", fmt.Sprintf("%d MHz", smb.CPUCurMHz)})
	}
	if pct, err := cpu.Percent(250*time.Millisecond, false); err == nil && len(pct) > 0 {
		s.Rows = append(s.Rows, KV{"Live load (sampled)", fmt.Sprintf("%.0f%%", pct[0])})
	}
	s.Rows = append(s.Rows,
		KV{"Cache L1 data", bytesHuman(int64(cpuid.CPU.Cache.L1D))},
		KV{"Cache L1 instruction", bytesHuman(int64(cpuid.CPU.Cache.L1I))},
		KV{"Cache L2", bytesHuman(int64(cpuid.CPU.Cache.L2))},
		KV{"Cache L3", bytesHuman(int64(cpuid.CPU.Cache.L3))},
	)
	feats := cpuid.CPU.FeatureSet()
	sort.Strings(feats)
	s.Rows = append(s.Rows, KV{"Instruction sets / features", strings.Join(feats, ", ")})
	virt := NR
	if cpuid.CPU.Has(cpuid.VMX) || cpuid.CPU.Has(cpuid.SVM) {
		virt = "Supported by CPU (VT-x/AMD-V present)"
	} else if cpuid.CPU.HypervisorVendorID != 0 {
		virt = "Hypervisor active on this machine (" + cpuid.CPU.HypervisorVendorID.String() + "); firmware flag is masked while it runs"
	} else if enabled, ext, ok := WMIVirt(); ok {
		virt = fmt.Sprintf("Firmware virtualization enabled: %v (VM monitor extensions: %v)", enabled, ext)
	}
	s.Rows = append(s.Rows, KV{"Hardware virtualization", virt})
	if hi != nil && hi.VirtualizationSystem != "" {
		s.Rows = append(s.Rows, KV{"Running under hypervisor", hi.VirtualizationSystem})
	}
	return s
}

func sectionBoard(hi *host.InfoStat, smb *SMBIOS, gh *ghw.HostInfo, extras map[string]string) Section {
	s := Section{Title: "Motherboard & BIOS"}
	boardVendor, boardProduct, boardVersion, boardSerial := smb.BoardVendor, smb.BoardProduct, smb.BoardVersion, smb.BoardSerial
	biosVendor, biosVersion, biosDate := smb.BIOSVendor, smb.BIOSVersion, smb.BIOSDate
	if gh != nil {
		if gh.Baseboard != nil {
			if boardProduct == "" {
				boardProduct = gh.Baseboard.Product
			}
			if boardVendor == "" {
				boardVendor = gh.Baseboard.Vendor
			}
			if boardVersion == "" {
				boardVersion = gh.Baseboard.Version
			}
			if boardSerial == "" {
				boardSerial = gh.Baseboard.SerialNumber
			}
		}
		if gh.BIOS != nil {
			if biosVendor == "" {
				biosVendor = gh.BIOS.Vendor
			}
			if biosVersion == "" {
				biosVersion = gh.BIOS.Version
			}
		}
	}
	s.Rows = append(s.Rows,
		KV{"Motherboard manufacturer", Clean(boardVendor)},
		KV{"Motherboard model", Clean(boardProduct)},
		KV{"Motherboard version", Clean(boardVersion)},
		KV{"Motherboard serial", Clean(boardSerial)},
		KV{"BIOS vendor", Clean(biosVendor)},
		KV{"BIOS version", Clean(biosVersion)},
		KV{"BIOS release date", Clean(biosDate)},
		KV{"Secure Boot", Clean(extras["secure_boot"])},
		KV{"System manufacturer", Clean(smb.SysVendor)},
		KV{"System product", Clean(smb.SysProduct)},
		KV{"System serial", Clean(smb.SysSerial)},
		KV{"System UUID", Clean(smb.SysUUID)},
		KV{"Chassis type", Clean(smb.ChassisType)},
	)
	if len(smb.Slots) > 0 {
		sec := Section{Title: "Motherboard & BIOS"}
		_ = sec
		s.Tables = append(s.Tables, NamedRows{Title: "Expansion slots (SMBIOS)", Rows: flattenTables(smb.Slots)})
	}
	if len(smb.Ports) > 0 {
		s.Tables = append(s.Tables, NamedRows{Title: "Ports & connectors (SMBIOS)", Rows: flattenTables(smb.Ports)})
	}
	return s
}

// flattenTables turns per-record tables into "record — field: value" rows.
func flattenTables(ts []NamedRows) []KV {
	var out []KV
	for _, t := range ts {
		for _, row := range t.Rows {
			out = append(out, KV{t.Title, fmt.Sprintf("%s: %s", row.Field, row.Value)})
		}
		if len(t.Rows) == 0 {
			out = append(out, KV{t.Title, ""})
		}
	}
	return out
}

func sectionMemory(smb *SMBIOS, gh *ghw.HostInfo, warn func(string, ...any)) Section {
	s := Section{Title: "Memory"}
	vm, _ := mem.VirtualMemory()
	if vm != nil && vm.Total > 0 {
		s.Rows = append(s.Rows,
			KV{"Total usable RAM", gb(vm.Total)},
			KV{"Available now", gb(vm.Available)},
			KV{"Used now", fmt.Sprintf("%s (%.0f%%)", gb(vm.Used), vm.UsedPercent)},
		)
	} else if gh != nil && gh.Memory != nil {
		s.Rows = append(s.Rows, KV{"Total physical RAM", gbF(float64(gh.Memory.TotalPhysicalBytes))})
	}
	if smb.MemArrayMaxGB > 0 {
		s.Rows = append(s.Rows, KV{"Board maximum capacity (SMBIOS)", fmt.Sprintf("%.0f GB across %d device slots", smb.MemArrayMaxGB, smb.MemDevices)})
	}
	installed := 0
	for i, d := range smb.DIMMs {
		title := d.Locator
		if title == "" {
			title = fmt.Sprintf("Slot %d", i+1)
		}
		if d.Empty {
			s.Tables = append(s.Tables, NamedRows{Title: title, Rows: []KV{{"Status", "Empty slot"}}})
			continue
		}
		installed++
		rows := []KV{
			{"Capacity", fmt.Sprintf("%.0f GB", d.SizeGB)},
			{"Type", Clean(d.Type)},
			{"Form factor", Clean(d.FormFactor)},
			{"Manufacturer", Clean(d.Manufacturer)},
			{"Part number", Clean(d.PartNumber)},
			{"Serial", Clean(d.Serial)},
			{"Bank", Clean(d.Bank)},
		}
		if d.RatedMTs > 0 {
			rows = append(rows, KV{"Rated speed", fmt.Sprintf("%d MT/s", d.RatedMTs)})
		}
		if d.ConfiguredMTs > 0 {
			rows = append(rows, KV{"Configured speed", fmt.Sprintf("%d MT/s", d.ConfiguredMTs)})
		}
		if d.ConfiguredV > 0 {
			rows = append(rows, KV{"Configured voltage", fmt.Sprintf("%.2f V", d.ConfiguredV)})
		}
		rows = append(rows, KV{"Data width", fmt.Sprintf("%d-bit (total %d-bit, ECC: %v)", d.DataWidth, d.TotalWidth, d.ECC)})
		s.Tables = append(s.Tables, NamedRows{Title: title, Rows: rows})
	}
	if len(smb.DIMMs) == 0 {
		warn("SMBIOS reported no memory devices (Type 17)")
	} else {
		s.Rows = append(s.Rows, KV{"Populated DIMM slots", fmt.Sprintf("%d of %d reported", installed, len(smb.DIMMs))})
	}
	return s
}

func sectionGPU(gh *ghw.HostInfo) Section {
	s := Section{Title: "GPU & Display"}
	found := false
	if gh != nil && gh.GPU != nil {
		for _, c := range gh.GPU.GraphicsCards {
			found = true
			name := ""
			vendor := ""
			if c.DeviceInfo != nil {
				if c.DeviceInfo.Product != nil {
					name = c.DeviceInfo.Product.Name
				}
				if c.DeviceInfo.Vendor != nil {
					vendor = c.DeviceInfo.Vendor.Name
				}
			}
			s.Tables = append(s.Tables, NamedRows{Title: Clean(name), Rows: []KV{
				{"Vendor", Clean(vendor)},
				{"PCI address", Clean(c.Address)},
			}})
		}
	}
	// WMI gives driver version/date and adapter RAM that ghw does not, but
	// its query comes back empty on some systems - fall back to the
	// display-class registry keys, which also carry the true VRAM size.
	gpus := wmiVideoControllers()
	if len(gpus) == 0 {
		gpus = GPUDetailsRegistry()
	}
	for _, g := range gpus {
		found = true
		rows := []KV{
			{"Driver version", Clean(g.DriverVersion)},
			{"Video processor", Clean(g.VideoProcessor)},
			{"Adapter RAM", gb(g.AdapterRAM)},
		}
		if g.HRes > 0 {
			rows = append(rows, KV{"Current mode", fmt.Sprintf("%dx%d @ %d Hz", g.HRes, g.VRes, g.Refresh)})
		}
		s.Tables = append(s.Tables, NamedRows{Title: Clean(g.Name), Rows: rows})
	}
	if !found {
		s.Rows = append(s.Rows, KV{"Graphics", NR})
	}
	return s
}

func sectionStorage(gh *ghw.HostInfo, warn func(string, ...any)) Section {
	s := Section{Title: "Storage"}
	if gh != nil && gh.Block != nil {
		for _, d := range gh.Block.Disks {
			rows := []KV{
				{"Model", Clean(d.Model)},
				{"Serial", Clean(d.SerialNumber)},
				{"Capacity", gbF(float64(d.SizeBytes))},
				{"Controller / type", fmt.Sprintf("%s / %s", d.StorageController, d.DriveType)},
				{"Vendor", Clean(d.Vendor)},
				{"WWN", Clean(d.WWN)},
			}
			s.Tables = append(s.Tables, NamedRows{Title: Clean(d.Name), Rows: rows})
		}
	}
	if gh == nil || gh.Block == nil || len(gh.Block.Disks) == 0 {
		for _, d := range PhysicalDisks() {
			rows := []KV{
				{"Model", Clean(d.Model)},
				{"Serial", Clean(d.Serial)},
				{"Firmware", Clean(d.Firmware)},
				{"Capacity", gbF(float64(d.SizeBytes))},
				{"Bus", Clean(d.Bus)},
			}
			s.Tables = append(s.Tables, NamedRows{Title: d.Name, Rows: rows})
		}
	}
	parts, _ := disk.Partitions(false)
	for _, p := range parts {
		u, err := disk.Usage(p.Mountpoint)
		if err != nil {
			continue
		}
		s.Tables = append(s.Tables, NamedRows{Title: "Volume " + p.Mountpoint, Rows: []KV{
			{"Device", p.Device},
			{"Filesystem", p.Fstype},
			{"Size", gb(u.Total)},
			{"Free", gb(u.Free)},
			{"Used", fmt.Sprintf("%.0f%%", u.UsedPercent)},
		}})
	}
	if len(s.Tables) == 0 {
		warn("no disks or volumes reported")
		s.Rows = append(s.Rows, KV{"Storage", NR})
	}
	return s
}

func sectionNetwork(gh *ghw.HostInfo) Section {
	s := Section{Title: "Network"}
	ifs, _ := net.Interfaces()
	byName := map[string]net.InterfaceStat{}
	for _, i := range ifs {
		byName[i.Name] = i
	}
	if gh != nil && gh.Network != nil {
		for _, n := range gh.Network.NICs {
			rows := []KV{{"MAC address", Clean(n.MacAddress)}, {"Virtual", fmt.Sprintf("%v", n.IsVirtual)}}
			if st, ok := byName[n.Name]; ok {
				var addrs []string
				for _, a := range st.Addrs {
					addrs = append(addrs, a.Addr)
				}
				rows = append(rows, KV{"Addresses", Clean(strings.Join(addrs, ", "))})
			}
			s.Tables = append(s.Tables, NamedRows{Title: Clean(n.Name), Rows: rows})
		}
	}
	if len(s.Tables) == 0 {
		for _, i := range ifs {
			var addrs []string
			for _, a := range i.Addrs {
				addrs = append(addrs, a.Addr)
			}
			s.Tables = append(s.Tables, NamedRows{Title: i.Name, Rows: []KV{
				{"MAC address", Clean(i.HardwareAddr)},
				{"Addresses", Clean(strings.Join(addrs, ", "))},
			}})
		}
	}
	return s
}

func sectionPCI(gh *ghw.HostInfo) Section {
	s := Section{Title: "PCI Devices (motherboard features)"}
	for _, d := range gh.PCI.Devices {
		vendor, product := "", ""
		if d.Vendor != nil {
			vendor = d.Vendor.Name
		}
		if d.Product != nil {
			product = d.Product.Name
		}
		class := ""
		if d.Class != nil {
			class = d.Class.Name
		}
		s.Rows = append(s.Rows, KV{d.Address, Clean(strings.TrimSpace(vendor+" "+product)) + " — " + Clean(class)})
	}
	return s
}

func sectionOS(hi *host.InfoStat, smb *SMBIOS, extras map[string]string) Section {
	s := Section{Title: "Operating System"}
	osName := displayOSName(extras)
	if osName == "" && hi != nil {
		osName = hi.Platform
	}
	s.Rows = append(s.Rows,
		KV{"OS", Clean(osName)},
		KV{"Version", Clean(extras["os_display_version"])},
		KV{"Build", Clean(extras["os_build"])},
		KV{"Edition", Clean(extras["os_edition"])},
	)
	if hi != nil {
		s.Rows = append(s.Rows,
			KV{"Kernel / arch", fmt.Sprintf("%s / %s", hi.KernelVersion, hi.KernelArch)},
			KV{"Uptime", (time.Duration(hi.Uptime) * time.Second).Round(time.Second).String()},
			KV{"Boot time", time.Unix(int64(hi.BootTime), 0).Format("2006-01-02 15:04")},
			KV{"Processes running", itoa(int(hi.Procs))},
		)
	}
	user := os.Getenv("USERNAME")
	dom := os.Getenv("USERDOMAIN")
	s.Rows = append(s.Rows,
		KV{"Logged-on user", Clean(user)},
		KV{"Domain / workgroup", Clean(dom)},
		KV{"Go runtime (for reference)", runtime.GOOS + "/" + runtime.GOARCH},
	)
	return s
}

func buildSummary(r *Report, hi *host.InfoStat, smb *SMBIOS, gh *ghw.HostInfo, extras map[string]string) string {
	get := func(secTitle, field string) string {
		for _, sec := range r.Sections {
			if sec.Title != secTitle {
				continue
			}
			for _, row := range sec.Rows {
				if row.Field == field {
					return row.Value
				}
			}
		}
		return NR
	}
	var dimms []string
	totalGB := 0.0
	for _, d := range smb.DIMMs {
		if !d.Empty {
			totalGB += d.SizeGB
			dimms = append(dimms, fmt.Sprintf("%.0f GB %s", d.SizeGB, d.Type))
		}
	}
	gpu := NR
	if gh != nil && gh.GPU != nil && len(gh.GPU.GraphicsCards) > 0 && gh.GPU.GraphicsCards[0].DeviceInfo != nil && gh.GPU.GraphicsCards[0].DeviceInfo.Product != nil {
		gpu = gh.GPU.GraphicsCards[0].DeviceInfo.Product.Name
	}
	if gpu == NR {
		if gs := wmiVideoControllers(); len(gs) > 0 {
			gpu = gs[0].Name
		} else if gs := GPUDetailsRegistry(); len(gs) > 0 {
			// Prefer the entry with real VRAM (the discrete GPU) for the summary.
			gpu = gs[0].Name
			for _, g := range gs {
				if g.AdapterRAM > 0 {
					gpu = g.Name
					break
				}
			}
		}
	}
	osName := displayOSName(extras)
	if osName == "" {
		osName = get("Operating System", "OS")
	}
	lines := []string{
		"GoSpec v" + AppVersion + " — " + r.Computer + " (" + r.CollectedAt + ")",
		"OS: " + osName + " " + extras["os_display_version"] + " build " + extras["os_build"],
		"CPU: " + get("CPU", "Processor") + " — " + get("CPU", "Physical cores") + " cores / " + get("CPU", "Logical threads") + " threads",
		"Motherboard: " + get("Motherboard & BIOS", "Motherboard model") + " (" + get("Motherboard & BIOS", "Motherboard manufacturer") + "), BIOS " + get("Motherboard & BIOS", "BIOS version"),
		fmt.Sprintf("RAM: %.0f GB installed (%s)", totalGB, strings.Join(dimms, " + ")),
		"GPU: " + gpu,
	}
	return strings.Join(lines, "\n")
}

// displayOSName corrects the well-known registry quirk where Windows 11
// still reports ProductName as "Windows 10 ...": build >= 22000 is 11.
func displayOSName(extras map[string]string) string {
	name := extras["os_product"]
	if strings.HasPrefix(name, "Windows 10") {
		var major int
		fmt.Sscanf(extras["os_build"], "%d", &major)
		if major >= 22000 {
			name = "Windows 11" + strings.TrimPrefix(name, "Windows 10")
		}
	}
	return name
}

func itoa(i int) string {
	if i == 0 {
		return NR
	}
	return fmt.Sprintf("%d", i)
}
func bytesHuman(b int64) string {
	if b <= 0 {
		return NR
	}
	if b >= 1024*1024 {
		return fmt.Sprintf("%d MB", b/(1024*1024))
	}
	return fmt.Sprintf("%d KB", b/1024)
}
