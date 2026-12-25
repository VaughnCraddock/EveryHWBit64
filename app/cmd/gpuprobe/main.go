//go:build windows

package main

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows/registry"
)

func main() {
	f, _ := os.Create(os.Getenv("USERPROFILE") + `\Downloads\GoSpec-v1.0.0\gpuprobe.log`)
	defer f.Close()
	base, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`, registry.READ)
	fmt.Fprintf(f, "open base: err=%v\n", err)
	if err != nil {
		return
	}
	defer base.Close()
	subs, err := base.ReadSubKeyNames(64)
	fmt.Fprintf(f, "subkeys: %v err=%v\n", subs, err)
	for _, sub := range subs {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE,
			`SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}\`+sub, registry.QUERY_VALUE)
		if err != nil {
			fmt.Fprintf(f, "%s open err=%v\n", sub, err)
			continue
		}
		name, _, errN := k.GetStringValue("DriverDesc")
		ver, _, errV := k.GetStringValue("DriverVersion")
		memsz, _, errM := k.GetIntegerValue("HardwareInformation.qwMemorySize")
		fmt.Fprintf(f, "%s DriverDesc=%q (%v) ver=%q (%v) qwMem=%d (%v)\n", sub, name, errN, ver, errV, memsz, errM)
		k.Close()
	}
}
